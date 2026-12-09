// Package shipwindow is the lease that serializes the audit-binding-to-ship-push window across concurrent lanes.
// See docs/architecture/packages/internal-shipwindow.md.
package shipwindow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

const FileName = "ship-window.lock"

const DefaultTTL = 15 * time.Minute

const (
	queueDirName = "ship-window.queue"
	defaultPoll  = 500 * time.Millisecond
)

var ticketSeq uint64

var (
	marshalRecord = json.Marshal
	linkLease     = os.Link
)

type Options struct {
	TTL          time.Duration
	Now          func() time.Time
	Alive        func(pid int) bool
	Poll         time.Duration
	OwnerPID     int
	OnStaleBreak func(StaleHolder)
	MaxHold      time.Duration
	LandGrace    time.Duration
	Ticker       Ticker
	OnLost       func(*LostError)
	OnAcquired   func(Acquired)
	OnReleased   func(Released)
	OnWaiting    func(Waiting)
	WaitBeat     time.Duration
}

const (
	OutcomeAcquired  = "acquired"
	OutcomeCancelled = "cancelled"
	OutcomeError     = "error"
	OutcomeReleased  = "released"
	OutcomeLost      = "lost"
)

const (
	HolderShip     = "ship"
	HolderRecovery = "recovery"
)

type Acquired struct {
	Wait    time.Duration
	Outcome string
}

func (a Acquired) Abnormal() bool { return a.Outcome != OutcomeAcquired }

func (a Acquired) Fields(holder string) map[string]string {
	return map[string]string{"holder": holder, "wait_ms": strconv.FormatInt(a.Wait.Milliseconds(), 10), "outcome": a.Outcome}
}

type Released struct {
	Hold    time.Duration
	Outcome string
}

func (r Released) Abnormal() bool { return r.Outcome != OutcomeReleased }

func (r Released) Fields(holder string) map[string]string {
	return map[string]string{"holder": holder, "hold_ms": strconv.FormatInt(r.Hold.Milliseconds(), 10), "outcome": r.Outcome}
}

type StaleHolder struct {
	OwnerPID    int
	HeartbeatAt string
}

func (h StaleHolder) Reason() string {
	return fmt.Sprintf("ship-window lease of pid %d broken at the TTL (heartbeat %s)", h.OwnerPID, h.HeartbeatAt)
}

func (h StaleHolder) Fields() map[string]string {
	return map[string]string{"owner_pid": strconv.Itoa(h.OwnerPID), "heartbeat_at": h.HeartbeatAt}
}

type heldKey struct{}

func WithHeld(ctx context.Context, l *Lease) context.Context {
	return context.WithValue(ctx, heldKey{}, l)
}

func Held(ctx context.Context) bool {
	l, _ := ctx.Value(heldKey{}).(*Lease)
	return l != nil
}

