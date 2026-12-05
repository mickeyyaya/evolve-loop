package bridge

import "fmt"

func (w replWaiter) closeout(state *replWaitState) (replWaitResult, int) {
	if state.completed {
		return state.result, ExitOK
	}
	if state.heldDeliverableStands() {
		fmt.Fprintf(w.deps.Stderr, "%s the session did not write %s again after the returned findings (%s); the first deliverable stands and the review gate judges it\n", w.prefix, w.cfg.Artifact, waitEndOf(state))
		return state.result, ExitOK
	}

	fmt.Fprintf(w.deps.Stderr, "%s FAIL: completion never signalled (artifact %s; %s)\n", w.prefix, w.cfg.Artifact, waitEndOf(state))
	fmt.Fprintf(w.deps.Stderr, "%s diagnostic: files present under workspace %s:\n", w.prefix, w.cfg.Workspace)
	for _, line := range listWorkspaceFiles(w.cfg.Workspace) {
		fmt.Fprintf(w.deps.Stderr, "%s   %s\n", w.prefix, line)
	}

	if state.lastVerdict.Action == ReviewPause || state.lastVerdict.Action == ReviewStop {
		_ = w.writeEscalation(state)
	}

	strippedPane := strippedForExhaustionScan(state.result.lastGoodPane, w.responder.injectedPrompt)
	warnExhaustionRegexDrift(w.deps.Stderr, w.prefix, w.launch.name, strippedPane, state.paneProfile.ExhaustedRegex)
	transient := classifyTransientPane(w.launch.name, strippedPane)
	w.writeArtifactTimeoutMarker(state, transient)

	if state.transientShortcircuit && w.ctx.Err() == nil {
		w.deps.Sleep(transientRedispatchDelay)
	}
	return state.result, ExitArtifactTimeout
}

func waitEndOf(state *replWaitState) string {
	if state.paneLost {
		return "the pane was lost"
	}
	return fmt.Sprintf("stop-review paused after %d interval(s) of %ds", state.attempt+1, state.intervalS)
}

func (w replWaiter) writeEscalation(state *replWaitState) error {
	ev, verdict := state.lastEvent, state.lastVerdict
	report := escalationReport{
		Phase: w.phaseName, Cycle: w.cfg.Cycle, ElapsedS: ev.ElapsedS, IntervalS: ev.IntervalS,
		Attempt: ev.Attempt, StopKind: string(ev.Kind), Action: string(verdict.Action),
		Reason: verdict.Reason, FinalPane: ev.StdoutTail,
	}
	if state.capRounds != nil {
		report.FailureClass = stopReviewCapClass
		report.Rounds = state.capRounds
		report.Worktree = w.cfg.Worktree
		report.ItemIDs = laneItemIDs(w.cfg.Workspace)
	}
	return writeEscalationReportWith(w.cfg.Workspace, report)
}
