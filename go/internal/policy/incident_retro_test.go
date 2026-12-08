package policy_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestIncidentRetro_FirstValuesOfTheFourPlannedKeys(t *testing.T) {
	t.Parallel()
	p, err := policy.Parse([]byte(`{}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.IncidentRetroRepeatRecords() != 2 || p.IncidentRetroShareTrigger() != 0.20 || p.IncidentRetroEffectivenessWaves() != 3 || p.IncidentRetroRetryRatioBudget() != 0.10 {
		t.Errorf("defaults = %d %v %d %v, want 2 0.2 3 0.1", p.IncidentRetroRepeatRecords(), p.IncidentRetroShareTrigger(), p.IncidentRetroEffectivenessWaves(), p.IncidentRetroRetryRatioBudget())
	}
}

func TestIncidentRetro_OverridesAndNonPositiveValuesFallBackToTheDefaults(t *testing.T) {
	t.Parallel()
	set, err := policy.Parse([]byte(`{"incident":{"retro":{"repeat_records":3,"share_trigger":0.5,"effectiveness_waves":5,"retry_ratio_budget":0.25}}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if set.IncidentRetroRepeatRecords() != 3 || set.IncidentRetroShareTrigger() != 0.5 || set.IncidentRetroEffectivenessWaves() != 5 || set.IncidentRetroRetryRatioBudget() != 0.25 {
		t.Errorf("overrides = %d %v %d %v", set.IncidentRetroRepeatRecords(), set.IncidentRetroShareTrigger(), set.IncidentRetroEffectivenessWaves(), set.IncidentRetroRetryRatioBudget())
	}
	bad, err := policy.Parse([]byte(`{"incident":{"retro":{"repeat_records":0,"share_trigger":-1,"effectiveness_waves":-2,"retry_ratio_budget":0}}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if bad.IncidentRetroRepeatRecords() != 2 || bad.IncidentRetroShareTrigger() != 0.20 || bad.IncidentRetroEffectivenessWaves() != 3 || bad.IncidentRetroRetryRatioBudget() != 0.10 {
		t.Errorf("non-positive values must give the defaults, got %d %v %d %v", bad.IncidentRetroRepeatRecords(), bad.IncidentRetroShareTrigger(), bad.IncidentRetroEffectivenessWaves(), bad.IncidentRetroRetryRatioBudget())
	}
}

func TestIncidentRetro_AnIncidentBlockWithoutARetroBlockKeepsTheEvidenceKeys(t *testing.T) {
	t.Parallel()
	p, err := policy.Parse([]byte(`{"incident":{"evidence":{"source_cap_bytes":4000}}}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.IncidentEvidenceSourceCapBytes() != 4000 || p.IncidentRetroRepeatRecords() != 2 {
		t.Errorf("source cap %d repeat %d, want 4000 and 2", p.IncidentEvidenceSourceCapBytes(), p.IncidentRetroRepeatRecords())
	}
}

func TestIncidentRestartMode_DefaultsToShadowAndOnlyEnforceEnforces(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		p    policy.Policy
		want string
	}{
		"absent":  {policy.Policy{}, policy.IncidentRestartModeShadow},
		"empty":   {policy.Policy{Incident: &policy.IncidentPolicy{Restart: &policy.IncidentRestartPolicy{}}}, policy.IncidentRestartModeShadow},
		"unknown": {policy.Policy{Incident: &policy.IncidentPolicy{Restart: &policy.IncidentRestartPolicy{Mode: "strict"}}}, policy.IncidentRestartModeShadow},
		"shadow":  {policy.Policy{Incident: &policy.IncidentPolicy{Restart: &policy.IncidentRestartPolicy{Mode: "shadow"}}}, policy.IncidentRestartModeShadow},
		"enforce": {policy.Policy{Incident: &policy.IncidentPolicy{Restart: &policy.IncidentRestartPolicy{Mode: "enforce"}}}, policy.IncidentRestartModeEnforce},
	} {
		if got := tc.p.IncidentRestartMode(); got != tc.want {
			t.Errorf("%s: mode = %q, want %q", name, got, tc.want)
		}
	}
}
