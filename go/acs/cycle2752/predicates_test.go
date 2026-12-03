//go:build acs

package cycle2752

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamed(t *testing.T, pkg, pattern string) string {
	t.Helper()
	root := acsassert.RepoRoot(t)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-count=1", "-run", pattern, "-v", pkg)
	out := stdout + stderr
	if err != nil && code < 0 {
		t.Fatalf("go test %s: %v", pkg, err)
	}
	if strings.Contains(out, "no tests to run") {
		t.Fatalf("pattern %s matched no test in %s:\n%s", pattern, pkg, out)
	}
	if code != 0 {
		t.Errorf("go test -run %s %s exit=%d:\n%s", pattern, pkg, code, out)
	}
	return out
}

func TestC2752_001_TierLockWaitOfTheBuildFloorRetakeIsSignalledAsHostLockWait(t *testing.T) {
	out := runNamed(t, "./internal/core", "^TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime$")
	if !strings.Contains(out, "--- PASS: TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsHostLockWaitTime") {
		t.Errorf("the retake wait test did not pass:\n%s", out)
	}
}

func TestC2752_002_AFreeLockStillSignalsNoWaitInTheBuildFloorRetake(t *testing.T) {
	floor := runNamed(t, "./internal/core", "^TestRetakeFloorRun_(ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime|WaitsOnTheLockFileOfTheAuditRetake)$")
	for _, name := range []string{"TestRetakeFloorRun_ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime", "TestRetakeFloorRun_WaitsOnTheLockFileOfTheAuditRetake"} {
		if !strings.Contains(floor, "--- PASS: "+name) {
			t.Errorf("%s did not pass:\n%s", name, floor)
		}
	}
}
