package policy

import (
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgate"
)

func TestParse_TheItemGateDefaultsAreShadowShadowAndTheCapOfTheDecider(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{}`, `{"workflow": {}}`, `{"workflow": {"item_gate": {}}}`, `{"workflow": {"item_gate": {"spec": {}, "size": {}}}}`} {
		p, err := Parse([]byte(body))
		var c ItemGateConfig = p.WorkflowConfig().ItemGate
		want := ItemGateConfig{SpecStage: config.StageShadow, SizeStage: config.StageShadow, MaxFiles: itemgate.DefaultMaxFiles}
		if err != nil || c != want {
			t.Errorf("%s: config = %+v, %v, want %+v", body, c, err, want)
		}
	}
}

func TestParse_TheItemGateKeysSetEachStageAndTheCap(t *testing.T) {
	t.Parallel()
	p, err := Parse([]byte(`{"workflow": {"item_gate": {"spec": {"stage": "off"}, "size": {"stage": "off", "max_files": 20}}}}`))
	c := p.WorkflowConfig().ItemGate
	if err != nil || c != (ItemGateConfig{SpecStage: config.StageOff, SizeStage: config.StageOff, MaxFiles: 20}) {
		t.Errorf("config = %+v, %v", c, err)
	}
	p, err = Parse([]byte(`{"workflow": {"item_gate": {"size": {"max_files": 1}}}}`))
	if c = p.WorkflowConfig().ItemGate; err != nil || c.MaxFiles != 1 || c.SizeStage != config.StageShadow {
		t.Errorf("config = %+v, %v, want cap 1 with the stage left at shadow", c, err)
	}
}

func TestParse_TheItemGateCapRefusesAValueOutsideOneToTwenty(t *testing.T) {
	t.Parallel()
	for v, refused := range map[string]bool{"0": true, "1": false, "20": false, "21": true, "-1": true} {
		_, err := Parse([]byte(`{"workflow": {"item_gate": {"size": {"max_files": ` + v + `}}}}`))
		if got := errors.Is(err, ErrItemGateCapRange); got != refused {
			t.Errorf("max_files = %s: err = %v, want a range refusal = %v", v, err, refused)
		}
	}
}

func TestParse_TheItemGateRefusesAStageWordThatIsNotKnown(t *testing.T) {
	t.Parallel()
	for _, rule := range []string{"spec", "size"} {
		if _, err := Parse([]byte(`{"workflow": {"item_gate": {"` + rule + `": {"stage": "advisory"}}}}`)); err == nil {
			t.Errorf("%s stage advisory: want a refusal", rule)
		}
		if _, err := Parse([]byte(`{"workflow": {"item_gate": {"` + rule + `": {"stage": "shadow"}}}}`)); err != nil {
			t.Errorf("%s stage shadow: %v, want it accepted", rule, err)
		}
	}
}

func TestParse_TheItemGateRefusesEnforceForEachRuleAndAcceptsOff(t *testing.T) {
	t.Parallel()
	for _, rule := range []string{"spec", "size"} {
		if _, err := Parse([]byte(`{"workflow": {"item_gate": {"` + rule + `": {"stage": "enforce"}}}}`)); !errors.Is(err, ErrItemGateEnforceUnavailable) {
			t.Errorf("%s enforce: err = %v, want ErrItemGateEnforceUnavailable", rule, err)
		}
		if _, err := Parse([]byte(`{"workflow": {"item_gate": {"` + rule + `": {"stage": "off"}}}}`)); err != nil {
			t.Errorf("%s off: %v, want it accepted", rule, err)
		}
	}
}

func TestItemGateConfig_ABuiltPolicyWithAnUnknownStageHoldsShadow(t *testing.T) {
	t.Parallel()
	p := Policy{Workflow: &WorkflowPolicy{ItemGate: &ItemGatePolicy{
		Spec: &ItemGateSpecPolicy{Stage: "advisory"},
		Size: &ItemGateSizePolicy{Stage: "advisory"},
	}}}
	if c := p.itemGateConfig(); c.SpecStage != config.StageShadow || c.SizeStage != config.StageShadow {
		t.Errorf("config = %+v, want shadow for both", c)
	}
}
