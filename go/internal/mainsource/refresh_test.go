package mainsource

import (
	"context"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type recordedGit struct {
	mu       sync.Mutex
	commands []string
	code     int
}

func (r *recordedGit) git() gitexec.Git {
	return gitexec.Git{Dir: "/nowhere", Exec: func(_ context.Context, _, _ string, args, _ []string, _ io.Reader, _, stderr io.Writer) (int, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.commands = append(r.commands, strings.Join(args, " "))
		if r.code != 0 {
			_, _ = io.WriteString(stderr, "boom")
		}
		return r.code, nil
	}}
}

func TestMainRefreshAtLocalRunsNoGitCommand(t *testing.T) {
	t.Parallel()
	rec := &recordedGit{}

	_, stderr, code, err := forSource(policy.MainSourceLocal).Refresh(context.Background(), rec.git(), gitexec.FetchRetry{})

	if err != nil || code != 0 || stderr != "" {
		t.Fatalf("Refresh at local = %q, %d, %v; want no output and no error", stderr, code, err)
	}
	if len(rec.commands) != 0 {
		t.Fatalf("Refresh at local ran %v; want no git command", rec.commands)
	}
}

func TestMainRefreshAtGitHubFetchesOriginMain(t *testing.T) {
	t.Parallel()
	rec := &recordedGit{}

	_, _, code, err := forSource(policy.MainSourceGitHub).Refresh(context.Background(), rec.git(), gitexec.FetchRetry{})

	if err != nil || code != 0 {
		t.Fatalf("Refresh at github = %d, %v; want success", code, err)
	}
	want := []string{"fetch origin +refs/heads/main:refs/remotes/origin/main"}
	if !slices.Equal(rec.commands, want) {
		t.Fatalf("Refresh at github ran %v, want %v", rec.commands, want)
	}
}

func TestMainRefreshAtGitHubReportsAFailedFetch(t *testing.T) {
	t.Parallel()
	rec := &recordedGit{code: 128}

	_, stderr, code, err := forSource(policy.MainSourceGitHub).Refresh(context.Background(), rec.git(), gitexec.FetchRetry{})

	if err != nil || code != 128 || stderr != "boom" {
		t.Fatalf("Refresh = %q, %d, %v; want the exit code and stderr of the fetch", stderr, code, err)
	}
}
