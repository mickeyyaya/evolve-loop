package wavemeasure_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/wavemeasure"
)

func TestCompute_FileGrainFailureRateIsFailuresOverAdmissions(t *testing.T) {
	t.Parallel()
	got := wavemeasure.Compute(wavemeasure.Facts{FileGrainAdmissions: 4, FileGrainFailures: 1, OptimisticAdmissions: 2, OptimisticFailures: 2}, at(0))
	if got.FileGrainAdmissions != 4 || got.FileGrainFailures != 1 || got.FileGrainFailureRate != 0.25 {
		t.Errorf("measures = %+v, want 1 of 4 file-grain admissions failed, rate 0.25", got)
	}
	if got.OptimisticFailureRate != 1 {
		t.Errorf("optimistic rate = %v, want 1: the file-grain counts must not leak into it", got.OptimisticFailureRate)
	}
	if none := wavemeasure.Compute(wavemeasure.Facts{FileGrainFailures: 1}, at(0)); none.FileGrainFailureRate != 0 {
		t.Errorf("rate with no admission = %v, want 0", none.FileGrainFailureRate)
	}
}

func TestCompute_FileGrainMeasuresReachTheJSONReport(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(wavemeasure.Compute(wavemeasure.Facts{FileGrainAdmissions: 4, FileGrainFailures: 1}, at(0)))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"file_grain_admissions":4`, `"file_grain_failures":1`, `"file_grain_failure_rate":0.25`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json = %s, want %s", raw, key)
		}
	}
}
