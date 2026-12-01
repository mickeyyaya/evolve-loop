package recurrence

import (
	"path/filepath"
	"testing"
)

type fakeAutofiler struct {
	calls []string
}

func (f *fakeAutofiler) Autofile(pattern string, count int) error {
	f.calls = append(f.calls, pattern)
	return nil
}

func TestLedger_ThreeSamePatternCountsThreeAndAutofilesOnce(t *testing.T) {
	pat := "self-sha-tamper"
	led := &Ledger{Entries: map[string]*Entry{
		pat: {Pattern: pat, Cycles: []int{100, 200}, Count: 2, LastSeen: 200},
	}}
	af := &fakeAutofiler{}
	pol := DefaultEscalationPolicy()

	for i := 0; i < 3; i++ {
		if err := led.RecordClosure(pat, 300, af, pol); err != nil {
			t.Fatalf("RecordClosure: %v", err)
		}
	}

	if got := led.Count(pat); got != 3 {
		t.Fatalf("count = %d, want 3 (cycles 100,200,300)", got)
	}
	if len(af.calls) != 1 {
		t.Fatalf("autofile calls = %d, want exactly 1 (idempotent per cycle)", len(af.calls))
	}
}

func TestLedger_CountGE2NoOpenItemAutofilesOnce(t *testing.T) {
	pat := "orphan-recurrence"
	led := NewLedger()
	af := &fakeAutofiler{}
	pol := DefaultEscalationPolicy()

	if err := led.RecordClosure(pat, 100, af, pol); err != nil {
		t.Fatal(err)
	}
	if len(af.calls) != 0 {
		t.Fatalf("autofile at count=1: got %d, want 0", len(af.calls))
	}
	if err := led.RecordClosure(pat, 200, af, pol); err != nil {
		t.Fatal(err)
	}
	if err := led.RecordClosure(pat, 300, af, pol); err != nil {
		t.Fatal(err)
	}
	if len(af.calls) != 1 {
		t.Fatalf("autofile calls = %d, want exactly 1 (dedup guard)", len(af.calls))
	}
	if led.Count(pat) != 3 {
		t.Fatalf("count = %d, want 3", led.Count(pat))
	}
}

func TestLedger_LoadSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recurrence-ledger.json")

	empty, err := Load(path)
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if empty.Count("x") != 0 {
		t.Fatalf("missing-file ledger not empty")
	}

	led := NewLedger()
	pol := DefaultEscalationPolicy()
	_ = led.RecordClosure("low", 1, nil, pol)
	_ = led.RecordClosure("high", 1, nil, pol)
	_ = led.RecordClosure("high", 2, nil, pol)
	if err := led.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	pats := got.Patterns()
	if len(pats) != 2 || pats[0].Pattern != "high" || pats[0].Count != 2 {
		t.Fatalf("Patterns not sorted by count desc: %+v", pats)
	}
}
