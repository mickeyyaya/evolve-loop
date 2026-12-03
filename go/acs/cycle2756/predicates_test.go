//go:build acs

package cycle2756

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	cmdPkg       = "./cmd/evolve"
	registryFile = "go/cmd/evolve/registry.go"
	minVerbs     = 100
)

var verbSubverbs = map[string][]string{
	"inbox":       {"list", "show", "rank", "add", "edit", "consume"},
	"wave":        {"next", "status", "supply", "watch", "note"},
	"agent":       {"run", "list", "capabilities"},
	"checkpoint":  {"save", "list", "restore", "prune"},
	"docs":        {"ste-lint", "index"},
	"cli-routing": {"show", "check", "explain", "set", "unset", "init", "migrate"},
	"ledger":      {"verify", "tail"},
	"dossier":     {"verify", "show", "publish", "sweep"},
	"code":        {"callers", "api", "find", "map"},
	"guard":       {"ship", "phase", "role", "docdelete"},
}

func registeredVerbs(t *testing.T) []string {
	t.Helper()
	path := filepath.Join(acsassert.RepoRoot(t), registryFile)
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var verbs []string
	ast.Inspect(file, func(n ast.Node) bool {
		kv, ok := n.(*ast.KeyValueExpr)
		if !ok {
			return true
		}
		key, ok := kv.Key.(*ast.Ident)
		lit, isLit := kv.Value.(*ast.BasicLit)
		if ok && key.Name == "Name" && isLit && lit.Kind == token.STRING {
			if name, err := strconv.Unquote(lit.Value); err == nil {
				verbs = append(verbs, name)
			}
		}
		return true
	})
	if len(verbs) < minVerbs {
		t.Fatalf("read %d registered verbs from %s, want at least %d", len(verbs), registryFile, minVerbs)
	}
	return verbs
}

func builtEvolve(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve")
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", bin, cmdPkg)
	if err != nil || code != 0 {
		t.Fatalf("go build %s failed (exit=%d err=%v)\n%s\n%s", cmdPkg, code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 40))
	}
	return bin
}

type helpRun struct {
	stdout, stderr string
	code           int
}

func runIsolated(t *testing.T, bin string, args ...string) helpRun {
	t.Helper()
	sandbox := t.TempDir()
	argv := append([]string{"-i", "HOME=" + sandbox, "PATH=/usr/bin:/bin", bin}, args...)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(sandbox, "env", argv...)
	if err != nil && code < 0 {
		t.Fatalf("run evolve %v: %v", args, err)
	}
	return helpRun{stdout: stdout, stderr: stderr, code: code}
}

func TestC2756_001_TheTopLevelHelpListsEveryRegisteredVerbOnce(t *testing.T) {
	bin := builtEvolve(t)
	for _, entry := range []string{"--help", "-h", "help"} {
		run := runIsolated(t, bin, entry)
		if run.code != 0 {
			t.Errorf("evolve %s exit %d, want 0\n%s", entry, run.code, acsassert.OutputTail(run.stderr, 20))
			continue
		}
		for _, verb := range registeredVerbs(t) {
			if n := strings.Count(run.stdout, "\n  "+verb+" "); n != 1 {
				t.Errorf("evolve %s lists the verb %q %d times, want once", entry, verb, n)
			}
		}
	}
}

func TestC2756_002_TheTopLevelHelpGuardNamesTheInPackageTableTests(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: cmdPkg,
		Pattern: "^(TestHelpVerbs_TheTopLevelHelpListsEveryRegisteredVerbOnceThroughTheDispatcher|TestRenderHelp_EachVerbSitsInOneKnownGroupWithAShortSummary)$",
		Names: []string{
			"TestHelpVerbs_TheTopLevelHelpListsEveryRegisteredVerbOnceThroughTheDispatcher",
			"TestRenderHelp_EachVerbSitsInOneKnownGroupWithAShortSummary",
		},
	})
}

