package verifylock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestAcquireClaim_TheHolderRecordCarriesTheClaimedSourceAndCycle(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")

	grant, err := AcquireClaim(context.Background(), lockPath, nil, Claim{Source: "build-floor", Cycle: 2741})
	if err != nil {
		t.Fatal(err)
	}
	defer grant.Release()
	rec, ok := readHolder(lockPath)

	if !ok || rec.Source != "build-floor" || rec.Cycle != 2741 || rec.PID != os.Getpid() {
		t.Errorf("record = %+v (found %t), want this pid, source build-floor and cycle 2741", rec, ok)
	}
}

func TestAcquireClaim_TheEntryStandingNamesThePositionAndTheQueueLength(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first := acquireAsync(ctx, lockPath, nil)
	waitFor(t, "the first ticket", func() bool { return len(queueEntries(lockPath)) == 1 })
	type result struct {
		grant Grant
		err   error
	}
	second := make(chan result, 1)
	go func() {
		g, err := AcquireClaim(ctx, lockPath, nil, Claim{Source: "acs-suite"})
		second <- result{g, err}
	}()
	waitFor(t, "the second ticket", func() bool { return len(queueEntries(lockPath)) == 2 })

	hold()
	awaitGrant(t, first, 5*time.Second)()
	got := <-second
	if got.err != nil {
		t.Fatal(got.err)
	}
	got.grant.Release()

	if got.grant.Entry.Position != 2 || got.grant.Entry.QueueLen != 2 {
		t.Errorf("entry = %+v, want position 2 of 2", got.grant.Entry)
	}
}

func TestAcquireClaim_AWaiterPastTheLongWaitMarkReportsOnceKeepsItsPlaceAndStillGetsTheLock(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	release, err := AcquireClaim(context.Background(), lockPath, nil, Claim{Source: "acs-suite", Cycle: 9})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var seen []Standing
	warn := &syncBuffer{}
	done := make(chan Grant, 1)
	go func() {
		g, _ := AcquireClaim(context.Background(), lockPath, warn, Claim{
			Source: "build-floor", LongWaitAfter: 100 * time.Millisecond,
			OnLongWait: func(s Standing) { mu.Lock(); seen = append(seen, s); mu.Unlock() },
		})
		done <- g
	}()
	waitFor(t, "the long-wait warn", func() bool { return strings.Contains(warn.String(), "keeps its place in the queue") })
	pastTheMark := time.Now().Add(200 * time.Millisecond)
	waitFor(t, "200ms more of waiting past the mark", func() bool { return time.Now().After(pastTheMark) })

	release.Release()
	var g Grant
	select {
	case g = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter never got the lock after the holder released")
	}
	g.Release()

	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 1 {
		t.Fatalf("OnLongWait ran %d times, want exactly 1", len(seen))
	}
	s := seen[0]
	if s.Position != 1 || s.QueueLen != 1 || s.HolderPID != os.Getpid() || s.HolderSource != "acs-suite" || s.HolderCycle != 9 || s.Waited < 100*time.Millisecond {
		t.Errorf("standing = %+v, want position 1 of 1, this holder pid, source acs-suite, cycle 9, a wait of 100ms or more", s)
	}
}

func TestAcquireClaim_ALongWaitWithoutAQueueOrAHolderRecordNamesNeitherAPositionNorAHolder(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	if err := os.WriteFile(queueDirFor(lockPath), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	if err := flock(int(raw.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	warn := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var seen []Standing
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = AcquireClaim(ctx, lockPath, warn, Claim{LongWaitAfter: 50 * time.Millisecond, OnLongWait: func(s Standing) { mu.Lock(); seen = append(seen, s); mu.Unlock() }})
	}()
	waitFor(t, "the long-wait warn", func() bool { return strings.Contains(warn.String(), "keeps its place in the queue") })
	cancel()
	<-done

	line := warn.String()
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(line, "queue position") || strings.Contains(line, "holder ") || len(seen) != 1 || seen[0].Position != 0 || seen[0].HolderPID != 0 {
		t.Errorf("warn = %q, standings = %+v, want no position and no holder named", line, seen)
	}
}

func TestAcquireClaim_ACancelledWaiterReturnsItsFinalStandingAndPrintsTheAbandonLine(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	warn := &syncBuffer{}

	grant, err := AcquireClaim(ctx, lockPath, warn, Claim{Source: "build-floor"})

	if err == nil || grant.Release != nil {
		t.Fatalf("err = %v, release set = %t, want the context error and no release", err, grant.Release != nil)
	}
	if grant.Final.Position != 1 || grant.Final.QueueLen != 1 || grant.Final.Waited < 100*time.Millisecond {
		t.Errorf("final = %+v, want position 1 of 1 and a wait near 150ms", grant.Final)
	}
	if !strings.Contains(warn.String(), "the context of the caller ended at queue position 1 of 1") || !strings.Contains(warn.String(), "so the caller did not get the lock") {
		t.Errorf("warn = %q, want the abandon line", warn.String())
	}
	if left := queueEntries(lockPath); len(left) != 0 {
		t.Errorf("tickets left: %v", left)
	}
}

func TestAcquireClaim_ASecondContextEndWithoutAQueueNamesNoPosition(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	if err := os.WriteFile(queueDirFor(lockPath), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	hold := mustAcquire(t, lockPath)
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	warn := &syncBuffer{}

	_, err := AcquireClaim(ctx, lockPath, warn, Claim{})

	if err == nil || !strings.Contains(warn.String(), "the context of the caller ended after a wait of") || strings.Contains(warn.String(), "queue position") {
		t.Errorf("err = %v, warn = %q, want the unordered abandon line without a position", err, warn.String())
	}
}

func TestAcquireClaim_AnEndedContextInTheQueueIsErrAbandonedAndKeepsTheContextError(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := AcquireClaim(ctx, lockPath, nil, Claim{})

	if !errors.Is(err, ErrAbandoned) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want ErrAbandoned wrapping the context error", err)
	}
}

func TestAcquireClaim_AnUnusableLockIsNotErrAbandonedEvenWithAnEndedContext(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	if err := os.MkdirAll(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := AcquireClaim(ctx, lockPath, nil, Claim{})

	if err == nil || errors.Is(err, ErrAbandoned) {
		t.Errorf("err = %v, want a lock failure that is not ErrAbandoned", err)
	}
}

func TestHolderLine_ADeclaredSourceIsNamedAndAnEmptySourceIsLeftOut(t *testing.T) {
	named := holderLine(Standing{HolderPID: 42, HolderSource: "build-floor", HolderCycle: 7, HeldFor: time.Minute})
	if named != "; holder build-floor cycle 7 pid 42 for 1m0s" {
		t.Errorf("named holder line = %q", named)
	}
	bare := holderLine(Standing{HolderPID: 42, HeldFor: time.Minute})
	if bare != "; holder pid 42 for 1m0s" {
		t.Errorf("bare holder line = %q, want no empty source and no cycle 0", bare)
	}
	if none := holderLine(Standing{}); none != "" {
		t.Errorf("no holder line = %q, want empty", none)
	}
}

func TestClaimLongWaitMark_AZeroClaimUsesTheDefaultAndASetClaimKeepsItsOwn(t *testing.T) {
	if got := (Claim{}).longWaitMark(); got != DefaultLongWaitAfter {
		t.Errorf("zero claim mark = %s, want %s", got, DefaultLongWaitAfter)
	}
	if got := (Claim{LongWaitAfter: 5 * time.Millisecond}).longWaitMark(); got != 5*time.Millisecond {
		t.Errorf("set claim mark = %s, want 5ms", got)
	}
}
