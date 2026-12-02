package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func (p localPlane) failRatchetGit(t *testing.T, fail func(int, []string) bool) *gitFault {
	t.Helper()
	rec := &remoteRecorder{}
	rec.install(t)
	fault := &gitFault{fail: fail}
	ratchetRun = fault.wrap(ratchetRun)
	return fault
}

func (p localPlane) assertRatchetLeftNothing(t *testing.T, fault *gitFault) {
	t.Helper()
	if branches := p.ratchetBranches(); len(branches) != 0 {
		t.Errorf("a failed step left branches %v", branches)
	}
	if records := integration.ListRecords(p.Dir).Listed; len(records) != 0 {
		t.Errorf("a failed step wrote records %v", records)
	}
	if list := p.Git("worktree", "list", "--porcelain"); strings.Count(list, "worktree ") != 1 {
		t.Errorf("a failed step left a worktree behind:\n%s", list)
	}
	if status := p.Git("status", "--porcelain"); status != "" {
		t.Errorf("the plane tree is dirty: %q", status)
	}
	if len(fault.remote) != 0 {
		t.Errorf("remote commands ran at local: %q", fault.remote)
	}
}

func TestRatchetAtLocalWarnsAndLeavesNothingWhenAGitCallFails(t *testing.T) {
	cases := []struct {
		name     string
		fail     func(int, []string) bool
		step     string
		decision string
	}{
		{"worktree add", onGit("worktree", "add"), "worktree", ""},
		{"commit", onGit("commit"), "commit", decisionNo},
		{"head", onGit("rev-parse", "HEAD"), "rev-parse", decisionNo},
		{"tree", onGit("rev-parse", "HEAD^{tree}"), "rev-parse", decisionNo},
		{"update-ref", onGit("update-ref"), "update-ref", decisionNo},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
			p := newLocalRatchetPlane(t, "enforce")
			fault := p.failRatchetGit(t, tc.fail)

			rc, _, errOut := p.tighten(t)

			if rc != 0 || !strings.Contains(errOut, "WARN: ratchet tighten:") || !strings.Contains(errOut, tc.step) {
				t.Fatalf("rc=%d stderr=%q, want a WARN that names %q and a boundary that goes on", rc, errOut, tc.step)
			}
			got := p.decisionFields(t)
			switch {
			case tc.decision == "" && len(got) != 0:
				t.Errorf("decisions = %v, want none: the round never ran", got)
			case tc.decision != "" && (len(got) != 1 || got[0]["decision"] != tc.decision || got[0]["reason"] != "propose_failed"):
				t.Errorf("decisions = %v, want one %s as propose_failed", got, tc.decision)
			}
			p.assertRatchetLeftNothing(t, fault)
		})
	}
}

func TestRatchetAtLocalWarnsWhenTheListCannotBeReadOrWritten(t *testing.T) {
	t.Run("an unreadable offender list", func(t *testing.T) {
		t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
		p := newLocalRatchetPlaneWith(t, "enforce", "{bad", rawBaseline)
		fault := p.failRatchetGit(t, nil)

		rc, _, errOut := p.tighten(t)

		got := p.decisionFields(t)
		if rc != 0 || !strings.Contains(errOut, "WARN: ratchet tighten:") || len(got) != 1 || got[0]["reason"] != "propose_failed" {
			t.Fatalf("rc=%d stderr=%q decisions=%v, want propose_failed and a boundary that goes on", rc, errOut, got)
		}
		p.assertRatchetLeftNothing(t, fault)
	})
	t.Run("a list that cannot be written", func(t *testing.T) {
		t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
		p := newLocalRatchetPlane(t, "enforce")
		fault := p.failRatchetGit(t, nil)
		prev := ratchetWrite
		t.Cleanup(func() { ratchetWrite = prev })
		ratchetWrite = func(string, []byte, os.FileMode) error { return errors.New("disk full") }

		rc, _, errOut := p.tighten(t)

		got := p.decisionFields(t)
		if rc != 0 || !strings.Contains(errOut, "disk full") || len(got) != 1 || got[0]["reason"] != "propose_failed" {
			t.Fatalf("rc=%d stderr=%q decisions=%v, want disk full named and propose_failed", rc, errOut, got)
		}
		p.assertRatchetLeftNothing(t, fault)
	})
}

