//go:build acs

package cycle2688

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const gccmdPackage = "./internal/cli/gccmd"

var (
	buildOnce   sync.Once
	builtBinary string
	buildOutput string
	buildCode   int
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-cycle2688-")
		if err != nil {
			buildCode = -1
			buildOutput = err.Error()
			return
		}
		builtBinary = filepath.Join(dir, "evolve")
		stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", builtBinary, "./cmd/evolve")
		buildCode = code
		buildOutput = stdout + stderr
	})
	if buildCode != 0 {
		t.Fatalf("go build ./cmd/evolve exit %d\n%s", buildCode, acsassert.OutputTail(buildOutput, 40))
	}
	return builtBinary
}

func mainDir(t *testing.T) string {
	return filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
}

func gccmdDir(t *testing.T) string {
	return filepath.Join(acsassert.GoModuleDir(t), "internal", "cli", "gccmd")
}

func parseDir(t *testing.T, dir string, keep func(name string) bool) map[string]*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	files := map[string]*ast.File{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || !keep(e.Name()) {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		files[e.Name()] = file
	}
	return files
}

func production(name string) bool { return !strings.HasSuffix(name, "_test.go") }

func testFile(name string) bool { return strings.HasSuffix(name, "_test.go") }

func gcGroupFile(name string) bool {
	return name == "cmd_gc.go" || name == "cmd_gc_test.go" || strings.HasPrefix(name, "cmd_gc_")
}

func gcProductionFilesInMain(t *testing.T) []string {
	t.Helper()
	var names []string
	for name := range parseDir(t, mainDir(t), func(n string) bool { return production(n) && gcGroupFile(n) }) {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func selectors(file *ast.File, pkg string) []*ast.SelectorExpr {
	var found []*ast.SelectorExpr
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				found = append(found, sel)
			}
		}
		return true
	})
	return found
}

func gccmdRunCall(file *ast.File, handler string) *ast.CallExpr {
	var call *ast.CallExpr
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != handler {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "gccmd" {
					call = c
				}
			}
			return true
		})
	}
	return call
}

func requireGccmdMoved(t *testing.T) {
	t.Helper()
	if len(parseDir(t, gccmdDir(t), production)) == 0 {
		t.Fatalf("RED: %s has no production file, so the gc verb group has not moved", gccmdPackage)
	}
}

func TestC2688_001_TestGcCmdRunPassesInTheNewPackage(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPackage,
		Pattern: "^TestGcCmdRun$",
		Names:   []string{"TestGcCmdRun"},
	})
}

func TestC2688_002_OnlyTheShimRemainsAmongTheNonTestGcFilesOfMain(t *testing.T) {
	got := gcProductionFilesInMain(t)
	if !slices.Equal(got, []string{"cmd_gc.go"}) {
		t.Fatalf("non-test cmd_gc*.go files in go/cmd/evolve = %v, want exactly [cmd_gc.go]", got)
	}
	path := filepath.Join(mainDir(t), "cmd_gc.go")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(source), "\n"); lines > 40 {
		t.Errorf("cmd_gc.go has %d lines; a shim is a thin hand-over, not the verb group", lines)
	}
	if file := parseDir(t, mainDir(t), func(n string) bool { return n == "cmd_gc.go" })["cmd_gc.go"]; len(selectors(file, "gccmd")) == 0 {
		t.Error("cmd_gc.go never calls into the gccmd package")
	}
}

