//go:build acs

package cycle2711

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
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	escalatedID     = "recurring-item"
	escalationCycle = 2711
	nonResumable    = "phase-complete"
	holderCycle     = 1836
)

var escalationNow = time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

func writeItem(t *testing.T, path, id string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"id": id, "weight": 0.7, "action": "fix"})
	if err != nil {
		t.Fatal(err)
	}
	inboxtest.WriteFile(t, path, string(body))
}

func applyEscalation(t *testing.T, copies ...string) recurrence.ApplyResult {
	t.Helper()
	root := t.TempDir()
	inboxDir := filepath.Join(root, "inbox")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, rel := range copies {
		writeItem(t, filepath.Join(inboxDir, filepath.FromSlash(rel)), escalatedID)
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

func requireSkippedNotEscalated(t *testing.T, res recurrence.ApplyResult) {
	t.Helper()
	if len(res.Escalated) != 0 {
		t.Errorf("Escalated = %v; an escalation must never act on this layout", res.Escalated)
	}
	if len(res.Skipped) != 1 || res.Skipped[0] != escalatedID {
		t.Errorf("Skipped = %v; want [%s]", res.Skipped, escalatedID)
	}
}

func TestC2711_001_EscalationForAClaimedIDIgnoresParkedAndProcessedCopies(t *testing.T) {
	cases := map[string][]string{
		"claim plus a parked origin conflict": {"processing/cycle-1061/" + escalatedID + ".json", "origin-conflicts/cycle-1061/" + escalatedID + ".json"},
		"claim plus a processed copy":         {"processing/cycle-1061/" + escalatedID + ".json", "processed/cycle-1050/" + escalatedID + ".json"},
		"claim plus both":                     {"processing/cycle-1061/" + escalatedID + ".json", "origin-conflicts/cycle-1061/" + escalatedID + ".json", "processed/cycle-1050/" + escalatedID + ".json"},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			requireSkippedNotEscalated(t, applyEscalation(t, copies...))
		})
	}
}

func TestC2711_002_EscalationNeverActsOnAParkedOrProcessedCopyAlone(t *testing.T) {
	cases := map[string][]string{
		"only a parked origin conflict": {"origin-conflicts/cycle-1061/" + escalatedID + ".json"},
		"only a processed copy":         {"processed/cycle-1050/" + escalatedID + ".json"},
		"a parked and a processed copy": {"origin-conflicts/cycle-1061/" + escalatedID + ".json", "processed/cycle-1050/" + escalatedID + ".json"},
		"a claim alone stays skipped":   {"processing/cycle-1061/" + escalatedID + ".json"},
	}
	for name, copies := range cases {
		t.Run(name, func(t *testing.T) {
			requireSkippedNotEscalated(t, applyEscalation(t, copies...))
		})
	}
}

func TestC2711_003_EscalationStillActsOnTheOpenRootCopy(t *testing.T) {
	cases := map[string][]string{
		"a root copy alone":                    {escalatedID + ".json"},
		"a root copy beside a processed copy":  {escalatedID + ".json", "processed/cycle-1050/" + escalatedID + ".json"},
		"a root copy beside a parked conflict": {escalatedID + ".json", "origin-conflicts/cycle-1061/" + escalatedID + ".json"},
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

func checkpointState(cycle int, reason string, enabled bool) string {
	return fmt.Sprintf(`{"cycle_id":%d,"phase":"tdd","goal_hash":"g","checkpoint":{"enabled":%t,"reason":%q,"resumeFromPhase":"build"}}`, cycle, enabled, reason)
}

func writePerRunState(t *testing.T, root string, cycle int, reason string, enabled bool) string {
	t.Helper()
	path := filepath.Join(root, ".evolve", "runs", fmt.Sprintf("cycle-%d", cycle), core.CycleStateFile)
	inboxtest.WriteFile(t, path, checkpointState(cycle, reason, enabled))
	return path
}

func TestC2711_004_CoreOwnsThePerRunResumableReasonRule(t *testing.T) {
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

func holderVerdictFor(t *testing.T, reason string, cycle int) inboxmover.Holder {
	t.Helper()
	root := inboxtest.EmptyRoot(t)
	writePerRunState(t, root, cycle, reason, true)
	return inboxmover.ClassifyHolder(inboxmover.Options{ProjectRoot: root, Now: func() time.Time { return escalationNow }}, cycle)
}

func TestC2711_005_HolderVerdictFollowsTheCoreRuleForEveryReason(t *testing.T) {
	for _, reason := range core.ResumableReasons() {
		if got := holderVerdictFor(t, reason, holderCycle); got.Verdict != inboxmover.HolderResumePending {
			t.Errorf("reason %q: holder = %+v; want resume-pending", reason, got)
		}
	}
	got := holderVerdictFor(t, nonResumable, holderCycle)
	if got.Verdict != inboxmover.HolderStale || !strings.Contains(got.Reason, nonResumable) {
		t.Errorf("reason %q: holder = %+v; want stale naming the reason", nonResumable, got)
	}
}

func TestC2711_006_HolderCallsTheCoreRuleAndKeepsNoCopyOfIt(t *testing.T) {
	holder := filepath.Join(acsassert.GoModuleDir(t), "internal", "inboxmover", "holder.go")
	if !acsassert.FileContains(t, holder, "core.PerRunCheckpointResumable(") {
		t.Errorf("holder.go does not call core.PerRunCheckpointResumable")
	}
	if !acsassert.FileNotContains(t, holder, "IsResumableReason") {
		t.Errorf("holder.go still restates the resumable-reason rule")
	}
}

const (
	parkedAlpha = "parked-alpha"
	parkedBeta  = "parked-beta"
)

func claimsRoot(t *testing.T, parked bool) string {
	t.Helper()
	items := map[string]string{
		"processing/cycle-1837/live.json": `{"id":"live"}`,
	}
	if parked {
		items["origin-conflicts/cycle-1837/"+parkedAlpha+".json"] = `{"id":"` + parkedAlpha + `"}`
		items["origin-conflicts/cycle-1828/"+parkedBeta+".json"] = `{"id":"` + parkedBeta + `"}`
	}
	return inboxtest.CurationRoot(t, items)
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

var countOfTwo = regexp.MustCompile(`\b2\b`)

func TestC2711_007_ClaimsListsParkedOriginConflictsWithACount(t *testing.T) {
	claimsRoot(t, true)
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
	counted := false
	for _, line := range strings.Split(out, "\n") {
		lower := strings.ToLower(line)
		if (strings.Contains(lower, "parked") || strings.Contains(lower, "origin")) && countOfTwo.MatchString(line) && !strings.Contains(line, parkedAlpha) && !strings.Contains(line, parkedBeta) {
			counted = true
		}
	}
	if !counted {
		t.Errorf("no line states a count of 2 parked origin conflicts:\n%s", out)
	}
}

func TestC2711_008_ClaimsJSONCarriesTheParkedOriginConflicts(t *testing.T) {
	claimsRoot(t, true)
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

func TestC2711_009_ClaimsWithoutParkedConflictsStillSucceeds(t *testing.T) {
	claimsRoot(t, false)
	rc, out, errOut := runClaims(t)
	if rc != 0 {
		t.Fatalf("rc = %d stderr = %q", rc, errOut)
	}
	if !strings.Contains(out, "live  cycle-1837") || strings.Contains(out, parkedAlpha) {
		t.Errorf("stdout = %q; want the held claim and no parked id", out)
	}
}
