package clilint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const goodHelp = "evolve — loop\n\nUsage: evolve <command> [arguments]\n\nRun cycles:\n  loop  Drive the loop\n  wave  Run waves\n"

const goodReference = "| [`loop`](#loop) | x |\n| [`wave`](#wave) | x |\n\n#### `loop`\n\n#### `wave`\n"

func goodVerbs() []Verb {
	return []Verb{{Name: "loop", Summary: "Drive the loop"}, {Name: "wave", Summary: "Run waves"}}
}

func findingKeys(r Report) map[Entry]Finding {
	out := map[Entry]Finding{}
	for _, f := range r.Findings {
		out[Entry{Rule: f.Rule, Verb: f.Verb}] = f
	}
	return out
}

func TestLint_ACleanInputHasNoFinding(t *testing.T) {
	r := Lint(Input{Verbs: goodVerbs(), Help: goodHelp, Reference: goodReference})
	if len(r.Findings) != 0 || r.Failed() {
		t.Fatalf("findings = %+v, want none", r.Findings)
	}
	if r.Findings == nil {
		t.Fatal("an empty report must hold an empty list, not nil")
	}
}

func TestLint_RegistryRulesFlagAHyphenNameAndALongSummary(t *testing.T) {
	long := strings.Repeat("x", summaryLimit+1)
	verbs := append(goodVerbs(), Verb{Name: "loop-stop", Summary: long})
	got := findingKeys(Lint(Input{Verbs: verbs, Help: goodHelp + "  loop-stop  " + long + "\n", Reference: goodReference + "| [`loop-stop`](#a) |\n#### `loop-stop`\n"}))
	for _, want := range []Entry{{ruleHyphenName, "loop-stop"}, {ruleSummaryLen, "loop-stop"}} {
		f, ok := got[want]
		if !ok || f.Baselined || f.Fix == "" || f.Message == "" {
			t.Errorf("finding %+v = %+v (present %v), want a new finding with a message and a fix", want, f, ok)
		}
	}
	if _, ok := got[Entry{ruleSummaryLen, "loop"}]; ok {
		t.Error("a summary of at most the limit must pass")
	}
}

func TestLint_ASummaryOfExactlyTheLimitPasses(t *testing.T) {
	r := Lint(Input{Verbs: []Verb{{Name: "loop", Summary: strings.Repeat("é", summaryLimit)}}, Help: goodHelp, Reference: goodReference})
	if _, ok := findingKeys(r)[Entry{ruleSummaryLen, "loop"}]; ok {
		t.Fatal("the limit counts characters, not bytes")
	}
}

func TestLint_HelpRulesFlagAMissingVerbASingleDashFlagAndAHistoryGroup(t *testing.T) {
	help := "Usage: evolve\n\nPhase 3a ports:\n  loop  Drive the loop [-json]\n"
	got := findingKeys(Lint(Input{Verbs: goodVerbs(), Help: help, Reference: goodReference}))
	for _, want := range []Entry{{ruleHelpCoverage, "wave"}, {ruleSingleDash, "loop"}, {ruleHelpGroups, "Phase 3a ports"}} {
		if _, ok := got[want]; !ok {
			t.Errorf("no finding %+v in %+v", want, got)
		}
	}
	if _, ok := got[Entry{ruleHelpCoverage, "loop"}]; ok {
		t.Error("a listed verb must not be reported as missing")
	}
}

func TestLint_ADoubleDashFlagAndAnEmDashPass(t *testing.T) {
	help := goodHelp + "  wave  Run waves (--json) — fast\n"
	if _, ok := findingKeys(Lint(Input{Verbs: goodVerbs(), Help: help, Reference: goodReference}))[Entry{ruleSingleDash, "wave"}]; ok {
		t.Fatal("a flag with two hyphens is not a single-dash flag")
	}
}

func TestLint_DriftIsNewInBothDirections(t *testing.T) {
	reference := strings.ReplaceAll(goodReference, "| [`wave`](#wave) | x |\n", "") + "#### `ghost`\n"
	got := findingKeys(Lint(Input{Verbs: goodVerbs(), Help: goodHelp, Reference: reference}))
	for _, verb := range []string{"wave", "ghost"} {
		if f, ok := got[Entry{ruleRefDrift, verb}]; !ok || f.Baselined {
			t.Errorf("drift for %q = %+v (present %v), want a new finding", verb, f, ok)
		}
	}
}

func TestLint_TheBaselineMarksAFindingAndAStaleEntryFails(t *testing.T) {
	verbs := []Verb{{Name: "loop-stop", Summary: "s"}}
	help := "Run:\n  loop-stop  s\n"
	ref := "| [`loop-stop`](#a) |\n#### `loop-stop`\n"
	covered := Lint(Input{Verbs: verbs, Help: help, Reference: ref, Baseline: []Entry{{ruleHyphenName, "loop-stop"}}})
	if covered.Failed() || !findingKeys(covered)[Entry{ruleHyphenName, "loop-stop"}].Baselined {
		t.Fatalf("a baselined finding must not fail: %+v", covered.Findings)
	}
	stale := Lint(Input{Verbs: verbs, Help: help, Reference: ref, Baseline: []Entry{{ruleHyphenName, "loop-stop"}, {ruleSummaryLen, "gone"}}})
	f, ok := findingKeys(stale)[Entry{ruleStale, "gone"}]
	if !ok || f.Baselined || !stale.Failed() {
		t.Fatalf("a stale entry = %+v (present %v), want a new baseline-stale finding", f, ok)
	}
}

func TestLint_OneFindingPerRuleAndVerbInStableOrder(t *testing.T) {
	help := "Run:\n  loop  a [-xy]\n  loop  b [-yz]\n"
	r := Lint(Input{Verbs: []Verb{{Name: "wave", Summary: "s"}, {Name: "loop-b", Summary: "s"}, {Name: "loop-a", Summary: "s"}}, Help: help, Reference: ""})
	var hyphen []string
	for _, f := range r.Findings {
		if f.Rule == ruleHyphenName {
			hyphen = append(hyphen, f.Verb)
		}
	}
	if strings.Join(hyphen, ",") != "loop-a,loop-b" {
		t.Fatalf("hyphen findings = %v, want sorted by verb", hyphen)
	}
	count := 0
	for _, f := range r.Findings {
		if f.Rule == ruleSingleDash && f.Verb == "loop" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("%d single-dash findings for one verb, want 1", count)
	}
}

func TestLoadBaseline_ReadsEntriesAnAbsentFileIsEmptyAndABadFileFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "baseline.json")
	if err := os.WriteFile(path, []byte(`{"entries":[{"rule":"CD-04","verb":"loop-stop"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadBaseline(path)
	if err != nil || len(got) != 1 || got[0] != (Entry{Rule: "CD-04", Verb: "loop-stop"}) {
		t.Fatalf("LoadBaseline = %+v, %v", got, err)
	}
	if got, err := LoadBaseline(filepath.Join(dir, "absent.json")); err != nil || len(got) != 0 {
		t.Fatalf("an absent baseline = %+v, %v, want empty and no error", got, err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBaseline(bad); err == nil {
		t.Fatal("a baseline that is not JSON must fail")
	}
	if _, err := LoadBaseline(dir); err == nil {
		t.Fatal("a directory is not a baseline")
	}
}
