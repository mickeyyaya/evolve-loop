package core

import (
	"context"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/codequality"
	"github.com/mickeyyaya/evolve-loop/go/internal/commentaudit"
)

type baselineFloorSpec struct {
	name    string
	relPath string
	hint    string
	check   func(prefix string, atBase, onDisk func(string) ([]byte, error)) (string, error)
}

func baselineFloor(ctx context.Context, in ReviewInput, spec baselineFloorSpec) []string {
	if in.Worktree == "" {
		return nil
	}
	base := floorBase(in)
	prefix, err := moduleRelPrefix(in.Worktree, codequality.ModuleDir(in.Worktree))
	var refusal string
	if err == nil {
		refusal, err = spec.check(prefix, commentaudit.ReadAtBase(worktreeGit(ctx, in.Worktree), base), worktreeFile(in.Worktree))
	}
	if err != nil {
		fmt.Fprintf(in.errOut(), "[build-floor] WARN %s floor could not judge the change against %s (%v); the repo-contract pack still runs the guard\n", spec.name, base, err)
		return nil
	}
	if refusal == "" {
		return nil
	}
	return []string{fmt.Sprintf("%s baseline against the base %s: a baseline only shrinks. Remove each added row, then %s; do not edit %s to add a row:\n  %s", spec.name, base, spec.hint, spec.relPath, refusal)}
}
