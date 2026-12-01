package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

type coverRunResult struct {
	profile string
	status  int
}

const lockMarkerTest = "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMarksTheLockRecord(t *testing.T) {\n\traw, err := os.ReadFile(\"../../.evolve/evolve-verify.lock\")\n\tif err != nil {\n\t\tt.Fatal(err)\n\t}\n\tif err := os.WriteFile(\"../ran.marker\", raw, 0o644); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n"

func lockMarkerFixture(t *testing.T, root string) (moduleDir, marker string) {
	t.Helper()
	moduleDir = filepath.Join(root, "go")
	writeCoverFixture(t, moduleDir)
	if err := os.WriteFile(filepath.Join(moduleDir, "p", "p_test.go"), []byte(lockMarkerTest), 0o644); err != nil {
		t.Fatal(err)
	}
	return moduleDir, filepath.Join(moduleDir, "ran.marker")
}

func scopedCoverProfileAsync(ctx context.Context, in ReviewInput, moduleDir string) <-chan coverRunResult {
	done := make(chan coverRunResult, 1)
	go func() {
		profile, _, status, _ := scopedCoverProfile(ctx, in, moduleDir, []string{"./p"}, nil)
		done <- coverRunResult{profile, status}
	}()
	return done
}

func TestScopedCoverProfile_BehindAHeldLockWaitsInTheQueueStartsNoGoTestAndRecordsNoAbnormalEvent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	moduleDir, probe := lockMarkerFixture(t, root)
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	stderr := &injectedStderr{}
	in := ReviewInput{Cycle: 7, Workspace: t.TempDir(), Stderr: stderr, LockLongWaitAfter: 100 * time.Millisecond}
	done := scopedCoverProfileAsync(context.Background(), in, moduleDir)

	waitUntil(t, "the long-wait WARN", func() bool { return strings.Contains(stderr.String(), "keeps its place in the queue") })
	if _, err := os.Stat(probe); !os.IsNotExist(err) {
		t.Fatalf("a go test started while another lane held the lock (probe stat %v)", err)
	}
	hold()
	var got coverRunResult
	select {
	case got = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the floor never ran after the holder released")
	}
	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(got.profile)) })

	if got.status != coverStatusOK {
		t.Errorf("status = %d, want coverStatusOK after the release", got.status)
	}
	if _, err := os.Stat(filepath.Join(in.Workspace, "abnormal-events.jsonl")); !os.IsNotExist(err) {
		t.Errorf("abnormal events stat = %v, want none: a long queue is not a fault", err)
	}
	raw, _ := os.ReadFile(probe)
	if !strings.Contains(string(raw), `"source":"build-floor"`) || !strings.Contains(string(raw), `"cycle":7`) {
		t.Errorf("holder record seen by the go test = %q, want source build-floor and cycle 7", raw)
	}
}

func TestScopedCoverProfile_AContextThatEndsInTheQueueIsAPlumbingErrorStartsNoGoTestAndLeavesNoTicket(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	moduleDir, probe := lockMarkerFixture(t, root)
	lock, _ := verifylock.LockPath(root)
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	center := signalcenter.New()
	in := ReviewInput{Cycle: 7, Workspace: t.TempDir(), Stderr: &injectedStderr{}, Signals: center}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	got := <-scopedCoverProfileAsync(ctx, in, moduleDir)

	if got.status != coverStatusPlumbingError {
		t.Errorf("status = %d, want coverStatusPlumbingError (%d)", got.status, coverStatusPlumbingError)
	}
	if _, err := os.Stat(probe); !os.IsNotExist(err) {
		t.Errorf("a go test started with an ended context (probe stat %v)", err)
	}
	queue, _ := os.ReadDir(filepath.Join(filepath.Dir(lock), "evolve-verify.queue"))
	if len(queue) != 0 {
		t.Errorf("tickets left in the queue: %d", len(queue))
	}
	var outcomes []string
	for _, e := range center.Recent() {
		if e.Code == signalcenter.CodeHostVerifyLockWait {
			outcomes = append(outcomes, e.Fields["outcome"])
		}
	}
	if len(outcomes) != 1 || outcomes[0] != "abandoned" {
		t.Errorf("wait outcomes = %v, want exactly [abandoned]", outcomes)
	}
	if _, err := os.Stat(filepath.Join(in.Workspace, "abnormal-events.jsonl")); !os.IsNotExist(err) {
		t.Errorf("abnormal events stat = %v, want none for an ended context", err)
	}
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func writeCoverFixture(t *testing.T, moduleDir string) {
	t.Helper()
	files := map[string]string{
		"go.mod":      "module example.com/coverfixture\n\ngo 1.23\n",
		"p/p.go":      "package p\n\nfunc One() int { return 1 }\n",
		"p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"one\")\n\t}\n}\n",
	}
	for name, body := range files {
		path := filepath.Join(moduleDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
