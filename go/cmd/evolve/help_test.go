package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/clilint"
)

func usageListsVerb(verb string) bool {
	return strings.Contains(usage, "\n  "+verb+" ")
}

func TestRenderHelp_EachVerbSitsInOneKnownGroupWithAShortSummary(t *testing.T) {
	t.Parallel()
	known := map[string]bool{}
	for _, g := range helpGroups {
		known[g.key] = true
	}
	for _, c := range commands {
		if !known[c.Group] {
			t.Errorf("verb %q has the group %q, which helpGroups does not hold", c.Name, c.Group)
		}
		if n := utf8.RuneCountInString(c.Summary); n == 0 || n > 80 {
			t.Errorf("verb %q has a summary of %d characters, want 1 to 80", c.Name, n)
		}
		want := 1
		if c.Successor != "" {
			want = 0
		}
		if got := strings.Count(usage, "\n  "+c.Name+" "); got != want {
			t.Errorf("verb %q is listed %d times, want %d", c.Name, got, want)
		}
		for _, a := range c.Aliases {
			if strings.Contains(usage, "\n  "+a+" ") {
				t.Errorf("alias %q is listed as a verb", a)
			}
		}
	}
}

func TestRenderHelp_GroupsKeepTheirOrderAndAnEmptyGroupIsLeftOut(t *testing.T) {
	t.Parallel()
	cmds := []subcommand{
		{Name: "bb", Summary: "second", Group: helpGroups[1].key},
		{Name: "a", Summary: "first", Group: helpGroups[0].key},
	}
	got := renderHelp(cmds)
	first, second := strings.Index(got, helpGroups[0].title+":\n  a   first\n"), strings.Index(got, helpGroups[1].title+":\n  bb  second\n")
	if first < 0 || second < first {
		t.Fatalf("groups out of order or columns off:\n%s", got)
	}
	if strings.Contains(got, helpGroups[2].title) {
		t.Errorf("a group without a verb must not print:\n%s", got)
	}
}

func TestRenderHelp_AVerbInNoKnownGroupStaysOutOfTheHelp(t *testing.T) {
	t.Parallel()
	got := renderHelp([]subcommand{{Name: "ghost", Summary: "s", Group: "nowhere"}})
	if strings.Contains(got, "ghost") {
		t.Errorf("a verb in no known group must stay out of the help, so the lint can flag it:\n%s", got)
	}
}

func TestCLILint_RunsThroughTheCLIGroupAndPassesOnTheTrackedTree(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..", "..")
	var stdout, stderr bytes.Buffer
	if rc := runCLICommand([]string{"lint", "--json", "--project-root", root}, nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("cli lint on the tracked tree exited %d: %s\n%s", rc, stderr.String(), stdout.String())
	}
	var report clilint.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil || len(report.Findings) == 0 {
		t.Fatalf("report = %+v, %v, want the baselined findings", report, err)
	}
	for _, f := range report.Findings {
		if !f.Baselined {
			t.Errorf("finding %+v is new on the tracked tree", f)
		}
	}
}

func TestCLILint_UsageAndIOFaultsExitWithTheirCodes(t *testing.T) {
	t.Parallel()
	empty := t.TempDir()
	cases := []struct {
		name string
		args []string
		rc   int
	}{
		{"a stray operand", []string{"extra"}, cliExitUsage},
		{"an unknown flag", []string{"--nope"}, cliExitUsage},
		{"no reference in the root", []string{"--project-root", empty}, cliLintExitIO},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if rc := cliLintVerb(c.args, &stdout, &stderr); rc != c.rc {
			t.Errorf("%s: exit %d, want %d (%s)", c.name, rc, c.rc, stderr.String())
		}
	}
}

func TestCLILint_TextReportMarksNewAndBaselinedFindings(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reference := "| [`loop`](#loop) | x |\n#### `loop`\n"
	if err := os.MkdirAll(filepath.Join(root, "docs", "reference"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, clilint.ReferenceRel), []byte(reference), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if rc := cliLintVerb([]string{"--project-root", root}, &stdout, &stderr); rc != 1 {
		t.Fatalf("exit %d, want 1 with an empty baseline", rc)
	}
	if !strings.Contains(stdout.String(), "NEW CD-04 changelog-gen") || !strings.Contains(stdout.String(), " new\n") {
		t.Errorf("text report:\n%s", stdout.String())
	}
}

func TestCLIGroup_BareCLINamesBothVerbsAndExitsWithUsage(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if rc := runCLICommand(nil, nil, &stdout, &stderr); rc != cliExitUsage {
		t.Fatalf("exit %d, want %d", rc, cliExitUsage)
	}
	for _, verb := range []string{"update", "lint"} {
		if !strings.Contains(stderr.String(), verb) {
			t.Errorf("usage does not name %q: %s", verb, stderr.String())
		}
	}
}
