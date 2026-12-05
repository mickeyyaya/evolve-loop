package policy_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestIncidentRetroPolicy_TheBlockCarriesTheFourKeys(t *testing.T) {
	t.Parallel()
	p := policy.Policy{Incident: &policy.IncidentPolicy{Retro: &policy.IncidentRetroPolicy{RepeatRecords: 4, ShareTrigger: 0.4, EffectivenessWaves: 6, RetryRatioBudget: 0.3}}}
	if p.IncidentRetroRepeatRecords() != 4 || p.IncidentRetroShareTrigger() != 0.4 || p.IncidentRetroEffectivenessWaves() != 6 || p.IncidentRetroRetryRatioBudget() != 0.3 {
		t.Errorf("the typed block did not reach the accessors: %d %v %d %v", p.IncidentRetroRepeatRecords(), p.IncidentRetroShareTrigger(), p.IncidentRetroEffectivenessWaves(), p.IncidentRetroRetryRatioBudget())
	}
}
