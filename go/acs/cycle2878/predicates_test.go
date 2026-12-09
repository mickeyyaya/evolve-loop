//go:build acs

package cycle2878

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var familyNames = []string{
	"claude", "claude-tmux", "claude-p",
	"codex", "codex-tmux",
	"agy", "agy-tmux", "agy-claude", "agy-claude-tmux",
	"ollama", "ollama-tmux",
	"gemini",
}

func isFamilyOrPrefix(value string) bool {
	return slices.Contains(familyNames, value) || strings.HasSuffix(value, "-") && slices.Contains(familyNames, strings.TrimSuffix(value, "-"))
}

func familyLiteralsIn(t *testing.T, path string) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		if value, err := strconv.Unquote(lit.Value); err == nil && isFamilyOrPrefix(value) {
			found = append(found, filepath.Base(path)+" "+lit.Value)
		}
		return true
	})
	return found
}

func nonTestGoFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(files, func(f string) bool { return strings.HasSuffix(f, "_test.go") })
}

var driverBinaries = map[string]string{
	"claude-p":        "claude",
	"claude-tmux":     "claude",
	"claude-cloud":    "claude",
	"codex":           "codex",
	"codex-tmux":      "codex",
	"agy":             "agy",
	"agy-tmux":        "agy",
	"agy-claude-tmux": "agy",
	"ollama-tmux":     "ollama",
}

func TestC2878_001_RouteValuesAreUnchanged(t *testing.T) {
	wantDrivers := []string{"agy", "agy-claude-tmux", "agy-tmux", "claude-cloud", "claude-p", "claude-tmux", "codex", "codex-tmux", "ollama-tmux"}
	if got := llmroute.Drivers(); !slices.Equal(got, wantDrivers) {
		t.Errorf("Drivers() = %v, want %v", got, wantDrivers)
	}
	for driver, wantBinary := range driverBinaries {
		if got := llmroute.Binary(driver); got != wantBinary {
			t.Errorf("Binary(%q) = %q, want %q", driver, got, wantBinary)
		}
	}
	wantFamily := map[string]string{
		"claude-p": "claude", "claude-tmux": "claude", "claude-cloud": "claude",
		"codex": "codex", "codex-tmux": "codex",
		"agy": "agy", "agy-tmux": "agy", "agy-claude-tmux": "agy-claude",
		"ollama-tmux":       "ollama",
		"unregistered-tmux": "unregistered-tmux", "claude": "claude",
	}
	for cli, want := range wantFamily {
		if got := llmroute.Family(cli); got != want {
			t.Errorf("Family(%q) = %q, want %q", cli, got, want)
		}
	}
	wantDriver := map[string]string{
		"claude": "claude-tmux", "codex": "codex-tmux", "agy": "agy-tmux", "agy-claude": "agy-claude-tmux", "ollama": "ollama-tmux",
		"claude-p": "claude-p", "codex-tmux": "codex-tmux", "unregistered": "unregistered",
	}
	for cli, want := range wantDriver {
		if got := llmroute.DefaultDriverForFamily(cli); got != want {
			t.Errorf("DefaultDriverForFamily(%q) = %q, want %q", cli, got, want)
		}
	}
	if got := llmroute.Binary("unregistered-tmux"); got != "" {
		t.Errorf("Binary of an unregistered driver = %q, want empty", got)
	}
	if llmroute.KnownDriver("unregistered-tmux") || !llmroute.KnownDriver("codex-tmux") {
		t.Errorf("KnownDriver disagrees with the registered drivers")
	}
}

func TestC2878_002_RouteDriversAndBinariesAgreeWithTheLoadedManifests(t *testing.T) {
	names := bridge.ManifestNames()
	if len(names) < 9 {
		t.Fatalf("the bridge lists only %d manifests: %v", len(names), names)
	}
	for _, name := range names {
		m, err := bridge.LoadManifest(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		if got := llmroute.Binary(name); got != m.Binary {
			t.Errorf("Binary(%q) = %q, but its manifest says %q", name, got, m.Binary)
		}
	}
	if got := llmroute.Drivers(); !slices.Equal(got, names) {
		t.Errorf("Drivers() = %v, the manifests are %v", got, names)
	}
}

func TestC2878_003_NoFamilyLiteralRemainsInTheRouteAndPickerTables(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	var files []string
	files = append(files, nonTestGoFiles(t, filepath.Join(mod, "internal", "llmroute"))...)
	for _, name := range []string{"picker.go", "effort.go"} {
		files = append(files, filepath.Join(mod, "internal", "modelquery", name))
	}
	if len(files) < 3 {
		t.Fatalf("scanned only %d files: the predicate lost its corpus", len(files))
	}
	for _, f := range files {
		for _, hit := range familyLiteralsIn(t, f) {
			t.Errorf("%s names a CLI family: read it from the manifests, key the implementation by a format id", hit)
		}
	}
}

func TestC2878_004_TheLiteralScanFlagsAMapKeyACaseAndAPrefix(t *testing.T) {
	src := filepath.Join(t.TempDir(), "sample.go")
	body := "package x\nvar m = map[string]string{\"codex\": \"a\"}\nfunc f(s string) bool {\n\tswitch s {\n\tcase \"ollama-tmux\":\n\t\treturn true\n\t}\n\treturn s == \"claude-\"\n}\nconst formatID = \"codex-picker-v1\"\n"
	if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got := familyLiteralsIn(t, src)
	if len(got) != 3 {
		t.Errorf("flagged %v, want the map key, the case and the prefix only; a format id is not a family", got)
	}
}
