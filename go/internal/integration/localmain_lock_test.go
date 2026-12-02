package integration

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
)

func TestLocalMainFastForwardHoldsTheLockWhileItMerges(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")
	var timeline []string
	repo := h.console
	git := repo.Git
	repo.Git = func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "merge" {
			timeline = append(timeline, "merge")
		}
		return git(ctx, dir, stdin, args...)
	}
	lock := func(path string) (func(), error) {
		timeline = append(timeline, "lock "+path)
		return func() { timeline = append(timeline, "unlock") }, nil
	}

	if err := (LocalMain{Repo: repo, Lock: lock}).FastForward(context.Background(), tip); err != nil {
		t.Fatal(err)
	}

	plane, err := filepath.EvalSymlinks(h.g.Dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"lock " + flock.ShipLockPath(plane), "merge", "unlock"}
	if strings.Join(timeline, "|") != strings.Join(want, "|") {
		t.Errorf("timeline %q, want %q: the lock must be held across the merge", timeline, want)
	}
}

func TestLocalMainFastForwardTurnsASelfHeldPlaneLockIntoATypedError(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")
	hold, err := flock.Lock(flock.ShipLockPath(h.g.Dir))
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	done := make(chan error, 1)
	go func() {
		done <- LocalMain{Repo: h.console, LockWait: 100 * time.Millisecond}.FastForward(context.Background(), tip)
	}()

	select {
	case err := <-done:
		if !errors.Is(err, flock.ErrLockDeadline) {
			t.Errorf("err = %v, want it to wrap flock.ErrLockDeadline", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("FastForward hangs on a plane lock that the same process holds")
	}
	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); got != h.base {
		t.Errorf("main = %s, want it unmoved at %s", got, h.base)
	}
}

func TestLocalMainFastForwardWaitsForTheShipLockOfThePlane(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")
	hold, err := flock.Lock(flock.ShipLockPath(h.g.Dir))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- LocalMain{Repo: h.console}.FastForward(context.Background(), tip) }()

	select {
	case err := <-done:
		hold()
		t.Fatalf("FastForward finished while the ship lock of the plane was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); got != h.base {
		hold()
		t.Fatalf("main = %s while the lock was held, want it unmoved at %s", got, h.base)
	}
	hold()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("FastForward after the release: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("FastForward never ran after the lock was released")
	}
	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); got != tip {
		t.Errorf("main = %s, want %s", got, tip)
	}
}
