package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/storage"
	"github.com/mickeyyaya/evolve-loop/go/internal/auditfixports"
	"github.com/mickeyyaya/evolve-loop/go/internal/bridgechain"
	"github.com/mickeyyaya/evolve-loop/go/internal/checkpoint"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/phasecmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cycleoutcome"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/deliverable"
	"github.com/mickeyyaya/evolve-loop/go/internal/evalgate"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/rootwire"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/guards"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgatereview"
	"github.com/mickeyyaya/evolve-loop/go/internal/kbgraph"
	"github.com/mickeyyaya/evolve-loop/go/internal/landedclaim"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/mintregistry"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phaseconfig"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/phaseregistrar"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/audit"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/build"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/buildplanner"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/debugger"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/intent"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/retro"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/runner"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/scout"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/specrunner"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/swarmrunner"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/tdd"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/triage"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasespec"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/prompts"
	"github.com/mickeyyaya/evolve-loop/go/internal/research"
	"github.com/mickeyyaya/evolve-loop/go/internal/resolvellm"
	"github.com/mickeyyaya/evolve-loop/go/internal/router"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/topngate"
	"github.com/mickeyyaya/evolve-loop/go/internal/triagecap"
)

func runCycle(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "evolve cycle: missing subcommand (try: run | resume | reset | retire | park | timing | models)")
		return 10
	}
	switch args[0] {
	case "run":
		return runCycleRun(args[1:], stdout, stderr)
	case "reset":
		return runCycleReset(args[1:], stdout, stderr)
	case "resume":
		return runCycleResume(args[1:], stdout, stderr)
	case "retire":
		return runCycleRetire(args[1:], stdout, stderr)
	case "park":
		return runCyclePark(args[1:], stdout, stderr)
	case "timing":
		return runCycleTiming(args[1:], stdout, stderr)
	case "models":
		return runCycleModels(args[1:], stdout, stderr)
	case "outputs":
		return runCycleOutputs(args[1:], stdout, stderr)
	case "scope-delta":
		return runCycleScopeDelta(args[1:], stdout, stderr)
	case "reaudit":
		return runCycleReaudit(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "evolve cycle: unknown subcommand %q\n", args[0])
		return 10
	}
}

func rootWarner(verb string, stderr io.Writer) func(string) {
	return func(m string) {
		fmt.Fprintf(stderr, "%s: WARN: %s\n", verb, m)
	}
}

func cycleResetRootWarner(stderr io.Writer) func(string) {
	return rootWarner("evolve cycle reset", stderr)
}

type cycleResetResult struct {
	Cycle     int    `json:"cycle"`
	Phase     string `json:"phase"`
	Archive   string `json:"archive"`
	NextCycle int    `json:"next_cycle"`
	DryRun    bool   `json:"dry_run"`
	Forced    bool   `json:"forced"`
}

func runCycleReset(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve cycle reset", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var (
		projectRoot string
		evolveDir   string
		reason      string
		dryRun      bool
		force       bool
		asJSON      bool
	)
	fs.StringVar(&projectRoot, "project-root", ".", "absolute path to the project root (default cwd)")
	fs.StringVar(&evolveDir, "evolve-dir", "", "path to .evolve/ state directory (default <project-root>/.evolve)")
	fs.StringVar(&reason, "reason", "operator-requested reset", "reason recorded in the seal manifest + ledger")
	fs.BoolVar(&dryRun, "dry-run", false, "print the seal plan without mutating any state")
	fs.BoolVar(&force, "force", false, "seal even when the cycle's run lease is still fresh (override a live, heartbeating owner — last resort)")
	fs.BoolVar(&asJSON, "json", false, "print the result as JSON")
	if err := fs.Parse(args); err != nil {
		return 10
	}
	projectRoot = paths.AbsoluteRoot("--project-root", projectRoot, cycleResetRootWarner(stderr))
	if evolveDir == "" {
		evolveDir = filepath.Join(projectRoot, ".evolve")
	}

	res, err := core.SealCycle(context.Background(), ledger.New(evolveDir), core.SealOptions{
		EvolveDir:   evolveDir,
		ProjectRoot: projectRoot,
		Reason:      reason,
		DryRun:      dryRun,
		Force:       force,
		PidAlive:    pidAlive,
	})
	if err != nil {
		return cycleResetFailure(res, err, stderr)
	}
	if res.ForcedOverLiveOwner {
		fmt.Fprintf(stderr, "evolve cycle reset: WARN --force sealed cycle %d while its lease was still FRESH (pid %d, heartbeat %s ago) — a live owner was overridden.\n",
			res.SealedCycleID, res.LeaseOwnerPID, res.LeaseHeartbeatAge.Round(time.Second))
	}
	if asJSON {
		return printVerbJSON("cycle reset", cycleResetResult{Cycle: res.SealedCycleID, Phase: res.SealedPhase, Archive: res.ArchiveDir,
			NextCycle: res.NextCycle, DryRun: res.DryRun, Forced: res.ForcedOverLiveOwner}, stdout, stderr)
	}
	verb := "sealed"
	if res.DryRun {
		verb = "would seal"
	}
	fmt.Fprintf(stdout, "%s cycle %d (phase=%s) → %s; next cycle %d\n",
		verb, res.SealedCycleID, res.SealedPhase, res.ArchiveDir, res.NextCycle)
	return 0
}

func cycleResetFailure(res core.SealResult, err error, stderr io.Writer) int {
	switch {
	case errors.Is(err, core.ErrNothingToReset):
		fmt.Fprintln(stderr, "evolve cycle reset: no in-progress cycle to seal")
		return 1
	case errors.Is(err, core.ErrCycleOwnedLive):
		fmt.Fprintf(stderr, "evolve cycle reset: cycle %d is owned by a LIVE run (pid %d, lease heartbeat %s ago) — refusing to seal a running loop.\n",
			res.SealedCycleID, res.LeaseOwnerPID, res.LeaseHeartbeatAge.Round(time.Second))
		fmt.Fprintln(stderr, "  • continue it:      evolve loop --resume")
		fmt.Fprintln(stderr, "  • stop it cleanly:  send SIGINT/SIGTERM (Ctrl-C) to that loop — it checkpoints, then `evolve loop --resume`")
		fmt.Fprintln(stderr, "  • override (only if you KNOW the owner is wedged): evolve cycle reset --force")
		fmt.Fprintln(stderr, "  Do NOT `pkill evolve` or `tmux kill-server` — that corrupts the run and sibling sessions.")
		return cliExitRefused
	default:
		fmt.Fprintf(stderr, "evolve cycle reset: %v\n", err)
		return 1
	}
}

