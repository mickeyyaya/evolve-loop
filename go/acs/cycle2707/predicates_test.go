//go:build acs

// Package cycle2707 holds the predicates of the console full-suite slot: a second full suite of the console is refused while a wave runs.
package cycle2707

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	ruleText     = "at most 1 console full suite"
	pollSteps    = 300
	pollInterval = 50 * time.Millisecond
	goMod        = "module holdsuite\n\ngo 1.21\n"
	holdTest     = `package hold

import (
	"os"
	"testing"
	"time"
)

func TestHold(t *testing.T) {
	log, err := os.OpenFile("runs.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	log.WriteString("run\n")
	log.Close()
	os.WriteFile("started", nil, 0o644)
	for i := 0; i < 600; i++ {
		if _, err := os.Stat("release"); err == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("never released")
}
`
)

var (
	buildOnce sync.Once
	binary    string
	buildErr  string
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2707-bin-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		binary = filepath.Join(dir, "evolve")
		_, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", binary, "./cmd/evolve")
		if code != 0 {
			buildErr = "go build ./cmd/evolve exited " + strconv.Itoa(code) + ": " + stderr
		}
	})
	if buildErr != "" {
		t.Fatalf("RED: %s", buildErr)
	}
	return binary
}

func suiteProject(t *testing.T) string {
	t.Helper()
	root := acsassert.SetupTempProject(t)
	goDir := filepath.Join(root, "go")
	if err := os.MkdirAll(goDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"go.mod": goMod, "hold_test.go": holdTest} {
		if err := os.WriteFile(filepath.Join(goDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func liveWave(t *testing.T, root string, ownerPID int) {
	t.Helper()
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runlease.Write(runDir, runlease.Lease{RunID: "01WAVE", OwnerPID: ownerPID}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func suiteFile(root, name string) string { return filepath.Join(root, "go", name) }

func release(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(suiteFile(root, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runLines(t *testing.T, root string) int {
	t.Helper()
	raw, err := os.ReadFile(suiteFile(root, "runs.log"))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(raw), "run\n")
}

func requestSuite(t *testing.T, root string) (string, string, int) {
	t.Helper()
	stdout, stderr, code, _ := acsassert.SubprocessOutput(evolveBinary(t), "wave", "suite", "--project-root", root)
	return stdout, stderr, code
}

type holder struct {
	pid    int
	done   chan struct{}
	stdout string
	stderr string
	code   int
}

const holderScript = `echo $$ > "$1"; exec "$2" wave suite --project-root "$3"`

func startHolder(t *testing.T, root string) *holder {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "holder.pid")
	h := &holder{done: make(chan struct{})}
	bin := evolveBinary(t)
	go func() {
		defer close(h.done)
		h.stdout, h.stderr, h.code, _ = acsassert.SubprocessOutput("sh", "-c", holderScript, "sh", pidFile, bin, root)
	}()
	t.Cleanup(func() {
		release(t, root)
		h.kill()
	})
	for i := 0; i < pollSteps; i++ {
		if raw, err := os.ReadFile(pidFile); err == nil && h.pid == 0 {
			h.pid, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		}
		if h.pid != 0 && acsassert.PathExists(suiteFile(root, "started")) {
			return h
		}
		select {
		case <-h.done:
			t.Fatalf("RED: the first full suite ended before its test started: exit=%d\n%s%s", h.code, h.stdout, h.stderr)
		default:
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("RED: the first full suite never reached its test")
	return nil
}

func (h *holder) kill() {
	if proc, err := os.FindProcess(h.pid); err == nil && h.pid != 0 {
		_ = proc.Kill()
	}
	<-h.done
}

func heldSlot(t *testing.T) (string, *holder) {
	t.Helper()
	root := suiteProject(t)
	liveWave(t, root, os.Getpid())
	return root, startHolder(t, root)
}

func TestC2707_001_SecondSuiteRefusedNamingTheHolder(t *testing.T) {
	root, holder := heldSlot(t)
	holderPID := holder.pid
	stdout, stderr, code := requestSuite(t, root)
	if code == 0 || code == -1 {
		t.Fatalf("RED: second full suite exit=%d, want a refusal\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout+stderr, strconv.Itoa(holderPID)) {
		t.Errorf("RED: refusal does not name the holder pid %d:\n%s%s", holderPID, stdout, stderr)
	}
	if got := runLines(t, root); got != 1 {
		t.Errorf("RED: the test body ran %d times, want 1: the refused request must not start a suite", got)
	}
}

func TestC2707_002_NoLiveWaveRunsTheSuite(t *testing.T) {
	root := suiteProject(t)
	release(t, root)
	stdout, stderr, code := requestSuite(t, root)
	if code != 0 {
		t.Fatalf("RED: no live wave, exit=%d, want the suite to run\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
	if got := runLines(t, root); got != 1 {
		t.Errorf("RED: the test body ran %d times, want 1", got)
	}
}

func TestC2707_003_RefusalNamesTheRuleAndTheWavePID(t *testing.T) {
	root, _ := heldSlot(t)
	stdout, stderr, code := requestSuite(t, root)
	if code == 0 || code == -1 {
		t.Fatalf("RED: second full suite exit=%d, want a refusal", code)
	}
	text := stdout + stderr
	if !strings.Contains(text, ruleText) {
		t.Errorf("RED: refusal does not state the rule %q:\n%s", ruleText, text)
	}
	if !strings.Contains(text, strconv.Itoa(os.Getpid())) {
		t.Errorf("RED: refusal does not name the wave pid %d:\n%s", os.Getpid(), text)
	}
}

func TestC2707_004_StaleLeaseOfADeadWaveIsNoWave(t *testing.T) {
	root := suiteProject(t)
	liveWave(t, root, acsassert.ExitedPID(t))
	release(t, root)
	stdout, stderr, code := requestSuite(t, root)
	if code != 0 {
		t.Fatalf("RED: the only lease has a dead owner, exit=%d, want the suite to run\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
}

func TestC2707_005_SlotOfAKilledHolderIsReclaimed(t *testing.T) {
	root, holder := heldSlot(t)
	holder.kill()
	release(t, root)
	stdout, stderr, code := requestSuite(t, root)
	if code != 0 {
		t.Fatalf("RED: the holder is dead, exit=%d, want the slot reclaimed and the suite run\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
}

func TestC2707_006_SlotIsFreeWhenTheHolderEnds(t *testing.T) {
	root := suiteProject(t)
	liveWave(t, root, os.Getpid())
	holder := startHolder(t, root)
	release(t, root)
	<-holder.done
	if holder.code != 0 {
		t.Fatalf("RED: the holder suite did not end clean: exit=%d\n%s%s", holder.code, holder.stdout, holder.stderr)
	}
	stdout, stderr, code := requestSuite(t, root)
	if code != 0 {
		t.Fatalf("RED: the holder ended, exit=%d, want the slot free\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}
}
