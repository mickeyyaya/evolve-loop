package integration

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type recordedGit struct {
	mu    sync.Mutex
	calls [][]string
	inner GitFunc
}

func (g *recordedGit) git(ctx context.Context, dir, stdin string, args ...string) (string, error) {
	g.mu.Lock()
	g.calls = append(g.calls, slices.Clone(args))
	g.mu.Unlock()
	return g.inner(ctx, dir, stdin, args...)
}

func (g *recordedGit) talkedToOrigin() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	var hits []string
	for _, args := range g.calls {
		if slices.Contains(args, "origin") || slices.Contains(args, "fetch") || slices.Contains(args, "ls-remote") || slices.Contains(args, "push") {
			hits = append(hits, strings.Join(args, " "))
		}
	}
	return hits
}

type localRig struct {
	f     composeFixture
	root  string
	git   *recordedGit
	train Train
	ci    LocalCI

	mu       sync.Mutex
	packRuns []string
	packRed  func(tip string) bool
	lintRed  func(tip string) bool
}

func newLocalRig(t *testing.T) *localRig {
	t.Helper()
	f := newComposeFixture(t)
	git := &recordedGit{inner: SysGit()}
	f.repo = Repo{Dir: f.g.Dir, Git: git.git}
	r := &localRig{f: f, root: t.TempDir(), git: git}
	pack := []PackStep{
		{Name: "floor", Run: r.pack},
		{Name: "lint", Run: r.pack},
	}
	r.ci = LocalCI{Repo: f.repo, Dir: filepath.Join(r.root, ".evolve", "local-ci"), Pack: pack}
	r.train = Train{
		Composer: Composer{Repo: f.repo, Stage: policy.FleetIntegrationShadow},
		CI:       r.ci,
		Main:     LocalMain{Repo: f.repo},
		Host:     RecordHost{Root: r.root, Main: LocalMain{Repo: f.repo}},
		Root:     r.root,
		Wave:     "t1",
		MainCI:   r.ci,
		Sync:     LocalSync{Repo: f.repo},
	}
	return r
}

func (r *localRig) pack(_ context.Context, tip, name string) (TestOutcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.packRuns = append(r.packRuns, name+" "+tip)
	red := r.packRed
	if name == "lint" {
		red = r.lintRed
	}
	if red != nil && red(tip) {
		return TestOutcome{Output: "--- FAIL: the " + name + " tier is red at " + tip}, nil
	}
	return TestOutcome{Green: true}, nil
}

func (r *localRig) floorRuns() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, run := range r.packRuns {
		if strings.HasPrefix(run, "floor ") {
			n++
		}
	}
	return n
}

func (r *localRig) seedGreen(t *testing.T, commit string) {
	t.Helper()
	r.seedTiers(t, commit, "floor", "lint")
}

func (r *localRig) seedTiers(t *testing.T, commit string, names ...string) {
	t.Helper()
	tiers := make([]TierResult, len(names))
	for i, name := range names {
		tiers[i] = TierResult{Name: name, Green: true}
	}
	rec := VerdictRecord{Schema: LocalCISchema, Commit: commit, Profile: LocalCIProfile, Verdict: Green, Tiers: tiers}
	if err := r.ci.write(rec); err != nil {
		t.Fatal(err)
	}
}

func (r *localRig) unit(t *testing.T, n int, file string) DeliverableRecord {
	t.Helper()
	rec := r.f.console(t, n, "feat: unit "+strconv.Itoa(n), map[string]string{file: "package p" + strconv.Itoa(n) + "\n"})
	r.f.g.Git("update-ref", "refs/evolve/pr/"+strconv.Itoa(n), "pr-"+strconv.Itoa(n))
	if _, err := WriteRecord(WaveDir(r.root, ConsoleWave), rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (r *localRig) branchUnit(t *testing.T, n int, file string) DeliverableRecord {
	t.Helper()
	rec := r.f.console(t, n, "feat: branch unit "+strconv.Itoa(n), map[string]string{file: "package p" + strconv.Itoa(n) + "\n"})
	rec.Source, rec.PR, rec.Branch = SourceConsoleBranch, 0, "pr-"+strconv.Itoa(n)
	if _, err := WriteRecord(WaveDir(r.root, ConsoleWave), rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (r *localRig) mainHead(t *testing.T) string {
	t.Helper()
	return strings.TrimSpace(r.f.g.Git("rev-parse", "refs/heads/main"))
}

func (r *localRig) land(t *testing.T, refs ...int) (Outcome, error) {
	t.Helper()
	plan, err := r.train.Plan(context.Background(), refs)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return r.train.Land(context.Background(), plan)
}

func (r *localRig) record(t *testing.T, ref int) DeliverableRecord {
	t.Helper()
	rec, ok := FindConsoleRecord(r.root, ref)
	if !ok {
		t.Fatalf("no record for reference %d", ref)
	}
	return rec
}
