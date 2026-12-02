package inputs

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect"
)

const fixtureModule = "ex.com/m"

func writeTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func fixtureLoader() Loader {
	loader := NewLoader()
	loader.Module = fixtureModule
	return loader
}

func reasons(sel testselect.Selection) map[string][]string {
	out := make(map[string][]string, len(sel.Packages))
	for i := range sel.Packages {
		out[sel.Packages[i].Path] = sel.Packages[i].Reasons
	}
	return out
}

func TestLoaderGraph_ASelectionOverARealListingFindsEachImporterAndEmbedderAfterADelete(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":                  "module ex.com/m\n\ngo 1.23\n",
		"a/a.go":                  "package a\n\nconst A = 1\n",
		"b/b.go":                  "package b\n\nimport _ \"ex.com/m/a\"\n",
		"c/c_test.go":             "package c\n\nimport (\n\t\"testing\"\n\n\t_ \"ex.com/m/h\"\n)\n\nfunc TestC(t *testing.T) {}\n",
		"h/h.go":                  "package h\n\nimport _ \"ex.com/m/a\"\n",
		"e/e.go":                  "package e\n",
		"cmd/tool/main.go":        "package main\n\nimport _ \"ex.com/m/a\"\n\nfunc main() {}\n",
		"cmd/snap/main.go":        "package main\n\nimport _ \"ex.com/m/a\"\n\nfunc main() {}\n",
		"t/t.go":                  "package t\n\nimport _ \"embed\"\n\n//go:embed templates/x.tmpl\nvar X string\n",
		"t/templates/x.tmpl":      "x",
		"g/g.go":                  "package g\n\nimport \"embed\"\n\n//go:embed tpl\nvar F embed.FS\n",
		"g/tpl/a.tmpl":            "a",
		"j/j.go":                  "package j\n\nimport \"embed\"\n\n//go:embed all:assets data/*.json\nvar F embed.FS\n",
		"j/assets/.hidden":        "h",
		"j/data/a.json":           "{}",
		"k/k.go":                  "package k\n\nimport \"embed\"\n\n//go:embed \"my file.txt\" sub/*.json\nvar F embed.FS\n",
		"k/my file.txt":           "k",
		"k/sub/a.json":            "{}",
		"u/u.go":                  "package u\n\nimport (\n\t_ \"ex.com/m/g\"\n\t_ \"ex.com/m/j\"\n\t_ \"ex.com/m/k\"\n\t_ \"ex.com/m/t\"\n)\n",
		"v/v_test.go":             "package v\n\nimport (\n\t\"embed\"\n\t\"testing\"\n)\n\n//go:embed w.json\nvar f embed.FS\n\nfunc TestV(t *testing.T) { _ = f }\n",
		"v/w.json":                "{}",
		"vi/vi.go":                "package vi\n\nimport _ \"ex.com/m/v\"\n",
		"gated/gated_test.go":     "//go:build integration\n\npackage gated\n\nimport _ \"ex.com/m/a\"\n",
		"gated/gated.go":          "package gated\n",
		"cmd/tool/templates/y.md": "y",
	})
	graph, err := fixtureLoader().Graph(context.Background(), dir, "")
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}

	for _, tc := range []struct {
		name    string
		changed []testselect.Change
		want    map[string][]string
	}{
		{"a change of a", []testselect.Change{{Path: "go/a/a.go"}}, map[string][]string{
			"a": {"changed"}, "b": {"importer"}, "c": {"importer"}, "h": {"importer"},
			"cmd/tool": {"importer"}, "cmd/snap": {"importer"},
		}},
		{"a delete of a template of t", []testselect.Change{{Path: "go/t/templates/x.tmpl"}}, map[string][]string{"t": {"changed"}, "u": {"importer"}}},
		{"a delete of a file of a directory pattern", []testselect.Change{{Path: "go/g/tpl/b.tmpl"}}, map[string][]string{"g": {"changed"}, "u": {"importer"}}},
		{"a delete of a hidden file of an all: pattern", []testselect.Change{{Path: "go/j/assets/.hidden"}}, map[string][]string{"j": {"changed"}, "u": {"importer"}}},
		{"a delete of a file of a glob", []testselect.Change{{Path: "go/j/data/b.json"}}, map[string][]string{"j": {"changed"}, "u": {"importer"}}},
		{"a delete of a quoted pattern with a space", []testselect.Change{{Path: "go/k/my file.txt"}}, map[string][]string{"k": {"changed"}, "u": {"importer"}}},
		{"a delete of a file only a test embeds", []testselect.Change{{Path: "go/v/w.json"}}, map[string][]string{"v": {"changed"}}},
		{"a change of a file of a command", []testselect.Change{{Path: "go/cmd/tool/templates/y.md"}}, map[string][]string{"cmd/tool": {"changed"}}},
	} {
		got := reasons(testselect.Select(testselect.Input{Changed: tc.changed, Graph: graph}))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: selection = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLoaderGraph_ABrokenImporterOfADeletedPackageStaysInTheGraph(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod": "module ex.com/m\n\ngo 1.23\n",
		"e/e.go": "package e\n\nimport _ \"ex.com/m/gone\"\n",
	})

	graph, err := fixtureLoader().Graph(context.Background(), dir, "")

	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	got := reasons(testselect.Select(testselect.Input{Changed: []testselect.Change{{Path: "go/gone/gone.go"}}, Graph: graph}))
	if want := map[string][]string{"e": {"importer"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v: -e keeps the broken package with its absent import", got, want)
	}
}

