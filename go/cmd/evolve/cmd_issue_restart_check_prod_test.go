package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func TestReadWaveCheckinReport_ReadsTheStepsOfARealCheckin(t *testing.T) {
	root := gittest.Fixture(t).Dir
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}

	report, err := readWaveCheckinReport(root, io.Discard)

	if err != nil || len(report.Steps) == 0 {
		t.Fatalf("a real check-in must return its steps: %v %+v", err, report)
	}
}

func TestReadWaveCheckinReport_AFailedCheckinIsAnError(t *testing.T) {
	if _, err := readWaveCheckinReport(filepath.Join(t.TempDir(), "absent"), io.Discard); err == nil {
		t.Fatal("a check-in that cannot run must be an error")
	}
}

func TestRestartCheck_TheProductionCheckinIsWired(t *testing.T) {
	if issueRestartCheckin == nil {
		t.Fatal("issueRestartCheckin must be set at start")
	}
	var _ func(string, io.Writer) (wavehealth.Report, error) = issueRestartCheckin
}

func TestRestartCheck_ATriggerStepMissingFromTheCheckinFailsClosed(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, wavehealth.Report{Steps: []wavehealth.Step{{ID: "Z9", Result: wavehealth.ResultOK}}})

	out, code := runRestartCheck(root, "--record", restartRecordID)

	if code != restartRefusedExit {
		t.Fatalf("a trigger step absent from the check-in must refuse, exit %d\n%s", code, out)
	}
}

func TestRestartCheck_AMalformedRecordOrUsageIsRefused(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))
	for name, args := range map[string][]string{
		"bad id":        {"--record", "not-an-id"},
		"extra operand": {"stray"},
		"bad flag":      {"--nope"},
	} {
		if out, code := runRestartCheck(root, args...); code == 0 {
			t.Errorf("%s: want a non-zero exit, got 0\n%s", name, out)
		}
	}
	path := filepath.Join(root, "docs", "incidents", restartRecordID+".md")
	if err := os.WriteFile(path, []byte("---\nschema: incident-retro/1\nwave: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := runRestartCheck(root, "--record", restartRecordID); code != restartRefusedExit {
		t.Errorf("an unparsable record must refuse, exit %d\n%s", code, out)
	}
	if out, code := runRestartCheck(root); code != restartRefusedExit {
		t.Errorf("an unparsable retrospective in the sweep must fail, exit %d\n%s", code, out)
	}
}

func TestRestartCheck_ACheckinThatFailsToRunKeepsTheBrake(t *testing.T) {
	root := provenRestartFixture().install(t)
	was := issueRestartCheckin
	issueRestartCheckin = func(string, io.Writer) (wavehealth.Report, error) { return wavehealth.Report{}, io.ErrUnexpectedEOF }
	t.Cleanup(func() { issueRestartCheckin = was })

	if out, code := runRestartCheck(root); code != restartRefusedExit {
		t.Fatalf("an unreadable check-in must refuse the sweep, exit %d\n%s", code, out)
	}
}

func TestRestartCheck_ARecordTheGateCannotRewriteIsRefused(t *testing.T) {
	root := provenRestartFixture().install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))
	path := filepath.Join(root, "docs", "incidents", restartRecordID+".md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	noLine := regexp.MustCompile(`(?m)^restart: .*\n`).ReplaceAll(raw, nil)
	if err := os.WriteFile(path, noLine, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := runRestartCheck(root, "--record", restartRecordID); code != restartRefusedExit {
		t.Errorf("a record with no restart line must refuse, exit %d\n%s", code, out)
	}
	badEffect := strings.Replace(string(raw), "checks: 3", "checks: many", 1)
	if err := os.WriteFile(path, []byte(badEffect), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := runRestartCheck(root, "--record", restartRecordID); code != restartRefusedExit {
		t.Errorf("a record with an unreadable effectiveness block must refuse, exit %d\n%s", code, out)
	}
}

func TestRestartCheck_AnOverrideThatCannotBeRecordedIsRefused(t *testing.T) {
	f := provenRestartFixture()
	f.causeProven = false
	root := f.install(t)
	newCheckinReads(t, checkinReading(wavehealth.ResultOK, wavehealth.ResultOK))
	if err := os.MkdirAll(filepath.Join(root, "knowledge-base"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "knowledge-base", "incidents"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if out, code := runRestartCheck(root, "--record", restartRecordID, "--override", restartOverrideWhy); code != restartRefusedExit {
		t.Fatalf("an override whose row cannot be written must refuse, exit %d\n%s", code, out)
	}
}

func TestRestartCheck_ARetrospectiveThatNoBrakeTriggeredNeedsNoCheckin(t *testing.T) {
	root := provenRestartFixture().install(t)
	path := filepath.Join(root, "docs", "incidents", restartRecordID+".md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "trigger: {kind: brake", "trigger: {kind: repeat", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	was := issueRestartCheckin
	issueRestartCheckin = func(string, io.Writer) (wavehealth.Report, error) {
		t.Error("a retrospective that no brake triggered must not read the check-in")
		return wavehealth.Report{}, nil
	}
	t.Cleanup(func() { issueRestartCheckin = was })

	if out, code := runRestartCheck(root, "--record", restartRecordID); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got, want := restartLine(t, root), sprintRestart("true", "true", "true"); got != want {
		t.Fatalf("restart line = %q, want %q", got, want)
	}
}
