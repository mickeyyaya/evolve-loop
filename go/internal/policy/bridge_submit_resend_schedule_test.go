package policy

import (
	"slices"
	"testing"
	"time"
)

func TestBridgePolicy_SubmitResendSchedule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   []int
		want []time.Duration
	}{
		{"nil keeps the bridge default", nil, nil},
		{"empty keeps the bridge default", []int{}, nil},
		{"valid offsets convert to seconds", []int{3, 7}, []time.Duration{3 * time.Second, 7 * time.Second}},
		{"one second is a valid offset", []int{1}, []time.Duration{time.Second}},
		{"zero entry drops the whole schedule", []int{0, 5}, nil},
		{"negative entry drops the whole schedule", []int{2, -1}, nil},
		{"all invalid entries drop the schedule", []int{0, -1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := BridgePolicy{SubmitResendScheduleS: tc.in}.SubmitResendSchedule()
			if !slices.Equal(got, tc.want) {
				t.Errorf("SubmitResendSchedule() = %v, want %v", got, tc.want)
			}
			if tc.want == nil && got != nil {
				t.Errorf("SubmitResendSchedule() = %v, want nil", got)
			}
		})
	}
}
