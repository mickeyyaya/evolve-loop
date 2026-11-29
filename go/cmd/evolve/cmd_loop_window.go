package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/loopchain"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/loopwave"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/usageprobe"
)

type batchFlow uint8

const (
	batchProceed batchFlow = iota
	batchNextIteration
	batchStopIterations
	batchReturn
)

type batchDecision struct {
	flow     batchFlow
	exitCode int
}

const loopOperatorBrakeStop = "loop_operator_brake"

func (b *loopBatchCoordinator) prepareIteration(iteration int, fleetConfig *policy.FleetConfig, waveBinary *string, batchStartCycle int) batchDecision {
	if b.ctx.Err() != nil {
		return b.interruptReturn(iteration, "")
	}
	reconcileStaleCycleState(b.ctx, b.deps.Storage, b.cfg.ProjectRoot, time.Now(), b.stderr)
	if exitCode, halted := blockerBreakerHalt(b.cfg.EvolveDir, b.cfg.ProjectRoot, batchStartCycle, b.stderr, b.deps.Signals); halted {
		b.result.StopReason = "pipeline_blocker_halt"
		b.result.emitFatal(b.stdout, b.stderr, b.cfg, 0)
		return batchDecision{flow: batchReturn, exitCode: exitCode}
	}
	if exitCode, halted := b.zeroShipHalt(batchStartCycle); halted {
		b.result.StopReason = "zero_ship_halt"
		b.result.emitFatal(b.stdout, b.stderr, b.cfg, 0)
		return batchDecision{flow: batchReturn, exitCode: exitCode}
	}
	if loopchain.BrakeEngaged(b.cfg.EvolveDir) {
		return b.brakeStop(iteration)
	}
	if decision, stop := b.runPreWave(iteration); stop {
		return decision
	}

	if decision, stop := b.usageHoldStop(iteration); stop {
		return decision
	}

	*fleetConfig = loopwave.ReloadFleetConfig(b.cfg.EvolveDir, *fleetConfig, b.stderr)
	if b.maybeRefreshChainBoundaryAtWave(iteration) {
		b.result.StopReason = "loop_boundary_refresh_reexec"
		if entry, err := lastChainBoundaryRefreshLogEntry(b.cfg.EvolveDir); err == nil {
			b.result.BoundaryRefresh = entry
		}
		b.result.emit(b.stdout)
		return batchDecision{flow: batchReturn}
	}
	if b.ctx.Err() != nil {
		return b.interruptReturn(iteration, "during the boundary refresh ")
	}

	b.resolveWaveBinary(fleetConfig, waveBinary)
	return batchDecision{flow: batchProceed}
}

func (b *loopBatchCoordinator) runPreWave(iteration int) (batchDecision, bool) {
	if b.preWave != nil {
		return b.preWave(iteration)
	}
	return b.probeSyncAndPublish(iteration)
}

func (b *loopBatchCoordinator) probeSyncAndPublish(iteration int) (batchDecision, bool) {
	if err := runPreWaveProbes(b.ctx, b.cfg.ProjectRoot, b.cfg.EvolveDir, b.deps.Signals, b.stderr); err != nil {
		return b.interruptReturn(iteration, "during the pre-wave probes "), true
	}
	if _, halt := syncMainFromOriginAtWaveBoundary(b.ctx, b.cfg.ProjectRoot, b.stderr); halt != nil {
		b.result.StopReason = "plane_diverged_halt"
		if errors.Is(halt, errMainCIRed) {
			b.result.StopReason = "main_ci_red_halt"
		}
		emitLoopHalt(b.deps.Signals, 0, "loopBatchCoordinator.probeSyncAndPublish", CodeLoopHalt, halt.Error(), map[string]string{"stop_reason": b.result.StopReason})
		b.result.emitFatal(b.stdout, b.stderr, b.cfg, 0)
		return batchDecision{flow: batchReturn, exitCode: 2}, true
	}
	if decision, stop := b.updateCLIsAtBoundary(iteration); stop {
		return decision, true
	}
	publishPendingDossiers(b.cfg.ProjectRoot, b.stderr)
	return batchDecision{flow: batchProceed}, false
}

func (b *loopBatchCoordinator) maybeRefreshChainBoundaryAtWave(iteration int) bool {
	return wiredRefresher(b.cfg, b.stderr, b.deps.Signals, loopchain.WithHandoff(loopchain.Handoff{PID: os.Getpid(), WavesDone: iteration})).Refresh(b.ctx, iteration+1)
}

