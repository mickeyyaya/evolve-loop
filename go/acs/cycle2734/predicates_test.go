//go:build acs

package cycle2734

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/inboxcmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/dispositionrouter"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/recurrence"
)

const (
	escalatedID     = "recurring-item"
	escalationCycle = 2734
	nonResumable    = "phase-complete"
	holderCycle     = 1836
	parkedAlpha     = "parked-alpha"
	parkedBeta      = "parked-beta"
)

var escalationNow = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

func applyEscalation(t *testing.T, copies ...string) recurrence.ApplyResult {
	t.Helper()
	root := t.TempDir()
	inboxDir := filepath.Join(root, "inbox")
	for _, rel := range copies {
		inboxtest.WriteFile(t, filepath.Join(inboxDir, filepath.FromSlash(rel)), `{"id":"`+escalatedID+`","weight":0.7}`)
	}
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := dispositionrouter.StageIntent(filepath.Join(root, "escalations"), dispositionrouter.Intent{
		Cycle: 1, Pattern: "pattern:" + escalatedID, ItemID: escalatedID, Action: dispositionrouter.ActionEscalate,
		Route: dispositionrouter.RouteQueue, Recurrence: 5, Weight: 0.7, PriorityClass: "correctness",
	}); err != nil {
		t.Fatalf("StageIntent: %v", err)
	}
	res, err := recurrence.ApplyBoundary(recurrence.ApplyOptions{
		InboxDir:        inboxDir,
		EscalationsPath: dispositionrouter.PendingActionsPath(filepath.Join(root, "escalations")),
		ReportPath:      filepath.Join(root, "report.json"),
		Cycle:           escalationCycle,
		Now:             escalationNow,
	})
	if err != nil {
		t.Fatalf("ApplyBoundary: %v", err)
	}
	return res
}

func TestC2734_001_EscalationForAClaimedIDIgnoresParkedAndProcessedCopies(t *testing.T) {
	claim := "processing/cycle-1061/" + escalatedID + ".json"
	parked := "origin-conflicts/cycle-1061/" + escalatedID + ".json"
	processed := "processed/cycle-1050/" + escalatedID + ".json"
	cases := map[string][]string{
		"claim plus a parked origin conflict": {claim, parked},
		"claim plus a processed copy":         {claim, processed},
		"claim plus both":                     {claim, parked, processed},
		"a claim alone":                       {claim},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			res := applyEscalation(t, copies...)
			if len(res.Escalated) != 0 || len(res.Skipped) != 1 || res.Skipped[0] != escalatedID {
				t.Errorf("result = %+v; a claimed id must be skipped, never escalated", res)
			}
		})
	}
}

func TestC2734_002_EscalationNeverActsOnAParkedOrProcessedCopyAlone(t *testing.T) {
	parked := "origin-conflicts/cycle-1061/" + escalatedID + ".json"
	processed := "processed/cycle-1050/" + escalatedID + ".json"
	cases := map[string][]string{
		"only a parked origin conflict": {parked},
		"only a processed copy":         {processed},
		"a parked and a processed copy": {parked, processed},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			res := applyEscalation(t, copies...)
			if len(res.Escalated) != 0 || len(res.Skipped) != 1 || res.Skipped[0] != escalatedID {
				t.Errorf("result = %+v; a parked or processed copy is no open item", res)
			}
		})
	}
}

func TestC2734_003_EscalationStillActsOnTheOpenRootCopy(t *testing.T) {
	root := escalatedID + ".json"
	cases := map[string][]string{
		"a root copy alone":                    {root},
		"a root copy beside a processed copy":  {root, "processed/cycle-1050/" + escalatedID + ".json"},
		"a root copy beside a parked conflict": {root, "origin-conflicts/cycle-1061/" + escalatedID + ".json"},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			res := applyEscalation(t, copies...)
			if len(res.Escalated) != 1 || res.Escalated[0] != escalatedID || len(res.Skipped) != 0 {
				t.Errorf("result = %+v; the open root copy must still escalate once", res)
			}
		})
	}
}

