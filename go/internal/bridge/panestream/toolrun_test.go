package panestream

import (
	"fmt"
	"testing"
)

const toolRunPattern = `\((?P<elapsed>(?:\d+h )?(?:\d+m )?\d+s) · timeout [^)]*\)`

func silentToolPane(toolElapsed, spinnerElapsed string) string {
	return fmt.Sprintf("⏺ Bash(go test -count=1 ./cmd/evolve)\n"+
		"  ⎿  (eval):1: nice(5) failed: operation not permitted\n"+
		"     (%s · timeout 10m)\n"+
		"     (ctrl+b to run in background)\n"+
		"✢ Working… (%s · ↓ 8.5k tokens)\n"+
		"  ⎿  Tip: Use /btw to ask a side question without interrupting Claude\n"+
		"────────────────────────────────────────\n"+
		"❯ \n"+
		"────────────────────────────────────────\n"+
		"  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt\n", toolElapsed, spinnerElapsed)
}

func silentBusyPane(spinnerElapsed string) string {
	return fmt.Sprintf("⏺ Reading the diff.\n"+
		"✢ Working… (%s · ↓ 8.5k tokens)\n"+
		"────────────────────────────────────────\n"+
		"❯ \n"+
		"────────────────────────────────────────\n"+
		"  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt\n", spinnerElapsed)
}

func toolRunProfile() PaneProfile {
	p := Profiles[FormatClaudeREPL]
	p.ToolRunRegex = toolRunPattern
	return p
}

func minutesAndSeconds(s int) string {
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm %ds", s/60, s%60)
}

func TestToolRunElapsed_ReadsTheTimerOfTheRunningToolCall(t *testing.T) {
	t.Parallel()
	p := toolRunProfile()
	cases := []struct {
		name string
		pane string
		p    PaneProfile
		want string
	}{
		{"the timer under the tool output", silentToolPane("6m 13s", "14m 4s"), p, "6m 13s"},
		{"the first second form", "  ⎿  Running… (1m 22s · timeout 10m)\n", p, "1m 22s"},
		{"under a minute", "     (9s · timeout 10m)\n", p, "9s"},
		{"over an hour", "     (1h 2m 3s · timeout 2h)\n", p, "1h 2m 3s"},
		{"ansi stripped", "\x1b[2m     (2m 1s · timeout 10m)\x1b[0m\n", p, "2m 1s"},
		{"the last call wins", silentToolPane("1m 1s", "2m 0s") + silentToolPane("3m 3s", "4m 0s"), p, "3m 3s"},
		{"the spinner timer is not a tool timer", silentBusyPane("14m 4s"), p, ""},
		{"empty pattern", silentToolPane("2m 14s", "3m 0s"), PaneProfile{}, ""},
		{"no elapsed group", silentToolPane("2m 14s", "3m 0s"), PaneProfile{ToolRunRegex: `\((\d+m \d+s) · timeout`}, ""},
		{"bad pattern", silentToolPane("2m 14s", "3m 0s"), PaneProfile{ToolRunRegex: `\((?P<elapsed>`}, ""},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ToolRunElapsed(tc.pane, tc.p); got != tc.want {
				t.Errorf("ToolRunElapsed = %q, want %q", got, tc.want)
			}
		})
	}
}

func assessAll(d LivenessProbe, p PaneProfile, panes []string) []LivenessState {
	out := make([]LivenessState, 0, len(panes))
	for _, pane := range panes {
		s, _ := d.Assess(pane, p)
		out = append(out, s)
	}
	return out
}

func silentToolRun(intervals, toolStartS, spinnerStartS, stepS int) []string {
	panes := make([]string, 0, intervals)
	for i := 0; i < intervals; i++ {
		panes = append(panes, silentToolPane(minutesAndSeconds(toolStartS+i*stepS), minutesAndSeconds(spinnerStartS+i*stepS)))
	}
	return panes
}

func firstHung(states []LivenessState) int {
	for i, s := range states {
		if s == LivenessHung {
			return i
		}
	}
	return -1
}

func TestDefaultDetector_AnAdvancingToolTimerIsNeverHung(t *testing.T) {
	t.Parallel()
	states := assessAll(NewDefaultDetector(0), toolRunProfile(), silentToolRun(12, 30, 300, 30))
	if at := firstHung(states); at >= 0 {
		t.Fatalf("hung at interval %d while the tool timer advanced: %v", at, states)
	}
}

