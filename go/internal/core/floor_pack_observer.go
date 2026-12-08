package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type keyFn func(ctx context.Context, in ReviewInput) (TreeKey, error)

type guardVerdict struct{ outcome, cause string }

func unjudged(cause string) guardVerdict { return guardVerdict{outcome: guardUnjudged, cause: cause} }

var refusingCauses = []string{causeDeadline, causeError, causeNoKey, causeTreeMoved}

func (v guardVerdict) refusesAt(caller signalcenter.LockCaller) bool {
	switch v.outcome {
	case guardRed:
		return true
	case guardUnjudged:
		return caller.IsGate() && slices.Contains(refusingCauses, v.cause)
	}
	return false
}

type packObserver struct {
	in      ReviewInput
	key     keyFn
	digest  func(changed []string) string
	skip    string
	ran     bool
	runCtx  context.Context
	changed []string
	key0    TreeKey
	reds    []string
	diag    string
	err     error
	elapsed time.Duration
}

func (o *packObserver) wrap(run RepoContractPackFn) RepoContractPackFn {
	return func(ctx context.Context, projectRoot, root string, changed []string) ([]string, string, error) {
		o.ran, o.runCtx, o.changed = true, ctx, changed
		o.key0, _ = o.key(ctx, o.in)
		started := time.Now()
		o.reds, o.diag, o.err = run(ctx, projectRoot, root, changed)
		o.elapsed = time.Since(started)
		return o.reds, o.diag, o.err
	}
}

func (o *packObserver) verdict(parent context.Context) guardVerdict {
	switch {
	case o.skip != "":
		return unjudged(o.skip)
	case !o.ran:
		return unjudged(causeNotRun)
	case len(o.reds) > 0:
		return guardVerdict{outcome: guardRed}
	case parent.Err() != nil:
		return unjudged(causeParentEnd)
	case errors.Is(o.runCtx.Err(), context.DeadlineExceeded):
		return unjudged(causeDeadline)
	case o.err != nil:
		return unjudged(causeError)
	}
	return o.keyed(parent)
}

func (o *packObserver) keyed(parent context.Context) guardVerdict {
	after, err := o.key(parent, o.in)
	switch {
	case !o.key0.Valid() || err != nil || !after.Valid():
		return unjudged(causeNoKey)
	case !o.key0.Matches(after):
		return unjudged(causeTreeMoved)
	}
	return guardVerdict{outcome: guardGreen}
}

func (o *packObserver) record(parent context.Context, tier, file string) guardVerdict {
	v := o.verdict(parent)
	r := floorReceipt{Tier: tier, Tree: o.key0.String(), Outcome: v.outcome, Cause: v.cause, ElapsedMS: o.elapsed.Milliseconds()}
	if o.ran {
		r.Tries = 1
		if o.digest != nil {
			r.Selection = o.digest(o.changed)
		}
	}
	if err := writeFloorReceipt(o.in.Workspace, file, r); err != nil {
		fmt.Fprintf(o.in.errOut(), "[build-floor] WARN the %s receipt was not written: %v\n", tier, err)
	}
	return v
}