func writePerRunState(t *testing.T, root string, cycle int, reason string, enabled bool) string {
	t.Helper()
	path := filepath.Join(root, ".evolve", "runs", fmt.Sprintf("cycle-%d", cycle), core.CycleStateFile)
	inboxtest.WriteFile(t, path, fmt.Sprintf(`{"cycle_id":%d,"phase":"tdd","goal_hash":"g","checkpoint":{"enabled":%t,"reason":%q,"resumeFromPhase":"build"}}`, cycle, enabled, reason))
	return path
}

func TestC2734_004_CoreOwnsThePerRunResumableReasonRule(t *testing.T) {
	root := inboxtest.EmptyRoot(t)
	for i, reason := range core.ResumableReasons() {
		path := writePerRunState(t, root, holderCycle+i, reason, true)
		rp, err := core.PerRunCheckpointResumable(path, root, core.ResumeOptions{})
		if err != nil || rp == nil || rp.Reason != reason {
			t.Errorf("reason %q: rp = %+v err = %v; a resumable reason must load", reason, rp, err)
		}
	}
	if core.IsResumableReason(nonResumable) {
		t.Fatalf("fixture reason %q became resumable; pick another", nonResumable)
	}
	path := writePerRunState(t, root, holderCycle, nonResumable, true)
	rp, err := core.PerRunCheckpointResumable(path, root, core.ResumeOptions{})
	if !errors.Is(err, core.ErrNoCheckpoint) || rp != nil {
		t.Errorf("a non-resumable per-run reason: rp = %+v err = %v; want ErrNoCheckpoint", rp, err)
	}
	disabled := writePerRunState(t, root, holderCycle+90, "stall-inactivity", false)
	if _, err := core.PerRunCheckpointResumable(disabled, root, core.ResumeOptions{}); !errors.Is(err, core.ErrNoCheckpoint) {
		t.Errorf("a disabled checkpoint: err = %v; want ErrNoCheckpoint", err)
	}
}

func TestC2734_005_HolderVerdictFollowsTheCoreRuleForEveryReason(t *testing.T) {
	classify := func(reason string) (inboxmover.Holder, error) {
		root := inboxtest.EmptyRoot(t)
		path := writePerRunState(t, root, holderCycle, reason, true)
		_, coreErr := core.PerRunCheckpointResumable(path, root, core.ResumeOptions{})
		return inboxmover.ClassifyHolder(inboxmover.Options{ProjectRoot: root, Now: func() time.Time { return escalationNow }}, holderCycle), coreErr
	}
	for _, reason := range core.ResumableReasons() {
		if got, coreErr := classify(reason); coreErr != nil || got.Verdict != inboxmover.HolderResumePending {
			t.Errorf("reason %q: holder = %+v core err = %v; want resume-pending", reason, got, coreErr)
		}
	}
	got, coreErr := classify(nonResumable)
	if !errors.Is(coreErr, core.ErrNoCheckpoint) {
		t.Fatalf("core err = %v; the fixture must be a refusal of the core rule", coreErr)
	}
	if got.Verdict != inboxmover.HolderStale || !strings.Contains(got.Reason, nonResumable) {
		t.Errorf("holder = %+v; want stale naming the refused reason %q", got, nonResumable)
	}
}

func TestC2734_006_HolderKeepsTheLooseRuleForTheSharedCycleState(t *testing.T) {
	root := inboxtest.EmptyRoot(t)
	inboxtest.WriteFile(t, filepath.Join(root, ".evolve", core.CycleStateFile), fmt.Sprintf(`{"cycle_id":%d,"phase":"tdd","goal_hash":"g","checkpoint":{"enabled":true,"reason":%q,"resumeFromPhase":"build"}}`, holderCycle, nonResumable))
	got := inboxmover.ClassifyHolder(inboxmover.Options{ProjectRoot: root, Now: func() time.Time { return escalationNow }}, holderCycle)
	if got.Verdict != inboxmover.HolderResumePending {
		t.Errorf("holder = %+v; the shared cycle state has never applied the per-run reason rule", got)
	}
}

