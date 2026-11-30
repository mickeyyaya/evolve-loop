package policy

import (
	"os"
	"path/filepath"
	"testing"
)

func floorRetakeGates(t *testing.T, gatesJSON string) GatesConfig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"gates":{`+gatesJSON+`}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatalf("Load refused %s: %v", gatesJSON, err)
	}
	return p.GatesConfig()
}

func TestPolicy_FloorRetakeDefaultsGrantARetakeUnderALoadThreshold(t *testing.T) {
	t.Parallel()
	for name, got := range map[string]GatesConfig{"no gates block": Policy{}.GatesConfig(), "an empty gates block": Policy{Gates: &GatesPolicy{}}.GatesConfig()} {
		if got.FloorRetakeBudget < 1 || got.FloorRetakeLoadPerCore <= 0 {
			t.Errorf("%s: budget = %d, load threshold = %v, want at least one retake and a positive threshold", name, got.FloorRetakeBudget, got.FloorRetakeLoadPerCore)
		}
	}
}

func TestPolicy_FloorRetakeBudgetReadsFromPolicyJSONAndHonorsAnExplicitZero(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		gates string
		want  int
	}{
		"a budget of five":  {`"floor_retake_budget":5`, 5},
		"an explicit zero":  {`"floor_retake_budget":0`, 0},
		"the key is absent": {`"base_red_rerun_seconds":90`, Policy{}.GatesConfig().FloorRetakeBudget},
	} {
		if got := floorRetakeGates(t, tc.gates).FloorRetakeBudget; got != tc.want {
			t.Errorf("%s: FloorRetakeBudget = %d, want %d", name, got, tc.want)
		}
	}
}

func TestPolicy_FloorRetakeLoadThresholdReadsFromPolicyJSONAndIgnoresANonPositiveValue(t *testing.T) {
	t.Parallel()
	def := Policy{}.GatesConfig().FloorRetakeLoadPerCore
	for name, tc := range map[string]struct {
		gates string
		want  float64
	}{
		"a threshold of 2.5": {`"floor_retake_load_per_core":2.5`, 2.5},
		"zero":               {`"floor_retake_load_per_core":0`, def},
		"negative":           {`"floor_retake_load_per_core":-1`, def},
	} {
		if got := floorRetakeGates(t, tc.gates).FloorRetakeLoadPerCore; got != tc.want {
			t.Errorf("%s: FloorRetakeLoadPerCore = %v, want %v", name, got, tc.want)
		}
	}
}
