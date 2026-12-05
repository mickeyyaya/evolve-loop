package wave

import (
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type ShipWait struct {
	LastBeat   time.Time
	LastActive time.Time
	Beat       time.Duration
	Wait       time.Duration
	Position   int
	QueueLen   int
	OwnerPID   int
}

func (w ShipWait) Beaten() bool { return !w.LastBeat.IsZero() }

func (w ShipWait) settled() ShipWait {
	if w.Beaten() {
		return w
	}
	return ShipWait{}
}

func applyShipWait(c *Cycle, e signalcenter.Event) {
	at := eventTime(e)
	if e.Code != signalcenter.CodeShipWindowWaiting {
		c.ShipWait.LastActive = latest(c.ShipWait.LastActive, at)
		return
	}
	if at.After(c.ShipWait.LastBeat) {
		c.ShipWait = beatOf(c.ShipWait, e, at)
	}
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func beatOf(w ShipWait, e signalcenter.Event, at time.Time) ShipWait {
	w.LastBeat = at
	w.Beat = time.Duration(fieldInt(e, "beat_ms")) * time.Millisecond
	w.Wait = time.Duration(fieldInt(e, "wait_ms")) * time.Millisecond
	w.Position, w.QueueLen, w.OwnerPID = fieldInt(e, "position"), fieldInt(e, "queue_len"), fieldInt(e, "owner_pid")
	return w
}

func fieldInt(e signalcenter.Event, name string) int {
	n, _ := strconv.Atoi(e.Fields[name])
	return n
}
