package ship

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func (o *Options) landing() *landing.Landing {
	if o.land == nil {
		o.land = o.wiredLanding()
	}
	return o.land
}

func (o *Options) wiredLanding() *landing.Landing {
	opts := []landing.Option{
		landing.WithRun(phaseName, o.CycleID, o.RunID),
		landing.WithSignals(func() *signalcenter.Center { return o.Signals }),
	}
	if o.Sleep != nil {
		opts = append(opts, landing.WithSleep(o.Sleep))
	}
	if o.CredentialSource != nil {
		opts = append(opts, landing.WithCredentialProbe(o.observeCredential))
	}
	return landing.New(
		func(ctx context.Context, args []string, stdout, stderr io.Writer) (int, error) {
			return o.run(ctx, "git", args, stdout, stderr)
		},
		func() landing.Streams { return landing.Streams{Stdout: o.Stdout, Stderr: o.Stderr} },
		opts...).Targeting(o.landingTarget())
}

func logTo(res *RunResult) func(string) {
	return func(line string) { res.Logs = append(res.Logs, line) }
}

func pushWithRepair(ctx context.Context, opts *Options, res *RunResult, req landing.PushRequest) error {
	return publishWith(ctx, opts, res, req, func(r landing.PushRequest) (landing.PushResult, error) {
		return opts.landing().Push(ctx, r)
	})
}

func publishWith(ctx context.Context, opts *Options, res *RunResult, req landing.PushRequest, publish func(landing.PushRequest) (landing.PushResult, error)) error {
	if err := requireShipWindow(ctx, res); err != nil {
		return err
	}
	req.DryRun, req.RepairAttempted, req.Log = opts.DryRun, opts.repairAttempted[core.CodeGitPushRejected], logTo(res)
	out, err := publish(req)
	if out.RepairAttempted {
		ensureRepairMap(opts)
		opts.repairAttempted[core.CodeGitPushRejected] = true
		res.RepairAttempted = string(core.CodeGitPushRejected)
	}
	if out.RepairOutcome != "" {
		res.RepairOutcome = string(out.RepairOutcome)
	}
	if err == nil {
		res.CommitSHA = out.Head
	}
	return err
}

func writeShipBinding(opts *Options, committedTree, commitSHA string) error {
	cid, ok, err := cycleIDForShip(opts)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no cycle_id in cycle-state.json")
	}
	return opts.landing().WriteBinding(core.RunWorkspacePath(opts.ProjectRoot, cid), dossier.ShipBinding{
		AuditBoundTreeSHA: opts.internalAuditBoundTreeSHA,
		TreeSHACommitted:  committedTree,
		CommitSHA:         strings.TrimSpace(commitSHA),
		Cycle:             cid,
	})
}

func isAncestor(ctx context.Context, opts *Options, anc, desc string) bool {
	return opts.landing().IsAncestor(ctx, anc, desc)
}

func captureGitOutput(ctx context.Context, opts *Options, args ...string) (string, error) {
	return opts.landing().Capture(ctx, args...)
}
