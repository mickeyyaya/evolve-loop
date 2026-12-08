package bridge

import (
	"fmt"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/panestream"
)

func claudeSeatPane(toolLine, spinner string) string {
	return "⏺ Bash(S=/work/mut; (go test -count=1 ./cmd/evolve …)\n" +
		"  ⎿  (eval):1: nice(5) failed: operation not permitted\n" +
		"     (eval):1: nice(5) failed: operation not permitted\n" +
		toolLine +
		"     (ctrl+b to run in background)\n" +
		spinner +
		"  ⎿  Tip: Use /btw to ask a side question without interrupting Claude\n" +
		"────────────────────────────────────────────────────────────\n" +
		"❯ \n" +
		"────────────────────────────────────────────────────────────\n" +
		"  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt\n"
}

func claudeSeatRun(intervals int, toolFrozen bool) []string {
	glyphs := []string{"✢", "✻", "·", "✶"}
	panes := make([]string, 0, intervals)
	for i := 0; i < intervals; i++ {
		tool := 283 + i*30
		if toolFrozen {
			tool = 283
		}
		spin := 723 + i*30
		toolLine := fmt.Sprintf("     (%dm %ds · timeout 10m)\n", tool/60, tool%60)
		spinner := fmt.Sprintf("%s Working… (%dm %ds · ↓ 8.5k tokens)\n", glyphs[i%len(glyphs)], spin/60, spin%60)
		panes = append(panes, claudeSeatPane(toolLine, spinner))
	}
	return panes
}

func TestManifestToolRunRegex_ReadsTheClaudeToolTimerOnly(t *testing.T) {
	t.Parallel()
	claude := paneProfileFor(tmuxLaunch{name: "claude-tmux"})
	agy := paneProfileFor(tmuxLaunch{name: "agy-tmux"})
	cases := []struct {
		name string
		pane string
		p    panestream.PaneProfile
		want string
	}{
		{"claude timer under the tool output", claudeSeatRun(1, false)[0], claude, "4m 43s"},
		{"claude first-line form", "  ⎿  Running… (1m 22s · timeout 10m)\n     (ctrl+b to run in background)\n", claude, "1m 22s"},
		{"claude spinner only", "✻ Working… (14m 4s · ↓ 8.5k tokens)\n❯ \n", claude, ""},
		{"agy declares no tool timer", claudeSeatRun(1, false)[0], agy, ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := panestream.ToolRunElapsed(tc.pane, tc.p); got != tc.want {
				t.Errorf("ToolRunElapsed = %q, want %q", got, tc.want)
			}
		})
	}
}

func firstHungInterval(p panestream.PaneProfile, panes []string) int {
	d := panestream.DetectorFor(p)
	for i, pane := range panes {
		if s, _ := d.Assess(pane, p); s == panestream.LivenessHung {
			return i
		}
	}
	return -1
}

func TestClaudeSeat_ASilentToolCallWhoseTimerAdvancesIsNeverHung(t *testing.T) {
	t.Parallel()
	claude := paneProfileFor(tmuxLaunch{name: "claude-tmux"})
	if at := firstHungInterval(claude, claudeSeatRun(12, false)); at >= 0 {
		t.Fatalf("a claude seat in a silent 6-minute tool call was judged hung at interval %d", at)
	}
}

func TestClaudeSeat_AToolCallWhoseTimerFreezesStillStalls(t *testing.T) {
	t.Parallel()
	claude := paneProfileFor(tmuxLaunch{name: "claude-tmux"})
	if at := firstHungInterval(claude, claudeSeatRun(6, true)); at != 3 {
		t.Fatalf("first hung at %d, want 3: the first sight of the timer is progress, then three frozen intervals stall", at)
	}
}
