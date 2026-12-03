package ciparitygate

import (
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func (g *Gates) acquireLock(at gateOrigin, req Request) (release func(), note string) {
	root := req.lockRoot()
	if root == "" {
		return g.lockDegraded(at, req, lockNoRoot, "lock unavailable: no project root")
	}
	path := ciparity.TierLockPath(root)
	start := g.now()
	deadline := start.Add(g.timeouts.TierLockWait)
	wait := signalcenter.LockWait{Cycle: req.Cycle, Phase: string(cyclestate.PhaseAudit), Origin: at.origin, Source: lockWaitSource, Gate: at.gate}
	queued := false
	for {
		rel, held, err := flock.TryLock(path)
		if err != nil {
			return g.lockDegraded(at, req, lockError, "lock unavailable: "+err.Error(), "path", path, "err", err.Error())
		}
		if !held {
			if queued {
				g.reportLockWait(wait, g.now().Sub(start), signalcenter.LockAcquired)
			}
			return rel, ""
		}
		queued = true
		polled := g.now()
		if polled.After(deadline) {
			g.reportLockWait(wait, polled.Sub(start), signalcenter.LockUnserialized)
			return g.lockDegraded(at, req, lockTimeout, "lock wait timed out (retake unserialized)", "path", path, "wait", g.timeouts.TierLockWait.String())
		}
		g.sleep(2 * time.Second)
	}
}

const lockWaitSource = "audit-ciparity-gate"

func (g *Gates) reportLockWait(wait signalcenter.LockWait, waited time.Duration, outcome signalcenter.LockOutcome) {
	wait.Waited, wait.Outcome = waited, outcome
	g.center().Emit(wait.Event())
}

func (g *Gates) lockDegraded(at gateOrigin, req Request, reason lockReason, text string, kv ...string) (release func(), note string) {
	g.warn(at, req, CodeTierLockUnavailable, text, append([]string{"reason", string(reason)}, kv...)...)
	return func() {}, ", " + text
}
