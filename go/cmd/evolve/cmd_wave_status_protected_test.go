package main

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func TestWaveCycleText_PrintsTheProtectedOutcomeName(t *testing.T) {
	t.Parallel()
	line := waveCycleText(wave.Cycle{ID: 7, Phase: "triage", Verdict: cyclestate.CycleOutcomeSkippedProtected})
	if !strings.Contains(line, "SKIPPED_PROTECTED") {
		t.Errorf("wave status line = %q, want it to name SKIPPED_PROTECTED", line)
	}
	if strings.Contains(line, "SKIPPED_UNKNOWN") {
		t.Errorf("wave status line = %q, must not hide the known cause behind SKIPPED_UNKNOWN", line)
	}
}

func TestProtectedOutcomeCountsAsNonShipping(t *testing.T) {
	t.Parallel()
	if !nonShippingOutcome(core.CycleOutcomeSkippedProtected) {
		t.Error("SKIPPED_PROTECTED ships nothing and must count toward non-progress")
	}
}
