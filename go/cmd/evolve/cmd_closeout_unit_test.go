package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/recoveryretro"
)

const (
	localPlanePolicy = `{"integration":{"main_source":"local"}}`
	retroPairID      = "cycle-9-judgment-plan-review"
)

type localPlane struct {
	*gittest.Repo
	base string
}

func newLocalPlane(t *testing.T) localPlane {
	t.Helper()
	r := gittest.Fixture(t)
	r.Write(".gitignore", ".evolve/\n")
	r.Write("README.md", "plane\n")
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", "base")
	r.Write(".evolve/policy.json", localPlanePolicy)
	if err := mainsource.SetHubDeclaration(context.Background(), mainsource.SysGit(), r.Dir, "local"); err != nil {
		t.Fatal(err)
	}
	r.Git("remote", "add", "origin", filepath.Join(t.TempDir(), "absent.git"))
	return localPlane{Repo: r, base: strings.TrimSpace(r.Git("rev-parse", "refs/heads/main"))}
}

func (p localPlane) pendDossier(t *testing.T, cycle int) {
	t.Helper()
	d := &dossier.Dossier{Cycle: cycle, Goal: "pending closeout", FinalVerdict: dossier.VerdictPass,
		Phases: []dossier.PhaseRecord{{Name: "build", Verdict: dossier.VerdictPass}}}
	if err := dossier.Write(d, dossier.PendingDir(p.Dir), false); err != nil {
		t.Fatal(err)
	}
}

