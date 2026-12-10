package gitexec

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScratchIndexDiff_NilEnvResolvesTheIndexFromTheBaseEnvironment(t *testing.T) {
	root := t.TempDir()
	gitDir := filepath.Join(root, "g")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "index"), []byte("idx"), 0o644); err != nil {
		t.Fatal(err)
	}
	elsewhere := t.TempDir()
	var seen []string
	record := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = env
		return 0, nil
	}
	base := func() []string { return []string{"GIT_DIR=" + gitDir} }
	run := scratchIndexDiff(record, base)

	if _, err := run(context.Background(), "git", elsewhere, []string{"diff"}, nil, nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !hasIndexFile(seen) {
		t.Errorf("nil env did not take the base environment: %v", seen)
	}

	seen = nil
	if _, err := run(context.Background(), "git", elsewhere, []string{"diff"}, []string{"X=1"}, nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if hasIndexFile(seen) {
		t.Errorf("a given env must not be replaced by the base environment: %v", seen)
	}
}

func hasIndexFile(env []string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, "GIT_INDEX_FILE=") {
			return true
		}
	}
	return false
}

func TestReadVerbsLockFree_AnIndexToHeadDiffNeedsNoScratchIndex(t *testing.T) {
	root := t.TempDir()
	gitDir := filepath.Join(root, "g")
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "index"), []byte("idx"), 0o644); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	before, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	record := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = env
		return 0, nil
	}
	run := readVerbsLockFree(record, func() []string { return []string{"GIT_DIR=" + gitDir} })
	for _, args := range [][]string{
		{"-c", "core.quotePath=false", "diff", "--no-color", "--cached"},
		{"diff", "--staged", "--name-only"},
	} {
		seen = nil
		if _, err := run(context.Background(), "git", root, args, nil, nil, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		if hasIndexFile(seen) {
			t.Errorf("%v compares the index with HEAD and never refreshes it, so it must read the real index: %v", args, seen)
		}
	}
	after, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("an index-to-HEAD diff wrote to TMPDIR (mtime %v -> %v); a read verb must write nothing", before.ModTime(), after.ModTime())
	}
	seen = nil
	if _, err := run(context.Background(), "git", root, []string{"diff", "--name-only"}, nil, nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !hasIndexFile(seen) {
		t.Errorf("a work-tree diff refreshes the index, so it must still read a scratch copy: %v", seen)
	}
}

func TestScratchIndexDiff_NoIndexToCopyWritesNothing(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	before, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	record := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = env
		return 0, nil
	}
	run := scratchIndexDiff(record, func() []string { return nil })
	if _, err := run(context.Background(), "git", t.TempDir(), []string{"diff"}, nil, nil, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if hasIndexFile(seen) {
		t.Errorf("a directory with no index got a scratch index: %v", seen)
	}
	after, err := os.Stat(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("a diff with no index to copy wrote to TMPDIR (mtime %v -> %v)", before.ModTime(), after.ModTime())
	}
}
