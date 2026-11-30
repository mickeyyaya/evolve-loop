package main

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	watchedLoopPID  = 777
	otherLoopPID    = 999
	loopLostVerbRC  = 21
	maxWavesBeforeA = 50
)

type itemFeed struct {
	batches [][]reader.Item
	calls   int
	onSpent func()
}

func (f *itemFeed) Next(_ context.Context, _ time.Time) ([]reader.Item, error) {
	f.calls++
	if len(f.batches) > 0 {
		batch := f.batches[0]
		f.batches = f.batches[1:]
		return batch, nil
	}
	if f.calls > maxWavesBeforeA && f.onSpent != nil {
		f.onSpent()
	}
	return nil, reader.ErrDeadline
}

func waveWatchEvent(kind signalcenter.Kind, cycle, pid int, mutate func(*signalcenter.Event)) signalcenter.Event {
	e := signalcenter.Event{
		SchemaVersion: signalcenter.SchemaVersion, Seq: 1, PID: pid,
		TS:     waveTestClock.Add(time.Second).Format(time.RFC3339Nano),
		Cycle:  cycle,
		Module: signalcenter.ModuleOrchestrator, Origin: "Fixture.emit", Kind: kind,
		Severity: signalcenter.SeverityInfo, Reason: string(kind),
	}
	if mutate != nil {
		mutate(&e)
	}
	return e
}

func phaseDispatched(cycle int, phase string) reader.Item {
	return signalItem("cycle", waveWatchEvent(signalcenter.KindPhaseDispatched, cycle, watchedLoopPID, func(e *signalcenter.Event) { e.Phase = phase }))
}

func shipLanded(cycle int) reader.Item {
	return signalItem("cycle", waveWatchEvent(signalcenter.KindShipLanded, cycle, watchedLoopPID, nil))
}

func laneLaunched(reason string) reader.Item {
	return signalItem("loop", waveWatchEvent(signalcenter.KindLoopWave, 0, watchedLoopPID, func(e *signalcenter.Event) {
		e.Code, e.Reason = orchestrator.CodeLaneLaunched, reason
	}))
}

func loopExited(pid int) reader.Item {
	return signalItem("loop", waveWatchEvent(signalcenter.KindLoopExit, 0, pid, nil))
}

func loopLost(pid int, extra map[string]string) reader.Item {
	fields := map[string]string{"pid": strconv.Itoa(pid), "run_id": "r82", "exit": "unknown"}
	for k, v := range extra {
		fields[k] = v
	}
	return signalItem("loop", waveWatchEvent(signalcenter.KindLoopLost, 0, 0, func(e *signalcenter.Event) {
		e.Module, e.Code, e.Severity, e.Fields = signalcenter.ModuleLoop, signalcenter.CodeLoopLost, signalcenter.SeverityIncident, fields
	}))
}

type channelWatch struct {
	h      *waveHarness
	feed   *itemFeed
	rc     int
	stdout string
	stderr string
}

func watchOverChannels(t *testing.T, batches ...[]reader.Item) channelWatch {
	t.Helper()
	p := newWavePlane(t)
	if err := p.store().Save(wave.Record{Number: 82, RunID: "r82", CycleFloor: 1836, PID: watchedLoopPID, LogPath: p.loopLog("r82", watchedLoopPID), StartedAt: waveTestClock}); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()
	h.alive[watchedLoopPID] = true
	feed := &itemFeed{batches: batches, onSpent: func() { h.alive[watchedLoopPID] = false }}
	env := h.env(p.root)
	env.openEvents = func(string) (eventSource, error) { return feed, nil }
	h.onSleep = func(n int) {
		if n > maxWavesBeforeA {
			h.alive[watchedLoopPID] = false
		}
	}
	rc := runWaveWith(env, []string{"watch", "--project-root", p.root}, &h.stdout, &h.stderr)
	return channelWatch{h: h, feed: feed, rc: rc, stdout: h.stdout.String(), stderr: h.stderr.String()}
}

func TestWaveWatch_PrintsTheSameLinesFromChannels(t *testing.T) {
	t.Parallel()

	got := watchOverChannels(t,
		[]reader.Item{loopExited(otherLoopPID), phaseDispatched(1837, "build")},
		[]reader.Item{laneLaunched("lane 2"), shipLanded(1837)},
		[]reader.Item{loopExited(watchedLoopPID)},
	)

	want := strings.Join([]string{
		"wave 82: cycle 1837: phase build",
		"wave 82: " + string(orchestrator.CodeLaneLaunched) + ": lane 2",
		"wave 82: cycle 1837: shipped",
		"wave 82: loop: exit",
	}, "\n") + "\n"
	if got.rc != 0 || got.stdout != want {
		t.Errorf("rc %d stdout:\n%s\nwant:\n%s\nstderr %q", got.rc, got.stdout, want, got.stderr)
	}
	if got.feed.calls != 3 || got.h.sleeps != 0 {
		t.Errorf("waits %d sleeps %d, want the watch to end on the loop.exit record of its own loop after 3 waits and never to sleep", got.feed.calls, got.h.sleeps)
	}
}