func TestC2688_003_TheGcRegistryVerbReachesGccmdThroughTheShimWithAWiredDepsValue(t *testing.T) {
	registry := parseDir(t, mainDir(t), func(n string) bool { return n == "registry.go" })["registry.go"]
	handler := ""
	ast.Inspect(registry, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		verb, run := "", ""
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			key, _ := kv.Key.(*ast.Ident)
			if key == nil {
				continue
			}
			switch v := kv.Value.(type) {
			case *ast.BasicLit:
				if key.Name == "Name" {
					verb = strings.Trim(v.Value, `"`)
				}
			case *ast.Ident:
				if key.Name == "Run" {
					run = v.Name
				}
			}
		}
		if verb == "gc" {
			handler = run
		}
		return true
	})
	if handler == "" {
		t.Fatal("registry.go has no handler for verb gc")
	}
	shim := parseDir(t, mainDir(t), func(n string) bool { return n == "cmd_gc.go" })["cmd_gc.go"]
	call := gccmdRunCall(shim, handler)
	if call == nil {
		t.Fatalf("registry verb gc runs %s, which does not call gccmd.Run in cmd_gc.go", handler)
	}
	if lit, ok := call.Args[len(call.Args)-1].(*ast.CompositeLit); ok && len(lit.Elts) == 0 {
		t.Errorf("%s passes an empty gccmd.Deps to gccmd.Run: the Deps seam is unwired", handler)
	}
}

func TestC2688_004_GcBehavesTheSameThroughTheProductionBinary(t *testing.T) {
	absentRoot := filepath.Join(t.TempDir(), "absent-root")
	emptyRoot := t.TempDir()
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"an undefined flag is a usage error", []string{"gc", "--bogus"}, 10, "", "flag provided but not defined: -bogus"},
		{"an unknown only scope is refused", []string{"gc", "--only", "nonsense"}, 10, "", `evolve gc: unknown --only scope "nonsense" (valid: cache, salvage)`},
		{"a mutating run without a root is refused", []string{"gc"}, 1, "", "evolve gc: mutating run refused: --project-root must be explicitly set"},
		{"check refuses an operand", []string{"gc", "check", "extra"}, 10, "", `evolve gc check: unexpected argument "extra"`},
		{"check with an undefined flag prints the check usage", []string{"gc", "check", "--bogus"}, 10, "", "Usage of evolve gc check:"},
		{"check of a root that is no repository fails through the injected helpers", []string{"gc", "check", "--project-root", emptyRoot}, 1, "", "evolve gc check: "},
		{"a dry salvage sweep reports through the injected writers", []string{"gc", "--dry-run", "--only", "salvage", "--project-root", emptyRoot}, 0, "evolve gc --dry-run: 0 salvage bundle(s) listed", ""},
		{"the json result goes through the injected verb printer", []string{"gc", "--dry-run", "--json", "--only", "salvage", "--project-root", emptyRoot}, 0, `"schema":"evolve.gc/1"`, ""},
		{"a root that does not exist is resolved by the injected root helper", []string{"gc", "--dry-run", "--only", "salvage", "--project-root", absentRoot}, 0, "evolve gc --dry-run: ", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), c.args...)
			if code < 0 {
				t.Fatalf("evolve %v did not start: %v", c.args, err)
			}
			if code != c.wantCode {
				t.Errorf("evolve %v: exit %d, want %d\nstdout:\n%s\nstderr:\n%s", c.args, code, c.wantCode, acsassert.OutputTail(stdout, 8), acsassert.OutputTail(stderr, 12))
			}
			if !strings.Contains(stdout, c.wantStdout) {
				t.Errorf("evolve %v: stdout lacks %q:\n%s", c.args, c.wantStdout, acsassert.OutputTail(stdout, 8))
			}
			if !strings.Contains(stderr, c.wantStderr) {
				t.Errorf("evolve %v: stderr lacks %q:\n%s", c.args, c.wantStderr, acsassert.OutputTail(stderr, 12))
			}
		})
	}
}