func (p localPlane) pendRetrospective(t *testing.T) {
	t.Helper()
	dir := recoveryretro.PendingDir(p.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".md", ".yaml"} {
		if err := os.WriteFile(filepath.Join(dir, retroPairID+ext), []byte("lesson"+ext+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func (p localPlane) publish(t *testing.T) string {
	t.Helper()
	var warn strings.Builder
	publishPendingDossiers(p.Dir, &warn)
	return warn.String()
}

func (p localPlane) mainOf(t *testing.T) mainsource.Main {
	t.Helper()
	main, err := mainsource.Resolve(context.Background(), p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return main
}

func (p localPlane) publishAt(t *testing.T, now time.Time) string {
	t.Helper()
	var warn strings.Builder
	if _, err := publishCloseoutUnit(productionIntegrationEnv(p.Dir, now), p.mainOf(t), &warn); err != nil {
		t.Fatalf("publish at %s: %v (warn %q)", now, err, warn.String())
	}
	return warn.String()
}

func (p localPlane) landUnit(t *testing.T, branch string) {
	t.Helper()
	rec, _ := p.unitRecord(branch)
	rec.Landed = &integration.LocalLanding{Main: p.base}
	if _, err := integration.WriteRecord(integration.WaveDir(p.Dir, integration.ConsoleWave), rec); err != nil {
		t.Fatal(err)
	}
}

func (p localPlane) unitBranches() []string {
	out := strings.TrimSpace(p.Git("for-each-ref", "--format=%(refname:short)", "refs/heads/bookkeeping/"))
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func (p localPlane) onlyUnit(t *testing.T) string {
	t.Helper()
	units := p.unitBranches()
	if len(units) == 0 {
		t.Fatal("no closeout unit branch exists")
	}
	return units[0]
}

func (p localPlane) unitRecord(branch string) (integration.DeliverableRecord, bool) {
	return integration.FindConsoleRecord(p.Dir, integration.BranchRef(branch))
}

func (p localPlane) pendingCount(t *testing.T) int {
	t.Helper()
	n := 0
	for _, dir := range []string{dossier.PendingDir(p.Dir), recoveryretro.PendingDir(p.Dir)} {
		entries, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		n += len(entries)
	}
	return n
}

func TestCloseoutPublishAtLocalLeavesThePlaneUntouched(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)

	warn := p.publish(t)

	if got := strings.TrimSpace(p.Git("rev-parse", "refs/heads/main")); got != p.base {
		t.Fatalf("main moved from %s to %s; the publish must leave the plane alone (warn %q)", p.base, got, warn)
	}
	if status := p.Git("status", "--porcelain"); status != "" {
		t.Errorf("the plane tree changed: %q", status)
	}
	if _, err := os.Stat(filepath.Join(p.Dir, dossier.Home, "cycle-7.json")); err == nil {
		t.Error("the publish wrote the pair into the plane tree")
	}
	if n := p.pendingCount(t); n != 0 {
		t.Errorf("%d pending files remain; a published pair is cleared (warn %q)", n, warn)
	}
	if refs := p.Git("for-each-ref", "refs/remotes/"); refs != "" {
		t.Errorf("the publish read the remote: %q", refs)
	}
	if got := p.unitBranches(); len(got) != 1 {
		t.Fatalf("unit branches = %v, want exactly one (warn %q)", got, warn)
	}
}

func TestCloseoutCommitLandsAsBookkeepingUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.pendRetrospective(t)

	warn := p.publish(t)

	units := p.unitBranches()
	if len(units) != 1 || !strings.HasPrefix(units[0], "bookkeeping/closeout-") {
		t.Fatalf("unit branches = %v, want one bookkeeping/closeout-<time> (warn %q)", units, warn)
	}
	unit := units[0]
	if parent := strings.TrimSpace(p.Git("merge-base", unit, "refs/heads/main")); parent != p.base {
		t.Errorf("the unit starts at %s, want main %s", parent, p.base)
	}
	subjects := strings.Split(strings.TrimSpace(p.Git("log", "--reverse", "--format=%s", p.base+".."+unit)), "\n")
	if len(subjects) != 2 || subjects[0] != "dossier: cycle-7 closeout" || subjects[1] != "retrospective: "+retroPairID {
		t.Fatalf("unit subjects = %q, want one commit per pair", subjects)
	}
	rec, ok := p.unitRecord(unit)
	if !ok || rec.Source != integration.SourceConsoleBranch || rec.Audit.Class != closeoutClass || len(rec.Commits) != 2 {
		t.Fatalf("record = %+v, %v; want a branch record of class %s over the two commits", rec, ok, closeoutClass)
	}
	if tip := strings.TrimSpace(p.Git("rev-parse", unit)); rec.Commits[len(rec.Commits)-1].SHA != tip {
		t.Errorf("the record ends at %s, want the unit tip %s", rec.Commits[len(rec.Commits)-1].SHA, tip)
	}
}

func TestCloseoutPublishAppendsToTheOpenUnitAndNeverDuplicatesAPair(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.publish(t)
	unit := p.onlyUnit(t)
	p.pendDossier(t, 8)
	p.pendDossier(t, 7)

	warn := p.publish(t)

	if got := p.unitBranches(); len(got) != 1 || got[0] != unit {
		t.Fatalf("unit branches = %v, want the open unit %s only (warn %q)", got, unit, warn)
	}
	if n := strings.Count(strings.TrimSpace(p.Git("log", "--format=%s", p.base+".."+unit)), "\n") + 1; n != 2 {
		t.Errorf("the unit holds %d commits, want 2: cycle 8 appended and cycle 7 not added again", n)
	}
	if rec, _ := p.unitRecord(unit); len(rec.Commits) != 2 {
		t.Errorf("the record holds %d commits, want 2", len(rec.Commits))
	}
	if n := p.pendingCount(t); n != 0 {
		t.Errorf("%d pending files remain, want 0: a pair the unit holds is cleared", n)
	}
}

func TestCloseoutPublishStartsANewUnitWhenTheOpenUnitLanded(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	p.pendDossier(t, 7)
	p.publishAt(t, now)
	landed := p.onlyUnit(t)
	landedTip := strings.TrimSpace(p.Git("rev-parse", landed))
	p.landUnit(t, landed)
	p.pendDossier(t, 8)

	warn := p.publishAt(t, now)

	got := p.unitBranches()
	if len(got) != 2 {
		t.Fatalf("unit branches = %v, want a second unit after the first landed (warn %q)", got, warn)
	}
	if now := strings.TrimSpace(p.Git("rev-parse", landed)); now != landedTip {
		t.Errorf("the landed unit moved from %s to %s", landedTip, now)
	}
	for _, branch := range got {
		if branch != landed && !strings.Contains(p.Git("log", "--format=%s", "-1", branch), "8") {
			t.Errorf("the new unit %s does not hold cycle 8", branch)
		}
	}
}

func TestCloseoutUnitBranchesStayDistinctWithinOneSecond(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	plain := closeoutBranchPrefix + now.Format(closeoutTimeLayout)
	for cycle := 7; cycle <= 9; cycle++ {
		p.pendDossier(t, cycle)
		p.publishAt(t, now)
		for _, branch := range p.unitBranches() {
			p.landUnit(t, branch)
		}
	}

	got := p.unitBranches()
	want := []string{plain, plain + "-2", plain + "-3"}
	if !slices.Equal(got, want) {
		t.Fatalf("unit branches = %v, want %v", got, want)
	}
	for _, branch := range got {
		if !onlyBookkeepingPaths(strings.Fields(p.Git("diff", "--name-only", p.base, branch))) {
			t.Errorf("%s holds a path outside the bookkeeping homes", branch)
		}
	}
}

func TestCloseoutUnitBranchNameFollowsTheEnvClock(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	now := time.Date(2026, 12, 2, 10, 0, 7, 0, time.UTC)
	p.pendDossier(t, 7)

	p.publishAt(t, now)

	if got, want := p.onlyUnit(t), closeoutBranchPrefix+"20261202T100007Z"; got != want {
		t.Errorf("unit = %s, want %s", got, want)
	}
}

func TestCloseoutPublishRefusesAPairThatDiffersFromTheOneAlreadyHeld(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.publish(t)
	unit := p.onlyUnit(t)
	tip := strings.TrimSpace(p.Git("rev-parse", unit))
	dir := dossier.PendingDir(p.Dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p.pendDossier(t, 7)
	changed := &dossier.Dossier{Cycle: 7, Goal: "another goal", FinalVerdict: dossier.VerdictPass,
		Phases: []dossier.PhaseRecord{{Name: "build", Verdict: dossier.VerdictPass}}}
	if err := dossier.Write(changed, dir, false); err != nil {
		t.Fatal(err)
	}

	warn := p.publish(t)

	if got := strings.TrimSpace(p.Git("rev-parse", unit)); got != tip {
		t.Errorf("the unit moved to %s, want it kept at %s", got, tip)
	}
	if p.pendingCount(t) == 0 || !strings.Contains(warn, "cycle-7") {
		t.Errorf("a refused pair must stay pending and be named; pending=%d warn=%q", p.pendingCount(t), warn)
	}
}

func TestCloseoutPublishRefusesAHalfHeldPairAndStillPublishesTheOthers(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.pendDossier(t, 8)
	pair, err := dossier.LoadPending(p.Dir, 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(pair.Files) < 2 {
		t.Fatalf("the pair holds %d files, want at least 2", len(pair.Files))
	}
	p.Write(pair.Files[0].Path, string(pair.Files[0].Data))
	p.Git("add", "--", pair.Files[0].Path)
	p.Git("commit", "-q", "-m", "one half of cycle 7 already in main")
	main := strings.TrimSpace(p.Git("rev-parse", "refs/heads/main"))

	warn := p.publish(t)

	units := p.unitBranches()
	if len(units) != 1 {
		t.Fatalf("unit branches = %v, want one for the pair that publishes (warn %q)", units, warn)
	}
	subjects := strings.TrimSpace(p.Git("log", "--format=%s", main+".."+units[0]))
	if subjects != "dossier: cycle-8 closeout" {
		t.Errorf("unit subjects = %q, want only cycle 8; the half-held cycle 7 must not be committed as a partial duplicate", subjects)
	}
	if _, err := dossier.LoadPending(p.Dir, 7); err != nil {
		t.Errorf("cycle 7 must stay pending: %v", err)
	}
	if _, err := dossier.LoadPending(p.Dir, 8); err == nil {
		t.Error("cycle 8 published, so its pending copy must be cleared")
	}
	if !strings.Contains(warn, "cycle-7") || !strings.Contains(warn, "the unit holds half of the pair") {
		t.Errorf("the warn line must name cycle-7 and the half-held refusal: %q", warn)
	}
}

func TestDossierPublishVerbAtLocalPublishesIntoTheCloseoutUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	var stdout, stderr strings.Builder

	rc := runDossierPublish([]string{"--project-root", p.Dir}, &stdout, &stderr)

	if rc != 0 || !strings.Contains(stdout.String(), "1 pairs published into the closeout unit") {
		t.Fatalf("rc=%d stdout=%q stderr=%q", rc, stdout.String(), stderr.String())
	}
	if got := strings.TrimSpace(p.Git("rev-parse", "refs/heads/main")); got != p.base {
		t.Errorf("main moved to %s", got)
	}
	if len(p.unitBranches()) != 1 {
		t.Errorf("unit branches = %v, want one", p.unitBranches())
	}
}

func TestBookkeepingClassCoversOnlyCloseoutPaths(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		paths []string
		want  bool
	}{
		"a dossier pair":        {[]string{dossier.Home + "/cycle-1.json", dossier.Home + "/cycle-1.md"}, true},
		"a retrospective":       {[]string{recoveryretro.DocsHome + "/x.md"}, true},
		"an inbox item":         {[]string{".evolve/inbox/item.json"}, false},
		"a dossier and code":    {[]string{dossier.Home + "/cycle-1.json", "go/main.go"}, false},
		"a path outside":        {[]string{"docs/readme.md"}, false},
		"a sibling of the home": {[]string{dossier.Home + "-extra/cycle-1.json"}, false},
		"no path":               {nil, false},
	}
	for name, c := range cases {
		if got := onlyBookkeepingPaths(c.paths); got != c.want {
			t.Errorf("%s: covered = %v, want %v", name, got, c.want)
		}
	}
	if _, err := closeoutBinder(integration.Evidence{Commits: []string{"a"}, Paths: []string{".evolve/inbox/item.json"}}); err == nil {
		t.Error("the binder bound an inbox path")
	}
}

func (p localPlane) recordFile(t *testing.T, branch string) string {
	t.Helper()
	for _, l := range integration.ListRecords(p.Dir).Listed {
		if l.Record.Source == integration.SourceConsoleBranch && l.Record.Branch == branch {
			return l.Path
		}
	}
	t.Fatalf("no record file for %s", branch)
	return ""
}

func (p localPlane) commitPairOnMain(t *testing.T, cycle int) {
	t.Helper()
	pair, err := dossier.LoadPending(p.Dir, cycle)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range pair.Files {
		p.Write(f.Path, string(f.Data))
		p.Git("add", "--", f.Path)
	}
	p.Git("commit", "-q", "-m", pair.Subject)
}

func TestCloseoutPublishDoesNotCommitAPairThatMainAlreadyHolds(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.publish(t)
	unit := p.onlyUnit(t)
	tip := strings.TrimSpace(p.Git("rev-parse", unit))
	p.pendDossier(t, 8)
	p.commitPairOnMain(t, 8)

	warn := p.publish(t)

	if got := strings.TrimSpace(p.Git("rev-parse", unit)); got != tip {
		t.Errorf("the unit moved from %s to %s: a pair main holds is committed again (warn %q)", tip, got, warn)
	}
	if n := p.pendingCount(t); n != 0 {
		t.Errorf("%d pending files remain, want 0: a pair main holds is cleared", n)
	}
}

func TestCloseoutPublishRecordsAnOpenUnitWhoseRecordIsMissing(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.publish(t)
	unit := p.onlyUnit(t)
	if err := os.Remove(p.recordFile(t, unit)); err != nil {
		t.Fatal(err)
	}
	p.pendDossier(t, 7)

	warn := p.publish(t)

	rec, ok := p.unitRecord(unit)
	tip := strings.TrimSpace(p.Git("rev-parse", unit))
	if !ok || rec.Commits[len(rec.Commits)-1].SHA != tip {
		t.Errorf("record = %+v, %v; want a record that ends at the unit tip %s (warn %q)", rec, ok, tip, warn)
	}
}

func TestCloseoutPublishLeavesTheRecordAloneWhenItAlreadyEndsAtTheTip(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.publish(t)
	file := p.recordFile(t, p.onlyUnit(t))
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
	p.pendDossier(t, 7)

	p.publish(t)

	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(past) {
		t.Errorf("the record was rewritten (mtime %s): a record that ends at the tip is kept as it is", info.ModTime())
	}
}

func TestCloseoutPublishStartsANewUnitWhenMainAlreadyHoldsTheOpenUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	p.pendDossier(t, 7)
	p.publishAt(t, now)
	unit := p.onlyUnit(t)
	p.Git("update-ref", "refs/heads/main", unit)
	p.pendDossier(t, 8)

	warn := p.publishAt(t, now)

	got := p.unitBranches()
	if len(got) != 2 {
		t.Fatalf("unit branches = %v, want a second unit once main holds the first (warn %q)", got, warn)
	}
	for _, branch := range got {
		if branch != unit && !strings.Contains(p.Git("log", "--format=%s", "-1", branch), "8") {
			t.Errorf("the new unit %s does not hold cycle 8", branch)
		}
	}
}

func TestCloseoutPublishAtLocalWritesNoGitHubCall(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	var gh []string
	env := productionIntegrationEnv(p.Dir, time.Now())
	env.Gh = func(_ context.Context, _ string, args ...string) (string, int, error) {
		gh = append(gh, strings.Join(args, " "))
		return "", 0, nil
	}
	if _, err := publishCloseoutUnit(env, p.mainOf(t), io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(gh) != 0 {
		t.Errorf("the publish called gh: %v", gh)
	}
}

func (p localPlane) publishVerb(t *testing.T) (int, string, string) {
	t.Helper()
	var stdout, stderr strings.Builder
	rc := runDossierPublish([]string{"--project-root", p.Dir}, &stdout, &stderr)
	return rc, stdout.String(), stderr.String()
}

func (p localPlane) holdHalfOnMain(t *testing.T, cycle int) {
	t.Helper()
	pair, err := dossier.LoadPending(p.Dir, cycle)
	if err != nil {
		t.Fatal(err)
	}
	p.Write(pair.Files[0].Path, string(pair.Files[0].Data))
	p.Git("add", "--", pair.Files[0].Path)
	p.Git("commit", "-q", "-m", "one half of the pair already in main")
}

func TestDossierPublishVerbAtLocalExitsNonZeroAndNamesARefusedPair(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.pendDossier(t, 8)
	p.holdHalfOnMain(t, 7)

	rc, stdout, stderr := p.publishVerb(t)

	if rc != 2 || !strings.Contains(stderr, "cycle-7") {
		t.Errorf("rc=%d stderr=%q, want exit 2 naming the refused cycle-7", rc, stderr)
	}
	if !strings.Contains(stdout, "1 pairs published into the closeout unit") {
		t.Errorf("stdout=%q, want the pass to publish cycle 8 past the refused pair", stdout)
	}
	if _, err := dossier.LoadPending(p.Dir, 8); err == nil {
		t.Error("cycle 8 published, so its pending copy must be cleared")
	}
}

func TestDossierPublishVerbAtLocalExitsNonZeroForAnUnreadablePendingPair(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.pendDossier(t, 8)
	p.pendRetrospective(t)
	if err := os.WriteFile(filepath.Join(dossier.PendingDir(p.Dir), "cycle-7.json"), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	retroMd := filepath.Join(recoveryretro.PendingDir(p.Dir), retroPairID+".md")
	if err := os.Remove(retroMd); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(p.Dir, "README.md"), retroMd); err != nil {
		t.Fatal(err)
	}

	rc, stdout, stderr := p.publishVerb(t)

	if rc != 2 || !strings.Contains(stderr, "cycle-7") || !strings.Contains(stderr, retroPairID) {
		t.Errorf("rc=%d stderr=%q, want exit 2 naming cycle-7 and %s", rc, stderr, retroPairID)
	}
	if !strings.Contains(stdout, "1 pairs published into the closeout unit") {
		t.Errorf("stdout=%q, want cycle 8 published past the unreadable pairs", stdout)
	}
}

func TestCloseoutPublishWithNoOpenUnitAndOnlyAHeldPairCreatesNoUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.commitPairOnMain(t, 7)

	warn := p.publishAt(t, time.Now())

	if got := p.unitBranches(); len(got) != 0 {
		t.Errorf("unit branches = %v, want none: main already holds the only pair (warn %q)", got, warn)
	}
	if n := p.pendingCount(t); n != 0 {
		t.Errorf("%d pending files remain, want 0: a pair main holds is cleared", n)
	}
	if got := integration.ListRecords(p.Dir).Listed; len(got) != 0 {
		t.Errorf("records = %v, want none", got)
	}
}

func TestCloseoutPublishWithNoOpenUnitAndOnlyARefusedPairCreatesNoUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.holdHalfOnMain(t, 7)

	_, err := publishCloseoutUnit(productionIntegrationEnv(p.Dir, time.Now()), p.mainOf(t), io.Discard)

	if err != nil {
		t.Errorf("a refused pair is reported by the pass, not as an error: %v", err)
	}
	if got := p.unitBranches(); len(got) != 0 {
		t.Errorf("unit branches = %v, want none: the only pair was refused", got)
	}
	if n := p.pendingCount(t); n == 0 {
		t.Error("a refused pair must stay pending")
	}
}

func TestCloseoutPublishKeepsThePairsPendingWhenTheUnitCannotBeRecorded(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.blockUnitRecords(t)

	_, err := publishCloseoutUnit(productionIntegrationEnv(p.Dir, time.Now()), p.mainOf(t), io.Discard)

	if err == nil {
		t.Fatal("the pass reported success though the unit record could not be written")
	}
	if n := p.pendingCount(t); n == 0 {
		t.Error("the pending copies were cleared before the unit settled; a failed settle must leave them pending")
	}
}

func (p localPlane) blockUnitRecords(t *testing.T) {
	t.Helper()
	waves := filepath.Dir(integration.WaveDir(p.Dir, integration.ConsoleWave))
	if err := os.MkdirAll(waves, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.WaveDir(p.Dir, integration.ConsoleWave), []byte("blocks the record directory"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDossierPublishVerbAtLocalExitsNonZeroWhenTheUnitCannotBeRecorded(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.blockUnitRecords(t)

	rc, _, stderr := p.publishVerb(t)

	if rc != 2 || !strings.Contains(stderr, "dossier publish:") {
		t.Errorf("rc=%d stderr=%q, want exit 2 with the failure", rc, stderr)
	}
	if n := p.pendingCount(t); n == 0 {
		t.Error("the pair must stay pending")
	}
}

func TestPublishPendingDossiersAtLocalWarnsWhenTheUnitCannotBeRecordedAndKeepsThePairs(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	p.pendDossier(t, 7)
	p.blockUnitRecords(t)

	warn := p.publish(t)

	if !strings.Contains(warn, "closeout unit:") || !strings.Contains(warn, "stay pending") {
		t.Errorf("warn = %q, want the closeout unit failure named", warn)
	}
	if n := p.pendingCount(t); n == 0 {
		t.Error("the pair must stay pending")
	}
}

func TestCloseoutPublishAppendsToTheNewestOpenUnit(t *testing.T) {
	t.Parallel()
	p := newLocalPlane(t)
	older := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	p.pendDossier(t, 7)
	p.publishAt(t, older)
	olderUnit := p.onlyUnit(t)
	olderTip := strings.TrimSpace(p.Git("rev-parse", olderUnit))
	newerUnit := closeoutBranchPrefix + older.Add(time.Minute).Format(closeoutTimeLayout)
	p.Git("update-ref", "refs/heads/"+newerUnit, olderTip)
	p.pendDossier(t, 8)

	warn := p.publishAt(t, older.Add(2*time.Minute))

	if got := strings.TrimSpace(p.Git("rev-parse", olderUnit)); got != olderTip {
		t.Errorf("the older unit moved from %s to %s (warn %q)", olderTip, got, warn)
	}
	if got := strings.TrimSpace(p.Git("log", "--format=%s", "-1", newerUnit)); got != "dossier: cycle-8 closeout" {
		t.Errorf("the newer unit tip is %q, want cycle 8 appended to the newest open unit (warn %q)", got, warn)
	}
}
