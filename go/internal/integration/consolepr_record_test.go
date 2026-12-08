package integration

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

func classBinder(class string) Binder {
	return func(ev Evidence) (AuditBinding, error) { return ClassBinding(ev, class, allPaths) }
}

func TestTrainRecordWritesTheRecordOfAPR(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	want := r.f.console(t, 6, "feat: a\n\nCloses-Inbox: item-a", map[string]string{"a.txt": "a\n"})
	r.f.g.Git("push", "-q", "origin", "pr-6:refs/pull/6/head")
	path, err := r.train.Record(context.Background(), 6, classBinder("docs-review"))
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if path != PRRecordPath(WaveDir(r.root, ConsoleWave), 6) {
		t.Errorf("path = %s", path)
	}
	got, ok := FindPRRecord(r.root, 6)
	if !ok || got.Cycle != 0 || got.Source != SourceConsolePR || got.Audit.Class != "docs-review" {
		t.Fatalf("record = %+v, %v", got, ok)
	}
	if len(got.Commits) != 1 || got.Commits[0].SHA != want.Commits[0].SHA || got.Commits[0].BaseSHA != r.f.base || got.Commits[0].PatchID != want.Commits[0].PatchID {
		t.Errorf("commits = %+v, want %+v", got.Commits, want.Commits)
	}
}

func TestTrainRecordFailsLoudly(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	ctx := context.Background()
	if _, err := r.train.Record(ctx, 8, classBinder("docs-review")); err == nil || !strings.Contains(err.Error(), "PR #8") {
		t.Errorf("a PR with no head: %v", err)
	}
	r.f.console(t, 9, "feat: a", map[string]string{"a.txt": "a\n"})
	r.f.g.Git("push", "-q", "origin", "pr-9:refs/pull/9/head")
	refuse := func(Evidence) (AuditBinding, error) { return AuditBinding{}, errors.New("no review") }
	if _, err := r.train.Record(ctx, 9, refuse); err == nil || !strings.Contains(err.Error(), "no review") {
		t.Errorf("a refused binding: %v", err)
	}
	r.f.g.Git("push", "-q", "origin", "main:refs/pull/10/head")
	if _, err := r.train.Record(ctx, 10, classBinder("docs-review")); err == nil || !strings.Contains(err.Error(), "no commits") {
		t.Errorf("a PR with no commits: %v", err)
	}
	bad := r.train
	bad.Composer.Repo.Git = func(context.Context, string, string, ...string) (string, error) { return "", errors.New("git down") }
	if _, err := bad.Record(ctx, 9, classBinder("docs-review")); err == nil {
		t.Error("a git failure was hidden")
	}
}

func TestTrainRecordReportsEachGitStepThatFails(t *testing.T) {
	t.Parallel()
	for _, verb := range []string{"rev-list", "rev-parse", "diff-tree", "patch-id", "diff"} {
		r := newTrainRig(t)
		r.f.console(t, 9, "feat: a", map[string]string{"a.txt": "a\n"})
		r.f.g.Git("push", "-q", "origin", "pr-9:refs/pull/9/head")
		real := r.train.Composer.Repo.Git
		r.train.Composer.Repo.Git = func(ctx context.Context, dir, in string, args ...string) (string, error) {
			if slices.Contains(args, verb) {
				return "", errors.New(verb + " failed")
			}
			return real(ctx, dir, in, args...)
		}
		if _, err := r.train.Record(context.Background(), 9, classBinder("docs-review")); err == nil || !strings.Contains(err.Error(), verb+" failed") {
			t.Errorf("%s: %v", verb, err)
		}
	}
}

func TestTrainRecordHandsTheBinderTheEvidenceOfThePR(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	rec := r.f.console(t, 6, "feat: a", map[string]string{"docs/a.md": "a\n", "b.go": "package b\n"})
	r.f.g.Git("push", "-q", "origin", "pr-6:refs/pull/6/head")
	var got Evidence
	spy := func(ev Evidence) (AuditBinding, error) {
		got = ev
		return ClassBinding(ev, "docs-review", allPaths)
	}
	if _, err := r.train.Record(context.Background(), 6, spy); err != nil {
		t.Fatal(err)
	}
	change, err := treestate.Between(context.Background(), sysexec.DefaultRunner, r.f.g.Dir, nil, r.f.base, rec.Commits[0].SHA)
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != r.f.base {
		t.Errorf("evidence base = %q, want the base %q of the first commit", got.Base, r.f.base)
	}
	if got.DiffSHA != change || !slices.Equal(got.Commits, []string{rec.Commits[0].SHA}) || !slices.Equal(got.Paths, []string{"b.go", "docs/a.md"}) {
		t.Errorf("evidence = %+v, want the digest of the PR diff, its commit and its paths", got)
	}
}