func TestRatchetAtLocalNamesABranchThatCannotBeRecordedAndRecordsNothing(t *testing.T) {
	t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
	p := newLocalRatchetPlane(t, "enforce")
	rec := &remoteRecorder{}
	rec.install(t)
	p.blockUnitRecords(t)

	rc, _, errOut := p.tighten(t)

	got := p.decisionFields(t)
	branches := p.ratchetBranches()
	if rc != 0 || len(branches) != 1 || !strings.Contains(errOut, "WARN: ratchet record: branch "+branches[0]) {
		t.Fatalf("rc=%d branches=%v stderr=%q, want the branch kept and the failed record named", rc, branches, errOut)
	}
	if len(got) != 1 || got[0]["decision"] != decisionNo || got[0]["reason"] != "record_error" {
		t.Errorf("decisions = %v, want one %s as record_error", got, decisionNo)
	}
	if _, found := integration.FindConsoleRecord(p.Dir, integration.BranchRef(branches[0])); found {
		t.Error("a failed record left a record")
	}
	if len(rec.forbidden) != 0 {
		t.Errorf("remote commands ran at local: %q", rec.forbidden)
	}
}

func TestRatchetLocalLandStopsAndCleansUpWhenTheScratchDirectoryOrWorktreeFails(t *testing.T) {
	t.Run("the scratch directory", func(t *testing.T) {
		t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
		p := newLocalRatchetPlane(t, "enforce")
		fault := p.failRatchetGit(t, nil)
		round := ratchetLocalRound{root: p.Dir, main: p.mainOf(t), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{},
			mkTemp: func(string, string) (string, error) { return "", errInjectedGit }}

		err := round.land()

		if !errors.Is(err, errInjectedGit) || fault.calls != 0 {
			t.Fatalf("err = %v with %d git calls, want the scratch failure and no git call", err, fault.calls)
		}
		p.assertRatchetLeftNothing(t, fault)
	})
	t.Run("the worktree", func(t *testing.T) {
		t.Setenv("EVOLVE_DISPATCH_DEPTH", "")
		p := newLocalRatchetPlane(t, "enforce")
		fault := p.failRatchetGit(t, onGit("worktree", "add"))
		scratch := &scratchWatch{}
		round := ratchetLocalRound{root: p.Dir, main: p.mainOf(t), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}, mkTemp: scratch.mkTemp}

		err := round.land()

		if !errors.Is(err, errInjectedGit) || len(fault.hit) != 1 || fault.hit[0][0] != "worktree" {
			t.Fatalf("err = %v, hit = %v, want the failed worktree call to reach the caller", err, fault.hit)
		}
		for _, dir := range scratch.dirs {
			if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
				t.Errorf("the scratch directory %s remains", dir)
			}
		}
		p.assertRatchetLeftNothing(t, fault)
	})
}

func TestRatchetStageReportsAPolicyThatDoesNotLoad(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	stage, err := ratchetStage(root)

	if err == nil || stage != policy.RatchetMergeShadow {
		t.Errorf("stage=%q err=%v, want shadow with the load failure", stage, err)
	}
}

func TestRoundVerdictRefusesInTheOrderStageScanPropose(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	cases := []struct {
		name      string
		verdict   roundVerdict
		refused   bool
		reason    string
		wantScans string
	}{
		{"stage first", roundVerdict{stageErr: boom, scanReason: "scan_size_red", proposeErr: boom}, true, "policy_unreadable", gateSkipped},
		{"scan second", roundVerdict{scanReason: "scan_size_red", proposeErr: boom}, true, "scan_size_red", "scan_size_red"},
		{"propose last", roundVerdict{proposeErr: boom}, true, "propose_failed", gateSkipped},
		{"nothing to refuse", roundVerdict{}, false, "", gateSkipped},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, refused := tc.verdict.refusal(ratchetDecision{scans: gateSkipped})

			if refused != tc.refused || d.reason != tc.reason || d.scans != tc.wantScans {
				t.Errorf("refused=%v reason=%q scans=%q, want %v %q %q", refused, d.reason, d.scans, tc.refused, tc.reason, tc.wantScans)
			}
			if refused && d.decision != decisionNo {
				t.Errorf("decision = %q, want %q", d.decision, decisionNo)
			}
		})
	}
}
