//go:build acs

package cycle2860

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	corePkg      = "./internal/core"
	evolveCmdPkg = "./cmd/evolve"
	retakeSource = "build-floor-retake"
)

func runNamedTests(t *testing.T, pkg string, names ...string) string {
	t.Helper()
	dir := acsassert.GoModuleDir(t)
	out, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-v", "-run", "^("+strings.Join(names, "|")+")$", pkg)
	if err != nil || code != 0 {
		t.Fatalf("RED: go test %s exit=%d: %v\n%s%s", pkg, code, err, out, errOut)
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not run and pass in %s", name, pkg)
		}
	}
	return out
}

func writeSignals(t *testing.T, lines ...string) string {
	t.Helper()
	evolveDir := t.TempDir()
	run := filepath.Join(evolveDir, "runs", "cycle-6")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "signals.ndjson"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return evolveDir
}

func waitRow(ts, code, source, waitMS string) string {
	return `{"ts":"` + ts + `","kind":"loop.warning","code":"` + code + `","fields":{"source":"` + source + `","wait_ms":"` + waitMS + `","outcome":"acquired"}}`
}

func TestC2860_001_TheTierLockWaitIsADistinctRegisteredHostCode(t *testing.T) {
	if signalcenter.CodeHostTierLockWait == signalcenter.CodeHostVerifyLockWait {
		t.Fatalf("RED: the tier lock wait and the host verification lock wait share the code %s", signalcenter.CodeHostVerifyLockWait)
	}
	owner, registered := signalcenter.IsRegistered(signalcenter.CodeHostTierLockWait)
	if !registered || owner != signalcenter.ModuleHost {
		t.Errorf("RED: %s registered=%v owner=%q, want registered by %s", signalcenter.CodeHostTierLockWait, registered, owner, signalcenter.ModuleHost)
	}
}

func TestC2860_002_ARetakeThatWaitedAtTheTierLockEmitsTheTierCodeAndNoHostVerifyLockWait(t *testing.T) {
	runNamedTests(t, corePkg, "TestRetakeFloorRun_AWaitOnTheIntegrationTierLockIsSignalledAsATierLockWaitNotAHostVerifyLockWait")
}

func TestC2860_003_ARetakeThatGotTheTierLockAfterAWaitEmitsNoHostVerifyLockWait(t *testing.T) {
	runNamedTests(t, corePkg, "TestAcquireFloorRetakeLock_AWaitThatEndsWithTheLockHandedOverIsSignalledAsAnAcquiredTierLockWait")
}

func TestC2860_004_ARetakeThatFoundTheTierLockFreeEmitsNoLockWaitSignalAtAll(t *testing.T) {
	runNamedTests(t, corePkg, "TestRetakeFloorRun_ARetakeThatFindsTheLockFreeSignalsNoLockWaitTime")
}

func TestC2860_005_TheLaneTimeLockWaitTotalsExcludeEveryRetakeRowAndKeepTheFloorRow(t *testing.T) {
	evolveDir := writeSignals(t,
		waitRow("2026-10-19T10:15:00Z", string(signalcenter.CodeHostVerifyLockWait), "build-floor", "1000"),
		waitRow("2026-10-19T10:16:00Z", string(signalcenter.CodeHostVerifyLockWait), retakeSource, "480000"),
		waitRow("2026-10-19T10:17:00Z", string(signalcenter.CodeHostTierLockWait), retakeSource, "960000"),
	)

	cycles, _, err := lanetime.ReadCycles(evolveDir, 0, 100)
	if err != nil || len(cycles) != 1 {
		t.Fatalf("RED: cycles %+v err %v, want one cycle", cycles, err)
	}
	var total time.Duration
	for _, w := range cycles[0].LockWaits {
		total += w.Wait
	}
	if len(cycles[0].LockWaits) != 1 || total != time.Second {
		t.Errorf("RED: LockWaits = %+v, want only the 1s floor wait: a retake wait at the tier lock is not a host lock wait", cycles[0].LockWaits)
	}
}

func TestC2860_006_ARetakeRowAloneLeavesTheLaneTimeLockWaitTotalAtZero(t *testing.T) {
	evolveDir := writeSignals(t,
		waitRow("2026-10-19T10:16:00Z", string(signalcenter.CodeHostTierLockWait), retakeSource, "960000"),
	)

	cycles, _, err := lanetime.ReadCycles(evolveDir, 0, 100)
	if err != nil {
		t.Fatalf("RED: ReadCycles: %v", err)
	}
	for _, c := range cycles {
		if len(c.LockWaits) != 0 {
			t.Errorf("RED: cycle %d LockWaits = %+v, want none: the only row is a retake wait at the tier lock", c.ID, c.LockWaits)
		}
	}
}

func TestC2860_007_TheWaveLockWaitTotalsExcludeTheRetakeRowsOfTheTierLock(t *testing.T) {
	runNamedTests(t, evolveCmdPkg,
		"TestWaveLockTally_ExcludesTheRetakeRowsOfTheIntegrationTierLock",
		"TestWaveLockTally_ExcludesARetakeRowOfARunLogAndKeepsTheFloorRowOfTheSameCycle",
	)
}
