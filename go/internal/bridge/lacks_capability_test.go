package bridge

import "testing"

func TestLacksCapability_FollowsTheDriverManifest(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cli, capability string
		want            bool
	}{
		{"ollama-tmux", CapabilityEdit, true},
		{"claude-tmux", CapabilityEdit, false},
		{"claude-tmux", "no-such-capability", true},
		{"nope-tmux", CapabilityEdit, false},
	}
	for _, tc := range cases {
		if got := LacksCapability(tc.cli, tc.capability); got != tc.want {
			t.Errorf("LacksCapability(%q, %q) = %v, want %v", tc.cli, tc.capability, got, tc.want)
		}
	}
}