func (b *loopBatchCoordinator) brakeStop(iteration int) batchDecision {
	fmt.Fprintf(b.stderr, "[loop] operator brake %s is engaged — stopping before cycle %d; release it with: evolve loop-stop --release\n", paths.LoopStopPath(b.cfg.EvolveDir), iteration+1)
	b.result.StopReason = loopOperatorBrakeStop
	emitLoopHalt(b.deps.Signals, 0, "loopBatchCoordinator.brakeStop", CodeLoopHalt, "operator brake engaged", map[string]string{"stop_reason": loopOperatorBrakeStop})
	return batchDecision{flow: batchStopIterations}
}

const loopUsageHoldStop = "loop_usage_hold"

func (b *loopBatchCoordinator) usageHoldStop(iteration int) (batchDecision, bool) {
	pol := policy.LoadOrDefaults(filepath.Join(b.cfg.EvolveDir, "policy.json"), b.stderr)
	hold := usageprobe.CheckHold(b.cfg.EvolveDir, pol.CLIHealthConfig().UsageHoldPercent, time.Now())
	if !hold.Held {
		return batchDecision{}, false
	}
	msg := hold.Message(b.cfg.EvolveDir)
	fmt.Fprintf(b.stderr, "[loop] %s — stopping before cycle %d\n", msg, iteration+1)
	b.result.StopReason = loopUsageHoldStop
	emitLoopHalt(b.deps.Signals, 0, "loopBatchCoordinator.usageHoldStop", CodeLoopHalt, msg, map[string]string{"stop_reason": loopUsageHoldStop})
	return batchDecision{flow: batchStopIterations}, true
}

func (b *loopBatchCoordinator) resolveWaveBinary(fleetConfig *policy.FleetConfig, waveBinary *string) {
	if !loopwave.ShouldRunPlan(*fleetConfig) || *waveBinary != "" {
		return
	}
	binary, err := fleetExecutable()
	if err != nil {
		fmt.Fprintf(b.stderr, "[loop] WARN: fleet: cannot resolve binary for fleet dispatch, staying sequential: %v\n", err)
		fleetConfig.Count = 1
		return
	}
	*waveBinary = binary
}

func (b *loopBatchCoordinator) interruptReturn(iteration int, when string) batchDecision {
	where := fmt.Sprintf("%sbefore cycle %d — stopping", when, iteration+1)
	if lanes := batchLaneClaims(b.cfg.ProjectRoot, b.result.batchFirstCycle, b.stderr); len(lanes) > 0 {
		fleetSignalStop(b.stdout, b.stderr, b.result, where, lanes)
	} else {
		signalStop(b.stdout, b.stderr, b.result, where)
	}
	return batchDecision{flow: batchReturn, exitCode: 130}
}

func (b *loopBatchCoordinator) diskSpaceHalt(iteration int) (batchDecision, bool) {
	policyPath := filepath.Join(b.cfg.EvolveDir, "policy.json")
	pol := policy.LoadOrDefaults(policyPath, b.stderr)
	var check looppreflight.CheckResult
	if _, err := policy.Load(policyPath); errors.Is(err, diskfloor.ErrConflict) {
		check = looppreflight.CheckResult{Name: "disk-space", Level: looppreflight.LevelHalt, Message: err.Error(), Detail: fmt.Sprintf("set only %s in .evolve/policy.json", diskfloor.KeyFloorGB)}
	} else {
		res, _ := pol.DiskFloor(b.stderr)
		check = looppreflight.CheckDiskSpace(b.cfg.EvolveDir, res.FloorBytes, looppreflight.DiskFreeBytes)
	}
	if check.Level != looppreflight.LevelHalt {
		return batchDecision{}, false
	}
	b.result.StopReason = "disk_space_halt"
	emitLoopHalt(b.deps.Signals, 0, "loopBatchCoordinator.diskSpaceHalt", CodeLoopHalt,
		fmt.Sprintf("wave %d not launched: %s; %s", iteration, check.Message, check.Detail),
		map[string]string{"stop_reason": b.result.StopReason, "check": check.Name})
	b.result.emitFatal(b.stdout, b.stderr, b.cfg, 0)
	return batchDecision{flow: batchReturn, exitCode: systemFailureHaltExitCode}, true
}

func (b *loopBatchCoordinator) poolRunner(fleetConfig policy.FleetConfig, poolLaunch fleet.LaunchFn, iteration int) (poolRunFn, string) {
	if fleetConfig.Orchestrator.Stage == orchestrator.StageEnforce {
		return b.orchestratedRun(fleetConfig, poolLaunch, iteration), "orchestrator"
	}
	return rollingPool(fleetConfig, rollingPoolOpts{launch: poolLaunch, widthFile: liveWidthFile(b.cfg.EvolveDir), ctl: poolControl{hold: b.floorHold, halted: b.poolHalted}}), "rolling"
}

