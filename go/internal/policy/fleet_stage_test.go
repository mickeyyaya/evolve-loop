package policy_test

import (
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestStage_TheSpellingsAreThePolicyJSONWords(t *testing.T) {
	t.Parallel()
	if policy.StageShadow != "shadow" || policy.StageEnforce != "enforce" {
		t.Fatalf("stage constants = %q, %q, want shadow and enforce", policy.StageShadow, policy.StageEnforce)
	}
	if policy.FleetIntegrationShadow != string(policy.StageShadow) || policy.FleetIntegrationEnforce != string(policy.StageEnforce) {
		t.Errorf("integration constants = %q, %q, want the shared stage words", policy.FleetIntegrationShadow, policy.FleetIntegrationEnforce)
	}
}

func TestStage_EveryFleetStageKeyIsTheSharedType(t *testing.T) {
	t.Parallel()
	want := reflect.TypeOf(policy.StageShadow).String()
	got := map[string]string{}
	for _, f := range policy.StageFields() {
		got[f.Path] = f.TypeName
	}
	for _, key := range []string{"fleet.budget.stage", "fleet.orchestrator.stage", "fleet.integration.stage", "fleet.orchestrator.window.adaptive.stage"} {
		if got[key] != want {
			t.Errorf("%s has type %q, want %q", key, got[key], want)
		}
	}
}

func TestStage_AnUnknownOrchestratorStageIsRefused(t *testing.T) {
	t.Parallel()
	if _, err := policy.Parse([]byte(`{"fleet":{"orchestrator":{"stage":"on"}}}`)); err == nil {
		t.Error("stage on: err = nil, want a refusal")
	}
	if _, err := policy.Parse([]byte(`{"fleet":{"orchestrator":{"admission":"on"}}}`)); err == nil {
		t.Error("admission on: err = nil, want a refusal")
	}
}
