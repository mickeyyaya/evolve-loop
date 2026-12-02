package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration/landqueue"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func writeMeasuredPools(t *testing.T, root, version string, pools ...int) *fakeChain {
	t.Helper()
	chain := &fakeChain{sealed: map[int]string{}}
	store := integration.SealedWaveStore{Inner: integration.FileWaveStore{Root: root}, Root: root, Chain: chain}
	for _, pool := range pools {
		rec := integration.WaveRecord{
			Pool: pool, Epoch: 1, ShadowBase: testSha, Stage: policy.FleetIntegrationShadow, Ended: true, LastCycle: pool + 2,
			Members:   map[int]integration.MemberState{pool + 1: {Status: integration.MemberComposed}},
			Decisions: []integration.FlushRecord{{Trigger: integration.TriggerWaveEnd, At: time.Unix(0, 0).UTC()}},
		}
		measuredStatusPool(&rec)
		rec.Queue.Verifies[0].DeciderVersion = version
		if err := store.Write(rec); err != nil {
			t.Fatal(err)
		}
	}
	return chain
}

func TestDeciderVersionOf_IsTheVersionOfTheStageSeedRow(t *testing.T) {
	t.Parallel()
	root := ledgerRoot(t)
	want, err := newStageEvidenceSite(root, nil, nil).versionOf()(integrationStageKey)
	if err != nil || want == "" {
		t.Fatalf("seed row version = %q, %v", want, err)
	}
	if got, err := deciderVersionOf(root)(); err != nil || got != want {
		t.Fatalf("deciderVersionOf = %q, %v; want %q", got, err, want)
	}
	if err := os.Remove(filepath.Join(root, ".evolve", "policy.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := deciderVersionOf(root)(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deciderVersionOf with no policy = %v, want the read error", err)
	}
}

func TestProductionIntegrationEnv_TheStatusVersionPortIsTheSeedRowVersion(t *testing.T) {
	t.Parallel()
	root := ledgerRoot(t)
	port := productionIntegrationEnv(root, time.Now()).deciderVersion(root)
	if port == nil {
		t.Fatal("the production env has no version port")
	}
	want, _ := deciderVersionOf(root)()
	if got, err := port(); err != nil || got != want {
		t.Fatalf("status version = %q, %v; want %q", got, err, want)
	}
	if (integrationEnv{}).deciderVersion(root) != nil {
		t.Fatal("an env with no version port yields one")
	}
	nilPort := integrationEnv{Version: func(string) func() (string, error) { return nil }}
	if nilPort.deciderVersion(root) != nil {
		t.Fatal("a version port that gives no reader yields a reader")
	}
}

func TestReadinessOf_CountsOnlyVerifiesAtTheVersionOfTheSeedRow(t *testing.T) {
	t.Parallel()
	root := ledgerRoot(t)
	current, err := deciderVersionOf(root)()
	if err != nil {
		t.Fatal(err)
	}
	chain := writeMeasuredPools(t, root, current, 1, 2)
	got := readinessOf(context.Background(), readinessInput{root: root, chain: chain, version: deciderVersionOf(root)})
	if !slices.Equal(got.Clean, []int{1, 2}) || got.Fault != nil {
		t.Fatalf("at the current version: %+v", got)
	}

	otherRoot := ledgerRoot(t)
	otherChain := writeMeasuredPools(t, otherRoot, "another-version", 1, 2)
	other := readinessOf(context.Background(), readinessInput{root: otherRoot, chain: otherChain, version: deciderVersionOf(otherRoot)})
	if len(other.Clean) != 0 || !strings.Contains(other.Excluded[1], "not measured") {
		t.Fatalf("at another version: %+v", other)
	}
}

func TestReadinessOf_AVersionThatCannotBeReadIsAFaultNamedForTheVersion(t *testing.T) {
	t.Parallel()
	root := ledgerRoot(t)
	chain := writeMeasuredPools(t, root, "any", 1)
	if err := os.Remove(filepath.Join(root, ".evolve", "policy.json")); err != nil {
		t.Fatal(err)
	}
	got := readinessOf(context.Background(), readinessInput{root: root, chain: chain, version: deciderVersionOf(root)})
	if !errors.Is(got.Fault, integration.ErrDeciderVersion) || len(got.Clean) != 0 {
		t.Fatalf("readiness = %+v", got)
	}
}

