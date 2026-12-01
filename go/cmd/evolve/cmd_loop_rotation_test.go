package main

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/test/fixtures"
)

const (
	policyOff     = `{"fleet":{"orchestrator":{"stage":"enforce"}}}`
	policyShadow  = `{"fleet":{"orchestrator":{"stage":"enforce","continuous":{"stage":"shadow"}},"integration":{"stage":"enforce"}}}`
	policyShadowT = `{"fleet":{"orchestrator":{"stage":"enforce","continuous":{"stage":"shadow"}}}}`
)

func rotationFleet() policy.FleetConfig {
	oc := enforceOrchestrator
	oc.WindowStart, oc.WindowMin, oc.RunMaxLanes = 2, 1, 3
	return policy.FleetConfig{Count: 2, Concurrency: 2, PlanSource: "triage", Scheduling: "pool", Orchestrator: oc}
}

var rotationBacklog = []fleet.Todo{{ID: "first"}, {ID: "second"}, {ID: "third"}}

func quietLane(context.Context, fleet.CycleSpec) (int, error) { return 0, nil }

func runRotationPool(t *testing.T, b *loopBatchCoordinator, ctx context.Context, launch fleet.LaunchFn) {
	t.Helper()
	b.orchestratedRun(rotationFleet(), launch, 2)(ctx, rotationBacklog, noResupply)
}

func rotationEvents(t *testing.T, b *loopBatchCoordinator, evolveDir string) []map[string]string {
	t.Helper()
	var out []map[string]string
	for _, e := range supplyEvents(t, b, evolveDir, orchestrator.CodeRotation) {
		out = append(out, e.Fields)
	}
	return out
}

func writePolicy(t *testing.T, evolveDir, body string) {
	t.Helper()
	writeE2File(t, filepath.Join(evolveDir, "policy.json"), body)
}

func TestOrchestratedRun_TheRotationRecordNamesTheMintedPoolAndTheFirstEnforcePool(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyShadow)
	b.waveStore = &memWaves{recs: map[int]integration.WaveRecord{11: {Pool: 11, Stage: policy.FleetIntegrationEnforce}}}

	runRotationPool(t, b, withPoolID(context.Background(), 11), quietLane)

	got := rotationEvents(t, b, evolveDir)
	if len(got) != 1 {
		t.Fatalf("rotation records = %v, want 1", got)
	}
	if got[0]["pool"] != "11" || got[0]["rule"] != "first_enforce_pool" || got[0]["first_enforce_pool"] != "true" || got[0]["integration"] != "enforce" || got[0]["applied"] != "false" {
		t.Fatalf("record = %v, want pool 11 as the first enforce pool at integration enforce", got[0])
	}
}

func TestOrchestratedRun_APoolThatIsNotTheFirstEnforcePoolRotatesInTheRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyShadow)
	b.waveStore = &memWaves{recs: map[int]integration.WaveRecord{3: {Pool: 3, Stage: policy.FleetIntegrationEnforce, Ended: true}}}

	runRotationPool(t, b, withPoolID(context.Background(), 11), quietLane)

	got := rotationEvents(t, b, evolveDir)
	if len(got) != 1 || got[0]["rule"] != "run_cap" || got[0]["would_rotate"] != "true" || got[0]["first_enforce_pool"] != "false" {
		t.Fatalf("records = %v, want one record with rule run_cap", got)
	}
}

func TestOrchestratedRun_TheIntegrationStageComesFromThePolicy(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyShadowT)
	b.waveStore = &memWaves{}

	runRotationPool(t, b, withPoolID(context.Background(), 11), quietLane)

	got := rotationEvents(t, b, evolveDir)
	if len(got) != 1 || got[0]["integration"] != "shadow" || got[0]["rule"] != "integration_not_enforce" {
		t.Fatalf("records = %v, want integration shadow and rule integration_not_enforce", got)
	}
}

func TestOrchestratedRun_TheStageIsReadAtTheCloseNotAtThePoolStart(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyOff)
	b.waveStore = &memWaves{}
	var first atomic.Bool
	launch := func(context.Context, fleet.CycleSpec) (int, error) {
		if first.CompareAndSwap(false, true) {
			writePolicy(t, evolveDir, policyShadow)
		}
		return 0, nil
	}

	runRotationPool(t, b, withPoolID(context.Background(), 11), launch)

	got := rotationEvents(t, b, evolveDir)
	if len(got) != 1 || got[0]["stage"] != "shadow" {
		t.Fatalf("records = %v, want one record with stage shadow", got)
	}
}

func TestOrchestratedRun_AtStageOffTheRotationWritesNoRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyOff)
	b.waveStore = &memWaves{}

	runRotationPool(t, b, context.Background(), quietLane)

	if got := rotationEvents(t, b, evolveDir); len(got) != 0 {
		t.Fatalf("records = %v, want none at stage off", got)
	}
}

