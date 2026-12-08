package main

import (
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func sourcedLockWait(pid int, seq uint64, code signalcenter.Code, source string, at time.Time, waitMS string) signalcenter.Event {
	return signalcenter.Event{
		PID: pid, Seq: seq, Cycle: 0, TS: at.Format(time.RFC3339Nano), Code: code,
		Fields: map[string]string{"source": source, "wait_ms": waitMS, "outcome": "acquired"},
	}
}

func TestWaveLockTally_ExcludesTheRetakeRowsOfTheIntegrationTierLock(t *testing.T) {
	t.Parallel()
	start := hostBase
	end := start.Add(4 * time.Hour)
	cur := wave.Record{Number: 1, RunID: "r1", CycleFloor: 5, StartedAt: start, EndedAt: &end}
	at := start.Add(time.Hour)
	global := []signalcenter.Event{
		sourcedLockWait(70001, 1, signalcenter.CodeHostVerifyLockWait, "build-floor", at, "1000"),
		sourcedLockWait(70002, 2, signalcenter.CodeHostVerifyLockWait, "build-floor-retake", at, "480000"),
		sourcedLockWait(70003, 3, signalcenter.Code("HOST_TIER_LOCK_WAIT"), "build-floor-retake", at, "960000"),
	}

	tally := waveLockTally(t.TempDir(), cur, global)

	if tally.allMS != 1000 || tally.gateMS != 1000 {
		t.Errorf("allMS = %d, gateMS = %d, want 1000 and 1000: a wait on the integration-tier lock of a build-floor retake is not a wait at the host verification lock", tally.allMS, tally.gateMS)
	}
}

func TestWaveLockTally_ExcludesARetakeRowOfARunLogAndKeepsTheFloorRowOfTheSameCycle(t *testing.T) {
	t.Parallel()
	evolveDir := t.TempDir()
	start := hostBase
	end := start.Add(4 * time.Hour)
	cur := wave.Record{Number: 1, RunID: "r1", CycleFloor: 5, StartedAt: start, EndedAt: &end}
	writeRunWait(t, evolveDir, 7, start.Add(time.Minute), 2000)
	retake := sourcedLockWait(80001, 9, signalcenter.CodeHostVerifyLockWait, "build-floor-retake", start.Add(time.Minute), "600000")
	retake.Cycle = 7

	tally := waveLockTally(evolveDir, cur, []signalcenter.Event{retake})

	if tally.allMS != 2000 {
		t.Errorf("allMS = %d, want 2000: only the floor wait of cycle 7 counts, not its retake wait", tally.allMS)
	}
}

func TestVerifyLockWaitMS_CountsOnlyAPositiveWaitOfTheHostVerificationLock(t *testing.T) {
	t.Parallel()
	at := hostBase
	cases := []struct {
		name   string
		event  signalcenter.Event
		wantMS int64
		wantOK bool
	}{
		{"floor wait", sourcedLockWait(1, 1, signalcenter.CodeHostVerifyLockWait, "build-floor", at, "1000"), 1000, true},
		{"retake wait", sourcedLockWait(1, 2, signalcenter.CodeHostVerifyLockWait, floorRetakeLockSource, at, "1000"), 0, false},
		{"other code", sourcedLockWait(1, 3, signalcenter.Code("HOST_TIER_LOCK_WAIT"), "build-floor", at, "1000"), 0, false},
		{"unparsable wait", sourcedLockWait(1, 4, signalcenter.CodeHostVerifyLockWait, "build-floor", at, "x"), 0, false},
		{"zero wait", sourcedLockWait(1, 5, signalcenter.CodeHostVerifyLockWait, "build-floor", at, "0"), 0, false},
	}
	for _, c := range cases {
		ms, ok := verifyLockWaitMS(c.event)
		if ok && ms != c.wantMS {
			t.Errorf("%s: ms = %d, want %d", c.name, ms, c.wantMS)
		}
		if ok != c.wantOK {
			t.Errorf("%s: ok = %v, want %v", c.name, ok, c.wantOK)
		}
	}
}
