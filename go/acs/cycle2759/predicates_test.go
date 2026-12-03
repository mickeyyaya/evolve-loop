//go:build acs

package cycle2759

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	skillRel    = "skills/issue-record/SKILL.md"
	incidentPkg = "./internal/incidentkb"
)

var recordStatuses = []string{"open", "fixed", "verified", "reopened", "unverifiable"}

func statusSection(t *testing.T, skill string) string {
	t.Helper()
	lines := strings.Split(skill, "\n")
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") && strings.Contains(strings.ToLower(line), "status") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("RED: %s has no \"## ...status...\" section", skillRel)
	}
	end := len(lines)
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "## ") {
			end = i
			break
		}
	}
	return strings.Join(lines[start:end], "\n")
}

func statusRow(section, status string) string {
	for _, line := range strings.Split(section, "\n") {
		cell := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "|"))
		if strings.HasPrefix(line, "|") && (strings.HasPrefix(cell, "`"+status+"`") || strings.HasPrefix(cell, "**"+status+"**")) {
			return line
		}
	}
	return ""
}

func runNamedTest(t *testing.T, name string) {
	t.Helper()
	module := acsassert.GoModuleDir(t)
	out, errOut, code, _ := acsassert.SubprocessOutputIn(module, "go", "test", "-count=1", "-v", "-run", "^"+name+"$", incidentPkg)
	combined := out + errOut
	if code != 0 {
		t.Fatalf("RED: %s did not pass (exit %d):\n%s", name, code, acsassert.OutputTail(combined, 15))
	}
	if !strings.Contains(combined, "--- PASS: "+name) {
		t.Fatalf("RED: %s did not run:\n%s", name, acsassert.OutputTail(combined, 15))
	}
}

func TestC2759_001_SkillDefinesTheFiveStatusesAndLintsClean(t *testing.T) {
	root := acsassert.RepoRoot(t)
	path := filepath.Join(root, filepath.FromSlash(skillRel))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	section := statusSection(t, string(raw))
	for _, status := range recordStatuses {
		if statusRow(section, status) == "" {
			t.Errorf("RED: the status section of %s has no table row that defines %q", skillRel, status)
		}
	}
	words, err := stelint.LoadStandard(root)
	if err != nil {
		t.Fatal(err)
	}
	findings, err := stelint.LintFile(path, stelint.Options{Words: words})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if !f.IsSkipNotice() {
			t.Errorf("RED: ste-lint finding %s line %d: %s", f.Rule, f.Line, f.Message)
		}
	}
}

func TestC2759_002_SkillStatusRowsNameTheirRequirements(t *testing.T) {
	root := acsassert.RepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(skillRel)))
	if err != nil {
		t.Fatal(err)
	}
	section := statusSection(t, string(raw))
	fixed := statusRow(section, "fixed")
	if !strings.Contains(fixed, "PR") || !strings.Contains(strings.ToLower(fixed), "commit") {
		t.Errorf("RED: the fixed row must name the PR or commit it needs: %q", fixed)
	}
	verified := statusRow(section, "verified")
	if !strings.Contains(strings.ToLower(verified), "check") {
		t.Errorf("RED: the verified row must name the checks it needs: %q", verified)
	}
}

func TestC2759_003_AFixedRecordNeedsALandedChange(t *testing.T) {
	runNamedTest(t, "TestCheck_AFixedRecordNeedsALandedChange")
}

func TestC2759_004_AVerifiedRecordNeedsItsChecks(t *testing.T) {
	runNamedTest(t, "TestCheck_AVerifiedRecordNeedsItsChecks")
}

func TestC2759_005_EveryRealRecordStillPassesTheCheck(t *testing.T) {
	runNamedTest(t, "TestRealTree_EveryRecordPassesTheCheck")
}

func TestC2759_006_TheProductionCheckEntryRefusesAFixedRecordWithNoChange(t *testing.T) {
	const id = "2026-12-03-fixed-with-no-change"
	root := acsassert.SetupTempProject(t)
	dir := incidentkb.Dir(root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := "---\nschema: incident-record/1\nid: " + id + "\ntitle: fixed with no change\nlevel: record\nstatus: fixed\nselfheal: \"\"\nfingerprint: \"\"\nsignals: []\nprs: []\nitems: []\nactions: []\n" +
		"effectiveness:\n  metric: {code: \"\", filters: [], unit: \"\", since: \"\"}\n  baseline: {value: 0, units: 0}\n  target: 0\n  checks: 0\n  results: []\nverified_at: \"\"\n---\n\n# fixed with no change\n\n" +
		"## Summary\n\n<!-- GENERATED:status BEGIN -->\n<!-- GENERATED:status END -->\n\n## Trigger and level\n\n## Timeline\n\n## Key logs\n\n## Root cause and contributing factors\n\n## Analysis\n\n## Approaches taken\n\n## Actions\n\n" +
		"<!-- GENERATED:actions BEGIN -->\n<!-- GENERATED:actions END -->\n\n## Effectiveness\n\n<!-- GENERATED:effectiveness BEGIN -->\n<!-- GENERATED:effectiveness END -->\n\n## Lessons\n"
	rendered, err := incidentkb.RenderFor(id, []byte(record))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(incidentkb.RecordPath(root, id), rendered, 0o644); err != nil {
		t.Fatal(err)
	}
	problems, legacy, err := incidentkb.Check(root, id)
	if err != nil || legacy {
		t.Fatalf("Check: legacy=%v err=%v", legacy, err)
	}
	if len(problems) == 0 {
		t.Error("RED: Check accepted a fixed record with no PR and no commit")
	}
	report, err := incidentkb.CheckAll(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Problems[id]) == 0 {
		t.Error("RED: CheckAll accepted a fixed record with no PR and no commit")
	}
}
