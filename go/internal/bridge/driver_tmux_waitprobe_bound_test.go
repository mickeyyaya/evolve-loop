package bridge

import (
	"bytes"
	"context"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

type probeBoundLedger struct {
	delivered atomic.Bool
	gitCalls  atomic.Int32
	unbounded atomic.Int32
}

func (l *probeBoundLedger) runner() CmdRunner {
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if name == "git" && l.delivered.Load() {
			l.gitCalls.Add(1)
			if _, bounded := ctx.Deadline(); !bounded {
				l.unbounded.Add(1)
			}
		}
		return execRunner(ctx, name, dir, args, env, stdin, stdout, stderr)
	}
}

func TestRunTmuxREPL_EveryGitProbeOfAWaitingCorrectionBuilderIsBoundedSoAGoneSessionIsStillSeen(t *testing.T) {
	t.Parallel()
	launch := correctionOfABuild(t)
	ledger := &probeBoundLedger{}
	tmux := idleAgent(func() { ledger.delivered.Store(true) })
	eng := newTestEngine(Deps{
		Tmux:            tmux,
		Sleep:           func(time.Duration) {},
		LookupEnv:       mapLookup(nil),
		CaptureBaseline: captureArtifactBaseline,
		SandboxWrap:     noSandboxWrap(),
		Runner:          ledger.runner(),
	})
	args := launch.fx.args("claude-tmux", "--allow-bypass", "--agent=build", "--cycle=7", "--worktree="+launch.worktree, "--completion="+string(launch.completion))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stderr bytes.Buffer

	eng.LaunchArgs(ctx, args, nil, &bytes.Buffer{}, &stderr)

	if ledger.gitCalls.Load() == 0 {
		t.Fatalf("the wait made no git call after the prompt was delivered, so the idle worktree probe never ran; stderr:\n%s", stderr.String())
	}
	if n := ledger.unbounded.Load(); n != 0 {
		t.Errorf("%d of %d git calls inside the wait carry no deadline: a git call that hangs holds the wait loop before its pane-loss check, so a gone session is never seen; stderr:\n%s", n, ledger.gitCalls.Load(), stderr.String())
	}
}
