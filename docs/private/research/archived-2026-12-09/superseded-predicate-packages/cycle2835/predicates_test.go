//go:build acs

package cycle2835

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
	args    []string
}

var renamedVerbs = []renamePair{
	{oldName: "loop-stop", newPath: []string{"loop", "stop"}, args: []string{"--release"}},
	{oldName: "context-fill", newPath: []string{"context", "fill"}, args: []string{"correlate"}},
}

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
		dir, err := os.MkdirTemp("", "evolve-acs-2835-")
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

func oldCall(p renamePair, root string) []string {
	return append(append([]string{p.oldName}, p.args...), "--project-root", root)
}

func newCall(p renamePair, root string) []string {
	return append(append(append([]string{}, p.newPath...), p.args...), "--project-root", root)
}

func deprecationLine(p renamePair) string {
	return `evolve: "` + p.oldName + `" is deprecated and goes in the next release. Use "evolve ` + strings.Join(p.newPath, " ") + `".`
}

func topLevelRows(help string) []string {
	var rows []string
	for _, line := range strings.Split(help, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") {
			fields := strings.Fields(line)
			if len(fields) > 0 {
				rows = append(rows, fields[0])
			}
		}
	}
	return rows
}

func TestC2835_001_OldNameCallPrintsOneDeprecationLineOnStderr(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, oldCall(p, acsassert.SetupTempProject(t))...)
		want := deprecationLine(p)
		if n := strings.Count(got.stderr, want); n != 1 {
			t.Errorf("evolve %s: stderr holds the line %q %d times, want exactly 1\nstderr:\n%s", p.oldName, want, n, got.stderr)
		}
		if strings.Contains(got.stdout, "deprecated") {
			t.Errorf("evolve %s: the notice leaked to stdout:\n%s", p.oldName, got.stdout)
		}
	}
}

func TestC2835_002_OldNameBehavesAsTheNewVerbOnStdoutAndExitCode(t *testing.T) {
	for _, p := range renamedVerbs {
		root := acsassert.SetupTempProject(t)
		oldRun := evolve(t, oldCall(p, root)...)
		newRun := evolve(t, newCall(p, root)...)
		if newRun.code == 10 || strings.Contains(newRun.stderr, "unknown command") {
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

func TestC2835_003_NewPathPrintsNoDeprecationNoticeAndRuns(t *testing.T) {
	for _, p := range renamedVerbs {
		got := evolve(t, newCall(p, acsassert.SetupTempProject(t))...)
		if got.code == 10 || strings.Contains(got.stderr, "unknown command") {
			t.Errorf("evolve %s fails as an unknown verb (exit %d)", strings.Join(p.newPath, " "), got.code)
		}
		if strings.Contains(got.stderr, "deprecated") {
			t.Errorf("evolve %s prints a deprecation notice:\n%s", strings.Join(p.newPath, " "), got.stderr)
		}
	}
}

func TestC2835_004_NoticeAppearsEvenWhenTheOldNameFails(t *testing.T) {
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

func TestC2835_005_NewVerbWritesTheBrakeThatTheOldNameReleases(t *testing.T) {
	root := acsassert.SetupTempProject(t)
	brake := filepath.Join(root, ".evolve", "loop-stop")
	set := evolve(t, "loop", "stop", "--project-root", root)
	if set.code != 0 {
		t.Fatalf("evolve loop stop exits %d\nstderr:\n%s", set.code, set.stderr)
	}
	if !acsassert.PathExists(brake) {
		t.Fatalf("evolve loop stop wrote no brake file at %s", brake)
	}
	released := evolve(t, "loop-stop", "--release", "--project-root", root)
	if released.code != 0 {
		t.Errorf("evolve loop-stop --release exits %d\nstderr:\n%s", released.code, released.stderr)
	}
	if acsassert.PathExists(brake) {
		t.Errorf("the old name did not release the brake that the new verb wrote")
	}
	if !strings.Contains(released.stderr, deprecationLine(renamedVerbs[0])) {
		t.Errorf("the old-name release printed no deprecation line\nstderr:\n%s", released.stderr)
	}
}

func TestC2835_006_OldNamesAreHiddenFromTheVerbListAndTheGroupStaysListed(t *testing.T) {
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

func TestC2835_007_HelpOfTheNewVerbNamesTheOldAlias(t *testing.T) {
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

func TestC2835_008_UnrenamedVerbsAndUnknownNamesAreUnchanged(t *testing.T) {
	version := evolve(t, "version")
	if version.code != 0 || strings.Contains(version.stderr, "deprecated") {
		t.Errorf("evolve version exits %d with stderr:\n%s", version.code, version.stderr)
	}
	for _, name := range []string{"loop-stopp", "context-fil", "loop-stop-now"} {
		got := evolve(t, name)
		if got.code != 2 || !strings.Contains(got.stderr, "unknown command") {
			t.Errorf("evolve %s must fail as an unknown command (exit 2), got exit %d\nstderr:\n%s", name, got.code, got.stderr)
		}
		if strings.Contains(got.stderr, "deprecated") {
			t.Errorf("evolve %s matched an alias by prefix:\n%s", name, got.stderr)
		}
	}
}

// acs-predicate: config-check
func TestC2835_009_ChangelogNamesEachHiddenAliasWithItsNewPath(t *testing.T) {
	root := acsassert.RepoRoot(t)
	changelog := filepath.Join(root, "CHANGELOG.md")
	for _, p := range renamedVerbs {
		if !acsassert.LineContainsAll(changelog, "`"+p.oldName+"`", "`evolve "+strings.Join(p.newPath, " ")+"`") &&
			!acsassert.LineContainsAll(changelog, "`"+p.oldName+"`", "`"+strings.Join(p.newPath, " ")+"`") {
			t.Errorf("CHANGELOG.md has no line that names the alias `%s` and the path `%s`", p.oldName, strings.Join(p.newPath, " "))
		}
	}
}

// acs-predicate: config-check
func TestC2835_010_CommandReferenceDocumentsTheNewPaths(t *testing.T) {
	root := acsassert.RepoRoot(t)
	reference := filepath.Join(root, "docs", "reference", "evolve-commands.md")
	for _, p := range renamedVerbs {
		path := strings.Join(p.newPath, " ")
		if !acsassert.LineContainsAll(reference, "evolve "+path) {
			t.Errorf("docs/reference/evolve-commands.md has no usage line for `evolve %s`", path)
		}
	}
}

func TestC2835_011_CLILintPassesAndDropsTheRenamedVerbsFromItsFindings(t *testing.T) {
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

func TestC2835_012_LintPackageTestsPass(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/cli/clilint",
		Pattern: "^TestLint_",
		Names:   []string{"TestLint_ACleanInputHasNoFinding"},
	})
}
