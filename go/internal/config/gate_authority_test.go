package config_test

import (
	"fmt"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type gateStages struct {
	Eval, Contract, TriageCap, TopN config.Stage
}

func effectiveGateStages(cfg config.RoutingConfig, gates policy.GatesConfig) gateStages {
	cfg, _ = config.New().ApplyPolicyStages(cfg, config.PolicyStages{
		ContractGate: gates.ContractGate, EvalGate: gates.EvalGate, TriageCapGate: gates.TriageCapGate, TopNGate: gates.TopNGate, ReviewGate: gates.ReviewGate,
	})
	return gateStages{Eval: cfg.EvalGate, Contract: cfg.ContractGate, TriageCap: cfg.TriageCapGate, TopN: cfg.TopNGate}
}

func rolloutBeforeTheLiteralsWereRemoved() config.RoutingConfig {
	cfg, _ := config.Load("/nonexistent/phase-registry.json")
	cfg.EvalGate, cfg.ContractGate, cfg.TriageCapGate, cfg.TopNGate = config.StageEnforce, config.StageEnforce, config.StageEnforce, config.StageEnforce
	return cfg
}

func TestGateStages_EffectiveStageIsTheSameBeforeAndAfterTheRolloutLiteralsWereRemoved(t *testing.T) {
	t.Parallel()
	before := rolloutBeforeTheLiteralsWereRemoved()
	after, _ := config.Load("/nonexistent/phase-registry.json")
	policies := map[string]policy.Policy{"default": {}}
	for _, v := range []string{"off", "shadow", "enforce"} {
		policies["all-"+v] = policy.Policy{Gates: &policy.GatesPolicy{EvalGate: v, ContractGate: v, TriageCapGate: v, TopNGate: v}}
		policies["eval-"+v] = policy.Policy{Gates: &policy.GatesPolicy{EvalGate: v}}
		policies["contract-"+v] = policy.Policy{Gates: &policy.GatesPolicy{ContractGate: v}}
		policies["triage-"+v] = policy.Policy{Gates: &policy.GatesPolicy{TriageCapGate: v}}
		policies["topn-"+v] = policy.Policy{Gates: &policy.GatesPolicy{TopNGate: v}}
	}
	for name, pol := range policies {
		gates := pol.GatesConfig()
		want, got := effectiveGateStages(before, gates), effectiveGateStages(after, gates)
		if want != got {
			t.Errorf("%s: effective stages changed: before %+v, after %+v", name, want, got)
		}
	}
}

func TestGateStages_TheDefaultPolicyAuthorsEnforceForEachOfTheFourGates(t *testing.T) {
	t.Parallel()
	after, _ := config.Load("/nonexistent/phase-registry.json")
	got := effectiveGateStages(after, policy.Policy{}.GatesConfig())
	want := gateStages{Eval: config.StageEnforce, Contract: config.StageEnforce, TriageCap: config.StageEnforce, TopN: config.StageEnforce}
	if got != want {
		t.Errorf("default policy effective stages = %+v, want %+v", got, want)
	}
	if fmt.Sprint(after.EvalGate, after.ContractGate, after.TriageCapGate, after.TopNGate) != fmt.Sprint(config.StageOff, config.StageOff, config.StageOff, config.StageOff) {
		t.Errorf("the config default must not author the four gate stages: %v %v %v %v", after.EvalGate, after.ContractGate, after.TriageCapGate, after.TopNGate)
	}
}
