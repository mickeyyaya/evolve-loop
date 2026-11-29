package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
)

func waitingRoot(t *testing.T) (root, evolveDir string) {
	t.Helper()
	holdLandingCredential(t, true)
	root = t.TempDir()
	evolveDir = filepath.Join(root, ".evolve")
	rec := heldproposal.Record{Cycle: 9, Status: heldproposal.StatusHeld, Commit: "c", Tree: "tree9", Reasons: []string{"kind:pipeline-repair"}, At: time.Now(), DiffSHA256: "diff9"}
	if err := heldproposal.WriteRecord(evolveDir, rec); err != nil {
		t.Fatal(err)
	}
	wait := heldproposal.AuditReport{Cycle: 9, Tree: "tree9", DiffSHA256: "diff9", Verdict: heldproposal.AuditWait, Reason: heldproposal.WaitShipWindowHeld + ": the ship window of the orchestrator is held"}
	if err := heldproposal.WriteAuditReport(evolveDir, wait, nil); err != nil {
		t.Fatal(err)
	}
	return root, evolveDir
}

func auditReasonOf(t *testing.T, evolveDir string) string {
	t.Helper()
	report, _, found, err := heldproposal.ReadAuditReport(evolveDir, 9)
	if err != nil || !found {
		t.Fatalf("no audit report: %v %v", found, err)
	}
	return report.Reason
}

func TestLandingAuditWaiting_AFreeWindowRetriesAWaitingHoldWithoutAnOperatorCycle(t *testing.T) {
	root, evolveDir := waitingRoot(t)

	rc, out, errs := runLandingArgs("audit", "--waiting", "--project-root", root)

	if rc != 0 || !strings.Contains(out, "retried 1, skipped 0, failed 0") {
		t.Fatalf("rc %d out %q err %q, want one retry", rc, out, errs)
	}
	if got := auditReasonOf(t, evolveDir); !strings.HasPrefix(got, heldproposal.WaitBuilderUnattributed) {
		t.Errorf("reason %q, want the retry to record its own outcome", got)
	}
}

func TestLandingAuditWaiting_ALiveShipWindowLeaveTheWaitInPlace(t *testing.T) {
	root, evolveDir := waitingRoot(t)
	lease, err := shipwindow.Acquire(context.Background(), evolveDir, shipwindow.Options{OwnerPID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Release() })

	rc, out, errs := runLandingArgs("audit", "--waiting", "--project-root", root)

	if rc != 0 || !strings.Contains(out, "retried 0, skipped 1, failed 0") {
		t.Fatalf("rc %d out %q err %q, want one skip", rc, out, errs)
	}
	if got := auditReasonOf(t, evolveDir); !strings.HasPrefix(got, heldproposal.WaitShipWindowHeld) {
		t.Errorf("reason %q, want the ship_window_held wait kept", got)
	}
}

func TestLandingAuditWaiting_AHeldShipLockLeavesTheWaitInPlace(t *testing.T) {
	root, evolveDir := waitingRoot(t)
	release, err := flock.Lock(flock.ShipLockPath(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)

	rc, out, errs := runLandingArgs("audit", "--waiting", "--project-root", root)

	if rc != 0 || !strings.Contains(out, "retried 0, skipped 1, failed 0") {
		t.Fatalf("rc %d out %q err %q, want one skip", rc, out, errs)
	}
	if got := auditReasonOf(t, evolveDir); !strings.HasPrefix(got, heldproposal.WaitShipWindowHeld) {
		t.Errorf("reason %q, want the ship_window_held wait kept", got)
	}
}

func TestLandingAuditWaiting_TheFlagNeedsNoCycleAndRefusesOne(t *testing.T) {
	root, _ := waitingRoot(t)

	if rc, _, _ := runLandingArgs("audit", "--waiting", "--cycle", "9", "--project-root", root); rc != 10 {
		t.Errorf("--waiting with --cycle: rc %d, want usage 10", rc)
	}
	holdLandingCredential(t, false)
	if rc, _, errs := runLandingArgs("audit", "--waiting", "--project-root", root); rc != 1 || !strings.Contains(errs, "dispatch credential") {
		t.Errorf("no credential: rc %d err %q", rc, errs)
	}
}

func TestLandingAuditWaiting_AnUnreadableShipWindowIsAnErrorExit(t *testing.T) {
	root, evolveDir := waitingRoot(t)
	if err := os.Mkdir(shipwindow.PathIn(evolveDir), 0o755); err != nil {
		t.Fatal(err)
	}

	rc, out, errs := runLandingArgs("audit", "--waiting", "--project-root", root)

	if rc != 2 || !strings.Contains(out, "skipped 1") || errs == "" {
		t.Errorf("rc %d out %q err %q, want a skip and exit 2", rc, out, errs)
	}
}

func TestLandingBusy_AnUnopenableShipLockIsAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(flock.ShipLockPath(root), 0o755); err != nil {
		t.Fatal(err)
	}

	busy, err := landingBusy(root)()

	if busy || err == nil {
		t.Errorf("busy %v err %v, want an error", busy, err)
	}
}

func TestBoundary_RunsTheWaitingHeldAuditSweepAsAnAdvisoryStepBeforeTheQualityReport(t *testing.T) {
	t.Parallel()
	steps := boundaryHaltSteps(boundaryArgs{}, "/plane")

	i := slices.IndexFunc(steps, func(s boundaryStep) bool { return s.verb == "landing" })

	if i < 0 || !steps[i].advisory || strings.Join(steps[i].args, " ") != "audit --waiting --project-root /plane" {
		t.Fatalf("landing step = %+v, want an advisory landing audit --waiting", steps)
	}
	if steps[i+1].verb != "quality" {
		t.Errorf("the step after the sweep is %s, want quality", steps[i+1].verb)
	}
	var stdout, stderr strings.Builder
	if rc := dispatchBoundaryVerb("landing", []string{"audit"}, &stdout, &stderr); rc != 10 || !strings.Contains(stderr.String(), landingUsage) {
		t.Errorf("the boundary dispatches landing to runLanding: rc %d stderr %q", rc, stderr.String())
	}
}
