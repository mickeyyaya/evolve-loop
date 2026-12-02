package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var errCopyLock = errors.New("lock held")

var githubMain = mainsource.Main{Source: policy.MainSourceGitHub}

func resolvedMainOf(t *testing.T, repo integration.Repo) mainsource.Main {
	t.Helper()
	main, err := repo.ResolveMain(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return main
}

type spyGit struct {
	mu    sync.Mutex
	calls []string
}

func (s *spyGit) git(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	s.mu.Lock()
	s.calls = append(s.calls, strings.Join(args, " "))
	s.mu.Unlock()
	return integration.SysGit()(ctx, dir, stdin, args...)
}

func (s *spyGit) remoteCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var hits []string
	for _, c := range s.calls {
		for _, word := range strings.Fields(c) {
			if word == "fetch" || word == "push" || word == "ls-remote" || strings.Contains(word, "origin") {
				hits = append(hits, c)
				break
			}
		}
	}
	return hits
}

func (s *spyGit) askedForTheSource() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var hits []string
	for _, c := range s.calls {
		if strings.Contains(strings.ToLower(c), "mainsource") {
			hits = append(hits, c)
		}
	}
	return hits
}

func heldLocalPlane(t *testing.T) *gittest.Repo {
	t.Helper()
	plane := gittest.Fixture(t)
	plane.Git("commit", "-q", "--allow-empty", "-m", "base")
	path := filepath.Join(plane.Dir, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"integration":{"main_source":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plane.Git("config", "--local", "--replace-all", "evolve.mainSource", "local")
	return plane
}

func TestHeldBaseAtLocalCopiesTheIntegrationMain(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	spy := &spyGit{}
	repo := integration.Repo{Dir: plane.Dir, Git: spy.git}
	first := strings.TrimSpace(plane.Git("rev-parse", "refs/heads/main"))

	main := resolvedMainOf(t, repo)

	base, failures := heldBase(context.Background(), repo, main)

	if base != first || len(failures) != 0 {
		t.Fatalf("base = %s failures = %+v, want %s and none", base, failures, first)
	}
	if got := strings.TrimSpace(plane.Git("rev-parse", integration.PrivateMainRef)); got != first {
		t.Fatalf("private ref = %s, want a copy of main %s", got, first)
	}

	plane.Git("commit", "-q", "--allow-empty", "-m", "a lane landed")
	moved := strings.TrimSpace(plane.Git("rev-parse", "refs/heads/main"))
	if err := refreshHeldBase(context.Background(), repo, main); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if got := strings.TrimSpace(plane.Git("rev-parse", integration.PrivateMainRef)); got != moved {
		t.Errorf("after the refresh the private ref = %s, want main %s", got, moved)
	}
	if hits := spy.remoteCalls(); len(hits) != 0 {
		t.Errorf("remote commands at local: %q", hits)
	}
}

func TestHeldBaseAtLocalNeverFallsBackToTheOriginTrackingRef(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	plane.Git("update-ref", "refs/remotes/origin/main", "HEAD")
	repo := integration.Repo{Dir: plane.Dir, Git: func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if slices.Contains(args, "update-ref") {
			return "", errCopyLock
		}
		return integration.SysGit()(ctx, dir, stdin, args...)
	}}

	base, failures := heldBase(context.Background(), repo, resolvedMainOf(t, integration.Repo{Dir: plane.Dir, Git: integration.SysGit()}))

	if base != "" || len(failures) != 1 || failures[0].Step != stepHeldBase {
		t.Fatalf("base = %q failures = %+v, want no base and one failure: at local a failed copy of the integration main never falls back to refs/remotes/origin/main", base, failures)
	}
}

func TestRefreshHeldBaseAtLocalReportsACopyThatFails(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	main := resolvedMainOf(t, integration.Repo{Dir: plane.Dir, Git: integration.SysGit()})
	repo := integration.Repo{Dir: plane.Dir, Git: func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if slices.Contains(args, "update-ref") {
			return "", errCopyLock
		}
		return integration.SysGit()(ctx, dir, stdin, args...)
	}}

	err := refreshHeldBase(context.Background(), repo, main)

	if !errors.Is(err, errCopyLock) {
		t.Fatalf("refreshHeldBase = %v, want the failed copy wrapped", err)
	}
}

func TestHeldBaseAndRefreshReadTheInjectedMainAndResolveNothing(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	spy := &spyGit{}
	repo := integration.Repo{Dir: plane.Dir, Git: spy.git}
	main := resolvedMainOf(t, repo)
	if len(spy.askedForTheSource()) == 0 {
		t.Fatal("control: ResolveMain asked git nothing, so the probe sees no resolve")
	}
	spy.mu.Lock()
	spy.calls = nil
	spy.mu.Unlock()

	heldBase(context.Background(), repo, main)
	if err := refreshHeldBase(context.Background(), repo, main); err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if hits := spy.askedForTheSource(); len(hits) != 0 {
		t.Errorf("the held base resolved the source again: %q", hits)
	}
}

