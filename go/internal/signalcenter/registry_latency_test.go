package signalcenter

import "testing"

func TestRegistry_LatencySpanBelongsToTheLatencyModule(t *testing.T) {
	t.Parallel()
	const code Code = "LATENCY_SPAN"
	owner, registered := IsRegistered(code)
	if !registered || owner != ModuleLatency || !code.BelongsTo(ModuleLatency) {
		t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, code, ModuleLatency)
	}
	if CodeLatencySpan != code {
		t.Errorf("CodeLatencySpan = %q, want %q", CodeLatencySpan, code)
	}
	_, drift := Normalize(Event{Module: ModuleLatency, Origin: "Test.emit", Kind: KindLoopWarning, Severity: SeverityInfo, Code: code, Reason: "span closed"})
	if drift != nil {
		t.Errorf("a registered code must normalize without drift: %v", drift)
	}
	const callCode Code = "LATENCY_CALL_SPAN"
	callOwner, callRegistered := IsRegistered(callCode)
	if !callRegistered || callOwner != ModuleLatency || !callCode.BelongsTo(ModuleLatency) {
		t.Fatalf("owner = %q, registered = %v, want %s registered by %s", callOwner, callRegistered, callCode, ModuleLatency)
	}
	if CodeLatencyCallSpan != callCode {
		t.Errorf("CodeLatencyCallSpan = %q, want %q", CodeLatencyCallSpan, callCode)
	}
	_, callDrift := Normalize(Event{Module: ModuleLatency, Origin: "Test.emit", Kind: KindLoopWarning, Severity: SeverityInfo, Code: callCode, Reason: "call span closed"})
	if callDrift != nil {
		t.Errorf("a registered call span code must normalize without drift: %v", callDrift)
	}
}

func TestRegistry_LatencyBudgetExceededBelongsToTheLatencyModule(t *testing.T) {
	t.Parallel()
	if string(ModuleLatency) != "latency" || !ModuleLatency.Known() {
		t.Fatalf("ModuleLatency = %q, known %v, want the closed module latency", ModuleLatency, ModuleLatency.Known())
	}
	owner, registered := IsRegistered(CodeLatencyBudgetExceeded)
	if !registered || owner != ModuleLatency || !CodeLatencyBudgetExceeded.BelongsTo(ModuleLatency) {
		t.Errorf("owner = %q, registered = %v, want %s registered by %s", owner, registered, CodeLatencyBudgetExceeded, ModuleLatency)
	}
	normalized, drift := Normalize(Event{Module: ModuleLatency, Origin: "Test.emit", Kind: KindLoopWarning, Severity: SeverityWarn, Code: CodeLatencyBudgetExceeded, Reason: "two waves breached"})
	if drift != nil || normalized.Code != CodeLatencyBudgetExceeded {
		t.Errorf("a registered WARN code must normalize without drift: %v %+v", drift, normalized)
	}
}
