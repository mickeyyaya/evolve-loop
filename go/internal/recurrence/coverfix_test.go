package recurrence_test

import (
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/recurrence"
)

func TestRecordClosure_AZeroValueLedgerGrowsItsEntryMap(t *testing.T) {
	t.Parallel()
	var l recurrence.Ledger

	if err := l.RecordClosure("pattern:z", 4, nil, recurrence.DefaultEscalationPolicy()); err != nil {
		t.Fatalf("RecordClosure on a zero ledger: %v", err)
	}

	if got := l.Count("pattern:z"); got != 1 {
		t.Fatalf("Count after the first closure on a zero ledger = %d, want 1", got)
	}
}

type failingAutofiler struct{}

func (failingAutofiler) Autofile(string, int) error { return errors.New("autofile refused") }

type refusingCountingAutofiler struct{ calls int }

func (r *refusingCountingAutofiler) Autofile(string, int) error {
	r.calls++
	return errors.New("autofile refused")
}

func TestRecordClosure_AFailedAutofileIsNotRetriedInTheSameCycle(t *testing.T) {
	t.Parallel()
	l := recurrence.NewLedger()
	pol := recurrence.DefaultEscalationPolicy()
	_ = l.RecordClosure("pattern:s", 1, nil, pol)
	af := &refusingCountingAutofiler{}

	first := l.RecordClosure("pattern:s", 2, af, pol)
	second := l.RecordClosure("pattern:s", 2, af, pol)

	if first == nil {
		t.Fatal("the first autofile failure must surface")
	}
	if second != nil {
		t.Fatalf("a repeat closeout in the same cycle must be a no-op, got %v", second)
	}
	if af.calls != 1 {
		t.Fatalf("autofile calls = %d, want 1 (the per-cycle guard blocks the retry)", af.calls)
	}
	if err := l.RecordClosure("pattern:s", 3, af, pol); err == nil || af.calls != 2 {
		t.Fatalf("the next cycle must retry the autofile: err=%v calls=%d", err, af.calls)
	}
}

func TestRecordClosure_AnAutofileFailureSurfacesAndLeavesThePatternUnfiled(t *testing.T) {
	t.Parallel()
	l := recurrence.NewLedger()
	pol := recurrence.DefaultEscalationPolicy()
	_ = l.RecordClosure("pattern:f", 1, nil, pol)

	err := l.RecordClosure("pattern:f", 2, failingAutofiler{}, pol)

	if err == nil {
		t.Fatal("an autofile failure must surface")
	}
	if l.Entries["pattern:f"].Autofiled {
		t.Fatal("a pattern whose autofile failed must not be marked filed")
	}
}
