//go:build acs

package cycle2874

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/inboxcmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	heldCycle      = 2801
	otherCycle     = 2802
	approvedCycle  = 2803
	heldMarker     = heldproposal.StatusHeld
	pendingItem    = `{"id":"pending-one","kind":"feature","title":"a lane may take this","weight":0.5}`
	claimedHeld    = `{"id":"claimed-held","kind":"feature","title":"claimed by the held cycle","weight":0.5}`
	claimedOther   = `{"id":"claimed-other","kind":"feature","title":"claimed by a cycle with no hold","weight":0.5}`
	claimedApprove = `{"id":"claimed-approved","kind":"feature","title":"claimed by an approved cycle","weight":0.5}`
)

func holdFixtureRoot(t *testing.T) string {
	t.Helper()
	root := inboxtest.EmptyRoot(t)
	inboxtest.SeedItems(t, root, map[string]string{
		"2026-09-30T00-00-00Z-pending-one.json":                                      pendingItem,
		"processing/cycle-" + strconv.Itoa(heldCycle) + "/claimed-held.json":         claimedHeld,
		"processing/cycle-" + strconv.Itoa(otherCycle) + "/claimed-other.json":       claimedOther,
		"processing/cycle-" + strconv.Itoa(approvedCycle) + "/claimed-approved.json": claimedApprove,
	})
	evolveDir := filepath.Join(root, ".evolve")
	for cycle, status := range map[int]string{heldCycle: heldproposal.StatusHeld, approvedCycle: heldproposal.StatusApproved} {
		rec := heldproposal.Record{Cycle: cycle, Status: status, Commit: "c0ffee", Tree: "tree" + strconv.Itoa(cycle), Reasons: []string{"protected:go/internal/guards/x.go"}, Requires: []string{heldproposal.RequirementOperator}, At: time.Unix(1_790_000_000, 0).UTC()}
		if err := heldproposal.WriteRecord(evolveDir, rec); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func inboxShow(root string, args ...string) (rc int, stdout, stderr string) {
	var out, errb bytes.Buffer
	rc = inboxcmd.Run(append([]string{"show", "--project-root", root}, args...), nil, &out, &errb, inboxcmd.Deps{})
	return rc, out.String(), errb.String()
}

func TestC2874_001_ShowNamesTheHeldForOperatorStateAndTheCycle(t *testing.T) {
	root := holdFixtureRoot(t)

	rc, stdout, stderr := inboxShow(root, "claimed-held")

	if rc != 0 {
		t.Fatalf("show of an item claimed by a held cycle: rc = %d, want 0; stderr = %q", rc, stderr)
	}
	if !strings.Contains(stdout, heldMarker) {
		t.Errorf("stdout does not name %q:\n%s", heldMarker, stdout)
	}
	if !strings.Contains(stdout, strconv.Itoa(heldCycle)) {
		t.Errorf("stdout does not name the held cycle %d:\n%s", heldCycle, stdout)
	}
}

func TestC2874_002_ShowJSONCarriesTheHeldStateAndTheCycle(t *testing.T) {
	root := holdFixtureRoot(t)

	rc, stdout, stderr := inboxShow(root, "--json", "claimed-held")

	if rc != 0 {
		t.Fatalf("show --json of a held item: rc = %d, want 0; stderr = %q", rc, stderr)
	}
	var doc struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if doc.ID != "claimed-held" || doc.Status != heldMarker {
		t.Errorf("doc = %+v, want id claimed-held and status %q", doc, heldMarker)
	}
	if !strings.Contains(doc.Status+" "+doc.Reason, strconv.Itoa(heldCycle)) {
		t.Errorf("status %q and reason %q do not name cycle %d", doc.Status, doc.Reason, heldCycle)
	}
}

func TestC2874_003_ShowOfAnItemOfACycleWithoutAHoldKeepsItsOldStatus(t *testing.T) {
	root := holdFixtureRoot(t)

	for id, cycle := range map[string]int{"claimed-other": otherCycle, "claimed-approved": approvedCycle} {
		rc, stdout, stderr := inboxShow(root, id)

		if strings.Contains(stdout+stderr, heldMarker) {
			t.Errorf("show %s names %q though cycle %d is not held:\nstdout=%s\nstderr=%s", id, heldMarker, cycle, stdout, stderr)
		}
		if rc != 1 || !strings.Contains(stderr, "not pending") || !strings.Contains(stderr, "cycle-"+strconv.Itoa(cycle)) {
			t.Errorf("show %s: rc = %d stderr = %q, want the old rc 1 'not pending' line naming cycle-%d", id, rc, stderr, cycle)
		}
	}
}

func TestC2874_004_ShowOfAPendingItemKeepsItsLaneMenuStatusBesideAHoldRecord(t *testing.T) {
	root := holdFixtureRoot(t)

	rc, stdout, stderr := inboxShow(root, "pending-one")

	if rc != 0 {
		t.Fatalf("show of a pending item: rc = %d stderr = %q", rc, stderr)
	}
	if strings.Contains(stdout, heldMarker) {
		t.Errorf("a pending item reads %q:\n%s", heldMarker, stdout)
	}
	if !strings.Contains(stdout, "pending-one: ready") {
		t.Errorf("the pending item lost its old status line 'pending-one: ready':\n%s", stdout)
	}
}

func TestC2874_005_AHeldRecordNamesOnlyItsOwnCycle(t *testing.T) {
	root := holdFixtureRoot(t)

	_, heldOut, _ := inboxShow(root, "claimed-held")
	_, otherOut, otherErr := inboxShow(root, "claimed-other")

	if strings.Contains(heldOut, strconv.Itoa(otherCycle)) {
		t.Errorf("the held item names the other cycle %d:\n%s", otherCycle, heldOut)
	}
	if strings.Contains(otherOut+otherErr, strconv.Itoa(heldCycle)) {
		t.Errorf("an item of cycle %d names the held cycle %d:\n%s%s", otherCycle, heldCycle, otherOut, otherErr)
	}
}

func TestC2874_006_TheInboxcmdPackageCarriesAPassingHeldTestForBothBranches(t *testing.T) {
	root := acsassert.RepoRoot(t)

	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"),
		"go", "test", "-count=1", "-v", "-run", "Held", "github.com/mickeyyaya/evolve-loop/go/internal/cli/inboxcmd")

	out := stdout + "\n" + stderr
	if err != nil && code == 0 {
		t.Fatalf("go test failed to launch: %v\n%s", err, out)
	}
	if code != 0 {
		t.Fatalf("the Held tests of inboxcmd fail (exit %d):\n%s", code, out)
	}
	passed := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "--- PASS: ") && strings.Contains(line, "Held") {
			passed++
		}
	}
	if passed < 2 {
		t.Errorf("%d passing Held test or subtest line(s), want at least 2 (the held branch and the not-held branch):\n%s", passed, out)
	}
}
