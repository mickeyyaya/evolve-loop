package core

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/explanationdocs"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

func floorRepo(t *testing.T) (*gittest.Repo, string) {
	t.Helper()
	repo := gittest.Fixture(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "a.go"), "package p\n\nfunc a() {}\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "base")
	return repo, repo.Git("rev-parse", "HEAD")
}

func floorRoot(t *testing.T, policyJSON string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".evolve", "policy.json"), policyJSON)
	return root
}

func floorInput(t *testing.T, root string, repo *gittest.Repo, base string) ReviewInput {
	t.Helper()
	return ReviewInput{Phase: string(PhaseBuild), ProjectRoot: root, Worktree: repo.Dir, WorktreeBaseSHA: base}
}

func TestCommentFloorFailures_ACommittedBuildIsJudgedAgainstItsBase(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "a.go"), "package p\n\n// restates the helper.\nfunc a() {}\n")
	repo.Git("commit", "-q", "-am", "build")

	failures := commentFloorFailures(context.Background(), floorInput(t, floorRoot(t, `{"comment_floor":{"stage":"enforce"}}`), repo, base))

	if len(failures) != 1 || !strings.Contains(failures[0], "go/p/a.go: // restates the helper.") {
		t.Fatalf("a committed build's added comment must be named: %v", failures)
	}
}

func TestCommentFloorFailures_WithoutAPolicyBlockItOnlyShadows(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "a.go"), "package p\n\n// restates the helper.\nfunc a() {}\n")

	if failures := commentFloorFailures(context.Background(), floorInput(t, t.TempDir(), repo, base)); failures != nil {
		t.Fatalf("with no comment_floor block the floor shadows, got failures %v", failures)
	}
}

func TestCommentFloorFailures_ANewFilesPackageDocIsNotAdded(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "q", "q.go"), "// Package q holds the fixture for the floor.\npackage q\n")

	if failures := commentFloorFailures(context.Background(), floorInput(t, floorRoot(t, `{"comment_floor":{"stage":"enforce"}}`), repo, base)); failures != nil {
		t.Fatalf("a new file's package doc is spared, got %v", failures)
	}
}

func TestCommentFloorFailures_AnAdoptedAncestorsArchivedPredicatesAddNoComment(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "acs", "cycle42", "predicates_test.go"), "package cycle42\n\n// Cycle 42 pins the retry budget.\nfunc TestPredicate() {}\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "the failed ancestor's snapshot")
	archived, err := explanationdocs.ArchiveSupersededPredicatePackages(context.Background(), repo.Dir, base, func([]string) []string { return []string{"go/acs/cycle42"} })
	if err != nil || len(archived) != 1 {
		t.Fatalf("archive = %v, %v; want the ancestor's package archived", archived, err)
	}

	failures := commentFloorFailures(context.Background(), floorInput(t, floorRoot(t, `{"comment_floor":{"stage":"enforce"}}`), repo, base))

	if failures != nil {
		t.Fatalf("the archived predicates under %s are records, not the build's comments: %v", archived[0], failures)
	}
}

func TestCommentFloorFailures_AnUnreadableDiffFailsOpen(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	if err := os.MkdirAll(filepath.Join(repo.Dir, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repo.Dir, "d"), filepath.Join(repo.Dir, "go", "p", "dir.go")); err != nil {
		t.Fatal(err)
	}

	if failures := commentFloorFailures(context.Background(), floorInput(t, floorRoot(t, `{"comment_floor":{"stage":"enforce"}}`), repo, base)); failures != nil {
		t.Fatalf("an unreadable diff fails open with a WARN, got %v", failures)
	}
}

func TestCommentFloorStage_AnUnknownWordFailsClosedToEnforce(t *testing.T) {
	t.Parallel()

	for word, want := range map[string]config.Stage{"enforce": config.StageEnforce, " enforce ": config.StageEnforce, "shadow": config.StageShadow, "off": config.StageOff, "enforced": config.StageEnforce, "Enforce": config.StageEnforce} {
		if got := commentFloorStage(floorRoot(t, `{"comment_floor":{"stage":"`+word+`"}}`), io.Discard); got != want {
			t.Errorf("stage %q = %s, want %s", word, got, want)
		}
	}
	if got := commentFloorStage("", io.Discard); got != config.StageShadow {
		t.Errorf("no project root = %s, want the compiled default shadow", got)
	}
}

func TestCommentFloorStages_ABadWordGivesBothKeysTheSameResult(t *testing.T) {
	t.Parallel()

	for _, word := range []string{"bogus", "enforced", "Enforce"} {
		var commentWarn, historyWarn strings.Builder
		comment := commentFloorStage(floorRoot(t, `{"comment_floor":{"stage":"`+word+`"}}`), &commentWarn)
		history := historyFloorStage(floorRoot(t, `{"comment_floor":{"history_stage":"`+word+`"}}`), &historyWarn)
		if comment != config.StageEnforce || history != comment {
			t.Errorf("word %q: comment stage %s, history stage %s, want both enforce", word, comment, history)
		}
		if !strings.Contains(commentWarn.String(), "[policy] WARN") || !strings.Contains(historyWarn.String(), "[policy] WARN") {
			t.Errorf("word %q: warnings %q and %q, want the policy refusal on both", word, commentWarn.String(), historyWarn.String())
		}
	}
}

func TestWorktreeGit_CarriesGitsOwnErrorInsteadOfPrintingIt(t *testing.T) {
	t.Parallel()

	repo, _ := floorRepo(t)

	_, err := worktreeGit(context.Background(), repo.Dir)("cat-file", "-e", "HEAD:go/p/missing.go")

	if err == nil || !strings.Contains(err.Error(), "fatal:") {
		t.Fatalf("err = %v, want git's own fatal message carried in the error", err)
	}
}

func TestChangedWorktreePathsSince_NamesANonASCIIPathAsGitStoresIt(t *testing.T) {
	t.Parallel()

	repo, base := floorRepo(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "café.go"), "package p\n")
	repo.Git("add", "go/p/café.go")
	repo.Git("commit", "-q", "-m", "a tracked non-ASCII name")
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "café.go"), "package p\n\nfunc c() {}\n")
	writeFile(t, filepath.Join(repo.Dir, "go", "p", "naïve.go"), "package p\n")

	got := changedWorktreePathsSince(context.Background(), repo.Dir, base)

	if want := []string{"go/p/café.go", "go/p/naïve.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %q, want %q", got, want)
	}
}
