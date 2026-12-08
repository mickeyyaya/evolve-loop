package verifylock

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestCallerOf_ReadsTheTagThatWithCallerWrites(t *testing.T) {
	t.Parallel()
	for _, caller := range []signalcenter.LockCaller{signalcenter.LockCallerBeforeClose, signalcenter.LockCallerSeat, signalcenter.LockCallerConsole, signalcenter.LockCallerGate} {
		if got := CallerOf(WithCaller(context.Background(), caller, "t")); got != caller {
			t.Errorf("CallerOf = %q, want %q", got, caller)
		}
	}
}

func TestCallerOf_AnUntaggedContextIsTheGateClassAndASignalsTagKeepsTheCaller(t *testing.T) {
	t.Parallel()
	if got := CallerOf(context.Background()); !got.IsGate() {
		t.Errorf("an untagged context has caller %q, which is not the gate class", got)
	}
	ctx := WithSignals(WithCaller(context.Background(), signalcenter.LockCallerBeforeClose, "t"), signalcenter.New())
	if got := CallerOf(ctx); got != signalcenter.LockCallerBeforeClose {
		t.Errorf("a later WithSignals must keep the caller: %q", got)
	}
}
