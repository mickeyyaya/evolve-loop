//go:build acs

package cycle2872

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

type renamePair struct {
	oldName string
	newPath []string
	args    func(t *testing.T, root string) []string
}

func rootArgs(args ...string) func(*testing.T, string) []string {
	return func(_ *testing.T, root string) []string {
		return append(append([]string{}, args...), "--project-root", root)
	}
}

func cycleHealthArgs(t *testing.T, root string) []string {
	t.Helper()
	workspace := filepath.Join(root, ".evolve", "runs", "cycle-5")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	return []string{"5", workspace}
}

var renamedVerbs = []renamePair{
	{oldName: "loop-stop", newPath: []string{"loop", "stop"}, args: rootArgs("--release")},
	{oldName: "context-fill", newPath: []string{"context", "fill"}, args: rootArgs("correlate")},
	{oldName: "cycle-health", newPath: []string{"cycle", "health"}, args: cycleHealthArgs},
}

var thisBatch = renamedVerbs[2]

var (
	buildOnce sync.Once
	builtPath string
	buildErr  string
)

type run struct {
	stdout, stderr string
	code           int
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-acs-2872-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		out := filepath.Join(dir, "evolve")
		_, stderr, code, runErr := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", out, "./cmd/evolve")
		if runErr != nil || code != 0 {
			buildErr = "go build ./cmd/evolve: " + stderr
			return
		}
		builtPath = out
	})
	if buildErr != "" {
		t.Fatalf("cannot build the evolve binary: %s", buildErr)
	}
	return builtPath
}

func evolve(t *testing.T, args ...string) run {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), args...)
	if err != nil && code < 0 {
		t.Fatalf("evolve %v did not run: %v", args, err)
	}
	return run{stdout: stdout, stderr: stderr, code: code}
}

func oldCall(t *testing.T, p renamePair, root string) []string {
	t.Helper()
	return append([]string{p.oldName}, p.args(t, root)...)
}

func newCall(t *testing.T, p renamePair, root string) []string {
	t.Helper()
	return append(append([]string{}, p.newPath...), p.args(t, root)...)
}

func deprecationLine(p renamePair) string {
	return `evolve: "` + p.oldName + `" is deprecated and goes in the next release. Use "evolve ` + strings.Join(p.newPath, " ") + `".`
}

func topLevelRows(help string) []string {
	var rows []string
	for _, line := range strings.Split(help, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			if fields := strings.Fields(line); len(fields) > 0 {
				rows = append(rows, fields[0])
			}
		}
	}
	return rows
}

func TestC2872_001_OldNameCallPrintsOneDeprecationLineOnStderr(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, oldCall(t, p, acsassert.SetupTempProject(t))...)
		want := deprecationLine(p)
		if n := strings.Count(got.stderr, want); n != 1 {
			t.Errorf("evolve %s: stderr holds the line %q %d times, want exactly 1\nstderr:\n%s", p.oldName, want, n, got.stderr)
		}
		if strings.Contains(got.stdout, "deprecated") {
			t.Errorf("evolve %s: the notice leaked to stdout:\n%s", p.oldName, got.stdout)
		}
	}
}

func TestC2872_002_OldNameBehavesAsTheNewVerbOnStdoutAndExitCode(t *testing.T) {
	for _, p := range renamedVerbs {
		root := acsassert.SetupTempProject(t)
		oldRun := evolve(t, oldCall(t, p, root)...)
		newRun := evolve(t, newCall(t, p, root)...)
		if newRun.code == 10 || strings.Contains(newRun.stderr, "unknown subcommand") || strings.Contains(newRun.stderr, "unknown command") {
			t.Errorf("evolve %s is not a verb yet (exit %d)\nstderr:\n%s", strings.Join(p.newPath, " "), newRun.code, newRun.stderr)
		}
		if oldRun.code != newRun.code {
			t.Errorf("%s exits %d, %s exits %d: the old name must behave as the new verb", p.oldName, oldRun.code, strings.Join(p.newPath, " "), newRun.code)
		}
		if oldRun.stdout != newRun.stdout {
			t.Errorf("%s and %s print different stdout\nold:\n%s\nnew:\n%s", p.oldName, strings.Join(p.newPath, " "), oldRun.stdout, newRun.stdout)
		}
	}
}

