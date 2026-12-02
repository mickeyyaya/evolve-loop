package inboxcmd

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type countingRunner struct {
	calls []string
}

func (c *countingRunner) run(_ context.Context, name, _ string, args, _ []string, _ io.Reader, out, _ io.Writer) (int, error) {
	c.calls = append(c.calls, name+" "+strings.Join(args, " "))
	_, err := io.WriteString(out, `[{"number":1,"title":"fix: ad2-7","headRefName":"x","body":""}]`)
	return 0, err
}

var _ sysexec.RunFunc = (&countingRunner{}).run

func TestInboxCurateAtLocalRunsNoGhCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	runner := &countingRunner{}
	var stderr bytes.Buffer

	match := openPRMatcherWith(context.Background(), runner.run, hub.Unit, &stderr)

	if match("ad2-7") || len(runner.calls) != 0 || stderr.Len() != 0 {
		t.Fatalf("matcher(ad2-7)=true or gh ran at local: calls=%q stderr=%q; want no gh command and no open PR", runner.calls, stderr.String())
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("remote commands ran at local: %q", calls)
	}
}

func TestInboxCurateAtGitHubStillListsTheOpenPullRequests(t *testing.T) {
	t.Parallel()
	runner := &countingRunner{}
	var stderr bytes.Buffer

	match := openPRMatcherWith(context.Background(), runner.run, t.TempDir(), &stderr)

	if !match("ad2-7") || len(runner.calls) != 1 || !strings.HasPrefix(runner.calls[0], "gh pr list") {
		t.Fatalf("matcher=%v calls=%q; want one gh pr list at github", match("ad2-7"), runner.calls)
	}
}

func TestInboxCurateWarnsAndRunsNoGhCommandWhenTheSourceDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
	runner := &countingRunner{}
	var stderr bytes.Buffer

	match := openPRMatcherWith(context.Background(), runner.run, hub.Unit, &stderr)

	if match("ad2-7") || len(runner.calls) != 0 || !strings.Contains(stderr.String(), "WARN open-pr lookup skipped") {
		t.Fatalf("calls=%q stderr=%q; want a warning and no gh command", runner.calls, stderr.String())
	}
}
