package stageevidence_test

import (
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/gateregistry"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

const identicalRebaseVersion = "v1"

func decisionFields(wouldSkip bool, outcome, resolution, scope string) map[string]string {
	return map[string]string{
		"would_skip": strconv.FormatBool(wouldSkip), "tree_proof": "identical", "scan_scope": scope,
		"outcome": outcome, "resolution": resolution,
	}
}

func identicalRebaseChain(decisions ...map[string]string) stageevidence.Chain {
	var chain stageevidence.Chain
	for i, f := range decisions {
		rec := stageevidence.Link("", stageevidence.Record{
			Key: treeidentity.StageKey, Version: identicalRebaseVersion, Kind: stageevidence.KindDecision, ID: i + 1, Seq: 1, Fields: f,
		})
		chain.Records = append(chain.Records, rec)
		chain.Outcomes = append(chain.Outcomes, stageevidence.Outcome{ID: i + 1, Shipped: true})
	}
	return chain
}

func repeat(n int, f map[string]string) []map[string]string {
	out := make([]map[string]string, n)
	for i := range out {
		out[i] = f
	}
	return out
}

func registryPromotion(t *testing.T) gatecontract.Promotion {
	t.Helper()
	for _, e := range gateregistry.StageEntries() {
		if e.Shadow.PolicyKey == treeidentity.StageKey {
			return e.Shadow.Promotion
		}
	}
	t.Fatalf("the registry has no entry for %s", treeidentity.StageKey)
	return gatecontract.Promotion{}
}

func TestScore_Wave194ReplayIsNotReady(t *testing.T) {
	t.Parallel()
	var replay []map[string]string
	replay = append(replay, repeat(11, decisionFields(true, "green", "none", "covered"))...)
	replay = append(replay, repeat(2, decisionFields(false, "green", "none", "gap"))...)
	replay = append(replay, decisionFields(true, "red", "caught", "covered"))
	replay = append(replay, decisionFields(true, "red", "noise", "covered"))
	replay = append(replay, repeat(2, decisionFields(true, "red", "unresolved", "covered"))...)
	counts := map[string]int{}
	for _, f := range replay {
		counts[treeidentity.Classify(f)]++
	}
	want := map[string]int{treeidentity.ClassAgree: 11, treeidentity.ClassKept: 2, treeidentity.ClassCaught: 1, treeidentity.ClassNoise: 1, treeidentity.ClassEscape: 2}
	for class, n := range want {
		if counts[class] != n {
			t.Errorf("class %s = %d, want %d", class, counts[class], n)
		}
	}

	res := stageevidence.Score(identicalRebaseChain(replay...), identicalRebaseVersion, registryPromotion(t), stageevidence.ScorerFor(treeidentity.StageKey))

	if res.Decisions != 17 || res.Escapes != 2 || res.Conflicts != 0 || res.FalseStops != 0 || res.Ready {
		t.Fatalf("Score = %+v, want 17 decisions, 2 escapes and not ready", res)
	}
	if res.Scorer == "default" || res.Scorer == "" {
		t.Errorf("scorer = %q, want the scorer of the key and not the default one that never sees an escape", res.Scorer)
	}
}

func TestScore_OneUnresolvedRedBlocksSeventyCleanDecisions(t *testing.T) {
	t.Parallel()
	promotion := registryPromotion(t)
	scorer := stageevidence.ScorerFor(treeidentity.StageKey)
	clean := repeat(70, decisionFields(true, "green", "none", "covered"))

	ready := stageevidence.Score(identicalRebaseChain(clean...), identicalRebaseVersion, promotion, scorer)
	blocked := stageevidence.Score(identicalRebaseChain(append(clean, decisionFields(true, "red", "unresolved", "covered"))...), identicalRebaseVersion, promotion, scorer)

	if !ready.Ready || ready.Decisions != 70 {
		t.Fatalf("70 clean decisions = %+v, want ready: the control that the bar can be met", ready)
	}
	if blocked.Ready || blocked.Escapes != 1 || blocked.Decisions != 71 {
		t.Fatalf("70 clean decisions and one unresolved red = %+v, want not ready with one escape", blocked)
	}
}

func TestScore_AProofConflictAndAFalseStopAreClassedForTheBar(t *testing.T) {
	t.Parallel()
	scorer := stageevidence.ScorerFor(treeidentity.StageKey)
	conflict := map[string]string{"would_skip": "false", "tree_proof": "shared-paths", "outcome": "green"}
	falseStop := map[string]string{"would_skip": "false", "tree_proof": "error", "outcome": "green"}

	res := stageevidence.Score(identicalRebaseChain(conflict, falseStop), identicalRebaseVersion, registryPromotion(t), scorer)

	if res.Conflicts != 1 || res.FalseStops != 1 || res.Escapes != 0 {
		t.Fatalf("Score = %+v, want one conflict and one false stop", res)
	}
}

func TestScorerFor_OnlyTheIdenticalRebaseKeyGetsItsOwnScorer(t *testing.T) {
	t.Parallel()
	if got := stageevidence.ScorerFor("inbox.curator.stage").Name(); got != "default" {
		t.Errorf("another key scores with %q, want default", got)
	}
}
