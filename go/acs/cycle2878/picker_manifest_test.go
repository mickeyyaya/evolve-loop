//go:build acs

package cycle2878

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/modelquery"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const codexPane = `› /model
  Select Model and Effort
› 1. gpt-5.5 (current)  Frontier model for complex coding, research, and real-world work.
  2. gpt-5.4            Strong model for everyday coding.
  3. gpt-5.4-mini       Small, fast, and cost-efficient model for simpler coding tasks.
  Press enter to confirm or esc to go back`

const claudePane = `❯ /model
  Select model
  ❯ 1. Default (recommended) ✔  Opus 4.8 with 1M context · Most capable for complex work
    2. Sonnet                   Sonnet 4.6 · Best for everyday tasks
    3. Haiku                    Haiku 4.5 · Fastest for quick answers
  Enter to set as default · s to use this session only · Esc to cancel`

const agyPane = `>
Switch Model
> Gemini 3.5 Flash (Medium)    (current)
  Gemini 3.5 Flash (High)
  Claude Sonnet 4.6 (Thinking)
Keyboard: ↑/↓ Navigate  enter Select  esc Go Back
esc to cancel                                  Gemini 3.5 Flash (Medium)`

var (
	codexModels  = []string{"gpt-5.5", "gpt-5.4", "gpt-5.4-mini"}
	claudeModels = []string{"opus", "sonnet", "haiku"}
	agyModels    = []string{"Gemini 3.5 Flash (Medium)", "Gemini 3.5 Flash (High)", "Claude Sonnet 4.6 (Thinking)"}
)

type paneCapturer struct{ pane string }

func (c paneCapturer) CaptureModelPicker(context.Context, string) (string, error) {
	return c.pane, nil
}

func setOf(t *testing.T, manifests map[string]string) bridge.DriverSet {
	t.Helper()
	names := make([]string, 0, len(manifests))
	for name := range manifests {
		names = append(names, name)
	}
	load := func(name string) (bridge.Manifest, error) {
		var m bridge.Manifest
		err := json.Unmarshal([]byte(manifests[name]), &m)
		return m, err
	}
	return bridge.NewDriverSet(names, load)
}

func TestC2878_005_EachPickerFormatIDParsesItsPaneAndTheFamilyNamesAreNotIDs(t *testing.T) {
	cases := []struct {
		id   string
		pane string
		want []string
	}{
		{"codex-picker-v1", codexPane, codexModels},
		{"claude-picker-v1", claudePane, claudeModels},
		{"agy-picker-v1", agyPane, agyModels},
	}
	for _, c := range cases {
		parse, ok := modelquery.PickerFormat(c.id)
		if !ok {
			t.Errorf("PickerFormat(%q) is not a known format id", c.id)
			continue
		}
		if got := parse(c.pane); !slices.Equal(got, c.want) {
			t.Errorf("%s parsed %v, want %v", c.id, got, c.want)
		}
	}
	for _, notAnID := range []string{"codex", "claude", "agy", "no-such-picker-v9", ""} {
		if _, ok := modelquery.PickerFormat(notAnID); ok {
			t.Errorf("PickerFormat(%q) is known: the registry must be keyed by format id, not by family or by anything else", notAnID)
		}
	}
}

func TestC2878_006_TheEmbeddedManifestsNameThePickersOfClaudeCodexAndAgy(t *testing.T) {
	parsers := bridge.PickerParsers(bridge.DefaultDriverSet())
	cases := []struct {
		family string
		pane   string
		want   []string
	}{{"codex", codexPane, codexModels}, {"claude", claudePane, claudeModels}, {"agy", agyPane, agyModels}}
	for _, c := range cases {
		parse, ok := parsers[c.family]
		if !ok {
			t.Errorf("no picker parser for the family %q: its manifest must declare parsers.picker", c.family)
			continue
		}
		if got := parse(c.pane); !slices.Equal(got, c.want) {
			t.Errorf("%s picker parsed %v, want %v", c.family, got, c.want)
		}
	}
	if _, ok := parsers["ollama"]; ok {
		t.Errorf("ollama declares no picker format, yet it has a picker parser")
	}
}

func TestC2878_007_ANewManifestWithAKnownPickerIDListsItsModelsWithNoGoChange(t *testing.T) {
	set := setOf(t, map[string]string{
		"newfam-tmux":  `{"cli":"newfam-tmux","binary":"newfam","parsers":{"pane":"claude-repl-v1","picker":"codex-picker-v1"}}`,
		"badfam-tmux":  `{"cli":"badfam-tmux","binary":"badfam","parsers":{"picker":"no-such-picker-v9"}}`,
		"nonefam-tmux": `{"cli":"nonefam-tmux","binary":"nonefam"}`,
	})
	parsers := bridge.PickerParsers(set)
	lister := modelquery.RecipeLister{Capturer: paneCapturer{pane: codexPane}, Parsers: parsers}
	got, err := lister.List(context.Background(), "newfam")
	if err != nil || !slices.Equal(got, codexModels) {
		t.Fatalf("newfam listed %v, %v; want %v from its manifest picker id", got, err, codexModels)
	}
	for _, family := range []string{"badfam", "nonefam"} {
		if _, ok := parsers[family]; ok {
			t.Errorf("%s has a parser, yet its manifest names an unknown picker id or none", family)
		}
		if _, err := lister.List(context.Background(), family); err == nil {
			t.Errorf("%s listed models with no valid picker id in its manifest", family)
		}
	}
}

func TestC2878_008_ModelqueryHoldsNoPickerTableKeyedByFamily(t *testing.T) {
	lister := modelquery.RecipeLister{Capturer: paneCapturer{pane: codexPane}}
	for _, family := range []string{"codex", "claude", "agy"} {
		if got, err := lister.List(context.Background(), family); err == nil {
			t.Errorf("a RecipeLister with no Parsers listed %v for %q: modelquery still keys a picker table by family", got, family)
		}
	}
}

func TestC2878_009_TheCompositionRootBuildsThePickerParsersFromTheManifests(t *testing.T) {
	dir := filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "PickerParsers" {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "bridge" {
					calls++
				}
			}
			return true
		})
	}
	if calls == 0 {
		t.Errorf("no production file of cmd/evolve calls bridge.PickerParsers: the picker table is built nowhere that runs")
	}
}

// acs-predicate: config-check
func TestC2878_010_TheSpecAndThePackageNotesDescribeTheManifestTables(t *testing.T) {
	root := acsassert.RepoRoot(t)
	spec := filepath.Join(root, "docs", "architecture", "llm-isolation.md")
	llmrouteNote := filepath.Join(root, "docs", "architecture", "packages", "internal-llmroute.md")
	modelqueryNote := filepath.Join(root, "docs", "architecture", "packages", "internal-modelquery.md")
	acsassert.AllOf(t,
		func(tb acsassert.TB) bool {
			return acsassert.FileNotContains(tb, spec, "(proposed; §11.1 lists them as open)")
		},
		func(tb acsassert.TB) bool { return acsassert.FileContains(tb, spec, "claude-picker-v1") },
		func(tb acsassert.TB) bool { return acsassert.FileContains(tb, spec, "parsers.picker") },
		func(tb acsassert.TB) bool { return acsassert.FileNotContains(tb, llmrouteNote, "cliBinaryFor") },
		func(tb acsassert.TB) bool { return acsassert.FileNotContains(tb, llmrouteNote, "interactiveDriverFor") },
		func(tb acsassert.TB) bool { return acsassert.FileNotContains(tb, modelqueryNote, "pickerParsers") },
		func(tb acsassert.TB) bool { return acsassert.FileContains(tb, modelqueryNote, "parsers.picker") },
	)
}

func TestC2878_011_ThePickerFormatLookupIsFullyCovered(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	if _, stderr, code, err := acsassert.SubprocessOutputIn(mod, "go", "test", "-count=1", "-coverprofile="+profile, "./internal/modelquery"); err != nil || code != 0 {
		t.Fatalf("go test ./internal/modelquery exit=%d: %v\n%s", code, err, stderr)
	}
	out, stderr, code, err := acsassert.SubprocessOutputIn(mod, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover exit=%d: %v\n%s", code, err, stderr)
	}
	pct, err := acsassert.FuncCoverage(out, "PickerFormat")
	if err != nil {
		t.Fatal(err)
	}
	if pct != 100 {
		t.Errorf("PickerFormat coverage = %.1f%%, want 100%%", pct)
	}
}
