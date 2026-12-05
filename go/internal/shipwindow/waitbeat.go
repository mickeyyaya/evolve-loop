package shipwindow

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

const (
	DefaultWaitBeat  = 5 * time.Minute
	SilentAfterBeats = 2
)

type Waiting struct {
	Wait             time.Duration
	Beat             time.Duration
	Position         int
	QueueLen         int
	OwnerPID         int
	OwnerHeartbeatAt string
}

func (w Waiting) Fields(holder string) map[string]string {
	return map[string]string{
		"holder":             holder,
		"wait_ms":            strconv.FormatInt(w.Wait.Milliseconds(), 10),
		"beat_ms":            strconv.FormatInt(w.Beat.Milliseconds(), 10),
		"owner_pid":          strconv.Itoa(w.OwnerPID),
		"owner_heartbeat_at": w.OwnerHeartbeatAt,
	}
}

type holder struct {
	rec     record
	present bool
	live    bool
}

func liveHolder(lockPath string, o Options) (holder, error) {
	rec, ok, err := readRecord(lockPath)
	if err != nil && !ok {
		return holder{}, fmt.Errorf("shipwindow: read lease: %w", err)
	}
	if err != nil {
		rec = record{}
	}
	live := ok && runlease.OwnerLive(runlease.Lease{OwnerPID: rec.OwnerPID, HeartbeatAt: rec.HeartbeatAt}, o.Now(), o.TTL, o.Alive)
	return holder{rec: rec, present: ok, live: live}, nil
}

type waitBeat struct {
	o         Options
	lockPath  string
	queueDir  string
	ticket    string
	startedAt time.Time
	dueAt     time.Time
}

func newWaitBeat(evolveDir, queueDir, ticket string, start time.Time, o Options) *waitBeat {
	return &waitBeat{o: o, lockPath: PathIn(evolveDir), queueDir: queueDir, ticket: ticket, startedAt: start, dueAt: start.Add(o.WaitBeat)}
}

func (w *waitBeat) tick() {
	if w.o.OnWaiting == nil {
		return
	}
	now := w.o.Now()
	if now.Before(w.dueAt) {
		return
	}
	h, err := liveHolder(w.lockPath, w.o)
	if err != nil || !h.live {
		return
	}
	position, queueLen := queueStanding(w.queueDir, w.ticket, w.o.Alive)
	w.dueAt = now.Add(w.o.WaitBeat)
	w.o.OnWaiting(Waiting{
		Wait: now.Sub(w.startedAt), Beat: w.o.WaitBeat, Position: position, QueueLen: queueLen,
		OwnerPID: h.rec.OwnerPID, OwnerHeartbeatAt: h.rec.HeartbeatAt,
	})
}

func queueStanding(queueDir, own string, alive func(int) bool) (position, queueLen int) {
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		return 0, 0
	}
	for _, e := range entries {
		if !ticketLive(e.Name(), alive) {
			continue
		}
		queueLen++
		if e.Name() == own {
			position = queueLen
		}
	}
	return position, queueLen
}
