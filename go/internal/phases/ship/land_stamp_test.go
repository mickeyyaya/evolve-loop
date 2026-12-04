package ship

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func exceptLandStamp(events []signalcenter.Event) []signalcenter.Event {
	var rest []signalcenter.Event
	for _, e := range events {
		if e.Code != codeLandStarted {
			rest = append(rest, e)
		}
	}
	return rest
}

func TestWorktreeShipLand_EachFailingStepAfterTheStampReturnsItsError(t *testing.T) {
	t.Parallel()
	moveRef := func(wt, commit string) string {
		return "-C " + wt + " update-ref -m evolve ship: the landing commit HEAD " + commit + " " + commit + "^"
	}
	cases := map[string]func(opts *Options, r *argvRecorder, wt string) string{
		"the landing commit cannot be read": func(_ *Options, r *argvRecorder, wt string) string {
			r.set("-C "+wt+" rev-parse HEAD", scriptedCall{err: errors.New("git did not start")})
			return ""
		},
		"the deliverable cannot be written at enforce": func(opts *Options, _ *argvRecorder, _ string) string {
			opts.Integration = &Integration{Stage: "enforce"}
			return ""
		},
		"the landing is prepared with no cycle identity": func(opts *Options, _ *argvRecorder, _ string) string {
			opts.CycleID = 0
			return ""
		},
		"the lane ref cannot move after the landing was prepared": func(_ *Options, r *argvRecorder, wt string) string {
			r.set(moveRef(wt, pinHead), scriptedCall{exit: 1})
			return pinHead
		},
	}
	for name, setup := range cases {
		opts, r, s, _ := scriptedLanding(t, false)
		pending := setup(opts, r, filepath.Join(opts.ProjectRoot, "wt"))
		center := signalcenter.New()
		opts.Signals = center

		err := s.land(pending)

		if err == nil {
			t.Errorf("%s: land returned nil, want its error", name)
		}
		if got := len(exceptLandStamp(center.Recent())); len(center.Recent())-got != 1 {
			t.Errorf("%s: %d stamp(s), want one before the failing step", name, len(center.Recent())-got)
		}
	}
}

func TestWorktreeShipLand_ARefusedLandingWhoseLaneRefCannotMoveReturnsTheMoveError(t *testing.T) {
	t.Parallel()
	root := docRepo(t)
	wt := filepath.Join(t.TempDir(), "lane")
	gitIn(t, root, "worktree", "add", "-q", "-b", "lane", wt)
	gitIn(t, wt, "rm", "-q", "docs/guide.md")
	pending := gitOut(t, wt, "commit-tree", gitOut(t, wt, "write-tree"), "-m", "evolve-cycle 1830")
	opts := &Options{ProjectRoot: root, Stdout: io.Discard, Stderr: io.Discard}
	s := newWorktreeShip(context.Background(), opts, &RunResult{}, "main", wt)
	s.cycleBranch = "lane"

	err := s.land(pending)

	se, ok := shiperr.AsShipError(err)
	if !ok || se.Code != shiperr.CodeGitIO {
		t.Errorf("land = %v, want the %s lane ref move error: a parentless commit has no parent to move the lane from", err, shiperr.CodeGitIO)
	}
}

func TestWorktreeShipLand_StampsTheStartOfTheLandStepBeforeAnyCheck(t *testing.T) {
	t.Parallel()
	root := docRepo(t)
	wt := filepath.Join(t.TempDir(), "lane")
	gitIn(t, root, "worktree", "add", "-q", "-b", "lane", wt)
	gitIn(t, wt, "rm", "-q", "docs/guide.md")
	tree := gitOut(t, wt, "write-tree")
	pending := gitOut(t, wt, "commit-tree", tree, "-p", "HEAD", "-m", "evolve-cycle 1830")
	center := signalcenter.New()
	opts := &Options{ProjectRoot: root, Stdout: io.Discard, Stderr: io.Discard, Signals: center, CycleID: 1830, RunID: "run-1830"}
	s := newWorktreeShip(context.Background(), opts, &RunResult{}, "main", wt)
	s.cycleBranch = "lane"

	_ = s.land(pending)

	var stamps []signalcenter.Event
	for _, e := range center.Recent() {
		if e.Code == codeLandStarted {
			stamps = append(stamps, e)
		}
	}
	if len(stamps) != 1 {
		t.Fatalf("land stamps = %d, want exactly one even when a check refuses the landing", len(stamps))
	}
	if got := stamps[0]; got.Cycle != 1830 || got.RunID != "run-1830" || got.Phase != "ship" || got.Module != signalcenter.ModuleShip {
		t.Errorf("stamp = %+v, want cycle 1830, run run-1830, phase ship", got)
	}
	if got := stamps[0]; got.Kind != signalcenter.KindShipWarning || got.Severity != signalcenter.SeverityInfo {
		t.Errorf("stamp kind %q severity %q, want ship.warning at INFO like the window records: ship.delivered means a lane delivered its record", got.Kind, got.Severity)
	}
}
