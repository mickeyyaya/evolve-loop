package gccmd

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/testhost"
)

func TestHostStateGuard_ThePackageRunsOnAPrivateGocacheAndHome(t *testing.T) {
	t.Parallel()
	testhost.RequirePrivateHostState(t)
}
