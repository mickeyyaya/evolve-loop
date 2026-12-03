package bridge

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/inbox"
)

type hostLag struct {
	beforeIdle time.Duration
	afterIdle  time.Duration
}

func TestChannelE2E_RealFixtures_ClaudeSpan_UnderHostLag(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		lag  hostLag
	}{
		{name: "slow_to_idle_reached", lag: hostLag{beforeIdle: 8 * time.Second}},
		{name: "slow_after_idle_reached", lag: hostLag{afterIdle: 4 * time.Second}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runClaudeSpanE2E(t, tc.lag)
		})
	}
}

func TestChannelE2E_RealFixtures_ClaudeSpan_ProducerStarved(t *testing.T) {
	t.Parallel()
	runClaudeSpanE2EHeld(t, hostLag{}, true)
}

func runClaudeSpanE2E(t *testing.T, lag hostLag) {
	t.Helper()
	runClaudeSpanE2EHeld(t, lag, false)
}

func runClaudeSpanE2EHeld(t *testing.T, lag hostLag, holdProducer bool) {
	t.Helper()
	ws := t.TempDir()
	thinking := readCLIFrame(t, "claude/thinking.txt")
	answer := readCLIFrame(t, "claude/answer.txt")
	bcPath := filepath.Join(ws, "build-breadcrumbs.live")
	paneLivePath := filepath.Join(ws, "build-pane.live")
	inboxPath := inbox.Path(ws, "build")
	artifact := filepath.Join(ws, "a")

	pf := writeJSON(t, filepath.Join(ws, "p.txt"), "hi")
	cfg := &Config{
		Model: "m", PromptFile: pf, Workspace: ws, Worktree: ws, Agent: "build",
		Artifact: artifact, StdoutLog: filepath.Join(ws, "o"), StderrLog: filepath.Join(ws, "e"),
	}
	deps := covDeps()
	deps.Stderr = io.Discard
	deps.RecoveryStage = "enforce"

	tmux := &paneScriptTmux{pane: thinking}
	deps.Tmux = tmux
	runCtx, runCancel := context.WithTimeout(context.Background(), 5*time.Minute)

	readyCh := make(chan struct{})
	var readyOnce sync.Once
	var releaseProducerCh chan struct{}
	var releaseOnce sync.Once
	if holdProducer {
		releaseProducerCh = make(chan struct{})
	}

	lagBeforeIdle, lagAfterIdle := lag.beforeIdle, lag.afterIdle
	deps.Sleep = func(d time.Duration) {
		if d != 2*time.Second {
			return
		}
		if _, err := os.Stat(paneLivePath); err == nil {
			readyOnce.Do(func() { close(readyCh) })
		}
		bc, _ := os.ReadFile(bcPath)
		switch {
		case !strings.Contains(string(bc), "inject_applied"):
			tmux.setPane(thinking)
			for {
				if runCtx.Err() != nil {
					return
				}
				if b, err := os.ReadFile(inboxPath); err == nil && strings.Contains(string(b), "\n") {
					return
				}
				runtime.Gosched()
			}
		case !strings.Contains(string(bc), "idle_reached"):
			tmux.setPane(answer)
			time.Sleep(lagBeforeIdle)
			lagBeforeIdle = 0
		default:
			time.Sleep(lagAfterIdle)
			lagAfterIdle = 0
			if releaseProducerCh != nil {
				releaseOnce.Do(func() { close(releaseProducerCh) })
			}
			if _, err := os.Stat(artifact); err != nil {
				_ = os.WriteFile(artifact, []byte("done"), 0o644)
			}
		}
	}

	now := func() time.Time { return time.Unix(0, 0).UTC() }
	prod := channel.NewProducer(channel.ProducerConfig{
		Workspace: ws, Agent: "build", Phase: "build", Cycle: 1,
		StdoutPath: paneLivePath,
		StderrPath: bcPath,
		PollEvery:  time.Millisecond, Now: now,
	})
	prodDone := make(chan struct{})
	driverExited := make(chan struct{})
	driverDone := make(chan int, 1)
	t.Cleanup(func() {
		runCancel()
		<-prodDone
		<-driverExited
	})
	go func() {
		defer close(prodDone)
		if releaseProducerCh != nil {
			select {
			case <-releaseProducerCh:
			case <-runCtx.Done():
				return
			}
		}
		_ = prod.Run(runCtx)
	}()
	go func() {
		defer close(driverExited)
		lp := tmuxLaunch{name: "claude-tmux", session: "s", launchCmd: "x", promptMarker: "❯", bootIntervalS: 1}
		code, _ := runTmuxREPL(runCtx, cfg, deps, lp)
		driverDone <- code
	}()

	select {
	case <-readyCh:
	case <-runCtx.Done():
		t.Fatal("driver never created build-pane.live — REPL boot did not reach the channel stage")
	}

	sup := channel.NewSupervisor(channel.SupervisorConfig{
		Workspace: ws, Agent: "build", Transport: "claude-tmux",
		Now: time.Now, NewID: func() string { return "cX" },
		PollEvery: time.Millisecond, Timeout: 5 * time.Minute,
	})
	ans, err := sup.Ask(runCtx, "summarize what tmux is")
	if err != nil {
		t.Fatalf("Supervisor.Ask: %v", err)
	}
	if !strings.Contains(ans.Text(), "multiplexer") {
		t.Fatalf("recovered answer span missing real fixture content; got:\n%s", ans.Text())
	}

	select {
	case code := <-driverDone:
		if code != ExitOK {
			t.Errorf("driver exit=%d, want ExitOK", code)
		}
	case <-runCtx.Done():
		t.Error("driver did not complete after idle_reached")
	}
}
