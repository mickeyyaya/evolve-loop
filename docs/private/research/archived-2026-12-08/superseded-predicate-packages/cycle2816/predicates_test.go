//go:build acs

package cycle2816

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamed(t *testing.T, pkg string, names ...string) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-count=1", "-run", pattern, "-v", pkg)
	out := stdout + stderr
	if err != nil && code < 0 {
		t.Fatalf("go test %s: %v", pkg, err)
	}
	if code != 0 {
		t.Errorf("RED: go test -run %s %s exit=%d:\n%s", pattern, pkg, code, out)
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass in %s:\n%s", name, pkg, out)
		}
	}
}

func TestC2816_001_ARetakeClaimOnTheTierLockEmitsADistinctCodeAndNoHostVerifyLockWait(t *testing.T) {
	runNamed(t, "./internal/core",
		"TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsATierLockWaitNotAHostVerifyLockWait",
		"TestAcquireFloorRetakeLock_AWaitThatEndsWithTheLockHandedOverIsSignalledAsAnAcquiredTierLockWait",
		"TestRetakeFloorRun_ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime",
	)
}

func TestC2816_002_WaveLockWaitTotalsExcludeTheRetakeRows(t *testing.T) {
	runNamed(t, "./cmd/evolve",
		"TestWaveLockTally_ExcludesTheRetakeRowsOfTheIntegrationTierLock",
		"TestWaveLockTally_ExcludesARetakeRowOfARunLogAndKeepsTheFloorRowOfTheSameCycle",
		"TestWaveLockWaitMS_CountsTheGlobalLogByCycleOrTimeAndOneWaitOnce",
	)
}