func TestC2756_003_EveryRegisteredVerbExitsZeroOnHelpAndOnDashH(t *testing.T) {
	bin := builtEvolve(t)
	for _, verb := range registeredVerbs(t) {
		for _, flag := range []string{"--help", "-h"} {
			run := runIsolated(t, bin, verb, flag)
			if run.code != 0 {
				t.Errorf("evolve %s %s exit %d, want 0\nstderr: %s", verb, flag, run.code, acsassert.OutputTail(run.stderr, 6))
				continue
			}
			if !strings.Contains(run.stdout, verb) {
				t.Errorf("evolve %s %s printed no verb name on stdout:\n%s", verb, flag, acsassert.OutputTail(run.stdout, 10))
			}
		}
	}
}

func TestC2756_004_AVerbWithSubverbsPrintsThemOnHelpAndOnDashH(t *testing.T) {
	bin := builtEvolve(t)
	for verb, subverbs := range verbSubverbs {
		for _, flag := range []string{"--help", "-h"} {
			run := runIsolated(t, bin, verb, flag)
			if run.code != 0 {
				t.Errorf("evolve %s %s exit %d, want 0", verb, flag, run.code)
				continue
			}
			for _, sub := range subverbs {
				if !strings.Contains(run.stdout, sub) {
					t.Errorf("evolve %s %s does not print the subverb %q on stdout", verb, flag, sub)
				}
			}
		}
	}
}

func TestC2756_005_AnUnknownVerbStillFailsOnHelpAndPrintsNoVerbHelp(t *testing.T) {
	bin := builtEvolve(t)
	for _, flag := range []string{"--help", "-h"} {
		run := runIsolated(t, bin, "no-such-verb-for-help", flag)
		if run.code == 0 {
			t.Errorf("evolve no-such-verb-for-help %s exit 0, want non-zero", flag)
		}
		if strings.Contains(run.stdout, "no-such-verb-for-help") {
			t.Errorf("an unknown verb printed help on stdout:\n%s", acsassert.OutputTail(run.stdout, 10))
		}
	}
}

func TestC2756_006_HelpOnAVerbNeverRunsTheVerb(t *testing.T) {
	bin := builtEvolve(t)
	for _, verb := range []string{"dashboard", "cycle", "fleet", "loop", "install", "uninstall", "setup", "rebuild", "gc"} {
		run := runIsolated(t, bin, verb, "--help")
		if run.code != 0 {
			t.Errorf("evolve %s --help exit %d, want 0: the help step must return before the verb runs", verb, run.code)
		}
	}
	sandbox := t.TempDir()
	stdout, _, code, err := acsassert.SubprocessOutputIn(sandbox, "env", "-i", "HOME="+sandbox, "PATH=/usr/bin:/bin", bin, "version")
	if err != nil || code != 0 || strings.TrimSpace(stdout) == "" || strings.Contains(stdout, "Print build version") {
		t.Errorf("evolve version without --help must still print the version (exit=%d err=%v): %q", code, err, stdout)
	}
}

func TestC2756_007_TheInPackageTableTestsOverTheRegistryPass(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: cmdPkg,
		Pattern: "^(TestHelpVerbs_EveryRegisteredVerbExitsZeroOnHelpAndPrintsItsName|TestHelpVerbs_EveryVerbWithSubverbsPrintsThemOnHelp|TestHelpVerbs_AnUnknownVerbStillFailsOnHelp|TestHelpVerbs_VersionWithoutHelpStillPrintsTheVersion)$",
		Names: []string{
			"TestHelpVerbs_EveryRegisteredVerbExitsZeroOnHelpAndPrintsItsName",
			"TestHelpVerbs_EveryVerbWithSubverbsPrintsThemOnHelp",
			"TestHelpVerbs_AnUnknownVerbStillFailsOnHelp",
			"TestHelpVerbs_VersionWithoutHelpStillPrintsTheVersion",
		},
	})
}
