package lanetime

import (
	"testing"
	"time"
)

var operatorChosenCloseCauses = []string{"operator_stop", "system_halt", "run_cap"}

func closingPoolWave() WaveInput {
	start := at("00:00")
	return WaveInput{
		Number: 1, PID: 7, Start: start, End: at("10:00"),
		Samples: []Sample{
			{At: at("00:00"), Live: 5, Target: 5, PID: 7, Code: poolLaunchedCode},
			{At: at("04:00"), Live: 3, Target: 5, PID: 7, Code: poolUnderfilledCode, Cause: "family_held"},
			{At: at("06:00"), Live: 2, Target: 5, PID: 7, Code: poolUnderfilledCode, Cause: "operator_stop"},
			{At: at("09:00"), Live: 4, Target: 5, PID: 7, Code: poolUnderfilledCode, Cause: "bench"},
		},
	}
}

func withHostGateBuild(in WaveInput) WaveInput {
	start := at("10:00")
	in.Cycles = []Cycle{{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: start, End: start.Add(100 * time.Minute), Verdict: "PASS"}},
		Calls: []Call{{Phase: "build", Start: start, End: start.Add(30 * time.Minute)}},
	}}
	return in
}

func TestCheck_IdleSlotsOfAnOperatorChosenPoolCloseLeaveTheWaveOut(t *testing.T) {
	for _, cause := range operatorChosenCloseCauses {
		got := Check(serialLaneWave(idlePeriod{"10:10", cause}), checkBounds)
		if got.Status == StatusBreach {
			t.Errorf("cause %q: status %q reasons %v, want ok or left_out: the pool was closed on purpose, so the free slots are not a latency defect", cause, got.Status, got.Reasons)
		}
	}
}

func TestCheck_AnOperatorChosenCloseCarriesAReasonSoTheOperatorSeesWhyTheWaveWasLeftOut(t *testing.T) {
	got := Check(serialLaneWave(idlePeriod{"10:10", "operator_stop"}), checkBounds)
	if got.Status != StatusLeftOut || len(got.Reasons) == 0 {
		t.Errorf("status %q reasons %v, want left_out with a reason", got.Status, got.Reasons)
	}
}

func TestCheck_AWaveShapedLikeAFleetWithFamilyHoldsAndAnOperatorStopIsNotABreach(t *testing.T) {
	got := Check(closingPoolWave(), checkBounds)
	if got.Status == StatusBreach {
		t.Errorf("status %q reasons %v live %.3f, want ok or left_out: 13 of 14 free slot-hours came from family_held and operator_stop", got.Status, got.Reasons, got.LiveShare)
	}
}

func TestCheck_AnOperatorStopDoesNotExcuseIdleSlotsOfADefectCauseBesideIt(t *testing.T) {
	got := Check(serialLaneWave(idlePeriod{"10:10", "operator_stop"}, idlePeriod{"11:00", "admission_refused"}), checkBounds)
	if got.Status != StatusBreach {
		t.Errorf("status %q reasons %v, want breach: 8 of 9 hours idle with admission_refused", got.Status, got.Reasons)
	}
}

func TestCheck_AnOperatorStopDoesNotHideAHostGateBreach(t *testing.T) {
	got := Check(withHostGateBuild(serialLaneWave(idlePeriod{"10:10", "operator_stop"})), checkBounds)
	if got.Status != StatusBreach || got.GateShare <= checkBounds.MaxGateShare {
		t.Errorf("status %q gate share %v, want a breach on the host gate share beside an operator stop", got.Status, got.GateShare)
	}
}

func TestCheck_ADefectCauseOfTheClosingPoolFamilyStillBreaches(t *testing.T) {
	for _, cause := range []string{"disk_floor", "host_pressure", "bench", "admission_refused"} {
		got := Check(serialLaneWave(idlePeriod{"10:10", cause}), checkBounds)
		if got.Status != StatusBreach {
			t.Errorf("cause %q: status %q, want breach: a host floor or a refusal is a real shortfall", cause, got.Status)
		}
	}
}
