package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	stopReviewCapCode  = "BRIDGE_STOP_REVIEW_CAP_REACHED"
	capCycle           = 2800
	capItem            = "the-build-review-loop-has-a-convergence-cap-and-escalates-after-round-three"
	capRoundSpacing    = 25 * time.Minute
	capScriptedExtends = 10
)

type capRound struct {
	Round int    `json:"round"`
	At    string `json:"at"`
}

type capReport struct {
	Phase        string     `json:"phase"`
	Cycle        int        `json:"cycle"`
	Action       string     `json:"action"`
	FailureClass string     `json:"failure_class"`
	Rounds       []capRound `json:"rounds"`
	Worktree     string     `json:"worktree"`
	ItemIDs      []string   `json:"item_ids"`
}

type capRun struct {
	code     int
	actions  []string
	reviewed int
	signals  []signalcenter.Event
	report   capReport
	reported bool
	stderr   string
	worktree string
	baseTime time.Time
}

func extendingReviewer(n int) *scriptedReviewer {
	verdicts := make([]ReviewVerdict, n)
	for i := range verdicts {
		verdicts[i] = ReviewVerdict{Action: ReviewExtend, Reason: "agent converging"}
	}
	return &scriptedReviewer{verdicts: verdicts}
}

func emitFloorStep(c *signalcenter.Center, cycle int) {
	c.Emit(signalcenter.Event{
		Cycle: cycle, Phase: string(core.PhaseBuild), Module: signalcenter.ModuleBuild,
		Origin: "stopreview_cap_test", Kind: signalcenter.KindGatePassed, Severity: signalcenter.SeverityInfo,
		Code: core.CodeBuildFloorStepTimed, Reason: "build floor step finished",
		Fields: map[string]string{"step": "cover", "wall_ms": "1000"},
	})
	c.Flush()
}

func writeLaneScope(t *testing.T, workspace string, items ...string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"todo_ids": items, "goal_hash": "g"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "lane-scope.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func runCapLoop(t *testing.T, agent string, items []string, afterRound func(round int, c *signalcenter.Center), rev *scriptedReviewer) capRun {
	t.Helper()
	fx := newFixture(t, "claude-tmux", "")
	if len(items) > 0 {
		writeLaneScope(t, fx.ws, items...)
	}
	out := capRun{worktree: t.TempDir(), baseTime: time.Date(2026, 12, 4, 16, 54, 12, 0, time.UTC)}
	center := signalcenter.New()
	now := out.baseTime
	round := 0
	spy := func(phase, action, reason string) {
		out.actions = append(out.actions, action)
		round++
		now = now.Add(capRoundSpacing)
		if afterRound != nil {
			afterRound(round, center)
		}
	}
	deps := Deps{ArtifactTimeoutS: 2, Signals: center, Now: func() time.Time { return now }}
	tmux := &fakeTmux{paneSeq: []string{tmuxPromptMarkerDefault}}
	out.code, out.stderr = runTmuxOnStopReview(t, fx, tmux, rev, spy, deps,
		"--allow-bypass", "--agent="+agent, "--cycle=2800", "--worktree="+out.worktree)
	out.reviewed = len(rev.events)
	for _, e := range center.Recent() {
		if string(e.Code) == stopReviewCapCode {
			out.signals = append(out.signals, e)
		}
	}
	body, err := os.ReadFile(filepath.Join(fx.ws, agent+"-escalation-report.json"))
	if err == nil {
		out.reported = true
		if uerr := json.Unmarshal(body, &out.report); uerr != nil {
			t.Fatalf("escalation report is not JSON: %v\n%s", uerr, body)
		}
	}
	return out
}

