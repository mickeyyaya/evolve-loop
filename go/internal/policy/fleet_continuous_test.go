package policy_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func continuousPolicy(orchestratorStage, continuous, integration string) string {
	var orchestrator []string
	if orchestratorStage != "" {
		orchestrator = append(orchestrator, `"stage":"`+orchestratorStage+`"`)
	}
	if continuous != "" {
		orchestrator = append(orchestrator, `"continuous":{"stage":"`+continuous+`"}`)
	}
	fleet := []string{`"orchestrator":{` + strings.Join(orchestrator, ",") + `}`}
	if integration != "" {
		fleet = append(fleet, `"integration":{"stage":"`+integration+`"}`)
	}
	return `{"fleet":{` + strings.Join(fleet, ",") + `}}`
}

func TestFleetContinuous_ShadowLoadsAtEveryOrchestratorStage(t *testing.T) {
	t.Parallel()
	for _, orchestratorStage := range []string{"", "shadow", "enforce"} {
		p, err := policy.Parse([]byte(continuousPolicy(orchestratorStage, "shadow", "")))
		if err != nil {
			t.Fatalf("orchestrator %q: %v", orchestratorStage, err)
		}
		if got := p.FleetConfig().Orchestrator.Continuous; got != "shadow" {
			t.Errorf("orchestrator %q: Continuous = %q, want shadow", orchestratorStage, got)
		}
	}
}

func TestFleetContinuous_ARollbackOfTheIntegrationStageLeavesThePolicyLoadable(t *testing.T) {
	t.Parallel()
	for _, integration := range []string{"enforce", "shadow"} {
		if _, err := policy.Parse([]byte(continuousPolicy("enforce", "shadow", integration))); err != nil {
			t.Fatalf("integration %q: %v", integration, err)
		}
	}
}

func TestFleetContinuous_TheStageDefaultsToOff(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"no fleet block":         `{}`,
		"no orchestrator block":  `{"fleet":{"count":3}}`,
		"no continuous block":    continuousPolicy("enforce", "", ""),
		"an empty stage":         `{"fleet":{"orchestrator":{"continuous":{}}}}`,
		"an explicit off":        continuousPolicy("enforce", "off", ""),
		"the default fleet view": `{"fleet":{"count":5}}`,
	} {
		p, err := policy.Parse([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		stages, err := p.EffectiveStages()
		if err != nil || stages["fleet.orchestrator.continuous.stage"] != "off" {
			t.Errorf("%s: stage = %q, %v, want off", name, stages["fleet.orchestrator.continuous.stage"], err)
		}
		if got := p.FleetConfig().Orchestrator.ContinuousStage(); got != "off" {
			t.Errorf("%s: ContinuousStage() = %q, want off", name, got)
		}
	}
}

func TestFleetContinuous_EnforceIsRefusedUntilItsBranchIsBuilt(t *testing.T) {
	t.Parallel()
	for _, orchestratorStage := range []string{"shadow", "enforce"} {
		_, err := policy.Parse([]byte(continuousPolicy(orchestratorStage, "enforce", "enforce")))
		if !errors.Is(err, policy.ErrContinuousEnforceUnbuilt) || !errors.Is(err, policy.ErrFleetContinuous) {
			t.Fatalf("orchestrator %q: err = %v, want the refusal of an enforce stage with no branch", orchestratorStage, err)
		}
	}
}

func TestFleetContinuous_AnUnknownStageAndAnUnknownKeyAreRefused(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"an unknown stage": continuousPolicy("enforce", "maybe", ""),
		"an unknown key":   `{"fleet":{"orchestrator":{"continuous":{"stage":"shadow","speed":1}}}}`,
	} {
		if _, err := policy.Parse([]byte(raw)); err == nil {
			t.Errorf("%s: policy loaded, want a refusal", name)
		}
	}
}

func TestFleetContinuous_TheDecodedBlockHoldsTheTypedStage(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]policy.ContinuousStage{"off": policy.ContinuousStageOff, "shadow": policy.ContinuousStageShadow} {
		p, err := policy.Parse([]byte(continuousPolicy("enforce", word, "")))
		if err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		var block *policy.FleetContinuousPolicy = p.Fleet.Orchestrator.Continuous
		if block == nil || block.Stage != want {
			t.Errorf("%s: block = %+v, want stage %q", word, block, want)
		}
	}
	for _, field := range policy.StageFields() {
		if field.Path == "fleet.orchestrator.continuous.stage" && field.TypeName != "policy.ContinuousStage" {
			t.Errorf("type name = %q, want policy.ContinuousStage: the conformance rule needs a typed stage", field.TypeName)
		}
	}
}

func TestFleetContinuous_TheStageReaderReportsTheValue(t *testing.T) {
	t.Parallel()
	p, err := policy.Parse([]byte(continuousPolicy("enforce", "shadow", "")))
	if err != nil {
		t.Fatal(err)
	}
	stages, err := p.EffectiveStages()
	if err != nil || stages["fleet.orchestrator.continuous.stage"] != "shadow" {
		t.Fatalf("EffectiveStages = %q, %v, want shadow", stages["fleet.orchestrator.continuous.stage"], err)
	}
}
