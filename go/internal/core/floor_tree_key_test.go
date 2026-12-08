package core

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

func TestTreeKey_TheConstructorRefusesAnEmptyIdAndTheZeroValueMatchesNothing(t *testing.T) {
	t.Parallel()
	if _, err := NewTreeKey(""); err == nil {
		t.Fatal("an empty id is refused")
	}
	var zero TreeKey
	valid, err := NewTreeKey("abc")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := NewTreeKey("abc")
	other, _ := NewTreeKey("abd")
	cases := []struct {
		name string
		a, b TreeKey
		want bool
	}{
		{"zero with zero", zero, zero, false},
		{"zero with valid", zero, valid, false},
		{"valid with zero", valid, zero, false},
		{"two equal valid keys", valid, again, true},
		{"two different valid keys", valid, other, false},
	}
	for _, c := range cases {
		if got := c.a.Matches(c.b); got != c.want {
			t.Errorf("%s: Matches = %v, want %v", c.name, got, c.want)
		}
	}
	if zero.Valid() || !valid.Valid() || valid.String() != "abc" || zero.String() != "" {
		t.Errorf("Valid and String: zero=%v valid=%v %q", zero.Valid(), valid.Valid(), valid.String())
	}
}

type receiptRepo struct {
	repo      *gittest.Repo
	workspace string
	in        ReviewInput
}

func newReceiptRepo(t *testing.T) receiptRepo {
	t.Helper()
	repo := gittest.Fixture(t)
	writeFileAt(t, filepath.Join(repo.Dir, "go", "go.mod"), "module github.com/mickeyyaya/evolve-loop/go\n\ngo 1.23\n")
	writeFileAt(t, filepath.Join(repo.Dir, "keep.txt"), "keep\n")
	writeFileAt(t, filepath.Join(repo.Dir, "edit.txt"), "edit\n")
	writeFileAt(t, filepath.Join(repo.Dir, "gone.txt"), "gone\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "base")
	workspace := t.TempDir()
	return receiptRepo{repo: repo, workspace: workspace, in: ReviewInput{Worktree: repo.Dir, ProjectRoot: t.TempDir(), Workspace: workspace}}
}

func (r receiptRepo) indexState() string {
	return r.repo.Git("status", "--porcelain=v2", "-uall")
}

func TestReceiptTreeKey_IsReadOnlyAndAgreesWithTheAuditKeyOnAModifiedADeletedAndAnUntrackedFile(t *testing.T) {
	t.Parallel()
	r := newReceiptRepo(t)
	writeFileAt(t, filepath.Join(r.repo.Dir, "edit.txt"), "edited\n")
	if err := os.Remove(filepath.Join(r.repo.Dir, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	writeFileAt(t, filepath.Join(r.repo.Dir, "new.txt"), "new\n")
	before := r.indexState()
	key, err := ReceiptTreeKey(context.Background(), r.in)
	if err != nil || !key.Valid() {
		t.Fatalf("the key of a git worktree is valid: %v %v", key, err)
	}
	if after := r.indexState(); after != before {
		t.Fatalf("ReceiptTreeKey changed the index or the status:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if audit := worktreeContentSHA(context.Background(), r.in.ProjectRoot, r.in.Worktree, r.in.Workspace); audit == "" || audit != key.String() {
		t.Fatalf("the receipt key %q differs from the audit key %q", key.String(), audit)
	}
}

func TestReceiptTreeKey_ChangesWhenATrackedFileChangesAndRefusesWhatCannotBeKeyed(t *testing.T) {
	t.Parallel()
	r := newReceiptRepo(t)
	first, err := ReceiptTreeKey(context.Background(), r.in)
	if err != nil {
		t.Fatal(err)
	}
	writeFileAt(t, filepath.Join(r.repo.Dir, "edit.txt"), "edited again\n")
	second, err := ReceiptTreeKey(context.Background(), r.in)
	if err != nil || first.Matches(second) {
		t.Fatalf("an edit moves the key: %v %v %v", first, second, err)
	}
	for name, in := range map[string]ReviewInput{
		"no worktree":    {Workspace: r.workspace},
		"no workspace":   {Worktree: r.repo.Dir, ProjectRoot: r.in.ProjectRoot},
		"in place":       {Worktree: r.repo.Dir, ProjectRoot: r.repo.Dir, Workspace: r.workspace},
		"not a git tree": {Worktree: t.TempDir(), ProjectRoot: r.in.ProjectRoot, Workspace: r.workspace},
		"a dead context": r.in,
	} {
		ctx := context.Background()
		if name == "a dead context" {
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
		}
		if key, err := ReceiptTreeKey(ctx, in); err == nil || key.Valid() {
			t.Errorf("%s: want no key, got %v %v", name, key, err)
		}
	}
}
