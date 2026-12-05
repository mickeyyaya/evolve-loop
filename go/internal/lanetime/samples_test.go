package lanetime

import (
	"reflect"
	"testing"
	"time"
)

func TestSamplesOf_GivesEachSpanItsOwnTimeModelHostLockWaitAndGateTimes(t *testing.T) {
	cycle := Cycle{
		ID: 9,
		Spans: []Span{
			{Phase: "build", Start: at("10:00"), End: at("10:40"), Verdict: "PASS"},
			{Phase: "audit", Start: at("10:45"), End: at("10:55")},
		},
		Calls: []Call{
			{Phase: "build", CLI: "claude-tmux", Start: at("10:00"), End: at("10:10")},
			{Phase: "build", CLI: "claude-tmux", Start: at("10:20"), End: at("10:30")},
		},
		LockWaits: []LockWait{{At: at("10:35"), Wait: 4 * time.Minute}},
	}

	got := SamplesOf([]Cycle{cycle})

	want := []CycleSample{{Cycle: 9, Lane: 55 * time.Minute, Phases: []PhaseSample{
		{Phase: "build", Start: at("10:00"), End: at("10:40"), Verdict: "PASS", Time: 40 * time.Minute, Model: 20 * time.Minute, Host: 20 * time.Minute, LockWait: 4 * time.Minute, LockWaitGate: 4 * time.Minute, Gates: []time.Duration{10 * time.Minute, 10 * time.Minute}},
		{Phase: "audit", Start: at("10:45"), End: at("10:55"), Time: 10 * time.Minute, Host: 10 * time.Minute, Gates: []time.Duration{}},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("samples = %+v\nwant      %+v", got, want)
	}
}

func TestSamplesOf_ALockWaitIsCountedInOneSpanOnlyAndNeverAboveTheHostTime(t *testing.T) {
	cycle := Cycle{
		ID: 1,
		Spans: []Span{
			{Phase: "build", Start: at("10:00"), End: at("10:30")},
			{Phase: "build", Start: at("10:00"), End: at("10:30")},
		},
		Calls:     []Call{{Phase: "build", Start: at("10:00"), End: at("10:25")}},
		LockWaits: []LockWait{{At: at("10:10"), Wait: 40 * time.Minute}},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases

	if got[0].LockWait != 30*time.Minute || got[1].LockWait != 0 {
		t.Errorf("lock waits = %v and %v, want 30m (clamped to host) and 0 (already counted)", got[0].LockWait, got[1].LockWait)
	}
}

func TestSamplesOf_ARecordOnASharedPhaseEdgeLandsInTheSpanTheCycleRuleNames(t *testing.T) {
	cycle := Cycle{
		ID: 1,
		Spans: []Span{
			{Phase: "build", Start: at("10:10"), End: at("10:20")},
			{Phase: "build", Start: at("10:20"), End: at("10:30")},
		},
		Calls:     []Call{{Phase: "build", Start: at("10:20"), End: at("10:22")}},
		LockWaits: []LockWait{{At: at("10:20"), Wait: time.Minute}},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases

	if i := cycle.SpanOfCall(cycle.Calls[0]); i != 1 || got[0].Model != 0 || got[1].Model != 2*time.Minute || len(got[0].Gates) != 0 || !reflect.DeepEqual(got[1].Gates, []time.Duration{8 * time.Minute}) {
		t.Errorf("call: SpanOfCall %d, models %v and %v, gates %v and %v, want span 1, 0 and 2m, none and [8m]", i, got[0].Model, got[1].Model, got[0].Gates, got[1].Gates)
	}
	if i := cycle.SpanOfLockWait(cycle.LockWaits[0]); i != 0 || got[0].LockWait != time.Minute || got[1].LockWait != 0 {
		t.Errorf("lock wait: SpanOfLockWait %d, waits %v and %v, want span 0, 1m and 0", i, got[0].LockWait, got[1].LockWait)
	}
}

func TestSamplesOf_OverlappingCallsNeverMakeTheModelTimeExceedTheSpanOrTheHostTimeNegative(t *testing.T) {
	cycle := Cycle{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:30")}},
		Calls: []Call{
			{Phase: "build", Start: at("10:00"), End: at("10:25")},
			{Phase: "build", Start: at("10:05"), End: at("10:30")},
		},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases[0]

	if got.Model != 30*time.Minute || got.Host != 0 {
		t.Errorf("model = %v host = %v, want 30m model (the span time, not the 50m call sum) and 0 host", got.Model, got.Host)
	}
}

func TestPhases_TheSamplesOfAWaveSumToItsPhaseTotals(t *testing.T) {
	cases := map[string][]Cycle{
		"overlapping calls and a lock wait in one of two spans": {{
			ID:        1,
			Spans:     []Span{{Phase: "build", Start: at("10:00"), End: at("10:30")}, {Phase: "build", Start: at("11:00"), End: at("11:30")}},
			Calls:     []Call{{Phase: "build", Start: at("10:00"), End: at("10:25")}, {Phase: "build", Start: at("10:05"), End: at("10:30")}},
			LockWaits: []LockWait{{At: at("10:10"), Wait: 20 * time.Minute}},
		}},
		"a call that ends after its span": {{
			ID:    2,
			Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:10")}},
			Calls: []Call{{Phase: "build", Start: at("10:05"), End: at("10:20")}},
		}},
		"two cycles and two phases": {
			{ID: 3, Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:40")}, {Phase: "audit", Start: at("10:45"), End: at("10:55")}},
				Calls:     []Call{{Phase: "build", Start: at("10:00"), End: at("10:10")}, {Phase: "build", Start: at("10:20"), End: at("10:30")}},
				LockWaits: []LockWait{{At: at("10:35"), Wait: 4 * time.Minute}}},
			{ID: 4, Spans: []Span{{Phase: "build", Start: at("12:00"), End: at("12:20")}}, LockWaits: []LockWait{{At: at("12:10"), Wait: 30 * time.Minute}}},
		},
	}
	for name, cycles := range cases {
		t.Run(name, func(t *testing.T) {
			sums := map[string]PhaseSample{}
			for _, cs := range SamplesOf(cycles) {
				for _, p := range cs.Phases {
					s := sums[p.Phase]
					s.Time, s.Model, s.Host, s.LockWait = s.Time+p.Time, s.Model+p.Model, s.Host+p.Host, s.LockWait+p.LockWait
					sums[p.Phase] = s
				}
			}
			for _, stat := range Phases(cycles).Phases {
				s := sums[stat.Phase]
				if stat.Time != s.Time || stat.Model != s.Model || stat.Host != s.Host || stat.LockWait != s.LockWait {
					t.Errorf("%s: phases time %v model %v host %v lock %v, samples sum to time %v model %v host %v lock %v", stat.Phase, stat.Time, stat.Model, stat.Host, stat.LockWait, s.Time, s.Model, s.Host, s.LockWait)
				}
			}
		})
	}
}

func TestSamplesOf_NoCycleGivesNoSamples(t *testing.T) {
	if got := SamplesOf(nil); len(got) != 0 {
		t.Errorf("samples = %+v, want none", got)
	}
}
