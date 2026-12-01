package treeidentity_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func TestAPI_EveryExportIsNamed(t *testing.T) {
	var (
		_ treeidentity.Decision
		_ treeidentity.Scope
	)
	if treeidentity.StageKey != "gates.identical_rebase.stage" {
		t.Errorf("StageKey = %q, want the policy key that the registry and the policy name", treeidentity.StageKey)
	}
	fields := map[string]string{
		"would_skip": "true", "tree_proof": treeidentity.ProofIdentical, "outcome": treeidentity.OutcomeRed, "resolution": treeidentity.ResolutionUnresolved,
	}
	if got := treeidentity.Classify(fields); got != treeidentity.ClassEscape {
		t.Errorf("a red skip with resolution %s is class %q, want escape", treeidentity.ResolutionUnresolved, got)
	}
	fields["outcome"], fields["resolution"] = treeidentity.OutcomeGreen, treeidentity.ResolutionNone
	if got := treeidentity.Classify(fields); got != treeidentity.ClassAgree {
		t.Errorf("a green skip with resolution %s is class %q, want agree", treeidentity.ResolutionNone, got)
	}
}
