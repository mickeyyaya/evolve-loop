package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const (
	restartRecordID     = "2026-11-29-wave-194-retrospective"
	restartMergedPR     = "4242"
	restartTriggerStep  = "A4"
	restartOtherStep    = "A7"
	restartEnforcePol   = `{"incident":{"restart":{"mode":"enforce"}}}`
	restartShadowPol    = `{"incident":{"restart":{"mode":"shadow"}}}`
	restartOverrideWhy  = "the operator accepts the open monitor for this wave"
	restartProofDigest  = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	restartUsageExit    = 10
	restartRefusedExit  = 1
	restartLineTemplate = "restart: {containment: %s, countermeasure: %s, monitor: %s}"
)

type restartFixture struct {
	policy      string
	causeProven bool
	monitored   bool
	mergedFix   bool
	status      string
}

func provenRestartFixture() restartFixture {
	return restartFixture{policy: restartEnforcePol, causeProven: true, monitored: true, mergedFix: true, status: "actions-filed"}
}

func (f restartFixture) causeBlock() string {
	if !f.causeProven {
		return "    status: hypothesis\n"
	}
	run := func(exit string) string {
		return "        - {tree: abc1234, cmd: \"sh probe.sh\", exit: " + exit + ", out_sha256: " + restartProofDigest + ", ev: src-02}\n"
	}
	return "    status: confirmed\n    proof:\n      kind: red-first\n      runs:\n" + run("1") + run("0") + run("1")
}

func (f restartFixture) document() string {
	classes := "[]"
	if f.monitored {
		classes = "[host-state-test]"
	}
	pr := "0"
	if f.mergedFix {
		pr = restartMergedPR
	}
	return "---\n" +
		"schema: incident-retro/1\n" +
		"id: " + restartRecordID + "\n" +
		"title: wave 194 stopped on a shared verify-lock fault\n" +
		"wave: 194\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: brake, step: " + restartTriggerStep + ", ev: src-01}\n" +
		"status: " + f.status + "\n" +
		"records: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
		"causes:\n" +
		"  - id: C1\n" +
		"    class: host-state-test\n" +
		"    claim: \"the build floor reads the host cache\"\n" +
		f.causeBlock() +
		"    deciding_step: \"plan review\"\n" +
		"    executing_step: \"build floor\"\n" +
		"    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n" +
		"actions:\n" +
		"  - {id: A1, cause: C1, tier: engineer, guard: TestVerifyLock, owner: lane, item: verify-lock, pr: " + pr + ", priority: P1, done: \"merged\", expires: \"\", paired_with: \"\", state: done}\n" +
		"restart: {containment: false, countermeasure: false, monitor: false}\n" +
		"effectiveness: {classes: " + classes + ", unit: wave, checks: 3, results: []}\n" +
		"---\n\n# wave 194 stopped on a shared verify-lock fault\n"
}

func (f restartFixture) install(t *testing.T) string {
	t.Helper()
	repo := gittest.Fixture(t)
	repo.Write("docs/incidents/"+restartRecordID+".md", f.document())
	if f.policy != "" {
		repo.Write(".evolve/policy.json", f.policy)
	}
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "fix the verify lock (#"+restartMergedPR+")")
	return repo.Dir
}

func checkinReading(trigger wavehealth.Result, other wavehealth.Result) wavehealth.Report {
	outcome := wavehealth.OutcomeContinue
	if trigger != wavehealth.ResultOK || other != wavehealth.ResultOK {
		outcome = wavehealth.OutcomeBrake
	}
	return wavehealth.Report{
		Outcome: outcome,
		Steps: []wavehealth.Step{
			{ID: restartTriggerStep, Result: trigger},
			{ID: restartOtherStep, Result: other},
		},
	}
}

func newCheckinReads(t *testing.T, report wavehealth.Report) {
	t.Helper()
	was := issueRestartCheckin
	issueRestartCheckin = func(string, io.Writer) (wavehealth.Report, error) { return report, nil }
	t.Cleanup(func() { issueRestartCheckin = was })
}

func runRestartCheck(root string, extra ...string) (string, int) {
	args := append([]string{"restart-check", "--project-root", root}, extra...)
	return runIssueArgs(args...)
}

