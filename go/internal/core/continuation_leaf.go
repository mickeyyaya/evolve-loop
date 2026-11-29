package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/continuation"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclefacts"
)

const inheritedDirFormat = "inherited-cycle-%d"

var ErrWorktreeGone = errors.New("the cycle worktree is gone and the archive leaf could not rebuild it")

type LeafRestorer interface {
	RestoreRunFiles(cycle int, workspace string) ([]string, error)
	RestoreTree(cycle int, worktree string) error
}

func WithLeafRestorer(r LeafRestorer) Option {
	return func(o *Orchestrator) { o.leaf = r }
}

func (cr *cycleRun) inheritFindings(c continuation.Continuation) continuation.Continuation {
	warn := cr.o.errOut()
	if cr.o.leaf == nil || c.FindingsPath == "" || pathExists(filepath.Dir(c.FindingsPath)) {
		return c
	}
	dest := filepath.Join(cr.cs.WorkspacePath, fmt.Sprintf(inheritedDirFormat, c.Cycle))
	names, err := cr.o.leaf.RestoreRunFiles(c.Cycle, dest)
	if err != nil {
		fmt.Fprintf(warn, "[orchestrator] WARN continuation: run dir of cycle %d is gone and its archive leaf did not restore (%v) — builder gets no prior-attempt findings\n", c.Cycle, err)
		return c
	}
	for _, name := range names {
		if name == cyclefacts.FailReasonFile {
			c.FindingsPath = filepath.Join(dest, cyclefacts.FailReasonFile)
			return c
		}
	}
	fmt.Fprintf(warn, "[orchestrator] WARN continuation: the archive leaf of cycle %d holds no findings — builder gets no prior-attempt findings\n", c.Cycle)
	return c
}

func rebuildMissingWorktree(r LeafRestorer, worktree string, cycle int) error {
	if r == nil || worktree == "" || pathExists(worktree) {
		return nil
	}
	if err := r.RestoreTree(cycle, worktree); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrWorktreeGone, worktree, err)
	}
	return nil
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
