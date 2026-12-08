package integration

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func branchRecord(t *testing.T, f composeFixture, n int, branch string) DeliverableRecord {
	t.Helper()
	rec := f.console(t, n, "feat: branch unit", map[string]string{"unit.txt": "unit\n"})
	rec.Source, rec.PR, rec.Branch = SourceConsoleBranch, 0, branch
	return rec
}

func TestRecordEndsAtItsNewestCommitOnly(t *testing.T) {
	t.Parallel()
	rec := DeliverableRecord{Commits: []CommitIdentity{{SHA: "aaa"}, {SHA: "bbb"}}}

	if !rec.EndsAt("bbb") {
		t.Error("EndsAt(newest) = false, want true")
	}
	if rec.EndsAt("aaa") {
		t.Error("EndsAt(older commit) = true, want false: only the newest commit counts")
	}
	if (DeliverableRecord{}).EndsAt("") {
		t.Error("a record with no commits ends nowhere")
	}
}

func TestBranchRefIsStableNegativeAndDistinctFromAnyPRNumber(t *testing.T) {
	t.Parallel()
	a, b := BranchRef("cl/one"), BranchRef("cl/two")

	if a >= 0 || b >= 0 || a == b || a != BranchRef("cl/one") {
		t.Fatalf("BranchRef = %d, %d; want two stable, distinct, negative references", a, b)
	}
}

func TestBranchRecordPathKeepsABranchNameInsideTheDirectory(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	path := BranchRecordPath(dir, "cl/../escape")

	if filepath.Dir(path) != dir || !strings.HasPrefix(filepath.Base(path), "deliverable-branch-") || !strings.HasSuffix(path, ".json") {
		t.Fatalf("path = %s, want a deliverable-branch file inside %s", path, dir)
	}
	if BranchRecordPath(dir, "a/b") == BranchRecordPath(dir, "a-b") {
		t.Error("two branch names that slug alike must keep distinct paths")
	}
}

func TestBranchRecordValidatesTheKeyOfABranchUnit(t *testing.T) {
	t.Parallel()
	f := newComposeFixture(t)
	good := branchRecord(t, f, 3, "cl/unit")
	if err := good.Validate(); err != nil {
		t.Fatalf("a branch record must validate: %v", err)
	}
	cases := map[string]func(*DeliverableRecord){
		"branch": func(r *DeliverableRecord) { r.Branch = "  " },
		"pr":     func(r *DeliverableRecord) { r.PR = 5 },
		"cycle":  func(r *DeliverableRecord) { r.Cycle = 5 },
	}
	for want, mutate := range cases {
		rec := good
		mutate(&rec)
		if err := rec.Validate(); err == nil {
			t.Errorf("Validate with a bad %s = nil, want a refusal", want)
		}
	}
}

func TestBranchRecordIsKeyedLabelledAndOwnsItsComposedMessage(t *testing.T) {
	t.Parallel()
	f := newComposeFixture(t)
	rec := branchRecord(t, f, 3, "cl/unit")

	if !rec.Console() || rec.Ref() != BranchRef("cl/unit") || rec.Label() != "branch cl/unit" || rec.id() != "branch-cl/unit" {
		t.Errorf("identity = console %v ref %d label %q id %q", rec.Console(), rec.Ref(), rec.Label(), rec.id())
	}
	if rec.HeadRef() != "refs/heads/cl/unit" || (DeliverableRecord{Source: SourceConsolePR, PR: 9}).HeadRef() != "refs/evolve/pr/9" {
		t.Errorf("HeadRef = %q", rec.HeadRef())
	}
	msg, err := (Composer{Repo: f.repo}).message(context.Background(), rec)
	if err != nil || !strings.HasPrefix(msg, "evolve-branch cl/unit: integrate\n") || !strings.Contains(msg, "Source-Branch: cl/unit") || strings.Contains(msg, "Source-PR") {
		t.Fatalf("message = %q, %v", msg, err)
	}
	if !rec.OwnsMessage(msg) || rec.OwnsMessage("evolve-branch other: integrate\n\nSource-Branch: other\n") || HasSourceBranch(msg, "") {
		t.Error("a branch record owns only the commits that name its branch")
	}
}

