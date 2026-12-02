package testselect

import (
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/testselect/modulefile"
)

func reasonsOf(sel Selection) map[string][]string {
	out := map[string][]string{}
	for _, p := range sel.Packages {
		out[p.Path] = p.Reasons
	}
	return out
}

func changes(paths ...string) []Change {
	out := make([]Change, 0, len(paths))
	for _, p := range paths {
		out = append(out, Change{Path: p})
	}
	return out
}

func chainGraph() Graph {
	return Graph{
		Packages: map[string]Line{
			"a": {}, "b": {Deps: []string{"a"}}, "c": {}, "h": {Deps: []string{"a"}}, "d": {}, "e": {},
		},
		TestDeps: map[string][]string{
			"a": {"a"}, "b": {"a", "b"}, "c": {"c", "h", "a"}, "h": {"h", "a"}, "d": {"d"}, "e": {"e"},
		},
	}
}

func TestSelect_AChangedPackageSelectsItsImportersThroughTheTestBinaryAndTheReadersOfAChangedFile(t *testing.T) {
	t.Parallel()
	in := Input{
		Changed: changes("go/a/a.go", "docs/x.md"),
		Graph:   chainGraph(),
		Rows:    []Row{{Package: "./d", Path: "docs/"}},
	}

	got := reasonsOf(Select(in))

	want := map[string][]string{
		"a": {ReasonChanged},
		"b": {ReasonImporter},
		"c": {ReasonImporter},
		"h": {ReasonImporter},
		"d": {ReasonReader},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v: c links a only through the test import of h, and e is apart", got, want)
	}
}

func TestSelect_AnImporterThroughTheBuildDepsAloneIsFoundWithNoTestBinary(t *testing.T) {
	t.Parallel()
	g := Graph{
		Packages: map[string]Line{"a": {}, "cmd/tool": {Deps: []string{"a"}}, "cmd/snap": {Deps: []string{"a"}}},
		TestDeps: map[string][]string{"a": {"a"}},
	}

	got := reasonsOf(Select(Input{Changed: changes("go/a/a.go"), Graph: g}))

	want := map[string][]string{"a": {ReasonChanged}, "cmd/tool": {ReasonImporter}, "cmd/snap": {ReasonImporter}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v: a package with no test file still builds under go test", got, want)
	}
}

func TestSelect_AChangeOfOnlyTestFilesAddsNoImporter(t *testing.T) {
	t.Parallel()

	got := reasonsOf(Select(Input{Changed: changes("go/a/a_test.go"), Graph: chainGraph()}))

	if want := map[string][]string{"a": {ReasonChanged}}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestSelect_ADeletedPackageSelectsItsBrokenImporterAndCountsAsUnlisted(t *testing.T) {
	t.Parallel()
	g := Graph{
		Packages: map[string]Line{"e": {Deps: []string{"gone"}}},
		TestDeps: map[string][]string{"e": {"e", "gone"}},
	}

	sel := Select(Input{Changed: changes("go/gone/gone.go"), Graph: g})

	if want := map[string][]string{"e": {ReasonImporter}}; !reflect.DeepEqual(reasonsOf(sel), want) {
		t.Errorf("selection = %v, want %v", reasonsOf(sel), want)
	}
	if want := []string{"gone"}; !reflect.DeepEqual(sel.Unlisted, want) {
		t.Errorf("unlisted = %v, want %v", sel.Unlisted, want)
	}
}

func embedGraph() Graph {
	return Graph{
		Packages: map[string]Line{
			"t":        {Patterns: []string{"templates/x.tmpl"}},
			"g":        {Patterns: []string{"tpl"}},
			"j":        {Patterns: []string{"all:assets", "data/*.json"}},
			"sp":       {Patterns: []string{"inner/f.txt"}},
			"sp/inner": {},
			"v":        {TestPatterns: []string{"w.json"}},
			"vi":       {Deps: []string{"v"}},
			"k":        {Patterns: []string{"my file.txt", "sub/*.json"}},
			"u":        {Deps: []string{"t", "g", "j"}},
			"spu":      {Deps: []string{"sp"}},
			"ku":       {Deps: []string{"k"}},
		},
		TestDeps: map[string][]string{
			"t": {"t"}, "g": {"g"}, "j": {"j"}, "sp": {"sp"}, "sp/inner": {"sp/inner"}, "v": {"v"}, "k": {"k"},
			"u": {"u", "t", "g", "j"}, "spu": {"spu", "sp"}, "vi": {"vi", "v"}, "ku": {"ku", "k"},
		},
	}
}

func TestSelect_AnEmbeddedFileSelectsItsEmbedderAndTheImportersAfterAChangeOrADelete(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		path     string
		embedder string
		importer string
	}{
		{"a literal file", "go/t/templates/x.tmpl", "t", "u"},
		{"a file in a directory pattern", "go/g/tpl/sub/c.tmpl", "g", "u"},
		{"a file under an all: pattern", "go/j/assets/.hidden", "j", "u"},
		{"a file of a glob pattern", "go/j/data/b.json", "j", "u"},
		{"a file in the directory of another package", "go/sp/inner/f.txt", "sp", "spu"},
		{"a file with a space in its quoted pattern", "go/k/my file.txt", "k", "ku"},
		{"a file of a glob after a delete of the quoted one", "go/k/sub/z.json", "k", "ku"},
	} {
		got := reasonsOf(Select(Input{Changed: changes(tc.path), Graph: embedGraph()}))
		if !reflect.DeepEqual(got[tc.embedder], []string{ReasonChanged}) {
			t.Errorf("%s: embedder %s = %v, want changed", tc.name, tc.embedder, got[tc.embedder])
		}
		if !reflect.DeepEqual(got[tc.importer], []string{ReasonImporter}) {
			t.Errorf("%s: importer %s = %v, want importer; selection %v", tc.name, tc.importer, got[tc.importer], got)
		}
	}
}

