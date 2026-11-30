//go:build acs

package cycle2723

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	toolImportPath = "github.com/mickeyyaya/evolve-loop/go/cmd/testlatency"
	modulePrefix   = "github.com/mickeyyaya/evolve-loop/go/"
	ratchetRel     = ".test-latency.json"
	marginKey      = "min_timeout_margin"
	hostPackage    = "cmd/evolve"
	darwinTimeout  = 30 * time.Minute
	requiredMargin = 10 * time.Minute
	goodWall       = 1200
)

var toolDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "testlatency-c2723-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	toolDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type builtTool struct {
	path string
	err  error
}

var buildTool = sync.OnceValue(func() builtTool {
	out := filepath.Join(toolDir, "testlatency")
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "build", "-o", out, toolImportPath)
	if err != nil || code != 0 {
		return builtTool{err: fmt.Errorf("go build exited %d: %v\n%s", code, err, acsassert.OutputTail(stdout+stderr, 30))}
	}
	return builtTool{path: out}
})

func requireTool(t *testing.T) string {
	t.Helper()
	built := buildTool()
	if built.err != nil {
		t.Fatalf("RED: %v", built.err)
	}
	return built.path
}

type outcome struct {
	code           int
	stdout, stderr string
}

func (o outcome) all() string { return o.stdout + o.stderr }

func shell(t *testing.T, dir, script string, env ...string) outcome {
	t.Helper()
	var exports strings.Builder
	for _, assignment := range env {
		exports.WriteString("export " + assignment + "; ")
	}
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(dir, "sh", "-c", exports.String()+script)
	if err != nil && (code < 0 || errors.Is(err, acsassert.ErrSubprocessBound)) {
		t.Fatalf("running the gate: %v", err)
	}
	return outcome{code: code, stdout: stdout, stderr: stderr}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	body, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path, body, 0o644)
	}
	if err != nil {
		t.Fatalf("writing %s: %v", filepath.Base(path), err)
	}
}

func writeRun(t *testing.T, dir string, wall float64) {
	t.Helper()
	writeEvents(t, dir, packagePass(hostPackage, wall))
}

