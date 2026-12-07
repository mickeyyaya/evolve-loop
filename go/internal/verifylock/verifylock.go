// Package verifylock serializes the host's expensive go-test verification runs.
package verifylock

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/plane"
)

const lockFileName = "evolve-verify.lock"

const WaitNoteText = "for the host verification lock"

var pollInterval = 250 * time.Millisecond

var waitNoteAfter = 5 * time.Second

var renoteEvery = 60 * time.Second

const DefaultLongWaitAfter = 15 * time.Minute

var ErrAbandoned = errors.New("the context ended in the queue")

type Claim struct {
	Source        string
	Cycle         int
	Caller        string
	Tree          string
	LongWaitAfter time.Duration
	OnLongWait    func(Standing)
}

type Standing struct {
	Position     int
	QueueLen     int
	Waited       time.Duration
	HolderPID    int
	HolderSource string
	HolderCycle  int
	HolderCaller string
	HeldFor      time.Duration
}

type Grant struct {
	Release func()
	Entry   Standing
	Final   Standing
}

func Acquire(ctx context.Context, projectRoot string, warn io.Writer) (func(), error) {
	grant, err := AcquireProject(ctx, projectRoot, warn, Claim{})
	return grant.Release, err
}

func AcquireProject(ctx context.Context, projectRoot string, warn io.Writer, claim Claim) (Grant, error) {
	path, hub := LockPath(projectRoot)
	if !hub && warn != nil {
		fmt.Fprintf(warn, "[verify] WARN: hub lock unresolvable for %s — degrading to a PER-WORKTREE lock (%s): concurrent lanes are NOT serialized\n", projectRoot, path)
	}
	return AcquireClaim(ctx, path, warn, claim)
}

func LockPath(projectRoot string) (path string, hub bool) {
	if info, err := plane.Classify(projectRoot); err == nil {
		if common, cerr := plane.CommonGitDir(info); cerr == nil {
			return filepath.Join(common, lockFileName), true
		}
	}
	return filepath.Join(projectRoot, ".evolve", lockFileName), false
}

type waiter struct {
	lockPath string
	lock     *os.File
	queue    *ticket
	warn     io.Writer
	claim    Claim
	start    time.Time
	nextNote time.Duration
	position int
	queueLen int
	longDone bool
}

func (w *waiter) standing() Standing {
	s := Standing{Position: w.position, QueueLen: w.queueLen, Waited: time.Since(w.start)}
	if rec, ok := readHolder(w.lockPath); ok {
		s.HolderPID, s.HolderSource, s.HolderCycle, s.HolderCaller = rec.PID, rec.Source, rec.Cycle, rec.Caller
		s.HeldFor = time.Since(rec.StartedAt)
	}
	return s
}

func (c Claim) longWaitMark() time.Duration {
	if c.LongWaitAfter <= 0 {
		return DefaultLongWaitAfter
	}
	return c.LongWaitAfter
}

func (w *waiter) longWaitIfDue() {
	if w.longDone || time.Since(w.start) < w.claim.longWaitMark() {
		return
	}
	w.longDone = true
	s := w.standing()
	if w.warn != nil {
		fmt.Fprintf(w.warn, "[verify] WARN: wait %s%s; the caller keeps its place in the queue%s — %s\n", roundWait(s.Waited), w.atPosition(), holderLine(s), w.lockPath)
	}
	if w.claim.OnLongWait != nil {
		w.claim.OnLongWait(s)
	}
}

func (w *waiter) noteAbandoned(s Standing) {
	if w.warn == nil {
		return
	}
	at := ""
	if s.Position != 0 {
		at = fmt.Sprintf(" at queue position %d of %d", s.Position, s.QueueLen)
	}
	fmt.Fprintf(w.warn, "[verify] WARN: the context of the caller ended%s after a wait of %s, so the caller did not get the lock — %s\n", at, roundWait(s.Waited), w.lockPath)
}

func (w *waiter) atPosition() string {
	if w.position == 0 {
		return ""
	}
	return fmt.Sprintf(" at queue position %d of %d", w.position, w.queueLen)
}

