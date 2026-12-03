package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
)

func shortPlaneWriteLockWait(t *testing.T) {
	t.Helper()
	before := planeWriteLockWait
	planeWriteLockWait = 100 * time.Millisecond
	t.Cleanup(func() { planeWriteLockWait = before })
}

func holdPlaneLock(t *testing.T, root string) {
	t.Helper()
	release, err := flock.Lock(flock.ShipLockPath(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
}

func TestSyncMain_AQuarantineMoveRecordWaitsForThePlaneLockAndRefusesOnTimeout(t *testing.T) {
	repo, _ := smInitRepoWithRemote(t)
	item := filepath.Join(repo, ".evolve", "inbox", "moved.json")
	quarantined := filepath.Join(repo, ".evolve", "inbox", "quarantine", "moved.json")
	if err := os.MkdirAll(filepath.Dir(item), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(item, []byte(`{"id":"moved","weight":0.5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	smGit(t, repo, "add", "-f", ".evolve/inbox")
	smGit(t, repo, "commit", "-q", "-m", "inbox")
	if err := os.MkdirAll(filepath.Dir(quarantined), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(item, quarantined); err != nil {
		t.Fatal(err)
	}
	headBefore := smHead(t, repo)
	shortPlaneWriteLockWait(t)
	holdPlaneLock(t, repo)

	var out, errb bytes.Buffer
	code := runSyncMain([]string{"--project-root", repo}, nil, &out, &errb)

	if code != 1 || !strings.Contains(errb.String(), "recording the loop's quarantine moves failed") || !strings.Contains(errb.String(), flockDeadlineText) {
		t.Errorf("sync-main = %d (stderr %q), want exit 1 with the lock deadline", code, errb.String())
	}
	if got := smHead(t, repo); got != headBefore {
		t.Errorf("HEAD moved from %s to %s: the move record needs the plane lock", headBefore, got)
	}
}

func TestSyncMain_TheStampCommitWaitsForThePlaneLockAndRefusesOnTimeout(t *testing.T) {
	repo, bare, item := smStampedPlane(t)
	smOriginWrites(t, bare, ".evolve/inbox/z.json", `{"id":"z","weight":0.5}`)
	if err := os.WriteFile(item, []byte(`{"id":"x","weight":0.5,"route":"console-manual"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	headBefore := smHead(t, repo)
	shortPlaneWriteLockWait(t)
	holdPlaneLock(t, repo)

	var out, errb bytes.Buffer
	code := runSyncMain([]string{"--project-root", repo}, nil, &out, &errb)

	if code == 0 || !strings.Contains(errb.String(), "landing the loop's inbox stamps failed") || !strings.Contains(errb.String(), flockDeadlineText) {
		t.Errorf("sync-main = %d (stderr %q), want a refusal with the lock deadline", code, errb.String())
	}
	if got := smHead(t, repo); got != headBefore {
		t.Errorf("HEAD moved from %s to %s: the stamp commit needs the plane lock", headBefore, got)
	}
}

func TestSyncMain_TheReplayCommitWaitsForThePlaneLockAndCommitsNothing(t *testing.T) {
	repo, bare, item := smStampedPlane(t)
	smOriginWrites(t, bare, ".evolve/inbox/x.json", `{"id":"x","weight":0.9}`)
	if err := os.WriteFile(item, []byte(`{"id":"x","weight":0.5,"route":"console-manual"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	shortPlaneWriteLockWait(t)
	holdPlaneLock(t, repo)

	var out, errb bytes.Buffer
	code := runSyncMain([]string{"--project-root", repo}, nil, &out, &errb)

	if code != 1 || !strings.Contains(errb.String(), "replaying the loop's inbox stamps onto origin's edits failed") || !strings.Contains(errb.String(), flockDeadlineText) {
		t.Errorf("sync-main = %d (stderr %q), want exit 1 with the lock deadline", code, errb.String())
	}
	if log := smGit(t, repo, "log", "--format=%s"); strings.Contains(log, "replayed") {
		t.Errorf("a replay commit landed without the plane lock: %s", log)
	}
}

func TestPlaneWriteLockWithin_ACancelledContextEndsTheWaitAndLeaksNoLock(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	holder, err := flock.Lock(flock.ShipLockPath(root))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	freeAtSettle := make(chan bool, 1)
	onSettled := func() {
		release, held, err := flock.TryLock(flock.ShipLockPath(root))
		if err == nil && !held {
			release()
		}
		freeAtSettle <- err == nil && !held
	}

	start := time.Now()
	_, err = planeWriteLockWithin(root, time.Minute, onSettled)(ctx)
	if !errors.Is(err, context.Canceled) || time.Since(start) > 10*time.Second {
		t.Fatalf("err = %v after %s, want context.Canceled well before the wait", err, time.Since(start))
	}
	holder()
	select {
	case free := <-freeAtSettle:
		if !free {
			t.Fatal("the abandoned wait settled while it still held the lock")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the abandoned wait never settled after the holder released the lock")
	}
}

var flockDeadlineText = "lock deadline passed"
