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
