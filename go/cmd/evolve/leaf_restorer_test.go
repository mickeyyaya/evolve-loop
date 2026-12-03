package main

import (
	"io"
	"path/filepath"
	"testing"
)

func TestArchiveLeaf_AnAbsentLeafFailsEachRestoreAndIsNotAvailable(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	leaf := newArchiveLeaf(root)

	if names, err := leaf.RestoreRunFiles(41, filepath.Join(root, "ws")); err == nil || names != nil {
		t.Errorf("run files: names=%v err=%v, want a refusal", names, err)
	}
	if err := leaf.RestoreTree(41, filepath.Join(root, "wt")); err == nil {
		t.Error("tree: want a refusal")
	}
	if opts := leafResumeOptions(root, io.Discard); opts.HasLeaf == nil || opts.HasLeaf(41) {
		t.Error("no leaf must not be available for a resume")
	}
}