func holderLine(s Standing) string {
	if s.HolderPID == 0 {
		return ""
	}
	if s.HolderSource == "" {
		return fmt.Sprintf("; holder pid %d for %s", s.HolderPID, roundWait(s.HeldFor))
	}
	return fmt.Sprintf("; holder %s cycle %d pid %d for %s", s.HolderSource, s.HolderCycle, s.HolderPID, roundWait(s.HeldFor))
}

func AcquireAt(ctx context.Context, lockPath string, warn io.Writer) (func(), error) {
	grant, err := AcquireClaim(ctx, lockPath, warn, Claim{})
	return grant.Release, err
}

func AcquireClaim(ctx context.Context, lockPath string, warn io.Writer, claim Claim) (Grant, error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		return Grant{}, fmt.Errorf("verifylock: %w", err)
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return Grant{}, fmt.Errorf("verifylock: %w", err)
	}
	w := &waiter{lockPath: lockPath, lock: f, warn: warn, claim: claim, start: time.Now(), nextNote: waitNoteAfter}
	w.join()
	grant := Grant{}
	for first := true; ; first = false {
		got, err := w.turn()
		if first {
			grant.Entry = w.standing()
		}
		if err != nil {
			grant.Final = w.standing()
			w.abandon()
			return grant, err
		}
		if got {
			break
		}
		w.noteIfDue()
		w.longWaitIfDue()
		select {
		case <-ctx.Done():
			grant.Final = w.standing()
			w.noteAbandoned(grant.Final)
			w.abandon()
			return grant, fmt.Errorf("verifylock: %w: %w", ErrAbandoned, ctx.Err())
		case <-time.After(pollInterval):
		}
	}
	w.queue.remove()
	grant.Final = w.standing()
	if err := writeHolderRecord(f, claim); err != nil && warn != nil {
		fmt.Fprintf(warn, "[verify] WARN: holder record not written to %s: %v\n", lockPath, err)
	}
	grant.Release = releaseFunc(f)
	return grant, nil
}

func (w *waiter) join() {
	dir := queueDirFor(w.lockPath)
	q, err := enqueue(dir)
	if err != nil {
		w.warnUnordered(dir, err)
		return
	}
	w.queue = q
}

func (w *waiter) warnUnordered(dir string, err error) {
	if w.warn != nil {
		fmt.Fprintf(w.warn, "[verify] WARN: queue folder %s is unusable (%v) — polling the host verification lock without order\n", dir, err)
	}
}

func (w *waiter) turn() (bool, error) {
	w.position, w.queueLen = 0, 0
	if w.queue != nil {
		pos, n, err := w.queue.sweepAndRank()
		if err != nil {
			w.warnUnordered(w.queue.dir, err)
			w.queue.remove()
			w.queue = nil
		} else {
			w.position, w.queueLen = pos, n
		}
	}
	if w.queue != nil && w.position != 1 {
		return false, nil
	}
	err := flock(int(w.lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
		return false, fmt.Errorf("verifylock: flock: %w", err)
	}
	return false, nil
}

func (w *waiter) abandon() {
	w.queue.remove()
	_ = w.lock.Close()
}

func (w *waiter) noteIfDue() {
	waited := time.Since(w.start)
	if w.warn == nil || waited <= w.nextNote {
		return
	}
	fmt.Fprintf(w.warn, "[verify] single-flight: waiting %s "+WaitNoteText+" (another process holds it)%s%s — %s\n", roundWait(waited), w.positionNote(), w.holderNote(), w.lockPath)
	w.nextNote += renoteEvery
}

func (w *waiter) positionNote() string {
	if w.position == 0 {
		return ""
	}
	return fmt.Sprintf(", queue position %d of %d", w.position, w.queueLen)
}

func (w *waiter) holderNote() string {
	rec, ok := readHolder(w.lockPath)
	if !ok {
		return ""
	}
	return fmt.Sprintf(", holder pid %d", rec.PID)
}

func roundWait(d time.Duration) time.Duration {
	if d < time.Second {
		return d.Round(time.Millisecond)
	}
	return d.Round(time.Second)
}

func releaseFunc(f *os.File) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			_ = f.Truncate(0)
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
		})
	}
}
