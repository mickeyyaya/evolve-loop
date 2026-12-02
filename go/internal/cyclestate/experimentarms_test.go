package cyclestate

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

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