func TestSelect_AMovedEmbeddedFileSelectsTheImportersThroughItsOldPath(t *testing.T) {
	t.Parallel()
	moved := []Change{{Path: "go/moved/c.tmpl", OldPath: "go/g/tpl/sub/c.tmpl"}}

	got := reasonsOf(Select(Input{Changed: moved, Graph: embedGraph()}))

	if !reflect.DeepEqual(got["g"], []string{ReasonChanged}) || !reflect.DeepEqual(got["u"], []string{ReasonImporter}) {
		t.Errorf("selection = %v, want g changed and u importer", got)
	}
}

func TestSelect_AFileThatOnlyATestEmbedsSelectsItsPackageAndNoImporter(t *testing.T) {
	t.Parallel()

	got := reasonsOf(Select(Input{Changed: changes("go/v/w.json"), Graph: embedGraph()}))

	if want := map[string][]string{"v": {ReasonChanged}}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestSelect_ATestEmbedPatternInAParentPackageSelectsItEvenWhenTheFileIsInAListedChildPackage(t *testing.T) {
	t.Parallel()
	graph := Graph{
		Packages: map[string]Line{
			"p":     {TestPatterns: []string{"sub/w.json"}},
			"p/sub": {},
		},
		TestDeps: map[string][]string{"p": {"p"}, "p/sub": {"p/sub"}},
	}

	got := reasonsOf(Select(Input{Changed: changes("go/p/sub/w.json"), Graph: graph}))

	if want := map[string][]string{"p": {ReasonChanged}, "p/sub": {ReasonChanged}}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestSelect_AFileThatTwoPackagesAtDifferentLevelsEmbedSelectsBothEmbeddersAndTheirImporters(t *testing.T) {
	t.Parallel()
	graph := Graph{
		Packages: map[string]Line{
			"p":     {Patterns: []string{"sub/x.json"}},
			"p/sub": {Patterns: []string{"x.json"}},
			"pu":    {Deps: []string{"p"}},
			"su":    {Deps: []string{"p/sub"}},
		},
		TestDeps: map[string][]string{"p": {"p"}, "p/sub": {"p/sub"}, "pu": {"pu", "p"}, "su": {"su", "p/sub"}},
	}

	got := reasonsOf(Select(Input{Changed: changes("go/p/sub/x.json"), Graph: graph}))

	want := map[string][]string{
		"p":     {ReasonChanged},
		"p/sub": {ReasonChanged},
		"pu":    {ReasonImporter},
		"su":    {ReasonImporter},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v: each listed package at or above the path that embeds it is a target, not the nearest only", got, want)
	}
}

func TestSelect_AFileInADirectoryWithNoPackageSelectsTheNearestListedAncestor(t *testing.T) {
	t.Parallel()

	sel := Select(Input{Changed: changes("go/t/other/deep/file.txt"), Graph: embedGraph()})

	if want := map[string][]string{"t": {ReasonChanged}}; !reflect.DeepEqual(reasonsOf(sel), want) {
		t.Errorf("selection = %v, want %v", reasonsOf(sel), want)
	}
	if len(sel.Unlisted) != 0 {
		t.Errorf("unlisted = %v, want none: an ancestor package is listed", sel.Unlisted)
	}
}

func TestSelect_ATestdataFileSelectsTheOwnerAndNoImporterEvenWhenItIsGoSource(t *testing.T) {
	t.Parallel()

	got := reasonsOf(Select(Input{Changed: changes("go/a/testdata/x/y.go"), Graph: chainGraph()}))

	if want := map[string][]string{"a": {ReasonChanged}}; !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v", got, want)
	}
}

func TestSelect_AMalformedEmbedPatternCoversTheChangeSoTheSelectionStaysWide(t *testing.T) {
	t.Parallel()
	g := Graph{
		Packages: map[string]Line{"m": {Patterns: []string{"[bad"}}, "mu": {Deps: []string{"m"}}},
		TestDeps: map[string][]string{"m": {"m"}, "mu": {"mu", "m"}},
	}

	got := reasonsOf(Select(Input{Changed: changes("go/m/f.txt"), Graph: g}))

	if !reflect.DeepEqual(got["mu"], []string{ReasonImporter}) {
		t.Errorf("selection = %v, want mu as importer", got)
	}
}

func TestSelect_ARowSelectsItsPackageOnlyWhereItsPathHoldsAChangedPath(t *testing.T) {
	t.Parallel()
	rows := []Row{
		{Package: "./d", Path: "docs/"},
		{Package: "./e", Path: "other/"},
		{Package: "./all", Path: "/"},
		{Package: "./file", Path: "go/Makefile"},
	}

	got := reasonsOf(Select(Input{Changed: changes("docs/x.md"), Graph: chainGraph(), Rows: rows}))

	want := map[string][]string{"d": {ReasonReader}, "all": {ReasonReader}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("selection = %v, want %v: no package enters by default", got, want)
	}
}

func TestSelect_ASlashRowFiresForAGoChangeAndATestChange(t *testing.T) {
	t.Parallel()
	rows := []Row{{Package: "./all", Path: "/", Tests: []string{"TestA"}}}

	for _, path := range []string{"go/a/a.go", "go/a/a_test.go", "docs/x.md"} {
		got := reasonsOf(Select(Input{Changed: changes(path), Graph: chainGraph(), Rows: rows}))
		if !reflect.DeepEqual(got["all"], []string{ReasonReader}) {
			t.Errorf("%s: selection = %v, want all as reader", path, got)
		}
	}
}

func TestSelect_ARowMatchesThePathAFileHadBeforeAMove(t *testing.T) {
	t.Parallel()
	rows := []Row{{Package: "./d", Path: "docs/x.md"}}
	moved := []Change{{Path: "docs/y.md", OldPath: "docs/x.md"}}

	got := reasonsOf(Select(Input{Changed: moved, Graph: chainGraph(), Rows: rows}))

	if !reflect.DeepEqual(got["d"], []string{ReasonReader}) {
		t.Errorf("selection = %v, want d as reader through the old path", got)
	}
}

func TestSelect_ARowsPathMatchesAFileAndTheDirectoriesAboveIt(t *testing.T) {
	t.Parallel()
	rows := []Row{
		{Package: "./root", Path: "/"},
		{Package: "./gor", Path: "go/"},
		{Package: "./x", Path: "go/internal/x/"},
		{Package: "./xp", Path: "go/internal/x/p.go"},
	}
	graph := Graph{Packages: map[string]Line{"internal/x": {}}}

	onlyP := reasonsOf(Select(Input{Changed: changes("go/internal/x/p.go"), Graph: graph, Rows: rows}))
	onlyTest := reasonsOf(Select(Input{Changed: changes("go/internal/x/p_test.go"), Graph: graph, Rows: rows}))

	for _, name := range []string{"root", "gor", "x", "xp"} {
		if !reflect.DeepEqual(onlyP[name], []string{ReasonReader}) {
			t.Errorf("a change of p.go: %s = %v, want reader", name, onlyP[name])
		}
	}
	if onlyTest["xp"] != nil || !reflect.DeepEqual(onlyTest["x"], []string{ReasonReader}) {
		t.Errorf("a change of p_test.go: selection = %v, want the three directory rows and not the file row", onlyTest)
	}
}

func TestSelect_ARowWithTestNamesSelectsThoseTestsAndARowWithNoNamesTheWholePackage(t *testing.T) {
	t.Parallel()
	rows := []Row{
		{Package: "./r", Path: "docs/", Tests: []string{"TestB", "TestA"}},
		{Package: "./r", Path: "/", Tests: []string{"TestA", "TestC"}},
		{Package: "./w", Path: "docs/", Tests: []string{"TestW"}},
		{Package: "./w", Path: "docs/"},
		{Package: "./a", Path: "docs/", Tests: []string{"TestOnlyThis"}},
	}

	sel := Select(Input{Changed: changes("docs/x.md", "go/a/a.go"), Graph: chainGraph(), Rows: rows})

	tests := map[string][]string{}
	for _, p := range sel.Packages {
		tests[p.Path] = p.Tests
	}
	if want := []string{"TestA", "TestB", "TestC"}; !reflect.DeepEqual(tests["r"], want) {
		t.Errorf("r tests = %v, want %v", tests["r"], want)
	}
	if tests["w"] != nil {
		t.Errorf("w tests = %v, want none: a row with no names holds the whole package", tests["w"])
	}
	if tests["a"] != nil {
		t.Errorf("a tests = %v, want none: it is also changed, so it runs whole", tests["a"])
	}
}

func TestSelect_ThePackEntersForEachChangeEvenWithNoGoPath(t *testing.T) {
	t.Parallel()
	g := Graph{Packages: map[string]Line{"internal/policy": {}, "internal/policy/sub": {}, "internal/other": {}}}
	pack := []string{"./internal/policy/..."}

	for _, path := range []string{"go/internal/x/p.go", ".evolve/policy.json"} {
		got := reasonsOf(Select(Input{Changed: changes(path), Graph: g, Pack: pack}))
		want := map[string][]string{"internal/policy": {ReasonPack}, "internal/policy/sub": {ReasonPack}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: selection = %v, want %v", path, got, want)
		}
	}
}

func TestSelect_AModuleFileSelectsWholeAndAMakefileSelectsOnlyItsReaders(t *testing.T) {
	t.Parallel()
	rows := []Row{{Package: "./d", Path: "go/Makefile"}}

	for _, path := range []string{"go/go.mod", "go/go.sum", "go/vendor/x/y.go"} {
		sel := Select(Input{Changed: changes(path), Graph: chainGraph()})
		if !sel.Whole || sel.Cause != CauseModule {
			t.Errorf("%s: selection = %+v, want whole with the cause %q", path, sel, CauseModule)
		}
	}
	sel := Select(Input{Changed: changes("go/Makefile"), Graph: chainGraph(), Rows: rows})
	if sel.Whole || !reflect.DeepEqual(reasonsOf(sel), map[string][]string{"d": {ReasonReader}}) {
		t.Errorf("Makefile selection = %+v, want only the reader d", sel)
	}
}

func TestSelect_TakesTheModuleFilesFromTheirOneHome(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{"go.mod", "go.sum", "vendor/modules.txt", "vendor/x/y.go", "internal/a/a.go", "internal/a/go.mod", "internal/vendor/x.go", "vendored/x.go"} {
		sel := Select(Input{Changed: changes("go/" + rel), Graph: chainGraph()})
		if whole := sel.Whole && sel.Cause == CauseModule; whole != modulefile.ChangesEveryPackage(rel) {
			t.Errorf("go/%s: selection = %+v, want whole %v: the selection and the composed scope read one list of module files", rel, sel, !whole)
		}
	}
}

func TestSelect_AnEmptyChangeSelectsNothingAndEachSelectedPackageHasAReason(t *testing.T) {
	t.Parallel()
	if sel := Select(Input{Graph: chainGraph(), Pack: []string{"./a/..."}, Rows: []Row{{Package: "./a", Path: "/"}}}); len(sel.Packages) != 0 || sel.Whole {
		t.Errorf("empty change selection = %+v, want nothing", sel)
	}
	sel := Select(Input{Changed: changes("go/a/a.go", "docs/x.md"), Graph: chainGraph(), Rows: []Row{{Package: "./d", Path: "docs/"}}})
	for _, p := range sel.Packages {
		if len(p.Reasons) == 0 {
			t.Errorf("package %s has no reason", p.Path)
		}
	}
}

func TestSelect_TheOutputIsSortedAndTheReasonsFollowTheFixedOrder(t *testing.T) {
	t.Parallel()
	g := Graph{
		Packages: map[string]Line{"z": {}, "y": {Deps: []string{"z"}}, "x": {}},
		TestDeps: map[string][]string{"z": {"z"}, "y": {"y", "z"}, "x": {"x"}},
	}
	rows := []Row{{Package: "./z", Path: "/"}, {Package: "./y", Path: "/"}}

	sel := Select(Input{Changed: changes("go/z/z.go"), Graph: g, Rows: rows, Pack: []string{"./z/..."}})

	want := []Package{
		{Path: "y", Reasons: []string{ReasonImporter, ReasonReader}},
		{Path: "z", Reasons: []string{ReasonChanged, ReasonReader, ReasonPack}},
	}
	if !reflect.DeepEqual(sel.Packages, want) {
		t.Errorf("packages = %+v, want %+v", sel.Packages, want)
	}
}

func TestSelect_AChangedDirectoryWithNoListedAncestorIsUnlistedAndARootFileIsNot(t *testing.T) {
	t.Parallel()

	sel := Select(Input{Changed: changes("go/acs/c1/p_test.go", "go/Makefile", "go/nowhere/data.txt"), Graph: chainGraph()})

	if want := []string{"acs/c1", "nowhere"}; !reflect.DeepEqual(sel.Unlisted, want) {
		t.Errorf("unlisted = %v, want %v", sel.Unlisted, want)
	}
}