func TestC2872_003_NewPathPrintsNoDeprecationNoticeAndRuns(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, newCall(t, p, acsassert.SetupTempProject(t))...)
		if got.code == 10 || strings.Contains(got.stderr, "unknown subcommand") || strings.Contains(got.stderr, "unknown command") {
			t.Errorf("evolve %s fails as an unknown verb (exit %d)\nstderr:\n%s", strings.Join(p.newPath, " "), got.code, got.stderr)
		}
		if strings.Contains(got.stderr, "deprecated") {
			t.Errorf("evolve %s prints a deprecation notice:\n%s", strings.Join(p.newPath, " "), got.stderr)
		}
	}
}

func TestC2872_004_NoticeAppearsEvenWhenTheOldNameFails(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, p.oldName, "--no-such-flag", "--project-root", acsassert.SetupTempProject(t))
		want := deprecationLine(p)
		if got.code == 0 {
			t.Errorf("evolve %s --no-such-flag exits 0", p.oldName)
		}
		if strings.Count(got.stderr, want) != 1 {
			t.Errorf("evolve %s failed without its one deprecation line %q\nstderr:\n%s", p.oldName, want, got.stderr)
		}
	}
}

func TestC2872_005_ANewVerbFailureKeepsItsExitCodeAndPrintsNoNotice(t *testing.T) {
	got := evolve(t, append(append([]string{}, thisBatch.newPath...), "--no-such-flag")...)
	if got.code == 0 || got.code == 2 {
		t.Errorf("evolve %s --no-such-flag exits %d, want the usage exit of the verb", strings.Join(thisBatch.newPath, " "), got.code)
	}
	if strings.Contains(got.stderr, "deprecated") || strings.Contains(got.stderr, "unknown") {
		t.Errorf("a bad flag on the new path reads as a deprecated or unknown verb:\n%s", got.stderr)
	}
}

func TestC2872_006_OldNamesAreHiddenFromTheVerbListAndTheGroupStaysListed(t *testing.T) {
	rows := topLevelRows(evolve(t, "--help").stdout)
	if len(rows) == 0 {
		t.Fatalf("evolve --help lists no verb rows")
	}
	listed := map[string]bool{}
	for _, row := range rows {
		listed[row] = true
	}
	for _, p := range renamedVerbs {
		if listed[p.oldName] {
			t.Errorf("evolve --help still lists the old name %q", p.oldName)
		}
		if !listed[p.newPath[0]] {
			t.Errorf("evolve --help does not list the group %q", p.newPath[0])
		}
	}
}

func TestC2872_007_HelpOfTheNewVerbNamesTheOldAlias(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, append(append([]string{}, p.newPath...), "--help")...)
		if got.code != 0 {
			t.Errorf("evolve %s --help exits %d\nstderr:\n%s", strings.Join(p.newPath, " "), got.code, got.stderr)
		}
		if !strings.Contains(got.stdout, p.oldName) {
			t.Errorf("evolve %s --help does not name the old alias %q\nstdout:\n%s", strings.Join(p.newPath, " "), p.oldName, got.stdout)
		}
	}
}

func TestC2872_008_UnrenamedVerbsAndUnknownNamesAreUnchanged(t *testing.T) {
	version := evolve(t, "version")
	if version.code != 0 || strings.Contains(version.stderr, "deprecated") {
		t.Errorf("evolve version exits %d with stderr:\n%s", version.code, version.stderr)
	}
	for _, name := range []string{"cycle-healthz", "cycle-heal", "cycle-health-now"} {
		got := evolve(t, name)
		if got.code != 2 || !strings.Contains(got.stderr, "unknown command") {
			t.Errorf("evolve %s must fail as an unknown command (exit 2), got exit %d\nstderr:\n%s", name, got.code, got.stderr)
		}
		if strings.Contains(got.stderr, "deprecated") {
			t.Errorf("evolve %s matched an alias by prefix:\n%s", name, got.stderr)
		}
	}
	for _, sub := range []string{"healthz", "heal"} {
		got := evolve(t, "cycle", sub)
		if got.code == 0 || strings.Contains(got.stderr, "deprecated") {
			t.Errorf("evolve cycle %s must fail with no notice, got exit %d\nstderr:\n%s", sub, got.code, got.stderr)
		}
	}
}

