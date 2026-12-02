package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/loopwave"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	driverFinishLimit = 60 * time.Second
	driverTickEvery   = 5 * time.Second
	driverFetchLimit  = 30 * time.Second
	heldBaseRefspec   = "+refs/heads/main:" + integration.PrivateMainRef
	stepHeldBase      = "base"
)

type forkRoute uint8

const (
	routeNone forkRoute = iota
	routePool
	routeWave
	routeRepair
	routeHeld
)

type forkOutcome struct {
	route      forkRoute
	mode       string
	results    []fleet.Result
	repaired   bool
	waveConfig policy.FleetConfig
	pace       time.Duration
}

type driverRun struct {
	b   *loopBatchCoordinator
	run *integration.Run
}

func (b *loopBatchCoordinator) driverLimit() time.Duration {
	if b.driverFinishLimit > 0 {
		return b.driverFinishLimit
	}
	return driverFinishLimit
}

func (b *loopBatchCoordinator) driverTickEvery() time.Duration {
	if b.driverTick > 0 {
		return b.driverTick
	}
	return driverTickEvery
}

func (r *driverRun) finish() {
	if r == nil || r.run == nil {
		return
	}
	if r.b.ctx.Err() != nil {
		fmt.Fprintf(r.b.stderr, "[loop] finishing the integration wave record (up to %s); a second interrupt is ignored until it ends\n", r.b.driverLimit())
	}
	if err := r.run.Finish(r.b.driverLimit()); err != nil {
		fmt.Fprintf(r.b.stderr, "[loop] WARN: integration: the wave record did not end cleanly: %v\n", err)
	}
}

func (b *loopBatchCoordinator) launchDriver(pool int) (run *driverRun, enforceRefused bool) {
	if pool < 1 {
		return nil, false
	}
	build := b.newDriver
	if build == nil {
		build = b.productionDriver
	}
	d, err := build(pool)
	if err != nil {
		fmt.Fprintf(b.stderr, "[loop] WARN: integration: the driver of pool %d did not start: %v\n", pool, err)
		return nil, false
	}
	if err := d.Check(); err != nil {
		_ = d.Tick(b.ctx)
		var refusal *integration.RolloutError
		return nil, errors.As(err, &refusal) || errors.Is(err, integration.ErrEnforceAtLocal)
	}
	return &driverRun{b: b, run: d.Start(b.ctx, b.driverTickEvery())}, false
}

func (b *loopBatchCoordinator) productionDriver(pool int) (*integration.Driver, error) {
	if b.cfg.Epoch == nil {
		return nil, fmt.Errorf("the loop holds no integration epoch")
	}
	holder, err := b.cfg.Epoch.Claim()
	if err != nil {
		return nil, err
	}
	root := b.cfg.ProjectRoot
	repo := integration.Repo{Dir: root, Git: integration.SysGit()}
	main, err := repo.ResolveMain(b.ctx)
	if err != nil {
		return nil, fmt.Errorf("resolve the source of main: %w", err)
	}
	chain := b.chainOf(root)
	base, startup := heldBase(b.ctx, repo, main)
	actor := integration.ShadowActor{
		Composer: integration.ShadowComposer(repo),
		Records:  func() integration.RecordSet { return integration.ListRecords(root) },
		Refresh:  func(ctx context.Context) error { return refreshHeldBase(ctx, repo, main) },
		Publish:  b.deps.Signals,
	}
	return &integration.Driver{
		Pool:       pool,
		Holder:     holder,
		ShadowBase: base,
		Startup:    startup,
		Stage:      b.integrationStage,
		Source:     main.Source,
		Actors:     integration.StageActors(actor, b.enforceActorOf(repo, main, pool)),
		Epoch:      b.cfg.Epoch,
		Clean:      func() integration.Readiness { return b.readinessOf(root, chain) },
		Store:      integration.SealedWaveStore{Inner: integration.FileWaveStore{Root: root}, Root: root, Chain: chain, Ctx: b.ctx},
		Records:    func() integration.RecordSet { return integration.ListRecords(root) },
		Flush:      integration.DefaultFlushPolicy(),
		Last:       b.highestCycle,
		Publish:    b.deps.Signals,
	}, nil
}

func (b *loopBatchCoordinator) readinessOf(root string, chain integration.ChainPort) integration.Readiness {
	if b.newReadiness != nil {
		return b.newReadiness(root, chain)
	}
	return readinessOf(b.ctx, readinessInput{root: root, chain: chain, version: deciderVersionOf(root)})
}

func (b *loopBatchCoordinator) chainOf(root string) integration.ChainPort {
	if b.newChain != nil {
		return b.newChain(root)
	}
	return ledgerChain{root: root, signals: b.deps.Signals}
}

func (b *loopBatchCoordinator) enforceActorOf(repo integration.Repo, main mainsource.Main, pool int) integration.Actor {
	if b.newEnforceActor != nil {
		return b.newEnforceActor(repo, pool)
	}
	return b.productionEnforceActor(repo, main, pool)
}

