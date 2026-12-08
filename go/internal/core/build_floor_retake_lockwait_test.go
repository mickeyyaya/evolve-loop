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

const wantTierLockWaitCode = signalcenter.Code("HOST_TIER_LOCK_WAIT")

func tierLockWaits(c *signalcenter.Center) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if e.Code == wantTierLockWaitCode {
			out = append(out, e)
		}
	}
	return out
}

func hostLockWaits(c *signalcenter.Center) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if e.Code == signalcenter.CodeHostVerifyLockWait {
			out = append(out, e)
		}
	}
	return out
}

func retakeThatWaitsOnTheTierLock(t *testing.T) *signalcenter.Center {
	t.Helper()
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
	return signals
}

func TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime(t *testing.T) {
	waits := tierLockWaits(retakeThatWaitsOnTheTierLock(t))
	if len(waits) != 1 {
		t.Fatalf("want one %s event carrying the wait time, got %d", wantTierLockWaitCode, len(waits))
	}
	if ms, err := strconv.ParseInt(waits[0].Fields["wait_ms"], 10, 64); err != nil || ms < 25 {
		t.Errorf("wait_ms = %q, want a time of at least 25 ms for a 50 ms wait", waits[0].Fields["wait_ms"])
	}
}

func TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsATierLockWaitNotAHostVerifyLockWait(t *testing.T) {
	signals := retakeThatWaitsOnTheTierLock(t)
	if host := hostLockWaits(signals); len(host) != 0 {
		t.Fatalf("the retake claims the integration-tier lock, not the host verification lock, so it must emit no %s: %+v", signalcenter.CodeHostVerifyLockWait, host)
	}
	waits := tierLockWaits(signals)
	if len(waits) != 1 {
		t.Fatalf("want one %s event for the retake that waited on the integration-tier lock, got %d", wantTierLockWaitCode, len(waits))
	}
	if got := waits[0].Fields["source"]; got != "build-floor-retake" {
		t.Errorf("source = %q, want build-floor-retake", got)
	}
	if got := waits[0].Fields["outcome"]; got != "unserialized" {
		t.Errorf("outcome = %q, want unserialized (the lock never came)", got)
	}
}

func TestAcquireFloorRetakeLock_AWaitThatEndsWithTheLockHandedOverIsSignalledAsAnAcquiredTierLockWait(t *testing.T) {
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

	if host := hostLockWaits(signals); len(host) != 0 {
		t.Fatalf("an acquired tier lock must emit no %s: %+v", signalcenter.CodeHostVerifyLockWait, host)
	}
	waits := tierLockWaits(signals)
	if len(waits) != 1 {
		t.Fatalf("want one %s event, got %d", wantTierLockWaitCode, len(waits))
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

	if waits := append(hostLockWaits(signals), tierLockWaits(signals)...); len(waits) != 0 {
		t.Errorf("a free lock must report no wait, got %+v", waits)
	}
}
