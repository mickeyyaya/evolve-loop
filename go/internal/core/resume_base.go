package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func (o ResumeOptions) withMaxAge(evolveDir string) ResumeOptions {
	if o.MaxAge > 0 {
		return o
	}
	pol, err := policy.Load(filepath.Join(evolveDir, "policy.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(o.Log, "[resume] WARN: policy.json is unreadable (%v); the checkpoint age bound is the compiled default\n", err)
	}
	o.MaxAge = pol.ResumeConfig().MaxCheckpointAge()
	return o
}

func tooOld(savedAt string, opts ResumeOptions) string {
	if saved, err := time.Parse(time.RFC3339, savedAt); err == nil && opts.Now().Sub(saved) > opts.MaxAge {
		return fmt.Sprintf("saved at %s, older than the %s bound of policy resume.max_checkpoint_age_h", savedAt, opts.MaxAge)
	}
	return ""
}

func warnMainMoved(projectRoot, base string, opts ResumeOptions) {
	if base == "" {
		return
	}
	reportMainMoved(integrationMainName(mainsource.Resolve, projectRoot), projectRoot, base, opts)
}

func reportMainMoved(name, projectRoot, base string, opts ResumeOptions) {
	ahead, err := opts.MainAhead(projectRoot, base)
	switch {
	case err != nil:
		fmt.Fprintf(opts.Log, "[resume] WARN: could not compare the base %s with %s (%v); the checkpoint is kept\n", base, name, err)
	case ahead > 0:
		fmt.Fprintf(opts.Log, "[resume] WARN: %s is %d commit(s) past the base %s; resuming, and ship rebases the cycle onto main before it lands\n", name, ahead, base)
	}
}

func integrationMainName(resolve mainResolver, projectRoot string) string {
	main, err := resolve(context.Background(), projectRoot)
	if err != nil {
		return gitexec.RemoteMain
	}
	return main.Name
}

func checkpointBase(gitHead string, blob map[string]any) string {
	for _, b := range []string{gitHead, strFromAny(blob["worktree_base_sha"]), strFromAny(blob["pre_cycle_head"])} {
		if b != "" && b != "unknown" {
			return b
		}
	}
	return ""
}

func staleHint(statePath string) string {
	return fmt.Sprintf("discard it with `%s=%s evolve cycle reset`; resume it deliberately with `%s=%s evolve loop --resume` only while `evolve inbox claims` shows its item still held",
		ipcenv.CycleStateFileKey, statePath, ipcenv.CycleStateFileKey, statePath)
}

func defaultMainAhead(projectRoot, base string) (int, error) {
	return mainAheadVia(mainsource.Resolve, gitRunner, projectRoot, base)
}

func mainAheadVia(resolve mainResolver, exec sysexec.RunFunc, projectRoot, base string) (int, error) {
	ctx := context.Background()
	main, err := resolve(ctx, projectRoot)
	if err != nil {
		return 0, err
	}
	out, stderr, code, err := gitexec.Git{Dir: projectRoot, Exec: exec}.Capture(ctx, "rev-list", "--count", base+".."+main.Ref)
	if err != nil {
		return 0, err
	}
	if code != 0 {
		return 0, fmt.Errorf("git rev-list %s..%s: rc=%d: %s", base, main.Name, code, strings.TrimSpace(stderr))
	}
	return strconv.Atoi(strings.TrimSpace(out))
}

func startedAfter(st perRunState, all []perRunState) (int, time.Time, bool) {
	return laterLaunch(st, all, func(o perRunState) (time.Time, bool) {
		at, err := time.Parse(time.RFC3339, o.startedAt)
		return at, err == nil
	})
}

func laterLaunch(st perRunState, all []perRunState, when func(perRunState) (time.Time, bool)) (int, time.Time, bool) {
	saved, err := time.Parse(time.RFC3339, st.savedAt)
	if err != nil {
		return 0, time.Time{}, false
	}
	for _, o := range all {
		if o.cycle <= st.cycle || (st.goalHash != "" && o.goalHash == st.goalHash) {
			continue
		}
		if at, ok := when(o); ok && at.After(saved) {
			return o.cycle, at, true
		}
	}
	return 0, time.Time{}, false
}