var cycleRunAbsoluteRoot = paths.AbsoluteRoot

type cycleRunFlags struct {
	projectRoot, goalHash, goalText, evolveDir, sandboxOff string
	simulate, bypassPolicy                                 bool
	pool                                                   int
}

func parseCycleRunFlags(args []string, stderr io.Writer) (cycleRunFlags, bool) {
	var f cycleRunFlags
	fs := flag.NewFlagSet("evolve cycle run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&f.projectRoot, "project-root", ".", "absolute path to the project root (default cwd)")
	fs.StringVar(&f.goalHash, "goal-hash", "", "8-char SHA256 of the goal (required)")
	fs.StringVar(&f.goalText, "goal", "", "human-readable goal text (threaded to Scout + the routing advisor as Context[\"goal\"]); optional")
	fs.StringVar(&f.evolveDir, "evolve-dir", "", "path to .evolve/ state directory (default <project-root>/.evolve)")
	fs.BoolVar(&f.simulate, "simulate", false, "no-LLM walk: every phase returns PASS without calling out (for parity-audit harness)")
	fs.BoolVar(&f.bypassPolicy, "bypass-policy", false, "use --bypass-policy to bypass policy.json pin enforcement for every phase this run (operator escape hatch)")
	fs.StringVar(&f.sandboxOff, "sandbox-off", "", sandboxOffUsage)
	fs.IntVar(&f.pool, "pool", 0, "pool id that the loop minted for this fleet lane; names the integration record directory")
	args = stripRemovedBudgetFlags(args, func(m string) {
		fmt.Fprintf(stderr, "evolve cycle run: WARN: %s\n", m)
	})
	if err := fs.Parse(args); err != nil {
		return f, false
	}
	if f.goalHash == "" {
		fmt.Fprintln(stderr, "evolve cycle run: --goal-hash is required")
		return f, false
	}
	if f.pool < 0 {
		fmt.Fprintf(stderr, "evolve cycle run: --pool %d is negative\n", f.pool)
		return f, false
	}
	return f, true
}

func (f cycleRunFlags) request(projectRoot string, environ []string) core.CycleRequest {
	return core.CycleRequest{
		ProjectRoot:           projectRoot,
		GoalHash:              f.goalHash,
		Env:                   carriedEnv(environ),
		Context:               cycleContext(f.goalHash, f.goalText),
		DisableWorkspaceGuard: disableWorkspaceGuardForTest,
		BypassPolicy:          f.bypassPolicy,
	}
}

func runCycleRun(args []string, stdout, stderr io.Writer) int {
	f, ok := parseCycleRunFlags(args, stderr)
	if !ok {
		return 10
	}
	projectRoot, evolveDir := f.projectRoot, f.evolveDir
	projectRoot = cycleRunAbsoluteRoot("--project-root", projectRoot, func(m string) {
		fmt.Fprintf(stderr, "evolve cycle run: WARN: %s\n", m)
	})
	if evolveDir == "" {
		evolveDir = filepath.Join(projectRoot, ".evolve")
	}
	if err := fleetLaneEvolveDirOK(projectRoot, evolveDir); err != nil {
		fmt.Fprintf(stderr, "evolve cycle run: %v\n", err)
		return 10
	}

	d := wireCycleRun(f, projectRoot, evolveDir, stderr)
	defer d.closeSignals()
	if rc, refused := refuseDeps(d, "evolve cycle run", stderr); refused {
		return rc
	}
	var lifecycleLedger inboxmover.LedgerAppender = d.Ledger
	orch, signals := d.Orchestrator, d.Signals
	defer checkpoint.BindLane(f.pool)()
	lane := laneResume{projectRoot: projectRoot, evolveDir: evolveDir, scope: fleetLaneScope(), record: checkpoint.RecordLaneResume,
		claim: hostInboxClaimer(lifecycleLedger, signals, laneForbiddenTo(projectRoot, signals.Emit)), protected: laneForbiddenTo(projectRoot, signals.Emit),
		release: laneClaimReleaser(projectRoot, stderr, lifecycleLedger, signals), signals: signals, stderr: stderr}
	result, err := lane.run(context.Background(), orch, f.request(projectRoot, os.Environ()))
	if errors.Is(err, core.ErrAllFamiliesExhausted) {
		return cycleRunQuotaExit(result, projectRoot, evolveDir, fleetLaneFromEnv(), stdout, stderr, lifecycleLedger, signals)
	}
	if errors.Is(err, core.ErrMainRedParked) {
		return cycleRunMainRedExit(result.Cycle, projectRoot, fleetLaneFromEnv(), stdout, stderr, lifecycleLedger, signals)
	}
	if err != nil {
		return cycleRunErrorExit(err, result.Cycle, projectRoot, evolveDir, stderr, lifecycleLedger, signals)
	}
	buf, _ := json.MarshalIndent(result, "", "  ")
	fmt.Fprintln(stdout, string(buf))
	if sf := result.SystemFailure; sf != nil && sf.Halt {
		return haltOnSystemFailure(evolveDir, projectRoot, result.Cycle, cycleWorkspace(projectRoot, result.Cycle), sf, stderr, signals, systemFailureRule)
	}
	if applied, err := closeoutCycleOutcome(result, projectRoot, evolveDir, stderr, lifecycleLedger, signals); err != nil {
		fmt.Fprintf(stderr, "evolve cycle run: WARN: could not apply cycle %d %s to the inbox: %v\n", result.Cycle, applied, err)
	}
	sweepSealedCycleGC(loopConfig{ProjectRoot: projectRoot, EvolveDir: evolveDir}, result.Cycle, stderr)
	return cycleRunExitCode(result)
}

func cycleRunErrorExit(err error, cycle int, projectRoot, evolveDir string, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) int {
	var deferral *core.LaneDeferral
	if errors.As(err, &deferral) {
		if rerr := releaseDeferredLaneClaims(projectRoot, deferral.Cycle, cyclestate.CycleTerminationLaneWorktreeDeferred, stderr, lifecycle, signals); rerr != nil {
			fmt.Fprintf(stderr, "evolve cycle run: WARN: could not release cycle %d claims: %v\n", deferral.Cycle, rerr)
		}
		fmt.Fprintf(stderr, "evolve cycle run: %v\n", err)
		return fleet.ExitDeferred
	}
	warnCycleFailureOutcome(stderr, cycle, applyCycleFailureOutcome(projectRoot, evolveDir, cycle, stderr, lifecycle, signals))
	fmt.Fprintf(stderr, "evolve cycle run: %v\n", err)
	return 1
}

func releaseDeferredLaneClaims(projectRoot string, cycle int, reason string, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) error {
	opts := inboxmover.Options{ProjectRoot: projectRoot, Ledger: lifecycle, Stderr: stderr, Signals: signals}
	_, err := inboxmover.ReleaseCycleProcessingWithReason(opts, cycle, reason)
	return err
}

var protectedMembership = guards.IsProtectedSurface

func closeoutCycleOutcome(result core.CycleResult, projectRoot, evolveDir string, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) (applied string, err error) {
	switch {
	case result.FinalVerdict == cyclestate.VerdictFAIL:
		return "failure outcome", applyResultFailureOutcome(result, projectRoot, evolveDir, stderr, lifecycle, signals)
	case core.IsTriageNoWorkResult(result):
		return "no-work hand-off", applyCycleNoWorkOutcome(projectRoot, result.Cycle, stderr, lifecycle, signals)
	}
	return "", nil
}

func applyCycleNoWorkOutcome(projectRoot string, cycle int, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) error {
	res, err := cycleoutcome.ApplyNoWork(noWorkInputsFor(projectRoot, cycle, stderr).WithLedger(lifecycle).WithSignals(signals))
	if len(res.Routed)+len(res.Retired) > 0 {
		fmt.Fprintf(stderr, "[cycle] planned no-work closeout for cycle %d: routed %v to the console, retired %v (no inbox item)\n", cycle, res.Routed, res.Retired)
	}
	return err
}

func noWorkInputsFor(projectRoot string, cycle int, stderr io.Writer) cycleoutcome.NoWorkInputs {
	return cycleoutcome.NoWorkInputs{
		ProjectRoot: projectRoot,
		Workspace:   cycleWorkspace(projectRoot, cycle),
		Cycle:       cycle,
		Stderr:      stderr,
		LandedCheck: landedclaim.OnMain(gitexec.Default(projectRoot)),
		Protected:   protectedMembership,
	}
}

func applyCycleFailureOutcome(projectRoot, evolveDir string, cycle int, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) error {
	return applyResultFailureOutcome(core.CycleResult{Cycle: cycle}, projectRoot, evolveDir, stderr, lifecycle, signals)
}

func applyResultFailureOutcome(result core.CycleResult, projectRoot, evolveDir string, stderr io.Writer, lifecycle inboxmover.LedgerAppender, signals *signalcenter.Center) error {
	if result.Cycle == 0 {
		return nil
	}
	in := cycleoutcome.FailureInputsFor(projectRoot, evolveDir, cycleWorkspace(projectRoot, result.Cycle), result.Cycle, stderr)
	in.Protected = protectedMembership
	in.Defer, _ = core.DeferOf(result)
	_, err := cycleoutcome.ApplyFailure(in.WithLedger(lifecycle).WithSignals(signals))
	return err
}

func warnCycleFailureOutcome(stderr io.Writer, cycle int, err error) {
	if err != nil {
		fmt.Fprintf(stderr, "evolve cycle run: WARN: could not apply cycle %d failure outcome to the inbox: %v\n", cycle, err)
	}
}

func wireCycleRun(f cycleRunFlags, projectRoot, evolveDir string, stderr io.Writer) orchDeps {
	if f.simulate {
		return wireSimulateOrchestrator(projectRoot, evolveDir, stderr)
	}
	gcOrphanSessions("cycle-start", stderr)
	return wireOrchestratorDepsFn(projectRoot, evolveDir, stderr, routingRun{bypass: f.bypassPolicy, env: filterEvolveEnv(os.Environ()), sandboxOff: f.sandboxOff, pool: f.pool})
}

func filterEvolveEnv(environ []string) map[string]string {
	return cmdutil.FilterEvolveEnv(environ)
}

const (
	roleCycle     = "cycle"
	roleLoop      = "loop"
	roleLoopChain = "loop-chain"
	roleShip      = "ship"
	roleSubagent  = "subagent"
	roleSimulate  = "simulate"
	roleDispatch  = "dispatch"
	roleAgent     = "agent"
	roleSelfheal  = "selfheal"
	roleGuard     = "guard"
)

func agentRunSignals(projectRoot string, console io.Writer) (*signalcenter.Center, func()) {
	return newRoleSignalCenter(roleAgent, projectRoot, filepath.Join(projectRoot, ".evolve"), console)
}

func hostPathValue() string {
	for _, kv := range os.Environ() {
		if value, ok := strings.CutPrefix(kv, "PATH="); ok {
			return value
		}
	}
	return ""
}

func putEvolveBinaryDirOnPath(executable func() (string, error)) {
	exe, err := executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	entries := []string{dir}
	for _, entry := range filepath.SplitList(hostPathValue()) {
		if entry != "" && entry != dir {
			entries = append(entries, entry)
		}
	}
	_ = os.Setenv("PATH", strings.Join(entries, string(os.PathListSeparator)))
}

func agentRunBridge(projectRoot string, signals *signalcenter.Center) core.Bridge {
	putEvolveBinaryDirOnPath(os.Executable)
	catalog, err := phasecmd.LoadCatalog(projectRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agent-run] WARN %v (the seat prompt carries no section contract)\n", err)
	}
	br := bridge.NewDefault(projectRoot, signals)
	br.SetContractResolver(phasecontract.NewCatalogResolver(catalog.Get))
	return br
}

