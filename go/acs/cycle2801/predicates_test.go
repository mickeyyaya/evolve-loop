//go:build acs

package cycle2801

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	boundJob      = "macOS job"
	exitIO        = 2
	spawnsFile    = "spawns.ndjson"
	telemetryHead = "evolve ci telemetry: "
)

const jobsDocument = `{"jobs":[{"name":"macOS job","started_at":"2026-10-20T10:10:00Z","completed_at":"2026-10-20T10:32:30Z","steps":[
{"name":"test darwin","started_at":"2026-10-20T10:11:00Z","completed_at":"2026-10-20T10:30:00Z"}]}]}`

const testStream = `{"Time":"2026-10-20T10:11:10Z","Action":"start","Package":"example.com/m/go/cmd/x"}
{"Time":"2026-10-20T10:11:20Z","Action":"pass","Package":"example.com/m/go/cmd/x","Test":"TestSlow","Elapsed":30}
{"Time":"2026-10-20T10:12:20Z","Action":"pass","Package":"example.com/m/go/cmd/x","Elapsed":70}
{"Time":"2026-10-20T10:12:30Z","Action":"start","Package":"example.com/m/go/internal/y"}
{"Time":"2026-10-20T10:12:40Z","Action":"pass","Package":"example.com/m/go/internal/y","Elapsed":5}
`

const rusageRecords = `{"package":"cmd/x","wall_s":70,"user_s":40,"system_s":10,"peak_rss_mb":300,"exit_code":0}
{"package":"internal/y","wall_s":5,"user_s":1,"system_s":1,"peak_rss_mb":20,"exit_code":0}
`

const spawnRecords = `{"package":"cmd/x","tool":"git","arg":"status"}
{"package":"cmd/x","tool":"git","arg":"rev-parse"}

{"package":"cmd/x","tool":"go","arg":"list"}
{"package":"cmd/x","tool":"git","arg":"log"}
{"package":"cmd/x","tool":"make","arg":"all"}
{"package":"internal/ghost","tool":"git","arg":"init"}
`

type spawnCounts struct {
	Git *int `json:"git"`
	Go  *int `json:"go"`
}

type reportedPackage struct {
	Package string       `json:"package"`
	Spawns  *spawnCounts `json:"spawns"`
}

type jsonReport struct {
	Packages []reportedPackage `json:"packages"`
}

