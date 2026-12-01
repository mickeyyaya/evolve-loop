package acssuite

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func makeLockUnusable(t *testing.T, root string) string {
	t.Helper()
	lock, _ := verifylock.LockPath(root)
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestAcquireSuiteLock_AnUnusableLockIsAnAbnormalEventBesideTheVerdictAndARunAtTheLaneShare(t *testing.T) {
	root := t.TempDir()
	lock := makeLockUnusable(t, root)
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "runs", "cycle-7"), 0o755); err != nil {
		t.Fatal(err)
	}

	release, share, err := acquireSuiteLock(Options{Root: root, ProjectRoot: root, Cycle: 7})
	release()
	if err != nil || share != lanebudget.ShareFor(false) {
		t.Errorf("err = %v, share = %d, want no error and the lane share %d", err, share, lanebudget.ShareFor(false))
	}

	raw, _ := os.ReadFile(filepath.Join(root, ".evolve", "runs", "cycle-7", "abnormal-events.jsonl"))
	if !strings.Contains(string(raw), `"verify-single-flight-unavailable"`) || !strings.Contains(string(raw), lock) || !strings.Contains(string(raw), `"source_phase":"acs-suite"`) {
		t.Errorf("abnormal events = %q; want the unserialized suite run recorded with the lock path %s", raw, lock)
	}
}

func TestRecordUnserializedSuite_AnAbsentRunDirectoryIsReportedAndNotCreated(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-7")

	stderr := captureStderrF4(t, func() {
		recordUnserializedSuite(Options{Root: root, ProjectRoot: root, Cycle: 7}, context.DeadlineExceeded)
	})

	if _, err := os.Stat(runDir); !os.IsNotExist(err) || !strings.Contains(stderr, "not recorded as an abnormal event") {
		t.Errorf("run dir stat = %v, stderr = %q; want no directory created and a WARN that the event was not recorded", err, stderr)
	}
}

func TestAcquireSuiteLock_AnUnusableLockWithAnEndedContextIsStillAnAbnormalEventAndARunAtTheLaneShare(t *testing.T) {
	root := t.TempDir()
	makeLockUnusable(t, root)
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "runs", "cycle-7"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	release, share, err := acquireSuiteLock(Options{Root: root, ProjectRoot: root, Cycle: 7, Context: ctx})
	if err != nil || share != lanebudget.ShareFor(false) {
		t.Fatalf("err = %v, share = %d, want no error and the lane share", err, share)
	}
	release()

	raw, _ := os.ReadFile(filepath.Join(root, ".evolve", "runs", "cycle-7", "abnormal-events.jsonl"))
	if !strings.Contains(string(raw), `"verify-single-flight-unavailable"`) {
		t.Errorf("abnormal events = %q; want the unserialized run recorded", raw)
	}
}