type orchDeps struct {
	Storage          core.Storage
	Ledger           rootLedger
	Orchestrator     *core.Orchestrator
	Signals          *signalcenter.Center
	CloseSignals     func()
	Bridge           *bridge.Adapter
	Runners          map[core.Phase]core.PhaseRunner
	Router           *cliroute.Router
	RoutingErr       error
	CatalogRefresher func(context.Context) error
	Main             mainsource.Main

	TriageReviewers []core.DeliverableReviewer
}

func refuseDeps(d orchDeps, verb string, stderr io.Writer) (int, bool) {
	err := d.refusal()
	if err == nil {
		return 0, false
	}
	fmt.Fprintf(stderr, "%s: %v\n", verb, err)
	return exitRoutingRefused, true
}

func (d orchDeps) refusal() error {
	return d.RoutingErr
}

func (d orchDeps) closeSignals() {
	if d.CloseSignals == nil {
		d.Signals.Flush()
		return
	}
	d.CloseSignals()
}

type rootLedger interface {
	core.Ledger
	inboxmover.LedgerAppender
}

func newRootSignalCenter(projectRoot, evolveDir string, console io.Writer, opts ...signalcenter.Option) *signalcenter.Center {
	signals := signalcenter.New(append([]signalcenter.Option{signalcenter.WithPID(os.Getpid())}, opts...)...)
	signals.Subscribe(listenWhen(cycleStamped, signals.NDJSONSink(func(cycle int) string {
		return filepath.Join(core.RunWorkspacePath(projectRoot, cycle), signalcenter.StreamFileName)
	})))
	projectStream := signals.NDJSONSink(func(int) string {
		return filepath.Join(evolveDir, signalcenter.StreamFileName)
	})
	signals.Subscribe(listenWhen(legacyProjectRecord, projectStream))
	signals.Subscribe(listenWhen(pairProjectRecord, projectStream))
	signals.Subscribe(listenWhen(laneResumed, projectStream))
	signals.Subscribe(listenWhen(shipWindowBroken, projectStream))
	signals.Subscribe(listenWhen(guardDenied, projectStream))
	signals.Subscribe(signalcenter.ConsoleSink(console))
	return signals
}