func TestPoolAdmittedAtGithubKeepsGithubWhenTheDeclarationFlipsToLocal(t *testing.T) {
	t.Parallel()
	_, plane := originAndPlane(t)
	b, _ := driverCoordinator(t)
	b.cfg.ProjectRoot, b.cfg.EvolveDir = plane.Dir, filepath.Join(plane.Dir, ".evolve")
	b.cfg.Epoch = integration.NewEpochHolder(b.cfg.EvolveDir)
	d, err := b.productionDriver(7)
	if err != nil {
		t.Fatalf("productionDriver: %v", err)
	}
	originMain := strings.TrimSpace(plane.Git("rev-parse", "refs/remotes/origin/main"))
	plane.Git("commit", "-q", "--allow-empty", "-m", "local main moves alone")
	if err := os.MkdirAll(b.cfg.EvolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.cfg.EvolveDir, "policy.json"), []byte(`{"integration":{"main_source":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plane.Git("config", "--local", "--replace-all", "evolve.mainSource", "local")

	refresh := d.Actors[policy.FleetIntegrationShadow].(integration.ShadowActor).Refresh
	if err := refresh(context.Background()); err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if got := strings.TrimSpace(plane.Git("rev-parse", integration.PrivateMainRef)); got != originMain {
		t.Errorf("held base = %s after the flip, want the origin main %s of the source the pool was admitted with", got, originMain)
	}
	enforce := d.Actors[policy.FleetIntegrationEnforce].(integration.EnforceActor)
	if got := enforce.Batcher.(integration.LaneBatcher).Main.Source; d.Source != policy.MainSourceGitHub || got != policy.MainSourceGitHub {
		t.Errorf("driver source = %q, batcher source = %q, want both github", d.Source, got)
	}
	if out, err := enforce.Plane.Sync(context.Background()); err != nil || out != integration.SyncAhead {
		t.Errorf("enforce plane Sync = %q, %v; want %q: the plane of a github pool compares the moved local main with the origin main", out, err, integration.SyncAhead)
	}
}

func TestLaunchDriverAtLocalRefusesTheStageEnforce(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	b, _ := driverCoordinator(t)
	b.cfg.ProjectRoot, b.cfg.EvolveDir = plane.Dir, filepath.Join(plane.Dir, ".evolve")
	b.cfg.Epoch = integration.NewEpochHolder(b.cfg.EvolveDir)
	writeStage(t, b.cfg.EvolveDir, policy.FleetIntegrationEnforce)

	run, refused := b.launchDriver(7)

	if run != nil || !refused {
		t.Fatalf("run = %v refused = %v, want enforce refused at the local source", run, refused)
	}
}

func TestEnforceStageAtLocalIsRefused(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	b, _ := driverCoordinator(t)
	b.cfg.ProjectRoot, b.cfg.EvolveDir = plane.Dir, filepath.Join(plane.Dir, ".evolve")
	b.cfg.Epoch = integration.NewEpochHolder(b.cfg.EvolveDir)
	writeStage(t, b.cfg.EvolveDir, policy.FleetIntegrationEnforce)

	d, err := b.productionDriver(7)
	if err != nil {
		t.Fatalf("productionDriver: %v", err)
	}

	if err := d.Check(); !errors.Is(err, integration.ErrEnforceAtLocal) {
		t.Fatalf("Check = %v, want ErrEnforceAtLocal", err)
	}

	writeStage(t, b.cfg.EvolveDir, policy.FleetIntegrationShadow)
	d, err = b.productionDriver(8)
	if err != nil || d.Check() != nil {
		t.Fatalf("shadow at local: %v, check %v; want it to start", err, d.Check())
	}
}

func TestProductionDriverStopsWhenTheSourceDoesNotResolve(t *testing.T) {
	t.Parallel()
	plane := heldLocalPlane(t)
	plane.Git("config", "--local", "--replace-all", "evolve.mainSource", "github")
	b, _ := driverCoordinator(t)
	b.cfg.ProjectRoot, b.cfg.EvolveDir = plane.Dir, filepath.Join(plane.Dir, ".evolve")
	b.cfg.Epoch = integration.NewEpochHolder(b.cfg.EvolveDir)

	if _, err := b.productionDriver(7); err == nil {
		t.Fatal("a driver started over declarations that disagree")
	}
}

func writeStage(t *testing.T, evolveDir, stage string) {
	t.Helper()
	body := `{"integration":{"main_source":"local"},"fleet":{"integration":{"stage":"` + stage + `"}}}`
	if err := os.WriteFile(filepath.Join(evolveDir, "policy.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