func TestDefaultDetector_AFrozenToolTimerIsHungOnItsThirdFrozenInterval(t *testing.T) {
	t.Parallel()
	panes := append(silentToolRun(3, 60, 300, 30), silentToolRun(4, 150, 390, 0)...)
	states := assessAll(NewDefaultDetector(0), toolRunProfile(), panes)
	if at := firstHung(states); at != 6 {
		t.Fatalf("first hung at %d, want 6 (the third interval after the timer froze at 2m 30s on index 3): %v", at, states)
	}
}

func TestDefaultDetector_AToolCallThatEndsLeavesASilentPaneThatStallsAtOnce(t *testing.T) {
	t.Parallel()
	panes := silentToolRun(3, 60, 300, 30)
	for i := 0; i < 4; i++ {
		panes = append(panes, silentBusyPane(minutesAndSeconds(400+i*30)))
	}
	states := assessAll(NewDefaultDetector(0), toolRunProfile(), panes)
	if at := firstHung(states); at != 5 {
		t.Fatalf("first hung at %d, want 5 (three silent intervals after the tool line went away): %v", at, states)
	}
}

func TestDefaultDetector_WithNoToolRunPatternASilentToolCallStillStalls(t *testing.T) {
	t.Parallel()
	for _, name := range []string{FormatClaudeREPL, FormatCodexREPL, FormatAgyREPL, FormatOllamaREPL} {
		states := assessAll(NewDefaultDetector(0), Profiles[name], silentToolRun(5, 30, 300, 30))
		if at := firstHung(states); at != 2 {
			t.Errorf("%s: first hung at %d, want  2 with no tool-run pattern: %v", name, at, states)
		}
	}
}

func TestClaudeDetector_ASilentToolRunWithFrozenTokensIsNeverHung(t *testing.T) {
	t.Parallel()
	states := assessAll(NewClaudeDetector(0), toolRunProfile(), silentToolRun(12, 30, 300, 30))
	if at := firstHung(states); at >= 0 {
		t.Fatalf("hung at interval %d while the tool timer advanced: %v", at, states)
	}
}

func TestDefaultDetector_ATimerThatResumesClearsTheStallsOfItsPause(t *testing.T) {
	t.Parallel()
	panes := silentToolRun(2, 30, 300, 30)
	panes = append(panes, silentToolRun(2, 60, 360, 0)...)
	panes = append(panes, silentToolRun(1, 90, 390, 0)...)
	panes = append(panes, silentToolRun(2, 90, 420, 0)...)
	states := assessAll(NewDefaultDetector(0), toolRunProfile(), panes)
	if at := firstHung(states); at >= 0 {
		t.Fatalf("hung at %d: the stalls of a paused timer must clear when it advances again: %v", at, states)
	}
}

func silentShellPane(spinnerS, shells int) string {
	suffix := ""
	if shells > 0 {
		suffix = fmt.Sprintf(" · %d shell", shells)
	}
	return fmt.Sprintf("⏺ Bash(go test -count=1 ./internal/slowsuite > out.txt 2>&1)\n"+
		"  ⎿  Running in the background\n"+
		"✢ Working… (%s · ↓ 8.5k tokens)\n"+
		"────────────────────────────────────────\n"+
		"❯ \n"+
		"────────────────────────────────────────\n"+
		"  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt%s\n", minutesAndSeconds(spinnerS), suffix)
}

func shellProfile() PaneProfile {
	p := Profiles[FormatClaudeREPL]
	p.ShellCountRegex = `·\s*(?P<count>\d+)\s+shells?\b`
	return p
}

func TestDefaultDetector_ASilentPaneWithALiveShellIsNeverHung(t *testing.T) {
	t.Parallel()
	p := shellProfile()
	det := NewDefaultDetector(0)
	for i := 0; i < 12; i++ {
		if s, _ := det.Assess(silentShellPane(300+i*30, 1), p); s == LivenessHung {
			t.Fatalf("interval %d: a silent busy pane with a live shell was judged hung", i)
		}
	}
}

func TestDefaultDetector_ASilentPaneWithNoShellIsHungOnItsThirdSilentInterval(t *testing.T) {
	t.Parallel()
	p := shellProfile()
	det := NewDefaultDetector(0)
	var states []LivenessState
	for i := 0; i < 3; i++ {
		s, _ := det.Assess(silentShellPane(300+i*30, 0), p)
		states = append(states, s)
	}
	if states[0] == LivenessHung || states[1] == LivenessHung || states[2] != LivenessHung {
		t.Fatalf("want hung on the third interval only, got %v", states)
	}
}
