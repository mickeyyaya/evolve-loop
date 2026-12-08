package core

import (
	"context"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

const fastGuardBudget = 60 * time.Second

const CodeFloorGuardTierShadow signalcenter.Code = "BUILD_FLOOR_GUARD_TIER_SHADOW"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeFloorGuardTierShadow, "the fast guard tier of the build floor ran the repo-contract scanner pack without its heavy packages at stage shadow, so the floor outcome did not change; fields.stage, would_refuse (true when enforce would refuse the lane), outcome (green, red or unjudged), cause (empty, or deadline, error, not_run, no_key, tree_moved, parent_ended or window), caller (the lock caller class), elapsed_ms")
}

type fastGuardTier struct {
	run    RepoContractPackFn
	budget time.Duration
	key    keyFn
}

func FastGuardFloorChecks(run RepoContractPackFn) BuildFloorCheckFn {
	return fastGuardTier{run: run, budget: fastGuardBudget, key: ReceiptTreeKey}.check
}

func (t fastGuardTier) check(ctx context.Context, in ReviewInput) []string {
	stage := floorGuardTierStage(in)
	if stage == config.StageOff || in.Worktree == "" {
		return nil
	}
	obs := &packObserver{in: in, key: t.key}
	t.start(ctx, in, obs)
	v := obs.record(ctx, tierFast, FloorFastReceiptFile)
	run := tierRun{in: in, obs: obs, v: v, caller: verifylock.CallerOf(ctx)}
	if stage == config.StageShadow {
		run.emitFloorGuardShadow(stage)
		return nil
	}
	return run.lines(ctx)
}

type tierRun struct {
	in     ReviewInput
	obs    *packObserver
	v      guardVerdict
	caller signalcenter.LockCaller
}

func (t fastGuardTier) start(ctx context.Context, in ReviewInput, obs *packObserver) {
	runs, _ := repocontract.PackRuns(repoContractGate(in, BuildFloorStage()), in.Worktree)
	switch {
	case !runs:
		obs.skip = causeNotRun
	case ctx.Err() != nil:
		obs.skip = causeParentEnd
	case t.windowTooShort(ctx):
		obs.skip = causeWindow
	default:
		runCtx, cancel := context.WithTimeout(ctx, t.budget)
		defer cancel()
		_, _, _ = obs.wrap(t.run)(runCtx, in.ProjectRoot, in.Worktree, changedOrUnknown(ctx, in, BuildFloorStage()))
	}
}

func (t fastGuardTier) windowTooShort(ctx context.Context) bool {
	deadline, bounded := ctx.Deadline()
	return bounded && verifylock.CallerOf(ctx) == signalcenter.LockCallerBeforeClose && time.Until(deadline) < t.budget
}

func (r tierRun) lines(ctx context.Context) []string {
	switch {
	case !r.v.refusesAt(r.caller):
		return nil
	case r.v.outcome == guardRed:
		return r.in.repoContractLines(ctx, BuildFloorStage(), r.obs.reds, r.obs.diag)
	}
	return []string{"fast guard tier: guards unjudged (" + r.v.cause + "), so the whole-tree guards gave no answer for this tree; rerun when the host is quiet"}
}

func floorGuardTierStage(in ReviewInput) config.Stage {
	root := in.ProjectRoot
	if root == "" {
		root = in.Worktree
	}
	p := policy.LoadOrDefaults(filepath.Join(root, ".evolve", "policy.json"), in.errOut())
	stage, _ := config.GateStage(p.GatesConfig().FloorGuardTierStage)
	return stage
}

func (r tierRun) emitFloorGuardShadow(stage config.Stage) {
	named := string(r.caller)
	if r.caller.IsGate() {
		named = string(signalcenter.LockCallerGate)
	}
	refuse := strconv.FormatBool(r.v.refusesAt(r.caller))
	r.in.Signals.Emit(signalcenter.Event{
		Cycle: r.in.Cycle, RunID: r.in.RunID, Phase: string(PhaseBuild),
		Module: signalcenter.ModuleBuild, Origin: "fastGuardTier.check", Kind: signalcenter.KindPhaseOutcome,
		Severity: signalcenter.SeverityInfo, Code: CodeFloorGuardTierShadow,
		Reason: "fast guard tier (" + stage.String() + "): would_refuse=" + refuse + " outcome=" + r.v.outcome + " cause=" + r.v.cause,
		Fields: map[string]string{
			"stage": stage.String(), "would_refuse": refuse, "outcome": r.v.outcome, "cause": r.v.cause,
			"caller": named, "elapsed_ms": strconv.FormatInt(r.obs.elapsed.Milliseconds(), 10),
		},
	})
}
