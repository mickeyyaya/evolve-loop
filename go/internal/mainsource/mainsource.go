// Package mainsource resolves where the integration main lives, GitHub or the local plane.
// See docs/architecture/packages/internal-mainsource.md.
package mainsource

import (
	"context"
	"errors"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	mainBranch      = "main"
	localMainRef    = "refs/heads/" + mainBranch
	githubMainRef   = "refs/remotes/origin/" + mainBranch
	githubMainName  = "origin/" + mainBranch
	hubKey          = "evolve.mainSource"
	committedPolicy = localMainRef + ":.evolve/policy.json"
	gitExitNoValue  = 1
)

var (
	ErrNoPlane              = errors.New("mainsource: no worktree holds main, so the source of main cannot be read")
	ErrPlaneMissing         = errors.New("mainsource: the worktree that holds main is missing or prunable")
	ErrMainSourceConflict   = errors.New("mainsource: the declarations of integration.main_source disagree")
	ErrMainSourceNotDurable = errors.New("mainsource: the plane declares local with no durable declaration; run evolve integration main-source set local")
)

type Git func(ctx context.Context, dir string, args ...string) (stdout string, exitCode int, err error)

func SysGit() Git {
	return func(ctx context.Context, dir string, args ...string) (string, int, error) {
		stdout, _, code, err := gitexec.Default(dir).Capture(ctx, args...)
		return stdout, code, err
	}
}

type Main struct {
	Source string
	Ref    string
	Name   string
	Plane  string
}

func (m Main) Refresh(ctx context.Context, git gitexec.Git, retry gitexec.FetchRetry) (stdout, stderr string, exitCode int, err error) {
	if m.Source == policy.MainSourceLocal {
		return "", "", 0, nil
	}
	return git.FetchOriginBranch(ctx, retry, mainBranch)
}

func forSource(source string) Main {
	if source == policy.MainSourceLocal {
		return Main{Source: source, Ref: localMainRef, Name: mainBranch}
	}
	return Main{Source: policy.MainSourceGitHub, Ref: githubMainRef, Name: githubMainName}
}
