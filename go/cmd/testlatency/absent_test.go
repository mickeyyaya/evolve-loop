package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

func writeRusageFile(t *testing.T, cpu map[string]float64) string {
	t.Helper()
	var body strings.Builder
	for pkg, seconds := range cpu {
		b, err := json.Marshal(rusageRecord{Package: "github.com/mickeyyaya/evolve-loop/go/" + pkg, UserS: seconds})
		if err != nil {
			t.Fatal(err)
		}
		body.Write(b)
		body.WriteByte('\n')
	}
	path := filepath.Join(t.TempDir(), "rusage.ndjson")
	if err := os.WriteFile(path, []byte(body.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeBaselineFile(t *testing.T, cpu map[string]float64) string {
	t.Helper()
	b, err := json.Marshal(baselines(runtime.GOOS, cpu))
	if err != nil {
		t.Fatal(err)
	}
	return writeRatchetFile(t, string(b))
}

func TestAbsent_RunWithNoBaselineIsNamedAndShadowExitsZero(t *testing.T) {
	t.Parallel()
	ratchet := writeBaselineFile(t, map[string]float64{"internal/known": 3})
	rusage := writeRusageFile(t, map[string]float64{"internal/known": 3, "internal/heavy": 5, "internal/light": 1.9})
	code, out, errOut := runWith("", "-ratchet", ratchet, "-rusage", rusage)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d stderr %q, want 0 and no stderr at shadow", code, errOut)
	}
	if !strings.Contains(out, "internal/heavy used 5.00s of CPU and has no cpu baseline") {
		t.Errorf("heavy package not named:\n%s", out)
	}
	if strings.Contains(out, "internal/light") {
		t.Errorf("a package under 2s of CPU was named:\n%s", out)
	}
}

func TestAbsent_BaselineOutsideTheRunIsNeverReported(t *testing.T) {
	t.Parallel()
	ratchet := writeBaselineFile(t, map[string]float64{"internal/ran": 3, "internal/outside": 9})
	rusage := writeRusageFile(t, map[string]float64{"internal/ran": 3})
	code, out, errOut := runWith("", "-ratchet", ratchet, "-rusage", rusage, "-absent-stage", "enforce")
	if code != 0 || strings.Contains(out, "internal/outside") || errOut != "" {
		t.Errorf("exit %d stdout %q stderr %q, want 0 and no mention of internal/outside", code, out, errOut)
	}
}

func TestAbsent_EnforceExitsNonzeroForARunWithNoBaseline(t *testing.T) {
	t.Parallel()
	ratchet := writeBaselineFile(t, map[string]float64{"internal/ran": 3})
	rusage := writeRusageFile(t, map[string]float64{"internal/ran": 3, "internal/heavy": 5})
	code, _, errOut := runWith("", "-ratchet", ratchet, "-rusage", rusage, "-absent-stage", "enforce")
	if code != 1 || !strings.Contains(errOut, "internal/heavy") {
		t.Errorf("exit %d stderr %q, want 1 naming internal/heavy", code, errOut)
	}
}

func TestAbsent_OffPrintsNoSectionAndNeverFails(t *testing.T) {
	t.Parallel()
	ratchet := writeBaselineFile(t, map[string]float64{"internal/ran": 3})
	rusage := writeRusageFile(t, map[string]float64{"internal/ran": 3, "internal/heavy": 5})
	code, out, errOut := runWith("", "-ratchet", ratchet, "-rusage", rusage, "-absent-stage", "off")
	if code != 0 || errOut != "" || strings.Contains(out, absentHeading) || strings.Contains(out, "internal/heavy") {
		t.Errorf("exit %d stdout %q stderr %q, want 0 and no absent section", code, out, errOut)
	}
}

func TestAbsent_RejectsAnUnknownStage(t *testing.T) {
	t.Parallel()
	ratchet := writeBaselineFile(t, map[string]float64{"internal/ran": 3})
	code, _, errOut := runWith("", "-ratchet", ratchet, "-rusage", emptyRusage(t), "-absent-stage", "warn")
	if code != 2 || !strings.Contains(errOut, "-absent-stage") {
		t.Errorf("exit %d stderr %q, want 2 naming -absent-stage", code, errOut)
	}
}

func TestAbsent_ABaselineOfAnotherOSCountsAsNoBaseline(t *testing.T) {
	t.Parallel()
	rf := baselines("other", map[string]float64{"internal/a": 50})
	got := rf.runsWithoutBaseline(map[string]float64{"internal/a": 4}, "linux")
	if len(got) != 1 || !strings.HasPrefix(got[0], "internal/a used 4.00s") {
		t.Errorf("runsWithoutBaseline = %v, want one line for internal/a with no linux baseline", got)
	}
}

func TestAbsent_RunOfExactlyTheReferenceFloorIsNamed(t *testing.T) {
	t.Parallel()
	rf := baselines("linux", nil)
	if got := rf.runsWithoutBaseline(map[string]float64{"internal/edge": absentRunCPU}, "linux"); len(got) != 1 {
		t.Errorf("runsWithoutBaseline at the floor = %v, want one line", got)
	}
	if got := rf.runsWithoutBaseline(map[string]float64{"internal/edge": absentRunCPU - 0.01}, "linux"); len(got) != 0 {
		t.Errorf("runsWithoutBaseline under the floor = %v, want none", got)
	}
}

func TestAbsent_LinesAreSorted(t *testing.T) {
	t.Parallel()
	rf := baselines("linux", nil)
	got := rf.runsWithoutBaseline(map[string]float64{"internal/z": 3, "internal/b": 3, "internal/m": 3}, "linux")
	want := []string{"internal/b", "internal/m", "internal/z"}
	if len(got) != len(want) {
		t.Fatalf("runsWithoutBaseline = %v, want %d lines", got, len(want))
	}
	for i, prefix := range want {
		if !strings.HasPrefix(got[i], prefix+" ") {
			t.Errorf("line %d = %q, want prefix %q", i, got[i], prefix)
		}
	}
}

func TestAbsent_ParseStageUsesTheConfigVocabulary(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]config.Stage{"shadow": config.StageShadow, "enforce": config.StageEnforce, "off": config.StageOff} {
		got, err := parseAbsentStage(name)
		if err != nil || got != want {
			t.Errorf("parseAbsentStage(%q) = %v, %v, want %v", name, got, err, want)
		}
	}
	if _, err := parseAbsentStage("advisory"); !errors.Is(err, errAbsentStage) {
		t.Errorf("err = %v, want errAbsentStage", err)
	}
	if absentFails(config.StageShadow) || !absentFails(config.StageEnforce) || absentFails(config.StageOff) {
		t.Errorf("absentFails must be true only for enforce")
	}
}

func TestAbsent_SectionStatesNoneWhenEmpty(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	writeAbsentSection(&out, nil, config.StageShadow)
	if !strings.Contains(out.String(), absentHeading) || !strings.Contains(out.String(), "_(none)_") {
		t.Errorf("section:\n%s", out.String())
	}
}

func TestAbsent_SectionStatesTheStage(t *testing.T) {
	t.Parallel()
	for stage, want := range map[config.Stage]string{
		config.StageShadow:  "Stage shadow: reported only.",
		config.StageEnforce: "Stage enforce: each line fails the step.",
	} {
		var out strings.Builder
		writeAbsentSection(&out, []string{"internal/a x"}, stage)
		if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "- internal/a x\n") {
			t.Errorf("stage %v section:\n%s", stage, out.String())
		}
	}
}
