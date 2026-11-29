package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/clilint"
)

func runCLILint(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := cliLintVerb(args, &out, &errb)
	return code, out.String(), errb.String()
}

func lintRoot(t *testing.T, reference string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.Dir(clilint.ReferenceRel))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, clilint.ReferenceRel), []byte(reference), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCLILintVerb_HelpFlagPrintsUsageAndFlagsAndExitsZero(t *testing.T) {
	t.Parallel()
	code, out, _ := runCLILint("-h")
	if code != 0 || !strings.Contains(out, cliLintUsage) || !strings.Contains(out, "-project-root") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCLILintVerb_UnknownFlagAndStrayArgumentAreUsageErrors(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--bogus"}, {"stray"}} {
		code, _, errOut := runCLILint(args...)
		if code != cliExitUsage || !strings.Contains(errOut, cliLintUsage) {
			t.Fatalf("args=%v code=%d err=%q", args, code, errOut)
		}
	}
}

func TestCLILintVerb_MissingReferenceExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	code, _, errOut := runCLILint("--project-root", t.TempDir())
	if code != cliLintExitIO || !strings.Contains(errOut, "read the command reference") {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestCLILintVerb_UnreadableBaselineExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	root := lintRoot(t, "")
	baselinePath := filepath.Join(root, clilint.BaselineRel)
	if err := os.MkdirAll(filepath.Dir(baselinePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(baselinePath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCLILint("--project-root", root)
	if code != cliLintExitIO || errOut == "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestCLILintVerb_EmptyReferenceFailsWithNewFindings(t *testing.T) {
	t.Parallel()
	code, out, _ := runCLILint("--project-root", lintRoot(t, ""))
	if code != 1 || !strings.Contains(out, "NEW ") || !strings.Contains(out, "new\n") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestCLILintVerb_TrackedTreePassesAndJSONIsDecodable(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..")
	code, out, errOut := runCLILint("--json", "--project-root", root)
	if code != 0 {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
	var report clilint.Report
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if report.Failed() {
		t.Fatalf("report failed: %+v", report)
	}
}

func TestPrintCLILintReport_TextMarksBaselinedAndNewFindings(t *testing.T) {
	t.Parallel()
	report := clilint.Report{Findings: []clilint.Finding{
		{Rule: "r1", Verb: "a", Message: "m1", Fix: "f1", Baselined: true},
		{Rule: "r2", Verb: "b", Message: "m2", Fix: "f2"},
	}}
	var out bytes.Buffer
	printCLILintReport(report, false, &out)
	want := "baselined r1 a: m1 (fix: f1)\nNEW r2 b: m2 (fix: f2)\nevolve cli lint: 2 findings, 1 new\n"
	if out.String() != want {
		t.Fatalf("got %q want %q", out.String(), want)
	}
}
