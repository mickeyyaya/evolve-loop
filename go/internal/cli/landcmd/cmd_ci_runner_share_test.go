package landcmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/citelemetry"
)

const (
	goldenDir        = "testdata/runner-share"
	goldenRusage     = "run-46452474337-linux-rusage.ndjson"
	goldenDarwinSet  = "darwin-set-8c239d5e60f2"
	goldenCoverSplit = "cover-split-8c239d5e60f2"
	integrationLines = 409
)

type runnerShareJSON struct {
	Packages    map[string]int     `json:"packages"`
	Runs        map[string]int     `json:"runs"`
	CPU         map[string]float64 `json:"cpu_s"`
	Wall        map[string]float64 `json:"wall_s"`
	Unavailable map[string]int     `json:"unavailable"`
	Absent      []string           `json:"absent"`
	CPUShare    map[string]float64 `json:"cpu_share"`
}

func runRunnerShare(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	code := runCICmd(append([]string{"runner-share"}, args...), nil, &out, &errb)
	return out.String(), errb.String(), code
}

func writeShareFile(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func goldenArgs(rusage string, extra ...string) []string {
	return append([]string{
		"--rusage", rusage,
		"--darwin-set", filepath.Join(goldenDir, goldenDarwinSet),
		"--cover-split", filepath.Join(goldenDir, goldenCoverSplit),
	}, extra...)
}

func decodeShare(t *testing.T, out string) runnerShareJSON {
	t.Helper()
	var got runnerShareJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not the JSON report: %v\n%s", err, out)
	}
	return got
}