func claimsRoot(t *testing.T, items map[string]string) {
	t.Helper()
	inboxtest.CurationRoot(t, items)
}

func runClaims(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	deps := inboxcmd.Deps{PrintVerbJSON: func(_ string, v any, out, _ io.Writer) int {
		if err := json.NewEncoder(out).Encode(v); err != nil {
			return 1
		}
		return 0
	}}
	rc := inboxcmd.Run(append([]string{"claims"}, args...), nil, &stdout, &stderr, deps)
	return rc, stdout.String(), stderr.String()
}

var parkedFixture = map[string]string{
	"processing/cycle-1837/live.json":               `{"id":"live"}`,
	"origin-conflicts/cycle-1837/parked-alpha.json": `{"id":"parked-alpha"}`,
	"origin-conflicts/cycle-1828/parked-beta.json":  `{"id":"parked-beta"}`,
}

func TestC2734_007_ClaimsListsParkedOriginConflictsWithACount(t *testing.T) {
	claimsRoot(t, parkedFixture)
	rc, out, errOut := runClaims(t)
	if rc != 0 {
		t.Fatalf("rc = %d stderr = %q", rc, errOut)
	}
	for _, id := range []string{parkedAlpha, parkedBeta} {
		if !strings.Contains(out, id) {
			t.Errorf("stdout lacks the parked origin conflict %q:\n%s", id, out)
		}
	}
	if !strings.Contains(out, "live  cycle-1837") {
		t.Errorf("the held claim line is gone:\n%s", out)
	}
	countOfTwo := regexp.MustCompile(`\b2\b`)
	counted := false
	for _, line := range strings.Split(out, "\n") {
		lower := strings.ToLower(line)
		named := strings.Contains(line, parkedAlpha) || strings.Contains(line, parkedBeta)
		if strings.Contains(lower, "parked") && countOfTwo.MatchString(line) && !named {
			counted = true
		}
	}
	if !counted {
		t.Errorf("no summary line states a count of 2 parked origin conflicts:\n%s", out)
	}
}

func TestC2734_008_ClaimsJSONCarriesTheParkedOriginConflicts(t *testing.T) {
	claimsRoot(t, parkedFixture)
	rc, out, errOut := runClaims(t, "--json")
	if rc != 0 {
		t.Fatalf("rc = %d stderr = %q", rc, errOut)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("--json is not one JSON object: %v\n%s", err, out)
	}
	for _, id := range []string{parkedAlpha, parkedBeta} {
		if !strings.Contains(out, id) {
			t.Errorf("--json lacks the parked origin conflict %q:\n%s", id, out)
		}
	}
	if _, ok := doc["claims"]; !ok {
		t.Errorf("--json lost the claims key:\n%s", out)
	}
}

func TestC2734_009_ClaimsListsParkedOriginConflictsWhenNothingIsClaimed(t *testing.T) {
	claimsRoot(t, map[string]string{"origin-conflicts/cycle-1828/parked-beta.json": `{"id":"parked-beta"}`})
	rc, out, errOut := runClaims(t)
	if rc != 0 || !strings.Contains(out, parkedBeta) {
		t.Errorf("rc = %d stdout = %q stderr = %q; a parked conflict must list even with no claim", rc, out, errOut)
	}
}

func TestC2734_010_ClaimsWithoutParkedConflictsListsNoParkedID(t *testing.T) {
	claimsRoot(t, map[string]string{"processing/cycle-1837/live.json": `{"id":"live"}`})
	rc, out, errOut := runClaims(t)
	if rc != 0 {
		t.Fatalf("rc = %d stderr = %q", rc, errOut)
	}
	if !strings.Contains(out, "live  cycle-1837") || strings.Contains(out, parkedAlpha) || strings.Contains(out, parkedBeta) {
		t.Errorf("stdout = %q; want the held claim and no parked id", out)
	}
}
