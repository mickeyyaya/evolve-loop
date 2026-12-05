package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const retroTestID = "2026-12-01-wave-9-retrospective"

const retroTestWindow = "2026-12-01T00:00:00Z/2026-12-01T12:00:00Z"

func retroSignalLine(seq int, ts, severity, code string) string {
	return fmt.Sprintf(`{"schema_version":"signal/1.0","seq":%d,"pid":1,"ts":%q,"cycle":2700,"module":"gate.repo","origin":"fixture","kind":"gate.rejected","code":%q,"severity":%q,"reason":"fixture","fields":{}}`, seq, ts, code, severity)
}

func writeRetroProject(t *testing.T, signals []string, recordSignals string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "signals.ndjson"), []byte(strings.Join(signals, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if recordSignals != "" {
		dir := filepath.Join(root, incidentkb.RelDir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		record := "---\nschema: incident-record/1\nid: 2026-12-01-fixture-fault\ntitle: fixture fault\nlevel: L2\nstatus: open\nselfheal: none\nfingerprint: fx\nsignals: [" + recordSignals + "]\nprs: []\ncommits: []\nitems: []\nactions: []\n---\n"
		if err := os.WriteFile(filepath.Join(dir, "2026-12-01-fixture-fault.md"), []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunIssue_RetroPrintsTheScopeCountsAndExitsZeroWhenEveryEventIsMapped(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
		retroSignalLine(2, "2026-12-01T02:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
		retroSignalLine(3, "2026-12-01T03:00:00Z", "INFO", "GATE_REPO_FIXTURE"),
		retroSignalLine(4, "2026-12-02T03:00:00Z", "WARN", "GATE_REPO_OTHER"),
	}, "GATE_REPO_FIXTURE")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 0 || !strings.Contains(out, "events=2 mapped=2 excluded=0 unmapped=0") {
		t.Fatalf("retro: exit %d\n%s", code, out)
	}
	scope, err := incidentkb.ReadRetroScope(filepath.Join(root, "knowledge-base", "incidents", retroTestID))
	if err != nil || scope.Events != 2 || len(scope.Rows) != 2 {
		t.Errorf("ReadRetroScope = %+v, %v, want the two WARN signals of the window in the scope ledger", scope, err)
	}
}

func TestRunIssue_RetroJSONCarriesTheSummaryLineAndTheCounts(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE")}, "GATE_REPO_FIXTURE")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow, "--json")
	if code != 0 {
		t.Fatalf("retro --json: exit %d\n%s", code, out)
	}
	var got struct {
		Summary  string `json:"summary"`
		Events   int    `json:"events"`
		Mapped   int    `json:"mapped"`
		Excluded int    `json:"excluded"`
		Unmapped int    `json:"unmapped"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("retro --json is not one JSON object: %v\n%s", err, out)
	}
	if got.Summary != "events=1 mapped=1 excluded=0 unmapped=0" || got.Events != 1 || got.Mapped != 1 || got.Unmapped != 0 {
		t.Errorf("json = %+v", got)
	}
}

func TestRunIssue_RetroExitsOneAndNamesTheCountWhenAnEventIsUnmapped(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
		retroSignalLine(2, "2026-12-01T02:00:00Z", "INCIDENT", "GATE_REPO_NOBODY_KNOWS"),
	}, "GATE_REPO_FIXTURE")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "events=2 mapped=1 excluded=0 unmapped=1") {
		t.Errorf("retro with an unmapped event: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAnUnreadableSignalStoreIsAnUnmappedEvent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "signals.ndjson"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "unmapped=1") {
		t.Errorf("retro with an unreadable store: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroASecondRunAppendsToTheLedgerOfTheFirst(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE")}, "GATE_REPO_FIXTURE")
	if _, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 0 {
		t.Fatal("first run failed")
	}
	ledger := filepath.Join(root, "knowledge-base", "incidents", retroTestID, "scope.ndjson")
	before, _ := os.ReadFile(ledger)
	f, err := os.OpenFile(filepath.Join(root, ".evolve", "signals.ndjson"), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(retroSignalLine(2, "2026-12-01T04:00:00Z", "WARN", "GATE_REPO_FIXTURE") + "\n")
	f.Close()
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 0 || !strings.Contains(out, "events=2") {
		t.Fatalf("second run: exit %d\n%s", code, out)
	}
	after, _ := os.ReadFile(ledger)
	if !strings.HasPrefix(string(after), string(before)) || len(after) <= len(before) {
		t.Error("the second run did not append to the first ledger")
	}
}

func TestRunIssue_RetroDueLogsTheInputsOfEachTriggerAndNeedsNoWindow(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE")}, "")
	out, code := runIssueArgs("retro", "--project-root", root, "--due", "--operator")
	if code != 0 {
		t.Fatalf("retro --due: exit %d\n%s", code, out)
	}
	for _, kind := range []string{incidentkb.TriggerBrake, incidentkb.TriggerRepeat, incidentkb.TriggerShare, incidentkb.TriggerOperator} {
		if !strings.Contains(out, kind) {
			t.Errorf("retro --due output names no trigger %q\n%s", kind, out)
		}
	}
	if !strings.Contains(out, "operator fired=true") {
		t.Errorf("--operator did not fire the operator trigger\n%s", out)
	}
}

func TestRunIssue_RetroUsageErrorsExitTen(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"retro"}, {"retro", "--window", "not-a-window"}, {"retro", "--wave", "x"}} {
		if out, code := runIssueArgs(args...); code != 10 {
			t.Errorf("args %v: exit %d, want 10\n%s", args, code, out)
		}
	}
}
