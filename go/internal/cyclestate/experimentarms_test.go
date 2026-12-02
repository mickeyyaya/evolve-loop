package cyclestate

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCovariates_RoundTripInTheRunRecordAndAnAbsentOneIsOmitted(t *testing.T) {
	t.Parallel()

	load, width := 2.25, 4
	in := CycleState{CycleID: 7, HarnessVersion: "hv", Covariates: &Covariates{LoadAvg1: &load, LiveWidth: &width, CLIVersion: "2.3.16"}}
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"covariates"`, `"load_avg_1":2.25`, `"live_width":4`, `"cli_version":"2.3.16"`, `"harness_version":"hv"`} {
		if !strings.Contains(string(body), key) {
			t.Fatalf("run record %s lacks %s", body, key)
		}
	}
	for _, absent := range []string{"size_class", "served_model"} {
		if strings.Contains(string(body), absent) {
			t.Fatalf("an unknown covariate must be absent, never guessed: %s has %s", body, absent)
		}
	}
	var out CycleState
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.Covariates == nil || *out.Covariates.LoadAvg1 != 2.25 || *out.Covariates.LiveWidth != 4 || out.HarnessVersion != "hv" {
		t.Fatalf("round trip lost data: %+v", out.Covariates)
	}

	bare, err := json.Marshal(CycleState{CycleID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bare), "covariates") {
		t.Fatalf("a cycle with no covariates wrote %s", bare)
	}
}

func TestExperimentArm_RoundTripsInTheRunRecordAndIsOmittedWhenAbsent(t *testing.T) {
	t.Parallel()

	empty, err := json.Marshal(CycleState{CycleID: 7})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"experiments", "config_hash", "harness_version"} {
		if strings.Contains(string(empty), key) {
			t.Fatalf("a cycle with no experiment wrote %s, want no %s key", empty, key)
		}
	}

	in := CycleState{CycleID: 7, ConfigHash: "h", Experiments: []ExperimentArm{{Experiment: "e", Arm: "a"}}}
	body, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out CycleState
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.Experiments, in.Experiments) || out.ConfigHash != "h" {
		t.Fatalf("run record = %+v %q, want %+v h", out.Experiments, out.ConfigHash, in.Experiments)
	}
}