func listenWhen(keep func(signalcenter.Event) bool, l signalcenter.Listener) signalcenter.Listener {
	return func(e signalcenter.Event) {
		if keep(e) {
			l(e)
		}
	}
}

func cycleStamped(e signalcenter.Event) bool { return e.Cycle != 0 }

func laneResumed(e signalcenter.Event) bool { return e.Code == core.CodeLaneResumed }

func guardDenied(e signalcenter.Event) bool { return e.Code == core.CodeGuardDenied }

func shipWindowBroken(e signalcenter.Event) bool {
	return e.Code == core.CodeShipWindowLeaseBroken || e.Code == ship.CodeShipWindowLeaseBroken
}

var legacyProjectKinds = map[signalcenter.Kind]bool{
	signalcenter.KindPhaseDispatched: true, signalcenter.KindPhaseOutcome: true, signalcenter.KindPhaseAborted: true,
	signalcenter.KindGateRejected: true, signalcenter.KindGateCorrected: true, signalcenter.KindGatePassed: true,
	signalcenter.KindShipLanded: true, signalcenter.KindShipError: true, signalcenter.KindShipWarning: true,
	signalcenter.KindSystemFailure: true, signalcenter.KindQuotaPaused: true, signalcenter.KindBridgeWarning: true,
	signalcenter.KindBridgeTripwire: true, signalcenter.KindPaneLiveness: true, signalcenter.KindLedgerAppended: true,
	signalcenter.KindOutcomeWarning: true, signalcenter.KindFailureDiagWarning: true, signalcenter.KindCarryoverWarning: true,
	signalcenter.KindFailureLearningWarning: true, signalcenter.KindConfigWarning: true, signalcenter.KindObserverWarning: true,
	signalcenter.KindAuditWarning: true, signalcenter.KindInboxWarning: true, signalcenter.KindRunnerWarning: true,
	signalcenter.KindAdvisorWarning: true, signalcenter.KindCycleSealed: true, signalcenter.KindLoopWave: true,
	signalcenter.KindLoopWarning: true, signalcenter.KindLoopHalt: true, signalcenter.KindLoopEscalation: true,
	signalcenter.KindListenerPanicked: true, signalcenter.KindRegistryDrift: true, signalcenter.KindSinkDropped: true,
}

var expectedProjectKinds = signalcenter.ExpectedKinds()

func legacyProjectRecord(e signalcenter.Event) bool {
	return e.Cycle == 0 && legacyProjectKinds[e.Kind]
}

func pairProjectRecord(e signalcenter.Event) bool {
	return expectedProjectKinds[e.Kind] && !legacyProjectRecord(e)
}

var attachRootEventsFn = rootwire.Attach

type rootEventsAttacher func(c *signalcenter.Center, role, evolveDir string, console io.Writer) func()

func newRoleSignalCenterWithAttach(role, projectRoot, evolveDir string, console io.Writer, attach rootEventsAttacher) (*signalcenter.Center, func()) {
	signals := newRootSignalCenter(projectRoot, evolveDir, console)
	if role == roleLoop {
		wireExpectedSignals(signals, evolveDir, console)
	}
	if attach == nil {
		return signals, attachRootEventsFn(signals, role, evolveDir, console)
	}
	return signals, attach(signals, role, evolveDir, console)
}