func TestCoordinatorReadiness_TheInjectedPortWinsAndTheDefaultReadsTheSeedRow(t *testing.T) {
	t.Parallel()
	b, _ := driverCoordinator(t)
	if got := b.readinessOf(b.cfg.ProjectRoot, nil); got.Admits() || len(got.Bar) != 4 {
		t.Fatalf("the default readiness of an empty project = %+v, want a refusal with the four bar items evaluated", got)
	}
	root := ledgerRoot(t)
	current, err := deciderVersionOf(root)()
	if err != nil {
		t.Fatal(err)
	}
	chain := writeMeasuredPools(t, root, current, 1, 2)
	if got := b.readinessOf(root, chain); !slices.Equal(got.Clean, []int{1, 2}) {
		t.Fatalf("the default readiness did not read the version of the seed row: %+v", got)
	}
	var seen string
	b.newReadiness = func(root string, _ integration.ChainPort) integration.Readiness {
		seen = root
		return admittingReadiness(7, 8)
	}
	if got := b.readinessOf("/the/root", nil); !got.Admits() || seen != "/the/root" {
		t.Fatalf("readiness = %+v, root seen %q", got, seen)
	}
}

func TestStatusVerb_AVersionPortThatFailsPrintsTheVersionFaultNotTheChainFault(t *testing.T) {
	t.Parallel()
	r := newStatusRig(t)
	chain := &fakeChain{sealed: map[int]string{}}
	r.sealedPool(t, chain, 3, measuredStatusPool)
	var stdout, stderr strings.Builder
	env := integrationEnv{Root: r.root, Chain: chain, Version: func(string) func() (string, error) {
		return func() (string, error) { return "", errors.New("policy gone") }
	}}
	if code := statusVerb(env, []string{"--pool", "3"}, &stdout, &stderr); code != 0 {
		t.Fatalf("status = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"enforce ready fault: the decider version is unreadable: policy gone", "measure: unavailable, the decider version is unreadable: policy gone"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "evidence chain is unreadable") {
		t.Errorf("a version fault is labelled as a chain fault:\n%s", out)
	}
}

func TestStatusVerb_ANilVersionPortAndAPoolWithNoQueuePrintNoFakeMeasure(t *testing.T) {
	t.Parallel()
	r := newStatusRig(t)
	chain := &fakeChain{sealed: map[int]string{}}
	r.sealedPool(t, chain, 3, nil)
	r.sealedPool(t, chain, 4, measuredStatusPool)
	var stdout, stderr strings.Builder
	if code := statusVerb(integrationEnv{Root: r.root, Chain: chain}, []string{"--pool", "3"}, &stdout, &stderr); code != 0 || strings.Contains(stdout.String(), "measure:") {
		t.Fatalf("a pool with no queue printed a measure (rc %d):\n%s", code, stdout.String())
	}
	stdout.Reset()
	statusVerb(integrationEnv{Root: r.root, Chain: chain}, []string{"--pool", "4"}, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "measure: unavailable, the decider version is unreadable: no version port") {
		t.Fatalf("a missing version port is not named:\n%s", stdout.String())
	}
}

func TestStatusVerb_AQueueWithNoVerifyPrintsNoMeasureLine(t *testing.T) {
	t.Parallel()
	r := newStatusRig(t)
	chain := &fakeChain{sealed: map[int]string{}}
	r.sealedPool(t, chain, 3, func(rec *integration.WaveRecord) { rec.Queue = &landqueue.State{} })
	var stdout, stderr strings.Builder
	env := integrationEnv{Root: r.root, Chain: chain}
	if code := statusVerb(env, []string{"--pool", "3"}, &stdout, &stderr); code != 0 || strings.Contains(stdout.String(), "measure:") {
		t.Fatalf("a queue with no verify printed a measure (rc %d):\n%s", code, stdout.String())
	}
}

func refusedEnforceDriver(pool int) (*integration.Driver, error) {
	return &integration.Driver{
		Pool: pool, Holder: 1, ShadowBase: testSha,
		Stage:  func() (string, error) { return policy.FleetIntegrationEnforce, nil },
		Actors: map[string]integration.Actor{policy.FleetIntegrationEnforce: &stubActor{}},
		Epoch:  driverEpoch{n: 1},
		Store:  &memWaves{},
		Flush:  integration.DefaultFlushPolicy(),
		Clean:  func() integration.Readiness { return integration.Readiness{} },
	}, nil
}

func TestLaunchDriver_OnlyARolloutRefusalCountsAsARefusedEnforce(t *testing.T) {
	t.Parallel()
	b, _ := driverCoordinator(t)
	b.newDriver = refusedEnforceDriver
	if run, refused := b.launchDriver(7); run != nil || !refused {
		t.Fatalf("launchDriver at a refused enforce = %v, %v; want no run and refused", run, refused)
	}
	b.newDriver = stubDriver(&stubActor{}, policy.FleetIntegrationEnforce, &memWaves{}, nil)
	if run, refused := b.launchDriver(7); run != nil || refused {
		t.Fatalf("launchDriver with no enforce actor = %v, %v; want no run and not refused", run, refused)
	}
	b.newDriver = func(int) (*integration.Driver, error) { return nil, errors.New("no epoch") }
	if _, refused := b.launchDriver(7); refused {
		t.Fatal("a factory failure counts as a refused enforce")
	}
	if _, refused := b.launchDriver(0); refused {
		t.Fatal("pool 0 counts as a refused enforce")
	}
}

func holdTick(t *testing.T, ticks chan<- struct{}, done <-chan batchDecision) {
	t.Helper()
	select {
	case ticks <- struct{}{}:
	case d := <-done:
		t.Fatalf("the iteration returned %+v while the stage was enforce", d)
	case <-time.After(10 * time.Second):
		t.Fatal("the refused enforce never waited for a tick")
	}
}

func TestDispatchFleetIteration_ARefusedEnforceHoldsAndItsReleaseEndsTheIterationWithNoSequentialCycle(t *testing.T) {
	t.Parallel()
	b, console := driverCoordinator(t)
	writeIntegrationStage(t, b.cfg.EvolveDir, policy.FleetIntegrationEnforce)
	ticks := make(chan struct{})
	b.holdTicks = ticks
	b.newDriver = refusedEnforceDriver
	fc := policy.FleetConfig{Count: 2, Concurrency: 2, PlanSource: "triage", Scheduling: "pool"}
	done := make(chan batchDecision, 1)
	go func() { done <- b.dispatchFleetIteration(1, fc, "/nonexistent/evolve", &fleet.StarvationTracker{}) }()

	holdTick(t, ticks, done)
	holdTick(t, ticks, done)
	writeIntegrationStage(t, b.cfg.EvolveDir, policy.FleetIntegrationShadow)
	var decision batchDecision
	for released := false; !released; {
		select {
		case ticks <- struct{}{}:
		case decision = <-done:
			released = true
		case <-time.After(10 * time.Second):
			t.Fatal("the iteration stayed held after the stage left enforce")
		}
	}
	if decision.flow != batchNextIteration {
		t.Fatalf("flow = %v, want batchNextIteration: any other flow lets the batch run a sequential cycle in place of the held pool", decision.flow)
	}
	if n := strings.Count(console.String(), "enforce is refused"); n != 1 {
		t.Fatalf("the refusal printed %d lines, console %q", n, console.String())
	}
}

func TestStatusVerb_OneCommandReadsTheDeciderVersionOnceForTheGateAndEachPool(t *testing.T) {
	t.Parallel()
	r := newStatusRig(t)
	r.seedWaves(t, 0)
	chain := &fakeChain{sealed: map[int]string{}}
	r.sealedPool(t, chain, 3, measuredStatusPool)
	r.sealedPool(t, chain, 5, measuredStatusPool)
	reads := 0
	env := integrationEnv{Root: r.root, Chain: chain, Version: func(string) func() (string, error) {
		return func() (string, error) { reads++; return statusVersion, nil }
	}}
	var stdout, stderr strings.Builder
	statusVerb(env, []string{"--wave", "1"}, &stdout, &stderr)
	if n := strings.Count(stdout.String(), "measure: n=1,"); n != 2 {
		t.Fatalf("the wave printed %d measure lines, want 2:\n%s\n%s", n, stdout.String(), stderr.String())
	}
	if reads != 1 {
		t.Fatalf("one status command read the decider version %d times, want 1", reads)
	}
}
