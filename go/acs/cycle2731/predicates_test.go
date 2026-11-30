//go:build acs

// Package cycle2731 encodes the acceptance of the cmd-evolve-tests-never-reap-host-tmux-sockets inbox item: the socket reaper that the cmd/evolve test binary installs never reaches a folder outside a test folder, and a guard test refuses a test file that names the production reapers.
package cycle2731

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	reaperTest        = "TestTestBinarySocketReaper_SparesADeadOwnerSocketInAHostFolder"
	guardTest         = "TestNoTestFileNamesTheHostTmuxReapers"
	guardFixtureTest  = "TestNoTestFileNamesTheHostTmuxReapers_FlagsAFixtureTreeAndSparesOnlyTheNamedFrozenFiles"
	refusalTest       = "TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing"
	deadOwnerBridgeID = 999999999
	scoutSlugEval     = ".evolve/evals/cmd-evolve-test-reaper-host-safe.md"
)

func runInCmdEvolve(t *testing.T, names ...string) (string, int) {
	t.Helper()
	return runInPackage(t, "cmd/evolve", names...)
}

func runInPackage(t *testing.T, pkgDir string, names ...string) (string, int) {
	t.Helper()
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-v", "-run", pattern, "./"+pkgDir)
	if err != nil && code < 0 {
		t.Fatalf("go test could not run: %v", err)
	}
	return stdout + stderr, code
}

func guardHomes(t *testing.T) []string {
	t.Helper()
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	var homes []string
	err := filepath.WalkDir(goDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if name := d.Name(); name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == guardTest {
				rel, err := filepath.Rel(goDir, path)
				if err != nil {
					return err
				}
				homes = append(homes, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(homes)
	return homes
}

func soleGuardFile(t *testing.T) string {
	t.Helper()
	homes := guardHomes(t)
	if len(homes) != 1 {
		t.Fatalf("RED: %s must have one home, found %d: %v", guardTest, len(homes), homes)
	}
	return homes[0]
}

func requirePassed(t *testing.T, out string, code int, names ...string) {
	t.Helper()
	if strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]") {
		t.Errorf("the run failed to build, not for the behavior under test\n%s", acsassert.OutputTail(out, 40))
	}
	if code != 0 {
		t.Errorf("RED: go test exit %d\n%s", code, acsassert.OutputTail(out, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass; a missing test is not a green one\n%s", name, acsassert.OutputTail(out, 40))
		}
	}
}

func TestC2731_001_TheTestBinaryReaperKillsNothingInAHostFolder(t *testing.T) {
	out, code := runInCmdEvolve(t, reaperTest)
	requirePassed(t, out, code, reaperTest)
}

func TestC2731_002_TheGuardFailsOnAFixtureOffenderAndPassesOnTheTree(t *testing.T) {
	home := filepath.Dir(soleGuardFile(t))
	out, code := runInPackage(t, home, guardTest, guardFixtureTest)
	requirePassed(t, out, code, guardTest, guardFixtureTest)
}

func TestC2731_003_TheFleetLaneRefusalTestPassesWithADeadOwnerSocketInAHostFolder(t *testing.T) {
	host, err := os.MkdirTemp("/tmp", "c2731host")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(host) })
	socketDir := filepath.Join(host, fmt.Sprintf("tmux-%d", os.Getuid()))
	if err := os.MkdirAll(socketDir, 0o700); err != nil {
		t.Fatal(err)
	}
	deadOwnerSocket := filepath.Join(socketDir, fmt.Sprintf("evolve-bridge-p%d", deadOwnerBridgeID))
	if err := os.WriteFile(deadOwnerSocket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMUX_TMPDIR", host)

	out, code := runInCmdEvolve(t, refusalTest)

	requirePassed(t, out, code, refusalTest)
	if !acsassert.PathExists(deadOwnerSocket) {
		t.Errorf("the dead-owner socket %s in the host folder was reaped by the cmd/evolve test run", deadOwnerSocket)
	}
}

func TestC2731_004_TheLessonRunsAsAGuardAndTestsInTheUntaggedSuite(t *testing.T) {
	guardFile := soleGuardFile(t)
	out, code := runInCmdEvolve(t, reaperTest, refusalTest)
	requirePassed(t, out, code, reaperTest, refusalTest)
	guardOut, guardCode := runInPackage(t, filepath.Dir(guardFile), guardTest, guardFixtureTest)
	requirePassed(t, guardOut, guardCode, guardTest, guardFixtureTest)
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	for _, file := range []string{"cmd/evolve/gc_reapers_host_folder_test.go", guardFile} {
		head, err := os.ReadFile(filepath.Join(goDir, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(head), "//go:build") {
			t.Errorf("%s carries a build constraint, so the default go test suite never runs the guard", file)
		}
	}
}

func TestC2731_005_TheGuardHasOneHomeThatEveryLaneScopedRunSelects(t *testing.T) {
	guardFile := soleGuardFile(t)
	dir := filepath.ToSlash(filepath.Dir(guardFile))
	inPack := slices.Contains(repocontract.Packages(), "./"+dir+"/...")
	selectedByName := false
	for _, selection := range repocontract.TreeReadingTests() {
		if selection.Package == "./"+dir && slices.Contains(selection.Tests, guardTest) {
			selectedByName = true
		}
	}
	if !inPack && !selectedByName {
		t.Errorf("RED: %s lives in %s, which neither repocontract.Packages() lists nor repocontract.TreeReadingTests() selects by name, so a lane that edits a test file elsewhere never runs the guard", guardTest, dir)
	}
}

func TestC2731_006_TheScoutSlugEvalExistsAndTracksTheGuard(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, scoutSlugEval)) {
		t.Fatalf("RED: %s missing on disk", scoutSlugEval)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", scoutSlugEval); code != 0 {
		t.Errorf("RED: %s is untracked, so the audit never sees it", scoutSlugEval)
	}
	// acs-predicate: config-check
	body, err := os.ReadFile(filepath.Join(root, scoutSlugEval))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), guardTest) {
		t.Errorf("RED: the eval does not run %s", guardTest)
	}
}
