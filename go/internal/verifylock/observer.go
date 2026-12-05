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

const observerOrigin = "verifylock.Observer"

type Observer struct {
	Signals       *signalcenter.Center
	Cycle         int
	RunID         string
	Source        string
	Tokens        int
	Caller        signalcenter.LockCaller
	Tree          string
	LongWaitAfter time.Duration
}

func (o Observer) Acquire(ctx context.Context, projectRoot string, warn io.Writer) (func(), error) {
	o = o.tagged(ctx)
	queued := o.measureQueued()
	start := now()
	grant, err := AcquireProject(ctx, projectRoot, warn, o.claim())
	end := now()
	o.Signals.Emit(o.waitEvent(end.Sub(start), grant.Entry, err))
	if err != nil {
		return nil, err
	}
	return o.heldOnRelease(grant.Release, end, queued.atGrant()), nil
}

func (o Observer) claim() Claim {
	return Claim{Source: o.Source, Cycle: o.Cycle, Caller: string(o.Caller), Tree: o.Tree, LongWaitAfter: o.LongWaitAfter, OnLongWait: o.longWait}
}

func (o Observer) heldOnRelease(release func(), acquired time.Time, m holdMeasure) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			release()
			o.Signals.Emit(o.heldEvent(now().Sub(acquired), m))
		})
	}
}

func (o Observer) longWait(s Standing) {
	o.Signals.Emit(o.event(signalcenter.CodeHostVerifyLockLongWait, signalcenter.SeverityWarn,
		o.Source+" has waited "+s.Waited.Round(time.Second).String()+" at the host verification lock and keeps its place",
		map[string]string{
			"source": o.Source, "position": strconv.Itoa(s.Position), "queue_len": strconv.Itoa(s.QueueLen),
			"holder_pid": strconv.Itoa(s.HolderPID), "holder_source": s.HolderSource, "holder_cycle": strconv.Itoa(s.HolderCycle),
			"holder_caller": s.HolderCaller,
			"held_ms":       strconv.FormatInt(s.HeldFor.Milliseconds(), 10),
		}))
}

func (o Observer) heldEvent(held time.Duration, m holdMeasure) signalcenter.Event {
	return o.event(signalcenter.CodeHostVerifyLockHeld, signalcenter.SeverityInfo,
		o.Source+" held the host verification lock for "+held.Round(time.Millisecond).String(),
		m.fields(map[string]string{"source": o.Source, "held_ms": strconv.FormatInt(held.Milliseconds(), 10)}))
}

func (o Observer) waitEvent(waited time.Duration, entry Standing, err error) signalcenter.Event {
	return signalcenter.LockWait{
		Cycle: o.Cycle, RunID: o.RunID, Origin: observerOrigin, Source: o.Source, Waited: waited, Outcome: lockOutcome(err),
		Queue: &signalcenter.LockQueue{Position: entry.Position, QueueLen: entry.QueueLen}, Tokens: o.Tokens,
		Caller: o.Caller, Tree: o.Tree,
	}.Event()
}

func lockOutcome(err error) signalcenter.LockOutcome {
	switch {
	case errors.Is(err, ErrAbandoned):
		return signalcenter.LockAbandoned
	case err != nil:
		return signalcenter.LockUnserialized
	}
	return signalcenter.LockAcquired
}

func (o Observer) event(code signalcenter.Code, severity signalcenter.Severity, reason string, fields map[string]string) signalcenter.Event {
	return signalcenter.Event{
		Cycle: o.Cycle, RunID: o.RunID, Module: signalcenter.ModuleHost, Origin: observerOrigin,
		Kind: signalcenter.KindLoopWarning, Code: code, Severity: severity, Reason: reason, Fields: o.withTokens(fields),
	}
}

func (o Observer) withTokens(fields map[string]string) map[string]string {
	if o.Tokens > 0 {
		fields["tokens"] = strconv.Itoa(o.Tokens)
	}
	if o.Caller != "" {
		fields["caller"] = string(o.Caller)
	}
	if o.Tree != "" {
		fields["tree"] = o.Tree
	}
	return fields
}
