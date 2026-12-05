package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	retroUnnamedCode    = "ORCHESTRATOR_PHASE_VERDICT_WARN"
	retroSessionCode    = "LOOP_ORCH_OPTIMISTIC_ADMISSION_FAILED"
	retroBrakeCode      = "LOOP_STOP"
	retroReasonByDesign = "expected-by-design"
)

func retroLedgerDir(root string) string {
	return filepath.Join(root, "knowledge-base", "incidents", retroTestID)
}

func retroSignalOutsideTheWindow() string {
	return retroSignalLine(99, "2026-12-09T00:00:00Z", "WARN", "GATE_REPO_ELSEWHERE")
}

func writeRetroSessionLog(t *testing.T, root, date, code string) string {
	t.Helper()
	dir := filepath.Join(root, incidentkb.RelDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := date + "-session-log.md"
	row := fmt.Sprintf("# %s: session log of small mistakes\n\n| Time (UTC) | Mistake | Evidence | Fix | Cause |\n|---|---|---|---|---|\n| 10:00:00 | The `%s` warning fired and the console read it. | `x.txt` | none | fixture |\n", date, code)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func writeRetroSelfHealIncident(t *testing.T, root, id, fingerprint, openedAt, recordDoc string) {
	t.Helper()
	dir := filepath.Join(root, ".evolve", "incidents")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"schema":"evolve.incident/1","id":%q,"fingerprint":%q,"class":"system","subject":"fixture","severity":"INCIDENT","tier":"T1","state":"open","sources":[],"recurrence":1,"reopened":0,"attempts":0,"repro_test":"","record_doc":%q,"summary":"fixture","opened_at":%q,"last_seen_at":%q,"closed_at":null}`, id, fingerprint, recordDoc, openedAt, openedAt)
	if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeRetroBrake(t *testing.T, root, stamp string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, ".evolve", "loop-stop"), []byte(stamp+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func scopeRowOfEvent(t *testing.T, root, event string) incidentkb.ScopeRow {
	t.Helper()
	scope, err := incidentkb.ReadRetroScope(retroLedgerDir(root))
	if err != nil {
		t.Fatalf("ReadRetroScope: %v", err)
	}
	for _, row := range scope.Rows {
		if row.Event == event {
			return row
		}
	}
	t.Fatalf("no scope row for event %q in %+v", event, scope.Rows)
	return incidentkb.ScopeRow{}
}

func TestRunIssue_RetroExcludeMapsACodeToAnExclusionWithAReasonFromTheFixedList(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode)}, "")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--exclude", retroUnnamedCode+"="+retroReasonByDesign)
	if code != 0 || !strings.Contains(out, "events=1 mapped=0 excluded=1 unmapped=0") {
		t.Fatalf("retro --exclude: exit %d\n%s", code, out)
	}
	row := scopeRowOfEvent(t, root, "signals-1-1")
	if row.Map != incidentkb.MapExclusion || row.Reason != retroReasonByDesign {
		t.Errorf("scope row = map %q reason %q, want an exclusion with the reason %q", row.Map, row.Reason, retroReasonByDesign)
	}
}

func TestRunIssue_RetroExcludeIsRepeatableAndMapsOnlyTheCodesItNames(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode),
		retroSignalLine(2, "2026-12-01T02:00:00Z", "WARN", retroSessionCode),
		retroSignalLine(3, "2026-12-01T03:00:00Z", "WARN", "GATE_REPO_NOBODY_KNOWS"),
	}, "")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow,
		"--exclude", retroUnnamedCode+"=informational-only", "--exclude", retroSessionCode+"=duplicate-of-mapped-event")
	if code != 1 || !strings.Contains(out, "events=3 mapped=0 excluded=2 unmapped=1") {
		t.Errorf("two exclusions, one unnamed code: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAnExcludeReasonOutsideTheFixedListIsAUsageErrorAndWritesNoLedger(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode)}, "")
	other := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode)}, "")
	if out, code := runIssueArgs("retro", "--project-root", other, "--id", retroTestID, "--window", retroTestWindow, "--exclude", retroUnnamedCode+"="+retroReasonByDesign); code != 0 {
		t.Fatalf("a valid --exclude: exit %d, want 0\n%s", code, out)
	}
	for _, flagValue := range []string{retroUnnamedCode + "=because-i-said-so", retroUnnamedCode + "=", retroUnnamedCode, "=" + retroReasonByDesign} {
		out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--exclude", flagValue)
		if code != 10 {
			t.Errorf("--exclude %q: exit %d, want 10\n%s", flagValue, code, out)
		}
	}
	if _, err := os.Stat(retroLedgerDir(root)); !os.IsNotExist(err) {
		t.Errorf("a refused --exclude wrote a ledger directory: %v", err)
	}
}

func TestRunIssue_RetroASessionLogRowThatNamesTheCodeMapsTheEventToThatLog(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroSessionCode)}, "")
	logName := writeRetroSessionLog(t, root, "2026-12-01", retroSessionCode)
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 0 || !strings.Contains(out, "events=1 mapped=1 excluded=0 unmapped=0") {
		t.Fatalf("retro with a session-log row: exit %d\n%s", code, out)
	}
	row := scopeRowOfEvent(t, root, "signals-1-1")
	if row.Map != incidentkb.MapSessionLog || !strings.Contains(row.Ref, strings.TrimSuffix(logName, ".md")) {
		t.Errorf("scope row = map %q ref %q, want a session-log map that names %s", row.Map, row.Ref, logName)
	}
}

func TestRunIssue_RetroASessionLogThatDoesNotNameTheCodeLeavesTheEventUnmapped(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode)}, "")
	writeRetroSessionLog(t, root, "2026-12-01", retroSessionCode)
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "events=1 mapped=0 excluded=0 unmapped=1") {
		t.Errorf("retro with an unrelated session log: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroARecordBeatsTheSessionLogAndTheSessionLogBeatsAnExclusion(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
		retroSignalLine(2, "2026-12-01T02:00:00Z", "WARN", retroSessionCode),
	}, "GATE_REPO_FIXTURE")
	writeRetroSessionLog(t, root, "2026-12-01", "GATE_REPO_FIXTURE")
	writeRetroSessionLog(t, root, "2026-12-02", retroSessionCode)
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow,
		"--exclude", "GATE_REPO_FIXTURE="+retroReasonByDesign, "--exclude", retroSessionCode+"="+retroReasonByDesign)
	if code != 0 || !strings.Contains(out, "events=2 mapped=2 excluded=0 unmapped=0") {
		t.Fatalf("precedence: exit %d\n%s", code, out)
	}
	if row := scopeRowOfEvent(t, root, "signals-1-1"); row.Map != incidentkb.MapRecord {
		t.Errorf("a code named by a record and a session log mapped to %q, want record", row.Map)
	}
	if row := scopeRowOfEvent(t, root, "signals-1-2"); row.Map != incidentkb.MapSessionLog {
		t.Errorf("a code named by a session log and an exclusion mapped to %q, want session-log", row.Map)
	}
}

func TestRunIssue_RetroASecondRunWithAnExclusionBringsAnUnmappedWindowToZeroAndOnlyAppends(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode)}, "")
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 1 || !strings.Contains(out, "unmapped=1") {
		t.Fatalf("first run: exit %d\n%s", code, out)
	}
	ledger := filepath.Join(retroLedgerDir(root), "scope.ndjson")
	before, _ := os.ReadFile(ledger)
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--exclude", retroUnnamedCode+"="+retroReasonByDesign)
	if code != 0 || !strings.Contains(out, "events=1 mapped=0 excluded=1 unmapped=0") {
		t.Fatalf("second run with an exclusion: exit %d\n%s", code, out)
	}
	after, _ := os.ReadFile(ledger)
	if !strings.HasPrefix(string(after), string(before)) || len(after) <= len(before) {
		t.Error("the second run did not append to the ledger of the first run")
	}
	if problems := incidentkb.CheckRetro(retroLedgerDir(root)); len(problems) != 0 {
		t.Errorf("CheckRetro after the second run = %v, want none", problems)
	}
}

func TestRunIssue_RetroASelfHealIncidentOpenedInTheWindowIsAnEventMappedByItsRecordDoc(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "GATE_REPO_FIXTURE")
	writeRetroSelfHealIncident(t, root, "inc-2026-12-01-aaaa0001", "system:one", "2026-12-01T04:00:00Z", incidentkb.RelDir+"/2026-12-01-fixture-fault.md")
	writeRetroSelfHealIncident(t, root, "inc-2026-12-01-bbbb0002", "system:two", "2026-12-20T04:00:00Z", "")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 0 || !strings.Contains(out, "events=1 mapped=1 excluded=0 unmapped=0") {
		t.Fatalf("one incident in the window, one outside: exit %d\n%s", code, out)
	}
	row := scopeRowOfEvent(t, root, "selfheal-inc-2026-12-01-aaaa0001")
	if row.Source != "selfheal" || row.Map != incidentkb.MapRecord || row.Ref != "2026-12-01-fixture-fault" {
		t.Errorf("scope row = source %q map %q ref %q, want selfheal, record, 2026-12-01-fixture-fault", row.Source, row.Map, row.Ref)
	}
}

func TestRunIssue_RetroASelfHealIncidentWithNoRecordDocIsUnmappedUntilAnExclusionNamesItsFingerprint(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	writeRetroSelfHealIncident(t, root, "inc-2026-12-01-cccc0003", "system:fixture", "2026-12-01T04:00:00Z", "")
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 1 || !strings.Contains(out, "events=1 mapped=0 excluded=0 unmapped=1") {
		t.Fatalf("incident with no record doc: exit %d\n%s", code, out)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--exclude", "system:fixture=outside-incident-scope")
	if code != 0 || !strings.Contains(out, "events=1 mapped=0 excluded=1 unmapped=0") {
		t.Errorf("incident excluded by fingerprint: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAnUnreadableSelfHealStoreIsAnUnmappedEvent(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	if err := os.WriteFile(filepath.Join(root, ".evolve", "incidents"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "unmapped=1") {
		t.Errorf("retro with an unreadable self-heal store: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroABrakeEngagedInTheWindowIsAnEventAndABrakeOutsideItIsNot(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	writeRetroBrake(t, root, "2026-12-01T05:00:00Z")
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 1 || !strings.Contains(out, "events=1 mapped=0 excluded=0 unmapped=1") {
		t.Fatalf("brake in the window: exit %d\n%s", code, out)
	}
	row := scopeRowOfEvent(t, root, "brake-loop-stop")
	if row.Source != "brake" || row.Kind != "brake" {
		t.Errorf("scope row = source %q kind %q, want brake and brake", row.Source, row.Kind)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--exclude", retroBrakeCode+"="+retroReasonByDesign)
	if code != 0 || !strings.Contains(out, "events=1 mapped=0 excluded=1 unmapped=0") {
		t.Errorf("brake excluded by the code %s: exit %d\n%s", retroBrakeCode, code, out)
	}

	outside := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	writeRetroBrake(t, outside, "2026-12-20T05:00:00Z")
	if out, code := runIssueArgs("retro", "--project-root", outside, "--id", retroTestID, "--window", retroTestWindow); code != 0 || !strings.Contains(out, "events=0") {
		t.Errorf("brake outside the window: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroABrakeFileThatCannotBeReadAsATimeIsAnUnmappedEventNotASkip(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	writeRetroBrake(t, root, "engaged yesterday")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "unmapped=1") {
		t.Errorf("retro with a garbled brake file: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroWaveWindowReachesUnmappedZeroOnRealisticCodesThroughRecordSessionLogExclusionIncidentAndBrake(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroUnnamedCode),
		retroSignalLine(2, "2026-12-01T02:00:00Z", "WARN", retroSessionCode),
		retroSignalLine(3, "2026-12-01T03:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
	}, "GATE_REPO_FIXTURE")
	writeRetroSessionLog(t, root, "2026-12-01", retroSessionCode)
	writeRetroSelfHealIncident(t, root, "inc-2026-12-01-dddd0004", "system:four", "2026-12-01T04:00:00Z", incidentkb.RelDir+"/2026-12-01-fixture-fault.md")
	writeRetroBrake(t, root, "2026-12-01T05:00:00Z")
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ended := start.Add(12 * time.Hour)
	saveWaveRecords(t, root, wave.Record{Number: 194, StartedAt: start, EndedAt: &ended})

	args := []string{"retro", "--project-root", root, "--id", retroTestID, "--wave", "194", "--json"}
	out, code := runIssueArgs(args...)
	if code != 1 {
		t.Fatalf("the window with no exclusions: exit %d, want 1 (two unmapped events)\n%s", code, out)
	}
	out, code = runIssueArgs(append(args, "--exclude", retroUnnamedCode+"="+retroReasonByDesign, "--exclude", retroBrakeCode+"="+retroReasonByDesign)...)
	if code != 0 {
		t.Fatalf("the window with its exclusions: exit %d\n%s", code, out)
	}
	var got struct {
		Summary  string `json:"summary"`
		Events   int    `json:"events"`
		Mapped   int    `json:"mapped"`
		Excluded int    `json:"excluded"`
		Unmapped int    `json:"unmapped"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil {
		t.Fatalf("--json is not one JSON object: %v\n%s", err, out)
	}
	if got.Summary != "events=5 mapped=3 excluded=2 unmapped=0" || got.Events != 5 || got.Mapped != 3 || got.Excluded != 2 || got.Unmapped != 0 {
		t.Errorf("json = %+v, want events=5 mapped=3 excluded=2 unmapped=0", got)
	}
}

func TestRunIssue_RetroASelfHealRecordDocThatNamesNoFileLeavesTheIncidentUnmapped(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	writeRetroSelfHealIncident(t, root, "inc-2026-12-01-eeee0005", "system:five", "2026-12-01T04:00:00Z", incidentkb.RelDir+"/2026-12-01-no-such-record.md")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "events=1 mapped=0 excluded=0 unmapped=1") {
		t.Errorf("record_doc without a file: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroABrakeThatCannotBeReadIsAnUnmappedEvent(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalOutsideTheWindow()}, "")
	if err := os.Mkdir(filepath.Join(root, ".evolve", "loop-stop"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "unmapped=1") {
		t.Errorf("retro with a brake that is a directory: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroASessionLogDirectoryThatCannotBeReadFailsTheVerbWithExitOne(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", retroSessionCode)}, "")
	if err := os.MkdirAll(filepath.Join(root, incidentkb.RelDir, "2026-12-01-session-log.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 {
		t.Errorf("retro with an unreadable session log: exit %d, want 1\n%s", code, out)
	}
	if _, err := os.Stat(retroLedgerDir(root)); !os.IsNotExist(err) {
		t.Errorf("a failed read wrote a ledger directory: %v", err)
	}
}

func TestReadRetroSessionLogs_ARecordDirectoryThatIsAFileIsAnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, incidentkb.RelDir), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if logs, err := readRetroSessionLogs(root); err == nil {
		t.Errorf("readRetroSessionLogs = %v, nil; want an error", logs)
	}
}
