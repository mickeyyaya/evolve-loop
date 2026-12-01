package acssuite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

type suiteLockResult struct {
	release func()
	share   int
	err     error
}

func acquireSuiteLockAsync(opts Options) <-chan suiteLockResult {
	done := make(chan suiteLockResult, 1)
	go func() {
		release, share, err := acquireSuiteLock(opts)
		done <- suiteLockResult{release, share, err}
	}()
	return done
}

func TestAcquireSuiteLock_BehindAHeldLockWaitsInTheQueueNeverRunsUnserializedAndRecordsNoEvent(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "runs", "cycle-7"), 0o755); err != nil {
		t.Fatal(err)
	}
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got suiteLockResult
	stderr := captureStderrF4(t, func() {
		done := acquireSuiteLockAsync(Options{Root: root, ProjectRoot: root, Cycle: 7, LockLongWaitAfter: 100 * time.Millisecond})
		select {
		case early := <-done:
			t.Errorf("the suite returned (err %v) while the lock was held; a waiter must wait for its turn", early.err)
			hold()
			return
		case <-time.After(1200 * time.Millisecond):
		}
		hold()
		select {
		case got = <-done:
		case <-time.After(10 * time.Second):
			t.Error("the suite never got the lock after the holder released")
		}
	})
	if got.err != nil || got.release == nil {
		t.Fatalf("err = %v, release set = %t, want the lock granted at the release", got.err, got.release != nil)
	}
	defer got.release()

	if got.share != lanebudget.ShareFor(true) {
		t.Errorf("share = %d, want the holder share %d: a queued suite that got its turn holds the lock", got.share, lanebudget.ShareFor(true))
	}
	if !strings.Contains(stderr, "keeps its place in the queue") {
		t.Errorf("stderr = %q, want the long-wait WARN, which proves the suite passed its long-wait mark to the lock", stderr)
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "runs", "cycle-7", "abnormal-events.jsonl")); !os.IsNotExist(err) {
		t.Errorf("abnormal events stat = %v, want none: a long queue is not a fault", err)
	}
}

func TestAcquireSuiteLock_AContextThatEndsInTheQueueIsAnErrorAndNoRun(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "runs", "cycle-7"), 0o755); err != nil {
		t.Fatal(err)
	}
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	var got suiteLockResult
	captureStderrF4(t, func() {
		got = <-acquireSuiteLockAsync(Options{Root: root, ProjectRoot: root, Cycle: 7, Context: ctx})
	})

	if got.err == nil || got.release != nil {
		t.Fatalf("err = %v, release set = %t, want the context error and no release", got.err, got.release != nil)
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "runs", "cycle-7", "abnormal-events.jsonl")); !os.IsNotExist(err) {
		t.Errorf("abnormal events stat = %v, want none for an ended context", err)
	}
}

func TestRun_AContextThatEndsInTheQueueStartsNoGoTestAndReturnsTheError(t *testing.T) {
	bin, logDir := t.TempDir(), t.TempDir()
	log := filepath.Join(logDir, "go-test.log")
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(strings.Replace(fakeGoScript, "LOGFILE", "\""+log+"\"", 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	root := t.TempDir()
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	var runErr error
	captureStderrF4(t, func() {
		_, runErr = Run(Options{Root: root, ProjectRoot: root, Cycle: 7, Context: ctx})
	})

	if !errors.Is(runErr, context.DeadlineExceeded) {
		t.Errorf("Run err = %v, want an error that wraps the ended context", runErr)
	}
	if _, err := os.Stat(log); !os.IsNotExist(err) {
		t.Errorf("go log stat = %v, want no go test started", err)
	}
}

func TestAcquireSuiteLock_TheHolderRecordNamesTheSuiteAndTheCycle(t *testing.T) {
	root := t.TempDir()

	release, _, err := acquireSuiteLock(Options{Root: root, ProjectRoot: root, Cycle: 7})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	lock, _ := verifylock.LockPath(root)
	raw, _ := os.ReadFile(lock)

	if !strings.Contains(string(raw), `"source":"acs-suite"`) || !strings.Contains(string(raw), `"cycle":7`) {
		t.Errorf("holder record = %q, want source acs-suite and cycle 7", raw)
	}
}
