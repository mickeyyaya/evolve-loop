package core

import (
	"github.com/mickeyyaya/evolve-loop/go/internal/codereview"
	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func reviewFixGrant(d codereview.RoundDecision, round int) int {
	if d.Decision != string(convergence.ActionContinue) {
		return 0
	}
	return round
}

func (o *Orchestrator) reviewConvergence() policy.ConvergenceConfig {
	cfg := o.workflowConfig.Convergence
	if budget := o.workflowConfig.CodeReviewRepair.MaxRounds; budget > 0 {
		cfg.MaxFixRounds = budget
	}
	return cfg
}

func (o *Orchestrator) withReviewGrant(state *cyclestate.ReviewRepair, d codereview.RoundDecision, round int) *cyclestate.ReviewRepair {
	if o.workflowConfig.CodeReviewRepair.Stage != convergenceEnforceStage {
		return state
	}
	return state.WithPendingFixRound(reviewFixGrant(d, round))
}

func (o *Orchestrator) clearReviewGrant(state *cyclestate.ReviewRepair, phase Phase) *cyclestate.ReviewRepair {
	if phase != Phase(codereview.PhaseName) || o.workflowConfig.CodeReviewRepair.Stage != convergenceEnforceStage {
		return state
	}
	return state.WithPendingFixRound(0)
}

func (cr *cycleRun) scheduleReentries(verdict string) {
	if branch, ok := cr.o.decideAfterReview(cr.cs, cr.current); ok {
		cr.scheduledNext = branch
	}
	if branch, ok := cr.o.decideExplanationCorrection(&cr.cs, cr.current, verdict); ok {
		cr.scheduledNext = branch
	}
}

func (o *Orchestrator) decideAfterReview(cs CycleState, current Phase) (Phase, bool) {
	if current != Phase(codereview.PhaseName) || o.workflowConfig.CodeReviewRepair.Stage != convergenceEnforceStage {
		return "", false
	}
	if cs.ReviewRepair.Pending() < 1 {
		return "", false
	}
	return PhaseBuild, true
}
