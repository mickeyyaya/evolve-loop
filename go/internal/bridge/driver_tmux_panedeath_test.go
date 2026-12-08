package bridge

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/launchoutcome"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

const (
	busyStagnantPane    = "⏺ working on it…\n  esc to interrupt"
	panePasteTickBudget = paneLossConfirmTicks
)

type vanishingTmux struct {
	fakeTmux
	gone        atomic.Bool
	goneOnPaste bool
}

func (v *vanishingTmux) CapturePane(ctx context.Context, session string, scrollback int) (string, error) {
	if v.gone.Load() {
		return "", errors.New("tmux capture-pane: exit status 1: can't find session: " + session)
	}
	return v.fakeTmux.CapturePane(ctx, session, scrollback)
}

func (v *vanishingTmux) HasSession(ctx context.Context, name string) bool {
	if v.gone.Load() {
		return false
	}
	return v.fakeTmux.HasSession(ctx, name)
}

func (v *vanishingTmux) LoadBuffer(ctx context.Context, session, file string) error {
	if v.goneOnPaste {
		v.gone.Store(true)
		return errors.New("tmux load-buffer: exit status 1: can't find session: " + session)
	}
	return v.fakeTmux.LoadBuffer(ctx, session, file)
}

type ticksAfterLoss struct {
	total      int
	afterLoss  int
	lossAtTick int
}

func countingSleep(tm *vanishingTmux, interval time.Duration, vanishAtTick int, edge func() bool) (func(time.Duration), *ticksAfterLoss) {
	counts := &ticksAfterLoss{}
	return func(d time.Duration) {
		if d != interval {
			return
		}
		counts.total++
		if tm.gone.Load() {
			counts.afterLoss++
			return
		}
		if (vanishAtTick > 0 && counts.total == vanishAtTick) || (edge != nil && edge()) {
			counts.lossAtTick = counts.total
			tm.gone.Store(true)
		}
	}, counts
}

func launchBuilder(t *testing.T, tm *vanishingTmux, deps Deps) (core.BridgeResponse, string) {
	t.Helper()
	fx := newFixture(t, "claude-tmux", "")
	var stderr bytes.Buffer
	deps.Tmux = tm
	deps.Stderr = &stderr
	deps.CaptureBaseline = zeroBaselineCapture
	resp, _ := newTestEngine(deps).Launch(context.Background(), core.BridgeRequest{
		CLI: "claude-tmux", Profile: fx.profile, Model: "auto",
		Prompt: "do the thing", Workspace: fx.ws, ArtifactPath: fx.artifact, Agent: "build",
	})
	return resp, stderr.String()
}

func TestRunTmuxREPL_ASessionRemovedWhileThePromptIsPastedEndsAsPaneLost(t *testing.T) {
	t.Parallel()
	tm := &vanishingTmux{goneOnPaste: true}
	tm.paneSeq = []string{tmuxPromptMarkerDefault}
	sleep, ticks := countingSleep(tm, artifactWaitInterval, 0, nil)

	resp, stderr := launchBuilder(t, tm, Deps{Sleep: sleep})

	if !tm.gone.Load() {
		t.Fatalf("the paste never ran, so the session never vanished; stderr:\n%s", stderr)
	}
	if resp.CauseCode != string(launchoutcome.TimeoutPaneLost) {
		t.Errorf("cause_code = %q, want %q: a paste into a gone session is a lost pane, not a transient error; stderr:\n%s", resp.CauseCode, launchoutcome.TimeoutPaneLost, stderr)
	}
	if ticks.total > panePasteTickBudget {
		t.Errorf("wait ticks after the failed paste = %d, want <= %d", ticks.total, panePasteTickBudget)
	}
}

func TestRunTmuxREPL_ASessionRemovedDuringABusyWaitEndsAsPaneLostWithinTwoTicks(t *testing.T) {
	t.Parallel()
	tm := &vanishingTmux{}
	tm.paneSeq = []string{tmuxPromptMarkerDefault, tmuxPromptMarkerDefault, busyStagnantPane}
	sleep, ticks := countingSleep(tm, artifactWaitInterval, 12, nil)
	var stderr bytes.Buffer
	fx := newFixture(t, "claude-tmux", "")
	eng := newTestEngine(Deps{
		Tmux: tm, Sleep: sleep, ArtifactTimeoutS: 1200, ArtifactMaxExtends: 3, CaptureBaseline: zeroBaselineCapture,
	})

	code := eng.LaunchArgs(context.Background(), fx.args("claude-tmux", "--allow-bypass", "--agent=build"), nil, &bytes.Buffer{}, &stderr)

	if code != ExitArtifactTimeout {
		t.Fatalf("exit = %d, want %d; stderr:\n%s", code, ExitArtifactTimeout, stderr.String())
	}
	if got := launchoutcome.CauseCode(code, stderr.String()); got != string(launchoutcome.TimeoutPaneLost) {
		t.Errorf("cause_code = %q, want %q; stderr:\n%s", got, launchoutcome.TimeoutPaneLost, stderr.String())
	}
	if ticks.afterLoss > paneLossConfirmTicks {
		t.Errorf("busy-wait ticks after the session vanished = %d, want <= %d", ticks.afterLoss, paneLossConfirmTicks)
	}
}

func TestRunTmuxREPL_AStagnantEdgeThenAMissingSessionEndsAsPaneLostWithinTwoTicks(t *testing.T) {
	t.Parallel()
	tm := &vanishingTmux{}
	tm.paneSeq = []string{tmuxPromptMarkerDefault, tmuxPromptMarkerDefault, busyStagnantPane}
	center, events := recordingSignals()
	stagnantSeen := func() bool {
		for _, e := range *events {
			if e.Code == CodePaneStagnant {
				return true
			}
		}
		return false
	}
	sleep, ticks := countingSleep(tm, artifactWaitInterval, 0, stagnantSeen)
	var stderr bytes.Buffer
	fx := newFixture(t, "claude-tmux", "")
	eng := newTestEngine(Deps{
		Tmux: tm, Sleep: sleep, Signals: center, ArtifactTimeoutS: 40, ArtifactMaxExtends: 3, CaptureBaseline: zeroBaselineCapture,
	})

	code := eng.LaunchArgs(context.Background(), fx.args("claude-tmux", "--allow-bypass", "--agent=build"), nil, &bytes.Buffer{}, &stderr)

	if !stagnantSeen() {
		t.Fatalf("no %s edge was emitted before the session vanished; stderr:\n%s", CodePaneStagnant, stderr.String())
	}
	if ticks.lossAtTick == 0 {
		t.Fatalf("the session never vanished after the stagnant edge; stderr:\n%s", stderr.String())
	}
	if got := launchoutcome.CauseCode(code, stderr.String()); got != string(launchoutcome.TimeoutPaneLost) {
		t.Errorf("cause_code = %q, want %q: a stagnant edge followed by a missing session is a lost pane; stderr:\n%s", got, launchoutcome.TimeoutPaneLost, stderr.String())
	}
	if ticks.afterLoss > paneLossConfirmTicks {
		t.Errorf("ticks after the stagnant edge and the loss = %d, want <= %d", ticks.afterLoss, paneLossConfirmTicks)
	}
}
