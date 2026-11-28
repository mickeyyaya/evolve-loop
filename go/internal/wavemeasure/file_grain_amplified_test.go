package wavemeasure_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/wavemeasure"
)

func TestCompute_FileGrainRateEdgeCases(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   wavemeasure.Facts
		want float64
	}{
		{"no facts", wavemeasure.Facts{}, 0},
		{"admissions without failures", wavemeasure.Facts{FileGrainAdmissions: 7}, 0},
		{"every admission failed", wavemeasure.Facts{FileGrainAdmissions: 3, FileGrainFailures: 3}, 1},
		{"large counts", wavemeasure.Facts{FileGrainAdmissions: 1000000, FileGrainFailures: 250000}, 0.25},
	}
	for _, c := range cases {
		got := wavemeasure.Compute(c.in, at(0))
		if got.FileGrainFailureRate != c.want {
			t.Errorf("%s: rate = %v, want %v", c.name, got.FileGrainFailureRate, c.want)
		}
	}
}

func TestCompute_FileGrainFieldsAppearInJSONForAnEmptyRun(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(wavemeasure.Compute(wavemeasure.Facts{}, at(0)))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"file_grain_admissions":0`, `"file_grain_failures":0`, `"file_grain_failure_rate":0`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json = %s, want %s", raw, key)
		}
	}
}

func TestCompute_FileGrainCountsDoNotChangeOptimisticMeasures(t *testing.T) {
	t.Parallel()
	base := wavemeasure.Compute(wavemeasure.Facts{OptimisticAdmissions: 4, OptimisticFailures: 1}, at(0))
	with := wavemeasure.Compute(wavemeasure.Facts{OptimisticAdmissions: 4, OptimisticFailures: 1, FileGrainAdmissions: 9, FileGrainFailures: 9}, at(0))
	if base.OptimisticAdmissions != with.OptimisticAdmissions || base.OptimisticFailures != with.OptimisticFailures || base.OptimisticFailureRate != with.OptimisticFailureRate {
		t.Errorf("optimistic measures changed: %+v vs %+v", base, with)
	}
}