func restartLine(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "docs", "incidents", restartRecordID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^restart: .*$`).Find(raw)
	if m == nil {
		t.Fatalf("record has no restart line:\n%s", raw)
	}
	return string(m)
}

func sprintRestart(containment, countermeasure, monitor string) string {
	return fmt.Sprintf(restartLineTemplate, containment, countermeasure, monitor)
}

func recordStatus(t *testing.T, root string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "docs", "incidents", restartRecordID+".md"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^status: (\S+)$`).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("record has no status line:\n%s", raw)
	}
	return string(m[1])
}

func timelineRows(t *testing.T, root string) []map[string]any {
	t.Helper()
	path := filepath.Join(incidentbundle.Dir(root, restartRecordID), "timeline.ndjson")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rows []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var env struct {
			Row map[string]any `json:"row"`
		}
		if err := json.Unmarshal(line, &env); err != nil {
			t.Fatalf("timeline line is not JSON: %v\n%s", err, line)
		}
		rows = append(rows, env.Row)
	}
	return rows
}

func TestBoundaryLaunchSteps_TheRestartCheckRunsBeforeTheRelease(t *testing.T) {
	t.Parallel()
	steps := boundaryLaunchSteps(boundaryArgs{goalText: "g", runID: "r"}, "/p")

	check := slices.IndexFunc(steps, func(s boundaryStep) bool {
		return s.verb == "issue" && len(s.args) > 0 && s.args[0] == "restart-check"
	})
	release := slices.IndexFunc(steps, func(s boundaryStep) bool {
		return s.verb == "loop-stop" && slices.Contains(s.args, "--release")
	})

	if check < 0 || release < 0 || check >= release {
		t.Fatalf("restart-check must run before loop-stop --release: check at %d, release at %d, steps %v", check, release, steps)
	}
	if steps[check].advisory {
		t.Fatalf("the restart-check step must stop the boundary on failure, but it is advisory")
	}
	if !slices.Contains(steps[check].args, "/p") {
		t.Fatalf("the restart-check step must name the project root, got %v", steps[check].args)
	}
}

func TestBoundaryLaunchSteps_ARefusedRestartCheckKeepsTheBrake(t *testing.T) {
	t.Parallel()
	steps := boundaryLaunchSteps(boundaryArgs{goalText: "g", runID: "r"}, "/p")
	var ran []string
	dispatch := func(verb string, args []string, _, _ io.Writer) int {
		ran = append(ran, verb+" "+strings.Join(args, " "))
		if verb == "issue" {
			return restartRefusedExit
		}
		return 0
	}

	rc := runBoundarySteps(dispatch, steps, io.Discard, io.Discard)

	if rc != restartRefusedExit {
		t.Fatalf("a refused restart-check must stop the boundary with its exit code, got %d", rc)
	}
	for _, line := range ran {
		if strings.Contains(line, "--release") || strings.HasPrefix(line, "loop ") {
			t.Fatalf("the brake was released or the loop relaunched after a refused restart-check: %v", ran)
		}
	}
}

func TestBoundaryLaunchSteps_TheIssueVerbHasAProductionHandler(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer

	rc := dispatchPlaneVerbs(nil)("issue", []string{"restart-check", "--project-root", t.TempDir()}, io.Discard, &stderr)

	if rc != 0 || strings.Contains(stderr.String(), "no handler for step") {
		t.Fatalf("the boundary dispatch must run `issue` in process; rc=%d stderr=%q", rc, stderr.String())
	}
}