func (b *loopBatchCoordinator) productionEnforceActor(repo integration.Repo, main mainsource.Main, pool int) integration.Actor {
	envOf := b.integrationEnvOf
	if envOf == nil {
		envOf = productionIntegrationEnv
	}
	env := envOf(b.cfg.ProjectRoot, b.clock())
	ports := env.ports()
	composer := integration.Composer{
		Repo:  ports.Repo,
		Gate:  env.consoleProcs(b.cfg.ProjectRoot, b.stderr).gate(l2Gate(l2Checkout(ports.Repo, b.cfg.EvolveDir), env.Run)),
		Regen: env.regenPort(ports.Repo, b.cfg.ProjectRoot, b.stderr),
	}
	inboxOpts := inboxmover.Options{ProjectRoot: b.cfg.ProjectRoot, Stderr: b.stderr, Now: b.clock, Signals: b.deps.Signals}
	return integration.EnforceActor{
		Repo:    repo,
		Merger:  env.enforceMerger(b.cfg.ProjectRoot, b.stderr),
		Batcher: integration.LaneBatcher{Repo: ports.Repo, Main: main, Composer: composer, Wave: "p" + strconv.Itoa(pool)},
		Plane:   integration.PlaneOf(repo, main),
		Requeue: inboxmover.Requeuer{Options: inboxOpts},
		Briefs:  integration.FileBriefStore{Dir: integration.WaveDir(b.cfg.ProjectRoot, strconv.Itoa(pool))},
		Promote: inboxmover.Promoter{Options: inboxOpts},
		Publish: b.deps.Signals,
	}
}

func (b *loopBatchCoordinator) integrationStage() (string, error) {
	return policy.LoadOrDefaults(filepath.Join(b.cfg.EvolveDir, "policy.json"), io.Discard).FleetIntegrationStage()
}

func (b *loopBatchCoordinator) highestCycle(ctx context.Context) (int, error) {
	s, err := b.deps.Storage.ReadState(ctx)
	if err != nil {
		return 0, err
	}
	return s.HighestCycleNumber(), nil
}

func refreshHeldBase(ctx context.Context, repo integration.Repo, main mainsource.Main) error {
	ctx, cancel := context.WithTimeout(ctx, driverFetchLimit)
	defer cancel()
	if main.Source == policy.MainSourceLocal {
		if _, err := repo.Git(ctx, repo.Dir, "", "update-ref", "--end-of-options", integration.PrivateMainRef, main.Ref); err != nil {
			return fmt.Errorf("copy main to the held base: %w", err)
		}
		return nil
	}
	if _, err := repo.Git(ctx, repo.Dir, "", "fetch", "--quiet", "--no-tags", "--refmap=", "origin", heldBaseRefspec); err != nil {
		return fmt.Errorf("fetch the held base: %w", err)
	}
	return nil
}

