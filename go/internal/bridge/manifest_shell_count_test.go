package bridge

import (
	"encoding/json"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/panestream"
)

func TestManifestBackgroundCountRegex_KeepsTheLegacyWireKey(t *testing.T) {
	t.Parallel()
	var m Manifest
	if err := json.Unmarshal([]byte(`{"shell_count_regex":"(?P<count>\\d+) jobs"}`), &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if m.BackgroundCountRegex != `(?P<count>\d+) jobs` {
		t.Errorf("BackgroundCountRegex = %q, want the shell_count_regex value", m.BackgroundCountRegex)
	}
	out, err := json.Marshal(Manifest{BackgroundCountRegex: "x"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(out, &raw); err != nil {
		t.Fatalf("remarshal: %v", err)
	}
	if raw["shell_count_regex"] != "x" {
		t.Errorf("manifest wire key shell_count_regex missing: %s", out)
	}
}

func TestManifestBackgroundCountRegex_ReadsEachCLIFooter(t *testing.T) {
	t.Parallel()
	claude := paneProfileFor(tmuxLaunch{name: "claude-tmux"})
	agy := paneProfileFor(tmuxLaunch{name: "agy-tmux"})
	cases := []struct {
		name string
		pane string
		p    panestream.PaneProfile
		want int
	}{
		{"claude shells", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 2 shells · ↓ to manage\n", claude, 2},
		{"claude one shell", "● working\n❯\n  ⏵⏵ bypass permissions on (shift+tab to cycle) · 1 shell\n", claude, 1},
		{"agy task(s) mid footer", "● go test\n>\n? for shortcuts  auto · Gemini 4 Hydrogen · high · 1 task(s) · /tasks\n", agy, 1},
		{"agy tasks while busy", "● go test\n>\nesc to cancel  auto · Gemini 4 Hydrogen · high · 3 tasks · /tasks\n", agy, 3},
		{"agy singular task", "● go test\n>\n? for shortcuts  auto · high · 2 task · /tasks\n", agy, 2},
		{"agy task(s) at line end", "● go test\n>\n? for shortcuts  auto · Gemini 4 Hydrogen · high · 1 task(s)   \n", agy, 1},
		{"agy no task", "● go test\n>\n? for shortcuts  auto · Gemini 4 Hydrogen · high\n", agy, 0},
		{"agy word that starts with task", "● go test\n>\n? for shortcuts  auto · high · 1 taskmaster\n", agy, 0},
		{"agy count without a footer dot", "● go test\n>\n? for shortcuts  ran 4 tasks\n", agy, 0},
		{"an agy footer read with the claude manifest", "? for shortcuts  auto · high · 1 task(s) · /tasks\n", claude, 0},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := panestream.RunningBackgroundJobs(tc.pane, tc.p); got != tc.want {
				t.Errorf("RunningBackgroundJobs = %d, want %d for pane:\n%s", got, tc.want, tc.pane)
			}
		})
	}
}