var (
	buildOnce   sync.Once
	builtDir    string
	builtBinary string
	buildOutput string
	buildCode   int
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-cycle2801-")
		if err != nil {
			buildCode = -1
			buildOutput = err.Error()
			return
		}
		builtDir = dir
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

func runTelemetry(t *testing.T, ciRun map[string]string, extra ...string) (stdout, stderr string, code int) {
	t.Helper()
	bin := evolveBinary(t)
	jobs := filepath.Join(t.TempDir(), "jobs.json")
	if err := os.WriteFile(jobs, []byte(jobsDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	artifacts := t.TempDir()
	for name, body := range ciRun {
		if err := os.WriteFile(filepath.Join(artifacts, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := append([]string{"ci", "telemetry", "--jobs", jobs, "--job-artifacts", boundJob + "=" + artifacts}, extra...)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(t.TempDir(), bin, args...)
	if code < 0 {
		t.Fatalf("evolve ci telemetry did not run: %v", err)
	}
	return stdout, stderr, code
}

func ciRunWith(spawns *string) map[string]string {
	files := map[string]string{
		"test-integration.json": testStream,
		"test-rusage.ndjson":    rusageRecords,
	}
	if spawns != nil {
		files[spawnsFile] = *spawns
	}
	return files
}

func reportOf(t *testing.T, ciRun map[string]string) map[string]reportedPackage {
	t.Helper()
	stdout, stderr, code := runTelemetry(t, ciRun, "--json")
	if code != 0 {
		t.Fatalf("evolve ci telemetry --json exit %d\nstderr: %s", code, stderr)
	}
	var rep jsonReport
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, stdout)
	}
	byName := map[string]reportedPackage{}
	for _, p := range rep.Packages {
		byName[strings.TrimPrefix(p.Package, "example.com/m/go/")] = p
	}
	for _, name := range []string{"cmd/x", "internal/y"} {
		if _, ok := byName[name]; !ok {
			t.Fatalf("report has no package %s: %v", name, byName)
		}
	}
	return byName
}

func requireCounts(t *testing.T, p reportedPackage, wantGit, wantGo int) {
	t.Helper()
	if p.Spawns == nil || p.Spawns.Git == nil || p.Spawns.Go == nil {
		t.Errorf("package %s: spawns = %+v, want git=%d go=%d", p.Package, p.Spawns, wantGit, wantGo)
		return
	}
	if *p.Spawns.Git != wantGit || *p.Spawns.Go != wantGo {
		t.Errorf("package %s: spawns git=%d go=%d, want git=%d go=%d", p.Package, *p.Spawns.Git, *p.Spawns.Go, wantGit, wantGo)
	}
}

func TestC2801_001_ReportCountsGitAndGoSpawnsPerPackage(t *testing.T) {
	spawns := spawnRecords
	byName := reportOf(t, ciRunWith(&spawns))
	requireCounts(t, byName["cmd/x"], 3, 1)
}

func TestC2801_002_PackageWithNoSpawnLinesReportsZero(t *testing.T) {
	spawns := spawnRecords
	byName := reportOf(t, ciRunWith(&spawns))
	requireCounts(t, byName["internal/y"], 0, 0)
}

func TestC2801_003_RunWithoutSpawnsFileReportsTheFieldsAbsent(t *testing.T) {
	spawns := spawnRecords
	if with := reportOf(t, ciRunWith(&spawns)); with["cmd/x"].Spawns == nil {
		t.Fatalf("a run with %s reports no spawns, so the absent case proves nothing", spawnsFile)
	}
	byName := reportOf(t, ciRunWith(nil))
	for name, p := range byName {
		if p.Spawns != nil {
			t.Errorf("package %s: spawns = %+v, want the field absent when the run has no %s", name, *p.Spawns, spawnsFile)
		}
	}
}

func TestC2801_004_EmptySpawnsFileReportsZeroNotAbsent(t *testing.T) {
	empty := ""
	byName := reportOf(t, ciRunWith(&empty))
	requireCounts(t, byName["cmd/x"], 0, 0)
	requireCounts(t, byName["internal/y"], 0, 0)
}

func TestC2801_005_MarkdownReportShowsTheSpawnCountsOfEachPackage(t *testing.T) {
	spawns := spawnRecords
	stdout, stderr, code := runTelemetry(t, ciRunWith(&spawns))
	if code != 0 {
		t.Fatalf("evolve ci telemetry exit %d\nstderr: %s", code, stderr)
	}
	var header, rowX, rowY string
	for _, line := range strings.Split(stdout, "\n") {
		switch {
		case strings.HasPrefix(line, "| Package |"):
			header = strings.ToLower(line)
		case strings.Contains(line, "cmd/x"):
			rowX = line
		case strings.Contains(line, "internal/y"):
			rowY = line
		}
	}
	if !strings.Contains(header, "git") || !strings.Contains(header, "go") {
		t.Errorf("package table header %q names no git and go spawn columns", header)
	}
	if !strings.Contains(rowX, "| 3 |") || !strings.Contains(rowX, "| 1 |") {
		t.Errorf("row of cmd/x %q lacks its 3 git and 1 go spawns", rowX)
	}
	if !strings.Contains(rowY, "| 0 |") {
		t.Errorf("row of internal/y %q lacks its 0 spawns", rowY)
	}
}

func requireLoudFailure(t *testing.T, spawns string, wantLine string) {
	t.Helper()
	stdout, stderr, code := runTelemetry(t, ciRunWith(&spawns))
	if code != exitIO {
		t.Errorf("exit %d, want %d for a bad spawn line", code, exitIO)
	}
	if stdout != "" {
		t.Errorf("a bad spawn line still printed a report:\n%s", stdout)
	}
	if !strings.Contains(stderr, telemetryHead) || !strings.Contains(stderr, wantLine) {
		t.Errorf("stderr %q lacks the %q prefix and %q", stderr, telemetryHead, wantLine)
	}
}

func TestC2801_006_MalformedSpawnLineFailsLoudlyAndPrintsNoReport(t *testing.T) {
	requireLoudFailure(t, "{\"package\":\"cmd/x\",\"tool\":\"git\"}\n{not json}\n", "line 2")
}

func TestC2801_007_SpawnLineWithoutPackageFailsLoudlyAndPrintsNoReport(t *testing.T) {
	requireLoudFailure(t, "{\"tool\":\"git\",\"arg\":\"status\"}\n", "line 1")
}
