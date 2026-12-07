package core

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestApicoverNamed_ConvergenceEscalationSignal(t *testing.T) {
	t.Parallel()

	if CodeConvergenceRedesign != "CONVERGENCE_REDESIGN" || CodeConvergenceToOperator != "CONVERGENCE_TO_OPERATOR" {
		t.Fatalf("codes = %q, %q", CodeConvergenceRedesign, CodeConvergenceToOperator)
	}
	if _, _, ok := ConvergenceEscalationSignal(convergence.ActionContinue, "op", "sub", 3, 0, 0, "ev", "imp"); ok {
		t.Error("ActionContinue must not produce an escalation signal")
	}
	code, parts, ok := ConvergenceEscalationSignal(convergence.ActionToOperator, "op", "sub", 5, 2, 1, "ev", "imp")
	if !ok || code != CodeConvergenceToOperator {
		t.Fatalf("ToOperator = (%q, %v), want %q true", code, ok, CodeConvergenceToOperator)
	}
	if err := signalcenter.CompareSixParts(parts.Text(), parts); err != nil {
		t.Errorf("six parts invalid: %v", err)
	}
}

func TestAuditRepairSubjectCounts_NilStorageAndReadError(t *testing.T) {
	t.Parallel()

	ws := t.TempDir()
	materializeLaneScope(ws, escalatedSubject, "goal")

	oNil := NewOrchestrator(nil, &fakeLedger{}, buildRunners(nil), WithStderr(&bytes.Buffer{}))
	if sub, bc := oNil.auditRepairSubjectCounts(ws); sub != escalatedSubject || bc != (cyclestate.BlockCount{}) {
		t.Errorf("nil storage = (%q, %+v), want (%q, zero)", sub, bc, escalatedSubject)
	}

	var errBuf bytes.Buffer
	oErr := NewOrchestrator(&fakeStorage{failOnReadState: true}, &fakeLedger{}, buildRunners(nil), WithStderr(&errBuf))
	if sub, bc := oErr.auditRepairSubjectCounts(ws); sub != escalatedSubject || bc != (cyclestate.BlockCount{}) {
		t.Errorf("read error = (%q, %+v), want (%q, zero)", sub, bc, escalatedSubject)
	}
	if !strings.Contains(errBuf.String(), "audit-repair convergence: read state:") {
		t.Errorf("stderr = %q, want read state diagnostic", errBuf.String())
	}
}
