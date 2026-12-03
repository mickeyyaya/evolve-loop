package gitexec

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

var rebaseStateDirs = []string{"rebase-merge", "rebase-apply"}

type StdoutFunc func(ctx context.Context, dir string, args ...string) (string, error)

func RebaseInProgress(ctx context.Context, dir string, git StdoutFunc) (bool, error) {
	for _, state := range rebaseStateDirs {
		out, err := git(ctx, dir, "rev-parse", "--git-path", state)
		if err != nil {
			return false, err
		}
		path := strings.TrimSpace(out)
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		if _, statErr := os.Stat(path); statErr == nil {
			return true, nil
		}
	}
	return false, nil
}
