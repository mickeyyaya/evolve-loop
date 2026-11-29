package gccmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

var processGetwd = os.Getwd

var errRealGhInTest = errors.New("a gccmd test reached the real gh; GitHub is out of reach of a hermetic test")

var hostGh, _ = exec.LookPath("gh")

var hostGhRefusals atomic.Int64

func resolvesToHostGh(name string) bool {
	if hostGh == "" || filepath.Base(name) != "gh" {
		return false
	}
	path, err := exec.LookPath(name)
	return err == nil && path == hostGh
}

func refuseRealGh(run sysexec.RunFunc) sysexec.RunFunc {
	return func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if resolvesToHostGh(name) {
			hostGhRefusals.Add(1)
			return -1, errRealGhInTest
		}
		return run(ctx, name, dir, args, env, stdin, stdout, stderr)
	}
}

func refuseRealGhLookup[T any](lookup func(context.Context, string) (T, error)) func(context.Context, string) (T, error) {
	return func(ctx context.Context, dir string) (T, error) {
		if resolvesToHostGh("gh") {
			hostGhRefusals.Add(1)
			var none T
			return none, fmt.Errorf("%w: %w", gc.ErrPRLookupUnavailable, errRealGhInTest)
		}
		return lookup(ctx, dir)
	}
}

func noPullRequestSource[T any](context.Context, string) (T, error) {
	var none T
	return none, fmt.Errorf("%w: a gccmd test gives no pull-request source", gc.ErrPRLookupUnavailable)
}

func withoutPullRequestSources(opts gc.DevOptions) gc.DevOptions {
	opts.PRHeads = noPullRequestSource[map[string]bool]
	opts.MergedPRs = noPullRequestSource[map[string][]string]
	opts.ClosedPRs = noPullRequestSource[map[string][]string]
	return opts
}

func testDeps() Deps {
	run := refuseRealGh(sysexec.DefaultRunner)
	return Deps{
		Exec: run,
		PrintVerbJSON: func(verb string, v any, stdout, stderr io.Writer) int {
			enc := json.NewEncoder(stdout)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(v); err != nil {
				fmt.Fprintf(stderr, "evolve %s: encode the JSON result: %v\n", verb, err)
				return exitFailed
			}
			return exitOK
		},
		RootWarner: func(verb string, stderr io.Writer) func(string) {
			return func(m string) { fmt.Fprintf(stderr, "%s: WARN: %s\n", verb, m) }
		},
		Getwd: func() (string, error) { return processGetwd() },
		PlanRunDirGC: func(evolveDir string, in PlanInputs, discoverFailed func(error)) (gc.Manifest, error) {
			runs, err := gc.Discover(evolveDir, gc.DiscoverOptions{})
			if err != nil {
				discoverFailed(err)
				runs = nil
			}
			return gc.Plan(gc.Options{EvolveDir: evolveDir, Runs: runs, Policy: in.Policy, Channels: in.Channels})
		},
		WorktreeGCOptions: func(projectRoot, evolveDir string, pol gc.WorktreesPolicy, log io.Writer) gc.WorktreeOptions {
			return gc.WorktreeOptions{
				ProjectRoot:  projectRoot,
				WorktreeBase: filepath.Join(projectRoot, ".evolve", "worktrees"),
				EvolveDir:    evolveDir,
				Policy:       pol,
				Exec:         run,
				Log:          log,
			}
		},
		DevWorktreeGCOptions: func(projectRoot, evolveDir string, pol gc.Policy) (gc.DevOptions, error) {
			cwd, err := processGetwd()
			if err != nil {
				return gc.DevOptions{}, fmt.Errorf("the caller's directory is unreadable, so no dev worktree can be proven free of the caller: %w", err)
			}
			return gc.DevOptions{
				ProjectRoot: projectRoot, EvolveDir: evolveDir, Cwd: cwd, Policy: pol.DevWorktrees, Exec: run,
				OpenPRs: refuseRealGhLookup(GhOpenPRUpdates), PRHeads: refuseRealGhLookup(GhPullRequestHeads), MergedPRs: refuseRealGhLookup(GhMergedPullRequestTips), ClosedPRs: refuseRealGhLookup(GhClosedPullRequestTips),
			}, nil
		},
		LastCycleNumber: func(ctx context.Context, st core.Storage) (int, error) {
			state, err := st.ReadState(ctx)
			if err != nil {
				return 0, err
			}
			return state.LastCycleNumber, nil
		},
		PlanStaleLanes:  gitStaleLanes,
		RemoveStaleLane: gitRemoveStaleLane,
	}
}

func runGCWith(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return Run(args, stdin, stdout, stderr, testDeps())
}

func gitStaleLanes(ctx context.Context, projectRoot, base string, _ time.Time) ([]StaleLane, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", projectRoot, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("list worktrees: %w", err)
	}
	var lanes []StaleLane
	for _, block := range strings.Split(strings.TrimSpace(string(out)), "\n\n") {
		var l StaleLane
		for _, line := range strings.Split(block, "\n") {
			switch {
			case strings.HasPrefix(line, "worktree "):
				l.Path = strings.TrimPrefix(line, "worktree ")
			case strings.HasPrefix(line, "branch refs/heads/"):
				l.Branch = strings.TrimPrefix(line, "branch refs/heads/")
			}
		}
		l.Leaf = filepath.Base(l.Path)
		if !strings.HasPrefix(l.Leaf, "cycle-") || resolved(filepath.Dir(l.Path)) != resolved(base) {
			continue
		}
		if dirty, _ := exec.CommandContext(ctx, "git", "-C", l.Path, "status", "--porcelain").Output(); len(dirty) > 0 {
			l.Keep = "dirty worktree"
		}
		lanes = append(lanes, l)
	}
	return lanes, nil
}

func gitRemoveStaleLane(ctx context.Context, projectRoot string, l StaleLane, stdout, stderr io.Writer) bool {
	if out, err := exec.CommandContext(ctx, "git", "-C", projectRoot, "worktree", "remove", l.Path).CombinedOutput(); err != nil {
		fmt.Fprintf(stderr, "%s: %v: %s\n", l.Leaf, err, out)
		return true
	}
	_ = exec.CommandContext(ctx, "git", "-C", projectRoot, "branch", "-d", l.Branch).Run()
	fmt.Fprintf(stdout, "%s removed path=%s\n", l.Leaf, l.Path)
	return false
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