func exportedNames(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	for _, file := range parseDir(t, dir, production) {
		ast.FileExports(file)
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names = append(names, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						names = append(names, s.Name.Name)
					case *ast.ValueSpec:
						for _, id := range s.Names {
							names = append(names, id.Name)
						}
					}
				}
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func TestC2688_005_TheNewPackageIsEnrolledInTheApicoverGateAndNamesEveryExport(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	enforce, err := os.ReadFile(filepath.Join(moduleDir, ".apicover-enforce"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Split(string(enforce), "\n"), gccmdPackage) {
		t.Errorf("go/.apicover-enforce has no line %q", gccmdPackage)
	}
	exported := exportedNames(t, gccmdDir(t))
	for _, want := range []string{"Deps", "Run"} {
		if !slices.Contains(exported, want) {
			t.Errorf("gccmd does not export %q", want)
		}
	}
	named, err := os.ReadFile(filepath.Join(gccmdDir(t), "apicover_named_test.go"))
	if err != nil {
		t.Fatalf("gccmd has no apicover_named_test.go: %v", err)
	}
	for _, symbol := range exported {
		if !strings.Contains(string(named), symbol) {
			t.Errorf("apicover_named_test.go does not name the exported symbol %q", symbol)
		}
	}
	note := filepath.Join(moduleDir, "..", "docs", "architecture", "packages", "internal-cli-gccmd.md")
	if !acsassert.PathExists(note) {
		t.Errorf("the package note %s is missing", note)
	}
}

func TestC2688_006_TheMovedGcCodeLeavesNoDeadCopyInMain(t *testing.T) {
	defined := map[string]bool{}
	for _, file := range parseDir(t, mainDir(t), production) {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					defined[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						defined[s.Name.Name] = true
					case *ast.ValueSpec:
						for _, id := range s.Names {
							defined[id.Name] = true
						}
					}
				}
			}
		}
	}
	for _, name := range []string{
		"runGCCheck", "runGCCheckWith", "gcRun", "gcPlan", "takeGCLease", "liveRunDirs", "gcScopes",
		"gcScopeNames", "gcResult", "resolveGCProjectRoot", "gcWorktreeItemLabel", "gcLeaseFile",
	} {
		if defined[name] {
			t.Errorf("package main still defines %s", name)
		}
	}
}

func TestC2688_007_EveryTestOfTheMovedFilesIsKeptInMainOrInTheNewPackage(t *testing.T) {
	have := map[string]bool{}
	for _, dir := range []string{mainDir(t), gccmdDir(t)} {
		for _, file := range parseDir(t, dir, testFile) {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
					have[fn.Name.Name] = true
				}
			}
		}
	}
	want := strings.Fields(movedTestNames)
	var missing []string
	for _, name := range want {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("%d of %d tests of the moved gc files exist in neither go/cmd/evolve nor go/internal/cli/gccmd: %v", len(missing), len(want), missing)
	}
}

func TestC2688_008_TheTestPackagesCompileAfterTheMove(t *testing.T) {
	for _, pkg := range []string{gccmdPackage, "./cmd/evolve"} {
		stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-tags", "integration", "-count=1", "-run", "^$", pkg)
		if err != nil && code < 0 {
			t.Fatalf("go test did not start: %v", err)
		}
		if code != 0 {
			t.Errorf("go test -tags integration -run ^$ %s exit %d: a test file still uses a symbol that moved\n%s", pkg, code, acsassert.OutputTail(stdout+stderr, 20))
		}
	}
}

func TestC2688_009_TheSourcePathPinsNoLongerNameTheMovedGcFiles(t *testing.T) {
	requireGccmdMoved(t)
	pins := []string{"TestUnobservedLedgerRootsArePinned", "TestInboxCenterlessRootsArePinned"}
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-v", "-run", "^("+strings.Join(pins, "|")+")$", "./cmd/evolve")
	if err != nil && code < 0 {
		t.Fatalf("go test did not start: %v", err)
	}
	if code != 0 {
		t.Errorf("the source-path pin tests exit %d: a pin still names a cmd_gc file that left main, or misses its new home\n%s", code, acsassert.OutputTail(stdout+stderr, 30))
	}
	for _, pin := range pins {
		if !strings.Contains(stdout, "--- PASS: "+pin+" ") {
			t.Errorf("%s did not run and pass", pin)
		}
	}
}