func newRoleSignalCenter(role, projectRoot, evolveDir string, console io.Writer) (*signalcenter.Center, func()) {
	return newRoleSignalCenterWithAttach(role, projectRoot, evolveDir, console, nil)
}

func wireOrchestratorDeps(projectRoot, evolveDir string, console io.Writer, run routingRun) orchDeps {
	if evolveDir != "" {
		d := evolveDir
		bridge.SetModelCatalogDirFn(func() string { return d })
	}
	signals, closeSignals := newRoleSignalCenter(run.centerRole(), projectRoot, evolveDir, console)
	main, mainErr := mainsource.Resolve(context.Background(), projectRoot)
	if mainErr != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: fmt.Errorf("resolve integration.main_source: %w", mainErr)}
	}
	watchOptimisticAdmission(signals, os.Getenv)
	warnRetiredControls(console, os.Environ())
	st := storage.New(evolveDir)
	ld := ledger.New(evolveDir, ledger.WithSignals(signals))
	stageSite := newStageEvidenceSite(projectRoot, ld, signals)
	br := bridge.NewDefault(projectRoot, signals)
	if err := newBypassAuditor(evolveDir, signals, console).applySandboxOff(br, run.sandboxOff); err != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: err}
	}
	br.SetOnStopReview(stopReviewRecorder(ld))
	prm := cmdutil.NewPromptsLoader(projectRoot)

	registryPath := config.RegistryPath(projectRoot)
	loader := wiredRoutingConfigLoader(signals)
	cfg, _ := loader.Load(registryPath)

	var policyShipFloor []string
	pol, policyErr := policy.Load(filepath.Join(projectRoot, ".evolve", "policy.json"))
	if policyErr != nil {
		fmt.Fprintf(console, "[policy] WARN %v (mandatory merge skipped; the routing table refuses it before any dispatch)\n", policyErr)
		pol = policy.Policy{}
	} else {
		cfg = router.ApplyPolicy(loader, cfg, pol)
		if floor, overridden := pol.FloorPhases(); overridden {
			policyShipFloor = floor
		}
	}
	newLiveReaction(evolveDir, pol.HealingLiveReaction(), console).arm(signals)
	swCfg := swarmrunner.Config{Stage: pol.SwarmConfig().Stage, PortBase: pol.SwarmConfig().PortBase, WorktreeBase: pol.WorktreeBase()}
	gatesCfg := pol.GatesConfig()
	if enforceErr := refuseEnforceAtLocal(main); enforceErr != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: enforceErr}
	}
	shipIntegration, integrationErr := shipIntegrationOf(pol, fleetLaneFromEnv() || len(run.scope) > 0 || run.pool > 0, run.integrationScope(), run.pool, console)
	if integrationErr != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: integrationErr}
	}
	cfg, _ = loader.ApplyPolicyStages(cfg, policyStagesOf(gatesCfg, pol.RecoveryConfig(), pol.RouterConfig(), pol.ParallelEvaluateConfig()))
	wfCfg := pol.WorkflowConfig()

	catalog, builtinCat, userSpecs := loadPhaseCatalog(projectRoot, registryPath, prm, signals.Emit)
	cliRouter, routingErr := wireCLIRouter(routerSite{root: projectRoot, catalog: catalog}, run, console)
	if routingErr != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: routingErr}
	}
	runner.DefaultRouter = cliRouter

	explainUsage := usageEvidenceFn(projectRoot, evolveDir, console)
	walked := bridgechain.New(withUsageEvidence(br, explainUsage, signals),
		bridgechain.DefaultPlanResolver(cliRouter),
		bridgechain.WithBench(cycleBenchOnEscalation),
		bridgechain.WithLog(cycleDiagf))

	var contractVerifier runner.ContractVerifier = deliverable.PlainVerifier{PhaseIO: cfg.PhaseIO}
	verifierOf := func() runner.ContractVerifier { return contractVerifier }
	var hostEffects core.HostEffects
	hostEffectsOf := func() core.HostEffects { return hostEffects }
	forbidden := laneForbiddenTo(projectRoot, signals.Emit)

	runners := map[core.Phase]core.PhaseRunner{
		core.PhaseIntent:       intent.New(intent.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, CompactPrompts: cfg.CompactPrompts, DeltaMode: wfCfg.IntentDelta}),
		core.PhaseScout:        swarmrunner.New(scout.New(scout.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, PhaseIO: cfg.PhaseIO, CompactPrompts: cfg.CompactPrompts}), walked, swarm.ModeReader, swCfg),
		core.PhaseTriage:       triage.New(triage.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, PhaseIO: cfg.PhaseIO, CompactPrompts: cfg.CompactPrompts, LaneForbidden: forbidden}),
		core.PhaseTDD:          tdd.New(tdd.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, CompactPrompts: cfg.CompactPrompts}),
		core.PhaseBuildPlanner: buildplanner.New(buildplanner.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf}).BaseRunner(),
		core.PhaseBuild:        swarmrunner.New(build.New(build.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, PhaseIO: cfg.PhaseIO, CompactPrompts: cfg.CompactPrompts}), walked, swarm.ModeWriter, swCfg),
		core.PhaseAudit:        audit.NewDefaultWithStageCompactSpec(walked, prm, cfg.PhaseIO, cfg.CompactPrompts, documentSpecPtr(cfg), audit.WithContractVerifier(verifierOf), audit.WithHostEffects(hostEffectsOf), audit.WithSignals(func() *signalcenter.Center { return signals })),
		core.PhaseShip:         ship.New(ship.Config{Runner: sysexec.DefaultRunner, PhaseIO: cfg.PhaseIO, ManifestGate: gatesCfg.ManifestGate, RepoContractGate: gatesCfg.RepoContractGate, RepoContract: ship.ReuseScanOnSameTree(nil, signals), Signals: signals, Integration: shipIntegration, HeldAudit: heldAuditPort(projectRoot, console), HeldAuditPlan: heldAuditPlanPort(projectRoot, console), StageEvidence: stageSite.shipOpener(), MainCI: shipMainCIOf(main, projectRoot, console), CredentialSource: ship.HostCredentialSource(os.Stderr), MainSource: main.Source}),
		core.PhaseRetro:        retro.New(retro.Config{Bridge: walked, Prompts: prm, Model: "auto", CompactPrompts: cfg.CompactPrompts, Router: cliRouter, ContractVerifier: verifierOf}),
		core.PhaseDebugger:     debugger.New(debugger.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf, CompactPrompts: cfg.CompactPrompts}),
	}

	br.SetContractResolver(phasecontract.NewCatalogResolver(catalog.Get))
	wireBridgeStages(br, cfg)
	emitRoutingDefects(signals.Emit, "wireOrchestratorDeps", phasespec.ApplyUserRouting(&cfg, userSpecs, builtinCat))
	for _, s := range catalog.UserPhases() {
		if len(phasespec.ValidateUserSpecWithCatalog(s, builtinCat)) > 0 {
			continue
		}
		if _, exists := runners[core.Phase(s.Name)]; !exists {
			runners[core.Phase(s.Name)] = specrunner.New(s, specrunner.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf})
		}
	}
	registerBuiltinSpecRunners(runners, builtinCat, specrunner.Config{Bridge: walked, Prompts: prm, ContractVerifier: verifierOf, HostEffects: hostEffectsOf}, os.Stderr)
	advisor, advErr := wireRouterAdvisor(routerAdvisorWiring{router: cliRouter, root: projectRoot, bridge: walked, prompts: prm, signals: signals})
	if advErr != nil {
		return orchDeps{Signals: signals, CloseSignals: closeSignals, RoutingErr: advErr}
	}
	strategy := router.Select(cfg, advisor)
	opts := []core.Option{
		core.WithRouting(cfg, strategy),
		core.WithCatalog(catalog),
		core.WithPlanner(advisor),
		core.WithFailureAdviser(core.NewFailureAdvisor(walked, append(failureAdvisorOpts(projectRoot, cliRouter, console), core.WithFailureAdvisorSignals(signals))...)),
		core.WithThroughputRecorder(triagecap.Recorder(projectRoot)),
		core.WithCatalogPublisher(catalogPublisher(br, cliRouter)),
		core.WithCLIRouter(cliRouter),
		core.WithRegistrar(registrarMinter{r: phaseregistrar.Registrar{
			Bridge:       walked,
			Prompts:      prm,
			ProfilesDir:  filepath.Join(evolveDir, "profiles"),
			PhasesDir:    filepath.Join(evolveDir, "phases"),
			RegistryPath: mintregistry.Path(projectRoot),
		}}),
	}
	opts = append(opts, phaseObserverOptions(pol.ObserverConfig(), cfg.PhaseRecovery.String(), observerDeps{signals: signals, usage: explainUsage, overrides: run.overrides})...)
	var reviewers []core.DeliverableReviewer
	if floor := composedBuildHandoffFloor(pol.WorkflowConfig(), cfg); len(floor) > 0 {
		reviewers = append(reviewers, floor)
	}
	if cfg.EvalGate != config.StageOff {
		reviewers = append(reviewers, evalGateReviewer(cfg.EvalGate, hostFollowupFiler(ld, signals, forbidden, pol.InboxPriorityConfig().ClassOrder)))
	}
	if cfg.ContractGate != config.StageOff {
		rev := deliverable.NewReviewerWithCatalogStageReportSize(
			cfg.ContractGate, catalog, cfg.PhaseIO,
			parseGateStage(gatesCfg.ReportSizeGate), pol.ReportBudgetConfig().HandoffTokens, deliverable.WithSignals(signals))
		contractVerifier = rev
		reviewers = append(reviewers, rev)
	}
	handoffJudge := wireHandoffJudge(core.NewHandoffReviewer(pol.HandoffConfig(), handoffReviewCheck), judgeDeps{walked: walked, router: cliRouter, vendors: pol.CatalogConfig().AllowedFamilies, signals: signals})
	triageChain := triageReviewers(cfg, handoffJudge, wfCfg.ItemGate)
	reviewers = append(reviewers, triageChain...)
	if len(reviewers) > 0 {
		opts = append(opts, core.WithReviewer(core.ChainReviewers(reviewers...)))
	}
	if cfg.ContractGate != config.StageOff {
		opts = append(opts, core.WithContractVerifier(deliverable.NewVerifierWithCatalogStage(catalog, cfg.PhaseIO)))
	}
	catalogRefresher := makeCatalogRefresher(projectRoot, evolveDir, pol.CatalogConfig().RefreshStage, signals.Emit)
	opts = append(opts, core.WithCatalogRefresher(catalogRefresher), core.WithCatalogRefreshStage(catalogRefreshStage(pol)))

	opts = append(opts, core.WithDirectivesProvider(makeDirectivesProvider(projectRoot)))

	opts = append(opts, core.WithKB(cycleKB(projectRoot, os.Stderr)))

	opts = append(opts, core.WithShipFloor(policyShipFloor), core.WithRetryConfig(pol.RetryConfig()), core.WithStageEvidence(stageSite.coreEvidence()), core.WithFailureCountReader(failureCountReader(projectRoot)), core.WithFailureClassReader(failureClassReader(projectRoot)), core.WithScopePathResolver(scopePathResolver), core.WithContinuationResolver(continuationForScope))
	opts = append(opts, core.WithContinuationShedder(hostContinuationShedder(signals)), core.WithBindingSettler(freshBindingSettler(projectRoot, evolveDir, console, signals)))
	opts = append(opts, core.WithWorkflowConfig(wfCfg), core.WithResumeIdentity(resumeIdentityConfig(pol)))
	opts = append(opts, core.WithChronicleConfig(pol.ChronicleConfig()))
	opts = append(opts, experimentStampOption(projectRoot, evolveDir, pol, policyErr, cliRouter.Resolve)...)
	if fp, err := pol.FailurePolicyConfig(); err == nil {
		opts = append(opts, core.WithFailurePolicy(fp))
	} else {
		fmt.Fprintf(os.Stderr, "[cycle] WARN: malformed failure_policy in policy.json (%v) — using compiled defaults (floor preserved)\n", err)
	}
	opts = append(opts, core.WithWorktreeBase(pol.WorktreeBase()), core.WithMainSource(main))

	opts = append(opts, compositionOptions()...)
	hostEffects = newHostEffects(catalog, ld, signals, forbidden)
	opts = append(opts, core.WithHostEffects(hostEffects), core.WithLaneMenu(laneMenuOf(forbidden, wfCfg.Repair.Fixability)))
	opts = append(opts, core.WithProtectedSurface(protectedMembership))
	opts = append(opts, core.WithRepairFixability(repairFixability(protectedMembership, os.Stderr)), auditFixRung(auditFixSite{root: projectRoot, pol: pol, cfg: cfg, route: auditfixports.RouterRoute(cliRouter.Resolve, projectRoot), agent: runAgentCommand, stderr: os.Stderr}))
	opts = append(opts, core.WithSignalCenter(signals))
	opts = append(opts, core.WithRequestHandoff(requestHandoff(pol, runAgentCommand, signals.Emit, console)))

	return orchDeps{
		Storage:          st,
		Ledger:           ld,
		Orchestrator:     core.NewOrchestrator(st, ld, runners, opts...),
		Signals:          signals,
		CloseSignals:     closeSignals,
		Bridge:           br,
		Runners:          runners,
		Router:           cliRouter,
		CatalogRefresher: catalogRefresher,
		Main:             main,
		TriageReviewers:  triageChain,
	}
}

