package incidentkb_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func TestAPICover_NamesEveryExportedSymbol(t *testing.T) {
	t.Parallel()
	if _, err := time.Parse("2006-01-02", incidentkb.LegacyCutoff); incidentkb.Schema != "incident-record/1" || incidentkb.SchemaV2 != "incident-record/2" || incidentkb.RelDir == "" || err != nil {
		t.Fatalf("unexpected constants: %q %q %q %q (%v)", incidentkb.Schema, incidentkb.SchemaV2, incidentkb.RelDir, incidentkb.LegacyCutoff, err)
	}
	if _, err := time.Parse("2006-01-02", incidentkb.CitationCutoff); err != nil {
		t.Fatalf("CitationCutoff %q invalid: %v", incidentkb.CitationCutoff, err)
	}
	for _, code := range []string{
		incidentkb.CodeNoBundle,
		incidentkb.CodeNoAction,
		incidentkb.CodeInexactTime,
		incidentkb.CodeNoIndexRow,
		incidentkb.CodeAbsentEntry,
		incidentkb.CodeUnknownCommit,
		incidentkb.CodeUnknownPR,
		incidentkb.CodeUnknownTest,
		incidentkb.CodeUnknownItem,
		incidentkb.CodeUncitedRow,
		incidentkb.CodeUncitedLog,
		incidentkb.CodeSchema2Required,
		incidentkb.CodeWeakCause,
		incidentkb.CodeNoGuard,
		incidentkb.CodeUnboundedWeakAction,
	} {
		if code == "" {
			t.Fatal("finding code must be non-empty")
		}
	}
	if incidentkb.ErrMissingMarker == nil || incidentkb.ErrOverlappingMarkers == nil {
		t.Fatal("the marker errors must be set")
	}
	if len(incidentkb.RequiredSections) != 10 {
		t.Fatalf("RequiredSections = %d, want 10", len(incidentkb.RequiredSections))
	}
	if !incidentkb.ValidID("2026-11-19-sample") || incidentkb.ValidID("bad") {
		t.Errorf("ValidID mismatch")
	}
	if !incidentkb.IsSkipped("REGRESSION-COVERAGE-INDEX.md") || incidentkb.IsSkipped("2026-11-19-sample.md") {
		t.Errorf("IsSkipped mismatch")
	}
	for name, want := range map[string]bool{"2026-11-19-sample.md": true, "2026-11-20-session-log.md": false, "REGRESSION-COVERAGE-INDEX.md": false, "2026-11-19-sample.txt": false} {
		if incidentkb.IsRecordFile(name) != want {
			t.Errorf("IsRecordFile(%q) = %v, want %v", name, !want, want)
		}
	}
	dayBefore := dayShiftedFromCutoff(t, -1) + "-old.md"
	if !incidentkb.IsLegacy(dayBefore, []byte("# old\n")) || incidentkb.IsLegacy(incidentkb.LegacyCutoff+"-new.md", []byte("# new\n")) {
		t.Errorf("IsLegacy mismatch")
	}

	var (
		_ incidentkb.Action
		_ incidentkb.Filter
		_ incidentkb.Metric
		_ incidentkb.Baseline
		_ incidentkb.CheckResult
		_ incidentkb.Effectiveness
		_ incidentkb.Record
		_ incidentkb.ListEntry
		_ incidentkb.CheckReport
	)
	if recWithCommit := (incidentkb.Record{Commits: []string{"abc1234"}, Actions: []incidentkb.Action{{Commit: "abc1234"}}}); len(recWithCommit.Commits) != 1 || recWithCommit.Actions[0].Commit != "abc1234" {
		t.Fatal("commit fields must bind")
	}

	doc := sampleRecordDoc()
	rec, err := incidentkb.Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if rec.ID != "2026-11-19-sample" {
		t.Errorf("rec.ID = %q", rec.ID)
	}
	rendered, err := incidentkb.Render([]byte(doc))
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if again, err := incidentkb.RenderFor(rec.ID, []byte(doc)); err != nil || string(again) != string(rendered) {
		t.Errorf("RenderFor = %v", err)
	}
	if probs := incidentkb.CheckBytes(rec.ID, rendered); len(probs) != 0 {
		t.Errorf("CheckBytes = %v", probs)
	}

	root := t.TempDir()
	if err := os.MkdirAll(incidentkb.Dir(root), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(incidentkb.RecordPath(root, rec.ID), rendered, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(incidentkb.Dir(root), "2026-11-18-old.md"), []byte("# old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	probs, legacy, err := incidentkb.Check(root, rec.ID)
	if err != nil || legacy || len(probs) != 0 {
		t.Errorf("Check = (%v, %v, %v)", probs, legacy, err)
	}
	report, err := incidentkb.CheckAll(root)
	if err != nil || len(report.Records) != 1 || len(report.Legacy) != 1 {
		t.Errorf("CheckAll = %+v, %v", report, err)
	}
	resolver := incidentkb.Resolver{}
	if probs, _, err := incidentkb.CheckWith(root, rec.ID, resolver); err != nil || len(probs) != 0 {
		t.Errorf("CheckWith = (%v, %v)", probs, err)
	}
	if rep2, err := incidentkb.CheckAllWith(root, resolver); err != nil || len(rep2.Records) != 1 {
		t.Errorf("CheckAllWith = (%+v, %v)", rep2, err)
	}
	if probs := incidentkb.CheckV2(root, rec.ID, rendered, resolver); len(probs) == 0 {
		t.Errorf("CheckV2 accepted schema 1")
	}
	rows, err := incidentkb.List(root, "fixed", "SHIP_INTEGRATION_EJECTED")
	if err != nil || len(rows) != 1 || !strings.Contains(rows[0].ID, rec.ID) {
		t.Errorf("List = %+v, %v", rows, err)
	}
}

func TestAPICover_NamesTheRetrospectiveSymbols(t *testing.T) {
	t.Parallel()
	retro, err := incidentkb.ParseRetro([]byte(retroFixtureDoc))
	if err != nil {
		t.Fatalf("ParseRetro: %v", err)
	}
	var (
		window   incidentkb.RetroSpan    = retro.Window
		trigger  incidentkb.RetroTrigger = retro.Trigger
		counts   incidentkb.RetroCounts  = retro.Scope
		parsed   incidentkb.Retro        = retro
		scope    incidentkb.RetroScope   = incidentkb.RetroScope{Events: counts.Events}
		amending                         = incidentkb.RetroTransition{From: "analyzed", To: "scoped", Amendment: true}
		amendRow                         = incidentkb.KindAmendment
		cause    incidentkb.RetroCause   = incidentkb.RetroCause{ID: "C1", Status: incidentkb.CauseHypothesis, RuledOut: []incidentkb.RetroRuledOut{{Alt: "alt", Ev: "src-01"}}, Proof: incidentkb.RetroProof{Kind: incidentkb.ProofRedFirst, Runs: []incidentkb.RetroProofRun{{Tree: "abc1234", Cmd: "true", Exit: 1, OutSHA256: strings.Repeat("a", 64), Ev: "src-02"}}}}
		_        []incidentkb.RetroCause = retro.Causes
		_        incidentkb.RetroWindow
		_        incidentkb.RetroMapper
	)
	if window.From == "" || trigger.Kind != incidentkb.TriggerBrake || parsed.Wave != 194 || scope.Events != 11 || amendRow != "amendment" || !amending.Amendment ||
		cause.Status != incidentkb.CauseHypothesis || incidentkb.CauseInconclusive == "" || incidentkb.CauseConfirmed == "" || incidentkb.CauseRefuted == "" ||
		incidentkb.ProofControlledRerun == "" || len(cause.RuledOut) != 1 || len(cause.Proof.Runs) != 1 {
		t.Errorf("retrospective symbols do not bind: %+v %+v %+v", window, trigger, counts)
	}
	docWithCause := strings.Replace(retroFixtureDoc, "\n---\n", "\ncauses:\n  - id: C1\n    status: hypothesis\n    ruled_out: [{alt: \"x\", ev: src-01}]\n---\n", 1)
	if updated, err := incidentkb.UpdateRetroCauseProof([]byte(docWithCause), "C1", incidentkb.CauseConfirmed, cause.Proof); err != nil || !strings.Contains(string(updated), "status: confirmed") {
		t.Errorf("UpdateRetroCauseProof: %v", err)
	}
	if err := incidentkb.AppendRetroAmendment(t.TempDir(), amending, time.Now()); err != nil {
		t.Errorf("AppendRetroAmendment: %v", err)
	}
}

func TestAPICover_NamesTheRestartGateSymbols(t *testing.T) {
	t.Parallel()
	var reading incidentkb.RestartReading
	if reading.Holds() || len(reading.Failing()) != 3 || incidentkb.KindRestartOverride == "" || incidentkb.ErrRestartLine == nil {
		t.Fatalf("restart symbols do not bind: %+v", reading)
	}
	if _, err := incidentkb.OpenBrakeRetros(t.TempDir()); err != nil {
		t.Errorf("OpenBrakeRetros: %v", err)
	}
	if _, err := incidentkb.EvaluateRestartProof([]byte("---\nschema: incident-retro/1\n---\n"), incidentkb.Resolver{}); err != nil {
		t.Errorf("EvaluateRestartProof: %v", err)
	}
	if _, err := incidentkb.RecordRestart([]byte("---\nrestart: {}\n---\n"), reading, false); err != nil {
		t.Errorf("RecordRestart: %v", err)
	}
	if err := incidentkb.AppendRestartOverride(t.TempDir(), "r", time.Now()); err != nil {
		t.Errorf("AppendRestartOverride: %v", err)
	}
}