func TestStopReviewCap_FourthRoundWithoutAFloorStepIsRefusedAndEscalatesAsCapability(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "build", []string{capItem}, nil, extendingReviewer(capScriptedExtends))

	wantActions := []string{"extend", "extend", "extend", "stop"}
	if !slices.Equal(run.actions, wantActions) {
		t.Fatalf("stop_review actions = %v, want %v (the fourth round must be refused)", run.actions, wantActions)
	}
	if run.reviewed != 3 {
		t.Errorf("the reviewer judged %d rounds, want 3 (a refused round is never judged)", run.reviewed)
	}
	if run.code != ExitArtifactTimeout {
		t.Errorf("exit = %d, want %d", run.code, ExitArtifactTimeout)
	}
	if !run.reported {
		t.Fatal("no build-escalation-report.json: the refusal must escalate")
	}
	if run.report.FailureClass != "capability" {
		t.Errorf("failure_class = %q, want capability", run.report.FailureClass)
	}
	if run.report.Action != "stop" {
		t.Errorf("report action = %q, want stop", run.report.Action)
	}
	if len(run.report.Rounds) != 3 {
		t.Fatalf("report rounds = %+v, want the 3 admitted rounds", run.report.Rounds)
	}
	for i, r := range run.report.Rounds {
		if r.Round != i+1 {
			t.Errorf("rounds[%d].round = %d, want %d", i, r.Round, i+1)
		}
		if _, err := time.Parse(time.RFC3339, r.At); err != nil {
			t.Errorf("rounds[%d].at = %q is not RFC3339: %v", i, r.At, err)
		}
	}
}

func TestStopReviewCap_FloorStepAfterEveryRoundResetsTheCount(t *testing.T) {
	t.Parallel()
	afterEveryRound := func(_ int, c *signalcenter.Center) { emitFloorStep(c, capCycle) }
	run := runCapLoop(t, "build", []string{capItem}, afterEveryRound, extendingReviewer(6))

	wantActions := []string{"extend", "extend", "extend", "extend", "extend", "extend", "pause"}
	if !slices.Equal(run.actions, wantActions) {
		t.Fatalf("stop_review actions = %v, want %v (rounds each ended by a floor step are never refused)", run.actions, wantActions)
	}
	if len(run.signals) != 0 {
		t.Errorf("cap signal emitted %d time(s) although every round ended in a floor step", len(run.signals))
	}
	if run.report.FailureClass == "capability" {
		t.Errorf("a floor-stepped loop escalated as capability: %+v", run.report)
	}
}

func TestStopReviewCap_AFloorStepMidwayShiftsTheWindowByTheRoundsBeforeIt(t *testing.T) {
	t.Parallel()
	afterFirstRound := func(round int, c *signalcenter.Center) {
		if round == 1 {
			emitFloorStep(c, capCycle)
		}
	}
	run := runCapLoop(t, "build", []string{capItem}, afterFirstRound, extendingReviewer(capScriptedExtends))

	wantActions := []string{"extend", "extend", "extend", "extend", "stop"}
	if !slices.Equal(run.actions, wantActions) {
		t.Fatalf("stop_review actions = %v, want %v (three rounds after the floor step, then the fifth refused)", run.actions, wantActions)
	}
	if run.reviewed != 4 {
		t.Errorf("the reviewer judged %d rounds, want 4", run.reviewed)
	}
	if len(run.report.Rounds) != 3 {
		t.Errorf("report rounds = %+v, want only the 3 rounds since the floor step", run.report.Rounds)
	}
}

func TestStopReviewCap_AFloorStepOfAnotherCycleDoesNotResetTheCount(t *testing.T) {
	t.Parallel()
	foreignFloorStep := func(_ int, c *signalcenter.Center) { emitFloorStep(c, capCycle+1) }
	run := runCapLoop(t, "build", []string{capItem}, foreignFloorStep, extendingReviewer(capScriptedExtends))

	wantActions := []string{"extend", "extend", "extend", "stop"}
	if !slices.Equal(run.actions, wantActions) {
		t.Fatalf("stop_review actions = %v, want %v (another lane's floor step is not this build's progress)", run.actions, wantActions)
	}
}

func TestStopReviewCap_OnlyTheBuildPhaseIsCapped(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "audit", []string{capItem}, nil, extendingReviewer(5))

	wantActions := []string{"extend", "extend", "extend", "extend", "extend", "pause"}
	if !slices.Equal(run.actions, wantActions) {
		t.Fatalf("stop_review actions = %v, want %v (the audit phase has its own convergence policy)", run.actions, wantActions)
	}
	if len(run.signals) != 0 {
		t.Errorf("cap signal emitted for a non-build phase: %+v", run.signals)
	}
}

