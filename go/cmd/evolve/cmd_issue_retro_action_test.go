package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const (
	retroActionID    = "2026-11-29-wave-194-retrospective"
	retroActionGuard = "TestRetroActionFixtureGuard"
)

const retroActionDocTemplate = `---
schema: incident-retro/1
id: ` + retroActionID + `
title: wave 194 stopped on a shared verify-lock fault
wave: 194
window: {from: "2026-11-29T08:00:00Z", to: "2026-11-29T20:00:00Z"}
trigger: {kind: brake, step: A4, ev: src-01}
status: actions-filed
records: []
scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}
causes:
  - id: C1
    class: host-state-test
    claim: "the build floor reads the host cache"
    status: hypothesis
    deciding_step: "plan review"
    executing_step: "build floor"
    ruled_out: [{alt: "disk was full", ev: src-02}]
actions:
  - {id: A1, cause: C1, tier: %s, guard: %s, owner: lane, item: fixture-item, pr: 0, priority: P1, done: "the guard is green", expires: "", paired_with: "", state: open}
---

# wave 194 stopped on a shared verify-lock fault
`

func writeRetroActionRoot(t *testing.T, tier, guard string) string {
	t.Helper()
	root := t.TempDir()
	doc := strings.Replace(retroActionDocTemplate, "tier: %s, guard: %s", "tier: "+tier+", guard: "+guard, 1)
	files := map[string]string{
		filepath.Join("go", "internal", "sample", "sample_test.go"):               "package sample\n\nimport \"testing\"\n\nfunc " + retroActionGuard + "(t *testing.T) {}\n",
		filepath.Join(filepath.FromSlash(incidentkb.RelDir), retroActionID+".md"): doc,
	}
	for rel, body := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRunIssue_CheckRefusesARetroCauseWithOnlyAWeakAction(t *testing.T) {
	t.Parallel()
	root := writeRetroActionRoot(t, "administrative", `""`)
	out, code := runIssueArgs("check", "--project-root", root, retroActionID)
	if code != 1 || !strings.Contains(out, "FAIL "+retroActionID) || !strings.Contains(out, "weak-cause") {
		t.Fatalf("exit %d, want 1 with weak-cause\n%s", code, out)
	}
	out, code = runIssueArgs("check", "--project-root", root)
	if code != 1 || !strings.Contains(out, "weak-cause") {
		t.Fatalf("check of every record: exit %d, want 1 with weak-cause\n%s", code, out)
	}
}

func TestRunIssue_CheckResolvesTheGuardOfAnEngineerAction(t *testing.T) {
	t.Parallel()
	good := writeRetroActionRoot(t, "engineer", retroActionGuard)
	if out, code := runIssueArgs("check", "--project-root", good, retroActionID); code != 0 || !strings.Contains(out, "ok "+retroActionID) {
		t.Fatalf("guard that exists: exit %d, want ok\n%s", code, out)
	}
	missing := writeRetroActionRoot(t, "engineer", "TestRetroActionNobodyWrote")
	out, code := runIssueArgs("check", "--project-root", missing, retroActionID)
	if code != 1 || !strings.Contains(out, incidentkb.CodeUnknownTest+":") {
		t.Fatalf("guard no test defines: exit %d, want 1 with %s\n%s", code, incidentkb.CodeUnknownTest, out)
	}
}
