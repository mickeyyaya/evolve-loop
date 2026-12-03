package core

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func hostLockWaits(c *signalcenter.Center) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if e.Code == signalcenter.CodeHostVerifyLockWait {
			out = append(out, e)
		}
	}
	return out
}

func TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime(t *testing.T) {
	prev := floorRetakeLockWait
	floorRetakeLockWait = 50 * time.Millisecond
	t.Cleanup(func() { floorRetakeLockWait = prev })
	root := t.TempDir()
	holder, held, err := flock.TryLock(ciparity.TierLockPath(root))
	if err != nil || held {
		t.Fatalf("holder TryLock = (%v, %v)", held, err)
	}
	signals := signalcenter.New()
	var stderr strings.Builder

	ReviewInput{ProjectRoot: root, Stderr: &stderr, Signals: signals}.retakeFloorRun("./q", retakeRedOutput, []string{"./q"}, func() (string, bool) { return "ok", true })
	holder()

	waits := hostLockWaits(signals)
	if len(waits) != 1 {
		t.Fatalf("want one %s event for the retake that waited on the integration-tier lock, got %d", signalcenter.CodeHostVerifyLockWait, len(waits))
	}
	if got := waits[0].Fields["source"]; got != "build-floor-retake" {
		t.Errorf("source = %q, want build-floor-retake", got)
	}
	if got := waits[0].Fields["outcome"]; got != "unserialized" {
		t.Errorf("outcome = %q, want unserialized (the lock never came)", got)
	}
	if ms, err := strconv.ParseInt(waits[0].Fields["wait_ms"], 10, 64); err != nil || ms < 25 {
		t.Errorf("wait_ms = %q, want a time of at least 25 ms for a 50 ms wait", waits[0].Fields["wait_ms"])
	}
}

func TestAcquireFloorRetakeLock_AWaitThatEndsWithTheLockHandedOverIsSignalledAsAcquired(t *testing.T) {
	prev := floorRetakeLockWait
	floorRetakeLockWait = 10 * time.Second
	t.Cleanup(func() { floorRetakeLockWait = prev })
	root := t.TempDir()
	holder, held, err := flock.TryLock(ciparity.TierLockPath(root))
	if err != nil || held {
		t.Fatalf("holder TryLock = (%v, %v)", held, err)
	}
	timer := time.AfterFunc(100*time.Millisecond, holder)
	t.Cleanup(func() { timer.Stop(); holder() })
	signals := signalcenter.New()
	var stderr strings.Builder

	release := ReviewInput{ProjectRoot: root, Stderr: &stderr, Signals: signals}.acquireFloorRetakeLock()
	release()

	waits := hostLockWaits(signals)
	if len(waits) != 1 {
		t.Fatalf("want one %s event, got %d", signalcenter.CodeHostVerifyLockWait, len(waits))
	}
	if got := waits[0].Fields["outcome"]; got != "acquired" {
		t.Errorf("outcome = %q, want acquired", got)
	}
	if strings.Contains(stderr.String(), "unserialized") {
		t.Errorf("an acquired lock must not warn of an unserialized retake: %q", stderr.String())
	}
}

func TestRetakeFloorRun_ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime(t *testing.T) {
	t.Parallel()
	signals := signalcenter.New()
	var stderr strings.Builder

	ReviewInput{ProjectRoot: t.TempDir(), Stderr: &stderr, Signals: signals}.retakeFloorRun("./q", retakeRedOutput, []string{"./q"}, func() (string, bool) { return "ok", true })

	if waits := hostLockWaits(signals); len(waits) != 0 {
		t.Errorf("a free lock must report no wait, got %+v", waits)
	}
}
