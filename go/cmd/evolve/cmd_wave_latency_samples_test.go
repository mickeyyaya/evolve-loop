package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

type sampledSpan struct {
	phase, start, end, verdict string
}

func spanSignals(spans ...sampledSpan) string {
	var b strings.Builder
	for _, s := range spans {
		fmt.Fprintf(&b, `{"schema_version":"signal/1.0","ts":%q,"phase":%q,"kind":"phase.dispatched"}`+"\n", s.start, s.phase)
		fmt.Fprintf(&b, `{"schema_version":"signal/1.0","ts":%q,"phase":%q,"kind":"phase.outcome","fields":{"verdict":%q}}`+"\n", s.end, s.phase, s.verdict)
	}
	return b.String()
}

func samplesPlane(t *testing.T) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	build := `{"schema_version":2,"phase":"build","cli":"claude-tmux","started_at":"2026-10-19T10:10:00Z","ended_at":"2026-10-19T10:30:00Z","duration_ms":1200000}` + "\n"
	for _, cycle := range []string{"1", "2"} {
		p.write(".evolve/runs/cycle-"+cycle+"/signals.ndjson", spanSignals(
			sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T10:10:00Z", "PASS"},
			sampledSpan{"build", "2026-10-19T10:10:00Z", "2026-10-19T10:40:00Z", "PASS"},
			sampledSpan{"audit", "2026-10-19T10:40:00Z", "2026-10-19T10:50:00Z", "PASS"},
		))
		p.write(".evolve/runs/cycle-"+cycle+"/llm-calls.ndjson", build+
			`{"schema_version":2,"phase":"audit","cli":"claude-tmux","started_at":"2026-10-19T10:40:00Z","ended_at":"2026-10-19T10:44:00Z","duration_ms":240000}`+"\n")
	}
	for _, cycle := range []string{"3", "5", "6"} {
		p.write(".evolve/runs/cycle-"+cycle+"/signals.ndjson", spanSignals(
			sampledSpan{"build", "2026-10-19T12:00:00Z", "2026-10-19T12:20:00Z", "PASS"},
		))
	}
	p.write(".evolve/runs/cycle-7/.keep", "")
	p.write(".evolve/signals.ndjson", `{"ts":"2026-10-19T10:00:00Z","kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"1","target":"4"}}`+"\n"+
		`{"ts":"2026-10-19T11:30:00Z","kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"0","target":"4"}}`+"\n")
	saveLatencyWaves(t, p)
	return p
}

func sampledPhases(s lanetime.CycleSample) []string {
	var names []string
	for _, p := range s.Phases {
		names = append(names, p.Phase)
	}
	return names
}

func TestWaveLatencySamples_PrintsEachCycleAndEachPhase(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	h := newWaveHarness()

	rc := h.run("latency", "--wave", "1", "--json", "--samples", "--project-root", p.root)

	got := decodeLatency(t, h, rc)
	if len(got.Samples) != 3 || got.Samples[0].Cycle != 1 || got.Samples[1].Cycle != 2 || got.Samples[2].Cycle != 3 {
		t.Fatalf("samples = %+v, want cycles 1, 2 and 3", got.Samples)
	}
	if want := []string{"scout", "build", "audit"}; !reflect.DeepEqual(sampledPhases(got.Samples[0]), want) {
		t.Errorf("cycle 1 phases = %v, want %v", sampledPhases(got.Samples[0]), want)
	}
	build := got.Samples[0].Phases[1]
	if build.Time != 30*time.Minute || build.Model != 20*time.Minute || build.Host != 10*time.Minute || !reflect.DeepEqual(build.Gates, []time.Duration{10 * time.Minute}) {
		t.Errorf("cycle 1 build = %+v, want 30m with 20m model, 10m host and one 10m gate", build)
	}
	if len(got.MissingCycles) != 0 {
		t.Errorf("missing = %v, want none: every run dir of wave 1 exists", got.MissingCycles)
	}
}

func TestWaveLatencySamples_AreAbsentWithoutTheFlag(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	h := newWaveHarness()

	rc := h.run("latency", "--wave", "1", "--json", "--project-root", p.root)

	got := decodeLatency(t, h, rc)
	if got.Samples != nil || got.MissingCycles != nil {
		t.Errorf("samples = %+v missing = %v, want none without --samples", got.Samples, got.MissingCycles)
	}
}

func TestWaveLatencySamples_NamesAMissingCycle(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	if err := os.RemoveAll(filepath.Join(p.evolveDir(), "runs", "cycle-2")); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()

	rc := h.run("latency", "--wave", "1", "--json", "--samples", "--project-root", p.root)

	got := decodeLatency(t, h, rc)
	if !reflect.DeepEqual(got.MissingCycles, []int{2}) {
		t.Errorf("missing = %v, want [2]", got.MissingCycles)
	}
	if len(got.Samples) != 2 || got.Samples[0].Cycle != 1 || got.Samples[1].Cycle != 3 {
		t.Errorf("samples = %+v, want cycles 1 and 3 only: a missing cycle gets no invented value", got.Samples)
	}
}

func TestWaveLatencySamples_NamesARunDirWithoutSignalsAndARangeWithNoRunDir(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	for _, tc := range []struct {
		cycles  string
		missing []int
	}{
		{"6-7", []int{7}},
		{"40-42", []int{40, 41, 42}},
	} {
		h := newWaveHarness()

		rc := h.run("latency", "--cycles", tc.cycles, "--json", "--samples", "--project-root", p.root)

		got := decodeLatency(t, h, rc)
		if !reflect.DeepEqual(got.MissingCycles, tc.missing) {
			t.Errorf("--cycles %s: missing = %v, want %v", tc.cycles, got.MissingCycles, tc.missing)
		}
	}
}

func TestWaveLatencySamples_AnOpenWaveNamesAGapBelowItsLastRunDir(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	h := newWaveHarness()

	rc := h.run("latency", "--json", "--samples", "--project-root", p.root)

	got := decodeLatency(t, h, rc)
	if !reflect.DeepEqual(got.MissingCycles, []int{4}) {
		t.Errorf("missing = %v, want [4]: wave 2 starts after cycle 3, cycle 4 has no run dir and cycle 6 is its last", got.MissingCycles)
	}
}

func TestWaveLatencySamples_RefusesTheTextOutputAndTheCheck(t *testing.T) {
	t.Parallel()
	p := samplesPlane(t)
	for name, args := range map[string][]string{
		"text output": {"latency", "--wave", "1", "--samples"},
		"check":       {"latency", "--check", "--json", "--samples"},
	} {
		h := newWaveHarness()

		rc := h.run(append(args, "--project-root", p.root)...)

		if rc != exitUsage || h.stdout.Len() != 0 {
			t.Errorf("%s: rc = %d stdout %q, want exitUsage and no report", name, rc, h.stdout.String())
		}
	}
}
