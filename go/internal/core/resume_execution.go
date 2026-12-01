package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/explanationdocs"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasespec"
	"github.com/mickeyyaya/evolve-loop/go/internal/recovery"
)

type resumeExecution struct {
	orchestrator    *Orchestrator
	ctx             context.Context
	request         CycleRequest
	resumePoint     *ResumePoint
	state           State
	cycleState      CycleState
	cycle           int
	startPhase      Phase
	envSnapshot     map[string]string
	contextSnapshot map[string]string
	initialResult   CycleResult
	preResumeHEAD   string
	checkout        *checkoutDecision

	closeout *cycleRun
}

func (r *resumeExecution) checkoutDecision() *checkoutDecision {
	if r.checkout == nil {
		r.checkout = &checkoutDecision{}
	}
	return r.checkout
}

func (r *resumeExecution) run() (result CycleResult, retErr error) {
	o := r.orchestrator
	ctx := r.ctx
	req := r.request
	resumePoint := r.resumePoint
	state := r.state
	cs := r.cycleState
	cycle := r.cycle
	startPhase := r.startPhase
	envSnap := r.envSnapshot
	ctxSnap := r.contextSnapshot
	result = r.initialResult
	preResumeHEAD := r.preResumeHEAD

	var phaseTimings []phaseTimingEntry
	completed := false
	timingOwner := &cycleRun{o: o, ctx: context.Background(), req: req, cycle: cycle, cs: cs, state: state, result: result, stage: o.beginStageSession(cycle)}
	r.closeout = timingOwner
	defer func() {
		o.releaseSeal(func() { timingOwner.stage.finish(ctx, retErr, completed, result.FinalVerdict) })
	}()
	defer func() {
		if completed || isParked(retErr) || ctx.Err() != nil {
			return
		}
		result.FinalVerdict = VerdictFAIL
		timingOwner.cs, timingOwner.state, timingOwner.result = cs, state, result
		timingOwner.abnormalEpilogue(retErr)
		result = timingOwner.result
	}()
	defer func() {
		emitPhaseOutputsSignal(cs.WorkspacePath, cycle, cs.CompletedPhases,
			phasecontract.NewCatalogResolver(o.catalog.Get))
		if len(phaseTimings) == 0 {
			return
		}
		timingOwner.cs, timingOwner.phaseTimings = cs, phaseTimings
		timingOwner.flushPhaseTimings()
	}()

	fl := r.learning(&state, &cs, &result, &phaseTimings)
	cursor := newResumeCursor(startPhase)
	shipRecoveries := 0
	dispatches := map[Phase]int{}
	maxIterations := o.phaseIterationLimit()
	entryBase := keptPredicateBase
	for safety := 0; safety < maxIterations; safety++ {
		next, err := cursor.next(o, cs, req.ProjectRoot)
		if err != nil {
			return result, fmt.Errorf("transition from %s: %w", cursor.current, err)
		}
		if next == PhaseEnd {
			cursor.finish()
			break
		}
		predicates, err := sealResumedBuildEntry(next, req.ProjectRoot, cs, cycle, entryBase)
		entryBase = sealedPredicateBase
		if err != nil {
			return result, err
		}

		runner, ok := o.runners[next]
		if !ok {
			noRunnerErr := fmt.Errorf("%w: no runner registered for phase %s", ErrPhaseInvalid, next)
			o.recordPhaseOutcome(&result, &phaseTimings, cs.WorkspacePath,
				phaseOutcomeFrom(next, PhaseResponse{}, 0, noRunnerErr.Error(), ""))
			return result, noRunnerErr
		}

		cs.Phase = string(next)
		cs.PhaseStartedAt = o.now().UTC().Format(time.RFC3339)
		cs.ActiveAgent = string(next)
		if next == PhaseAudit {
			resetFloorFailReason(&cs, next)
			supersedePreviousAuditRound(&cs)
		}
		if err := o.storage.WriteCycleState(ctx, cs); err != nil {
			return result, fmt.Errorf("write cycle-state pre-%s: %w", next, err)
		}
		o.emitPhaseDispatched(cycle, cs.RunID, next)

		if resumePoint.StatePath != "" && ResumeBoundaryCheckpointer != nil {
			if err := ResumeBoundaryCheckpointer(cs, req.ProjectRoot, o.now()); err != nil {
				return result, fmt.Errorf("resume checkpoint before %s: %w", next, err)
			}
		}

		phaseCtx := seedAuditRepairContext(ctxSnap, next, cs)
		phaseCtx = o.seedDispatchContext(ctx, phaseCtx, next, cs, req.ProjectRoot)
		archiveRepairPrompts(cs, next)
		consumeDispatchFlags(&cs, next)
		if next == PhaseRetro {
			o.clearRetroDecisionInput(&cs)
		}
		phaseReq := PhaseRequest{
			Cycle:                           cycle,
			AuditRound:                      cs.AuditDispatches,
			ProjectRoot:                     req.ProjectRoot,
			Workspace:                       cs.WorkspacePath,
			Worktree:                        cs.ActiveWorktree,
			WorktreeBaseSHA:                 cs.WorktreeBaseSHA,
			ExplanationDocumentationVersion: cs.ExplanationDocumentationVersion,
			RunID:                           cs.RunID,
			GoalHash:                        req.GoalHash,
			PreviousPhase:                   string(cursor.current),
			Env:                             envSnap,
			Context:                         phaseCtx,
			Signals:                         dispatchSignals(next, cs.WorkspacePath, req.ProjectRoot),
			Fence:                           o.fenceFor(next, cs),
		}
		dispatch := &cycleRun{o: o, ctx: ctx, req: req, cs: cs, cycle: cycle, ctxSnap: ctxSnap, retryConfig: o.retryConfig, workflowConfig: o.workflowConfig, checkout: r.checkoutDecision(), recoveryDepth: shipRecoveries, phaseDispatches: dispatches}
		dispatch.applyDispatchPolicy(next, &phaseReq)
		if next != PhaseBuild {
			projectBuildExplanation(req.ProjectRoot, cs).apply(&phaseReq)
		}
		phaseBaseline, resp, attempts, err := o.resumeDispatch(dispatch, next, phaseReq, dispatch.resumeDispatchRetryOpts())
		pauseOnQuotaWall := func() {
			dispatch.result, dispatch.phaseTimings = result, phaseTimings
			err = dispatch.pauseForQuota(next, resp, attempts, err)
			result, phaseTimings = dispatch.result, dispatch.phaseTimings
		}
		if errors.Is(err, ErrAllFamiliesExhausted) {
			pauseOnQuotaWall()
			return result, err
		}
		if err != nil {
			dispatch.result, dispatch.phaseTimings = result, phaseTimings
			routed, recovered, shipErr := dispatch.recoverResumedShip(next, err, resp, attempts)
			if recovered {
				cs, result, phaseTimings, shipRecoveries = dispatch.cs, dispatch.result, dispatch.phaseTimings, dispatch.recoveryDepth
				cursor.rerouteFromShip(routed)
				continue
			}
			phaseErr := fmt.Errorf("phase %s: %w", next, shipErr)
			o.diagnoseDispatchFailure(ctx, fl.failing(next, shipErr, attempts))
			o.failPhase(ctx, fl.failing(next, phaseErr, attempts), phaseOutcomeFrom(next, resp, attempts, phaseErr.Error(), cs.PhaseStartedAt))
			dispatch.noteLoginWall(next, walkedWall(shipErr))
			return result, phaseErr
		}
		if !IsVerdict(resp.Verdict) {
			ferr := fmt.Errorf("phase %s returned non-canonical verdict %q", next, resp.Verdict)
			o.writePhaseFailureDiag(cs.WorkspacePath, string(next), cycle, ferr, attempts)
			o.failPhase(ctx, fl.failing(next, ferr, attempts), phaseOutcomeFrom(next, resp, attempts, ferr.Error(), cs.PhaseStartedAt))
			return result, ferr
		}
		o.normalizeBuildWorktree(ctx, next, cs, req.ProjectRoot)
		resp, err = o.reviewResumedDeliverable(resumedDeliverable{ctx: ctx, projectRoot: req.ProjectRoot, cycle: cycle, cs: cs, phase: next, runner: runner, req: phaseReq, resp: resp, baseline: phaseBaseline, count: dispatch.countDispatch, predicates: predicates})
		if blocked := (resumedBlocker{}); errors.As(err, &blocked) {
			result, phaseTimings = dispatch.endResumeOnBlocker(next, &dispatchResult{resp: resp, attemptCount: attempts, phaseReq: phaseReq}, blocked.diag, result, phaseTimings, &cursor)
			break
		}
		if handback := (tddHandback{}); errors.As(err, &handback) {
			dispatch.result, dispatch.phaseTimings = result, phaseTimings
			dispatch.handBackToTDD(handback, &dispatchResult{resp: resp, attemptCount: attempts}, &cursor)
			cs, result, phaseTimings = dispatch.cs, dispatch.result, dispatch.phaseTimings
			continue
		}
		if errors.Is(err, ErrAllFamiliesExhausted) {
			pauseOnQuotaWall()
			return result, err
		}
		dispatch.noteLoginWall(next, walkedWall(err))
		if ending, ok := resumedEndOutcome(err, next, resp, attempts, cs.PhaseStartedAt); ok {
			o.failPhase(ctx, fl.failing(next, err, attempts), ending)
			return result, wrapCycleLevelError(next, err)
		}
		if err != nil {
			o.failPhase(ctx, fl.failing(next, err, attempts), phaseOutcomeFrom(next, resp, attempts, err.Error(), cs.PhaseStartedAt))
			return result, err
		}
		o.latchShip(req.ProjectRoot, &cs, next, resp.Verdict)
		if o.explanationRefreshEligible(cs, next) {
			requiresBuild, refreshErr := explanationdocs.RefreshResult(ctx, explanationBinding(req.ProjectRoot, cs))
			reentry, abortErr := o.routeAfterExplanationRefresh(&cs, next, requiresBuild, refreshErr)
			if abortErr != nil {
				phaseErr := fmt.Errorf("resume refresh Build explanation after %s: %w", next, abortErr)
				o.failPhase(ctx, fl.failing(next, phaseErr, attempts), phaseOutcomeFrom(next, resp, attempts, phaseErr.Error(), cs.PhaseStartedAt))
				return result, phaseErr
			}
			if reentry != "" {
				cursor.schedule(reentry)
			}
		}

		if lerr := o.appendResumedPhaseLedger(ctx, cycle, next); lerr != nil {
			o.recordPhaseOutcome(&result, &phaseTimings, cs.WorkspacePath, phaseOutcomeFrom(next, resp, attempts, lerr.Error(), cs.PhaseStartedAt))
			return result, lerr
		}

		o.emitPhaseBindings(ctx, cycle, req.ProjectRoot, cs, next, resp.Verdict)
		completion := phaseCompletionRecord{
			orchestrator: o,
			ctx:          ctx,
			request:      req,
			cycle:        cycle,
			phase:        next,
			response:     resp,
			attempts:     attempts,
			state:        &state,
			cycleState:   &cs,
			result:       &result,
			timings:      &phaseTimings,
		}
		if err := completion.persist(); err != nil {
			return result, err
		}
		cursor.advance(next, resp.Verdict)

		if err := o.resumeAfterAudit(&cs, &cursor, &result, phaseTimings, resp.Verdict); err != nil {
			return result, err
		}

		if o.successorStrategy(cursor.current) == phasespec.BranchingHistory {
			cs.FailedAt = state.FailedAt
			branch, extraEnv, reason, sysFail := o.decideAfterRetro(cs, resp.Verdict, state.FailedAt)
			for k, v := range extraEnv {
				envSnap[k] = v
			}
			consumeBookkeepingRegradeGrant(&cs, reason)
			consumeAuditRepairGrant(&cs, reason)
			reason = o.escalateRetroReasonForHistory(req.ProjectRoot, reason, state.FailedAt)
			if gateErr := o.finalizeRetroCompletion(cs.WorkspacePath); gateErr != nil {
				fmt.Fprintf(os.Stderr, "[orchestrator] WARN retro: %v\n", gateErr)
				reason = gateErr.Error() + "; " + reason
			}
			result.RetroDecision = reason
			o.carryDefer(cs, reason, &result)
			if sysFail != nil && result.SystemFailure == nil {
				result.SystemFailure = sysFail
			}
			if branch == PhaseEnd {
				cursor.finish()
				break
			}
			if !o.sm.CanTransition(PhaseRetro, branch) {
				return result, fmt.Errorf("retro→%s not allowed by state machine", branch)
			}
			cursor.schedule(branch)
		}
	}

	if !cursor.reachedEnd {
		timingOwner.ctx, timingOwner.cs, timingOwner.state = ctx, cs, state
		timingOwner.result, timingOwner.phaseTimings = result, phaseTimings
		timingOwner.current = cursor.current
		timingOwner.recordChokepointEscape(fmt.Sprintf(
			"transition-table cycle guard: resume dispatch loop ran %d iterations without reaching PhaseEnd (cursor stalled at phase %q) — a transition cycle prevented termination; ADR-0044 C1 chokepoint escape",
			maxIterations, cursor.current))
		result, phaseTimings = timingOwner.result, timingOwner.phaseTimings
		cs, state = timingOwner.cs, timingOwner.state
		return result, fmt.Errorf("resume iteration limit: %d dispatch iterations without reaching PhaseEnd at %s", maxIterations, cursor.current)
	}
	result.TerminationReason = cursor.termination.reason
	cr := timingOwner
	cr.ctx, cr.cs, cr.state, cr.result = ctx, cs, state, result
	cr.phaseTimings, cr.preCycleHEAD = phaseTimings, preResumeHEAD
	cr.current, cr.lastVerdict = cursor.current, cursor.lastVerdict
	if err := cr.completeCycle(); err != nil {
		result = cr.result
		return result, err
	}
	result = cr.result
	completed = true
	cs.Phase, cs.ActiveAgent = string(PhaseEnd), ""
	cs.FinalVerdict = result.FinalVerdict
	if err := o.storage.WriteCycleState(ctx, cs); err != nil {
		return result, fmt.Errorf("resume terminal state: %w", err)
	}

	return result, nil
}