func TestOrchestratedRun_APolicyThatDoesNotLoadAtTheCloseWritesOneWarnAndNoRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyShadow)
	b.waveStore = &memWaves{}
	var first atomic.Bool
	launch := func(context.Context, fleet.CycleSpec) (int, error) {
		if first.CompareAndSwap(false, true) {
			writePolicy(t, evolveDir, `{"fleet":`)
		}
		return 0, nil
	}

	runRotationPool(t, b, withPoolID(context.Background(), 11), launch)

	if got := rotationEvents(t, b, evolveDir); len(got) != 0 {
		t.Fatalf("records = %v, want none", got)
	}
	warns := supplyEvents(t, b, evolveDir, orchestrator.CodeRotationPortFailed)
	if len(warns) != 1 || warns[0].Fields["port"] != "stage" || warns[0].Fields["pool"] != "11" {
		t.Fatalf("warnings = %+v, want one for the stage port of pool 11", warns)
	}
}

type failingStore struct{ memWaves }

func (*failingStore) Pools() []int { return []int{1} }

func (*failingStore) Read(int) (integration.WaveRecord, bool, error) {
	return integration.WaveRecord{}, false, errors.New("record unreadable")
}

func TestOrchestratedRun_AnUnreadableWaveRecordWritesOneWarnAndNoRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, _ := supplyCoordinator(t, t.TempDir())
	writePolicy(t, evolveDir, policyShadow)
	b.waveStore = &failingStore{}

	runRotationPool(t, b, withPoolID(context.Background(), 11), quietLane)

	if got := rotationEvents(t, b, evolveDir); len(got) != 0 {
		t.Fatalf("records = %v, want none", got)
	}
	warns := supplyEvents(t, b, evolveDir, orchestrator.CodeRotationPortFailed)
	if len(warns) != 1 || warns[0].Fields["port"] != "first_enforce" {
		t.Fatalf("warnings = %+v, want one for the first_enforce port", warns)
	}
}

func TestPoolID_TheContextCarriesTheMintedIDAndDefaultsToZero(t *testing.T) {
	t.Parallel()
	if got := poolIDOf(context.Background()); got != 0 {
		t.Errorf("poolIDOf(background) = %d, want 0", got)
	}
	if got := poolIDOf(withPoolID(context.Background(), 42)); got != 42 {
		t.Errorf("poolIDOf = %d, want 42", got)
	}
}

func TestPlanPool_TakesTheSeamAndOtherwiseThePlannerOfTheLoop(t *testing.T) {
	t.Parallel()
	b, _, _ := supplyCoordinator(t, t.TempDir())
	if b.planPool(2) == nil {
		t.Fatal("no seam: planPool gave no planner")
	}
	want := []fleet.Todo{{ID: "seamed"}}
	b.poolPlan = func(depth int) poolPlanFn {
		if depth != 3 {
			t.Errorf("the seam got depth %d, want 3", depth)
		}
		return func(context.Context, int) ([]fleet.Todo, error) { return want, nil }
	}
	got, err := b.planPool(3)(context.Background(), 1)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("planPool through the seam = %v, %v, want %v", got, err, want)
	}
}

func dispatchCoordinator(t *testing.T, backlog []fleet.Todo) (*loopBatchCoordinator, string, *lockedBuffer) {
	t.Helper()
	repo := gittest.Fixture(t)
	repo.Write(".evolve/policy.json", policyShadowT)
	repo.Git("add", ".evolve/policy.json")
	repo.Git("commit", "-q", "-m", "policy")
	evolveDir := filepath.Join(repo.Dir, ".evolve")
	console := &lockedBuffer{}
	b := &loopBatchCoordinator{
		ctx: context.Background(), cfg: loopConfig{ProjectRoot: repo.Dir, EvolveDir: evolveDir, GoalHash: "rotation"},
		result: &loopResult{}, stdout: console, stderr: console, loadGraph: noModuleGraph, waveStore: &memWaves{},
		poolPlan: func(int) poolPlanFn {
			return func(context.Context, int) ([]fleet.Todo, error) { return backlog, nil }
		},
	}
	b.deps.Signals = newRootSignalCenter(repo.Dir, evolveDir, console)
	b.deps.Storage = &fixtures.FakeStorage{}
	return b, evolveDir, console
}

func TestDispatchPool_GivesTheMintedPoolIDToTheRotationRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, console := dispatchCoordinator(t, rotationBacklog)

	const iteration = 5
	b.dispatchPool(iteration, rotationFleet(), b.cycleLaunch("/nonexistent-binary", 11))

	got := rotationEvents(t, b, evolveDir)
	if len(got) != 1 || got[0]["pool"] != strconv.Itoa(11) {
		t.Fatalf("records = %v, want one record of pool 11, the minted id, not the iteration %d; console:\n%s", got, iteration, console.String())
	}
}

func TestDispatchPool_AnEmptyBacklogFallsBackWithAWarnAndNoRecord(t *testing.T) {
	t.Parallel()
	b, evolveDir, console := dispatchCoordinator(t, nil)

	out := b.dispatchPool(5, rotationFleet(), b.cycleLaunch("/nonexistent-binary", 11))

	if out.route == routePool {
		t.Fatalf("route = %v, want the sequential fallback", out.route)
	}
	if !strings.Contains(console.String(), "pool 5 planned zero lanes") {
		t.Fatalf("console = %q, want the warning of the empty backlog", console.String())
	}
	if got := rotationEvents(t, b, evolveDir); len(got) != 0 {
		t.Fatalf("records = %v, want none: no pool ran", got)
	}
}