func TestStopReviewCap_TheEscalationCarriesTheWorktreeAndTheItem(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "build", []string{capItem}, nil, extendingReviewer(capScriptedExtends))

	if !run.reported {
		t.Fatal("no build-escalation-report.json: nothing carries the work")
	}
	if run.report.Worktree != run.worktree {
		t.Errorf("report worktree = %q, want the lane worktree %q", run.report.Worktree, run.worktree)
	}
	if !slices.Equal(run.report.ItemIDs, []string{capItem}) {
		t.Errorf("report item_ids = %v, want [%s]", run.report.ItemIDs, capItem)
	}
	if run.report.Cycle != capCycle || run.report.Phase != "build" {
		t.Errorf("report names cycle %d phase %q, want %d build", run.report.Cycle, run.report.Phase, capCycle)
	}
}

func TestStopReviewCap_ALaneWithoutAScopeFileStillCarriesItsWorktree(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "build", nil, nil, extendingReviewer(capScriptedExtends))

	if !run.reported || run.report.FailureClass != "capability" {
		t.Fatalf("the cap must escalate without a scope file; reported=%v report=%+v", run.reported, run.report)
	}
	if run.report.Worktree != run.worktree {
		t.Errorf("report worktree = %q, want %q", run.report.Worktree, run.worktree)
	}
	if len(run.report.ItemIDs) != 0 {
		t.Errorf("report item_ids = %v, want none when the lane has no scope file", run.report.ItemIDs)
	}
}

func TestStopReviewCap_TheEscalationEmitsOneSignalNamingTheCycleTheRoundsAndTheirTimes(t *testing.T) {
	t.Parallel()
	run := runCapLoop(t, "build", []string{capItem}, nil, extendingReviewer(capScriptedExtends))

	if len(run.signals) != 1 {
		t.Fatalf("%s emitted %d time(s), want exactly 1", stopReviewCapCode, len(run.signals))
	}
	sig := run.signals[0]
	if sig.Cycle != capCycle || sig.Phase != "build" {
		t.Errorf("signal names cycle %d phase %q, want %d build", sig.Cycle, sig.Phase, capCycle)
	}
	if sig.Module != signalcenter.ModuleBridge {
		t.Errorf("signal module = %q, want %q", sig.Module, signalcenter.ModuleBridge)
	}
	if !sig.Severity.AtLeast(signalcenter.SeverityWarn) {
		t.Errorf("signal severity = %q, want warn or above", sig.Severity)
	}
	if sig.Fields["rounds"] != "3" {
		t.Errorf("fields.rounds = %q, want 3", sig.Fields["rounds"])
	}
	if sig.Fields["failure_class"] != "capability" {
		t.Errorf("fields.failure_class = %q, want capability", sig.Fields["failure_class"])
	}
	times := strings.Split(sig.Fields["round_times"], ",")
	if len(times) != 3 {
		t.Fatalf("fields.round_times = %q, want 3 comma-separated times", sig.Fields["round_times"])
	}
	var parsed []time.Time
	for _, ts := range times {
		at, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			t.Fatalf("round time %q is not RFC3339: %v", ts, err)
		}
		parsed = append(parsed, at)
	}
	for i := 1; i < len(parsed); i++ {
		if got := parsed[i].Sub(parsed[i-1]); got != capRoundSpacing {
			t.Errorf("round %d is %s after round %d, want %s", i+1, got, i, capRoundSpacing)
		}
	}
	if first := parsed[0]; first.Before(run.baseTime) || first.After(run.baseTime.Add(capRoundSpacing)) {
		t.Errorf("first round time %s is outside the clock window starting %s", first, run.baseTime)
	}
	var reported []string
	for _, r := range run.report.Rounds {
		reported = append(reported, r.At)
	}
	if !slices.Equal(reported, times) {
		t.Errorf("signal round_times %v differ from the report rounds %v", times, reported)
	}
}