func TestLoaderGraph_TheTagsOfTheRunDecideWhichPackageLinksATarget(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"go.mod":              "module ex.com/m\n\ngo 1.23\n",
		"a/a.go":              "package a\n",
		"gated/gated.go":      "package gated\n",
		"gated/gated_test.go": "//go:build integration\n\npackage gated\n\nimport _ \"ex.com/m/a\"\n",
	})
	change := []testselect.Change{{Path: "go/a/a.go"}}
	loader := fixtureLoader()

	plain, err := loader.Graph(context.Background(), dir, "")
	if err != nil {
		t.Fatalf("Graph: %v", err)
	}
	tagged, err := loader.Graph(context.Background(), dir, "integration")
	if err != nil {
		t.Fatalf("Graph with tags: %v", err)
	}

	if got := reasons(testselect.Select(testselect.Input{Changed: change, Graph: plain})); got["gated"] != nil {
		t.Errorf("no tags: selection = %v, want gated absent", got)
	}
	if got := reasons(testselect.Select(testselect.Input{Changed: change, Graph: tagged})); !reflect.DeepEqual(got["gated"], []string{"importer"}) {
		t.Errorf("integration: selection = %v, want gated as importer", got)
	}
}

type recordedRun struct {
	args []string
	dir  string
	name string
}

func fakeRun(rec *recordedRun, out string, code int, runErr error) func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	return func(_ context.Context, name, dir string, args, _ []string, _ io.Reader, stdout, stderr io.Writer) (int, error) {
		*rec = recordedRun{args: args, dir: dir, name: name}
		_, _ = io.WriteString(stdout, out)
		_, _ = io.WriteString(stderr, "go list said no")
		return code, runErr
	}
}

func TestLoaderGraph_ListsTheModuleDirWithTheRaceAndTheTagsOfTheGateItShadows(t *testing.T) {
	t.Parallel()
	var rec recordedRun
	loader := fixtureLoader()
	loader.Run = fakeRun(&rec, `{"ImportPath":"ex.com/m/a"}`, 0, nil)

	if _, err := loader.Graph(context.Background(), "/tmp/lane/go", "integration"); err != nil {
		t.Fatalf("Graph: %v", err)
	}

	if rec.name != "go" || rec.dir != "/tmp/lane/go" {
		t.Errorf("ran %s in %s, want go in the module dir", rec.name, rec.dir)
	}
	for _, want := range []string{"list", "-e", "-test", "-race", "./..."} {
		if !slices.Contains(rec.args, want) {
			t.Errorf("args %v lack %q", rec.args, want)
		}
	}
	i := slices.Index(rec.args, "-tags")
	if i < 0 || rec.args[i+1] != "integration" {
		t.Errorf("args %v lack -tags integration", rec.args)
	}
	if !slices.ContainsFunc(rec.args, func(a string) bool { return strings.HasPrefix(a, "-json=") && strings.Contains(a, "EmbedPatterns") }) {
		t.Errorf("args %v lack the field-limited json form with the embed patterns", rec.args)
	}
	loader.Run = fakeRun(&rec, `{"ImportPath":"ex.com/m/a"}`, 0, nil)
	if _, err := loader.Graph(context.Background(), "/x", ""); err != nil || slices.Contains(rec.args, "-tags") {
		t.Errorf("no tags: args %v err %v, want no -tags flag", rec.args, err)
	}
}

func TestLoaderGraph_AFailedOrUnparsableListingIsAnError(t *testing.T) {
	t.Parallel()
	var rec recordedRun
	for name, run := range map[string]func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error){
		"a non-zero exit":  fakeRun(&rec, "", 1, nil),
		"a start error":    fakeRun(&rec, "", 0, errors.New("no go binary")),
		"an unparsed line": fakeRun(&rec, "not json", 0, nil),
	} {
		loader := fixtureLoader()
		loader.Run = run
		if _, err := loader.Graph(context.Background(), "/x", ""); err == nil {
			t.Errorf("%s: Graph returned no error", name)
		}
	}
}

func TestLoaderGraph_AListingThatPassesItsLimitIsAnError(t *testing.T) {
	t.Parallel()
	loader := fixtureLoader()
	loader.Timeout = 20 * time.Millisecond
	loader.Run = func(ctx context.Context, _, _ string, _, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
		<-ctx.Done()
		return -1, ctx.Err()
	}

	_, err := loader.Graph(context.Background(), "/x", "")

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the deadline", err)
	}
}

