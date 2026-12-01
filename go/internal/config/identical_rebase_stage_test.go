package config_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

func offStages(identicalRebase string) config.PolicyStages {
	return config.PolicyStages{
		ContractGate: "off", EvalGate: "off", TriageCapGate: "off", TopNGate: "off", ReviewGate: "off",
		PhaseRecovery: "off", SpineFloor: "off", FatalPane: "off", RouterReplan: "off", ParallelEvaluate: "off",
		IdenticalRebase: identicalRebase,
	}
}

func TestApplyPolicyStages_ProjectsTheIdenticalRebaseStage(t *testing.T) {
	t.Parallel()
	for word, want := range map[string]config.Stage{"off": config.StageOff, "shadow": config.StageShadow, "enforce": config.StageEnforce} {
		got, ws := config.New().ApplyPolicyStages(config.RoutingConfig{}, offStages(word))
		if got.IdenticalRebase != want || len(ws) != 0 {
			t.Errorf("%q: IdenticalRebase = %v (warnings %+v), want %v", word, got.IdenticalRebase, ws, want)
		}
	}
}

func TestApplyPolicyStages_ATypoInTheIdenticalRebaseStageWarnsAndReadsOff(t *testing.T) {
	t.Parallel()
	in := config.RoutingConfig{}
	in.IdenticalRebase = config.StageEnforce

	got, ws := config.New().ApplyPolicyStages(in, offStages("enfroce"))

	if got.IdenticalRebase != config.StageOff {
		t.Errorf("a typo reads %v, want off: a skip never turns on by accident", got.IdenticalRebase)
	}
	if len(ws) != 1 || ws[0].Fields["key"] != "gates.identical_rebase.stage" {
		t.Errorf("warnings = %+v, want one naming gates.identical_rebase.stage", ws)
	}
}

func TestApplyPolicyStages_AnUnsetIdenticalRebaseStageKeepsTheCompiledDefault(t *testing.T) {
	t.Parallel()
	loaded, _ := config.Load("/nonexistent/phase-registry.json")
	if loaded.IdenticalRebase != config.StageShadow {
		t.Fatalf("compiled default = %v, want shadow", loaded.IdenticalRebase)
	}

	got, ws := config.New().ApplyPolicyStages(loaded, offStages(""))

	if got.IdenticalRebase != config.StageShadow || len(ws) != 0 {
		t.Errorf("an empty projection gave %v with warnings %+v, want the default shadow kept", got.IdenticalRebase, ws)
	}
}
