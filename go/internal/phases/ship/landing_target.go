package ship

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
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
	return publishWith(ctx, opts, res, req, func(r landing.PushRequest) (landing.PushResult, error) {
		return opts.landing().Publish(ctx, r, in)
	})
}
