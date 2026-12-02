package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func declareLocal(t *testing.T, plane *gittest.Repo) {
	t.Helper()
	path := filepath.Join(plane.Dir, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"integration":{"main_source":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plane.Git("config", "--local", "--replace-all", "evolve.mainSource", "local")
}

func localLaneWorld(t *testing.T) (*laneWorld, *recordedGit) {
	t.Helper()
	w := newLaneWorld(t)
	declareLocal(t, w.plane)
	w.plane.Write("local-only.txt", "ahead of origin\n")
	w.plane.Git("add", "local-only.txt")
	w.plane.Git("commit", "-q", "-m", "local main moves alone")
	w.plane.Git("remote", "remove", "origin")
	git := &recordedGit{inner: SysGit()}
	w.repo = Repo{Dir: w.plane.Dir, Git: git.git}
	return w, git
}

func resolvedMain(t *testing.T, repo Repo) mainsource.Main {
	t.Helper()
	main, err := repo.ResolveMain(context.Background())
	if err != nil {
		t.Fatalf("resolve main: %v", err)
	}
	return main
}

func (g *recordedGit) askedForTheSource() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var hits []string
	for _, args := range g.calls {
		if strings.Contains(strings.ToLower(strings.Join(args, " ")), "mainsource") {
			hits = append(hits, strings.Join(args, " "))
		}
	}
	return hits
}

func TestLaneBatcherCutAtLocalCutsFromTheLocalMainWithNoFetch(t *testing.T) {
	t.Parallel()
	w, git := localLaneWorld(t)
	want := strings.TrimSpace(w.plane.Git("rev-parse", "refs/heads/main"))

	b, err := LaneBatcher{Repo: w.repo, Main: resolvedMain(t, w.repo), Wave: "p1"}.cut(context.Background(), PendingBatch{Pool: 1, Index: 1})

	if err != nil {
		t.Fatalf("cut: %v", err)
	}
	if b.Base != want {
		t.Errorf("base = %s, want the local main %s", b.Base, want)
	}
	if hits := git.talkedToOrigin(); len(hits) != 0 {
		t.Errorf("remote commands ran at local: %q", hits)
	}
}

func TestLaneBatcherCutAtGithubStillFetchesOrigin(t *testing.T) {
	t.Parallel()
	w := newLaneWorld(t)
	git := &recordedGit{inner: SysGit()}
	repo := Repo{Dir: w.plane.Dir, Git: git.git}

	b, err := LaneBatcher{Repo: repo, Main: resolvedMain(t, repo), Wave: "p1"}.cut(context.Background(), PendingBatch{Pool: 1, Index: 1})

	if err != nil || b.Base != w.base {
		t.Fatalf("cut = %+v, %v; want the origin main %s", b, err, w.base)
	}
	if hits := git.talkedToOrigin(); len(hits) == 0 {
		t.Error("the github cut ran no fetch")
	}
}

func TestLaneBatcherCutKeepsTheSourceThePoolWasAdmittedWithWhenTheDeclarationFlips(t *testing.T) {
	t.Parallel()
	w := newLaneWorld(t)
	git := &recordedGit{inner: SysGit()}
	repo := Repo{Dir: w.plane.Dir, Git: git.git}
	admitted := resolvedMain(t, repo)
	declareLocal(t, w.plane)

	b, err := LaneBatcher{Repo: repo, Main: admitted, Wave: "p1"}.cut(context.Background(), PendingBatch{Pool: 1, Index: 1})

	if err != nil || b.Base != w.base {
		t.Fatalf("cut = %+v, %v; want the origin main %s of the admitted source", b, err, w.base)
	}
	if hits := git.talkedToOrigin(); len(hits) == 0 {
		t.Error("a pool admitted at github cut from local main after the flip")
	}
}

func TestLaneBatcherCutReadsTheInjectedMainAndResolvesNothing(t *testing.T) {
	t.Parallel()
	w := newLaneWorld(t)
	git := &recordedGit{inner: SysGit()}
	repo := Repo{Dir: w.plane.Dir, Git: git.git}
	if _, err := repo.ResolveMain(context.Background()); err != nil || len(git.askedForTheSource()) == 0 {
		t.Fatalf("control: ResolveMain = %v, asked %q; want the probe to see a resolve", err, git.askedForTheSource())
	}
	git.mu.Lock()
	git.calls = nil
	git.mu.Unlock()

	_, err := LaneBatcher{Repo: repo, Main: mainsource.Main{Source: policy.MainSourceGitHub}, Wave: "p1"}.cut(context.Background(), PendingBatch{Pool: 1, Index: 1})

	if err != nil {
		t.Fatalf("cut: %v", err)
	}
	if hits := git.askedForTheSource(); len(hits) != 0 {
		t.Errorf("the cut resolved the source again: %q", hits)
	}
}

func TestPlaneOfAtLocalIsCurrentAndRunsNoRemoteCommand(t *testing.T) {
	t.Parallel()
	w, git := localLaneWorld(t)

	out, err := PlaneOf(w.repo, resolvedMain(t, w.repo)).Sync(context.Background())

	if err != nil || out != SyncCurrent {
		t.Fatalf("Sync = %q, %v; want current", out, err)
	}
	if hits := git.talkedToOrigin(); len(hits) != 0 {
		t.Errorf("remote commands ran at local: %q", hits)
	}
}

func TestPlaneOfKeepsTheSourceThePoolWasAdmittedWithWhenTheDeclarationFlips(t *testing.T) {
	t.Parallel()
	w := newLaneWorld(t)
	git := &recordedGit{inner: SysGit()}
	repo := Repo{Dir: w.plane.Dir, Git: git.git}
	admitted := resolvedMain(t, repo)
	declareLocal(t, w.plane)

	out, err := PlaneOf(repo, admitted).Sync(context.Background())

	if err != nil || out != SyncCurrent {
		t.Fatalf("Sync = %q, %v; want current", out, err)
	}
	if hits := git.talkedToOrigin(); len(hits) == 0 {
		t.Error("a pool admitted at github skipped the origin sync after the flip")
	}
}

func TestPlaneOfReadsTheInjectedMainAndResolvesNothing(t *testing.T) {
	t.Parallel()
	w, git := localLaneWorld(t)
	main := resolvedMain(t, w.repo)
	git.mu.Lock()
	git.calls = nil
	git.mu.Unlock()

	if _, err := PlaneOf(w.repo, main).Sync(context.Background()); err != nil {
		t.Fatalf("Sync: %v", err)
	}

	if hits := git.askedForTheSource(); len(hits) != 0 {
		t.Errorf("the sync resolved the source again: %q", hits)
	}
}

func TestDriverCheckRefusesEnforceAtLocalBeforeAnyRolloutCount(t *testing.T) {
	t.Parallel()
	r := newDriverRig(5)
	r.stage = policy.FleetIntegrationEnforce
	r.d.Actors[policy.FleetIntegrationEnforce] = &fakeActor{}
	r.d.Source = policy.MainSourceLocal

	if err := r.d.Check(); !errors.Is(err, ErrEnforceAtLocal) {
		t.Fatalf("Check at local = %v, want ErrEnforceAtLocal", err)
	}

	r.d.Source = policy.MainSourceGitHub
	if err := r.d.Check(); errors.Is(err, ErrEnforceAtLocal) {
		t.Fatalf("Check at github = %v, want no local refusal", err)
	}
}

func TestRepoResolveMainReportsAGitFailure(t *testing.T) {
	t.Parallel()
	w := newLaneWorld(t)
	repo := Repo{Dir: w.plane.Dir, Git: func(context.Context, string, string, ...string) (string, error) {
		return "", os.ErrPermission
	}}

	if _, err := repo.ResolveMain(context.Background()); err == nil {
		t.Fatal("a failing git gave a main")
	}
}
