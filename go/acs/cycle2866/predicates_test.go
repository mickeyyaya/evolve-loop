//go:build acs

package cycle2866

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	modulePath    = "github.com/mickeyyaya/evolve-loop/go"
	logRunID      = "20261209T101500Z"
	otherLogRunID = "20261208T090000Z"
)

func requireNamedTestsPass(t *testing.T, pkg string, tags []string, names ...string) {
	t.Helper()
	args := []string{"test", "-v", "-count=1"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, "-run", "^("+strings.Join(names, "|")+")$", pkg)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	if code != 0 {
		t.Fatalf("RED: go %v exited %d\n%s", args, code, acsassert.OutputTail(stdout+stderr, 30))
	}
	for _, name := range names {
		if !strings.Contains(stdout, "--- PASS: "+name) {
			t.Fatalf("RED: %s never ran to PASS in %s\n%s", name, pkg, acsassert.OutputTail(stdout+stderr, 30))
		}
	}
}

func buildEvolve(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", bin, "./cmd/evolve")
	if err != nil || code != 0 {
		t.Fatalf("go build ./cmd/evolve exit=%d err=%v\n%s\n%s", code, err, stdout, stderr)
	}
	return bin
}

func TestC2866_001_ALogRunDirMapsToTheRunIDsOfItsLeases(t *testing.T) {
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	derived, ok := gcpolicy.LogRunIDOfLoopLog(gcpolicy.LoopLogPath(evolveDir, logRunID))
	if !ok || derived != logRunID {
		t.Fatalf("RED: the loop log path of run %s names run %q (ok=%v)", logRunID, derived, ok)
	}
	if id, ok := gcpolicy.LogRunIDOfLoopLog(filepath.Join(evolveDir, "logs", "not-a-run", "loop.log")); ok || id != "" {
		t.Errorf("RED: a path with no log run dir named the run %q", id)
	}

	for _, seed := range []struct {
		cycleDir string
		lease    runlease.Lease
	}{
		{"cycle-2", runlease.Lease{RunID: "run-b", LogRunID: logRunID}},
		{"cycle-1", runlease.Lease{RunID: "run-a", LogRunID: logRunID}},
		{"cycle-3", runlease.Lease{RunID: "run-other", LogRunID: otherLogRunID}},
		{"cycle-4", runlease.Lease{RunID: "run-unlinked"}},
	} {
		dir := filepath.Join(root, ".evolve", "runs", seed.cycleDir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := runlease.Write(dir, seed.lease, time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	runsDir := filepath.Join(evolveDir, "runs")
	if got := runlease.RunsForLog(runsDir, derived); !slices.Equal(got, []string{"run-a", "run-b"}) {
		t.Errorf("RED: RunsForLog(%s) = %v, want [run-a run-b]", derived, got)
	}
	if got := runlease.RunsForLog(runsDir, ""); len(got) != 0 {
		t.Errorf("RED: an empty log run id matched the unlinked lease: %v", got)
	}

	requireNamedTestsPass(t, "./internal/runlease", nil,
		"TestBindLogRun_BindsTheLogRunIDOfOneRunsDirUntilReleased",
		"TestBindLogRun_AReleaseRestoresTheBindingItReplaced",
		"TestBindLogRun_AnEmptyLogRunIDBindsNothing",
		"TestRunsForLog_MapsALogRunToTheRunIDOfEveryLeaseThatCarriesIt",
		"TestRunsForLog_ALogRunWithNoLinkedLeaseMapsToNothing",
		"TestRunsForLog_ACorruptLeaseIsSkippedAndTheValidLeasesStillMap",
		"TestLease_TheLogRunIDRoundTripsAndAnOlderLeaseStillReads",
	)
	requireNamedTestsPass(t, "./internal/gcpolicy", nil,
		"TestLogRunIDOfLoopLog_TakesTheRunIDFromTheLoopLogPath",
		"TestLogRunIDOfLoopLog_APathOutsideTheRunDirLayoutHasNoRunID",
	)
}

func TestC2866_002_TheChildLoopReceivesTheLogRunIDThroughTheLogRunIDParameter(t *testing.T) {
	requireNamedTestsPass(t, modulePath+"/cmd/evolve", nil,
		"TestParseLoopArgs_ADetachedLaunchHandsTheLogRunIDToTheChildLoop",
		"TestParseLoopArgs_ALogOutsideTheRunDirLayoutCarriesNoLogRunID",
		"TestParseLoopArgs_AMalformedLogRunIDIsAUsageError",
		"TestLoopConfig_BindLogRunBindsTheLogRunIDForTheRunsDirOfTheProject",
		"TestLoopConfig_BindLogRunWithNoLogRunIDBindsNothing",
		"TestDetachedLaunch_TheLogRunIDReachesTheBindingTheLeaseWriterReadsInTheChildLoop",
	)
	loop := filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve", "cmd_loop.go")
	if n, err := acsassert.CountInGoFunc(loop, "runLoopBatch", "bindLogRun("); err != nil || n < 1 {
		t.Errorf("RED: runLoopBatch (the one entry of the sequential and the resumed loop) never calls bindLogRun (n=%d err=%v)", n, err)
	}
}

func TestC2866_003_TheBoundLogRunIDIsWrittenIntoTheLeaseFileOnEveryStartPath(t *testing.T) {
	requireNamedTestsPass(t, modulePath+"/internal/core", []string{"integration"},
		"TestRunCycle_TheBoundLogRunIDIsWrittenIntoTheLeaseOnDisk",
		"TestRunCycle_ALogRunBoundForAnotherRunsDirWritesAnUnlinkedLease",
		"TestRunCycleFromPhase_TheBoundLogRunIDIsWrittenIntoTheResumedLease",
	)
}

func TestC2866_004_TheLogsRunsVerbIsTheProductionCallerOfTheReader(t *testing.T) {
	requireNamedTestsPass(t, modulePath+"/cmd/evolve", nil,
		"TestLogsRuns_ListsTheRunIDsLinkedToALogRunWithNoCycleNumber",
		"TestLogsRuns_ALogRunWithNoLinkedLeaseExitsOneAndPrintsNothing",
		"TestLogsRuns_AMissingOrMalformedLogRunIsAUsageError",
	)

	bin := buildEvolve(t)
	root := t.TempDir()
	for _, seed := range []struct {
		cycleDir string
		lease    runlease.Lease
	}{
		{"cycle-2", runlease.Lease{RunID: "run-b", LogRunID: logRunID}},
		{"cycle-1", runlease.Lease{RunID: "run-a", LogRunID: logRunID}},
		{"cycle-3", runlease.Lease{RunID: "run-other", LogRunID: otherLogRunID}},
	} {
		dir := filepath.Join(root, ".evolve", "runs", seed.cycleDir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := runlease.Write(dir, seed.lease, time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}

	out, stderr, code, err := acsassert.SubprocessOutputIn(root, bin, "logs", "runs", "--log-run", logRunID, "--project-root", root)
	if err != nil || code != 0 || out != "run-a\nrun-b\n" {
		t.Errorf("RED: the built evolve logs runs exit=%d err=%v stdout=%q stderr=%q, want the two linked runs", code, err, out, stderr)
	}
	if out, _, code, _ := acsassert.SubprocessOutputIn(root, bin, "logs", "runs", "--log-run", "20200101T000000Z", "--project-root", root); code != 1 || out != "" {
		t.Errorf("RED: an unlinked log run gave exit %d stdout %q, want exit 1 and no stdout", code, out)
	}
	if _, _, code, _ := acsassert.SubprocessOutputIn(root, bin, "logs", "runs", "--project-root", root); code != 10 {
		t.Errorf("RED: logs runs with no --log-run exit %d, want the usage exit 10", code)
	}
}
