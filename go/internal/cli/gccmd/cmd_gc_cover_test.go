package gccmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

func TestGCDispatchProcesses_AFailedListingSkipsTheSweepAndFails(t *testing.T) {
	var signalled []int
	orig := InjectedProcessHost
	t.Cleanup(func() { InjectedProcessHost = orig })
	InjectedProcessHost = &ProcessHost{
		List:   func(context.Context) ([]proctree.Process, error) { return nil, errors.New("ps: exit 1") },
		Signal: func(pid int, _ syscall.Signal) error { signalled = append(signalled, pid); return nil },
		Sleep:  func(time.Duration) {},
		Alive:  func(int) bool { return false },
	}
	var stdout, stderr bytes.Buffer

	failed := newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).dispatchProcesses(t.TempDir(), 24)

	if !failed || !strings.Contains(stderr.String(), "evolve gc: dispatch process sweep skipped: ps: exit 1") || len(signalled) != 0 {
		t.Errorf("failed=%v stderr=%q signalled=%v, want a failed sweep, the skip line and no signal", failed, stderr.String(), signalled)
	}
}

func TestGCRecordedTree_ACorruptTreeWarnsAndLeavesOnlyTheTagProof(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	id := "01R/1835/build/p999n1"
	if err := os.WriteFile(proctree.TreeFile(dir, id), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	got := newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).recordedTree(dir)(id)

	if got != nil || !strings.Contains(stderr.String(), `evolve gc: WARN: dispatch "01R/1835/build/p999n1": decode dispatch tree`) || !strings.Contains(stderr.String(), "only the tag proof applies") {
		t.Errorf("recordedTree = %v, stderr=%q, want no tree and the decode WARN", got, stderr.String())
	}
}

func TestGCReportDispatchReap_AnErrorOrASurvivorFailsTheSweep(t *testing.T) {
	t.Parallel()
	cases := []struct {
		rep  proctree.Report
		want string
	}{
		{proctree.Report{Errors: []string{"pid 30469: operation not permitted"}}, "evolve gc: dispatch process error: pid 30469: operation not permitted"},
		{proctree.Report{Killed: []proctree.Process{{Pid: 30469}}, Survivors: []proctree.Process{{Pid: 30469, Comm: "node"}}}, "evolve gc: ERROR: pid 30469 (node) is alive after SIGKILL"},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		failed := newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).reportDispatchReap(tc.rep)
		if !failed || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("reportDispatchReap(%+v) = %v, stderr=%q, want a failure and %q", tc.rep, failed, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	if newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).reportDispatchReap(proctree.Report{Terminated: []proctree.Process{{Pid: 1}}}) || !strings.Contains(stdout.String(), "stopped 1 dispatch process(es) (SIGKILL: 0)") {
		t.Errorf("a clean reap: stdout=%q, want no failure and the stopped count", stdout.String())
	}
}

func TestRunGC_ABadFlagIsAUsageError(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer

	if rc := runGCWith([]string{"--bogus"}, nil, &stdout, &stderr); rc != 10 || !strings.Contains(stderr.String(), "flag provided but not defined: -bogus") {
		t.Errorf("rc=%d stderr=%q, want 10 and the flag error", rc, stderr.String())
	}
}

func TestGCProject_AMutatingRunWithoutARootIsRefused(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer

	rc := newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).project("")

	if rc != 1 || !strings.Contains(stderr.String(), "mutating run refused: --project-root must be explicitly set") {
		t.Errorf("rc=%d stderr=%q, want the refusal", rc, stderr.String())
	}
}

func TestGCProject_AnUnparseablePolicyWarnsAndSweepsWithTheZeroPolicy(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	withGCProcessHost(t, &fakeGCProcessHost{})
	if err := os.WriteFile(filepath.Join(projectRoot, ".evolve", "policy.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).project(projectRoot)

	if !strings.Contains(stderr.String(), "evolve gc: WARN: policy load failed:") || !strings.Contains(stderr.String(), "using zero-value gc policy") {
		t.Errorf("stderr=%q, want the policy WARN", stderr.String())
	}
}

func TestGCRunDirs_ADiscoveryOrPlanFailureIsReported(t *testing.T) {
	t.Parallel()
	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	gctest.WriteFile(t, filepath.Join(evolveDir, "runs"), "")
	var stdout, stderr bytes.Buffer
	r := newGCRun(context.Background(), true, &stdout, &stderr, testDeps())

	if failed := r.runDirs(evolveDir, PlanInputs{}); !failed || !strings.Contains(stderr.String(), "evolve gc: run-dir discovery failed: gc: read runs dir") {
		t.Errorf("runs as a file: failed=%v stderr=%q, want the discovery failure", failed, stderr.String())
	}
	stderr.Reset()
	if failed := r.runDirs("relative/.evolve", PlanInputs{}); !failed || !strings.Contains(stderr.String(), "evolve gc: run-dir retention plan failed: gc: EvolveDir must be absolute") {
		t.Errorf("relative dir: failed=%v stderr=%q, want the plan failure", failed, stderr.String())
	}
}

func TestLoadFullPolicy_ConflictReturnsFalse(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	if err := os.WriteFile(filepath.Join(projectRoot, ".evolve", "policy.json"), []byte(`{"disk":{"floor_gb":8},"gc":{"disk_floor_gb":5}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	_, _, _, ok := newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).loadFullPolicy(projectRoot)
	if ok || !strings.Contains(stderr.String(), "conflicting disk floor policy keys") {
		t.Errorf("ok=%v stderr=%q, want conflict refusal", ok, stderr.String())
	}
}

func TestGCRunDirs_AppliesItemsSurfacesWarningsAndReportsApplyFailure(t *testing.T) {
	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	for i := 1; i <= 12; i++ {
		dir := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "run.json"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		mtime := time.Now().Add(-time.Duration(20+i) * 24 * time.Hour)
		if err := os.Chtimes(dir, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	in := PlanInputs{Policy: gc.Policy{Runs: gc.RunsPolicy{DeleteAfterDays: 14}}}
	var stdout, stderr bytes.Buffer
	if failed := newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).runDirs(evolveDir, in); failed || !strings.Contains(stdout.String(), "WOULD-DELETE ") {
		t.Fatalf("dry run failed=%v stdout=%q stderr=%q", failed, stdout.String(), stderr.String())
	}

	runsDir := filepath.Join(evolveDir, "runs")
	if err := os.Chmod(runsDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(runsDir, 0o755) })
	stdout.Reset()
	stderr.Reset()
	if failed := newGCRun(context.Background(), false, &stdout, &stderr, testDeps()).runDirs(evolveDir, in); !failed || !strings.Contains(stderr.String(), "run-dir retention partial") {
		t.Errorf("apply failure: failed=%v stderr=%q", failed, stderr.String())
	}

	d := testDeps()
	d.PlanRunDirGC = func(string, PlanInputs, func(error)) (gc.Manifest, error) {
		return gc.Manifest{Warnings: []string{"test run-dir warning"}}, nil
	}
	stdout.Reset()
	stderr.Reset()
	if failed := newGCRun(context.Background(), true, &stdout, &stderr, d).runDirs(evolveDir, in); failed || !strings.Contains(stderr.String(), "evolve gc: WARN: test run-dir warning") {
		t.Errorf("warning path: failed=%v stderr=%q", failed, stderr.String())
	}
}