func heldBase(ctx context.Context, repo integration.Repo, main mainsource.Main) (string, []integration.DriverFailure) {
	var failures []integration.DriverFailure
	if err := refreshHeldBase(ctx, repo, main); err != nil {
		failures = append(failures, integration.DriverFailure{Step: stepHeldBase, Error: err.Error(), At: time.Now()})
	}
	refs := []string{integration.PrivateMainRef}
	if main.Source != policy.MainSourceLocal {
		refs = append(refs, "refs/remotes/origin/main")
	}
	for _, ref := range refs {
		out, err := repo.Git(ctx, repo.Dir, "", "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
		if err == nil {
			return strings.TrimSpace(out), failures
		}
	}
	return "", failures
}

func (b *loopBatchCoordinator) dispatchFleetIteration(
	iteration int,
	fleetConfig policy.FleetConfig,
	waveBinary string,
	starvation *fleet.StarvationTracker,
) batchDecision {
	if decision, halt := b.diskSpaceHalt(iteration); halt {
		return decision
	}
	b.takeSupply(iteration, fleetConfig)
	out := b.runFork(iteration, fleetConfig, waveBinary)
	return b.settleFork(iteration, fleetConfig, starvation, out)
}

func (b *loopBatchCoordinator) waveStoreOf() integration.WaveStore {
	if b.waveStore != nil {
		return b.waveStore
	}
	return integration.FileWaveStore{Root: b.cfg.ProjectRoot}
}

func (b *loopBatchCoordinator) waitFirstEnforcePool(fc policy.FleetConfig) bool {
	if !loopwave.ShouldRunPlan(fc) {
		return true
	}
	if stage, err := b.integrationStage(); err != nil || stage != policy.FleetIntegrationEnforce {
		return true
	}
	noted := false
	for {
		by, held, err := integration.HeldBy(b.waveStoreOf(), 0)
		if err != nil {
			fmt.Fprintf(b.stderr, "[loop] WARN: integration: the pool hold could not read the first enforce pool: %v\n", err)
			return false
		}
		if !held {
			return true
		}
		if !noted {
			fmt.Fprintf(b.stderr, "[loop] integration: holding pool start until the first enforce pool %d ends; to release the hold, stop the loop and end or repair the wave record of pool %d\n", by, by)
			noted = true
		}
		if !b.waitHoldTick() {
			return false
		}
	}
}

func (b *loopBatchCoordinator) stageIsEnforce() bool {
	stage, err := b.integrationStage()
	return err == nil && stage == policy.FleetIntegrationEnforce
}

func (b *loopBatchCoordinator) waitHoldTick() bool {
	if b.holdTicks != nil {
		select {
		case <-b.ctx.Done():
			return false
		case <-b.holdTicks:
			return true
		}
	}
	timer := time.NewTimer(b.driverTickEvery())
	defer timer.Stop()
	select {
	case <-b.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (b *loopBatchCoordinator) runFork(iteration int, fleetConfig policy.FleetConfig, waveBinary string) forkOutcome {
	if !b.waitFirstEnforcePool(fleetConfig) {
		return forkOutcome{}
	}
	pool := b.mintPoolID(fleetConfig)
	run, refused := b.launchDriver(pool)
	defer run.finish()
	if refused {
		fmt.Fprintf(b.stderr, "[loop] WARN: integration: enforce is refused, so pool %d starts no lane; to release the hold, set fleet.integration.stage to shadow in .evolve/policy.json\n", pool)
		for b.stageIsEnforce() && b.waitHoldTick() {
		}
		return forkOutcome{route: routeHeld}
	}
	launch := b.cycleLaunch(waveBinary, pool)
	if loopwave.ShouldRunPool(fleetConfig) {
		if out := b.dispatchPool(iteration, fleetConfig, launch); out.route == routePool {
			return out
		}
	}
	if !shouldRunWave(fleetConfig) {
		warnSelectorIgnored(b.cfg, b.stderr)
		return forkOutcome{}
	}
	waveConfig, pace := budgetAwareWaveConfig(b.ctx, fleetConfig, b.cfg.ProjectRoot, b.cfg.EvolveDir, b.deps.Storage, b.stderr)
	recordWaveSized(b.deps.Signals, iteration, fleetConfig.Count, waveConfig.Count)
	out, err := b.wave().Dispatch(b.ctx, b.waveRequest(iteration, waveConfig, launch))
	switch {
	case err != nil:
		return forkOutcome{}
	case out.Ran:
		return forkOutcome{route: routeWave, results: out.Results, waveConfig: waveConfig, pace: pace}
	default:
		return b.repairMinWidth(iteration, fleetConfig, waveConfig, launch)
	}
}

func (b *loopBatchCoordinator) settleFork(iteration int, fleetConfig policy.FleetConfig, starvation *fleet.StarvationTracker, out forkOutcome) batchDecision {
	switch out.route {
	case routePool:
		return b.settlePool(iteration, fleetConfig, out)
	case routeWave:
		return b.settleWave(iteration, fleetConfig, starvation, out)
	case routeRepair:
		b.observeWorkSupply(iteration, fleetConfig, out.waveConfig, repairedLanes(out.repaired), starvation)
		if out.repaired {
			return batchDecision{flow: batchNextIteration}
		}
	case routeHeld:
		return batchDecision{flow: batchNextIteration}
	}
	return batchDecision{flow: batchProceed}
}

func (b *loopBatchCoordinator) settlePool(iteration int, fleetConfig policy.FleetConfig, out forkOutcome) batchDecision {
	t := laneTally(out.results)
	fmt.Fprintf(b.stderr, "[loop] pool %d: %d/%d lanes ok%s (%s, target=%d)\n",
		iteration, t.OK, t.Total(), t.DeferredSuffix(), out.mode, fleetConfig.Count)
	if decision := b.fleetHaltDecision("pool", iteration, out.results); decision.flow == batchReturn {
		return decision
	}
	applyEscalationBoundary(b.cfg.EvolveDir, iteration, b.stderr, b.deps.Signals)
	return batchDecision{flow: batchNextIteration}
}

func (b *loopBatchCoordinator) settleWave(iteration int, fleetConfig policy.FleetConfig, starvation *fleet.StarvationTracker, out forkOutcome) batchDecision {
	summary, fields := loopwave.WaveSummary(iteration, laneTally(out.results))
	fmt.Fprintf(b.stderr, "[loop] %s\n", summary)
	emitLoopWave(b.deps.Signals, iteration, "loopBatchCoordinator.settleWave", "", summary, fields)
	if decision := b.fleetHaltDecision("wave", iteration, out.results); decision.flow == batchReturn {
		return decision
	}
	b.observeWorkSupply(iteration, fleetConfig, out.waveConfig, len(out.results), starvation)
	applyEscalationBoundary(b.cfg.EvolveDir, iteration, b.stderr, b.deps.Signals)
	paceBeforeNextWave(b.ctx, out.pace, b.stderr)
	return batchDecision{flow: batchNextIteration}
}
