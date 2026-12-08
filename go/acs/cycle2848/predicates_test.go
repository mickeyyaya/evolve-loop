//go:build acs

package cycle2848

import (
	"fmt"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/panestream"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	silentIntervals      = 12
	hungAfterSilentIdle  = 3
	reviewerMaxExtends   = 6
	reviewIntervalsAsked = 5
	regressionSpared     = "TestDefaultDetector_ASilentPaneWithALiveShellIsNeverHung"
	regressionStillHung  = "TestDefaultDetector_ASilentPaneWithNoShellIsHungOnItsThirdSilentInterval"
)

func claudeProfile(t *testing.T) panestream.PaneProfile {
	t.Helper()
	m, err := bridge.LoadManifest("claude-tmux")
	if err != nil {
		t.Fatalf("claude-tmux manifest: %v", err)
	}
	p, ok := panestream.Profiles[m.Parsers[bridge.ParserPane]]
	if !ok {
		t.Fatalf("no pane profile for parser %q", m.Parsers[bridge.ParserPane])
	}
	p.BusyLineRegex = m.BusyLineRegex
	p.TokenLineRegex = m.TokenLineRegex
	p.ModelLabelRegex = m.ModelLabelRegex
	p.ShellCountRegex = m.ShellCountRegex
	p.ToolRunRegex = m.ToolRunRegex
	return p
}

func shellSuffix(shells int) string {
	switch shells {
	case 0:
		return ""
	case 1:
		return " · 1 shell"
	}
	return fmt.Sprintf(" · %d shells", shells)
}

func silentTestRunPane(interval, shells int) string {
	spinnerS := 300 + interval*30
	return fmt.Sprintf("⏺ Bash(go test -count=1 ./internal/slowsuite > test-output.txt 2>&1)\n"+
		"  ⎿  Running in the background\n"+
		"✢ Working… (%dm %ds · ↓ 8.5k tokens)\n"+
		"────────────────────────────────────────\n"+
		"❯ \n"+
		"────────────────────────────────────────\n"+
		"  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interrupt%s\n",
		spinnerS/60, spinnerS%60, shellSuffix(shells))
}

func assessTranscript(p panestream.PaneProfile, shellsAt func(interval int) int) []panestream.LivenessState {
	det := panestream.DetectorFor(p)
	states := make([]panestream.LivenessState, 0, silentIntervals)
	for i := 0; i < silentIntervals; i++ {
		s, _ := det.Assess(silentTestRunPane(i, shellsAt(i)), p)
		states = append(states, s)
	}
	return states
}

func firstHung(states []panestream.LivenessState) int {
	for i, s := range states {
		if s == panestream.LivenessHung {
			return i
		}
	}
	return -1
}

func constantShells(n int) func(int) int { return func(int) int { return n } }

func TestC2848_001_ASilentTestRunWithALiveChildIsNeverHung(t *testing.T) {
	states := assessTranscript(claudeProfile(t), constantShells(1))
	if at := firstHung(states); at >= 0 {
		t.Fatalf("a busy pane whose footer shows 1 live shell was judged hung at interval %d: %v", at, states)
	}
}

func TestC2848_002_TheSameSilentPaneWithNoChildStillHangsOnTheSameInterval(t *testing.T) {
	p := claudeProfile(t)
	withChild := assessTranscript(p, constantShells(1))
	noChild := assessTranscript(p, constantShells(0))
	noChildAt := firstHung(noChild)
	if noChildAt < 0 || noChildAt > hungAfterSilentIdle {
		t.Fatalf("a busy silent pane with no child must go hung within %d intervals, first hung at %d: %v", hungAfterSilentIdle, noChildAt, noChild)
	}
	if at := firstHung(withChild); at >= 0 {
		t.Fatalf("the pane with a live child went hung at %d while the same pane with no child went hung at %d: %v", at, noChildAt, withChild)
	}
}

func TestC2848_003_TheSparingEndsWhenTheChildExits(t *testing.T) {
	p := claudeProfile(t)
	const childExitsAt = 6
	states := assessTranscript(p, func(i int) int {
		if i < childExitsAt {
			return 1
		}
		return 0
	})
	at := firstHung(states)
	if at < childExitsAt {
		t.Fatalf("hung at %d while the child still lived (it exits at interval %d): %v", at, childExitsAt, states)
	}
	if at < 0 || at > childExitsAt+hungAfterSilentIdle {
		t.Fatalf("after the child exited the silent pane must go hung within %d intervals, first hung at %d: %v", hungAfterSilentIdle, at, states)
	}
}

func TestC2848_004_APaneWithSeveralLiveChildrenIsSparedToo(t *testing.T) {
	states := assessTranscript(claudeProfile(t), constantShells(3))
	if at := firstHung(states); at >= 0 {
		t.Fatalf("a pane with 3 live shells was judged hung at interval %d: %v", at, states)
	}
}

func TestC2848_005_TheProductionWaitPathDoesNotPauseASilentPaneWithALiveChild(t *testing.T) {
	p := claudeProfile(t)
	center := panestream.NewLivenessCenter()
	reviewer := bridge.NewDeterministicReviewer(reviewerMaxExtends)
	const session = "cycle2848-silent-test-run"
	for i := 0; i < reviewIntervalsAsked; i++ {
		center.Observe(session, silentTestRunPane(i, 1), p)
		verdict := reviewer.Review(bridge.StopEvent{
			Kind:      bridge.StopArtifactTimeout,
			IntervalS: 300,
			Attempt:   i,
			Busy:      center.Busy(session),
			State:     center.Aggregate(),
		})
		if verdict.Action == bridge.ReviewPause {
			t.Fatalf("stop review paused a silent pane with a live child at interval %d: %s", i, verdict.Reason)
		}
	}
}

func TestC2848_006_TheSameWaitPathStillPausesASilentPaneWithNoChild(t *testing.T) {
	p := claudeProfile(t)
	center := panestream.NewLivenessCenter()
	reviewer := bridge.NewDeterministicReviewer(reviewerMaxExtends)
	const session = "cycle2848-silent-no-child"
	paused := -1
	for i := 0; i < reviewIntervalsAsked && paused < 0; i++ {
		center.Observe(session, silentTestRunPane(i, 0), p)
		verdict := reviewer.Review(bridge.StopEvent{
			Kind:      bridge.StopArtifactTimeout,
			IntervalS: 300,
			Attempt:   i,
			Busy:      center.Busy(session),
			State:     center.Aggregate(),
		})
		if verdict.Action == bridge.ReviewPause {
			paused = i
		}
	}
	if paused < 0 || paused > hungAfterSilentIdle {
		t.Fatalf("a busy silent pane with no child must be paused within %d intervals, paused at %d", hungAfterSilentIdle, paused)
	}
}

func TestC2848_007_ARegressionTestFeedsASilentTestRunTranscriptAndChecksBothOutcomes(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/bridge/panestream",
		Pattern: "^(" + regressionSpared + "|" + regressionStillHung + ")$",
		Names:   []string{regressionSpared, regressionStillHung},
	})
}
