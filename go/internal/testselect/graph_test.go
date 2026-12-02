package testselect

import (
	"reflect"
	"strings"
	"testing"
)

const graphModule = "ex.com/m"

const graphListing = `
{"ImportPath":"ex.com/m/a","Deps":["fmt","ex.com/m/leaf"]}
{"ImportPath":"ex.com/m/a.test","Deps":["fmt","ex.com/m/a","ex.com/m/h [ex.com/m/a.test]","ex.com/m/leaf","ex.com/m/a_test [ex.com/m/a.test]"]}
{"ImportPath":"ex.com/m/a [ex.com/m/a.test]","ForTest":"ex.com/m/a","Deps":["ex.com/m/zzz"]}
{"ImportPath":"ex.com/m/a_test [ex.com/m/a.test]","ForTest":"ex.com/m/a","Deps":["ex.com/m/zzz"]}
{"ImportPath":"ex.com/m/e","Deps":["ex.com/m/gone"]}
{"ImportPath":"ex.com/m/e.test","Deps":["ex.com/m/e","ex.com/m/gone"]}
{"ImportPath":"ex.com/m/cmd/tool","Deps":["ex.com/m/a"]}
{"ImportPath":"ex.com/m/t","Deps":[],"EmbedPatterns":["my file.txt","sub/*.json"],"TestEmbedPatterns":["w.json"],"XTestEmbedPatterns":["x.json"]}
{"ImportPath":"ex.com/m"}
{"ImportPath":"other.org/x","Deps":["ex.com/m/a"]}
`

func TestParseGraph_KeepsEachTestBinaryAndEachPackageLineWithItsModuleDepsAndPatterns(t *testing.T) {
	t.Parallel()

	g, err := ParseGraph(strings.NewReader(graphListing), graphModule)

	if err != nil {
		t.Fatalf("ParseGraph: %v", err)
	}
	if want := []string{"a", "h", "leaf"}; !reflect.DeepEqual(g.TestDeps["a"], want) {
		t.Errorf("test deps of a = %v, want %v: the suffix is removed and a package of the module only", g.TestDeps["a"], want)
	}
	if want := (Line{Deps: []string{"leaf"}}); !reflect.DeepEqual(g.Packages["a"], want) {
		t.Errorf("line of a = %+v, want %+v: the recompiled copies of a are not the package line", g.Packages["a"], want)
	}
	if want := []string{"cmd/tool"}; len(g.TestDeps["cmd/tool"]) != 0 || !reflect.DeepEqual(keysOf(g.Packages, "cmd/tool"), want) {
		t.Errorf("a package with no test file keeps its package line only: lines %v test deps %v", g.Packages, g.TestDeps)
	}
	if want := []string{"my file.txt", "sub/*.json"}; !reflect.DeepEqual(g.Packages["t"].Patterns, want) {
		t.Errorf("patterns of t = %q, want %q: a quoted pattern keeps its space", g.Packages["t"].Patterns, want)
	}
	if want := []string{"w.json", "x.json"}; !reflect.DeepEqual(g.Packages["t"].TestPatterns, want) {
		t.Errorf("test patterns of t = %q, want %q", g.Packages["t"].TestPatterns, want)
	}
}

func keysOf(m map[string]Line, key string) []string {
	if _, ok := m[key]; ok {
		return []string{key}
	}
	return nil
}

func TestParseGraph_AFindsABrokenPackageWithItsAbsentImportInItsDeps(t *testing.T) {
	t.Parallel()

	g, err := ParseGraph(strings.NewReader(graphListing), graphModule)

	if err != nil {
		t.Fatalf("ParseGraph: %v", err)
	}
	if want := []string{"e", "gone"}; !reflect.DeepEqual(g.TestDeps["e"], want) {
		t.Errorf("test deps of e = %v, want %v", g.TestDeps["e"], want)
	}
	sel := Select(Input{Changed: changes("go/gone/gone.go"), Graph: g})
	if !reflect.DeepEqual(reasonsOf(sel)["e"], []string{ReasonImporter}) {
		t.Errorf("selection = %v, want e as importer of the deleted package gone", reasonsOf(sel))
	}
}

func TestParseGraph_ALineThatCannotBeParsedIsAnError(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"not json":       "ex.com/m/a|ex.com/m/b\n",
		"truncated":      `{"ImportPath":"ex.com/m/a","Deps":["ex.`,
		"wrong type":     `{"ImportPath":"ex.com/m/a","Deps":"ex.com/m/b"}`,
		"no import path": `{"Deps":["ex.com/m/b"]}`,
	} {
		if _, err := ParseGraph(strings.NewReader(text), graphModule); err == nil {
			t.Errorf("%s: ParseGraph returned no error", name)
		}
	}
}
