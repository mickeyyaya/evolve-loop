package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/checkpoint"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func runResumeBatch(
	ctx context.Context,
	cfg loopConfig,
	orch loopCycleRunner,
	lifecycle inboxmover.LedgerAppender,
	signals *signalcenter.Center,
	cycleEnv, cycleCtx map[string]string,
	lr *loopResult,
	stdout, stderr io.Writer,
) int {
	lr.Resumed = true
	rp, ok := loadAndValidateResumePoint(ctx, cfg, lr, stdout, stderr)
	if !ok {
		return 2
	}
	defer checkpoint.BindLane(rp.PoolID)()
	fmt.Fprintf(stderr, "[resume] cycle=%d phase=%s reason=%s cost=$%.2f state=%s\n",
		rp.CycleID, rp.Phase, rp.Reason, rp.CostAtPause, rp.StatePath)
	if !admitResume(cfg, rp, lr, stdout, stderr) {
		return 2
	}

	restoreState := core.ActivateResumeStatePath(rp, cfg.EvolveDir)
	defer restoreState()

	req := core.CycleRequest{
		ProjectRoot:           cfg.ProjectRoot,
		GoalHash:              cfg.GoalHash,
		Env:                   cycleEnv,
		Context:               cycleCtx,
		DisableWorkspaceGuard: disableWorkspaceGuardForTest,
		BypassPolicy:          cfg.BypassPolicy,
		AcceptIdentityChange:  cfg.AcceptIdentityChange,
	}
	result, err := orch.RunCycleFromPhase(ctx, req, rp)
	reapCycleSessions(cfg.ProjectRoot, result.Cycle, stderr)
	lr.Cycles = append(lr.Cycles, result)

	if ctx.Err() != nil {
		emitSignalStop(stdout, stderr, lr, result.Cycle)
		return 130
	}
	if code, parked := lr.resumeParkExit(err, cfg, result, signals, stdout, stderr); parked {
		return code
	}
	closeout := result
	if err != nil {
		closeout.FinalVerdict = core.VerdictFAIL
	}
	if applied, cerr := closeoutCycleOutcome(closeout, cfg.ProjectRoot, cfg.EvolveDir, stderr, lifecycle, signals); cerr != nil {
		fmt.Fprintf(stderr, "evolve loop: resume: WARN: could not apply cycle %d %s to the inbox: %v\n", result.Cycle, applied, cerr)
	}
	lr.StopReason = resumeStopReason(result, err, stderr)
	if lr.StopReason == "error" || lr.StopReason == "fail" {
		lr.emitFatal(stdout, stderr, cfg, result.Cycle)
		return 2
	}

	sweepSealedCycleGC(cfg, result.Cycle, stderr)
	finalizeCompletedCycle(cfg, stderr)
	lr.emit(stdout)
	return 0
}

func resumeStopReason(result core.CycleResult, err error, stderr io.Writer) string {
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "evolve loop: resume cycle %d: %v\n", result.Cycle, err)
		return "error"
	case result.FinalVerdict == core.VerdictFAIL:
		return "fail"
	}
	return "resumed_complete"
}

func (lr *loopResult) resumeParkExit(err error, cfg loopConfig, result core.CycleResult, signals *signalcenter.Center, stdout, stderr io.Writer) (int, bool) {
	switch {
	case errors.Is(err, core.ErrAllFamiliesExhausted):
		lr.emitQuotaPause(cfg, result, stdout, stderr)
		paused, _ := pausedFromCheckpoint(result, cfg.EvolveDir)
		wallPause{result: paused, projectRoot: cfg.ProjectRoot, impact: sequentialImpact(cfg.ProjectRoot, result.Cycle), origin: "runResumeBatch"}.emit(signals)
		return fleet.ExitDeferred, true
	case errors.Is(err, core.ErrMainRedParked):
		return lr.emitMainRedPark("evolve loop: resume", result.Cycle, stdout, stderr), true
	}
	return 0, false
}

var recordResume = checkpoint.RecordResume

func refusedResumeLines(cycle int, cp checkpoint.Checkpoint, projectRoot string, now time.Time) []string {
	qp := quotaPauseOf(cycle, cp)
	qp.Workspace = cycleWorkspace(projectRoot, cycle)
	if !qp.Wall.HasLogin() && !qp.Wall.HasQuota() && qp.OperatorAction != "" {
		return []string{fmt.Sprintf("WALL-PAUSE: cycle=%d attempts=%d/%d auto-resume=off: %s", cycle, qp.Attempts, qp.MaxAttempts, qp.OperatorAction)}
	}
	return qp.report(now)
}

func admitResume(cfg loopConfig, rp *core.ResumePoint, lr *loopResult, stdout, stderr io.Writer) bool {
	cp, admitted, err := recordResume(rp.StatePath, cfg.AutoResume)
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "evolve loop: resume: %v\n", err)
		lr.StopReason = "error"
		lr.emitFatal(stdout, stderr, cfg, rp.CycleID)
		return false
	case !admitted:
		for _, line := range refusedResumeLines(rp.CycleID, cp, cfg.ProjectRoot, time.Now()) {
			fmt.Fprintln(stderr, line)
		}
		lr.StopReason = "auto-resume-refused"
		lr.emit(stdout)
		return false
	}
	return true
}

var errLegacyLaneCheckpointStage = errors.New("checkpoint integration stage")

func loadAndValidateResumePoint(ctx context.Context, cfg loopConfig, lr *loopResult, stdout, stderr io.Writer) (*core.ResumePoint, bool) {
	rp, err := loadBatchResumePoint(ctx, cfg, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "evolve loop: resume: %v\n", err)
		lr.StopReason = "error"
		lr.emitFatal(stdout, stderr, cfg, 0)
		return nil, false
	}
	if err := legacyLaneCheckpointErr(cfg, rp, stderr); err != nil {
		fmt.Fprintf(stderr, "evolve loop: resume: %v\n", err)
		lr.StopReason = "error"
		lr.emitFatal(stdout, stderr, cfg, rp.CycleID)
		return nil, false
	}
	return rp, true
}

func loadBatchResumePoint(ctx context.Context, cfg loopConfig, stderr io.Writer) (*core.ResumePoint, error) {
	if cfg.resumePoint != nil {
		return cfg.resumePoint, nil
	}
	return core.LoadResumeState(ctx, cfg.ProjectRoot, cfg.EvolveDir, leafResumeOptions(cfg.ProjectRoot, stderr))
}

func legacyLaneCheckpointErr(cfg loopConfig, rp *core.ResumePoint, stderr io.Writer) error {
	if rp.PoolID > 0 {
		return nil
	}
	scope := rp.Scope
	if len(scope) == 0 {
		scope = core.LaneScopeIDs(cycleWorkspace(cfg.ProjectRoot, rp.CycleID))
	}
	if len(scope) == 0 {
		return nil
	}
	stage, err := policy.LoadOrDefaults(filepath.Join(cfg.EvolveDir, "policy.json"), stderr).FleetIntegrationStage()
	if err != nil {
		return fmt.Errorf("%w %s: %v", errLegacyLaneCheckpointStage, rp.StatePath, err)
	}
	if stage == policy.FleetIntegrationEnforce {
		return fmt.Errorf("fleet.integration.stage=enforce refuses legacy lane checkpoint %s without a pool id", rp.StatePath)
	}
	return nil
}