func (b *loopBatchCoordinator) dispatchPool(iteration int, fleetConfig policy.FleetConfig, launch cycleLaunch) forkOutcome {
	hold, stopSentinel := b.startSentinel(b.ctx)
	defer stopSentinel()
	b.floorHold = hold
	run, mode := b.poolRunner(fleetConfig, launch.LaunchFn(), iteration)
	ran, results, err := planAndRunPool(
		b.ctx,
		fleetConfig,
		productionWavePreflight(b.cfg.ProjectRoot),
		func(depth int) poolPlanFn {
			return poolPlanner{cfg: b.cfg, storage: b.deps.Storage, stderr: b.stderr, signals: b.deps.Signals}.plan(depth)
		},
		run,
		iteration,
	)
	switch {
	case err != nil:
		reason := fmt.Sprintf("fleet: pool %d dispatch failed, falling back to sequential: %v", iteration, err)
		fmt.Fprintf(b.stderr, "[loop] WARN: %s\n", reason)
		b.emitPoolPreflightFailure(iteration, reason, err)
	case ran:
		return forkOutcome{route: routePool, mode: mode, results: results}
	default:
		fmt.Fprintf(b.stderr, "[loop] WARN: fleet: pool %d planned zero lanes (empty backlog), falling back to sequential\n", iteration)
	}
	return forkOutcome{}
}

func (b *loopBatchCoordinator) emitPoolPreflightFailure(iteration int, reason string, err error) {
	var pre *poolPreflightError
	if !errors.As(err, &pre) {
		return
	}
	emitLoopWave(b.deps.Signals, iteration, "loopBatchCoordinator.dispatchPool", loopwave.CodeWaveDispatchFailed, reason,
		map[string]string{"path": "pool", "step": "preflight", "error": pre.err.Error()})
}

func (b *loopBatchCoordinator) waveRequest(iteration int, cfg policy.FleetConfig, launch cycleLaunch) loopwave.DispatchRequest {
	return loopwave.DispatchRequest{
		Config:    cfg,
		Wave:      iteration,
		Preflight: productionWavePreflight(b.cfg.ProjectRoot),
		Plan:      b.wave().PlanFn(cfg.Count),
		Launcher:  b.wave().Launcher(iteration, cfg.Concurrency, b.shadowLease(cfg.Orchestrator, launch.LaunchFn())),
		Routed:    b.wave().RoutedResolver(),
	}
}

func (b *loopBatchCoordinator) repairMinWidth(iteration int, fleetConfig, waveConfig policy.FleetConfig, launch cycleLaunch) forkOutcome {
	repaired := b.wave().RepairMinWidth(b.ctx, fleetConfig, waveConfig, b.waveRequest(iteration, fleetConfig, launch))
	return forkOutcome{route: routeRepair, repaired: repaired, waveConfig: waveConfig}
}

func (b *loopBatchCoordinator) observeWorkSupply(iteration int, fleetConfig, waveConfig policy.FleetConfig, realized int, starvation *fleet.StarvationTracker) {
	observation := fleet.WaveObservation{SizedLanes: waveConfig.Count, RealizedLanes: realized}
	if !starvation.Observe(observation, fleetConfig.StarvationK) {
		return
	}
	item := fleet.BuildStarvationItem(observation, fleetConfig.StarvationK, fleetConfig.StarvationWeight, iteration, time.Now().UTC().Format(time.RFC3339))
	path, err := item.WriteTo(b.cfg.EvolveDir)
	if err != nil {
		fmt.Fprintf(b.stderr, "[loop] WARN: fleet: could not self-file starvation todo: %v\n", err)
		return
	}
	fmt.Fprintf(b.stderr, "[loop] fleet: work-supply starvation after %d waves — self-filed %s\n", fleetConfig.StarvationK, path)
}

func repairedLanes(repaired bool) int {
	if repaired {
		return loopwave.RepairWidth
	}
	return 0
}

func (b *loopBatchCoordinator) fleetHaltDecision(kind string, iteration int, results []fleet.Result) batchDecision {
	exitCode, stopReason, halt := dispatchHaltDecision(results)
	if !halt {
		return batchDecision{flow: batchProceed}
	}
	emitLoopHalt(b.deps.Signals, 0, "loopBatchCoordinator.fleetHaltDecision", CodeLoopFleetLaneHalt,
		fmt.Sprintf("a fleet lane in %s %d exited with the ADR-0072 halt code (rc=%d); the lane's own %s names the failure and the escalation it filed; stopping the batch", kind, iteration, systemFailureHaltExitCode, CodeLoopSystemFailureHalt),
		map[string]string{"kind": kind, "iteration": strconv.Itoa(iteration), "rc": strconv.Itoa(systemFailureHaltExitCode)})
	b.result.StopReason = stopReason
	b.result.emitFatal(b.stdout, b.stderr, b.cfg, 0)
	return batchDecision{flow: batchReturn, exitCode: exitCode}
}

func laneTally(results []fleet.Result) loopwave.LaneTally {
	return loopwave.Tally(results)
}
