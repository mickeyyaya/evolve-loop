package policy

import (
	"encoding/json"
	"strings"
	"testing"
)

func codeReviewRepairFrom(t *testing.T, raw string) JudgeRepairConfig {
	t.Helper()
	var p Policy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return p.WorkflowConfig().CodeReviewRepair
}

func TestCodeReviewRepair_CompiledDefaultIsShadowAtMedium(t *testing.T) {
	for _, raw := range []string{`{}`, `{"workflow":{}}`, `{"workflow":{"findings_repair":{}}}`} {
		got := codeReviewRepairFrom(t, raw)
		if got.Stage != "shadow" || got.Threshold != "MEDIUM" || len(got.Warnings) != 0 {
			t.Errorf("%s resolves %+v, want {Stage: shadow, Threshold: MEDIUM} with no warning: a strict finding is MEDIUM or above (Q-D2)", raw, got)
		}
	}
}

func TestCodeReviewRepair_ThresholdIsNormalizedToTheFindingVocabulary(t *testing.T) {
	got := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"stage":"shadow","threshold":" high "}}}}`)
	if got.Threshold != "HIGH" || len(got.Warnings) != 0 {
		t.Errorf("threshold %q resolves %+v, want HIGH with no warning", " high ", got)
	}
}

func TestCodeReviewRepair_EnforceIsHeldAtShadowUntilTheFixRoundLands(t *testing.T) {
	got := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"stage":"enforce"}}}}`)
	if got.Stage != "shadow" {
		t.Fatalf("stage enforce resolves %q, want shadow: enforce without the fix round leaves OPEN rows nothing works on", got.Stage)
	}
	if len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], `"enforce"`) || !strings.Contains(got.Warnings[0], "shadow") {
		t.Errorf("warnings = %q, want one naming the refused value and the fallback", got.Warnings)
	}
}

func TestCodeReviewRepair_UnknownValuesFallBackLoudly(t *testing.T) {
	got := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"stage":"strict","threshold":"SEVERE"}}}}`)
	if got.Stage != "shadow" || got.Threshold != "MEDIUM" {
		t.Errorf("resolves %+v, want shadow at the MEDIUM default", got)
	}
	if len(got.Warnings) != 2 {
		t.Fatalf("warnings = %q, want one for the stage and one for the threshold", got.Warnings)
	}
	if !strings.Contains(got.Warnings[0], `"strict"`) || !strings.Contains(got.Warnings[1], `"SEVERE"`) {
		t.Errorf("warnings = %q, want each to quote the value it refused", got.Warnings)
	}
}

func TestCodeReviewRepair_ABlockBuiltInCodeResolvesLikeTheDecodedOne(t *testing.T) {
	built := Policy{Workflow: &WorkflowPolicy{FindingsRepair: &FindingsRepairPolicy{CodeReview: &JudgeRepairPolicy{Stage: "shadow", Threshold: "critical"}}}}
	decoded := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"stage":"shadow","threshold":"critical"}}}}`)
	if got := built.WorkflowConfig().CodeReviewRepair; got.Stage != decoded.Stage || got.Threshold != "CRITICAL" || got.Threshold != decoded.Threshold || len(got.Warnings) != 0 {
		t.Errorf("built %+v, decoded %+v, want both shadow at CRITICAL with no warning", got, decoded)
	}
}

func TestCodeReviewRepair_MaxRoundsDefaultsToTheConvergenceFixRounds(t *testing.T) {
	for _, raw := range []string{`{}`, `{"workflow":{"findings_repair":{"code-review":{"stage":"shadow"}}}}`} {
		if got := codeReviewRepairFrom(t, raw); got.MaxRounds != 3 || len(got.Warnings) != 0 {
			t.Errorf("%s resolves %+v, want MaxRounds 3 with no warning", raw, got)
		}
	}
}

func TestCodeReviewRepair_MaxRoundsFollowsAnOperatorConvergenceBudget(t *testing.T) {
	const convergence = `"convergence":{"max_fix_rounds":5}`
	unset := codeReviewRepairFrom(t, `{"workflow":{`+convergence+`}}`)
	if unset.MaxRounds != 5 || len(unset.Warnings) != 0 {
		t.Errorf("unset max_rounds resolves %+v, want the convergence budget 5", unset)
	}
	negative := codeReviewRepairFrom(t, `{"workflow":{`+convergence+`,"findings_repair":{"code-review":{"max_rounds":-2}}}}`)
	if negative.MaxRounds != 5 || len(negative.Warnings) != 1 || !strings.Contains(negative.Warnings[0], "falling back to 5") {
		t.Errorf("negative max_rounds resolves %+v, want 5 and a warning naming 5", negative)
	}
	explicit := codeReviewRepairFrom(t, `{"workflow":{`+convergence+`,"findings_repair":{"code-review":{"max_rounds":2}}}}`)
	if explicit.MaxRounds != 2 {
		t.Errorf("explicit max_rounds resolves %+v, want 2", explicit)
	}
}

func TestCodeReviewRepair_MaxRoundsIsConfigurableAndRefusesNonPositive(t *testing.T) {
	if got := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"max_rounds":5}}}}`); got.MaxRounds != 5 || len(got.Warnings) != 0 {
		t.Errorf("max_rounds 5 resolves %+v, want 5 with no warning", got)
	}
	got := codeReviewRepairFrom(t, `{"workflow":{"findings_repair":{"code-review":{"max_rounds":-1}}}}`)
	if got.MaxRounds != 3 || len(got.Warnings) != 1 || !strings.Contains(got.Warnings[0], "max_rounds") {
		t.Errorf("max_rounds -1 resolves %+v, want the default 3 and one warning naming max_rounds", got)
	}
}

func TestCodeReviewRepair_MaxRoundsBoundaryValues(t *testing.T) {
	cases := map[string]int{
		`{"workflow":{"findings_repair":{"code-review":{"max_rounds":1}}}}`: 1,
		`{"workflow":{"findings_repair":{"code-review":{"max_rounds":2}}}}`: 2,
		`{"workflow":{"findings_repair":{"code-review":{"max_rounds":0}}}}`: 3,
	}
	for raw, want := range cases {
		if got := codeReviewRepairFrom(t, raw); got.MaxRounds != want || len(got.Warnings) != 0 {
			t.Errorf("%s resolves %+v, want MaxRounds %d with no warning", raw, got, want)
		}
	}
}
