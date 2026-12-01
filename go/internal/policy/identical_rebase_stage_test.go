package policy_test

import (
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const identicalRebaseKey = "gates.identical_rebase.stage"

func TestIdenticalRebaseStage_DefaultsToShadowWhenUnset(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"an empty policy":          `{}`,
		"a gates block without":    `{"gates": {"contract_gate": "enforce"}}`,
		"an empty identical block": `{"gates": {"identical_rebase": {}}}`,
	} {
		p, err := policy.Parse([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := p.GatesConfig().IdenticalRebaseStage; got != "shadow" {
			t.Errorf("%s: stage = %q, want shadow", name, got)
		}
	}
}

func TestIdenticalRebaseStage_TakesTheGateWordsAndRefusesAdvisory(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{"off": "off", "0": "0", "shadow": "shadow", "enforce": "enforce"} {
		p, err := policy.Parse([]byte(`{"gates": {"identical_rebase": {"stage": "` + word + `"}}}`))
		if err != nil {
			t.Fatalf("%q: %v", word, err)
		}
		if got := p.GatesConfig().IdenticalRebaseStage; got != want {
			t.Errorf("%q: stage = %q, want %q", word, got, want)
		}
	}
	if _, err := policy.Parse([]byte(`{"gates": {"identical_rebase": {"stage": "advisory"}}}`)); err == nil {
		t.Fatal("advisory is not a gate word")
	}
}

func TestIdenticalRebaseStage_IsANamedStageKeyAndReadsThroughEffectiveStages(t *testing.T) {
	t.Parallel()
	var field policy.StageField
	for _, f := range policy.StageFields() {
		if f.Path == identicalRebaseKey {
			field = f
		}
	}
	if field.Path == "" {
		t.Fatalf("StageFields lacks %s", identicalRebaseKey)
	}
	if field.TypeName != reflect.TypeOf(config.GateStageSetting("")).String() {
		t.Errorf("type name %q, want the named GateStageSetting", field.TypeName)
	}
	p, err := policy.Parse([]byte(`{"gates": {"identical_rebase": {"stage": "enforce"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var block policy.IdenticalRebasePolicy = *p.Gates.IdenticalRebase
	if block.Stage != "enforce" {
		t.Fatalf("the parsed block = %+v, want stage enforce", block)
	}
	stages, err := p.EffectiveStages()
	if err != nil || stages[identicalRebaseKey] != "enforce" {
		t.Fatalf("EffectiveStages[%s] = %q (err %v), want enforce", identicalRebaseKey, stages[identicalRebaseKey], err)
	}
	unset, err := policy.Policy{}.EffectiveStages()
	if err != nil || unset[identicalRebaseKey] != "shadow" {
		t.Fatalf("an unset key reads %q (err %v), want shadow", unset[identicalRebaseKey], err)
	}
}