func TestC2872_009_ExistingCycleSubverbsStillRoute(t *testing.T) {
	got := evolve(t, "cycle")
	if got.code != 10 || !strings.Contains(got.stderr, "missing subcommand") {
		t.Errorf("bare evolve cycle must keep its usage exit 10 and its missing-subcommand text, got exit %d\nstderr:\n%s", got.code, got.stderr)
	}
	help := evolve(t, "cycle", "--help")
	if help.code != 0 {
		t.Errorf("evolve cycle --help exits %d\nstderr:\n%s", help.code, help.stderr)
	}
}

// acs-predicate: config-check
func TestC2872_010_ChangelogNamesEachHiddenAliasWithItsNewPath(t *testing.T) {
	changelog := filepath.Join(acsassert.RepoRoot(t), "CHANGELOG.md")
	for _, p := range renamedVerbs {
		path := strings.Join(p.newPath, " ")
		if !acsassert.LineContainsAll(changelog, "`"+p.oldName+"`", "`evolve "+path+"`") {
			t.Errorf("CHANGELOG.md has no line that names the alias `%s` and the path `evolve %s`", p.oldName, path)
		}
	}
}

// acs-predicate: config-check
func TestC2872_011_CommandReferenceDocumentsTheNewPathsAndDropsTheProposal(t *testing.T) {
	reference := filepath.Join(acsassert.RepoRoot(t), "docs", "reference", "evolve-commands.md")
	for _, p := range renamedVerbs {
		path := strings.Join(p.newPath, " ")
		if !acsassert.LineContainsAll(reference, "evolve "+path) {
			t.Errorf("docs/reference/evolve-commands.md has no usage line for `evolve %s`", path)
		}
	}
	if acsassert.LineContainsAll(reference, "proposed `cycle health`", "not built") {
		t.Errorf("docs/reference/evolve-commands.md still calls `cycle health` proposed and not built")
	}
}

func TestC2872_012_CLILintPassesAndDropsTheRenamedVerbsFromItsFindings(t *testing.T) {
	root := acsassert.RepoRoot(t)
	got := evolve(t, "cli", "lint", "--json", "--project-root", root)
	if got.code != 0 {
		t.Fatalf("evolve cli lint exits %d\nstdout:\n%s\nstderr:\n%s", got.code, got.stdout, got.stderr)
	}
	var report struct {
		Findings []struct {
			Rule      string `json:"rule"`
			Verb      string `json:"verb"`
			Baselined bool   `json:"baselined"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("evolve cli lint --json prints no JSON: %v\n%s", err, got.stdout)
	}
	for _, f := range report.Findings {
		if !f.Baselined {
			t.Errorf("a new lint finding: %s on %q", f.Rule, f.Verb)
		}
		for _, p := range renamedVerbs {
			if f.Verb == p.oldName {
				t.Errorf("the lint still reports %s on the renamed verb %q", f.Rule, f.Verb)
			}
		}
	}
}

func TestC2872_013_TheLintBaselineHoldsNoRenamedVerb(t *testing.T) {
	body, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), "go", ".cli-lint-baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	var baseline struct {
		Entries []struct {
			Rule string `json:"rule"`
			Verb string `json:"verb"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(body, &baseline); err != nil {
		t.Fatal(err)
	}
	for _, e := range baseline.Entries {
		for _, p := range renamedVerbs {
			if e.Verb == p.oldName {
				t.Errorf("the baseline still lists %s on the renamed verb %q", e.Rule, e.Verb)
			}
		}
	}
}

func TestC2872_014_TheLintPackageTestsPass(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/cli/clilint",
		Pattern: "^TestLint_",
		Names:   []string{"TestLint_ACleanInputHasNoFinding"},
	})
}