func TestRestartCheck_RefusesWithNoStoredProof(t *testing.T) {
	f := provenRestartFixture()
	f.causeProven = false
	root := f.install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("a cause with no stored proof must refuse the restart, exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("true", "false", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
	if got := recordStatus(t, root); got != "actions-filed" {
		t.Fatalf("a refused gate must not move the record, status = %s", got)
	}
}

func TestRestartCheck_RefusesAnUnmergedFixEvenWithAStoredProof(t *testing.T) {
	f := provenRestartFixture()
	f.mergedFix = false
	root := f.install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("a fix whose PR does not resolve on main must refuse the restart, exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("true", "false", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
}

func TestRestartCheck_RefusesWithNoRecurrenceMonitor(t *testing.T) {
	f := provenRestartFixture()
	f.monitored = false
	root := f.install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("a class with no recurrence monitor must refuse the restart, exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("true", "true", "false"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
}

func TestRestartCheck_RefusesWhenTheTriggerStillReadsBrake(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultBrake, wavehealth.ResultOK))

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("a trigger step that still reads BRAKE must refuse the restart, exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("false", "true", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
}

func TestRestartCheck_ARefusedCheckinReadIsNotContainment(t *testing.T) {
	root := provenRestartFixture().install(t)
	was := issueRestartCheckin
	issueRestartCheckin = func(string, io.Writer) (wavehealth.Report, error) {
		return wavehealth.Report{}, os.ErrNotExist
	}
	t.Cleanup(func() { issueRestartCheckin = was })

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("an unreadable check-in must fail closed, exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("false", "true", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
}

func TestRestartCheck_PassesWhenContainmentCountermeasureAndMonitorHold(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultBrake))

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != 0 {
		t.Fatalf("restart-check must exit 0 when the three conditions hold (only the trigger step is read), exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("true", "true", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
	if got := recordStatus(t, root); got != "restart-gated" {
		t.Fatalf("a passed gate moves the record to restart-gated, status = %s", got)
	}
}

func TestRestartCheck_ShadowModeLogsAndContinues(t *testing.T) {
	for name, policyJSON := range map[string]string{"explicit shadow": restartShadowPol, "no policy file": ""} {
		t.Run(name, func(t *testing.T) {
			f := provenRestartFixture()
			f.policy = policyJSON
			f.causeProven = false
			root := f.install(t)
			newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

			out, code := runRestartCheck(root, "--record", restartRecordID)

			if code != 0 {
				t.Fatalf("shadow mode must continue past a failing gate, exit %d\n%s", code, out)
			}
			if !strings.Contains(out, "shadow") || !strings.Contains(out, "countermeasure") {
				t.Fatalf("shadow mode must log the mode and the failing condition, got:\n%s", out)
			}
			if got, want := restartLine(t, root), sprintRestart("true", "false", "true"); got != want {
				t.Fatalf("shadow mode must still record the readings: %q, want %q", got, want)
			}
			if got := recordStatus(t, root); got != "actions-filed" {
				t.Fatalf("shadow mode must not advance a record that failed the gate, status = %s", got)
			}
		})
	}
}

func TestRestartCheck_TheModeComesFromPolicyNotTheEnvironment(t *testing.T) {
	for _, key := range []string{"EVOLVE_INCIDENT_RESTART_MODE", "EVOLVE_RESTART_MODE", "EVOLVE_RESTART_GATE", "EVOLVE_FLAG_RESTART_CHECK"} {
		t.Setenv(key, "enforce")
	}
	f := provenRestartFixture()
	f.policy = restartShadowPol
	f.causeProven = false
	root := f.install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

	shadowOut, shadowCode := runRestartCheck(root, "--record", restartRecordID)

	if shadowCode != 0 {
		t.Fatalf("an environment key must not turn shadow into enforce, exit %d\n%s", shadowCode, shadowOut)
	}

	f.policy = restartEnforcePol
	enforceRoot := f.install(t)
	for _, key := range []string{"EVOLVE_INCIDENT_RESTART_MODE", "EVOLVE_RESTART_MODE", "EVOLVE_RESTART_GATE", "EVOLVE_FLAG_RESTART_CHECK"} {
		t.Setenv(key, "shadow")
	}

	enforceOut, enforceCode := runRestartCheck(enforceRoot, "--record", restartRecordID)

	if enforceCode != restartRefusedExit {
		t.Fatalf("an environment key must not turn enforce into shadow, exit %d\n%s", enforceCode, enforceOut)
	}
}

func TestRestartCheck_AnOverrideNeedsAReasonAndWritesARow(t *testing.T) {
	failing := provenRestartFixture()
	failing.causeProven = false

	t.Run("a reason lets an enforced refusal pass and writes one timeline row", func(t *testing.T) {
		root := failing.install(t)
		newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))
		before := time.Now().UTC().Add(-time.Second)

		out, code := runRestartCheck(root, "--record", restartRecordID, "--override", restartOverrideWhy)

		if code != 0 {
			t.Fatalf("an override with a reason must let the restart pass, exit %d\n%s", code, out)
		}
		rows := timelineRows(t, root)
		var overrides []map[string]any
		for _, r := range rows {
			if r["kind"] == "restart-override" {
				overrides = append(overrides, r)
			}
		}
		if len(overrides) != 1 {
			t.Fatalf("want exactly one restart-override row, got %d in %v", len(overrides), rows)
		}
		row := overrides[0]
		if text, _ := row["text"].(string); !strings.Contains(text, restartOverrideWhy) {
			t.Errorf("the row must keep the reason, got %v", row)
		}
		if known, _ := row["known_then"].(bool); !known {
			t.Errorf("an override is known when it is written: %v", row)
		}
		at, err := time.Parse(time.RFC3339, row["at"].(string))
		if err != nil || at.Before(before) {
			t.Errorf("the row needs an exact UTC time at or after the call, got %v (%v)", row["at"], err)
		}
		if err := incidentkb.VerifyRetroChain(filepath.Join(incidentbundle.Dir(root, restartRecordID), "timeline.ndjson")); err != nil {
			t.Errorf("the timeline hash chain must stay valid: %v", err)
		}
		if got, want := restartLine(t, root), sprintRestart("true", "false", "true"); got != want {
			t.Errorf("an override must not rewrite the readings: %q, want %q", got, want)
		}
	})

	for name, reason := range map[string]string{"empty reason": "", "blank reason": "   "} {
		t.Run(name+" is a usage error and writes no row", func(t *testing.T) {
			root := failing.install(t)
			newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

			out, code := runRestartCheck(root, "--record", restartRecordID, "--override", reason)

			if code != restartUsageExit {
				t.Fatalf("%s must be a usage error, exit %d\n%s", name, code, out)
			}
			if rows := timelineRows(t, root); len(rows) != 0 {
				t.Fatalf("a refused override must write no row, got %v", rows)
			}
		})
	}

	t.Run("no override writes no row when the gate refuses", func(t *testing.T) {
		root := failing.install(t)
		newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

		_, code := runRestartCheck(root, "--record", restartRecordID)

		if code != restartRefusedExit || len(timelineRows(t, root)) != 0 {
			t.Fatalf("a plain refusal exits 1 with no row, exit %d rows %v", code, timelineRows(t, root))
		}
	})
}

func TestRestartCheck_WithoutARecordItChecksEachOpenBrakeRetrospective(t *testing.T) {
	t.Run("no retrospective is open", func(t *testing.T) {
		root := gittest.Fixture(t).Dir
		newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

		out, code := runRestartCheck(root)

		if code != 0 {
			t.Fatalf("with no open brake retrospective the gate has nothing to refuse, exit %d\n%s", code, out)
		}
	})

	t.Run("an open brake retrospective that fails refuses the boundary", func(t *testing.T) {
		f := provenRestartFixture()
		f.causeProven = false
		root := f.install(t)
		newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

		out, code := runRestartCheck(root)

		if code != restartRefusedExit {
			t.Fatalf("an open brake retrospective with no proof must refuse, exit %d\n%s", code, out)
		}
	})

	t.Run("a retrospective that already passed the gate is not checked again", func(t *testing.T) {
		f := provenRestartFixture()
		f.causeProven = false
		f.status = "restart-gated"
		root := f.install(t)
		newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

		out, code := runRestartCheck(root)

		if code != 0 {
			t.Fatalf("a gated retrospective is closed to the gate, exit %d\n%s", code, out)
		}
	})
}

func TestRestartCheck_AnUnknownRecordIsAnError(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))

	out, code := runRestartCheck(root, "--record", "2026-01-01-no-such-record")

	if code != restartRefusedExit {
		t.Fatalf("a record that does not exist must fail, exit %d\n%s", code, out)
	}
}
