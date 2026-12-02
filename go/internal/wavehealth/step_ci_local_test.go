package wavehealth

import (
	"strings"
	"testing"
)

func TestEvaluate_A6LocalFloorRecord(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		ci      CIState
		result  Result
		reading string
		action  string
	}{
		{"success", CIState{Available: true, Local: true, Status: "completed", Conclusion: "success"}, ResultOK, "completed success", ""},
		{"failure", CIState{Available: true, Local: true, Status: "completed", Conclusion: "failure"}, ResultFixLocal, "completed failure", "fix the red tiers"},
		{"no record", CIState{Available: true, Local: true, Status: LocalNoRecord}, ResultFixLocal, "no record", "run evolve integration verify"},
		{"unreadable", CIState{Local: true}, ResultFixLocal, "unreadable", "run evolve integration verify"},
		{"a live run has no row", CIState{Available: true, Local: true, Status: "in_progress"}, ResultBrake, "unmapped reading", ""},
		{"cancelled is unmapped", CIState{Available: true, Local: true, Status: "completed", Conclusion: "cancelled"}, ResultBrake, "unmapped reading", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := healthy()
			s.CI = Have(c.ci)
			r := Evaluate(s)
			wantStep(t, r, "A6", c.result, c.reading)
			got := step(t, r, "A6")
			if !strings.Contains(got.Action, c.action) || strings.Contains(got.Action, "ci classify") || strings.Contains(got.Action, "probe gh") {
				t.Errorf("A6 action = %q, want it to contain %q and name no GitHub verb", got.Action, c.action)
			}
			if !strings.Contains(got.Threshold, "local floor record") {
				t.Errorf("A6 threshold = %q, want the local threshold", got.Threshold)
			}
		})
	}
}
