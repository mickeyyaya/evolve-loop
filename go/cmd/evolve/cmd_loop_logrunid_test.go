package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

const launchLogRunID = "20261209T101500Z"

func detachedLaunchArgs(root, logPath string) []string {
	return []string{"--detach", "--log", logPath, "--goal-text", "link the log run", "--project-root", root}
}

func launchLogPath(root string) string {
	return gcpolicy.LoopLogPath(filepath.Join(root, ".evolve"), launchLogRunID)
}

func carrierValue(argv []string) (string, bool) {
	i := slices.Index(argv, "--log-run-id")
	if i < 0 || i+1 >= len(argv) {
		return "", false
	}
	return argv[i+1], true
}

func TestParseLoopArgs_ADetachedLaunchHandsTheLogRunIDToTheChildLoop(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	parent, rc := parseLoopArgs(detachedLaunchArgs(root, launchLogPath(root)), io.Discard)
	if rc != 0 {
		t.Fatalf("parse of the detached launch exit %d", rc)
	}
	if id, ok := carrierValue(parent.DetachArgv); !ok || id != launchLogRunID {
		t.Fatalf("the child argv %v must carry --log-run-id %s", parent.DetachArgv, launchLogRunID)
	}

	child, rc := parseLoopArgs(parent.DetachArgv, io.Discard)
	if rc != 0 || child.Detach || child.LogRunID != launchLogRunID {
		t.Fatalf("the child loop parsed to (detach=%v, log run id=%q, exit %d), want the log run id %q in the foreground loop", child.Detach, child.LogRunID, rc, launchLogRunID)
	}
}

func TestParseLoopArgs_ALogOutsideTheRunDirLayoutCarriesNoLogRunID(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	parent, rc := parseLoopArgs(detachedLaunchArgs(root, filepath.Join(root, "custom.log")), io.Discard)

	if rc != 0 {
		t.Fatalf("a --log with no run dir in its path must still launch, exit %d", rc)
	}
	if id, has := carrierValue(parent.DetachArgv); has || parent.LogRunID != "" {
		t.Errorf("a log with no run id in its path produced the log run id %q (argv %v)", id, parent.DetachArgv)
	}
}

func TestParseLoopArgs_AMalformedLogRunIDIsAUsageError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, bad := range []string{"not-a-run-id", "../escape", "20261209T101500Z-legacy"} {
		var stderr bytes.Buffer
		_, rc := parseLoopArgs([]string{"--log-run-id", bad, "--goal-text", "g", "--project-root", root}, &stderr)
		if rc != 10 {
			t.Errorf("--log-run-id %q exit %d, want the usage exit 10", bad, rc)
		}
	}
}

func runsDirOfRoot(root string) string {
	return filepath.Join(root, ".evolve", "runs")
}

func TestLoopConfig_BindLogRunBindsTheLogRunIDForTheRunsDirOfTheProject(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cfg := loopConfig{ProjectRoot: root, LogRunID: launchLogRunID}

	release := cfg.bindLogRun()

	if got := runlease.BoundLogRun(runsDirOfRoot(root)); got != launchLogRunID {
		t.Fatalf("BoundLogRun after bindLogRun = %q, want %q", got, launchLogRunID)
	}
	release()
	if got := runlease.BoundLogRun(runsDirOfRoot(root)); got != "" {
		t.Errorf("BoundLogRun after the release = %q, want none", got)
	}
}

func TestLoopConfig_BindLogRunWithNoLogRunIDBindsNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	release := loopConfig{ProjectRoot: root}.bindLogRun()
	defer release()

	if got := runlease.BoundLogRun(runsDirOfRoot(root)); got != "" {
		t.Errorf("a loop with no log run id bound %q", got)
	}
}

func TestDetachedLaunch_TheLogRunIDReachesTheBindingTheLeaseWriterReadsInTheChildLoop(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	parent, rc := parseLoopArgs(detachedLaunchArgs(root, launchLogPath(root)), io.Discard)
	if rc != 0 {
		t.Fatalf("parse of the detached launch exit %d", rc)
	}
	child, rc := parseLoopArgs(parent.DetachArgv, io.Discard)
	if rc != 0 {
		t.Fatalf("parse of the child argv exit %d", rc)
	}

	release := child.bindLogRun()
	defer release()

	if got := runlease.BoundLogRun(runsDirOfRoot(root)); got != launchLogRunID {
		t.Fatalf("the child loop bound the log run id %q for %s, want %q", got, runsDirOfRoot(root), launchLogRunID)
	}
}

func seedLinkedRun(t *testing.T, root, cycleDir string, l runlease.Lease) {
	t.Helper()
	dir := filepath.Join(root, ".evolve", "runs", cycleDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runlease.Write(dir, l, time.Date(2026, 12, 9, 10, 15, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
}

func TestLogsRuns_ListsTheRunIDsLinkedToALogRunWithNoCycleNumber(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	seedLinkedRun(t, root, "cycle-2", runlease.Lease{RunID: "run-b", LogRunID: launchLogRunID})
	seedLinkedRun(t, root, "cycle-1", runlease.Lease{RunID: "run-a", LogRunID: launchLogRunID})
	seedLinkedRun(t, root, "cycle-3", runlease.Lease{RunID: "run-other", LogRunID: "20200101T000000Z"})
	var stdout, stderr bytes.Buffer

	rc := runLogs([]string{"runs", "--log-run", launchLogRunID, "--project-root", root}, nil, &stdout, &stderr)

	if rc != 0 || stdout.String() != "run-a\nrun-b\n" {
		t.Fatalf("logs runs exit %d, stdout %q, stderr %q, want the two linked runs, one per line", rc, stdout.String(), stderr.String())
	}
}

func TestLogsRuns_ALogRunWithNoLinkedLeaseExitsOneAndPrintsNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	seedLinkedRun(t, root, "cycle-1", runlease.Lease{RunID: "run-a", LogRunID: launchLogRunID})
	var stdout, stderr bytes.Buffer

	rc := runLogs([]string{"runs", "--log-run", "20200101T000000Z", "--project-root", root}, nil, &stdout, &stderr)

	if rc != 1 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("logs runs exit %d, stdout %q, stderr %q, want exit 1, no stdout and a stderr note", rc, stdout.String(), stderr.String())
	}
}

func TestLogsRuns_AMissingOrMalformedLogRunIsAUsageError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	cases := map[string][]string{
		"no --log-run":           {"runs", "--project-root", root},
		"a malformed --log-run":  {"runs", "--log-run", "../escape", "--project-root", root},
		"a legacy run dir id":    {"runs", "--log-run", launchLogRunID + "-legacy", "--project-root", root},
		"an empty --log-run":     {"runs", "--log-run", "", "--project-root", root},
		"a cycle in place of it": {"runs", "--cycle", "1", "--project-root", root},
	}
	for name, args := range cases {
		var stdout, stderr bytes.Buffer
		if rc := runLogs(args, nil, &stdout, &stderr); rc != 10 || stdout.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, want the usage exit 10 and no stdout", name, rc, stdout.String())
		}
	}
}
