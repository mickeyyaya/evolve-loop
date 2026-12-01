package runnerroute

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
)

func TestClassify_SendsAPortablePackageToLinuxAndADarwinSetPackageToTheMac(t *testing.T) {
	t.Parallel()
	s := Sets{Darwin: map[string]bool{"cmd/evolve": true}}
	if got := Classify("internal/ciparity", s); got != (Decision{Package: "internal/ciparity", Route: RouteLinux, Rule: RulePortable}) {
		t.Errorf("portable = %+v", got)
	}
	if got := Classify("cmd/evolve", s); got != (Decision{Package: "cmd/evolve", Route: RouteMac, Rule: RuleDarwinSet}) {
		t.Errorf("darwin set = %+v", got)
	}
}

func TestClassify_RoutesEveryDirectoryOfAParsedSetFileToTheMac(t *testing.T) {
	t.Parallel()
	data := []byte("# header\n\n./cmd/evolve\n  ./internal/core  \n./internal/bridge\n")
	set, err := covchanged.ParsePackageSet(data)
	if err != nil {
		t.Fatal(err)
	}
	s := Sets{Darwin: set}
	for dir := range set {
		if got := Classify(dir, s); got.Route != RouteMac || got.Rule != RuleDarwinSet {
			t.Errorf("Classify(%q) = %+v, want mac darwin_set", dir, got)
		}
	}
	if len(set) != 3 {
		t.Errorf("parsed %d directories, want 3", len(set))
	}
}

func TestClassify_RoutesASplitWithItsTarget(t *testing.T) {
	t.Parallel()
	s := Sets{
		Darwin: map[string]bool{"internal/phases/ship": true},
		Splits: map[string]string{
			"internal/phases/ship/shiptest": "internal/phases/ship",
			"internal/x/xtest":              "internal/x",
		},
	}
	if got := Classify("internal/phases/ship/shiptest", s); got.Route != RouteMac || got.Rule != RuleSplitOfMac {
		t.Errorf("split of a darwin package = %+v, want mac split_of_mac", got)
	}
	if got := Classify("internal/x/xtest", s); got.Route != RouteLinux || got.Rule != RulePortable {
		t.Errorf("split of a portable package = %+v, want linux portable", got)
	}
}

func TestClassify_ChecksTheDarwinSetBeforeTheSplitRule(t *testing.T) {
	t.Parallel()
	s := Sets{
		Darwin: map[string]bool{"internal/a/atest": true},
		Splits: map[string]string{"internal/a/atest": "internal/a"},
	}
	if got := Classify("internal/a/atest", s); got.Rule != RuleDarwinSet {
		t.Errorf("rule = %q, want darwin_set", got.Rule)
	}
}

func TestPackageImportsOnlyTheStandardLibrary(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, imp := range parsed.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
				t.Errorf("%s imports %s, which is not the standard library", file, path)
			}
		}
	}
	if checked == 0 {
		t.Fatalf("no non-test file found in %s", mustGetwd(t))
	}
}

func mustGetwd(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSummarize_CountsPackagesRunsAndUnavailableLinesAndSumsEachRun(t *testing.T) {
	t.Parallel()
	s := Sets{Darwin: map[string]bool{"cmd/m1": true, "cmd/m2": true, "cmd/never": true, "cmd/zeta": true, "cmd/alpha": true, "cmd/mid": true, "cmd/h": true, "cmd/c": true, "cmd/y": true, "cmd/b": true, "cmd/q": true, "cmd/d": true}}
	runs := map[string][]Usage{
		"cmd/m1":     {{CPUSeconds: 10, WallSeconds: 5}},
		"cmd/m2":     {{CPUSeconds: 20, WallSeconds: 7}},
		"internal/a": {{CPUSeconds: 3, WallSeconds: 2}, {CPUSeconds: 4, WallSeconds: 1}},
		"internal/b": {{CPUSeconds: 5, WallSeconds: 3}, {Unavailable: true, WallSeconds: 1}},
	}
	var decisions []Decision
	for pkg := range runs {
		decisions = append(decisions, Classify(pkg, s))
	}
	got := Summarize(decisions, runs, s)
	want := Share{
		Packages:    map[Route]int{RouteMac: 2, RouteLinux: 2},
		Runs:        map[Route]int{RouteMac: 2, RouteLinux: 4},
		CPU:         map[Route]float64{RouteMac: 30, RouteLinux: 12},
		Wall:        map[Route]float64{RouteMac: 12, RouteLinux: 7},
		Unavailable: map[Route]int{RouteMac: 0, RouteLinux: 1},
		Absent:      []string{"cmd/alpha", "cmd/b", "cmd/c", "cmd/d", "cmd/h", "cmd/mid", "cmd/never", "cmd/q", "cmd/y", "cmd/zeta"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summarize = %+v\nwant %+v", got, want)
	}
}

func TestRoutes_ListsEveryRouteAndReturnsACopy(t *testing.T) {
	t.Parallel()
	got := Routes()
	if !reflect.DeepEqual(got, []Route{RouteMac, RouteLinux}) {
		t.Fatalf("Routes() = %v, want mac then linux", got)
	}
	got[0] = "x"
	if Routes()[0] != RouteMac {
		t.Error("Routes() must return a fresh slice")
	}
}

func TestSummarize_ZeroFillsEveryRouteOfRoutes(t *testing.T) {
	t.Parallel()
	got := Summarize(nil, nil, Sets{})
	for _, r := range Routes() {
		if _, ok := got.Wall[r]; !ok {
			t.Errorf("route %s missing from Wall", r)
		}
	}
}

func TestSummarize_SkipsADecisionWithNoRun(t *testing.T) {
	t.Parallel()
	s := Sets{}
	got := Summarize([]Decision{Classify("internal/idle", s)}, map[string][]Usage{}, s)
	if got.Packages[RouteLinux] != 0 || got.Runs[RouteLinux] != 0 {
		t.Errorf("packages %v runs %v, want a package with no run left out", got.Packages, got.Runs)
	}
}

func TestSummarize_ReportsEmptyAbsentAsANonNilSlice(t *testing.T) {
	t.Parallel()
	got := Summarize(nil, nil, Sets{})
	if got.Absent == nil || len(got.Absent) != 0 {
		t.Errorf("Absent = %#v, want an empty non-nil slice", got.Absent)
	}
}

func TestShare_CPUShareDividesTheRouteByTheTotal(t *testing.T) {
	t.Parallel()
	share := Share{CPU: map[Route]float64{RouteMac: 25, RouteLinux: 75}}
	if got := share.CPUShare(RouteLinux); got != 0.75 {
		t.Errorf("linux share = %v, want 0.75", got)
	}
	if got := (Share{}).CPUShare(RouteLinux); got != 0 {
		t.Errorf("empty share = %v, want 0", got)
	}
}
