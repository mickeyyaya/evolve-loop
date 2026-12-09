package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/storage"
	"github.com/mickeyyaya/evolve-loop/go/internal/budgethistory"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/checkpoint"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cycleclassify"
	"github.com/mickeyyaya/evolve-loop/go/internal/cycleoutcome"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/loopwave"
	"github.com/mickeyyaya/evolve-loop/go/internal/plane"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

var validStrategies = map[string]struct{}{
	"balanced":     {},
	"innovate":     {},
	"harden":       {},
	"repair":       {},
	"ultrathink":   {},
	"autoresearch": {},
}

type loopConfig struct {
	ProjectRoot          string                   `json:"project_root"`
	EvolveDir            string                   `json:"evolve_dir"`
	GoalHash             string                   `json:"goal_hash"`
	GoalText             string                   `json:"goal_text,omitempty"`
	GoalSource           string                   `json:"goal_source,omitempty"`
	Strategy             string                   `json:"strategy"`
	MaxCycles            int                      `json:"max_cycles"`
	MaxCyclesExplicit    bool                     `json:"max_cycles_explicit,omitempty"`
	Resume               bool                     `json:"resume,omitempty"`
	AutoResume           bool                     `json:"auto_resume,omitempty"`
	Reset                bool                     `json:"reset,omitempty"`
	Fingerprint          string                   `json:"fingerprint,omitempty"`
	ConsensusAudit       bool                     `json:"consensus_audit,omitempty"`
	DryRun               bool                     `json:"dry_run,omitempty"`
	ForceFresh           bool                     `json:"force_fresh,omitempty"`
	SkipPreflight        bool                     `json:"skip_preflight,omitempty"`
	SkipPreflightBoot    bool                     `json:"skip_preflight_boot,omitempty"`
	BypassPolicy         bool                     `json:"bypass_policy,omitempty"`
	AcceptIdentityChange bool                     `json:"accept_identity_change,omitempty"`
	SandboxOff           string                   `json:"sandbox_off,omitempty"`
	ChainMode            bool                     `json:"chain_mode,omitempty"`
	PerAgentCLI          map[string]string        `json:"per_agent_cli,omitempty"`
	PerAgentModel        map[string]string        `json:"per_agent_model,omitempty"`
	PreflightOnly        bool                     `json:"preflight_only,omitempty"`
	Detach               bool                     `json:"detach,omitempty"`
	Relaunch             bool                     `json:"relaunch,omitempty"`
	LogPath              string                   `json:"log_path,omitempty"`
	LogRunID             string                   `json:"log_run_id,omitempty"`
	Only                 []string                 `json:"only,omitempty"`
	Exclude              []string                 `json:"exclude,omitempty"`
	Focus                []string                 `json:"focus,omitempty"`
	DetachArgv           []string                 `json:"-"`
	JSON                 bool                     `json:"-"`
	ResumeWaves          int                      `json:"-"`
	HandedOff            bool                     `json:"-"`
	Epoch                *integration.EpochHolder `json:"-"`
	announce             loopAnnouncer
	retire               func()
	resumePoint          *core.ResumePoint
}

func emitSignalStop(stdout, stderr io.Writer, lr *loopResult, cycle int) {
	signalStop(stdout, stderr, lr, fmt.Sprintf("at cycle %d — checkpointed", cycle))
}

func signalStop(stdout, stderr io.Writer, lr *loopResult, where string) {
	fmt.Fprintf(stderr, "[loop] received interrupt (SIGINT/SIGTERM) %s; resume with: evolve loop --resume\n", where)
	lr.StopReason = "signal"
	lr.emit(stdout)
}

func runLoop(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if statusArgs, ok := loopStatusArgs(args); ok {
		return runLoopStatus(statusArgs, stdout, stderr)
	}
	cfg, rc := parseLoopArgs(args, stderr)
	if rc != 0 {
		return rc
	}
	return loopLaunchFn(cfg, stdin, stdout, stderr)
}

var loopLaunchFn = launchParsedLoop

func launchParsedLoop(cfg loopConfig, stdin io.Reader, stdout, stderr io.Writer) int {
	if cfg.PreflightOnly || cfg.Detach {
		return runLoopFrontDoor(cfg, stdout, stderr)
	}
	cfg.ResumeWaves, cfg.HandedOff = takeReexecHandoff(cfg.EvolveDir, stderr)
	if rc := refuseUnusableLaunch(cfg, stderr); rc != 0 {
		return rc
	}
	recordLaunchGoal(cfg, stderr)
	chainCfg := loadChainConfig(cfg.EvolveDir)
	cfg.ChainMode = cfg.ChainMode || chainCfg.Enabled

	if cfg.ChainMode && cfg.Resume {
		fmt.Fprintln(stderr, "[chain] --resume runs a single batch; chaining is not applied to a resumed cycle — relaunch with --until-inbox-empty once it completes")
	}
	if cfg.ChainMode && !cfg.DryRun && !cfg.Resume {
		return runLoopChain(cfg, chainCfg, stdin, stdout, stderr)
	}
	return runLoopBatch(cfg, stdin, stdout, stderr)
}

func runLoopFrontDoor(cfg loopConfig, stdout, stderr io.Writer) int {
	if rc := refuseUnusableLaunch(cfg, stderr); rc != 0 {
		return rc
	}
	if cfg.PreflightOnly {
		return runLoopPreflightOnly(cfg, stdout, stderr)
	}
	return runLoopDetached(cfg, stdout, stderr)
}

