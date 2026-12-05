package signalcenter

import (
	"reflect"
	"testing"
	"time"
)

func TestLockQueue_FieldsNameThePositionAndTheQueueLength(t *testing.T) {
	t.Parallel()
	want := map[string]string{"position": "2", "queue_len": "5"}
	if got := (LockQueue{Position: 2, QueueLen: 5}).Fields(); !reflect.DeepEqual(got, want) {
		t.Errorf("fields = %v, want %v", got, want)
	}
}

func TestLockOutcome_OnlyAcquiredIsInfoAndEveryOtherOutcomeWarns(t *testing.T) {
	t.Parallel()
	cases := map[LockOutcome]Severity{LockAcquired: SeverityInfo, LockAbandoned: SeverityWarn, LockUnserialized: SeverityWarn}
	for outcome, want := range cases {
		if got := outcome.Severity(); got != want {
			t.Errorf("%s: severity = %s, want %s", outcome, got, want)
		}
	}
	if LockAcquired != "acquired" || LockAbandoned != "abandoned" || LockUnserialized != "unserialized" {
		t.Errorf("the outcome words changed: %s %s %s", LockAcquired, LockAbandoned, LockUnserialized)
	}
}

func TestLockWaitEvent_TheWholeEventIsPinnedWithAndWithoutQueueGateAndTokens(t *testing.T) {
	t.Parallel()
	base := LockWait{Cycle: 9, RunID: "run-1", Source: "build-floor", Waited: 1500 * time.Millisecond, Outcome: LockAbandoned}
	cases := []struct {
		name   string
		wait   func(LockWait) LockWait
		sev    Severity
		phase  string
		origin string
		reason string
		fields map[string]string
	}{
		{"bare", func(w LockWait) LockWait { return w }, SeverityWarn, "", "",
			"build-floor waited 1.5s at the host verification lock: abandoned",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "abandoned"}},
		{"full", func(w LockWait) LockWait {
			w.Phase, w.Origin, w.Gate, w.Tokens, w.Queue, w.Outcome = "audit", "Gates.IntegrationTier", "integration_tier", 4, &LockQueue{Position: 2, QueueLen: 3}, LockAcquired
			return w
		}, SeverityInfo, "audit", "Gates.IntegrationTier",
			"build-floor waited 1.5s at the host verification lock: acquired",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "acquired", "position": "2", "queue_len": "3", "gate": "integration_tier", "tokens": "4"}},
		{"queue at zero is still reported", func(w LockWait) LockWait { w.Queue = &LockQueue{}; return w }, SeverityWarn, "", "",
			"build-floor waited 1.5s at the host verification lock: abandoned",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "abandoned", "position": "0", "queue_len": "0"}},
		{"a wait below a millisecond rounds in the reason and truncates in wait_ms", func(w LockWait) LockWait { w.Waited = 1500*time.Millisecond + 600*time.Microsecond; return w }, SeverityWarn, "", "",
			"build-floor waited 1.501s at the host verification lock: abandoned",
			map[string]string{"source": "build-floor", "wait_ms": "1500", "outcome": "abandoned"}},
	}
	for _, c := range cases {
		want := Event{Cycle: 9, RunID: "run-1", Phase: c.phase, Module: ModuleHost, Origin: c.origin, Kind: KindLoopWarning,
			Code: CodeHostVerifyLockWait, Severity: c.sev, Reason: c.reason, Fields: c.fields}
		if got := c.wait(base).Event(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: event drifted\n got %+v\nwant %+v", c.name, got, want)
		}
	}
}
