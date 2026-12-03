package lanetime

import (
	"testing"
	"time"
)

const (
	poolLaunchedCode    = "LOOP_ORCH_LANE_LAUNCHED"
	poolUnderfilledCode = "LOOP_ORCH_POOL_UNDERFILLED"
)

type idlePeriod struct {
	from  string
	cause string
}

func serialLaneWave(idle ...idlePeriod) WaveInput {
	start := at("10:00")
	samples := []Sample{{At: start, Live: 1, Target: 5, PID: 7, Code: poolLaunchedCode}}
	for _, p := range idle {
		samples = append(samples, Sample{At: at(p.from), Live: 1, Target: 5, PID: 7, Code: poolUnderfilledCode, Cause: p.cause})
	}
	return WaveInput{Number: 1, PID: 7, Start: start, End: at("19:00"), Samples: samples}
}

func TestCheck_IdleSlotsTheWholeWaveLongFromAnExcusedCauseLeaveTheWaveOut(t *testing.T) {
	cases := map[string][]idlePeriod{
		"supply empty":              {{"10:10", "supply_empty"}},
		"family held":               {{"10:10", "family_held"}},
		"family held then supply":   {{"10:10", "family_held"}, {"12:00", "supply_empty"}},
		"supply then family held":   {{"10:10", "supply_empty"}, {"15:00", "family_held"}},
		"excused idle on every row": {{"10:10", "supply_empty"}, {"11:00", "supply_empty"}, {"14:00", "family_held"}},
	}
	for name, idle := range cases {
		got := Check(serialLaneWave(idle...), checkBounds)
		if got.Status == StatusBreach {
			t.Errorf("%s: status %q reasons %v, want ok or left_out: the pool itself stamped every idle slot with a cause that is not a latency defect", name, got.Status, got.Reasons)
		}
	}
}

func TestCheck_AnExcusedWaveCarriesAReasonSoTheOperatorSeesWhyItWasLeftOut(t *testing.T) {
	got := Check(serialLaneWave(idlePeriod{"10:10", "supply_empty"}), checkBounds)
	if got.Status != StatusLeftOut || len(got.Reasons) == 0 {
		t.Errorf("status %q reasons %v, want left_out with a reason", got.Status, got.Reasons)
	}
}

func TestCheck_IdleSlotsOfADefectCauseStillBreach(t *testing.T) {
	for _, cause := range []string{"admission_refused", "host_pressure", "bench", unknownCause} {
		got := Check(serialLaneWave(idlePeriod{"10:10", cause}), checkBounds)
		if got.Status != StatusBreach {
			t.Errorf("cause %q: status %q, want breach: one lane of five for nine hours with a defect cause is a real shortfall", cause, got.Status)
		}
	}
}

func TestCheck_ADefectCauseThatHoldsMostIdleHoursBreachesBesideExcusedIdle(t *testing.T) {
	got := Check(serialLaneWave(idlePeriod{"10:10", "supply_empty"}, idlePeriod{"11:00", "admission_refused"}), checkBounds)
	if got.Status != StatusBreach {
		t.Errorf("status %q reasons %v, want breach: 8 of 9 hours idle with admission_refused", got.Status, got.Reasons)
	}
}

func TestCheck_ASmallDefectIdleBesideMostlyExcusedIdleStaysAboveTheFloor(t *testing.T) {
	got := Check(serialLaneWave(idlePeriod{"10:10", "supply_empty"}, idlePeriod{"18:50", "admission_refused"}), checkBounds)
	if got.Status == StatusBreach {
		t.Errorf("status %q reasons %v, want ok or left_out: 10 defect idle minutes of 9 hours", got.Status, got.Reasons)
	}
}

func TestCheck_ExcusedIdleSlotsDoNotHideAHostGateBreach(t *testing.T) {
	in := serialLaneWave(idlePeriod{"10:10", "supply_empty"})
	start := at("10:00")
	in.Cycles = []Cycle{{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: start, End: start.Add(100 * time.Minute), Verdict: "PASS"}},
		Calls: []Call{{Phase: "build", Start: start, End: start.Add(30 * time.Minute)}},
	}}
	got := Check(in, checkBounds)
	if got.Status != StatusBreach || got.GateShare <= checkBounds.MaxGateShare {
		t.Errorf("status %q gate share %v, want a breach on the host gate share beside excused idle", got.Status, got.GateShare)
	}
}

func TestCheck_AWaveWhoseEveryFreeSlotIsExcusedAndNothingIsLiveIsNotABreach(t *testing.T) {
	in := serialLaneWave()
	in.Samples = []Sample{{At: at("10:00"), Live: 0, Target: 5, PID: 7, Code: poolUnderfilledCode, Cause: "supply_empty"}}
	got := Check(in, checkBounds)
	if got.Status == StatusBreach {
		t.Errorf("status %q reasons %v, want ok or left_out: no lane capacity was left to judge", got.Status, got.Reasons)
	}
}