func loopDryRunPlan(cfg loopConfig, stderr io.Writer) loopwave.WavePlan {
	fc := loadFleetConfig(cfg.EvolveDir, stderr, nil)
	routing := loopwave.LoadRouting(cfg.EvolveDir, stderr)
	engine := newWaveEngine(cfg, storage.New(cfg.EvolveDir), stderr, nilSignals)
	return engine.Preview(context.Background(), fc, routing, nil, budgethistory.Throughput{}, time.Now())
}

func printLoopDryRun(cfg loopConfig, stdout, stderr io.Writer) int {
	buf, _ := json.MarshalIndent(map[string]any{
		"dry_run":   true,
		"config":    cfg,
		"wave_plan": loopDryRunPlan(cfg, stderr),
	}, "", "  ")
	fmt.Fprintln(stdout, string(buf))
	return 0
}

func (cfg loopConfig) bindLogRun() func() {
	return runlease.BindLogRun(filepath.Join(cfg.ProjectRoot, ".evolve", "runs"), cfg.LogRunID)
}

func runLoopBatch(cfg loopConfig, _ io.Reader, stdout, stderr io.Writer) (exit int) {
	maybePrintSetupNudge(stderr, cfg.EvolveDir)

	if pi, perr := plane.Classify(cfg.ProjectRoot); perr == nil {
		fmt.Fprintln(stderr, plane.BootLine(pi))
	} else {
		fmt.Fprintf(stderr, "[loop] WARN: plane classification failed (%v) — the ADR-0080 primary-checkout tripwire is dark this run\n", perr)
	}

	if cfg.DryRun {
		return printLoopDryRun(cfg, stdout, stderr)
	}

	runtime := startLoopBatchRuntime()
	defer runtime.close()
	ctx := runtime.ctx
	defer cfg.bindLogRun()()
	gcOrphanSessions("startup", stderr)

	deps := wireOrchestratorDepsFn(cfg.ProjectRoot, cfg.EvolveDir, stderr, resumeRoutingRun(cfg, preloadResumePoint(ctx, &cfg, stderr)))
	defer deps.closeSignals()
	if rc, refused := refuseDeps(deps, "evolve loop", stderr); refused {
		return rc
	}
	cfg = cfg.retiring(deps.closeSignals)
	finish := cfg.announcer()(deps.Signals, stderr)
	defer finish(&exit)
	var orch loopCycleRunner = deps.Orchestrator
	if loopOrchOverride != nil {
		orch = loopOrchOverride
	}
	wc := loadWorkflowConfig(cfg.EvolveDir)
	cycleclassify.SetHangClassifier(loadClassifyConfig(cfg.EvolveDir).HangClassifier)

	maintainBatchState(cfg, wc.AutoPrune, stderr)

	cycleEnv := carriedEnv(os.Environ())
	cycleCtx := buildCycleContext(cfg)

	lr := loopResult{StopReason: "max_cycles", classifyRoot: cfg.ProjectRoot}
	if last, lerr := readLastCycleNumber(ctx, deps.Storage); lerr == nil {
		lr.batchFirstCycle = last + 1
	}

	if cfg.Resume {
		return runResumeBatch(ctx, cfg, orch, deps.Ledger, deps.Signals, cycleEnv, cycleCtx, &lr, stdout, stderr)
	}

	exitCode, halt := prepareFreshBatch(ctx, cfg, deps, &lr, stdout, stderr)
	if halt {
		return exitCode
	}

	return (&loopBatchCoordinator{
		ctx:          ctx,
		cfg:          cfg,
		deps:         deps,
		orch:         orch,
		cycleEnv:     cycleEnv,
		cycleContext: cycleCtx,
		result:       &lr,
		workflow:     wc,
		stdout:       stdout,
		stderr:       stderr,
		now:          loopClock,
	}).run()
}

func preloadResumePoint(ctx context.Context, cfg *loopConfig, stderr io.Writer) *core.ResumePoint {
	if !cfg.Resume {
		return nil
	}
	rp, err := core.LoadResumeState(ctx, cfg.ProjectRoot, cfg.EvolveDir, core.ResumeOptions{Log: stderr})
	if err != nil {
		return nil
	}
	cfg.resumePoint = rp
	return rp
}

func resumeRoutingRun(cfg loopConfig, rp *core.ResumePoint) routingRun {
	run := routingRun{bypass: cfg.BypassPolicy, env: carriedEnv(os.Environ()), role: roleLoop, overrides: cfg.agentOverrides(), sandboxOff: cfg.SandboxOff}
	if rp != nil {
		run.pool = rp.PoolID
		run.scope = rp.Scope
	}
	return run
}

func isTaskLevelFailure(c cycleclassify.Classification) bool {
	return cycleoutcome.IsTaskLevelFailure(c)
}

func readCarryoverCount(statePath string) (count int, ok bool) {
	b, err := os.ReadFile(statePath)
	if err != nil {
		return 0, false
	}
	var s struct {
		CarryoverTodos []json.RawMessage `json:"carryoverTodos"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return 0, false
	}
	return len(s.CarryoverTodos), true
}

func finalizeCompletedCycle(cfg loopConfig, stderr io.Writer) {
	cleared, err := core.ClearCompletedCycleMarker(cfg.EvolveDir, core.FinalizeOptions{Now: time.Now, PidAlive: pidAlive})
	if err != nil {
		fmt.Fprintf(stderr, "[loop] finalize: %v\n", err)
		return
	}
	if cleared {
		fmt.Fprintf(stderr, "[loop] cleared completed cycle-state.json marker (clean exit) — no `evolve cycle reset` needed before the next launch\n")
	}
}

func init() {
	registerVerb(subcommand{Name: "loop", Summary: "Drive the dispatcher loop", Group: "run", Run: withSubverb("stop", loopStopHelp, runLoopStop, runLoop)})
}