func TestLocalLandingIsTheLandedLocalMarkOfARecord(t *testing.T) {
	t.Parallel()
	var mark LocalLanding = LocalLanding{Main: sha('a')}
	rec := DeliverableRecord{Landed: &mark}

	raw, err := json.Marshal(rec)

	if err != nil || !rec.LandedLocal() || !strings.Contains(string(raw), `"landed_local":{"main":"`+sha('a')+`"}`) {
		t.Fatalf("record json = %s, %v; want the mark under landed_local", raw, err)
	}
	if (DeliverableRecord{}).LandedLocal() {
		t.Error("a record with no mark has not landed")
	}
}

func TestEjectionOfABranchRecordIsLabelledByItsBranch(t *testing.T) {
	t.Parallel()
	f := newComposeFixture(t)
	rec := branchRecord(t, f, 3, "cl/unit")

	ej := ejectionOf(rec, CauseConflict)

	if ej.Ref() != rec.Ref() || ej.Label() != "branch cl/unit" || ej.Branch != "cl/unit" {
		t.Errorf("ejection = ref %d label %q branch %q", ej.Ref(), ej.Label(), ej.Branch)
	}
}

func TestFindConsoleRecordFindsAPRRecordAndABranchRecord(t *testing.T) {
	t.Parallel()
	host, prRec, branchRec := recordHostFixture(t, headStub{})

	pr, prOK := FindConsoleRecord(host.Root, 4)
	br, brOK := FindConsoleRecord(host.Root, branchRec.Ref())
	_, none := FindConsoleRecord(host.Root, -1)

	if !prOK || pr.PR != prRec.PR || !brOK || br.Branch != "cl/five" || none {
		t.Fatalf("pr %+v %v, branch %+v %v, none %v", pr, prOK, br, brOK, none)
	}
}

func recordBranchRig(t *testing.T) *localRig {
	t.Helper()
	r := newLocalRig(t)
	r.f.g.Git("checkout", "-q", "-b", "cl/unit", r.f.base)
	r.f.g.Write("unit.txt", "unit\n")
	r.f.g.Git("add", ".")
	r.f.g.Git("commit", "-q", "-m", "feat: unit")
	r.f.g.Git("checkout", "-q", "main")
	return r
}

func TestTrainRecordBranchWritesTheBranchKeyedRecord(t *testing.T) {
	t.Parallel()
	r := recordBranchRig(t)

	path, err := r.train.RecordBranch(context.Background(), "cl/unit", classBinder("docs-review"))

	if err != nil {
		t.Fatalf("RecordBranch: %v", err)
	}
	if path != BranchRecordPath(WaveDir(r.root, ConsoleWave), "cl/unit") {
		t.Errorf("path = %s", path)
	}
	got, ok := FindConsoleRecord(r.root, BranchRef("cl/unit"))
	tip := strings.TrimSpace(r.f.g.Git("rev-parse", "cl/unit"))
	if !ok || got.Source != SourceConsoleBranch || got.PR != 0 || got.Cycle != 0 || got.Audit.Class != "docs-review" || len(got.Commits) != 1 || got.Commits[0].SHA != tip || got.Commits[0].BaseSHA != r.f.base {
		t.Fatalf("record = %+v, %v; want a branch-keyed record of the commit %s on %s", got, ok, tip, r.f.base)
	}
}

func TestTrainRecordBranchRefusesAMergeCommit(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.f.g.Git("checkout", "-q", "-b", "cl/left", r.f.base)
	r.f.g.Write("left.txt", "l\n")
	r.f.g.Git("add", ".")
	r.f.g.Git("commit", "-q", "-m", "left")
	r.f.g.Git("checkout", "-q", "-b", "cl/merged", r.f.base)
	r.f.g.Write("right.txt", "r\n")
	r.f.g.Git("add", ".")
	r.f.g.Git("commit", "-q", "-m", "right")
	r.f.g.Git("merge", "-q", "--no-ff", "-m", "merge", "cl/left")
	r.f.g.Git("checkout", "-q", "main")

	_, err := r.train.RecordBranch(context.Background(), "cl/merged", classBinder("docs-review"))

	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Branch != "cl/merged" || !strings.Contains(refusal.Reason, "is a merge of") || !strings.Contains(refusal.Reason, "record --branch") {
		t.Fatalf("RecordBranch = %v, want the merge-commit refusal that names the branch", err)
	}
	if _, ok := FindConsoleRecord(r.root, BranchRef("cl/merged")); ok {
		t.Error("a refused branch left a record")
	}
}

