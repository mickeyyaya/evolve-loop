package ship

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

func undoStrandedConsumption(ctx context.Context, opts *Options, res *RunResult) error {
	if opts.Class != ClassCycle || opts.DryRun || opts.PushOnly {
		return nil
	}
	worktree, fromWorktree, err := landingTree(opts)
	if err != nil || !fromWorktree {
		return nil
	}
	if records, _ := os.ReadDir(filepath.Join(worktree, filepath.FromSlash(consumedRel))); len(records) == 0 {
		return nil
	}
	return newWorktreeShip(ctx, opts, res, "", worktree).undoUnprovenConsumption()
}

func (s *worktreeShip) undoUnprovenConsumption() error {
	names, err := s.stagedShipConsumptions()
	if err != nil || len(names) == 0 {
		return err
	}
	release, err := s.opts.acquireShipLock()
	if err != nil {
		return shipErr(core.CodeGitIO, core.ShipClassTransient, core.StageAtomicShip,
			"ship: acquire integrator lock (.evolve/ship.lock): "+err.Error())
	}
	defer release()
	_, proven, err := readLandingIntent(s.opts)
	if err != nil || proven {
		return err
	}
	for _, name := range names {
		if err := s.undoConsumption(name); err != nil {
			return err
		}
	}
	s.logf("[ship] undid %d inbox consumption(s) that a stopped ship left staged with no landing intent; this ship consumes them again", len(names))
	return nil
}

func (s *worktreeShip) stagedShipConsumptions() ([]string, error) {
	out, err := s.undoGit("-c", "core.quotePath=false", "diff", "--cached", "--name-status", "--no-renames", "--", inboxRel)
	if err != nil {
		return nil, err
	}
	added, removed := map[string]string{}, map[string]bool{}
	var order []string
	for _, line := range strings.Split(out, "\n") {
		status, path, _ := strings.Cut(line, "\t")
		switch status {
		case "A":
			added[path] = filepath.Base(path)
			order = append(order, path)
		case "D":
			removed[path] = true
		}
	}
	var names []string
	for _, path := range order {
		src, dst := consumptionPair(added[path])
		if path == dst && removed[src] && s.carriesShipMark(dst) {
			names = append(names, added[path])
		}
	}
	return names, nil
}

func (s *worktreeShip) carriesShipMark(rel string) bool {
	raw, err := os.ReadFile(filepath.Join(s.worktree, filepath.FromSlash(rel)))
	if err != nil {
		return false
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		return false
	}
	mark, _ := doc[inboxbatch.ConsumedField].(map[string]any)
	return mark["via"] == consumedViaShip
}

func (s *worktreeShip) undoConsumption(name string) error {
	src, dst := consumptionPair(name)
	if _, err := s.undoGit("reset", "-q", "--", src, dst); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(s.worktree, filepath.FromSlash(dst))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s.undoFailure(err)
	}
	_, err := s.undoGit("checkout", "--", src)
	return err
}

func (s *worktreeShip) undoGit(args ...string) (string, error) {
	out, err := captureGitOutputAtDir(s.ctx, s.opts, s.worktree, args...)
	if err != nil {
		return "", s.undoFailure(err)
	}
	return out, nil
}

func (s *worktreeShip) undoFailure(err error) error {
	return shipErr(core.CodeGitStageFailed, core.ShipClassTransient, core.StageAtomicShip,
		fmt.Sprintf("ship: ship cannot undo the inbox consumption that a stopped ship left staged: %v", err), "worktree", s.worktree)
}