func triageReviewers(cfg config.RoutingConfig, handoffJudge core.DeliverableReviewer, gate policy.ItemGateConfig) []core.DeliverableReviewer {
	var reviewers []core.DeliverableReviewer
	if cfg.TriageCapGate != config.StageOff {
		reviewers = append(reviewers, triagecap.NewReviewer(cfg.TriageCapGate))
	}
	if cfg.TopNGate != config.StageOff {
		reviewers = append(reviewers, topngate.NewReviewer(cfg.TopNGate))
	}
	return append(reviewers, handoffJudge, itemgatereview.NewReviewer(itemgatereview.Config{SpecStage: gate.SpecStage, SizeStage: gate.SizeStage, MaxFiles: gate.MaxFiles}))
}

func stopReviewRecorder(ld core.Ledger) func(cycle int, phase, action, reason string) {
	return func(cycle int, phase, action, reason string) {
		_ = ld.Append(context.Background(), core.LedgerEntry{
			TS:      time.Now().UTC().Format(time.RFC3339),
			Cycle:   cycle,
			Role:    phase,
			Kind:    "stop_review",
			Action:  action,
			Message: reason,
		})
	}
}

func cycleDiagf(format string, args ...any) { fmt.Fprintf(os.Stderr, format, args...) }

func cycleBenchOnEscalation(e bridgechain.Escalation) {
	bridgechain.BenchOnEscalation(e, time.Now, cycleDiagf)
}