func TestTrainRecordRefusesAnAttestationOfAnotherChange(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	r.f.console(t, 6, "feat: a", map[string]string{"a.md": "a\n"})
	r.f.g.Git("push", "-q", "origin", "pr-6:refs/pull/6/head")
	wrong := func(ev Evidence) (AuditBinding, error) {
		if err := CoversChange(Digest([]byte("elsewhere")), ev.DiffSHA); err != nil {
			return AuditBinding{}, err
		}
		return AttestedBinding(ev, Digest([]byte("raw")))
	}
	_, err := r.train.Record(context.Background(), 6, wrong)
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.PR != 6 {
		t.Fatalf("Record = %v, want a refusal of PR 6", err)
	}
	if _, ok := FindPRRecord(r.root, 6); ok {
		t.Error("a refused binding left a record")
	}
}

func TestTrainRecordReportsAFailedPathListing(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	r.f.console(t, 9, "feat: a", map[string]string{"a.txt": "a\n"})
	r.f.g.Git("push", "-q", "origin", "pr-9:refs/pull/9/head")
	real := r.train.Composer.Repo.Git
	r.train.Composer.Repo.Git = func(ctx context.Context, dir, in string, args ...string) (string, error) {
		if slices.Contains(args, "-z") {
			return "", errors.New("listing failed")
		}
		return real(ctx, dir, in, args...)
	}
	if _, err := r.train.Record(context.Background(), 9, classBinder("docs-review")); err == nil || !strings.Contains(err.Error(), "listing failed") {
		t.Errorf("Record = %v, want the listing error", err)
	}
}

func recordRefusal(t *testing.T, r *trainRig, pr int) string {
	t.Helper()
	r.f.g.Git("push", "-q", "origin", "pr-"+strconv.Itoa(pr)+":refs/pull/"+strconv.Itoa(pr)+"/head")
	bound := false
	bind := func(Evidence) (AuditBinding, error) { bound = true; return AuditBinding{}, nil }
	_, err := r.train.Record(context.Background(), pr, bind)
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("Record = %v, want a Refusal", err)
	}
	if bound {
		t.Error("the binder ran on a PR that the train cannot compose")
	}
	return err.Error()
}

func TestTrainRecordRefusesAMergeCommitWithATypedNextStep(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	g := r.f.g
	g.Git("checkout", "-q", "-b", "side", r.f.base)
	g.Write("side.txt", "side\n")
	g.Git("add", ".")
	g.Git("commit", "-q", "-m", "side")
	side := strings.TrimSpace(g.Git("rev-parse", "HEAD"))
	g.Git("checkout", "-q", "-b", "pr-12", r.f.base)
	g.Write("own.txt", "own\n")
	g.Git("add", ".")
	g.Git("commit", "-q", "-m", "own")
	own := strings.TrimSpace(g.Git("rev-parse", "HEAD"))
	g.Git("merge", "-q", "--no-ff", "-m", "merge", "side")
	merge := strings.TrimSpace(g.Git("rev-parse", "HEAD"))
	want := "integration: PR #12 cannot record a review binding: commit " + merge[:7] + " is a merge of " + own[:7] + " and " + side[:7] + ", and the train composes a linear PR. Next: put the commits on a new branch from origin/main, open a PR, and run record-pr on it."
	if got := recordRefusal(t, r, 12); got != want {
		t.Errorf("refusal =\n%s\nwant\n%s", got, want)
	}
}

