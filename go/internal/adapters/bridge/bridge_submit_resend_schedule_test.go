package bridge

import (
	"slices"
	"testing"
	"time"
)

func TestNewDefault_ProductionDepsCarryTheSubmitResendSchedule(t *testing.T) {
	for _, tc := range []struct {
		name   string
		policy string
		want   []time.Duration
	}{
		{"policy offsets reach the engine", `{"bridge":{"submit_resend_schedule_s":[2,5,8,12]}}`,
			[]time.Duration{2 * time.Second, 5 * time.Second, 8 * time.Second, 12 * time.Second}},
		{"unset key leaves the engine default", `{}`, nil},
		{"invalid entry leaves the engine default", `{"bridge":{"submit_resend_schedule_s":[2,0]}}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writePolicyJson(t, dir, tc.policy)
			got := NewDefault(dir, nil).productionEngineDeps(nil).SubmitResendSchedule
			if !slices.Equal(got, tc.want) || (tc.want == nil && got != nil) {
				t.Errorf("SubmitResendSchedule = %v, want %v", got, tc.want)
			}
		})
	}
}
