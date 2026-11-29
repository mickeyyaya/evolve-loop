package policy

import (
	"errors"
	"testing"
)

func TestInWaveThresholds_CompiledDefaults(t *testing.T) {
	th := DefaultSystemFailurePolicy().Thresholds
	got := [...]int{th.InWaveSharedFaultLanes, th.InWaveWindowMinutes, th.InWaveStallLines, th.InWaveNoShipMinutes, th.InWaveCheckIntervalSeconds, th.InWaveMinLiveLanes}
	want := [...]int{3, 60, 2, 240, 120, 4}
	if got != want {
		t.Fatalf("in-wave thresholds = %v, want %v", got, want)
	}
	checkin := Policy{}.WaveCheckinSettings()
	if th.InWaveMinLiveLanes != checkin.StallMinLiveLanes {
		t.Errorf("the in-wave live-lane floor %d must start equal to the wave.checkin floor %d", th.InWaveMinLiveLanes, checkin.StallMinLiveLanes)
	}
}

func TestInWaveThresholds_AnOverrideWinsAndAnAbsentKeyKeepsTheDefault(t *testing.T) {
	th := loadFailureThresholds(t, `{"failure_policy":{"thresholds":{"in_wave_shared_fault_lanes":5,"in_wave_window_minutes":30,"in_wave_stall_lines":3,"in_wave_no_ship_minutes":300,"in_wave_check_interval_seconds":60,"in_wave_min_live_lanes":6}}}`)
	got := [...]int{th.InWaveSharedFaultLanes, th.InWaveWindowMinutes, th.InWaveStallLines, th.InWaveNoShipMinutes, th.InWaveCheckIntervalSeconds, th.InWaveMinLiveLanes}
	want := [...]int{5, 30, 3, 300, 60, 6}
	if got != want {
		t.Fatalf("overridden in-wave thresholds = %v, want %v", got, want)
	}
	absent := loadFailureThresholds(t, `{"failure_policy":{"thresholds":{"zero_ship_halt":4}}}`)
	if absent.InWaveSharedFaultLanes != 3 || absent.InWaveNoShipMinutes != 240 || absent.ZeroShipHalt != 4 {
		t.Fatalf("a partial override lost a default: %+v", absent)
	}
}

func TestInWaveBrakeStage_DefaultsToShadow(t *testing.T) {
	for name, raw := range map[string]string{
		"absent policy":   `{}`,
		"absent failure":  `{"failure_policy":{}}`,
		"absent block":    `{"failure_policy":{"thresholds":{"zero_ship_halt":2}}}`,
		"empty stage":     `{"failure_policy":{"in_wave_brake":{}}}`,
		"explicit shadow": `{"failure_policy":{"in_wave_brake":{"stage":"shadow"}}}`,
	} {
		stage, err := policyOf(t, raw).InWaveBrakeStage()
		if err != nil || stage != InWaveBrakeShadow {
			t.Errorf("%s: stage = %q, err = %v; want shadow", name, stage, err)
		}
	}
}

func TestInWaveBrakeStage_EnforceIsReadAndAnUnknownStageIsRefused(t *testing.T) {
	stage, err := policyOf(t, `{"failure_policy":{"in_wave_brake":{"stage":"enforce"}}}`).InWaveBrakeStage()
	if err != nil || stage != InWaveBrakeEnforce {
		t.Fatalf("stage = %q, err = %v; want enforce", stage, err)
	}
	_, err = policyOf(t, `{"failure_policy":{"in_wave_brake":{"stage":"loud"}}}`).InWaveBrakeStage()
	if !errors.Is(err, ErrInWaveBrakeStage) {
		t.Fatalf("an unknown stage returned %v; want ErrInWaveBrakeStage", err)
	}
}

func TestInWaveBrakeStage_ReadsTheTypedBlockOfAProgrammaticPolicy(t *testing.T) {
	p := Policy{SystemFailurePolicy: &SystemFailurePolicy{InWaveBrake: &InWaveBrakePolicy{Stage: InWaveBrakeEnforce}}}
	if stage, err := p.InWaveBrakeStage(); err != nil || stage != InWaveBrakeEnforce {
		t.Fatalf("stage = %q, err = %v; want enforce", stage, err)
	}
}

func policyOf(t *testing.T, raw string) Policy {
	t.Helper()
	p, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse(%s): %v", raw, err)
	}
	return p
}
