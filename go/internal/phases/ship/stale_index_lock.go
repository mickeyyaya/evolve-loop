package ship

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const staleIndexLockMinAge = 2 * time.Minute

const CodeStaleIndexLockCleared signalcenter.Code = "SHIP_STALE_INDEX_LOCK_CLEARED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleShip, CodeStaleIndexLockCleared, "the ship stage removed a stale git index.lock of the cycle worktree before it staged. No process held the file, and it was older than the minimum age. fields.path, fields.size_bytes and fields.age_seconds name the removed lock. A killed git call leaves such a lock")
}

func (o *Options) indexLockHeld(ctx context.Context, path string) bool {
	if o.lockHolder != nil {
		return o.lockHolder(ctx, path)
	}
	var out strings.Builder
	exit, err := o.run(ctx, "lsof", []string{"-t", "--", path}, &out, io.Discard)
	return err != nil || exit != 1 || strings.TrimSpace(out.String()) != ""
}

func (s *worktreeShip) indexLockPath() (string, bool) {
	out, err := captureGitOutputAtDir(s.ctx, s.opts, s.worktree, "rev-parse", "--absolute-git-dir")
	if err != nil {
		s.result.Logs = append(s.result.Logs, "[ship] WARN: gitdir of the worktree not resolved; index.lock not checked: "+err.Error())
		return "", false
	}
	gitDir := strings.TrimSpace(out)
	if gitDir == "" || strings.ContainsAny(gitDir, "\r\n") || !filepath.IsAbs(gitDir) {
		s.result.Logs = append(s.result.Logs, "[ship] WARN: gitdir of the worktree is not one absolute path; index.lock not checked: "+strconv.Quote(out))
		return "", false
	}
	return filepath.Join(gitDir, "index.lock"), true
}

func sameLockFile(a, b os.FileInfo) bool {
	return b.Mode().IsRegular() && os.SameFile(a, b) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}

func (s *worktreeShip) clearStaleIndexLock() {
	lock, ok := s.indexLockPath()
	if !ok {
		return
	}
	info, err := os.Lstat(lock)
	if err != nil {
		return
	}
	if !info.Mode().IsRegular() {
		s.result.Logs = append(s.result.Logs, "[ship] WARN: index.lock is not a regular file; kept: "+lock)
		return
	}
	age := s.opts.clock().Sub(info.ModTime())
	if age < staleIndexLockMinAge || s.opts.indexLockHeld(s.ctx, lock) {
		return
	}
	if again, err := os.Lstat(lock); err != nil || !sameLockFile(info, again) {
		s.result.Logs = append(s.result.Logs, "[ship] WARN: index.lock changed while its holder was checked; kept: "+lock)
		return
	}
	if err := os.Remove(lock); err != nil {
		s.result.Logs = append(s.result.Logs, "[ship] WARN: stale index.lock not removed: "+err.Error())
		return
	}
	fields := map[string]string{
		"path":        lock,
		"size_bytes":  strconv.FormatInt(info.Size(), 10),
		"age_seconds": strconv.FormatInt(int64(age/time.Second), 10),
	}
	s.result.Logs = append(s.result.Logs, "[ship] WARN: removed stale unheld index.lock "+lock+" (age "+age.Round(time.Second).String()+")")
	s.opts.Signals.Emit(signalcenter.Event{
		Cycle: s.opts.CycleID, RunID: s.opts.RunID, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "clearStaleIndexLock",
		Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityWarn, Code: CodeStaleIndexLockCleared,
		Reason: "stale unheld index.lock removed before staging", Fields: fields,
	})
}