func TestRunCIRunnerShare_GoldenArtifactOfBothTiers(t *testing.T) {
	t.Parallel()
	out, errOut, code := runRunnerShare(goldenArgs(filepath.Join(goldenDir, goldenRusage), "--json")...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	got := decodeShare(t, out)
	if got.Packages["mac"] != 22 || got.Packages["linux"] != 388 || got.Runs["mac"] != 26 || got.Runs["linux"] != 396 {
		t.Errorf("packages %v runs %v, want 22/388 and 26/396", got.Packages, got.Runs)
	}
	if got.CPU["mac"] != 1041.99 || got.CPU["linux"] != 1905.46 {
		t.Errorf("cpu %v, want mac 1041.99 and linux 1905.46", got.CPU)
	}
	if got.Wall["mac"] != 887.58 || got.Wall["linux"] != 1776.43 {
		t.Errorf("wall %v, want mac 887.58 and linux 1776.43", got.Wall)
	}
	if got.CPUShare["linux"] != 0.646 {
		t.Errorf("linux share = %v, want 0.646", got.CPUShare["linux"])
	}
	if got.Unavailable["mac"] != 0 || got.Unavailable["linux"] != 0 || len(got.Absent) != 0 {
		t.Errorf("unavailable %v absent %v, want none", got.Unavailable, got.Absent)
	}
	if !strings.Contains(out, `"absent": []`) {
		t.Errorf("absent must print as an empty list:\n%s", out)
	}
}

func TestRunCIRunnerShare_GoldenIntegrationTierAlone(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(goldenDir, goldenRusage))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	first := writeShareFile(t, "integration.ndjson", strings.Join(lines[:integrationLines], ""))
	out, errOut, code := runRunnerShare(goldenArgs(first, "--json")...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	got := decodeShare(t, out)
	if got.Packages["mac"] != 22 || got.Packages["linux"] != 387 || got.Runs["mac"] != 22 || got.Runs["linux"] != 387 {
		t.Errorf("packages %v runs %v, want 22/387 packages and runs", got.Packages, got.Runs)
	}
	if got.CPU["mac"] != 848.50 || got.CPU["linux"] != 1902.86 || got.CPUShare["linux"] != 0.692 {
		t.Errorf("cpu %v share %v, want 848.50, 1902.86 and 0.692", got.CPU, got.CPUShare)
	}
}

func TestRunCIRunnerShare_TextOutputHasNoWarningOnAStreamWithNoUnavailableLine(t *testing.T) {
	t.Parallel()
	out, errOut, code := runRunnerShare(goldenArgs(filepath.Join(goldenDir, goldenRusage))...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if !strings.Contains(out, "linux\t388\t396\t1905.46") {
		t.Errorf("text output lacks the linux row of the golden stream:\n%s", out)
	}
	if strings.Contains(out, "warning:") {
		t.Errorf("text output warns on a stream with no unavailable line:\n%s", out)
	}
}

const (
	fixtureDarwinSet  = "# set\n./cmd/mac\n./internal/phases/ship\n./internal/never\n"
	fixtureCoverSplit = "# split\n./internal/phases/ship/shiptest ./internal/phases/ship\n"
	fixtureRusage     = `{"package":"cmd/mac","wall_s":2,"user_s":3,"system_s":1,"exit_code":0}
{"package":"internal/phases/ship/shiptest","wall_s":1,"user_s":1,"system_s":1,"exit_code":0}
{"package":"internal/lin","wall_s":1,"user_s":2,"system_s":0.5,"exit_code":0}
{"package":"internal/lin","wall_s":1,"user_s":1,"system_s":0.5,"exit_code":0}
{"package":"internal/gone","wall_s":0.5,"exit_code":0,"note":"rusage: unavailable"}
`
)

func fixtureArgs(t *testing.T, extra ...string) []string {
	t.Helper()
	return append([]string{
		"--rusage", writeShareFile(t, "rusage.ndjson", fixtureRusage),
		"--darwin-set", writeShareFile(t, "darwin-set", fixtureDarwinSet),
		"--cover-split", writeShareFile(t, "cover-split", fixtureCoverSplit),
	}, extra...)
}

func TestRunCIRunnerShare_RoutesASplitWithItsTargetAndCountsUnavailableLines(t *testing.T) {
	t.Parallel()
	out, errOut, code := runRunnerShare(fixtureArgs(t, "--json")...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	got := decodeShare(t, out)
	if got.Packages["mac"] != 2 || got.Runs["mac"] != 2 || got.CPU["mac"] != 6 {
		t.Errorf("mac: packages %v runs %v cpu %v, want the shiptest split on the mac with cmd/mac", got.Packages, got.Runs, got.CPU)
	}
	if got.Packages["linux"] != 2 || got.Runs["linux"] != 3 || got.CPU["linux"] != 4 {
		t.Errorf("linux: packages %v runs %v cpu %v, want 2, 3 and 4", got.Packages, got.Runs, got.CPU)
	}
	if got.Unavailable["linux"] != 1 {
		t.Errorf("unavailable = %v, want one on linux", got.Unavailable)
	}
	if len(got.Absent) != 2 || got.Absent[0] != "internal/never" || got.Absent[1] != "internal/phases/ship" {
		t.Errorf("absent = %v, want the two darwin-set directories with no run", got.Absent)
	}
}

func TestRunCIRunnerShare_TextOutputNamesEachRouteAndTheAbsentDirectories(t *testing.T) {
	t.Parallel()
	out, errOut, code := runRunnerShare(fixtureArgs(t)...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	for _, want := range []string{"mac\t2\t2\t6.00", "linux\t2\t3\t4.00", "internal/never", "each line of the stream is one run"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q:\n%s", want, out)
		}
	}
	if want := "warning: 1 line(s) carry the note \"" + citelemetry.UnavailableNote + "\" and count as 0 CPU\n"; !strings.Contains(out, want) {
		t.Errorf("text output lacks the warning %q:\n%s", want, out)
	}
}

func TestRunCIRunnerShare_ReadsTheDefaultSetFilesUnderTheProjectRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go", ciparity.DarwinSetFile), []byte(fixtureDarwinSet), 0o644); err != nil {
		t.Fatal(err)
	}
	rusage := writeShareFile(t, "rusage.ndjson", fixtureRusage)
	out, errOut, code := runRunnerShare("--rusage", rusage, "--project-root", root, "--json")
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	got := decodeShare(t, out)
	if got.Packages["mac"] != 1 || got.Packages["linux"] != 3 {
		t.Errorf("packages %v, want the split to route to linux with no .cover-split file", got.Packages)
	}
}

func TestRunCIRunnerShare_FailsLoudlyOnBadInput(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "absent")
	badSplit := writeShareFile(t, "split", "not a split line\n")
	badRusage := writeShareFile(t, "bad.ndjson", "{\"wall_s\":1}\n")
	cases := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no rusage flag", []string{"--json"}, exitUsage, "usage: evolve ci runner-share"},
		{"an operand", fixtureArgs(t, "extra"), exitUsage, "usage: evolve ci runner-share"},
		{"unknown flag", []string{"--nope"}, exitUsage, "usage: evolve ci runner-share"},
		{"unreadable rusage", append(fixtureArgs(t), "--rusage", missing), exitIO, missing},
		{"unreadable darwin set", append(fixtureArgs(t), "--darwin-set", missing), exitIO, missing},
		{"unreadable cover split", append(fixtureArgs(t), "--cover-split", missing), exitIO, missing},
		{"malformed cover split", append(fixtureArgs(t), "--cover-split", badSplit), exitIO, "cover-split"},
		{"rusage line with no package", append(fixtureArgs(t), "--rusage", badRusage), exitIO, "line 1"},
	}
	for _, c := range cases {
		out, errOut, code := runRunnerShare(c.args...)
		if code != c.code || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: code %d (want %d) stdout %q stderr %q, want it to name %q", c.name, code, c.code, out, errOut, c.want)
		}
	}
}

