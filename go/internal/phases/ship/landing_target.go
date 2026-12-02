package ship

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func (o *Options) landingTarget() landing.Target {
	if o.source != policy.MainSourceLocal {
		return landing.RemoteTarget{}
	}
	return landing.HubTarget{Plane: o.planeOfMain, Lock: o.lockPlane}
}

func (o *Options) planeOfMain(ctx context.Context) (string, error) {
	resolve := o.ResolveMain
	if resolve == nil {
		resolve = mainsource.Resolve
	}
	main, err := resolve(ctx, o.ProjectRoot)
	if err != nil {
		return "", err
	}
	if main.Source != policy.MainSourceLocal || main.Plane == "" {
		return "", fmt.Errorf("integration.main_source resolved to %q with plane %q", main.Source, main.Plane)
	}
	return main.Plane, nil
}

func (o *Options) lockPlane(plane string) (func(), error) {
	if samePath(plane, o.ProjectRoot) {
		return func() {}, nil
	}
	return (&Options{ProjectRoot: plane, shipLock: o.shipLock}).acquireShipLock()
}

func samePath(a, b string) bool {
	return resolvedPath(a) == resolvedPath(b)
}

func resolvedPath(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return filepath.Clean(p)
}

func publishLanding(ctx context.Context, opts *Options, res *RunResult, req landing.PushRequest, in landing.Integration) error {
	err := publishWith(ctx, opts, res, req, func(r landing.PushRequest) (landing.PushResult, error) {
		return opts.landing().Publish(ctx, r, in)
	})
	if err == nil && !opts.DryRun && opts.source == policy.MainSourceLocal {
		opts.writeLaneRecord(ctx, res, in.Commit)
	}
	return err
}

func (o *Options) writeLaneRecord(ctx context.Context, res *RunResult, commit string) {
	plane, err := o.planeOfMain(ctx)
	if err == nil {
		tier := integration.TierResult{Name: integration.LaneFloorTier, Green: true}
		_, err = integration.WriteLaneRecord(filepath.Join(paths.EvolveDirOf(plane), integration.LocalCIDir), commit, []integration.TierResult{tier}, o.clock())
	}
	if err != nil {
		res.Logs = append(res.Logs, "[ship] WARN: the lane record of "+commit+" was not written: "+err.Error())
	}
}