func (o Options) normalized() Options {
	if o.TTL <= 0 {
		o.TTL = DefaultTTL
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Alive == nil {
		o.Alive = pidAlive
	}
	if o.MaxHold <= 0 {
		o.MaxHold = DefaultMaxHold
	}
	if o.LandGrace <= 0 {
		o.LandGrace = DefaultLandGrace
	}
	if o.Ticker == nil {
		o.Ticker = realTicker
	}
	if o.Poll <= 0 {
		o.Poll = defaultPoll
	}
	if o.WaitBeat <= 0 {
		o.WaitBeat = DefaultWaitBeat
	}
	if o.OwnerPID == 0 {
		o.OwnerPID = os.Getpid()
	}
	return o
}

type record struct {
	OwnerPID    int    `json:"owner_pid"`
	HeartbeatAt string `json:"heartbeat_at"`
	Token       string `json:"token"`
}

type Lease struct {
	path       string
	token      string
	beat       *beat
	grantedAt  time.Time
	now        func() time.Time
	onReleased func(Released)
	reported   atomic.Bool
}

func NextTicketName(now time.Time, pid int) string {
	return fmt.Sprintf("%020d-%09d-%d", now.UnixNano(), atomic.AddUint64(&ticketSeq, 1), pid)
}

func PathIn(evolveDir string) string {
	return filepath.Join(evolveDir, FileName)
}

func Acquire(ctx context.Context, evolveDir string, opts Options) (*Lease, error) {
	o := opts.normalized()
	requested := o.Now()
	l, err := acquire(ctx, evolveDir, o)
	settled := o.Now()
	if l != nil {
		l.grantedAt, l.now, l.onReleased = settled, o.Now, o.OnReleased
	}
	if o.OnAcquired != nil {
		o.OnAcquired(Acquired{Wait: settled.Sub(requested), Outcome: acquireOutcome(err)})
	}
	return l, err
}

func acquireOutcome(err error) string {
	switch {
	case err == nil:
		return OutcomeAcquired
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return OutcomeCancelled
	}
	return OutcomeError
}

func acquire(ctx context.Context, evolveDir string, o Options) (*Lease, error) {
	queueDir := filepath.Join(evolveDir, queueDirName)
	if err := os.MkdirAll(queueDir, 0o755); err != nil {
		return nil, fmt.Errorf("shipwindow: queue dir: %w", err)
	}
	startedAt := o.Now()
	ticket := NextTicketName(startedAt, o.OwnerPID)
	ticketPath := filepath.Join(queueDir, ticket)
	if err := os.WriteFile(ticketPath, []byte(strconv.Itoa(o.OwnerPID)+"\n"), 0o644); err != nil {
		return nil, fmt.Errorf("shipwindow: enqueue: %w", err)
	}
	waiting := newWaitBeat(evolveDir, queueDir, ticket, startedAt, o)
	for {
		l, err := tryAcquire(evolveDir, queueDir, ticket, o)
		if err != nil || l != nil {
			_ = os.Remove(ticketPath)
			if l != nil {
				l.startBeat(ctx, o)
			}
			return l, err
		}
		waiting.tick()
		select {
		case <-ctx.Done():
			_ = os.Remove(ticketPath)
			return nil, ctx.Err()
		case <-time.After(o.Poll):
		}
	}
}

func tryAcquire(evolveDir, queueDir, ticket string, o Options) (*Lease, error) {
	head, err := queueHead(queueDir, ticket, o.Alive)
	if err != nil {
		return nil, err
	}
	if head != ticket {
		return nil, nil
	}
	lockPath := PathIn(evolveDir)
	h, err := liveHolder(lockPath, o)
	if err != nil {
		return nil, err
	}
	if h.live {
		return nil, nil
	}
	if h.present {
		breakPath := lockPath + ".breaking." + ticket
		if rerr := os.Rename(lockPath, breakPath); rerr == nil {
			_ = os.Remove(breakPath)
			reportStaleBreak(o, h.rec)
		} else if !errors.Is(rerr, os.ErrNotExist) {
			return nil, fmt.Errorf("shipwindow: break stale lease: %w", rerr)
		}
	}
	b, err := marshalRecord(record{
		OwnerPID:    o.OwnerPID,
		HeartbeatAt: o.Now().UTC().Format(time.RFC3339Nano),
		Token:       ticket,
	})
	if err != nil {
		return nil, fmt.Errorf("shipwindow: marshal: %w", err)
	}
	tmp := lockPath + ".tmp." + ticket
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("shipwindow: stage lease: %w", err)
	}
	linkErr := linkLease(tmp, lockPath)
	_ = os.Remove(tmp)
	if linkErr != nil {
		if errors.Is(linkErr, os.ErrExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("shipwindow: create lease: %w", linkErr)
	}
	return &Lease{path: lockPath, token: ticket}, nil
}

func reportStaleBreak(o Options, rec record) {
	if o.OnStaleBreak != nil && rec.OwnerPID > 0 && o.Alive(rec.OwnerPID) {
		o.OnStaleBreak(StaleHolder{OwnerPID: rec.OwnerPID, HeartbeatAt: rec.HeartbeatAt})
	}
}

func queueHead(queueDir, own string, alive func(int) bool) (string, error) {
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		return "", fmt.Errorf("shipwindow: read queue: %w", err)
	}
	for _, e := range entries {
		name := e.Name()
		if name == own {
			return own, nil
		}
		if !ticketLive(name, alive) {
			_ = os.Remove(filepath.Join(queueDir, name))
			continue
		}
		return name, nil
	}
	return "", fmt.Errorf("shipwindow: own ticket %s missing from queue", own)
}

func ticketLive(name string, alive func(int) bool) bool {
	pid := ticketPID(name)
	return pid <= 0 || alive(pid)
}

func ticketPID(name string) int {
	i := strings.LastIndexByte(name, '-')
	if i < 0 {
		return 0
	}
	pid, err := strconv.Atoi(name[i+1:])
	if err != nil {
		return 0
	}
	return pid
}

func readRecord(path string) (record, bool, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, false, nil
	}
	if err != nil {
		return record{}, false, err
	}
	var r record
	if jerr := json.Unmarshal(raw, &r); jerr != nil {
		return record{}, true, fmt.Errorf("shipwindow: parse %s: %w", path, jerr)
	}
	return r, true, nil
}

func (l *Lease) Release() error {
	if l.beat != nil {
		l.stopBeat()
	}
	err := l.removeIfOwned()
	if l.onReleased != nil && l.reported.CompareAndSwap(false, true) {
		outcome := OutcomeReleased
		if l.Err() != nil {
			outcome = OutcomeLost
		}
		l.onReleased(Released{Hold: l.now().Sub(l.grantedAt), Outcome: outcome})
	}
	return err
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	serr := p.Signal(syscall.Signal(0))
	return serr == nil || errors.Is(serr, syscall.EPERM)
}

func HeldBy(evolveDir string, pid int) bool {
	rec, ok, err := readRecord(PathIn(evolveDir))
	return err == nil && ok && pid > 0 && rec.OwnerPID == pid && pidAlive(pid)
}
