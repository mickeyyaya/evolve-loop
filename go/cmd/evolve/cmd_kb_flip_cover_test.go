package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/research"
)

func TestExecKBRecallFlip_ErrorPaths(t *testing.T) {
	t.Parallel()
	repo := repoRootFromCmd(t)
	margin := filepath.Join(repo, filepath.FromSlash(defaultMarginRel))
	gold := filepath.Join(repo, filepath.FromSlash(defaultGoldRel))
	corpus := filepath.Join(repo, filepath.FromSlash(defaultCorpusRel))

	var out, errb bytes.Buffer
	if rc := runKB([]string{"recall", "flip", "--project-root", repo, "--corpus", filepath.Join(t.TempDir(), "missing")}, nil, &out, &errb); rc != 1 {
		t.Errorf("missing corpus: rc=%d, want 1", rc)
	}

	corruptRoot := t.TempDir()
	inbox := filepath.Join(corruptRoot, ".evolve", "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "bad.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	if rc := runKB([]string{"recall", "flip", "--project-root", corruptRoot, "--gold", gold, "--corpus", corpus, "--margin", margin}, nil, &out, &errb); rc != 1 {
		t.Errorf("corrupt inbox graph: rc=%d, want 1", rc)
	}

	errb.Reset()
	if rc := execKBRecallFlipWith(repo, gold, corpus, margin, false, func(string) (research.NeighborSource, error) {
		return nil, nil
	}, &out, &errb); rc != 1 {
		t.Errorf("nil graph from builder: rc=%d, want 1", rc)
	}

	emptyGold := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(emptyGold, []byte(`{"queries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	errb.Reset()
	if rc := runKB([]string{"recall", "flip", "--project-root", repo, "--gold", emptyGold}, nil, &out, &errb); rc != 1 {
		t.Errorf("empty gold set: rc=%d, want 1", rc)
	}
}
