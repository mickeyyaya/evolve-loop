package verifylock

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/addedtests"
)

func TestAcquireProject_AWaiterBehindAHeldLockHasNoBoundOfItsOwnAndNeverRunsUnserialized(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	root := t.TempDir()
	hold, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	type result struct {
		grant Grant
		err   error
	}
	done := make(chan result, 1)
	go func() {
		g, err := AcquireProject(context.Background(), root, nil, Claim{LongWaitAfter: 50 * time.Millisecond})
		done <- result{g, err}
	}()

	select {
	case r := <-done:
		t.Fatalf("the waiter returned (err %v) while the holder still held the lock; a wait must end only at the grant or the end of its context", r.err)
	case <-time.After(500 * time.Millisecond):
	}
	hold()

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("the waiter must get the lock at the release: %v", r.err)
		}
		r.grant.Release()
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter never got the lock after the release")
	}
}

func TestAcquireProject_AFreeLockIsTakenAndReleased(t *testing.T) {
	root := t.TempDir()
	release, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatalf("a free lock must be taken: %v", err)
	}
	release()
	again, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatalf("the lock must be free again after release: %v", err)
	}
	again()
}

func TestAcquireProject_TheCallersOwnDeadlineIsTheErrorAndNamesNoBound(t *testing.T) {
	root := t.TempDir()
	hold, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err = Acquire(ctx, root, nil)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the caller's own deadline error", err)
	}
}

func TestDefaultLongWaitAfter_ReportsBeforeAHungHoldersGoTestBudgetEnds(t *testing.T) {
	hold, err := time.ParseDuration(addedtests.PackageTimeout)
	if err != nil {
		t.Fatal(err)
	}
	if DefaultLongWaitAfter != 15*time.Minute || DefaultLongWaitAfter >= hold {
		t.Errorf("DefaultLongWaitAfter = %s; it must be 15m and shorter than the %s a holder may run, so a waiter behind a hung holder says so before the hang ends", DefaultLongWaitAfter, hold)
	}
}

func TestAcquireProject_ResolvesTheLockAsAcquireDoes(t *testing.T) {
	root := t.TempDir()
	var warn bytes.Buffer

	grant, err := AcquireProject(context.Background(), root, &warn, Claim{})
	if err != nil {
		t.Fatal(err)
	}
	grant.Release()

	if !strings.Contains(warn.String(), "PER-WORKTREE") {
		t.Errorf("AcquireProject must resolve the lock exactly as Acquire does (a temp dir has no hub, so it warns PER-WORKTREE); warn = %q", warn.String())
	}
}
