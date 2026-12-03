package gitexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func gitPathUnderDotGit() StdoutFunc {
	return func(_ context.Context, _ string, args ...string) (string, error) {
		return filepath.Join(".git", args[len(args)-1]) + "\n", nil
	}
}

func TestRebaseInProgress_ReadsEachRebaseStateDirectory(t *testing.T) {
	t.Parallel()
	for _, state := range []string{"rebase-merge", "rebase-apply"} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".git", state), 0o755); err != nil {
				t.Fatal(err)
			}
			busy, err := RebaseInProgress(context.Background(), root, gitPathUnderDotGit())
			if err != nil || !busy {
				t.Fatalf("RebaseInProgress with %s = %v, %v; want true", state, busy, err)
			}
		})
	}
}

func TestRebaseInProgress_AQuietTreeIsNotRebasing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	busy, err := RebaseInProgress(context.Background(), root, gitPathUnderDotGit())
	if err != nil || busy {
		t.Fatalf("RebaseInProgress = %v, %v; want false", busy, err)
	}
}

func TestRebaseInProgress_AnAbsolutePathIsUsedAsIs(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	git := func(_ context.Context, _ string, args ...string) (string, error) {
		if args[len(args)-1] == "rebase-merge" {
			return state, nil
		}
		return filepath.Join(state, "absent"), nil
	}
	busy, err := RebaseInProgress(context.Background(), "/not/the/dir", git)
	if err != nil || !busy {
		t.Fatalf("RebaseInProgress = %v, %v; want true", busy, err)
	}
}

func TestRebaseInProgress_AGitFailureIsAnErrorNotAnAnswer(t *testing.T) {
	t.Parallel()
	boom := errors.New("rev-parse failed")
	for _, failing := range []string{"rebase-merge", "rebase-apply"} {
		git := func(_ context.Context, _ string, args ...string) (string, error) {
			if args[len(args)-1] == failing {
				return "", boom
			}
			return filepath.Join(t.TempDir(), "absent"), nil
		}
		busy, err := RebaseInProgress(context.Background(), t.TempDir(), git)
		if busy || !errors.Is(err, boom) {
			t.Fatalf("failing %s: %v, %v; want false and the error", failing, busy, err)
		}
	}
}
