package panestream

import (
	"strings"
	"testing"
)

func TestRunningBackgroundJobs_ReadsTheCountFromTheFooter(t *testing.T) {
	t.Parallel()
	farAbove := strings.Repeat("● working on it\n", 10)
	jobsProfile := PaneProfile{BackgroundCountRegex: `·\s*(?P<count>\d+)\s+shells?\b`}
	cases := []struct {
		name string
		pane string
		p    PaneProfile
		want int
	}{
		{"one shell", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 1 shell\n", jobsProfile, 1},
		{"several shells with a hint", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 3 shells · ↓ to manage\n", jobsProfile, 3},
		{"no shell in the footer", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · ← for agents\n", jobsProfile, 0},
		{"zero shells", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 0 shells\n", jobsProfile, 0},
		{"the word shell with no count", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · shell\n", jobsProfile, 0},
		{"shells mentioned far above the footer", farAbove + "● I ran 4 shells earlier\n" + farAbove + "❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle)\n", jobsProfile, 0},
		{"a count too large for an int", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 99999999999999999999 shells\n", jobsProfile, 0},
		{"empty pane", "", jobsProfile, 0},
		{"an empty pattern reads zero", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 3 shells\n", PaneProfile{}, 0},
		{"a pattern with no count group reads zero", "● go test\n>\n? for shortcuts · 2 tasks\n", PaneProfile{BackgroundCountRegex: `· (\d+) tasks`}, 0},
		{"the count group is read by name", "● go test\n>\n? for shortcuts · v9 · 2 tasks\n", PaneProfile{BackgroundCountRegex: `v(\d) · (?P<count>\d+) tasks`}, 2},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := RunningBackgroundJobs(tc.pane, tc.p); got != tc.want {
				t.Errorf("RunningBackgroundJobs =%d, want %d for pane:\n%s", got, tc.want, tc.pane)
			}
		})
	}
}