func catalogRefreshStage(pol policy.Policy) func() string {
	return func() string { return pol.CatalogConfig().RefreshStage }
}

func failureCountReader(projectRoot string) func(id string) int {
	return func(id string) int {
		n, _ := inboxmover.ReadFailureCount(inboxmover.Options{ProjectRoot: projectRoot}, id)
		return n
	}
}

func failureClassReader(projectRoot string) func(id string) string {
	return func(id string) string {
		return inboxmover.ReadLastFailureClass(inboxmover.Options{ProjectRoot: projectRoot}, id)
	}
}

func continuationForScope(root string, cycle int, scopeIDs []string) *continuation.Continuation {
	c, err := inboxmover.ResolveContinuationForScope(inboxmover.Options{ProjectRoot: root, Stderr: os.Stderr}, cycle, scopeIDs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[inbox] WARN cycle %d continuation for scope refused: %v\n", cycle, err)
		return nil
	}
	return c
}

func hostContinuationShedder(signals *signalcenter.Center) func(string, int, continuation.Continuation) ([]string, error) {
	return func(root string, cycle int, declined continuation.Continuation) ([]string, error) {
		return inboxmover.ShedDeclinedContinuation(inboxmover.Options{ProjectRoot: root, Stderr: os.Stderr, Signals: signals}, cycle, declined)
	}
}

func newHostEffects(catalog phasespec.Catalog, ld inboxmover.LedgerAppender, signals *signalcenter.Center, forbidden func(string) bool) *deliverable.HostEffects {
	return deliverable.NewHostEffects(catalog, hostInboxClaimer(ld, signals, forbidden), forbidden)
}

func hostInboxClaimer(ld inboxmover.LedgerAppender, signals *signalcenter.Center, forbidden func(string) bool) deliverable.Claimer {
	return func(inboxDir string, cycle int, ids []string) error {
		return inboxmover.ClaimPending(inboxmover.Options{InboxDir: inboxDir, Stderr: os.Stderr, Ledger: ld, Signals: signals, IsProtectedPath: forbidden}, cycle, ids)
	}
}

func hostFollowupFiler(ld inboxmover.LedgerAppender, signals *signalcenter.Center, forbidden func(string) bool, classes []string) evalgate.ConsoleFollowupFiler {
	return func(projectRoot string, raw []byte) error {
		_, err := inboxmover.File(inboxmover.Options{ProjectRoot: projectRoot, Stderr: os.Stderr, Ledger: ld, Signals: signals, IsProtectedPath: forbidden, PriorityClasses: classes, Origin: inboxbatch.OriginCycle}, raw)
		return err
	}
}