func TestNewLoader_ReadsTheModulePathOfThisModuleAndKeepsTheLimitOf30Seconds(t *testing.T) {
	t.Parallel()
	loader := NewLoader()

	if want := "github.com/mickeyyaya/evolve-loop/go"; loader.Module != want {
		t.Errorf("module = %q, want %q", loader.Module, want)
	}
	if loader.Timeout != 30*time.Second || loader.Run == nil {
		t.Errorf("loader = %+v, want the 30 s limit and a runner", loader)
	}
}

func TestRowsAndPack_AreTheDeclaredReadsOfTheRepoContractAndItsPack(t *testing.T) {
	t.Parallel()
	rows := Rows()

	reads, tree := repocontract.DataFileReads(), repocontract.TreeReadingTests()
	if len(rows) != len(reads)+len(tree) {
		t.Fatalf("rows = %d, want %d data-file reads and %d tree-reading selections", len(rows), len(reads), len(tree))
	}
	if want := (testselect.Row{Package: reads[0].Package, Path: reads[0].Path, Tests: reads[0].Tests}); !reflect.DeepEqual(rows[0], want) {
		t.Errorf("first row = %+v, want %+v", rows[0], want)
	}
	last := rows[len(rows)-1]
	if want := (testselect.Row{Package: tree[len(tree)-1].Package, Path: "/", Tests: tree[len(tree)-1].Tests}); !reflect.DeepEqual(last, want) {
		t.Errorf("last row = %+v, want the tree-reading selection at the whole repository %+v", last, want)
	}
	if !reflect.DeepEqual(Pack(), repocontract.Packages()) {
		t.Errorf("pack = %v, want %v", Pack(), repocontract.Packages())
	}
}

func TestLoaderInput_NamesTheChangedPathsOfAMoveAndFaultsOnAnUnreadableBase(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	writeTree(t, repo.Dir, map[string]string{
		"go/go.mod":    "module ex.com/m\n\ngo 1.23\n",
		"go/a/a.go":    "package a\n\nconst Body = \"a body long enough for git to see the same file after a move\"\n",
		"docs/x.md":    "a document body long enough for git to see the same file after a move\n",
		"go/b/keep.go": "package b\n",
	})
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "baseline")
	repo.Git("mv", "go/a/a.go", "go/b/a.go")
	repo.Git("mv", "docs/x.md", "docs/y.md")

	var fault *Fault
	in, fault := fixtureLoader().Input(context.Background(), repo.Dir, "main", "")

	if fault != nil {
		t.Fatalf("Input fault: %v", fault)
	}
	want := []testselect.Change{{Path: "docs/y.md", OldPath: "docs/x.md"}, {Path: "go/b/a.go", OldPath: "go/a/a.go"}}
	slices.SortFunc(in.Changed, func(x, y testselect.Change) int { return strings.Compare(x.Path, y.Path) })
	if !reflect.DeepEqual(in.Changed, want) {
		t.Errorf("changed = %+v, want %+v", in.Changed, want)
	}
	if len(in.Rows) == 0 || len(in.Pack) == 0 || in.Graph.Packages == nil {
		t.Errorf("input = %d rows, %d pack patterns, graph %v, want each source loaded", len(in.Rows), len(in.Pack), in.Graph.Packages)
	}

	_, fault = fixtureLoader().Input(context.Background(), repo.Dir, "no-such-ref", "")
	if fault == nil || fault.Cause != testselect.CauseDiff || fault.Err == nil {
		t.Errorf("unreadable base fault = %+v, want the cause %q", fault, testselect.CauseDiff)
	}
	_, fault = fixtureLoader().Input(context.Background(), repo.Dir, "", "")
	if fault == nil || fault.Cause != testselect.CauseBase {
		t.Errorf("empty base fault = %+v, want the cause %q", fault, testselect.CauseBase)
	}
}

func TestLoaderInput_AGraphThatCannotBeListedFaultsWithTheGraphCause(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	writeTree(t, repo.Dir, map[string]string{"go/a/a.go": "package a\n"})
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "baseline")
	writeTree(t, repo.Dir, map[string]string{"go/a/a.go": "package a\n\nconst X = 1\n"})
	loader := fixtureLoader()
	loader.Run = fakeRun(&recordedRun{}, "", 1, nil)

	_, fault := loader.Input(context.Background(), repo.Dir, "main", "")

	if fault == nil || fault.Cause != testselect.CauseGraph || fault.Err == nil {
		t.Fatalf("fault = %+v, want the cause %q", fault, testselect.CauseGraph)
	}
	if got, want := fault.Error(), "test selection graph: "+fault.Err.Error(); got != want {
		t.Errorf("fault text = %q, want %q", got, want)
	}
}