func TestC2688_010_TheShimFillsEveryFieldOfTheGccmdDepsStruct(t *testing.T) {
	var fields []string
	for _, file := range parseDir(t, gccmdDir(t), production) {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Name != "Deps" {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, f := range st.Fields.List {
						for _, id := range f.Names {
							fields = append(fields, id.Name)
						}
					}
				}
			}
		}
	}
	if len(fields) == 0 {
		t.Fatal("gccmd declares no Deps struct with named fields")
	}
	shim := parseDir(t, mainDir(t), func(n string) bool { return n == "cmd_gc.go" })["cmd_gc.go"]
	var literal *ast.CompositeLit
	ast.Inspect(shim, func(n ast.Node) bool {
		if lit, ok := n.(*ast.CompositeLit); ok {
			if sel, ok := lit.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Deps" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "gccmd" {
					literal = lit
				}
			}
		}
		return true
	})
	if literal == nil {
		t.Fatal("cmd_gc.go builds no gccmd.Deps literal")
	}
	set := map[string]bool{}
	for _, elt := range literal.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok {
				if id, isNil := kv.Value.(*ast.Ident); isNil && id.Name == "nil" {
					continue
				}
				set[key.Name] = true
			}
		}
	}
	for _, field := range fields {
		if !set[field] {
			t.Errorf("the gccmd.Deps literal in cmd_gc.go leaves field %s unset or nil: the seam is unwired", field)
		}
	}
}

func TestC2688_011_EveryInboxWriterOfTheMovedCodeIsEnrolledInTheKnownClassContract(t *testing.T) {
	requireGccmdMoved(t)
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./cmd/evolve",
		Pattern: "^TestInboxWriters_EveryAutofiledItemCarriesAKnownClass$",
		Names:   []string{"TestInboxWriters_EveryAutofiledItemCarriesAKnownClass"},
	})
}

func TestC2688_012_NoFlowCodeOfTheMovedGroupNamesACliFamily(t *testing.T) {
	requireGccmdMoved(t)
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/guards",
		Pattern: "^TestFlowCodeNamesNoFamily$",
		Names:   []string{"TestFlowCodeNamesNoFamily"},
	})
}

func TestC2688_013_TheFourTestsThatTheFirstBuildDroppedExistReachTheMidWaveSeamAndPass(t *testing.T) {
	requireGccmdMoved(t)
	type pin struct {
		name   string
		callee []string
	}
	pins := []pin{
		{"TestProductionSentinelPorts_TheReleaseRunsTheCacheScopeUnderTheGCLease", []string{"productionSentinelPorts"}},
		{"TestMidWave_FreedAndTheBackoffFollowTheMinimumVolumeNotTheRoot", []string{"midWaveRunOver", "productionSentinelPorts"}},
		{"TestMidWaveRunOver_ReadsFreeDiskThroughTheSentinelReader", []string{"midWaveRunOver", "productionSentinelPorts"}},
		{"TestGCDispatchTreeSnapshot_WarnsOncePerDispatchOnUnreadableDirAndCachesDirectLookup", nil},
	}
	homes := []struct{ dir, pkg string }{{mainDir(t), "./cmd/evolve"}, {gccmdDir(t), gccmdPackage}}
	for _, p := range pins {
		var pkg string
		var body *ast.FuncDecl
		for _, home := range homes {
			for _, file := range parseDir(t, home.dir, testFile) {
				for _, decl := range file.Decls {
					if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == p.name {
						pkg, body = home.pkg, fn
					}
				}
			}
		}
		if body == nil {
			t.Errorf("%s exists in neither go/cmd/evolve nor go/internal/cli/gccmd", p.name)
			continue
		}
		if len(p.callee) > 0 {
			reached := false
			ast.Inspect(body.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains(p.callee, id.Name) {
					reached = true
				}
				return true
			})
			if !reached {
				t.Errorf("%s never calls %v: it does not drive the production mid-wave wiring of cmd_loop_sentinel.go", p.name, p.callee)
			}
		}
		stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-v", "-run", "^"+p.name+"$", pkg)
		if err != nil && code < 0 {
			t.Fatalf("go test did not start: %v", err)
		}
		if code != 0 || !strings.Contains(stdout, "--- PASS: "+p.name+" ") {
			t.Errorf("%s exit %d in %s: it did not run and pass\n%s", p.name, code, pkg, acsassert.OutputTail(stdout+stderr, 15))
		}
	}
}

