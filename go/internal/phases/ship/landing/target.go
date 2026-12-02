package landing

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
)

type Target interface {
	Publish(ctx context.Context, l *Landing, req PushRequest, in Integration) (PushResult, error)
	Settle(ctx context.Context, l *Landing, in Integration)
	Admit(ctx context.Context, l *Landing, in Intent) Verdict
	MainRef(branch string) string
	CatchesUp() bool
}

type RemoteTarget struct{}

func (RemoteTarget) Publish(ctx context.Context, l *Landing, req PushRequest, in Integration) (PushResult, error) {
	out, err := l.Push(ctx, req)
	if err == nil && !req.DryRun {
		emitLog(in.Log, fmt.Sprintf("[ship] OK: pushed to origin/%s", in.Branch))
	}
	return out, err
}

func (RemoteTarget) Settle(ctx context.Context, l *Landing, in Integration) { l.Integrate(ctx, in) }

func (RemoteTarget) Admit(ctx context.Context, l *Landing, in Intent) Verdict {
	l.refreshOrigin(ctx, in.Branch)
	return l.admitAgainst(ctx, in, "origin/"+in.Branch)
}

func (RemoteTarget) MainRef(branch string) string { return "origin/" + branch }

func (RemoteTarget) CatchesUp() bool { return true }

type HubTarget struct {
	Plane func(ctx context.Context) (string, error)
	Lock  func(plane string) (release func(), err error)
}

func (h HubTarget) Publish(ctx context.Context, l *Landing, req PushRequest, in Integration) (PushResult, error) {
	var out PushResult
	if req.DryRun {
		return out, nil
	}
	plane, err := h.Plane(ctx)
	if err != nil {
		return out, fail(stepIntegrate, shiperr.CodeGitIO, shiperr.ShipClassPrecondition,
			"ship: the worktree that holds main cannot be found, so ship moved nothing: "+err.Error(), shiperr.BranchKey, in.Branch)
	}
	release, err := h.Lock(plane)
	if err != nil {
		return out, fail(stepIntegrate, shiperr.CodeGitIO, shiperr.ShipClassTransient,
			"ship: acquire the ship lock of the plane "+plane+": "+err.Error(), shiperr.BranchKey, in.Branch)
	}
	defer release()
	if err := l.requirePlaneOnBranch(ctx, plane, in.Branch); err != nil {
		return out, err
	}
	l.resetBinary(ctx, plane, in)
	if err := l.fastForwardPlane(ctx, plane, in); err != nil {
		return out, err
	}
	out.Head = in.Commit
	return out, nil
}

func (l *Landing) requirePlaneOnBranch(ctx context.Context, plane, branch string) error {
	head, err := l.Capture(ctx, "-C", plane, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != "refs/heads/"+branch {
		return fail(stepIntegrate, shiperr.CodeGitDetachedHead, shiperr.ShipClassPrecondition,
			fmt.Sprintf("ship: the HEAD of the plane %s is %q, not refs/heads/%s, so ship moved nothing", plane, strings.TrimSpace(head), branch),
			shiperr.BranchKey, branch)
	}
	return nil
}

func (l *Landing) resetBinary(ctx context.Context, plane string, in Integration) {
	if exit, err := l.git(ctx, []string{"-C", plane, "checkout", "HEAD", "--", in.Binary}, io.Discard, io.Discard); exit != 0 || err != nil {
		l.warn("Landing.Publish", CodeBinaryResetFailed,
			fmt.Sprintf("could not reset %s to HEAD in the plane (exit=%d, err=%v); the fast-forward may still fail if it is dirty", in.Binary, exit, err),
			map[string]string{shiperr.StepKey: stepIntegrate, "path": in.Binary, shiperr.GitRCKey: fmt.Sprintf("%d", exit), "git_err": errText(err)})
	}
}

func (l *Landing) fastForwardPlane(ctx context.Context, plane string, in Integration) error {
	s := l.streams()
	exit, err := l.git(ctx, []string{"-C", plane, "merge", "--ff-only", in.Commit}, s.Stdout, s.Stderr)
	if err != nil || exit != 0 {
		return fail(stepIntegrate, shiperr.CodeGitFFMergeDiverged, shiperr.ShipClassTransient,
			fmt.Sprintf("ship: the fast-forward of %s to %s failed (rc=%d)%s; main did not move", in.Branch, in.Commit, exit, errSuffix(err)),
			shiperr.GitRCKey, fmt.Sprintf("%d", exit), "git_err", errText(err), shiperr.BranchKey, in.Branch, "commit", in.Commit)
	}
	emitLog(in.Log, fmt.Sprintf("[ship]   OK: ff-merged %s into %s", in.CycleBranch, in.Branch))
	return nil
}

func errSuffix(err error) string {
	if err == nil {
		return ""
	}
	return ": " + err.Error()
}

func (HubTarget) Settle(_ context.Context, _ *Landing, in Integration) {
	emitLog(in.Log, fmt.Sprintf("[ship]   OK: %s holds %s in the plane; there is nothing to push", in.Branch, in.Commit))
}

func (HubTarget) Admit(ctx context.Context, l *Landing, in Intent) Verdict {
	return l.admitAgainst(ctx, in, "refs/heads/"+in.Branch)
}

func (HubTarget) MainRef(branch string) string { return "refs/heads/" + branch }

func (HubTarget) CatchesUp() bool { return false }
