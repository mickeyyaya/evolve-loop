package gateregistry

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

var identicalRebasePromotion = gatecontract.Promotion{MaxEscapes: 0, MaxFalseStops: 0, MinDecisions: 70, WindowCycles: 0, MaxFalseStopPct: 0}

func identicalRebaseEntry(t *testing.T) gatecontract.Entry {
	t.Helper()
	for _, e := range StageEntries() {
		if e.Shadow.PolicyKey == treeidentity.StageKey {
			return e
		}
	}
	t.Fatalf("the registry has no entry for %s", treeidentity.StageKey)
	return gatecontract.Entry{}
}

func TestStageEntries_TheIdenticalRebaseEntryCarriesItsPromotion(t *testing.T) {
	t.Parallel()
	entry := identicalRebaseEntry(t)

	if entry.Shadow.Promotion != identicalRebasePromotion {
		t.Fatalf("promotion = %+v, want %+v: zero escapes, zero false stops, 70 decisions", entry.Shadow.Promotion, identicalRebasePromotion)
	}
	var row RatchetEntry
	for _, r := range mustRatchet(t).Entries {
		if r.Key == treeidentity.StageKey {
			row = r
		}
	}
	if row.Key == "" || row.Promotion != identicalRebasePromotion {
		t.Fatalf("the ratchet row = %+v, want the same promotion so a lane cannot lower it", row)
	}
	if len(entry.Shadow.Closure) != 1 || entry.Shadow.Closure[0] != "internal/treeidentity" {
		t.Errorf("closure = %v, want only internal/treeidentity: the decision version must not move with unrelated edits", entry.Shadow.Closure)
	}
	lowered := entry.Shadow.Promotion
	lowered.MinDecisions = 69
	if problems := promotionProblems(row.Key, row.Promotion, lowered); len(problems) != 1 || !strings.Contains(problems[0], "MinDecisions") {
		t.Errorf("a lowered MinDecisions gives %v, want one MinDecisions problem", problems)
	}
	raised := entry.Shadow.Promotion
	raised.MaxEscapes = 1
	if problems := promotionProblems(row.Key, row.Promotion, raised); len(problems) != 1 || !strings.Contains(problems[0], "MaxEscapes") {
		t.Errorf("a raised MaxEscapes gives %v, want one MaxEscapes problem", problems)
	}
}
