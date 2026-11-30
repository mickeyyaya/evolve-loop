package orchestrator

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestStageConstants_FollowThePolicyVocabulary(t *testing.T) {
	t.Parallel()
	if StageShadow != string(policy.StageShadow) || StageEnforce != string(policy.StageEnforce) {
		t.Errorf("orchestrator stages = %q, %q, want the policy stages %q, %q", StageShadow, StageEnforce, policy.StageShadow, policy.StageEnforce)
	}
}
