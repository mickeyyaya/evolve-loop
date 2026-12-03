package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func TestProductionEnforceActor_TheProductionPlaneFlushesBookkeepingCommits(t *testing.T) {
	t.Parallel()
	b, _ := driverCoordinator(t)
	actor, ok := b.productionEnforceActor(integration.Repo{Dir: b.cfg.ProjectRoot}, 7).(integration.EnforceActor)
	if !ok {
		t.Fatal("productionEnforceActor does not return an EnforceActor")
	}
	if _, wired := actor.Plane.(integration.FlushingPlane); !wired {
		t.Fatalf("the production plane is %T, want integration.FlushingPlane", actor.Plane)
	}
}

func TestProductionDriver_AtEnforceALocalCloseoutIsFlushedThroughShipPushOnlyAndTheShipCountIsOne(t *testing.T) {
	t.Parallel()
	seed := gittest.Fixture(t)
	seed.Write("a.txt", "base\n")
	seed.Git("add", "-A")
	seed.Git("commit", "-q", "-m", "seed")
	base := seed.Git("rev-parse", "HEAD")
	origin := gittest.Bare(t)
	seed.Git("push", "-q", origin.Dir, "main")
	plane := gittest.Clone(t, origin.Dir)
	lane := gittest.Clone(t, origin.Dir)
	lane.Write("a.txt", "from the lane\n")
	lane.Git("add", "-A")
	lane.Git("commit", "-q", "-m", "lane")
	sha := lane.Git("rev-parse", "HEAD")
	plane.Git("fetch", "-q", lane.Dir, sha)
	plane.Write("knowledge-base/cycles/cycle-7.json", "{}\n")
	plane.Write("knowledge-base/cycles/cycle-7.md", "# closeout\n")
	plane.Git("add", "-A")
	plane.Git("commit", "-q", "-m", "dossier: cycle-7 closeout")

	repo := integration.Repo{Dir: plane.Dir, Git: integration.SysGit()}
	patch, err := repo.PatchID(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	evolveDir := filepath.Join(plane.Dir, ".evolve")
	writeIntegrationStage(t, evolveDir, policy.FleetIntegrationEnforce)
	rec := integration.DeliverableRecord{
		Wave: "7", Cycle: 11, Trailer: integration.CycleTrailer(11),
		Commits:     []integration.CommitIdentity{{SHA: sha, BaseSHA: base, PatchID: patch}},
		Audit:       integration.AuditBinding{TreeSHA: strings.Repeat("1", 40), ArtifactSHA: strings.Repeat("a", 64)},
		Scope:       []string{"a.txt"},
		Risk:        "low",
		DeliveredAt: time.Now().UTC(),
	}
	if _, err := integration.WriteRecord(integration.WaveDir(plane.Dir, "7"), rec); err != nil {
		t.Fatal(err)
	}

	b, _ := driverCoordinator(t)
	b.cfg = loopConfig{ProjectRoot: plane.Dir, EvolveDir: evolveDir, Epoch: integration.NewEpochHolder(evolveDir)}
	seedCleanShadowPools(t, b, plane.Dir, 1, 2)
	var shipped []ship.Options
	b.newEnforceActor = func(r integration.Repo, _ int) integration.Actor {
		return integration.EnforceActor{
			Repo:    r,
			Merger:  integration.Merger{CI: greenCI{}, Main: integration.GitMain{Repo: r}},
			Batcher: integration.LaneBatcher{Repo: r, Composer: integration.Composer{Repo: r, Gate: func(context.Context, string, overlap.Tier) error { return nil }}, Wave: "p7"},
			Plane: flushingPlaneOf(r, io.Discard, func(ctx context.Context, opts ship.Options) (ship.RunResult, error) {
				shipped = append(shipped, opts)
				return ship.Run(ctx, opts)
			}),
			Requeue: okPorts{}, Promote: okPorts{}, Briefs: okPorts{},
		}
	}
	d, err := b.productionDriver(7)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.EndWave(context.Background()); err != nil {
		t.Fatalf("EndWave: %v", err)
	}

	if got, want := plane.Git("rev-parse", "main"), origin.Git("rev-parse", "main"); got != want || got == base {
		t.Fatalf("plane main %s, origin main %s, base %s; want equal and moved", got, want, base)
	}
	if !strings.Contains(origin.Git("log", "--format=%s", "main"), "dossier: cycle-7 closeout") {
		t.Fatal("the closeout did not reach origin")
	}
	if len(shipped) != 1 || !shipped[0].PushOnly || shipped[0].ProjectRoot != plane.Dir || shipped[0].Class != "" || shipped[0].CommitMessage != "" {
		t.Fatalf("ship runs = %+v, want one push-only run on the plane", shipped)
	}
	ships, failures := wave.ShipsIn(plane.Dir, policy.FleetIntegrationEnforce, time.Time{}, time.Time{})
	if len(failures) != 0 || len(ships) != 1 || ships[0] != 11 {
		t.Fatalf("zero-ship reads %v with failures %v, want [11]", ships, failures)
	}
	stored, _, err := (integration.FileWaveStore{Root: plane.Dir}).Read(7)
	if err != nil || len(stored.Failures) != 0 {
		t.Fatalf("wave record failures = %+v, err %v", stored.Failures, err)
	}
}

func TestPushLocalOnlyThroughShip_ARunThatNeedsARebindMeansOriginMovedAgain(t *testing.T) {
	t.Parallel()
	boom := errors.New("push rejected")
	for _, tc := range []struct {
		outcome   string
		err       error
		wantMoved bool
	}{
		{outcome: "needs-rebind", err: boom, wantMoved: true},
		{outcome: "needs-reaudit", err: boom, wantMoved: true},
		{outcome: "declined", err: boom, wantMoved: false},
		{outcome: "needs-rebind", err: nil, wantMoved: false},
	} {
		run := func(context.Context, ship.Options) (ship.RunResult, error) {
			return ship.RunResult{RepairOutcome: tc.outcome}, tc.err
		}
		err := pushLocalOnlyThroughShip(context.Background(), t.TempDir(), io.Discard, run)
		if errors.Is(err, integration.ErrOriginMovedAgain) != tc.wantMoved || (tc.err != nil) != (err != nil) {
			t.Errorf("outcome %q err %v: got %v, want moved=%v", tc.outcome, tc.err, err, tc.wantMoved)
		}
		if tc.err != nil && !errors.Is(err, boom) {
			t.Errorf("outcome %q: the ship error was lost: %v", tc.outcome, err)
		}
	}
}

func TestFlushingPlaneOf_TheLockIsTheSharedShipLock(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	plane := flushingPlaneOf(integration.Repo{Dir: root}, io.Discard, ship.Run)
	release, err := plane.Lock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, held, terr := flock.TryLock(flock.ShipLockPath(root)); terr != nil || !held {
		t.Fatalf("ship lock held = %v, err %v; want held while the flush lock is out", held, terr)
	}
	release()
	free, held, terr := flock.TryLock(flock.ShipLockPath(root))
	if terr != nil || held {
		t.Fatalf("ship lock still held after the release: held %v, err %v", held, terr)
	}
	free()
	if _, statErr := os.Stat(flock.ShipLockPath(root)); statErr != nil {
		t.Fatal(statErr)
	}
}

func TestFlushingPlaneOf_TheProverIsTheShipContentProof(t *testing.T) {
	t.Parallel()
	w := gittest.Fixture(t)
	w.Write("a.txt", "x\n")
	w.Git("add", "-A")
	w.Git("commit", "-q", "-m", "feat: code")
	sha := w.Git("rev-parse", "HEAD")
	plane := flushingPlaneOf(integration.Repo{Dir: w.Dir}, io.Discard, ship.Run)
	if bad := plane.Prover.ProveBookkeeping(context.Background(), []string{sha}); len(bad) != 1 || bad[0] != sha {
		t.Fatalf("not proven = %v, want [%s]", bad, sha)
	}
}

func TestPlaneWriteLockWithin_ABusyLockTimesOutWithTheDeadlineError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	holder, err := flock.Lock(flock.ShipLockPath(root))
	if err != nil {
		t.Fatal(err)
	}
	settled := make(chan struct{})

	_, err = planeWriteLockWithin(root, 50*time.Millisecond, func() { close(settled) })(context.Background())
	holder()
	if !errors.Is(err, flock.ErrLockDeadline) {
		t.Fatalf("err = %v, want flock.ErrLockDeadline", err)
	}
	select {
	case <-settled:
	case <-time.After(10 * time.Second):
		t.Fatal("the timed-out wait never settled after the holder released the lock")
	}
}

func TestPlaneWriteLock_FlushAndStampCommitsShareOnePolicyAndOnePath(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	release, err := planeWriteLock(root)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, held, terr := flock.TryLock(flock.ShipLockPath(root)); terr != nil || !held {
		t.Fatalf("held = %v, err %v; want the ship lock held", held, terr)
	}
	release()
	plane := flushingPlaneOf(integration.Repo{Dir: root}, io.Discard, ship.Run)
	again, err := plane.Lock(context.Background())
	if err != nil {
		t.Fatalf("the flush lock after the release: %v", err)
	}
	again()
}