func TestRunCIRunnerShare_RefusesAMalformedDarwinSet(t *testing.T) {
	t.Parallel()
	empty := writeShareFile(t, "darwin-set", "# no package\n")
	_, errOut, code := runRunnerShare(append(fixtureArgs(t), "--darwin-set", empty)...)
	if code != exitIO || !strings.Contains(errOut, empty) {
		t.Errorf("code %d stderr %q, want exitIO naming %s", code, errOut, empty)
	}
}

func TestRunCIRunnerShare_ReadsOnlyTheMissingSetFileFromTheProjectRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go", ".cover-split"), []byte(fixtureCoverSplit), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"--rusage", writeShareFile(t, "rusage.ndjson", fixtureRusage),
		"--darwin-set", writeShareFile(t, "darwin-set", fixtureDarwinSet),
		"--project-root", root, "--json",
	}
	out, errOut, code := runRunnerShare(args...)
	if code != 0 {
		t.Fatalf("code %d stderr %q", code, errOut)
	}
	if got := decodeShare(t, out); got.Packages["mac"] != 2 {
		t.Errorf("packages %v, want the split of the default .cover-split on the mac", got.Packages)
	}
}

func TestRunCIRunnerShare_FailsWhenTheProjectRootCannotBeResolved(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	args := []string{"--rusage", writeShareFile(t, "rusage.ndjson", fixtureRusage)}
	if code := runCIRunnerShare(args, &out, &errb, Deps{}); code != exitIO || !strings.Contains(errb.String(), "ResolveRoot") {
		t.Errorf("code %d stderr %q, want exitIO naming ResolveRoot", code, errb.String())
	}
}

func TestRunCIRunnerShare_ReportsAWriteFailure(t *testing.T) {
	t.Parallel()
	var errb bytes.Buffer
	code := runCIRunnerShare(fixtureArgs(t, "--json"), telemetryFailingWriter{}, &errb, testDeps())
	if code != exitIO || !strings.Contains(errb.String(), "disk full") {
		t.Errorf("code %d stderr %q, want exitIO naming the write error", code, errb.String())
	}
}