func TestTrainRecordBranchRefusesACommitThatChangesNothingAndABranchWithNoCommits(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.f.g.Git("checkout", "-q", "-b", "cl/empty", r.f.base)
	r.f.g.Git("commit", "-q", "--allow-empty", "-m", "nothing")
	r.f.g.Git("checkout", "-q", "main")
	r.f.g.Git("branch", "cl/same", "main")

	_, emptyErr := r.train.RecordBranch(context.Background(), "cl/empty", classBinder("docs-review"))
	_, noneErr := r.train.RecordBranch(context.Background(), "cl/same", classBinder("docs-review"))
	_, absentErr := r.train.RecordBranch(context.Background(), "cl/absent", classBinder("docs-review"))

	var refusal *Refusal
	if !errors.As(emptyErr, &refusal) || refusal.Branch != "cl/empty" || !strings.Contains(refusal.Reason, "changes nothing") || !strings.Contains(refusal.Reason, "from main") {
		t.Errorf("empty commit: %v", emptyErr)
	}
	if noneErr == nil || errors.As(noneErr, &refusal) {
		t.Errorf("no commits: %v, want a plain failure of the listing", noneErr)
	}
	var gitErr *GitError
	if !errors.As(absentErr, &gitErr) {
		t.Errorf("absent branch: %v, want the failure of git rev-list", absentErr)
	}
}

func TestTrainRecordBranchRefusesAChangeWithNoNetDiffAndABindingThatFails(t *testing.T) {
	t.Parallel()
	r := recordBranchRig(t)
	r.f.g.Git("checkout", "-q", "-b", "cl/revert", "cl/unit")
	r.f.g.Git("revert", "--no-edit", "HEAD")
	r.f.g.Git("checkout", "-q", "main")

	_, netErr := r.train.RecordBranch(context.Background(), "cl/revert", classBinder("docs-review"))
	_, bindErr := r.train.RecordBranch(context.Background(), "cl/unit", func(Evidence) (AuditBinding, error) { return AuditBinding{}, errors.New("no review") })

	var netRefusal, bindRefusal *Refusal
	if !errors.As(netErr, &netRefusal) || !strings.Contains(netRefusal.Reason, "no net change") {
		t.Errorf("no net diff: %v", netErr)
	}
	if !errors.As(bindErr, &bindRefusal) || bindRefusal.Branch != "cl/unit" || !strings.Contains(bindRefusal.Reason, "no review") {
		t.Errorf("binding failure: %v", bindErr)
	}
}

func TestTrainRecordBranchFailsWhenTheChangeCannotBeRead(t *testing.T) {
	t.Parallel()
	r := recordBranchRig(t)
	boom := errors.New("git diff is down")
	real := r.train.Composer.Repo.Git
	r.train.Composer.Repo.Git = func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if slices.Contains(args, "diff") {
			return "", boom
		}
		return real(ctx, dir, stdin, args...)
	}

	_, err := r.train.RecordBranch(context.Background(), "cl/unit", classBinder("docs-review"))

	if !errors.Is(err, boom) {
		t.Fatalf("RecordBranch = %v, want the failure to read the change", err)
	}
	if _, ok := FindConsoleRecord(r.root, BranchRef("cl/unit")); ok {
		t.Error("a failed record left a record")
	}
}

func TestTrainRecordBranchFailsWhenMainCannotBeCopied(t *testing.T) {
	t.Parallel()
	r := recordBranchRig(t)
	r.f.g.Git("branch", "-m", "main", "trunk")

	_, err := r.train.RecordBranch(context.Background(), "cl/unit", classBinder("docs-review"))

	var gitErr *GitError
	if !errors.As(err, &gitErr) {
		t.Fatalf("RecordBranch = %v, want the failure of git to read local main", err)
	}
	if _, ok := FindConsoleRecord(r.root, BranchRef("cl/unit")); ok {
		t.Error("a failed record left a record")
	}
}

func TestLocalSyncFailsWhenTheRefCannotBeWritten(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.f.g.Git("update-ref", refMain+"/x", r.f.base)

	err := r.train.Sync.Sync(context.Background(), nil)

	var gitErr *GitError
	if !errors.As(err, &gitErr) {
		t.Fatalf("LocalSync.Sync = %v, want the failure of git update-ref", err)
	}
}
