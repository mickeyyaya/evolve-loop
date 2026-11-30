//go:build acs

package cycle2739

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	probeWait       = 200 * time.Millisecond
	maxProbes       = 300
	watchLifetime   = 3 * time.Minute
	liveLoopPID     = 4242
	liveCyclePhase  = "build"
	watchedCycle    = 2739
	reasonBeforeArm = "before-arm"
	producerSource  = "loop"
)

var evolveBuild struct {
	once      sync.Once
	dir, path string
	failure   string
}

func TestMain(m *testing.M) {
	code := m.Run()
	if evolveBuild.dir != "" {
		if err := os.RemoveAll(evolveBuild.dir); err != nil {
			fmt.Fprintf(os.Stderr, "cycle2739: remove %s: %v\n", evolveBuild.dir, err)
		}
	}
	os.Exit(code)
}

func evolveBin(t *testing.T) string {
	t.Helper()
	evolveBuild.once.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2739-evolve-")
		if err != nil {
			evolveBuild.failure = err.Error()
			return
		}
		evolveBuild.dir, evolveBuild.path = dir, filepath.Join(dir, "evolve")
		stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", evolveBuild.path, "./cmd/evolve")
		if err != nil || code != 0 {
			evolveBuild.failure = fmt.Sprintf("exit %d err %v\n%s%s", code, err, stdout, stderr)
		}
	})
	if evolveBuild.failure != "" {
		t.Fatalf("go build ./cmd/evolve: %s", evolveBuild.failure)
	}
	return evolveBuild.path
}

type wireRecord struct {
	ID      string `json:"id"`
	Channel string `json:"channel"`
	Signal  *struct {
		Kind   string `json:"kind"`
		Reason string `json:"reason"`
	} `json:"signal"`
}

type wireEnvelope struct {
	Schema string     `json:"schema"`
	Data   wireRecord `json:"data"`
}

type liveRoot struct {
	t    *testing.T
	root string
	seq  uint64
}

func newLiveRoot(t *testing.T) *liveRoot {
	t.Helper()
	return &liveRoot{t: t, root: t.TempDir(), seq: 100}
}

func (r *liveRoot) event(kind signalcenter.Kind, module signalcenter.Module, cycle int, reason string) signalcenter.Event {
	r.seq++
	return signalcenter.Event{
		SchemaVersion: signalcenter.SchemaVersion, Seq: r.seq, PID: liveLoopPID,
		TS:     time.Now().UTC().Format(time.RFC3339Nano),
		Cycle:  cycle,
		Module: module, Origin: "cycle2739", Kind: kind,
		Severity: signalcenter.SeverityInfo, Reason: reason,
	}
}

func (r *liveRoot) append(name string, events ...signalcenter.Event) {
	r.t.Helper()
	l, err := channel.New(paths.EventChannelsRoot(paths.EvolveDirOf(r.root)), name, channel.Config{LockDeadline: time.Second})
	if err != nil {
		r.t.Fatal(err)
	}
	if err := os.MkdirAll(l.Dir(), 0o755); err != nil {
		r.t.Fatal(err)
	}
	records := make([]channel.Record, len(events))
	for i := range events {
		e := events[i]
		records[i] = channel.Record{Source: producerSource, Signal: &e}
	}
	if _, err := l.Append(records); err != nil {
		r.t.Fatal(err)
	}
}

func (r *liveRoot) phase(reason string) signalcenter.Event {
	e := r.event(signalcenter.KindPhaseDispatched, signalcenter.ModuleOrchestrator, watchedCycle, reason)
	e.Phase = liveCyclePhase
	return e
}

func (r *liveRoot) loopExit(reason string, pid int) signalcenter.Event {
	e := r.event(signalcenter.KindLoopExit, signalcenter.ModuleLoop, 0, reason)
	e.PID = pid
	return e
}

type liveWatch struct {
	t     *testing.T
	cmd   *exec.Cmd
	lines chan string
	done  chan struct{}
	seen  []string
}

func (r *liveRoot) startWatch(extra ...string) *liveWatch {
	r.t.Helper()
	args := append([]string{"events", "watch", "--channel", "loop,cycle", "--since", "new", "--json", "--project-root", r.root}, extra...)
	return startStream(r.t, args...)
}

func startStream(t *testing.T, args ...string) *liveWatch {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), watchLifetime)
	cmd := exec.CommandContext(ctx, evolveBin(t), args...)
	cmd.Dir, cmd.WaitDelay = t.TempDir(), 10*time.Second
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	w := &liveWatch{t: t, cmd: cmd, lines: make(chan string, 4096), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		defer close(w.lines)
		sc := bufio.NewScanner(pipe)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			w.lines <- sc.Text()
		}
	}()
	t.Cleanup(func() {
		cancel()
		<-w.done
		_ = cmd.Wait()
	})
	return w
}

func (w *liveWatch) next(wait time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	select {
	case line, ok := <-w.lines:
		if ok {
			w.seen = append(w.seen, line)
		}
		return ok
	case <-ctx.Done():
		return false
	}
}