func TestC2688_014_NoCliPackageStoresDepsInAProcessGlobalWithGccmdPresent(t *testing.T) {
	requireGccmdMoved(t)
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/cli/landcmd",
		Pattern: "^TestNoCLIPackageStoresDepsInAProcessGlobal$",
		Names:   []string{"TestNoCLIPackageStoresDepsInAProcessGlobal"},
	})
}

func mentionsDeps(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && strings.HasSuffix(strings.ToLower(id.Name), "deps") {
			found = true
		}
		return !found
	})
	return found
}

func TestC2688_015_GccmdHoldsNoPackageLevelVariableThatCarriesDeps(t *testing.T) {
	requireGccmdMoved(t)
	var offenders []string
	for name, file := range parseDir(t, gccmdDir(t), production) {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				value := spec.(*ast.ValueSpec)
				carries := value.Type != nil && mentionsDeps(value.Type)
				for _, v := range value.Values {
					carries = carries || mentionsDeps(v)
				}
				if carries {
					for _, id := range value.Names {
						offenders = append(offenders, name+":"+id.Name)
					}
				}
			}
		}
	}
	slices.Sort(offenders)
	if len(offenders) > 0 {
		t.Errorf("gccmd keeps Deps in a package-level variable, so two runs in one process share it: %v", offenders)
	}
}

func TestC2688_016_TwoOverlappingGcRunsEachUseTheirOwnDeps(t *testing.T) {
	requireGccmdMoved(t)
	emptyRoot := t.TempDir()
	type run struct {
		entered chan struct{}
		release chan struct{}
		done    chan struct{}
		stdout  strings.Builder
		code    int
	}
	start := func(tag string) *run {
		r := &run{entered: make(chan struct{}), release: make(chan struct{}), done: make(chan struct{})}
		deps := gccmd.Deps{
			TempRoot: t.TempDir(),
			Getwd: func() (string, error) {
				close(r.entered)
				<-r.release
				return emptyRoot, nil
			},
			PrintVerbJSON: func(_ string, _ any, stdout, _ io.Writer) int {
				fmt.Fprint(stdout, tag)
				return 0
			},
		}
		go func() {
			defer close(r.done)
			r.code = gccmd.Run([]string{"--dry-run", "--json", "--only", "salvage"}, nil, &r.stdout, io.Discard, deps)
		}()
		<-r.entered
		return r
	}
	first := start("first-deps")
	second := start("second-deps")
	close(first.release)
	<-first.done
	close(second.release)
	<-second.done
	for _, c := range []struct {
		r   *run
		tag string
	}{{first, "first-deps"}, {second, "second-deps"}} {
		if c.r.code != 0 {
			t.Errorf("%s run exit %d, want 0", c.tag, c.r.code)
		}
		if got := c.r.stdout.String(); got != c.tag {
			t.Errorf("the run given %s printed %q: it used the Deps of an overlapping run", c.tag, got)
		}
	}
}

