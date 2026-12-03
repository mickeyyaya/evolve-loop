package integration

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
)

var (
	ErrNotBookkeeping    = errors.New("integration: a local-only commit of the plane is not a bookkeeping commit")
	ErrFlushConflict     = errors.New("integration: the rebase of the local bookkeeping commits conflicts with origin")
	ErrFlushPushRefused  = errors.New("integration: the push of the local bookkeeping commits was refused")
	ErrOriginMovedAgain  = errors.New("integration: origin moved again while the local bookkeeping commits were pushed")
	ErrPlaneBusy         = errors.New("integration: the plane is busy, so the bookkeeping flush did not start")
	ErrAheadAfterFlush   = errors.New("integration: the plane is still ahead of origin after the bookkeeping flush")
	ErrFlushRebaseFailed = errors.New("integration: git refused to rebase the local bookkeeping commits")
)

type NotBookkeepingError struct {
	SHAs []string
}

func (e *NotBookkeepingError) Error() string {
	return ErrNotBookkeeping.Error() + ": " + strings.Join(e.SHAs, ", ")
}

func (e *NotBookkeepingError) Unwrap() error { return ErrNotBookkeeping }

type BookkeepingProver interface {
	ProveBookkeeping(ctx context.Context, shas []string) []string
}

type BookkeepingProverFunc func(ctx context.Context, shas []string) []string

func (f BookkeepingProverFunc) ProveBookkeeping(ctx context.Context, shas []string) []string {
	return f(ctx, shas)
}

type PlanePusher interface {
	PushLocalOnly(ctx context.Context) error
}

type PlanePusherFunc func(ctx context.Context) error

func (f PlanePusherFunc) PushLocalOnly(ctx context.Context) error { return f(ctx) }

type PlaneLock func(ctx context.Context) (release func(), err error)

type FlushingPlane struct {
	Repo   Repo
	Next   PlaneSync
	Prover BookkeepingProver
	Push   PlanePusher
	Lock   PlaneLock
}

func (p FlushingPlane) Sync(ctx context.Context) (SyncOutcome, error) {
	out, err := p.Next.Sync(ctx)
	if err != nil || out != SyncDiverged {
		return out, err
	}
	return p.flush(ctx)
}

func (p FlushingPlane) flush(ctx context.Context) (SyncOutcome, error) {
	if p.Lock == nil {
		return "", fmt.Errorf("%w: the flush has no plane write lock", ErrPlaneBusy)
	}
	release, err := p.Lock(ctx)
	if err != nil {
		return "", errors.Join(ErrPlaneBusy, err)
	}
	defer release()
	shas, err := p.quietLocalOnly(ctx)
	if err != nil {
		return "", err
	}
	if bad := p.Prover.ProveBookkeeping(ctx, shas); len(bad) > 0 {
		return "", &NotBookkeepingError{SHAs: bad}
	}
	if err := p.rebase(ctx); err != nil {
		return "", err
	}
	if err := p.Push.PushLocalOnly(ctx); err != nil {
		return "", pushFailure(err)
	}
	return p.settle(ctx)
}

func busyBecause(reason string, cause error) error {
	return errors.Join(fmt.Errorf("%w: %s", ErrPlaneBusy, reason), cause)
}

func (p FlushingPlane) quietLocalOnly(ctx context.Context) ([]string, error) {
	branch, err := p.Repo.Git(ctx, p.Repo.Dir, "", "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return nil, busyBecause("read the branch of the plane", err)
	}
	if strings.TrimSpace(branch) != mainBranch {
		return nil, busyBecause("the plane is on the branch "+strings.TrimSpace(branch), nil)
	}
	dirty, err := p.Repo.Git(ctx, p.Repo.Dir, "", "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return nil, busyBecause("read the tracked changes of the plane", err)
	}
	if strings.TrimSpace(dirty) != "" {
		return nil, busyBecause("the tracked tree of the plane is dirty", nil)
	}
	rebasing, err := p.rebaseState(ctx)
	if err != nil {
		return nil, busyBecause("read the rebase state of the plane", err)
	}
	if rebasing {
		return nil, busyBecause("a rebase is in progress", nil)
	}
	out, err := p.Repo.Git(ctx, p.Repo.Dir, "", "rev-list", "--reverse", "refs/remotes/origin/"+mainBranch+".."+branchRef(mainBranch))
	if err != nil {
		return nil, fmt.Errorf("integration: list the local-only commits: %w", err)
	}
	return strings.Fields(out), nil
}

func (p FlushingPlane) rebaseState(ctx context.Context) (bool, error) {
	return gitexec.RebaseInProgress(ctx, p.Repo.Dir, func(ctx context.Context, dir string, args ...string) (string, error) {
		return p.Repo.Git(ctx, dir, "", args...)
	})
}

func (p FlushingPlane) rebase(ctx context.Context) error {
	_, err := p.Repo.Git(ctx, p.Repo.Dir, "", "rebase", "refs/remotes/origin/"+mainBranch)
	if err == nil {
		return nil
	}
	rebasing, stateErr := p.rebaseState(ctx)
	if !rebasing && stateErr == nil {
		return errors.Join(ErrFlushRebaseFailed, err)
	}
	_, abortErr := p.Repo.Git(ctx, p.Repo.Dir, "", "rebase", "--abort")
	if rebasing {
		return errors.Join(ErrFlushConflict, err, abortErr)
	}
	return errors.Join(ErrFlushRebaseFailed, err, stateErr, abortErr)
}

func (p FlushingPlane) settle(ctx context.Context) (SyncOutcome, error) {
	out, err := p.Next.Sync(ctx)
	if err != nil {
		return out, fmt.Errorf("integration: sync the plane after the flush: %w", err)
	}
	if out == SyncAhead {
		return out, ErrAheadAfterFlush
	}
	return out, nil
}

func pushFailure(err error) error {
	if errors.Is(err, ErrOriginMovedAgain) {
		return err
	}
	return errors.Join(ErrFlushPushRefused, err)
}