func TestTrainRecordRefusesAnEmptyCommitWithATypedNextStep(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	g := r.f.g
	g.Git("checkout", "-q", "-b", "pr-13", r.f.base)
	g.Git("commit", "-q", "--allow-empty", "-m", "nothing")
	empty := strings.TrimSpace(g.Git("rev-parse", "HEAD"))
	want := "integration: PR #13 cannot record a review binding: commit " + empty[:7] + " changes nothing. Next: put the other commits on a new branch from origin/main without it."
	if got := recordRefusal(t, r, 13); got != want {
		t.Errorf("refusal =\n%s\nwant\n%s", got, want)
	}
}

func TestTrainRecordRefusesAPRWithNoNetChange(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	g := r.f.g
	g.Git("checkout", "-q", "-b", "pr-14", r.f.base)
	g.Write("temp.txt", "t\n")
	g.Git("add", ".")
	g.Git("commit", "-q", "-m", "add")
	g.Git("rm", "-q", "temp.txt")
	g.Git("commit", "-q", "-m", "remove")
	want := "integration: PR #14 cannot record a review binding: its commits have no net change. Next: close the PR."
	if got := recordRefusal(t, r, 14); got != want {
		t.Errorf("refusal =\n%s\nwant\n%s", got, want)
	}
}

func TestGhHostHeadOID_RefusesEmptyOrFailedView(t *testing.T) {
	t.Parallel()
	empty := GhHost{CI: GhCI{Gh: func(context.Context, string, ...string) (string, int, error) {
		return `{"state":"OPEN"}` + "\n", 0, nil
	}}}
	if _, err := empty.HeadOID(context.Background(), 5); !errors.Is(err, errMissingHeadOID) {
		t.Errorf("empty headRefOid = %v, want %v", err, errMissingHeadOID)
	}
	failed := GhHost{CI: GhCI{Gh: func(context.Context, string, ...string) (string, int, error) { return "", 1, nil }}}
	if _, err := failed.HeadOID(context.Background(), 5); err == nil {
		t.Error("failed gh pr view returned nil error")
	}
}

func TestTrainRecordPropagatesHeadOIDErrorsAndWaitInterrupts(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	r.f.console(t, 6, "feat: a", map[string]string{"a.txt": "a\n"})
	r.f.g.Git("push", "-q", "origin", "pr-6:refs/pull/6/head")

	ghBoom := errors.New("gh down")
	r.host.headOIDErrs = map[int]error{6: ghBoom}
	if _, err := r.train.Record(context.Background(), 6, classBinder("docs-review")); !errors.Is(err, ghBoom) {
		t.Errorf("HeadOID error = %v, want %v", err, ghBoom)
	}

	r.host.headOIDErrs = nil
	r.host.headOIDs = map[int]string{6: strings.Repeat("f", 40)}
	r.train.PullRefWait = time.Second
	real := r.train.Composer.Repo.Git
	ctx, cancel := context.WithCancel(context.Background())
	r.train.Composer.Repo.Git = func(c context.Context, dir, in string, args ...string) (string, error) {
		out, err := real(c, dir, in, args...)
		if len(args) > 0 && args[0] == "rev-parse" && strings.Contains(strings.Join(args, " "), "refs/evolve/pr/6") {
			cancel()
		}
		return out, err
	}
	if _, err := r.train.Record(ctx, 6, classBinder("docs-review")); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled wait = %v, want context.Canceled", err)
	}

	refetchBoom := errors.New("refetch failed")
	fetches := 0
	r.train.Composer.Repo.Git = func(ctx context.Context, dir, in string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "fetch" && strings.Contains(strings.Join(args, " "), "refs/pull/6/head") {
			fetches++
			if fetches == 2 {
				return "", refetchBoom
			}
		}
		return real(ctx, dir, in, args...)
	}
	if _, err := r.train.Record(context.Background(), 6, classBinder("docs-review")); !errors.Is(err, refetchBoom) {
		t.Errorf("refetch error = %v, want %v", err, refetchBoom)
	}

	prHeadBoom := errors.New("prHead failed")
	r.train.Composer.Repo.Git = func(ctx context.Context, dir, in string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == "rev-parse" && strings.Contains(strings.Join(args, " "), "refs/evolve/pr/6") {
			return "", prHeadBoom
		}
		return real(ctx, dir, in, args...)
	}
	if _, err := r.train.Record(context.Background(), 6, classBinder("docs-review")); !errors.Is(err, prHeadBoom) {
		t.Errorf("prHead error = %v, want %v", err, prHeadBoom)
	}
}
