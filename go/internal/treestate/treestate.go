// Package treestate computes the one change digest — sha256 of the pinned
// `git diff` — that binds a reviewed/audited change set to the exact tree
// being committed.
package treestate

import (
	"context"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func SHA(ctx context.Context, run sysexec.RunFunc, dir string, env []string) (string, error) {
	return Pinned(ctx, run, dir, env)
}

func Between(ctx context.Context, run sysexec.RunFunc, dir string, env []string, from, to string) (string, error) {
	return PinnedBetween(ctx, run, dir, env, from, to)
}

func runDiff(ctx context.Context, run sysexec.RunFunc, dir string, env, args []string, failure RunError) (string, error) {
	var buf strings.Builder
	var msg strings.Builder
	exitCode, err := gitexec.ReadVerbsLockFree(run)(ctx, "git", dir, args, env, nil, &buf, &msg)
	if err == nil && exitCode <= 1 {
		return buf.String(), nil
	}
	failure.ExitCode, failure.Err = exitCode, err
	if err == nil {
		failure.Stderr = strings.TrimSpace(msg.String())
	}
	return "", &failure
}

type RunError struct {
	ExitCode int
	Err      error
	Stderr   string
	Args     []string
}

func (e *RunError) command() string {
	return "git " + strings.Join(e.Args, " ")
}

func (e *RunError) Error() string {
	if e.Err != nil {
		return e.command() + ": " + e.Err.Error()
	}
	msg := e.command() + " exit " + strconv.Itoa(e.ExitCode)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

func (e *RunError) Unwrap() error { return e.Err }
