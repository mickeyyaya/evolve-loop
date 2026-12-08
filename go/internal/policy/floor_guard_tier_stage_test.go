package policy_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestFloorGuardTierStage_DefaultsToShadowWhenUnset(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"no gates block":          `{}`,
		"an empty gates block":    `{"gates": {}}`,
		"an empty floor block":    `{"gates": {"floor_guard_tier": {}}}`,
		"another gate stage only": `{"gates": {"identical_rebase": {"stage": "enforce"}}}`,
	} {
		p, err := policy.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := p.GatesConfig().FloorGuardTierStage; got != "shadow" {
			t.Errorf("%s: stage = %q, want shadow", name, got)
		}
	}
}

func TestFloorGuardTierStage_TakesTheGateWordsAndRefusesAdvisory(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]string{"off": "off", "0": "0", "shadow": "shadow", "enforce": "enforce"} {
		p, err := policy.Parse([]byte(`{"gates": {"floor_guard_tier": {"stage": "` + word + `"}}}`))
		if err != nil {
			t.Fatalf("%s: %v", word, err)
		}
		if got := p.GatesConfig().FloorGuardTierStage; got != want {
			t.Errorf("stage %q reads as %q, want %q", word, got, want)
		}
	}
	if _, err := policy.Parse([]byte(`{"gates": {"floor_guard_tier": {"stage": "advisory"}}}`)); err == nil {
		t.Error("advisory is not a gate word and must be refused")
	}
	p, err := policy.Parse([]byte(`{"gates": {"floor_guard_tier": {"stage": "enforce"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var block policy.FloorGuardTierPolicy = *p.Gates.FloorGuardTier
	if block.Stage != "enforce" {
		t.Fatalf("the parsed block = %+v, want stage enforce", block)
	}
}