const movedTestNames = `
TestBranchSweep_HookNeverDeletesANonCycleBranch
TestBranchSweep_OperatorDryRunPlansTheDeletesAndMutatesNothing
TestBranchSweep_OperatorRunDeletesALandedBranchAfterAVerifiedBundle
TestBranchSweep_OperatorRunKeepsABranchWhenItsBundleCannotBeWritten
TestBranchSweep_OperatorRunKeepsAFreshUnlandedBranchAndMain
TestCacheScope_AnUnresolvableRootAndAFailedCacheStepEachExitOne
TestCacheTrimFreeBytes_ALargeFloorNeverWrapsToASmallerOne
TestDevWorktreeGCOptions_AnUnreadableCallerDirectoryFailsClosed
TestDevWorktreeGCOptions_CarriesThePolicyTheCallerAndTheRealSeams
TestDevWorktreeGCOptions_TheWiredMergedPullRequestLookupKeepsOnlyTheMergedHeadsOfEachBranch
TestDevWorktreeGCOptions_TheWiredMergedPullRequestLookupSaysUnavailableWithoutGh
TestDevWorktreeGCOptions_TheWiredMergedPullRequestLookupSurfacesAFailingGh
TestDevWorktreeGCOptions_TheWiredPullRequestHeadLookupReadsTheHeadsFromGh
TestDevWorktreeGCOptions_TheWiredPullRequestHeadLookupSaysUnavailableWithoutGh
TestDevWorktreeGCOptions_TheWiredPullRequestHeadLookupSurfacesAFailingGh
TestDiskSignals_ATempDirThatIsTheProjectRootIsCheckedOnce
TestDiskSignals_NameTheBreachedLevelAndStateTheFloor
TestDispatchLogTTLDays_AnUnparseablePolicyUsesTheDefaultCatalog
TestGC_ABranchFlaggedWithAndThenWithoutItsWorktreeMintsOneInboxItem
TestGC_TheEnforceHookAndTheOperatorRunKeepTheLedgerEvidenceStore
TestGCCheckpointLabel
TestGCContinuations_ADryRunReleasesNothing
TestGCContinuations_AnUnreadableStateOrRegistryFailsTheStep
TestGCContinuations_AReleaseOrWorktreeListFaultFailsTheStep
TestGCContinuations_KeepsADirtyWorktreeAndNamesTheReason
TestGCContinuations_ReleasesAnEntryOlderThanThePolicyAgeAndKeepsANewerOne
TestGCContinuations_TheAgeBoundaryAndAnUnboundLaneStay
TestGCCycleProcesses_AListFailureIsAnError
TestGCCycleProcesses_ASignalFailureIsAnErrorAndTheProcessIsNotCountedReaped
TestGCCycleProcesses_NamesTheOrphanAndSignalsItOnlyOnARealRun
TestGCDevItemLine_ASkippedTreeSaysSkipped
TestGCDevItemLine_NamesTheVerbTheBranchAndTheIdleDays
TestGCDispatchProcesses_AFailedListingSkipsTheSweepAndFails
TestGCDispatchProcesses_ApplyStopsOnlyTheProvenProcesses
TestGCDispatchProcesses_DryRunListsAndSignalsNothing
TestGCDispatchProcesses_ReadsThePersistedTreeOfADeadDispatch
TestGCDispatchTreeSnapshot_WarnsOncePerDispatchOnUnreadableDirAndCachesDirectLookup
TestGCFlagCountSuffix
TestGCGoCache_AHostWithoutGoHasNoCacheToTrimWhileAnUnusableCacheFailsTheStep
TestGCGoCache_ARemoveFailureIsReportedAndFailsTheStep
TestGCGoCache_UsesRemoveAllForExecutableDirsAndSparesHeldOnes
TestGCGoCacheDir_ACancelledContextIsAnError
TestGCGoCacheDir_ResolvesOrRefusesTheCache
TestGCNewRunKillSignalsOnlyTheProcessItIsGiven
TestGCPipelineTemp_ARemoveFailureIsReportedAndFailsTheStep
TestGCPipelineTemp_ZeroOrNegativeTTLIsOff
TestGCProject_AMutatingRunWithoutARootIsRefused
TestGCProject_AnUnparseablePolicyWarnsAndSweepsWithTheZeroPolicy
TestGCProject_AStepAfterASpentReaperDeadlineStillRuns
TestGCProject_RefusesAnUnresolvedRootAndWarnsOnABadPolicy
TestGCRecordedTree_ACorruptTreeWarnsAndLeavesOnlyTheTagProof
TestGCRemoteSweep_ADryRunReportsAtShadowEvenWhenPolicyEnforcesAndCallsNoDelete
TestGCRemoteSweep_AFailedBundleFailsTheRunAndKeepsTheBranch
TestGCRemoteSweep_AFailedRemoteDeleteFailsTheProjectRun
TestGCRemoteSweep_AnUnsetPolicyStaysAtShadowAndDeletesNothing
TestGCRemoteSweep_APlanFailureWarnsAndDoesNotFailTheRun
TestGCRemoteSweep_EnforceAppliesTheDeleteAfterTheBundle
TestGCReportDiskFree_ReportsTheNetChangeOrAnUnreadablePath
TestGCReportDispatchReap_AnErrorOrASurvivorFailsTheSweep
TestGCRun_SalvageScopeStopsWhenTheProjectRootCannotBeResolved
TestGCRunDevWorktrees_ABudgetThatEndsMidApplyWarnsNamesTheTreeAndIsNotAFailure
TestGCRunDevWorktrees_AnArchiveRefusalIsReportedAsAFailure
TestGCRunDevWorktrees_APlanFailureAndAnUnjudgedTreeAreFailures
TestGCRunDevWorktrees_ASlowProcessListWarnsArchivesNothingAndIsNotAFailure
TestGCRunDevWorktrees_ASpentBudgetDefersTheArchiveOfTheTreesItJudged
TestGCRunDevWorktrees_ASweepOutsideAHubIsSkippedWithItsReason
TestGCRunDevWorktrees_ATreeCutByTheSweepBudgetIsSkippedWithAWarnAndIsNotAFailure
TestGCRunDevWorktrees_TheSweepBudgetIsIndependentOfTheReaperDeadline
TestGCRunDirs_ADiscoveryOrPlanFailureIsReported
TestGCRunFileRepeatedFlags_ReportsFilingAndFailure
TestGCRunFlagCounts_DryRunTouchesNothingAndAFailureIsReported
TestGCSessions_ADryRunNamesTheOrphanOnARealServerAndKillsNothing
TestGCSessions_ReportsEveryReapedSessionAndFailsOnAnError
TestGCSize_RendersGigabytesWithTwoDecimals
TestGCSockets_ADryRunNamesADeadSocketAndLeavesItInPlace
TestGCSockets_ADryRunNamesEveryDeadOwnerTestServerAndNeverALiveOne
TestGCSockets_AnApplyStopsEveryDeadOwnerTestServerAndSparesALiveOne
TestGCSockets_ReportsEveryReapedSocketAndFailsOnAnError
TestGCStep_GivesTheStepItsOwnLiveDeadline
TestGCStep_ReturnsTheStepResultAndEndsItsContext
TestGCWorktrees_AGitFailureFailsThePlan
TestGCWorktrees_APlanFailureFailsTheStep
TestGhOpenPRUpdates
TestGhStderr_OnlyAnExitErrorCarriesIt
TestMidWaveRunOver_ReadsFreeDiskThroughTheSentinelReader
TestMidWave_FreedAndTheBackoffFollowTheMinimumVolumeNotTheRoot
TestParseOpenPRUpdates
TestPipelineTemp_SparesAHeldArtifactAndNamesARemoveError
TestProductionSentinelPorts_TheReleaseRunsTheCacheScopeUnderTheGCLease
TestResolveGCProjectRoot_AnUnreadableCwdSkipsTheDryRunSweep
TestResolveGCProjectRoot_ExplicitValueIgnoresDryRunFlag
TestResolveGCProjectRoot_FallsBackToCwdOnDryRun
TestResolveGCProjectRoot_PassesThroughExplicitValue
TestResolveGCProjectRoot_RefusesEmptyMutatingRun
TestRunDevWorktreeGC_AnUnwritableWorkspaceIsReportedByThePublisher
TestRunDevWorktreeGC_PublishesThePlanAndNeverArchivesEvenUnderEnforce
TestRunDevWorktreeGC_QuietCasesAndFailures
TestRunGC_ABadFlagIsAUsageError
TestRunGC_AnEmptySeatSessionRootPolicyNamesTheDefaultRootInTheReport
TestRunGC_AnOpenPullRequestKeepsAnIdleDevWorktree
TestRunGC_AnUnreadableSeatDirectoryProjectsIsReportedOnStderr
TestRunGC_AnUnreadableSeatSessionRootIsReportedOnStderr
TestRunGC_APolicyThatDoesNotLoadReleasesNoBinding
TestRunGC_AppliesTheRunDirRetentionLadder
TestRunGC_ARunDirRetentionCannotDeleteFailsTheRun
TestRunGC_AScanTestCacheThatCannotBeListedFailsTheRunLoudly
TestRunGC_DryRunLandsADevWorktreeByItsMergedPullRequestTipAndNotAfterALaterCommit
TestRunGC_DryRunListsEachDevWorktreeWithItsReasonAndDaysIdleAndMutatesNothing
TestRunGC_DryRunLiveRunGuard
TestRunGC_DryRunPreviewsTheSeatSessionSweepAndRemovesNothing
TestRunGC_DryRunPrintsWorkspacePlanAndMutatesNothing
TestRunGC_DryRunWarnsWhenTheCurrentLoopLogStaysOverItsCap
TestRunGC_ExplicitRunAppliesWorkspaceSweep
TestRunGC_ExplicitRunArchivesAnIdleDirtyDevWorktreeAndPrintsHowToRestoreIt
TestRunGC_ExplicitRunPreservesUnmergedBranch
TestRunGC_KeepsTheSeatSessionFolderOfALiveWorktreeAndOfALiveSession
TestRunGC_LogsEachDeletedBranchWithItsHead
TestRunGC_MutatingRunRefusesWithoutProjectRoot
TestRunGC_OnlyCacheDryRunTrimsNothing
TestRunGC_OnlyCacheTrimsWhileDiskFreeIsUnderTheFloor
TestRunGC_OnlyCacheWithoutFloorTrimsStaleEntriesAndKeepsFreshOnes
TestRunGC_OnlyRefusesAnUnknownScopeBeforeAnySweep
TestRunGC_OnlyRefusesMalformedScopes
TestRunGC_OnlySalvageDryRunListsTheRepackAndChangesNothing
TestRunGC_OnlySalvageJSONNamesTheScope
TestRunGC_OnlySalvageRefusesWithoutOriginMain
TestRunGC_OnlySalvageRepacksTheBundleAndASecondRunFindsNothingToDo
TestRunGC_OnlySalvageReportsAnApplyFailureAndExitsOne
TestRunGC_ReapsStalePipelineTempArtifactsPastThePolicyTTL
TestRunGC_RemovesOnlyEmptyClaimDirsOfStaleCycles
TestRunGC_RemovesTheSeatSessionFolderOfARemovedWorktreeAndReportsTheSpace
TestRunGC_ReportsAClaimDirItCannotRemoveOrAnInboxItCannotRead
TestRunGC_ReportsFreeDiskBeforeAndAfterARealRunOnly
TestRunGC_TerminatesAnOrphanLeftRunningInAClosedOutCycleTree
TestRunGC_TheContinuationStepReadsThePolicyAge
TestRunGC_TheScanTestCacheSizeCapComesFromPolicy
TestRunGC_TheSeatSessionSweepIsOffWhenNoTTLIsSet
TestRunGC_TrimsGoBuildCacheEntriesUnusedPastThePolicyTTL
TestRunGC_TrimsTheGoBuildCacheToItsCapLeastRecentlyUsedFirst
TestRunGC_TrimsTheScanTestCachePastItsTTLAndPreviewsFirst
TestRunGC_WarnsWhenEntriesInUseKeepTheCacheOverItsCap
TestRunGC_WithoutAPolicyTTLOnlyTheDefaultCapAppliesAndASmallCacheIsLeftAlone
TestRunGC_WithoutGhTheDryRunListsTheTreeWithANoteAndTheRealRunRefusesIt
TestRunGCCheck_CLIModesAndErrors
TestRunGCHook_AnUnreadablePolicyWarnsAndRunsTheShadowDefault
TestRunGCHook_EnforceSealsLedgerBeyondKeep
TestRunGCHook_LogsEachDeletedBranchWithItsHeadUnderEnforce
TestRunGCHook_ShadowNeverSeals
TestRunGCHook_WarnsWhenTheCurrentLoopLogStaysOverItsCap
TestRunRunDirGC_ADiscoveryOrPlanFailureIsAWarning
TestRunRunDirGC_AFailedEnforceApplyIsAWarning
TestSealLedgerGC_ASmallLedgerIsLeftAloneAndAFailedSealIsAWarning
`