func cycleKB(projectRoot string, stderr io.Writer) research.KB {
	cfg := policy.LoadOrDefaults(filepath.Join(projectRoot, ".evolve", "policy.json"), stderr).ResearchConfig()
	roots := kbRootsAbs(projectRoot)
	var graph research.NeighborSource
	if research.RankerStage(cfg.RankerStage) == research.StageShadow {
		g, err := kbgraph.Build(projectRoot)
		if err != nil {
			fmt.Fprintf(stderr, "WARN: kb graph build failed, using the current ranker: %v\n", err)
			return research.NewFileKBWithRecall(roots, cfg.RecallK)
		}
		graph = g
	}
	kb, err := research.NewKB(research.KBConfig{
		Roots:      roots,
		RecallK:    cfg.RecallK,
		Stage:      research.RankerStage(cfg.RankerStage),
		ShadowPath: filepath.Join(projectRoot, ".evolve", "kb-shadow.ndjson"),
		Graph:      graph,
		Warn:       stderr,
	})
	if err != nil {
		fmt.Fprintf(stderr, "WARN: kb ranker stage %q refused, using the current ranker: %v\n", cfg.RankerStage, err)
		return research.NewFileKBWithRecall(roots, cfg.RecallK)
	}
	return kb
}

func kbRootsAbs(projectRoot string) []string {
	raw := research.SearchPathsFromEnv(policy.LoadOrDefaults(filepath.Join(projectRoot, ".evolve", "policy.json"), os.Stderr).PathsConfig())
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if filepath.IsAbs(p) {
			out = append(out, p)
			continue
		}
		out = append(out, filepath.Join(projectRoot, p))
	}
	return out
}

func cycleContext(goalHash, goalText string) map[string]string {
	ctx := map[string]string{
		"commit_message": fmt.Sprintf("evolve-cycle: goal=%s", goalHash),
	}
	if goalText != "" {
		ctx["goal"] = goalText
	}
	return ctx
}

func registerBuiltinSpecRunners(runners map[core.Phase]core.PhaseRunner, builtinCat phasespec.Catalog, base specrunner.Config, warn io.Writer) {
	for _, s := range builtinCat.All() {
		if s.KindOrDefault() != "llm" || s.RoleOrDefault() == phasespec.RoleControl {
			continue
		}
		if _, exists := runners[core.Phase(s.Name)]; exists {
			continue
		}
		if _, err := base.Prompts.Agent(s.AgentName()); err != nil {
			fmt.Fprintf(warn, "[phases] WARN selectable spec phase %q (kind:llm) has no runner and no persona %s.md — not dispatchable until a persona is added\n", s.Name, s.AgentName())
			continue
		}
		runners[core.Phase(s.Name)] = specrunner.New(s, base)
	}
}

type registrarMinter struct{ r phaseregistrar.Registrar }

func (m registrarMinter) Register(cfg phaseconfig.PhaseConfig) (phasespec.PhaseSpec, core.PhaseRunner, error) {
	res, err := m.r.Register(cfg)
	if err != nil {
		return phasespec.PhaseSpec{}, nil, err
	}
	return res.Spec, res.Runner, nil
}

func evalGateReviewer(stage config.Stage, file evalgate.ConsoleFollowupFiler) core.DeliverableReviewer {
	return evalgate.NewReviewer(stage, evalgate.WithConsoleFollowupFiler(file), evalgate.WithScopePathResolver(scopePathResolver))
}

func scopePathResolver(projectRoot, taskID string) string {
	st := inboxmover.ResolveDispatchState(inboxmover.Options{ProjectRoot: projectRoot}, taskID)
	if st.State != inboxmover.StatePending && st.State != inboxmover.StateProcessing {
		return ""
	}
	return st.Path
}

func failureAdvisorOpts(projectRoot string, r *cliroute.Router, console io.Writer) []core.FailureAdvisorOption {
	cli := failureAdvisorCLI(projectRoot, r, console)
	if cli == "" {
		return nil
	}
	return []core.FailureAdvisorOption{core.WithFailureAdvisorCLI(cli)}
}

func failureAdvisorCLI(projectRoot string, r *cliroute.Router, console io.Writer) string {
	const agent = "failure-advisor"
	res, err := r.ResolveRole(agent, resolvellm.Options{ProjectRoot: projectRoot, GitRoot: projectRoot})
	if err != nil {
		fmt.Fprintf(console, "[cycle] WARN failure advisor has no route (agent %s), so it keeps the compiled default: %v\n", agent, err)
		return ""
	}
	return res.CLI
}

func loadPhaseCatalog(projectRoot, registryPath string, prm *prompts.Loader, emit signalcenter.Listener) (phasespec.Catalog, phasespec.Catalog, []phasespec.PhaseSpec) {
	builtinCat, builtinErr := phasespec.Load(registryPath)
	if builtinErr != nil {
		emit(phasespec.RoutingDefectEvent("loadPhaseCatalog", fmt.Sprintf("builtin registry load failed (%v); builtin spec-runners not registered", builtinErr)))
	}
	userSpecs, discWarns := discoverUserSpecsClamped(projectRoot, prm)
	catalog, mergeWarns := builtinCat.Merge(userSpecs)
	emitRoutingDefects(emit, "loadPhaseCatalog", append(discWarns, mergeWarns...))
	return catalog, builtinCat, userSpecs
}

func emitRoutingDefects(emit signalcenter.Listener, origin string, warnings []string) {
	for _, w := range warnings {
		emit(phasespec.RoutingDefectEvent(origin, w))
	}
}

func documentSpecPtr(cfg config.RoutingConfig) *config.DeliverableKindSpec {
	spec, ok := cfg.DocumentSpec()
	if !ok {
		return nil
	}
	return &spec
}

func laneMenuOf(forbidden func(string) bool, companions policy.FixabilityConfig) core.LaneMenuFn {
	return func(inboxRoot string, items []inboxbatch.Item) []inboxbatch.Item {
		return inboxmover.PartitionLaneMenu(inboxmover.Options{InboxDir: inboxRoot, Stderr: io.Discard, Companions: companions}, items, forbidden).Ready
	}
}

func init() {
	registerVerb(subcommand{Name: "cycle", Summary: "Run one full cycle", Group: "run", Run: withSubverb("health", cycleHealthHelp, runCycleHealth, runCycle)})
}
