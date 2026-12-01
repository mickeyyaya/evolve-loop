package verifylock

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var now = time.Now

type Observer struct {
	Signals       *signalcenter.Center
	Cycle         int
	RunID         string
	Source        string
	Tokens        int
	LongWaitAfter time.Duration
}

func (o Observer) Acquire(ctx context.Context, projectRoot string, warn io.Writer) (func(), error) {
	start := now()
	grant, err := AcquireProject(ctx, projectRoot, warn, o.claim())
	end := now()
	o.Signals.Emit(o.waitEvent(end.Sub(start), grant.Entry, err))
	if err != nil {
		return nil, err
	}
	return o.heldOnRelease(grant.Release, end), nil
}

func (o Observer) claim() Claim {
	return Claim{Source: o.Source, Cycle: o.Cycle, LongWaitAfter: o.LongWaitAfter, OnLongWait: o.longWait}
}

func (o Observer) heldOnRelease(release func(), acquired time.Time) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			release()
			o.Signals.Emit(o.heldEvent(now().Sub(acquired)))
		})
	}
}

func (o Observer) longWait(s Standing) {
	o.Signals.Emit(o.event(signalcenter.CodeHostVerifyLockLongWait, signalcenter.SeverityWarn,
		o.Source+" has waited "+s.Waited.Round(time.Second).String()+" at the host verification lock and keeps its place",
		map[string]string{
			"source": o.Source, "position": strconv.Itoa(s.Position), "queue_len": strconv.Itoa(s.QueueLen),
			"holder_pid": strconv.Itoa(s.HolderPID), "holder_source": s.HolderSource, "holder_cycle": strconv.Itoa(s.HolderCycle),
			"held_ms": strconv.FormatInt(s.HeldFor.Milliseconds(), 10),
		}))
}

func (o Observer) heldEvent(held time.Duration) signalcenter.Event {
	return o.event(signalcenter.CodeHostVerifyLockHeld, signalcenter.SeverityInfo,
		o.Source+" held the host verification lock for "+held.Round(time.Millisecond).String(),
		map[string]string{"source": o.Source, "held_ms": strconv.FormatInt(held.Milliseconds(), 10)})
}

func (o Observer) waitEvent(waited time.Duration, entry Standing, err error) signalcenter.Event {
	outcome, severity := "acquired", signalcenter.SeverityInfo
	switch {
	case errors.Is(err, ErrAbandoned):
		outcome, severity = "abandoned", signalcenter.SeverityWarn
	case err != nil:
		outcome, severity = "unserialized", signalcenter.SeverityWarn
	}
	return o.event(signalcenter.CodeHostVerifyLockWait, severity,
		o.Source+" waited "+waited.Round(time.Millisecond).String()+" at the host verification lock: "+outcome,
		map[string]string{
			"source": o.Source, "wait_ms": strconv.FormatInt(waited.Milliseconds(), 10), "outcome": outcome,
			"position": strconv.Itoa(entry.Position), "queue_len": strconv.Itoa(entry.QueueLen),
		})
}

func (o Observer) event(code signalcenter.Code, severity signalcenter.Severity, reason string, fields map[string]string) signalcenter.Event {
	return signalcenter.Event{
		Cycle: o.Cycle, RunID: o.RunID, Module: signalcenter.ModuleHost, Origin: "verifylock.Observer",
		Kind: signalcenter.KindLoopWarning, Code: code, Severity: severity, Reason: reason, Fields: o.withTokens(fields),
	}
}

func (o Observer) withTokens(fields map[string]string) map[string]string {
	if o.Tokens > 0 {
		fields["tokens"] = strconv.Itoa(o.Tokens)
	}
	return fields
}