func (r *resumeExecution) learning(state *State, cs *CycleState, result *CycleResult, timings *[]phaseTimingEntry) failureLearningRequest {
	return failureLearningRequest{
		CycleRequest: r.request, Cycle: r.cycle, State: state, CycleState: cs,
		Context: r.contextSnapshot, Env: r.envSnapshot, Result: result, Timings: timings,
	}
}

func sealResumedBuildEntry(next Phase, projectRoot string, cs CycleState, cycle int, base func(CycleState, int) (predicateBase, error)) (predicateBase, error) {
	if next != PhaseBuild {
		return predicateBase{}, nil
	}
	if err := sealBuildExplanationContext(projectRoot, cs); err != nil {
		return predicateBase{}, fmt.Errorf("resume seal Build explanation context: %w", err)
	}
	predicates, err := base(cs, cycle)
	if err != nil {
		return predicateBase{}, fmt.Errorf("resume seal predicate base: %w", err)
	}
	return predicates, nil
}

func (o *Orchestrator) appendResumedPhaseLedger(ctx context.Context, cycle int, phase Phase) error {
	err := o.ledger.Append(ctx, LedgerEntry{
		TS:       o.now().UTC().Format(time.RFC3339),
		Cycle:    cycle,
		Role:     string(phase),
		Kind:     "phase",
		ExitCode: 0,
	})
	if err != nil {
		return fmt.Errorf("ledger append for %s: %w", phase, err)
	}
	return nil
}

func (cr *cycleRun) handBackToTDD(h tddHandback, dr *dispatchResult, cursor *resumeCursor) {
	cr.routePredicateDefectToTDD(dr, h.route)
	cursor.advance(h.phase, dr.resp.Verdict)
	cursor.schedule(cr.scheduledNext)
}

func resumedEndOutcome(err error, next Phase, resp PhaseResponse, attempts int, startedAt string) (recovery.PhaseOutcome, bool) {
	var ended blockerEnd
	if errors.As(err, &ended) {
		return endedBlockerOutcome(next, resp, attempts, ended, startedAt), true
	}
	var rejected resumedRejection
	if errors.As(err, &rejected) {
		return rejectedOutcome(phaseOutcomeFrom(next, resp, attempts, err.Error(), startedAt)), true
	}
	return recovery.PhaseOutcome{}, false
}