func writeEvents(t *testing.T, dir string, events ...string) {
	t.Helper()
	usage := fmt.Sprintf(`{"package":%q,"wall_s":%v,"user_s":1,"system_s":1,"exit_code":0}`+"\n", hostPackage, goodWall)
	for file, body := range map[string]string{"test-integration.json": strings.Join(events, "\n") + "\n", "test-rusage.ndjson": usage} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func packagePass(pkg string, wall float64) string {
	return fmt.Sprintf(`{"Action":"pass","Package":%q,"Elapsed":%v}`, modulePrefix+pkg, wall)
}

func testPass(pkg, name string, secs float64) string {
	return fmt.Sprintf(`{"Action":"pass","Package":%q,"Test":%q,"Elapsed":%v}`, modulePrefix+pkg, name, secs)
}

func ratchetWith(extra map[string]any) map[string]any {
	body := map[string]any{"packages": map[string]any{hostPackage: map[string]any{"class": "medium", "p90": 5000.0}}}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func gate(t *testing.T, dir, timeout string) outcome {
	t.Helper()
	script := fmt.Sprintf("exec %q -ratchet %s -rusage test-rusage.ndjson -test-timeout %s < test-integration.json", requireTool(t), ratchetRel, timeout)
	return shell(t, dir, script)
}

func gateOf(t *testing.T, ratchet map[string]any, wall float64, timeout string) outcome {
	t.Helper()
	return gateOverEvents(t, ratchet, timeout, packagePass(hostPackage, wall))
}

func gateOverEvents(t *testing.T, ratchet map[string]any, timeout string, events ...string) outcome {
	t.Helper()
	dir := t.TempDir()
	writeJSON(t, filepath.Join(dir, ratchetRel), ratchet)
	writeEvents(t, dir, events...)
	return gate(t, dir, timeout)
}

func marginFor(goos, value string) map[string]any {
	return ratchetWith(map[string]any{marginKey: map[string]string{goos: value}})
}

func TestC2723_001_ABelowThresholdMarginFailsTheRatchetGateAndNamesThePackage(t *testing.T) {
	got := gateOf(t, marginFor(runtime.GOOS, "10m"), 1300, "30m")
	if got.code != 1 {
		t.Fatalf("RED: cmd/evolve at 1300s of a 1800s timeout leaves 500s of margin, under the 600s the data holds: exit %d, want 1\n%s", got.code, acsassert.OutputTail(got.all(), 8))
	}
	if !strings.HasPrefix(strings.TrimSpace(got.stderr), hostPackage) || !strings.Contains(got.stderr, "margin") {
		t.Errorf("RED: the failure must name %s and the margin\n%s", hostPackage, got.stderr)
	}
}

func TestC2723_002_TheThresholdIsDataDrivenAndExactAtTheBoundary(t *testing.T) {
	cases := []struct {
		label   string
		ratchet map[string]any
		wall    float64
		want    int
	}{
		{"margin exactly at the threshold", marginFor(runtime.GOOS, "10m"), goodWall, 0},
		{"one second under the threshold", marginFor(runtime.GOOS, "10m"), goodWall + 1, 1},
		{"a lower threshold in the data lets the same wall pass", marginFor(runtime.GOOS, "5m"), 1300, 0},
		{"a higher threshold in the data fails a wall that passed", marginFor(runtime.GOOS, "15m"), goodWall, 1},
		{"a threshold held only for another OS leaves this OS ungated", marginFor("plan9", "10m"), 1700, 0},
		{"no threshold in the data leaves the gate as it was", ratchetWith(nil), 1700, 0},
	}
	for _, c := range cases {
		got := gateOf(t, c.ratchet, c.wall, "30m")
		if got.code != c.want {
			t.Errorf("RED: %s: exit %d, want %d\n%s", c.label, got.code, c.want, acsassert.OutputTail(got.all(), 6))
		}
	}
}

func TestC2723_003_TheMacOSCIStepFailsTheJobWhenTheCommittedThresholdIsBroken(t *testing.T) {
	root := acsassert.RepoRoot(t)
	committed := committedMargins(t, root)
	darwin, ok := committed["darwin"]
	if !ok {
		t.Fatalf("RED: %s holds no darwin entry under %q", filepath.Join("go", ratchetRel), marginKey)
	}
	if darwin < requiredMargin {
		t.Fatalf("RED: the committed darwin margin is %s, want at least %s", darwin, requiredMargin)
	}
	out, errOut, code, err := acsassert.SubprocessOutput("make", "-s", "-C", filepath.Join(root, "go"), "print-test-timeout-darwin")
	timeout := strings.TrimSpace(out)
	if err != nil || code != 0 || timeout == "" {
		t.Fatalf("make print-test-timeout-darwin exited %d: %v\n%s", code, err, errOut)
	}
	command := macOSRatchetCommand(t, root, timeout)
	for _, c := range []struct {
		wall float64
		want int
	}{{goodWall, 0}, {goodWall + 1, 1}} {
		dir := t.TempDir()
		writeJSON(t, filepath.Join(dir, ratchetRel), committedAsHostOS(t, root))
		writeRun(t, dir, c.wall)
		got := shell(t, dir, command, "GITHUB_STEP_SUMMARY="+filepath.Join(dir, "summary.md"))
		if got.code != c.want {
			t.Errorf("RED: the macOS ratchet step with cmd/evolve at %vs of %s: exit %d, want %d\n%s", c.wall, timeout, got.code, c.want, acsassert.OutputTail(got.all(), 6))
		}
	}
}

func TestC2723_004_NoTimeoutOrRatchetNumberIsRaised(t *testing.T) {
	root := acsassert.RepoRoot(t)
	out, _, code, err := acsassert.SubprocessOutput("make", "-s", "-C", filepath.Join(root, "go"), "print-test-timeout-darwin")
	if err != nil || code != 0 {
		t.Fatalf("make print-test-timeout-darwin exited %d: %v", code, err)
	}
	if got, perr := time.ParseDuration(strings.TrimSpace(out)); perr != nil || got > darwinTimeout {
		t.Errorf("RED: the darwin go test timeout is %q, want at most %s", strings.TrimSpace(out), darwinTimeout)
	}
	base := ratchetPackages(t, gitShow(t, root, "HEAD:go/"+ratchetRel))
	headBody, err := os.ReadFile(filepath.Join(root, "go", ratchetRel))
	if err != nil {
		t.Fatal(err)
	}
	head := ratchetPackages(t, string(headBody))
	for name, was := range base {
		now, kept := head[name]
		if !kept {
			continue
		}
		if now.P90 > was.P90 {
			t.Errorf("RED: %s p90 rose from %v to %v", name, was.P90, now.P90)
		}
		for goos, cpu := range now.CPU {
			if prior, seeded := was.CPU[goos]; seeded && cpu > prior {
				t.Errorf("RED: %s %s cpu baseline rose from %v to %v", name, goos, prior, cpu)
			}
		}
	}
}

func TestC2723_005_AMalformedThresholdIsRefusedNamingTheKey(t *testing.T) {
	for _, bad := range []string{"soon", "0s", "-5m", ""} {
		got := gateOf(t, marginFor(runtime.GOOS, bad), goodWall, "30m")
		if got.code != 2 || !strings.Contains(got.stderr, marginKey) {
			t.Errorf("RED: threshold %q: exit %d, stderr %q, want exit 2 naming %s", bad, got.code, got.stderr, marginKey)
		}
	}
}

func TestC2723_006_ABreachNamesTheSlowestTestsOfTheBreachingPackageSlowestFirst(t *testing.T) {
	const otherPackage = "internal/core"
	got := gateOverEvents(t, marginFor(runtime.GOOS, "10m"), "30m",
		testPass(hostPackage, "TestFourthSlowest", 100),
		testPass(hostPackage, "TestSlowest", 400),
		testPass(hostPackage, "TestSlowest/a_subtest", 399),
		testPass(hostPackage, "TestSecondSlowest", 300),
		testPass(hostPackage, "TestThirdSlowest", 200),
		testPass(otherPackage, "TestSlowOfAnotherPackage", 90),
		packagePass(otherPackage, 100),
		packagePass(hostPackage, 1300))
	if got.code != 1 {
		t.Fatalf("RED: %s at 1300s of 1800s must fail the gate: exit %d\n%s", hostPackage, got.code, acsassert.OutputTail(got.all(), 8))
	}
	at := func(name string) int { return strings.Index(got.stderr, name) }
	first, second, third := at("TestSlowest"), at("TestSecondSlowest"), at("TestThirdSlowest")
	if first < 0 || second < first || third < second {
		t.Errorf("RED: the failure must name the three slowest top-level tests of %s, slowest first\n%s", hostPackage, got.stderr)
	}
	for _, unwanted := range []string{"TestFourthSlowest", "TestSlowOfAnotherPackage", "a_subtest"} {
		if strings.Contains(got.stderr, unwanted) {
			t.Errorf("RED: the failure must not name %s\n%s", unwanted, got.stderr)
		}
	}
}

func TestC2723_007_ABreachWithNoTestEventsStillFailsNamingThePackageAndTheMargin(t *testing.T) {
	got := gateOverEvents(t, marginFor(runtime.GOOS, "10m"), "30m", packagePass(hostPackage, 1300))
	if got.code != 1 || !strings.HasPrefix(strings.TrimSpace(got.stderr), hostPackage) || !strings.Contains(got.stderr, "margin") {
		t.Errorf("a breach with no test events: exit %d, want 1 naming %s and the margin\n%s", got.code, hostPackage, got.stderr)
	}
}

func TestC2723_008_TheMarginReportListsEveryCompletePackageAndFlagsOnlyTheLowOnes(t *testing.T) {
	const otherPackage = "internal/core"
	dir := t.TempDir()
	writeEvents(t, dir, packagePass(otherPackage, 1000), packagePass(hostPackage, 1500))
	got := shell(t, dir, fmt.Sprintf("exec %q -timeout-margin 30m < test-integration.json", requireTool(t)))
	if got.code != 0 {
		t.Fatalf("the margin report exited %d\n%s", got.code, acsassert.OutputTail(got.all(), 6))
	}
	rowOf := func(pkg string) string {
		for _, line := range strings.Split(got.stdout, "\n") {
			if strings.HasPrefix(line, "| "+pkg+" |") && strings.Count(line, "|") >= 6 && strings.Contains(line, "1800.00") {
				return line
			}
		}
		return ""
	}
	if row := rowOf(hostPackage); row == "" || !strings.Contains(row, "LOW") {
		t.Errorf("RED: %s at 1500s of 1800s needs a margin row flagged LOW\n%s", hostPackage, got.stdout)
	}
	if row := rowOf(otherPackage); row == "" || strings.Contains(row, "LOW") {
		t.Errorf("RED: %s at 1000s of 1800s needs a margin row without LOW, the gate judges every package\n%s", otherPackage, got.stdout)
	}
}

func TestC2723_009_TheMutantHarnessStaysOutOfTheDarwinSetAndOutOfTheCmdEvolveTestBinary(t *testing.T) {
	root := acsassert.RepoRoot(t)
	goDir := filepath.Join(root, "go")
	setOut, setErr, code, err := acsassert.SubprocessOutputIn(goDir, "go", "run", "./cmd/darwinset")
	if err != nil || code != 0 {
		t.Fatalf("darwinset exited %d: %v\n%s", code, err, setErr)
	}
	for _, want := range []string{"./cmd/evolve", "./cmd/testlatency"} {
		if !strings.Contains(setOut, want+"\n") {
			t.Errorf("the darwin set must still hold %s\n%s", want, setOut)
		}
	}
	if strings.Contains(setOut, "contractmutants") {
		t.Errorf("RED: the mutant harness package is back in the darwin set\n%s", setOut)
	}
	const harness = "TestCLIContract_HarnessKillsEachMutantOfDossierShow"
	listed := func(pkg string) string {
		out, errOut, code, err := acsassert.SubprocessOutputIn(goDir, "go", "test", "-tags", "integration", "-list", "^"+harness+"$", pkg)
		if err != nil || code != 0 {
			t.Fatalf("go test -list %s exited %d: %v\n%s", pkg, code, err, errOut)
		}
		return out
	}
	if strings.Contains(listed("./cmd/evolve"), harness+"\n") {
		t.Errorf("RED: %s is back in the cmd/evolve test binary that the macOS job runs", harness)
	}
	if !strings.Contains(listed("./internal/contractmutants"), harness+"\n") {
		t.Errorf("%s is gone from internal/contractmutants: the test moved, it must not be deleted", harness)
	}
}

type packageRecord struct {
	P90 float64            `json:"p90"`
	CPU map[string]float64 `json:"cpu"`
}

func ratchetPackages(t *testing.T, body string) map[string]packageRecord {
	t.Helper()
	var rf struct {
		Packages map[string]packageRecord `json:"packages"`
	}
	if err := json.Unmarshal([]byte(body), &rf); err != nil {
		t.Fatalf("parsing the ratchet file: %v", err)
	}
	return rf.Packages
}

func gitShow(t *testing.T, root, spec string) string {
	t.Helper()
	out, errOut, code, err := acsassert.SubprocessOutputIn(root, "git", "-C", root, "show", spec)
	if err != nil || code != 0 {
		t.Fatalf("git show %s exited %d: %v\n%s", spec, code, err, errOut)
	}
	return out
}

func committedMargins(t *testing.T, root string) map[string]time.Duration {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, "go", ratchetRel))
	if err != nil {
		t.Fatal(err)
	}
	var rf map[string]json.RawMessage
	if err := json.Unmarshal(body, &rf); err != nil {
		t.Fatal(err)
	}
	raw, ok := rf[marginKey]
	if !ok {
		t.Fatalf("RED: go/%s holds no %q object", ratchetRel, marginKey)
	}
	var byOS map[string]string
	if err := json.Unmarshal(raw, &byOS); err != nil {
		t.Fatalf("RED: %q is not an object of durations: %v", marginKey, err)
	}
	out := map[string]time.Duration{}
	for goos, value := range byOS {
		d, err := time.ParseDuration(value)
		if err != nil {
			t.Fatalf("RED: %s %q: %v", goos, value, err)
		}
		out[goos] = d
	}
	return out
}

