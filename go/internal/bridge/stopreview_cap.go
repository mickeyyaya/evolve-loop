package bridge

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/committedset"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeStopReviewCapReached signalcenter.Code = "BRIDGE_STOP_REVIEW_CAP_REACHED"

	maxBuildStopReviewRounds = 3
	stopReviewCapClass       = "capability"
	stopReviewCapOrigin      = "stopReviewCap.refuse"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBridge, CodeStopReviewCapReached, "a build phase asked for a fourth stop_review round without a build floor step in between; the round is refused and the cycle escalates with failure class capability, carrying its worktree and items; fields rounds, round_times, failure_class")
}

type stopReviewRound struct {
	Round int    `json:"round"`
	At    string `json:"at"`
}

type stopReviewCap struct {
	rounds    []time.Time
	floorSeen int
}

func (c *stopReviewCap) admit(floorSteps int, now time.Time) bool {
	if floorSteps > c.floorSeen {
		c.floorSeen = floorSteps
		c.rounds = nil
	}
	if len(c.rounds) >= maxBuildStopReviewRounds {
		return false
	}
	c.rounds = append(c.rounds, now)
	return true
}

func (c *stopReviewCap) report() []stopReviewRound {
	out := make([]stopReviewRound, len(c.rounds))
	for i, at := range c.rounds {
		out[i] = stopReviewRound{Round: i + 1, At: at.UTC().Format(time.RFC3339)}
	}
	return out
}

func (w replWaiter) floorStepsOfCycle() int {
	n := 0
	for _, e := range w.deps.Signals.Recent() {
		if e.Code == core.CodeBuildFloorStepTimed && e.Cycle == w.cfg.Cycle {
			n++
		}
	}
	return n
}

func (w replWaiter) reviewRound(state *replWaitState) ReviewVerdict {
	if verdict, refused := w.refuseCappedRound(state); refused {
		return verdict
	}
	return state.reviewer.Review(state.lastEvent)
}

func (w replWaiter) refuseCappedRound(state *replWaitState) (ReviewVerdict, bool) {
	if w.cfg.Agent != string(core.PhaseBuild) {
		return ReviewVerdict{}, false
	}
	if state.stopCap.admit(w.floorStepsOfCycle(), w.deps.Now()) {
		return ReviewVerdict{}, false
	}
	rounds := state.stopCap.report()
	state.capRounds = rounds
	times := make([]string, len(rounds))
	for i, r := range rounds {
		times[i] = r.At
	}
	w.deps.Signals.Emit(signalcenter.Event{
		Cycle: w.cfg.Cycle, Phase: w.cfg.Agent, Module: signalcenter.ModuleBridge,
		Origin: stopReviewCapOrigin, Kind: signalcenter.KindBridgeWarning, Severity: signalcenter.SeverityWarn,
		Code:   CodeStopReviewCapReached,
		Reason: fmt.Sprintf("build stop_review round %d refused: %d rounds without a floor step", len(rounds)+1, len(rounds)),
		Fields: map[string]string{
			"rounds":        strconv.Itoa(len(rounds)),
			"round_times":   strings.Join(times, ","),
			"failure_class": stopReviewCapClass,
		},
	})
	return ReviewVerdict{
		Action: ReviewStop,
		Reason: fmt.Sprintf("build made %d stop_review rounds with no floor step in between; the cap is %d, so the cycle escalates as %s and its work is kept", len(rounds), maxBuildStopReviewRounds, stopReviewCapClass),
	}, true
}

func laneItemIDs(workspace string) []string {
	return committedset.LanePin(workspace)
}
