package policy_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestResearchConfig_RankerStageAbsentStaysEmpty(t *testing.T) {
	if got := (policy.Policy{}).ResearchConfig().RankerStage; got != "" {
		t.Errorf("absent block RankerStage = %q, want empty (the research package maps empty to current)", got)
	}
	if got := (policy.Policy{Research: &policy.ResearchPolicy{}}).ResearchConfig().RankerStage; got != "" {
		t.Errorf("empty block RankerStage = %q, want empty", got)
	}
}

func TestResearchConfig_RankerStagePassesThroughTrimmed(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"shadow", "shadow"},
		{"  shadow\n", "shadow"},
		{"current", "current"},
		{"candidate", "candidate"},
	} {
		got := policy.Policy{Research: &policy.ResearchPolicy{RankerStage: tc.in}}.ResearchConfig().RankerStage
		if got != tc.want {
			t.Errorf("RankerStage(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResearchConfig_RankerStageDoesNotChangeOtherFields(t *testing.T) {
	got := policy.Policy{Research: &policy.ResearchPolicy{RankerStage: "shadow"}}.ResearchConfig()
	if got.RecallK != 5 || got.NoveltyThreshold != 0.9 {
		t.Errorf("ResearchConfig() = %+v, want default RecallK 5 and NoveltyThreshold 0.9", got)
	}
}

func TestResearchConfig_RankerStageBindsFromPolicyFileAndPassesStrictKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(path, []byte(`{"research":{"recall_k":7,"ranker":"shadow"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer

	got := policy.LoadOrDefaults(path, &warn).ResearchConfig()

	if warn.Len() != 0 {
		t.Fatalf("policy load warned: %s", warn.String())
	}
	if got.RankerStage != "shadow" || got.RecallK != 7 {
		t.Errorf("ResearchConfig() = %+v, want RankerStage shadow and RecallK 7", got)
	}
}

func TestResearchConfig_RankerStageJSONTag(t *testing.T) {
	raw, err := json.Marshal(policy.ResearchPolicy{RankerStage: "shadow"})
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back["ranker"] != "shadow" {
		t.Errorf("ResearchPolicy JSON = %s, want key ranker", raw)
	}
	raw, err = json.Marshal(policy.ResearchPolicy{RecallK: 5})
	if err != nil {
		t.Fatal(err)
	}
	var unset map[string]any
	if err := json.Unmarshal(raw, &unset); err != nil {
		t.Fatal(err)
	}
	if _, present := unset["ranker"]; present {
		t.Errorf("an unset RankerStage must be omitted, got %s", raw)
	}
}
