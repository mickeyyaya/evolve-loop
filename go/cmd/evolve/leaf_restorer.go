package main

import (
	"io"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type archiveLeaf struct{ opts gc.WorktreeOptions }

func newArchiveLeaf(root string) archiveLeaf {
	evolveDir := paths.EvolveDirOf(root)
	return archiveLeaf{opts: gc.WorktreeOptions{
		ProjectRoot:  root,
		EvolveDir:    evolveDir,
		WorktreeBase: filepath.Join(evolveDir, "worktrees"),
		Exec:         sysexec.DefaultRunner,
	}}
}

func (l archiveLeaf) RestoreRunFiles(cycle int, workspace string) ([]string, error) {
	return gc.RestoreRunFiles(l.opts, cycle, workspace)
}

func (l archiveLeaf) RestoreTree(cycle int, worktree string) error {
	_, err := gc.RestoreArchive(l.opts, cycle, worktree)
	return err
}

func leafResumeOptions(root string, log io.Writer) core.ResumeOptions {
	leaf := newArchiveLeaf(root)
	return core.ResumeOptions{Log: log, HasLeaf: func(cycle int) bool { return gc.LeafAvailable(leaf.opts, cycle) }}
}
