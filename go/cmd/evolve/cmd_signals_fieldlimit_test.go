package main

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestSignals_NoCodeRegisteredInTheBinaryDeclaresMoreThanMaxFields(t *testing.T) {
	t.Parallel()
	registered := signalcenter.RegisteredCodes()
	if len(registered) == 0 {
		t.Fatal("the binary registers signal codes")
	}
	for _, o := range signalcenter.FieldOverflows(registered) {
		t.Errorf("%s (module %s) declares %d fields, over signalcenter.MaxFields = %d: %v", o.Code, o.Module, len(o.Keys), signalcenter.MaxFields, o.Keys)
	}
}
