package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func saveWaveRecords(t *testing.T, root string, records ...wave.Record) {
	t.Helper()
	store := wave.NewStore(filepath.Join(root, ".evolve"))
	for _, r := range records {
		if err := store.Save(r); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunIssue_RetroWaveTakesTheWindowOfTheWaveRecordAndNamesTheLedgerAfterIt(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{
		retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
		retroSignalLine(2, "2026-12-01T09:00:00Z", "WARN", "GATE_REPO_FIXTURE"),
	}, "GATE_REPO_FIXTURE")
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ended := start.Add(2 * time.Hour)
	next := start.Add(10 * time.Hour)
	saveWaveRecords(t, root,
		wave.Record{Number: 8, StartedAt: start, EndedAt: &ended},
		wave.Record{Number: 9, StartedAt: start.Add(8 * time.Hour)},
		wave.Record{Number: 10, StartedAt: next},
	)
	out, code := runIssueArgs("retro", "--project-root", root, "--wave", "8")
	if code != 0 || !strings.Contains(out, "events=1 mapped=1") {
		t.Fatalf("wave 8 (ended): exit %d\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(root, "knowledge-base", "incidents", "2026-12-01-wave-8-retrospective", "scope.ndjson")); err != nil {
		t.Errorf("the default id did not name the ledger: %v", err)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--wave", "9"); code != 0 || !strings.Contains(out, "events=1 mapped=1") {
		t.Errorf("wave 9 (open, closed by the next wave start): exit %d\n%s", code, out)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--wave", "10"); code != 0 || !strings.Contains(out, "events=0") {
		t.Errorf("wave 10 (open, last): exit %d\n%s", code, out)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--wave", "77"); code != 1 || !strings.Contains(out, "no record of wave 77") {
		t.Errorf("unknown wave: exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAnUnreadableWaveStoreExitsOne(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "waves"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--wave", "1"); code != 1 {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAMalformedSignalLineMakesTheStoreUnreadable(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{"not json", retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "GATE_REPO_FIXTURE")}, "GATE_REPO_FIXTURE")
	out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow)
	if code != 1 || !strings.Contains(out, "unmapped=1") || !strings.Contains(out, "unmapped signals-unreadable source=signals kind=source-unreadable") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroAMissingSignalStoreHasNoEvents(t *testing.T) {
	t.Parallel()
	out, code := runIssueArgs("retro", "--project-root", t.TempDir(), "--id", retroTestID, "--window", retroTestWindow)
	if code != 0 || !strings.Contains(out, "events=0 mapped=0 excluded=0 unmapped=0") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroRefusesABadIdOrWindowOrRecord(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "X_Y")}, "X_Y")
	for name, args := range map[string][]string{
		"no id":              {"retro", "--project-root", root, "--window", retroTestWindow},
		"bad id":             {"retro", "--project-root", root, "--id", "BAD", "--window", retroTestWindow},
		"window reversed":    {"retro", "--project-root", root, "--id", retroTestID, "--window", "2026-12-02T00:00:00Z/2026-12-01T00:00:00Z"},
		"window one time":    {"retro", "--project-root", root, "--id", retroTestID, "--window", "2026-12-01T00:00:00Z"},
		"extra argument":     {"retro", "--project-root", root, "stray"},
		"wave and no window": {"retro", "--project-root", root, "--id", retroTestID},
	} {
		if out, code := runIssueArgs(args...); code != 10 {
			t.Errorf("%s: exit %d, want 10\n%s", name, code, out)
		}
	}
	bad := filepath.Join(root, "docs", "incidents", "2026-12-03-broken.md")
	if err := os.WriteFile(bad, []byte("---\nbroken\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 1 {
		t.Errorf("a record that does not parse: exit %d, want 1\n%s", code, out)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--due"); code != 1 {
		t.Errorf("--due with a record that does not parse: exit %d, want 1\n%s", code, out)
	}
}

func TestRunIssue_RetroDueCountsTheRecordsOfEachClassAgainstThePolicy(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "X_Y")}, "")
	if err := os.MkdirAll(filepath.Join(root, "docs", "incidents"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"2026-12-01-one", "2026-12-02-two"} {
		doc := "---\nschema: incident-record/1\nid: " + id + "\ntitle: t\nlevel: record\nstatus: open\nselfheal: none\nfingerprint: f\nsignals: []\nprs: []\ncommits: []\nitems: []\nactions: []\neffectiveness: {metric: {code: HOST_FIXTURE_CLASS}}\n---\n"
		if err := os.WriteFile(filepath.Join(root, "docs", "incidents", id+".md"), []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, code := runIssueArgs("retro", "--project-root", root, "--due")
	if code != 0 || !strings.Contains(out, "repeat fired=true") || !strings.Contains(out, "HOST_FIXTURE_CLASS=records=2") || !strings.Contains(out, "operator fired=false") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRunIssue_RetroALedgerDirectoryThatCannotBeMadeExitsOne(t *testing.T) {
	t.Parallel()
	root := writeRetroProject(t, []string{retroSignalLine(1, "2026-12-01T01:00:00Z", "WARN", "X_Y")}, "X_Y")
	if err := os.WriteFile(filepath.Join(root, "knowledge-base"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("retro", "--project-root", root, "--id", retroTestID, "--window", retroTestWindow); code != 1 {
		t.Errorf("exit %d\n%s", code, out)
	}
}
