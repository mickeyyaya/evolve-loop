package commitgate

import (
	"context"
	"os"
)

func noCleanup() {}

func (o Options) coverProfile(res *Result) (string, func()) {
	if o.CoverChanged == nil {
		return "", noCleanup
	}
	f, err := os.CreateTemp("", "commit-gate-cover-*.txt")
	if err != nil {
		res.log("warning: cover-changed: cannot create the profile file: %v", err)
		return "", noCleanup
	}
	_ = f.Close()
	return f.Name(), func() { _ = os.Remove(f.Name()) }
}

func (o Options) checkCoverChanged(ctx context.Context, scope CoverScope, res *Result) (bool, int) {
	problems, err := o.CoverChanged(ctx, scope)
	for _, p := range problems {
		res.log("go: cover-changed: %s", p)
	}
	if len(problems) > 0 {
		return false, ExitFail
	}
	if err != nil {
		res.log("warning: cover-changed: %v", err)
		return false, ExitPass
	}
	return true, ExitPass
}