func TestWaveWatch_ALostLoopExitsFour(t *testing.T) {
	t.Parallel()

	got := watchOverChannels(t, []reader.Item{loopLost(watchedLoopPID, nil)})

	if got.rc != loopLostVerbRC {
		t.Errorf("rc %d, want the verb code %d of a lost loop (4 is queued in the CLI contract)\nstdout %q stderr %q", got.rc, loopLostVerbRC, got.stdout, got.stderr)
	}
	if !strings.Contains(got.stdout, "wave 82: loop: lost") || strings.Contains(got.stdout, "loop: exit") {
		t.Errorf("stdout %q, want one line naming the lost loop and no loop exit", got.stdout)
	}
	if got.feed.calls != 1 {
		t.Errorf("waits %d, want the watch to end on the first record", got.feed.calls)
	}
}

func TestWaveWatch_AStaleOrHistoricalLossNeverExitsFour(t *testing.T) {
	t.Parallel()
	historical := map[string]string{"historical": "true"}

	got := watchOverChannels(t,
		[]reader.Item{loopLost(watchedLoopPID, historical)},
		[]reader.Item{loopLost(otherLoopPID, nil)},
		[]reader.Item{loopExited(watchedLoopPID)},
	)

	if got.rc != 0 || got.stdout != "wave 82: loop: exit\n" {
		t.Errorf("rc %d stdout %q stderr %q, want exit 0 at the loop.exit record, with no line for a historical loss or for another loop", got.rc, got.stdout, got.stderr)
	}
	if got.feed.calls != 3 {
		t.Errorf("waits %d, want 3: the watch went on past both losses and ended at the loop.exit", got.feed.calls)
	}
}

type armedWaiter struct {
	steps []func() wake.Wake
	waits int
	over  func()
}

func (w *armedWaiter) Arm(wake.Targets) error { return nil }

func (w *armedWaiter) Wait(ctx context.Context, _ time.Time) (wake.Wake, error) {
	if err := ctx.Err(); err != nil {
		return wake.Wake{}, err
	}
	w.waits++
	if w.waits <= len(w.steps) {
		return w.steps[w.waits-1](), nil
	}
	if w.waits > maxWavesBeforeA && w.over != nil {
		w.over()
	}
	return wake.Wake{Deadline: true}, nil
}

func TestWaveWatch_ANewArmReplaysNothingAndNeverPrintsARecordTwice(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	if err := p.store().Save(wave.Record{Number: 82, RunID: "r82", CycleFloor: 1836, PID: watchedLoopPID, LogPath: p.loopLog("r82", watchedLoopPID), StartedAt: waveTestClock}); err != nil {
		t.Fatal(err)
	}
	seq := uint64(10)
	itemEvent := func(item reader.Item) signalcenter.Event {
		e := *item.Record.Signal
		seq++
		e.Seq = seq
		return e
	}
	appendEvents(t, p.root, "cycle", itemEvent(phaseDispatched(1837, "scout")))
	appendEvents(t, p.root, "loop", itemEvent(laneLaunched("lane 1")))
	h := newWaveHarness()
	h.alive[watchedLoopPID] = true
	waiter := &armedWaiter{
		steps: []func() wake.Wake{
			func() wake.Wake {
				appendEvents(t, p.root, "cycle", itemEvent(phaseDispatched(1837, "build")))
				return wake.Wake{Changed: true}
			},
			func() wake.Wake { return wake.Wake{Deadline: true} },
			func() wake.Wake {
				appendEvents(t, p.root, "loop", itemEvent(loopExited(watchedLoopPID)))
				return wake.Wake{Changed: true}
			},
		},
		over: func() { h.alive[watchedLoopPID] = false },
	}
	env := h.env(p.root)
	env.openEvents = func(evolveDir string) (eventSource, error) {
		return openWaveEventsWith(func(*os.File) (reader.Waiter, error) { return waiter, nil }, evolveDir)
	}

	rc := runWaveWith(env, []string{"watch", "--project-root", p.root}, &h.stdout, &h.stderr)

	want := "wave 82: cycle 1837: phase build\nwave 82: loop: exit\n"
	if rc != 0 || h.stdout.String() != want {
		t.Errorf("rc %d stdout:\n%s\nwant:\n%s\nstderr %q", rc, h.stdout.String(), want, h.stderr.String())
	}
	if h.sleeps != 0 || waiter.waits != 3 {
		t.Errorf("sleeps %d waits %d, want 0 sleeps and 3 kernel waits", h.sleeps, waiter.waits)
	}
}
