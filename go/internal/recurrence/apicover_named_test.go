package recurrence

import "testing"

func TestExportedTypesNamed(t *testing.T) {
	var _ Entry
	var _ Ledger

	var af Autofiler = &fakeAutofiler{}
	if err := af.Autofile("p", 2); err != nil {
		t.Fatalf("Autofiler literal: %v", err)
	}

	var pol EscalationPolicy = DefaultEscalationPolicy()
	if pol.Threshold != 2 {
		t.Fatalf("DefaultEscalationPolicy threshold = %d, want 2", pol.Threshold)
	}
}
