//go:build acs

package cycle2789

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	_ "github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/rusage"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	codeComposedVerify = "HOST_COMPOSED_VERIFY"
	codeTestRusage     = "HOST_TEST_RUSAGE"
	codeScanTally      = "SHIP_SCAN_SHADOW_TALLY"
)

var passLine = regexp.MustCompile(`(?m)^\s*--- PASS: (Test\S+)`)

var failLine = regexp.MustCompile(`(?m)^\s*--- FAIL: `)

var wavePlaneOrigin = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func signalLine(second, pid int, kind, code string, fields map[string]string) string {
	line := map[string]any{
		"ts":   wavePlaneOrigin.Add(time.Duration(second) * time.Second).Format(time.RFC3339),
		"pid":  pid,
		"kind": kind,
		"code": code,
	}
	if fields != nil {
		line["fields"] = fields
	}
	raw, err := json.Marshal(line)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func composedVerifyLine(second int, site, outcome string, ms int) string {
	return signalLine(second, 11, "loop.warning", codeComposedVerify, map[string]string{
		"site": site, "ms": strconv.Itoa(ms), "outcome": outcome, "carried": strconv.FormatBool(outcome == "green"),
		"gates": "", "causes": "", "attribution_ms": "0",
	})
}

func rusageLine(second int, source, step string, wallMS int, userS, sysS, peakMB float64, usage string) string {
	return signalLine(second, 11, "loop.warning", codeTestRusage, map[string]string{
		"source": source, "step": step, "wall_ms": strconv.Itoa(wallMS),
		"user_s": strconv.FormatFloat(userS, 'f', -1, 64), "sys_s": strconv.FormatFloat(sysS, 'f', -1, 64),
		"peak_rss_mb": strconv.FormatFloat(peakMB, 'f', -1, 64), "exit": "0", "usage": usage,
	})
}

func tallyLine(second int, gate string, packages, tags, handListed, impure, unknown int) string {
	return signalLine(second, 11, "ship.warning", codeScanTally, map[string]string{
		"gate": gate, "packages": strconv.Itoa(packages), "uncacheable": strconv.Itoa(tags + handListed + impure + unknown),
		"uncacheable_tags": strconv.Itoa(tags), "uncacheable_hand_listed": strconv.Itoa(handListed),
		"uncacheable_impure": strconv.Itoa(impure), "uncacheable_unknown": strconv.Itoa(unknown),
	})
}

func writeRunDirs(t *testing.T, cycles map[int][]string) string {
	t.Helper()
	evolveDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(evolveDir, "runs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for id, lines := range cycles {
		dir := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", id))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(dir, "signals.ndjson"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return evolveDir
}

func baseReport(t *testing.T, evolveDir string) map[string]any {
	t.Helper()
	base, err := lanetime.BaseOf(evolveDir, 0, 0)
	if err != nil {
		t.Fatalf("lanetime.BaseOf: %v", err)
	}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func measure(t *testing.T, doc map[string]any, name string) map[string]any {
	t.Helper()
	m, ok := doc[name].(map[string]any)
	if !ok {
		keys := make([]string, 0, len(doc))
		for k := range doc {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("RED: the base report has no %q measure; keys %v", name, keys)
	}
	return m
}

func wantNumber(t *testing.T, m map[string]any, key string, want float64) {
	t.Helper()
	got, ok := m[key].(float64)
	if !ok || math.Abs(got-want) > 1e-9 {
		t.Errorf("RED: %s = %v, want %v", key, m[key], want)
	}
}

func wantNull(t *testing.T, m map[string]any, key string) {
	t.Helper()
	v, present := m[key]
	if !present || v != nil {
		t.Errorf("RED: %s = %v (present %v), want an explicit null, never 0", key, v, present)
	}
}

func TestC2789_001_ShipWindowGrantAndReleaseCarryUTCTimeAndCycleIntoTheWaveWait(t *testing.T) {
	evolveDir := t.TempDir()
	runDir := filepath.Join(evolveDir, "runs", "cycle-7")
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	tickingNow := func() time.Time {
		at := clock.Now()
		clock.Advance(time.Second)
		return at
	}
	center := signalcenter.New(signalcenter.WithClock(tickingNow))
	center.Subscribe(center.NDJSONSink(func(int) string { return filepath.Join(runDir, "signals.ndjson") }))
	holder := core.ShipWindowSignal{Cycle: 7, RunID: "run-7", Origin: "enterShipWindow", Holder: shipwindow.HolderShip}
	var granted shipwindow.Acquired
	opts := shipwindow.Options{
		Now: tickingNow, Ticker: beats.Ticker, Alive: func(int) bool { return true },
		OnAcquired: func(a shipwindow.Acquired) { granted = a; center.Emit(holder.Acquired(a)) },
		OnReleased: func(r shipwindow.Released) { center.Emit(holder.Released(r)) },
	}
	lease, err := shipwindow.Acquire(context.Background(), evolveDir, opts)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	if err := lease.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	center.Flush()

	raw, err := os.ReadFile(filepath.Join(runDir, "signals.ndjson"))
	if err != nil {
		t.Fatalf("no signal file written: %v", err)
	}
	seen := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
	for sc.Scan() {
		var line struct {
			TS    string `json:"ts"`
			Cycle int    `json:"cycle"`
			Code  string `json:"code"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatal(err)
		}
		if line.Code != "SHIP_WINDOW_ACQUIRED" && line.Code != "SHIP_WINDOW_RELEASED" {
			continue
		}
		at, perr := time.Parse(time.RFC3339Nano, line.TS)
		if perr != nil || at.Location() != time.UTC || !strings.HasSuffix(line.TS, "Z") || line.Cycle != 7 {
			t.Errorf("signal %s ts %q cycle %d, want a UTC time and cycle 7", line.Code, line.TS, line.Cycle)
		}
		seen[line.Code] = true
	}
	if len(seen) != 2 {
		t.Fatalf("signals seen %v, want one acquisition and one release", seen)
	}
	ship := measure(t, baseReport(t, evolveDir), "ship_window")
	wantNumber(t, ship, "wait_total_s", granted.Wait.Seconds())
	if granted.Wait <= 0 {
		t.Fatalf("probe wait %v is not positive; the probe proves nothing", granted.Wait)
	}
}

func TestC2789_002_ComposedVerifyBasePutsPIntAsRedOverGreenPlusRedAndTimesEachVerify(t *testing.T) {
	var lines []string
	for i := 1; i <= 17; i++ {
		outcome := "green"
		if i%4 == 0 {
			outcome = "red"
		}
		lines = append(lines, composedVerifyLine(i, "identity", outcome, i*1000))
	}
	reds := 0
	for _, l := range lines {
		if strings.Contains(l, `"outcome":"red"`) {
			reds++
		}
	}
	if reds != 4 {
		t.Fatalf("fixture has %d reds, want 4", reds)
	}
	doc := baseReport(t, writeRunDirs(t, map[int][]string{1: lines[:9], 2: lines[9:]}))

	cv := measure(t, doc, "composed_verify")
	wantNumber(t, cv, "n_t", 17)
	wantNumber(t, cv, "n_pint", 17)
	wantNumber(t, cv, "p_int", 4.0/17.0)
	wantNumber(t, cv, "t_p50_s", 9)
	wantNumber(t, cv, "t_p90_s", 16)
}

func TestC2789_003_ComposedVerifyBaseGivesNullWhenNoVerifyRan(t *testing.T) {
	quiet := []string{signalLine(1, 11, "phase.dispatched", "", nil)}
	doc := baseReport(t, writeRunDirs(t, map[int][]string{1: quiet}))

	cv := measure(t, doc, "composed_verify")
	wantNumber(t, cv, "n_t", 0)
	wantNumber(t, cv, "n_pint", 0)
	wantNull(t, cv, "p_int")
	wantNull(t, cv, "t_p50_s")
}

func TestC2789_004_ComposedVerifyBaseKeepsTheTwoSitesApartInTheirTimes(t *testing.T) {
	lines := []string{
		composedVerifyLine(1, "identity", "green", 10000),
		composedVerifyLine(2, "scoped", "green", 30000),
	}
	doc := baseReport(t, writeRunDirs(t, map[int][]string{1: lines}))

	bySite, ok := measure(t, doc, "composed_verify")["t_by_site"].(map[string]any)
	if !ok {
		t.Fatalf("RED: composed_verify has no t_by_site map")
	}
	for site, want := range map[string]float64{"identity": 10, "scoped": 30} {
		entry, ok := bySite[site].(map[string]any)
		if !ok {
			t.Errorf("RED: t_by_site lacks %q", site)
			continue
		}
		wantNumber(t, entry, "n", 1)
		wantNumber(t, entry, "t_p50_s", want)
	}
}

func TestC2789_005_FloorBaseSumsCPUSecondsAndTakesPeakRSSOfBuildFloorSteps(t *testing.T) {
	lines := []string{
		rusageLine(1, "build-floor", "cover", 10000, 2.0, 0.5, 300.5, "measured"),
		rusageLine(2, "build-floor", "selfcheck", 5000, 1.0, 0.25, 150, "measured"),
		rusageLine(3, "build-floor", "pack", 20000, 3.0, 0.25, 512.25, "measured"),
	}
	doc := baseReport(t, writeRunDirs(t, map[int][]string{1: lines}))

	floor := measure(t, doc, "floor")
	wantNumber(t, floor, "cpu_total_s", 7.0)
	wantNumber(t, floor, "peak_rss_max_mb", 512.25)
	steps, ok := floor["by_step"].(map[string]any)
	if !ok {
		t.Fatalf("RED: floor has no by_step map")
	}
	cover, ok := steps["cover"].(map[string]any)
	if !ok {
		t.Fatalf("RED: by_step lacks cover")
	}
	wantNumber(t, cover, "n", 1)
	wantNumber(t, cover, "cpu_s", 2.5)
	wantNumber(t, cover, "wall_s", 10)
}

func TestC2789_006_FloorBaseKeepsScanUnavailableAndEmptyCasesOutOfTheFloorCPU(t *testing.T) {
	lines := []string{
		rusageLine(1, "build-floor", "cover", 10000, 2.0, 0.5, 300, "measured"),
		rusageLine(2, "ship-scan", "pack", 60000, 100, 20, 900, "measured"),
		rusageLine(3, "build-floor", "pack", 4000, 0, 0, 0, "unavailable"),
	}
	doc := baseReport(t, writeRunDirs(t, map[int][]string{1: lines}))

	floor := measure(t, doc, "floor")
	wantNumber(t, floor, "cpu_total_s", 2.5)
	wantNumber(t, floor, "peak_rss_max_mb", 300)
	wantNumber(t, floor, "unavailable", 1)
	scan := measure(t, doc, "scan")
	wantNumber(t, scan, "cpu_total_s", 120)
	wantNumber(t, scan, "peak_rss_max_mb", 900)

	empty := baseReport(t, writeRunDirs(t, map[int][]string{1: {signalLine(1, 11, "phase.dispatched", "", nil)}}))
	wantNull(t, measure(t, empty, "floor"), "cpu_total_s")
	wantNull(t, measure(t, empty, "floor"), "peak_rss_max_mb")
}

func TestC2789_007_CacheBaseStoresTheMissReasonsOfEachGateApart(t *testing.T) {
	cycles := map[int][]string{
		1: {tallyLine(1, "build-floor", 5, 2, 1, 1, 1), tallyLine(2, "ship", 80, 4, 3, 60, 1)},
		2: {tallyLine(1, "build-floor", 3, 0, 0, 3, 0)},
	}
	doc := baseReport(t, writeRunDirs(t, cycles))

	byGate, ok := measure(t, doc, "cache")["by_gate"].(map[string]any)
	if !ok {
		t.Fatalf("RED: cache has no by_gate map")
	}
	want := map[string]map[string]float64{
		"build-floor": {"packages": 8, "uncacheable": 8, "tags": 2, "hand_listed": 1, "impure": 4, "unknown": 1},
		"ship":        {"packages": 80, "uncacheable": 68, "tags": 4, "hand_listed": 3, "impure": 60, "unknown": 1},
	}
	for gate, fields := range want {
		entry, ok := byGate[gate].(map[string]any)
		if !ok {
			t.Errorf("RED: by_gate lacks %q", gate)
			continue
		}
		for key, value := range fields {
			wantNumber(t, entry, key, value)
		}
	}
}

func TestC2789_008_TheThreeNewSignalCodesAreRegisteredUnderTheirModules(t *testing.T) {
	want := map[string]signalcenter.Module{
		codeComposedVerify: signalcenter.ModuleHost,
		codeTestRusage:     signalcenter.ModuleHost,
		codeScanTally:      signalcenter.ModuleShip,
	}
	for code, module := range want {
		got, ok := signalcenter.IsRegistered(signalcenter.Code(code))
		if !ok || got != module {
			t.Errorf("RED: %s registered %v under module %q, want module %q", code, ok, got, module)
		}
	}
}

func goTestCounts(t *testing.T, pkg, runPattern string) (passed []string, failed bool, out string) {
	t.Helper()
	goDir := acsassert.GoModuleDir(t)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-v", "-timeout", "10m", "-run", runPattern, pkg)
	out = stdout + stderr
	for _, m := range passLine.FindAllStringSubmatch(out, -1) {
		passed = append(passed, m[1])
	}
	return passed, code != 0 || failLine.MatchString(out), out
}

func requireNamedTests(t *testing.T, pkg, prefix string, atLeast int) {
	t.Helper()
	passed, failed, out := goTestCounts(t, pkg, "^"+prefix)
	if failed {
		t.Fatalf("go test %s -run ^%s failed:\n%s", pkg, prefix, acsassert.OutputTail(out, 25))
	}
	named := 0
	for _, name := range passed {
		if strings.HasPrefix(name, prefix) {
			named++
		}
	}
	if named < atLeast {
		t.Errorf("RED: %s has %d passing %s* result(s), want at least %d (no tests to run means the production caller is unproven)", pkg, named, prefix, atLeast)
	}
}

func TestC2789_009_EachPathOfTheComposedVerifyEmitsOneTimedOutcomeFromItsProductionCaller(t *testing.T) {
	requireNamedTests(t, internalPkg("core"), "TestT0ComposedVerify_", 6)
}

func TestC2789_010_TheRusageHookRecordsCPUSecondsAndPeakRSSOfARealChildAndReportsNoneForNoProcess(t *testing.T) {
	if _, measured := rusage.Of(nil); measured {
		t.Errorf("RED: rusage.Of(nil) reports a measurement for no process")
	}
	goDir := acsassert.GoModuleDir(t)
	hook := filepath.Join(t.TempDir(), "testrusage")
	if out, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", "build", "-o", hook, "./cmd/testrusage"); err != nil || code != 0 {
		t.Fatalf("go build ./cmd/testrusage exit=%d err=%v\n%s%s", code, err, out, errOut)
	}
	records := filepath.Join(t.TempDir(), "records.ndjson")
	t.Setenv("TESTRUSAGE_OUT", records)
	_, _, code, _ := acsassert.SubprocessOutput(hook, "sh", "-c", "i=0; while [ $i -lt 30000 ]; do i=$((i+1)); done; exit 3")
	if code != 3 {
		t.Fatalf("the hook must pass the exit code 3 of the child through, got code=%d", code)
	}
	raw, err := os.ReadFile(records)
	if err != nil {
		t.Fatalf("RED: the hook wrote no record: %v", err)
	}
	var rec struct {
		UserS     float64 `json:"user_s"`
		SystemS   float64 `json:"system_s"`
		PeakRSSMB float64 `json:"peak_rss_mb"`
		ExitCode  int     `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &rec); err != nil {
		t.Fatalf("RED: the hook record is not one JSON line: %v\n%s", err, raw)
	}
	if rec.UserS+rec.SystemS <= 0 {
		t.Errorf("RED: CPU-seconds of a busy child = %v, want above zero", rec.UserS+rec.SystemS)
	}
	if rec.PeakRSSMB <= 0 {
		t.Errorf("RED: peak RSS of a child = %v MB, want above zero", rec.PeakRSSMB)
	}
	if rec.ExitCode != 3 {
		t.Errorf("RED: the record holds exit_code %d, want 3", rec.ExitCode)
	}
}

func TestC2789_011_TheFloorRecorderStoresOneMissReasonForEachPackageOfTheFloor(t *testing.T) {
	requireNamedTests(t, internalPkg("phases/ship"), "TestT0CacheReason_", 5)
}

type t0Scan struct {
	defined    map[string]bool
	violations []string
}

var t0Codes = []string{codeComposedVerify, codeTestRusage, codeScanTally}

func t0Allowed(rel string) bool {
	return strings.HasPrefix(rel, "internal/lanetime/") || strings.HasPrefix(rel, "cmd/evolve/cmd_wave_latency")
}

func scanT0Readers(t *testing.T, root string) t0Scan {
	t.Helper()
	files := goSourceFiles(t, root)
	fset := token.NewFileSet()
	parsed := map[string]*ast.File{}
	names := map[string]bool{"CodeHostComposedVerify": true, "CodeHostTestRusage": true, "CodeScanShadowTally": true}
	scan := t0Scan{defined: map[string]bool{}}
	for _, rel := range files {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		parsed[rel] = f
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok {
				return true
			}
			for i, v := range spec.Values {
				if lit, ok := v.(*ast.BasicLit); ok && i < len(spec.Names) && isT0Literal(lit) {
					names[spec.Names[i].Name] = true
					scan.defined[strings.Trim(lit.Value, "\"")] = true
				}
			}
			return true
		})
	}
	for _, rel := range files {
		if t0Allowed(rel) {
			continue
		}
		var stack []ast.Node
		ast.Inspect(parsed[rel], func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			stack = append(stack, n)
			if mentionsT0(n, names) && !t0ContextAllowed(stack) {
				scan.violations = append(scan.violations, fmt.Sprintf("%s:%d", rel, fset.Position(n.Pos()).Line))
			}
			return true
		})
	}
	return scan
}

func isT0Literal(lit *ast.BasicLit) bool {
	if lit.Kind != token.STRING {
		return false
	}
	return slicesContains(t0Codes, strings.Trim(lit.Value, "\""))
}

func slicesContains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func mentionsT0(n ast.Node, names map[string]bool) bool {
	switch v := n.(type) {
	case *ast.BasicLit:
		return isT0Literal(v)
	case *ast.Ident:
		return names[v.Name]
	}
	return false
}

func t0ContextAllowed(stack []ast.Node) bool {
	for i := len(stack) - 2; i >= 0; i-- {
		switch p := stack[i].(type) {
		case *ast.ValueSpec:
			return true
		case *ast.CallExpr:
			if calleeName(p.Fun) == "RegisterCode" {
				return true
			}
		case *ast.KeyValueExpr:
			if key, ok := p.Key.(*ast.Ident); ok && key.Name == "Code" {
				return true
			}
			return false
		case *ast.SelectorExpr:
			continue
		default:
			return false
		}
	}
	return false
}

func calleeName(fn ast.Expr) string {
	switch f := fn.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func goSourceFiles(t *testing.T, root string) []string {
	t.Helper()
	files, err := acsassert.WalkModule(root, func(rel string) bool {
		return strings.HasSuffix(rel, ".go") && !strings.HasSuffix(rel, "_test.go") &&
			!strings.HasPrefix(rel, "acs/") && !strings.Contains(rel, "/testdata/") && !strings.HasPrefix(rel, "testdata/")
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestC2789_012_NoGateAdmissionOrShipDecisionReadsTheNewSignalsAndTheGuardCatchesASeededReader(t *testing.T) {
	seeded := t.TempDir()
	reader := "package decide\n\nimport \"x/signalcenter\"\n\nconst CodeHostComposedVerify signalcenter.Code = \"" + codeComposedVerify + "\"\n\nfunc admit(e signalcenter.Event) bool { return e.Code == CodeHostComposedVerify }\n"
	if err := os.WriteFile(filepath.Join(seeded, "decide.go"), []byte(reader), 0o644); err != nil {
		t.Fatal(err)
	}
	if probe := scanT0Readers(t, seeded); len(probe.violations) != 1 {
		t.Fatalf("the guard reports %v on a seeded decision reader, want exactly one violation", probe.violations)
	}

	goDir := acsassert.GoModuleDir(t)
	scan := scanT0Readers(t, goDir)
	for _, code := range t0Codes {
		if !scan.defined[code] {
			t.Errorf("RED: no const defines %s in non-test source, so the signal does not exist", code)
		}
	}
	if len(scan.violations) > 0 {
		t.Errorf("a non-reader file reads a T0 code at %v; only the const, RegisterCode and an Event Code value may name it", scan.violations)
	}
}

func internalPkg(name string) string { return "./internal/" + name }

var rusageSeams = []string{"WithScope", "Emit", "ScopeFrom"}

type seamScan struct {
	declared map[string]bool
	callers  map[string][]string
}

func scanRusageSeams(t *testing.T, root string) seamScan {
	t.Helper()
	scan := seamScan{declared: map[string]bool{}, callers: map[string][]string{}}
	fset := token.NewFileSet()
	for _, rel := range goSourceFiles(t, root) {
		f, err := parser.ParseFile(fset, filepath.Join(root, rel), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		if strings.HasPrefix(rel, "internal/rusage/") || filepath.Base(filepath.Dir(rel)) == "rusage" {
			for _, decl := range f.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && slicesContains(rusageSeams, fn.Name.Name) {
					scan.declared[fn.Name.Name] = true
				}
			}
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, isIdent := sel.X.(*ast.Ident)
			if isIdent && pkg.Name == "rusage" && slicesContains(rusageSeams, sel.Sel.Name) {
				scan.callers[sel.Sel.Name] = append(scan.callers[sel.Sel.Name], fmt.Sprintf("%s:%d", rel, fset.Position(sel.Pos()).Line))
			}
			return true
		})
	}
	return scan
}

func TestC2789_013_EachRusageSeamHasAProductionCallerOrIsGone(t *testing.T) {
	seeded := t.TempDir()
	if err := os.MkdirAll(filepath.Join(seeded, "internal", "rusage"), 0o755); err != nil {
		t.Fatal(err)
	}
	declares := "package rusage\n\nfunc WithScope() {}\n\nfunc Emit() {}\n"
	if err := os.WriteFile(filepath.Join(seeded, "internal", "rusage", "rusage.go"), []byte(declares), 0o644); err != nil {
		t.Fatal(err)
	}
	if probe := scanRusageSeams(t, seeded); !probe.declared["Emit"] || !probe.declared["WithScope"] || len(probe.callers) != 0 {
		t.Fatalf("the scanner reads declared=%v callers=%v on a package with no caller, want both declared and no caller", probe.declared, probe.callers)
	}
	caller := "package floor\n\nimport \"x/rusage\"\n\nfunc run() { rusage.Emit() }\n"
	if err := os.WriteFile(filepath.Join(seeded, "floor.go"), []byte(caller), 0o644); err != nil {
		t.Fatal(err)
	}
	if probe := scanRusageSeams(t, seeded); len(probe.callers["Emit"]) != 1 {
		t.Fatalf("the scanner reads callers=%v on a seeded caller, want exactly one Emit caller", probe.callers)
	}

	scan := scanRusageSeams(t, acsassert.GoModuleDir(t))
	for _, name := range rusageSeams {
		if scan.declared[name] && len(scan.callers[name]) == 0 {
			t.Errorf("RED: rusage.%s is declared in non-test source and no production file calls it, so the floor and scan CPU lines are never written in a real wave", name)
		}
	}
}

func explanationLimitations(t *testing.T, root string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, "docs", "explain", "builds", "cycle-2789-*.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("want exactly one cycle-2789 explanation document, got %v (err %v)", matches, err)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	start := strings.Index(body, "## Limitations")
	if start < 0 {
		return ""
	}
	section := body[start+len("## Limitations"):]
	if next := strings.Index(section, "\n## "); next >= 0 {
		section = section[:next]
	}
	return section
}

// acs-predicate: config-check
func TestC2789_014_TheExplanationLimitationsNameHostTestRusageWhileNothingEmitsIt(t *testing.T) {
	root := acsassert.RepoRoot(t)
	scan := scanRusageSeams(t, acsassert.GoModuleDir(t))
	if len(scan.callers["Emit"]) > 0 {
		return
	}
	limitations := explanationLimitations(t, root)
	if !strings.Contains(limitations, codeTestRusage) {
		t.Errorf("RED: no production file calls rusage.Emit, so a real wave writes no %s line, and the Limitations section of the explanation document does not say so", codeTestRusage)
	}
}

func TestC2789_015_ScopeFromIsGoneWhenNothingCanSetAScope(t *testing.T) {
	seeded := t.TempDir()
	if err := os.MkdirAll(filepath.Join(seeded, "internal", "rusage"), 0o755); err != nil {
		t.Fatal(err)
	}
	readerOnly := "package rusage\n\nfunc ScopeFrom() {}\n"
	if err := os.WriteFile(filepath.Join(seeded, "internal", "rusage", "rusage.go"), []byte(readerOnly), 0o644); err != nil {
		t.Fatal(err)
	}
	if probe := scanRusageSeams(t, seeded); !probe.declared["ScopeFrom"] || probe.declared["WithScope"] {
		t.Fatalf("the scanner reads declared=%v on a package that declares only ScopeFrom", probe.declared)
	}

	scan := scanRusageSeams(t, acsassert.GoModuleDir(t))
	if scan.declared["ScopeFrom"] && !scan.declared["WithScope"] {
		t.Errorf("RED: rusage.ScopeFrom is declared and rusage.WithScope is gone, so the read returns no scope on every path; delete the reader with the setter (read at %v)", scan.callers["ScopeFrom"])
	}
}
