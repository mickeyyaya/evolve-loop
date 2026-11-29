package signalcenter

import "testing"

func TestRegistry_LatencyBudgetExceededBelongsToTheLatencyModule(t *testing.T) {
	t.Parallel()
	if string(ModuleLatency) != "latency" || !ModuleLatency.Known() {
		t.Fatalf("ModuleLatency = %q, known %v, want the closed module latency", ModuleLatency, ModuleLatency.Known())
	}
	for _, c := range []struct {
		code   Code
		reason string
	}{
		{CodeLatencyBudgetExceeded, "two waves breached"},
		{CodeLatencyReadingsFailed, "the readings file of the wave was not written in full"},
	} {
		owner, registered := IsRegistered(c.code)
		if !registered || owner != ModuleLatency || !c.code.BelongsTo(ModuleLatency) {
			t.Errorf("owner = %q, registered = %v, want %s registered by %s", owner, registered, c.code, ModuleLatency)
		}
		normalized, drift := Normalize(Event{Module: ModuleLatency, Origin: "Test.emit", Kind: KindLoopWarning, Severity: SeverityWarn, Code: c.code, Reason: c.reason})
		if drift != nil || normalized.Code != c.code {
			t.Errorf("%s: a registered WARN code must normalize without drift: %v %+v", c.code, drift, normalized)
		}
	}
}