func (w *liveWatch) armed(r *liveRoot, probe string) {
	w.t.Helper()
	for n := 1; n <= maxProbes; n++ {
		r.append("cycle", r.phase(probe+"-"+strconv.Itoa(n)))
		if w.next(probeWait) {
			return
		}
	}
	w.t.Fatalf("the watch printed no record of %d probes, so it never armed on the channels", maxProbes)
}

func (w *liveWatch) records() []wireRecord {
	w.t.Helper()
	out := make([]wireRecord, 0, len(w.seen))
	for _, line := range w.seen {
		var env wireEnvelope
		if err := json.Unmarshal([]byte(line), &env); err != nil || env.Data.ID == "" {
			w.t.Fatalf("events watch --json printed a line that is not a record: %q: %v", line, err)
		}
		out = append(out, env.Data)
	}
	return out
}

func (w *liveWatch) reasons() []string {
	out := []string{}
	for _, rec := range w.records() {
		if rec.Signal != nil {
			out = append(out, rec.Signal.Reason)
		}
	}
	return out
}

func (w *liveWatch) finish() {
	w.t.Helper()
	for line := range w.lines {
		w.seen = append(w.seen, line)
	}
	if err := w.cmd.Wait(); err != nil {
		w.t.Fatalf("events watch did not end with exit 0 at the loop.exit record: %v\nprinted:\n%s", err, strings.Join(w.seen, "\n"))
	}
}

func count(items []string, want string) int {
	n := 0
	for _, item := range items {
		if item == want {
			n++
		}
	}
	return n
}

func indexOf(items []string, want string) int {
	for i, item := range items {
		if item == want {
			return i
		}
	}
	return -1
}

func TestC2739_010_ALiveWatchOverTheLoopAndCycleChannelsPrintsEachNewRecordOnceInOrderAndNoRecordFromBeforeItArmed(t *testing.T) {
	r := newLiveRoot(t)
	r.append("cycle", r.phase(reasonBeforeArm+"-cycle"))
	r.append("loop", r.loopExit(reasonBeforeArm+"-loop", liveLoopPID))
	w := r.startWatch("--until", "kind=loop.exit pid=7001")
	w.armed(r, "probe")

	r.append("cycle", r.phase("after-arm-1"))
	r.append("loop", r.event(signalcenter.KindLoopStarted, signalcenter.ModuleLoop, 0, "after-arm-2"))
	r.append("cycle", r.phase("after-arm-3"))
	r.append("loop", r.loopExit("wave-over", 7001))
	w.finish()

	got := w.reasons()
	for _, stale := range []string{reasonBeforeArm + "-cycle", reasonBeforeArm + "-loop"} {
		if count(got, stale) != 0 {
			t.Errorf("the watch replayed %q, a record written before it armed; printed %v", stale, got)
		}
	}
	for _, want := range []string{"after-arm-1", "after-arm-2", "after-arm-3", "wave-over"} {
		if n := count(got, want); n != 1 {
			t.Errorf("%q printed %d times, want exactly once; printed %v", want, n, got)
		}
	}
	if indexOf(got, "after-arm-1") > indexOf(got, "after-arm-3") || indexOf(got, "wave-over") != len(got)-1 {
		t.Errorf("records out of order or the watch did not end at the loop.exit record: %v", got)
	}
}

func TestC2739_011_ALiveWatchPrintsOneRecordOnceEvenWhenTwoChannelsHoldIt(t *testing.T) {
	r := newLiveRoot(t)
	r.append("cycle", r.phase(reasonBeforeArm))
	w := r.startWatch("--until", "kind=loop.exit pid=7001")
	w.armed(r, "probe")

	both := r.phase("in-two-channels")
	r.append("cycle", both)
	r.append("loop", both)
	r.append("loop", r.loopExit("wave-over", 7001))
	w.finish()

	got := w.reasons()
	if n := count(got, "in-two-channels"); n != 1 {
		t.Errorf("a record held by the loop and the cycle channel printed %d times, want once; printed %v", n, got)
	}
	ids := map[string]int{}
	for _, rec := range w.records() {
		ids[rec.ID]++
		if ids[rec.ID] > 1 {
			t.Errorf("record id %s printed %d times", rec.ID, ids[rec.ID])
		}
	}
}

func TestC2739_012_ANewArmOverChannelsThatAlreadyHoldAWavePrintsNothingOfIt(t *testing.T) {
	r := newLiveRoot(t)
	first := r.startWatch("--until", "kind=loop.exit pid=7002")
	first.armed(r, "first-probe")
	r.append("cycle", r.phase("first-wave-phase"))
	r.append("loop", r.loopExit("first-wave-over", 7002))
	first.finish()

	second := r.startWatch("--until", "kind=loop.exit pid=7003")
	second.armed(r, "second-probe")
	r.append("cycle", r.phase("second-wave-phase"))
	r.append("loop", r.loopExit("second-wave-over", 7003))
	second.finish()

	got := second.reasons()
	for _, stale := range []string{"first-wave-phase", "first-wave-over", "first-probe-1"} {
		if count(got, stale) != 0 {
			t.Errorf("a watch armed after the first wave replayed %q; printed %v", stale, got)
		}
	}
	if count(got, "second-wave-phase") != 1 || count(got, "second-wave-over") != 1 {
		t.Errorf("the second wave must print once each; printed %v", got)
	}
}
