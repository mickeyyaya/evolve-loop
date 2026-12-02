package lanetime

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
	"time"
)

const wave194Snapshot = "../../../docs/research/pipeline-health-readings/2026-12-02/latency-reference-194.json"

func rowNamed(t *testing.T, rows []NoiseRow, name string) NoiseRow {
	t.Helper()
	for _, r := range rows {
		if r.Metric == name {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", name, rows)
	return NoiseRow{}
}

func modelCycle(id int, phase string, models ...time.Duration) CycleSample {
	c := CycleSample{Cycle: id, Lane: time.Hour}
	for _, m := range models {
		c.Phases = append(c.Phases, PhaseSample{Phase: phase, Model: m, Time: m})
	}
	return c
}

func laneCycle(id int, lane time.Duration, shipVerdicts ...string) CycleSample {
	c := CycleSample{Cycle: id, Lane: lane}
	for _, v := range shipVerdicts {
		c.Phases = append(c.Phases, PhaseSample{Phase: "ship", Verdict: v})
	}
	return c
}

func TestNoiseReading_ReproducesTheWave194Values(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(wave194Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var snapshot struct {
		Samples []CycleSample `json:"samples"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}

	rows := NoiseOf([][]CycleSample{snapshot.Samples})

	for _, want := range []struct {
		metric string
		n      int
		sLog   float64
	}{
		{"lane time, shipped cycles", 16, 1.21},
		{"triage call duration", 34, 0.16},
		{"scout call duration", 34, 0.20},
		{"audit call duration", 60, 0.74},
	} {
		got := rowNamed(t, rows, want.metric)
		if got.N != want.n || math.Abs(got.SLog-want.sLog) > 0.01 {
			t.Errorf("%s: n %d s_log %.4f, want n %d s_log %.2f within 0.01", want.metric, got.N, got.SLog, want.n, want.sLog)
		}
	}
	if all := rowNamed(t, rows, "lane time, all started cycles"); all.N != 34 {
		t.Errorf("all started cycles: n %d, want 34", all.N)
	}
	if shipped := rowNamed(t, rows, "lane time, shipped cycles"); shipped.GeoMean.Round(time.Minute) != 152*time.Minute {
		t.Errorf("shipped geometric mean = %v, want 152m", shipped.GeoMean.Round(time.Minute))
	}
	for _, want := range []struct {
		metric             string
		mde                float64
		perArm20, perArm2x int
	}{
		{"lane time, shipped cycles", 5.5, 705, 49},
		{"triage call duration", 1.17, 13, 4},
		{"scout call duration", 1.21, 20, 4},
	} {
		got := rowNamed(t, rows, want.metric)
		if math.Abs(got.MDE-want.mde) > 0.05 || got.PerArm20 != want.perArm20 || got.PerArm2x != want.perArm2x {
			t.Errorf("%s: MDE %.3f, n per arm %d and %d; want the F1.2 values %.2f, %d and %d", want.metric, got.MDE, got.PerArm20, got.PerArm2x, want.mde, want.perArm20, want.perArm2x)
		}
	}
}

func TestNoiseReading_SaysNTooSmallBelowFour(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		models []time.Duration
		wantN  int
	}{
		{"no model time", []time.Duration{0}, 0},
		{"three", []time.Duration{time.Minute, 2 * time.Minute, 3 * time.Minute}, 3},
	} {
		waves := [][]CycleSample{{modelCycle(1, "scout", tc.models...)}}

		row := rowNamed(t, NoiseOf(waves), "scout call duration")

		if !row.TooSmall || row.N != tc.wantN || row.SLog != 0 || row.MDE != 0 || row.PerArm20 != 0 || row.PerArm2x != 0 || row.GeoMean != 0 {
			t.Errorf("%s: row = %+v, want n %d, too small and no s_log or MDE", tc.name, row, tc.wantN)
		}
	}
}

func TestNoiseReading_FourSamplesAreEnoughButFourWavesOfOneAreNot(t *testing.T) {
	t.Parallel()
	four := [][]CycleSample{{modelCycle(1, "scout", time.Minute, 2*time.Minute, 3*time.Minute, 4*time.Minute)}}
	single := [][]CycleSample{
		{modelCycle(1, "scout", time.Minute)}, {modelCycle(2, "scout", 2*time.Minute)},
		{modelCycle(3, "scout", 3*time.Minute)}, {modelCycle(4, "scout", 4*time.Minute)},
	}

	enough := rowNamed(t, NoiseOf(four), "scout call duration")
	noDegrees := rowNamed(t, NoiseOf(single), "scout call duration")

	if enough.TooSmall || enough.SLog <= 0 {
		t.Errorf("four samples: %+v, want a reading", enough)
	}
	if !noDegrees.TooSmall || noDegrees.N != 4 {
		t.Errorf("four waves of one sample: %+v, want n 4 and too small: no wave has a within-wave variance", noDegrees)
	}
}

func TestNoiseReading_AWaveWithNoSampleOfAMetricAddsNothingToIt(t *testing.T) {
	t.Parallel()
	four := modelCycle(1, "scout", time.Minute, 2*time.Minute, 3*time.Minute, 4*time.Minute)
	waves := [][]CycleSample{{four}, {modelCycle(2, "scout", 0)}}

	got := rowNamed(t, NoiseOf(waves), "scout call duration")
	alone := rowNamed(t, NoiseOf(waves[:1]), "scout call duration")

	if !reflect.DeepEqual(got, alone) {
		t.Errorf("row = %+v, want %+v: the empty wave changes nothing", got, alone)
	}
}

func TestNoiseReading_PoolsTheVarianceWithinEachWave(t *testing.T) {
	t.Parallel()
	spread := func(centre time.Duration) []time.Duration {
		return []time.Duration{centre / 2, centre, centre, 2 * centre}
	}
	waves := [][]CycleSample{
		{modelCycle(1, "build", spread(time.Minute)...)},
		{modelCycle(2, "build", spread(100*time.Minute)...)},
	}

	pooled := rowNamed(t, NoiseOf(waves), "build call duration")
	one := rowNamed(t, NoiseOf(waves[:1]), "build call duration")
	merged := rowNamed(t, NoiseOf([][]CycleSample{{waves[0][0], waves[1][0]}}), "build call duration")

	if math.Abs(pooled.SLog-one.SLog) > 1e-9 {
		t.Errorf("pooled s_log %.6f, want the within-wave %.6f: the two waves differ only in their means", pooled.SLog, one.SLog)
	}
	if merged.SLog < 2*pooled.SLog {
		t.Errorf("one merged wave s_log %.4f vs pooled %.4f: the merged one must include the spread between the means", merged.SLog, pooled.SLog)
	}
	if pooled.N != 8 {
		t.Errorf("n = %d, want 8", pooled.N)
	}
}

func TestNoiseReading_TheMDEAndTheNPerArmFollowTheRule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		sLog        float64
		n           int
		mde         float64
		perArm20    int
		perArm2x    int
		mdeDecimals float64
	}{
		{"triage", 0.16, 34, 1.17, 13, 4, 100},
		{"shipped lane time", 1.21, 16, 5.5, 705, 49, 10},
		{"build call", 1.38, 77, 2.43, 917, 64, 100},
		{"no spread", 0, 10, 1, 4, 4, 100},
	} {
		mde := math.Round(mdeRatio(tc.sLog, tc.n)*tc.mdeDecimals) / tc.mdeDecimals
		if mde != tc.mde {
			t.Errorf("%s: MDE = %v, want %v", tc.name, mde, tc.mde)
		}
		if got := nPerArm(tc.sLog, 1.2); got != tc.perArm20 {
			t.Errorf("%s: n per arm for 20%% = %d, want %d", tc.name, got, tc.perArm20)
		}
		if got := nPerArm(tc.sLog, 2); got != tc.perArm2x {
			t.Errorf("%s: n per arm for 2x = %d, want %d", tc.name, got, tc.perArm2x)
		}
	}
}

func TestNoiseReading_TheLaneRowsKeepTheShippedAndTheStartedCyclesApart(t *testing.T) {
	t.Parallel()
	cycles := []CycleSample{
		laneCycle(1, 100*time.Minute, "FAIL", "PASS"),
		laneCycle(2, 200*time.Minute, "PASS"),
		laneCycle(3, 300*time.Minute, "FAIL"),
		laneCycle(4, 400*time.Minute),
		laneCycle(5, 0),
	}

	rows := NoiseOf([][]CycleSample{cycles})

	if shipped := rowNamed(t, rows, "lane time, shipped cycles"); shipped.N != 2 {
		t.Errorf("shipped n = %d, want 2: only a ship phase with PASS counts", shipped.N)
	}
	if all := rowNamed(t, rows, "lane time, all started cycles"); all.N != 4 {
		t.Errorf("all started n = %d, want 4: a cycle with no lane time has no logarithm", all.N)
	}
}

func TestNoiseReading_GivesOneRowForEachPhaseNameInOrderThenTheLaneRows(t *testing.T) {
	t.Parallel()
	waves := [][]CycleSample{{
		modelCycle(1, "triage", time.Minute),
		modelCycle(2, "audit", time.Minute),
		modelCycle(3, "audit", time.Minute),
	}}

	rows := NoiseOf(waves)

	var names []string
	for _, r := range rows {
		names = append(names, r.Metric)
	}
	want := []string{"audit call duration", "triage call duration", "lane time, shipped cycles", "lane time, all started cycles"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("rows = %v, want %v", names, want)
	}
}

func TestNoiseReading_NoWaveStillGivesTheTwoLaneRows(t *testing.T) {
	t.Parallel()
	rows := NoiseOf(nil)

	if len(rows) != 2 || !rows[0].TooSmall || !rows[1].TooSmall {
		t.Errorf("rows = %+v, want the two lane rows, each too small", rows)
	}
}

func TestNoiseReading_ASpanWithNoModelTimeIsNotASample(t *testing.T) {
	t.Parallel()
	waves := [][]CycleSample{{modelCycle(1, "ship", 0, 0, 0, 0, 0)}}

	row := rowNamed(t, NoiseOf(waves), "ship call duration")

	if row.N != 0 || !row.TooSmall {
		t.Errorf("row = %+v, want n 0: a ship span has no model time", row)
	}
}
