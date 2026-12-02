package wavehealth

import "testing"

func TestGreenLocalRecordIsOneRuleForTheLaunchGateAndTheA6Step(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ci    CIState
		green bool
	}{
		"a completed success local record": {CIState{Available: true, Local: true, Status: "completed", Conclusion: "success"}, true},
		"a completed failure":              {CIState{Available: true, Local: true, Status: "completed", Conclusion: "failure"}, false},
		"a cancelled record":               {CIState{Available: true, Local: true, Status: "completed", Conclusion: "cancelled"}, false},
		"no record":                        {CIState{Available: true, Local: true, Status: LocalNoRecord}, false},
		"unreadable":                       {CIState{Local: true, Status: "completed", Conclusion: "success"}, false},
		"a GitHub read":                    {CIState{Available: true, Status: "completed", Conclusion: "success"}, false},
		"a live run":                       {CIState{Available: true, Local: true, Status: "in_progress", Conclusion: "success"}, false},
	} {
		if got := tc.ci.GreenLocalRecord(); got != tc.green {
			t.Errorf("%s: GreenLocalRecord = %v, want %v", name, got, tc.green)
		}
		if tc.ci.Local {
			s := healthy()
			s.CI = Have(tc.ci)
			if a6Green := step(t, Evaluate(s), "A6").Result == ResultOK; a6Green != tc.green {
				t.Errorf("%s: A6 green = %v, the launch gate rule = %v; the two must agree", name, a6Green, tc.green)
			}
		}
	}
}
