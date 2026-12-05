package signalcenter

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLockCaller_OnlyAnEmptyCallerAndTheGateCountAsTheGateClass(t *testing.T) {
	t.Parallel()
	cases := map[LockCaller]bool{
		"": true, LockCallerGate: true, LockCallerBeforeClose: false, LockCallerSeat: false, LockCallerConsole: false,
	}
	for caller, want := range cases {
		if got := caller.IsGate(); got != want {
			t.Errorf("caller %q: IsGate = %t, want %t", caller, got, want)
		}
	}
	if LockCallerGate != "gate" || LockCallerBeforeClose != "before-close" || LockCallerSeat != "seat" || LockCallerConsole != "console" {
		t.Errorf("the caller words changed: %s %s %s %s", LockCallerGate, LockCallerBeforeClose, LockCallerSeat, LockCallerConsole)
	}
}

func TestLockWaitEvent_CallerAndTreeRideTheFieldsOnlyWhenSet(t *testing.T) {
	t.Parallel()
	base := LockWait{Source: "build-floor", Waited: time.Second, Outcome: LockAcquired}
	bare := base.Event().Fields
	if _, has := bare["caller"]; has {
		t.Errorf("a wait with no caller must carry no caller field: %v", bare)
	}
	if _, has := bare["tree"]; has {
		t.Errorf("a wait with no tree must carry no tree field: %v", bare)
	}
	base.Caller, base.Tree = LockCallerSeat, "abc123"
	got := base.Event().Fields
	if got["caller"] != "seat" || got["tree"] != "abc123" {
		t.Errorf("fields = %v, want caller seat and tree abc123", got)
	}
}

func TestNewWorkspace_AppendsEveryEventToTheSignalStreamOfThatWorkspace(t *testing.T) {
	t.Parallel()
	workspace := filepath.Join(t.TempDir(), "runs", "cycle-7")
	center := NewWorkspace(workspace)
	center.Emit(LockWait{Cycle: 7, Source: "build-floor", Waited: time.Second, Outcome: LockAcquired, Caller: LockCallerSeat}.Event())
	center.Emit(LockWait{Cycle: 0, Source: "acs-suite", Waited: time.Second, Outcome: LockAbandoned, Caller: LockCallerSeat}.Event())
	center.Flush()

	lines := readLines(t, filepath.Join(workspace, StreamFileName))
	if len(lines) != 2 {
		t.Fatalf("stream has %d lines, want 2: a cycle-less event lands in the workspace stream too", len(lines))
	}
	if lines[0].Fields["caller"] != "seat" || lines[1].Fields["outcome"] != "abandoned" {
		t.Errorf("lines = %+v, want the two seat waits in order", lines)
	}
	if lines[0].PID == 0 {
		t.Error("the stream line must carry the pid of the emitting process")
	}
}