func committedAsHostOS(t *testing.T, root string) map[string]any {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(root, "go", ratchetRel))
	if err != nil {
		t.Fatal(err)
	}
	var rf map[string]any
	if err := json.Unmarshal(body, &rf); err != nil {
		t.Fatal(err)
	}
	margins, _ := rf[marginKey].(map[string]any)
	rf[marginKey] = map[string]any{runtime.GOOS: margins["darwin"]}
	packages, _ := rf["packages"].(map[string]any)
	for name, rec := range packages {
		if m, ok := rec.(map[string]any); ok {
			delete(m, "cpu")
			packages[name] = m
		}
	}
	return rf
}

func macOSRatchetCommand(t *testing.T, root, timeout string) string {
	t.Helper()
	const substitution = `"$(make -s print-test-timeout-darwin)"`
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "go.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(workflow), "\n") {
		cmd := strings.TrimSpace(line)
		if strings.HasPrefix(cmd, "go run ./cmd/testlatency") && strings.Contains(cmd, "-ratchet ") && strings.Contains(cmd, substitution) {
			cmd = strings.Replace(cmd, substitution, strconv.Quote(timeout), 1)
			return strings.Replace(cmd, "go run ./cmd/testlatency", strconv.Quote(requireTool(t)), 1)
		}
	}
	t.Fatalf("RED: go.yml holds no macOS ratchet step that passes %s", substitution)
	return ""
}
