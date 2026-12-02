package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func noisePlane(t *testing.T) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	for cycle := 1; cycle <= 10; cycle++ {
		dir := fmt.Sprintf(".evolve/runs/cycle-%d/", cycle)
		p.write(dir+"signals.ndjson", spanSignals(sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T10:10:00Z", "PASS"}))
		p.write(dir+"llm-calls.ndjson", fmt.Sprintf(`{"schema_version":2,"phase":"scout","cli":"claude-tmux","started_at":"2026-10-19T10:00:00Z","ended_at":"2026-10-19T10:%02d:00Z","duration_ms":%d}`+"\n", cycle, cycle*60000))
	}
	day := func(hour int) time.Time { return time.Date(2026, 10, 19, hour, 0, 0, 0, time.UTC) }
	ended1, ended2 := day(11), day(13)
	for _, r := range []wave.Record{
		{Number: 1, RunID: "r1", CycleFloor: 0, StartedAt: day(10), EndedAt: &ended1},
		{Number: 2, RunID: "r2", CycleFloor: 5, StartedAt: day(12), EndedAt: &ended2},
		{Number: 3, RunID: "r3", CycleFloor: 10, StartedAt: day(14)},
	} {
		if err := p.store().Save(r); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func decodeNoise(t *testing.T, h *waveHarness, rc int) waveNoiseReport {
	t.Helper()
	var got waveNoiseReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\nstdout %s\nstderr %s", rc, err, h.stdout.String(), h.stderr.String())
	}
	return got
}

func TestWaveNoise_PrintsOneRowForEachMetric(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	h := newWaveHarness()

	rc := h.run("noise", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	for _, want := range []string{
		"waves 2, 1\n",
		"scout call duration: n 10, geo mean ",
		"s_log ",
		"MDE ",
		"n per arm 20% ",
		"lane time, shipped cycles: n 0, n too small\n",
		"lane time, all started cycles: n 10, geo mean ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if lines := strings.Count(out, "\n"); lines != 4 {
		t.Errorf("output has %d lines, want a header and 3 metric rows:\n%s", lines, out)
	}
}

func TestWaveNoise_JSONHasTheRowsTheWavesAndTheMissingCycles(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	if err := os.RemoveAll(filepath.Join(p.evolveDir(), "runs", "cycle-3")); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()

	rc := h.run("noise", "--json", "--project-root", p.root)

	got := decodeNoise(t, h, rc)
	if !reflect.DeepEqual(got.Waves, []int{2, 1}) || !reflect.DeepEqual(got.MissingCycles, []int{3}) {
		t.Errorf("waves %v missing %v, want [2 1] and [3]: wave 3 is open and is not read", got.Waves, got.MissingCycles)
	}
	if len(got.Rows) != 3 || got.Rows[0].Metric != "scout call duration" || got.Rows[0].N != 9 {
		t.Errorf("rows = %+v, want scout n 9 first (cycle 3 has no run dir)", got.Rows)
	}
}

func TestWaveNoise_LastLimitsTheWavesToTheNewestClosedOnes(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	h := newWaveHarness()

	rc := h.run("noise", "--last", "1", "--json", "--project-root", p.root)

	got := decodeNoise(t, h, rc)
	if !reflect.DeepEqual(got.Waves, []int{2}) || got.Rows[0].N != 5 {
		t.Errorf("waves %v scout n %d, want [2] and 5", got.Waves, got.Rows[0].N)
	}
}

func TestWaveNoise_PrintsTheWarningsOfTheRead(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	if err := os.Remove(filepath.Join(p.evolveDir(), "runs", "cycle-4", "signals.ndjson")); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()

	rc := h.run("noise", "--project-root", p.root)

	if rc != 0 || !strings.Contains(h.stdout.String(), "warning: 1 run dir(s) had no signals") {
		t.Errorf("rc = %d, output %q, want the warning of the run dir with no signals", rc, h.stdout.String())
	}
}

func TestWaveNoise_ReadsOnlyTheRunDirsOfTheSelectedWaves(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	p.write(".evolve/runs/cycle-11/.keep", "")
	p.write(".evolve/runs/cycle-12/signals.ndjson", "{not json\n")
	h := newWaveHarness()

	rc := h.run("noise", "--json", "--project-root", p.root)

	got := decodeNoise(t, h, rc)
	if len(got.Warnings) != 0 {
		t.Errorf("warnings %q, want none: cycles 11 and 12 lie in the open wave 3, outside the selected waves 1 and 2", got.Warnings)
	}
}

func TestWaveNoise_DefaultsToTheLastTenClosedWaves(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.write(".evolve/runs/cycle-1/signals.ndjson", spanSignals(sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T10:10:00Z", "PASS"}))
	start := time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)
	for n := 1; n <= 13; n++ {
		r := wave.Record{Number: n, RunID: fmt.Sprintf("r%d", n), CycleFloor: n - 1, StartedAt: start.Add(time.Duration(n) * time.Hour)}
		if n <= 12 {
			ended := r.StartedAt.Add(30 * time.Minute)
			r.EndedAt = &ended
		}
		if err := p.store().Save(r); err != nil {
			t.Fatal(err)
		}
	}
	h := newWaveHarness()

	rc := h.run("noise", "--json", "--project-root", p.root)

	got := decodeNoise(t, h, rc)
	if want := []int{12, 11, 10, 9, 8, 7, 6, 5, 4, 3}; !reflect.DeepEqual(got.Waves, want) {
		t.Errorf("waves %v, want the newest 10 closed waves %v (wave 13 is open)", got.Waves, want)
	}
}

func pooledNoisePlane(t *testing.T) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	for i, minutes := range []int{1, 2, 2, 4, 10, 20, 20, 40} {
		dir := fmt.Sprintf(".evolve/runs/cycle-%d/", i+1)
		p.write(dir+"signals.ndjson", spanSignals(sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T11:00:00Z", "PASS"}))
		p.write(dir+"llm-calls.ndjson", fmt.Sprintf(`{"schema_version":2,"phase":"scout","cli":"claude-tmux","started_at":"2026-10-19T10:00:00Z","ended_at":"2026-10-19T10:%02d:00Z","duration_ms":%d}`+"\n", minutes, minutes*60000))
	}
	day := func(hour int) time.Time { return time.Date(2026, 10, 19, hour, 0, 0, 0, time.UTC) }
	ended1, ended2 := day(11), day(13)
	for _, r := range []wave.Record{
		{Number: 1, RunID: "r1", CycleFloor: 0, StartedAt: day(10), EndedAt: &ended1},
		{Number: 2, RunID: "r2", CycleFloor: 4, StartedAt: day(12), EndedAt: &ended2},
		{Number: 3, RunID: "r3", CycleFloor: 8, StartedAt: day(14)},
	} {
		if err := p.store().Save(r); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestWaveNoise_PoolsTheVarianceWithinEachWave(t *testing.T) {
	t.Parallel()
	p := pooledNoisePlane(t)
	h := newWaveHarness()

	rc := h.run("noise", "--json", "--project-root", p.root)

	got := decodeNoise(t, h, rc)
	scout := got.Rows[0]
	if scout.Metric != "scout call duration" || scout.N != 8 || math.Abs(scout.SLog-0.566) > 0.005 {
		t.Errorf("scout row %+v, want n 8 and the within-wave s_log 0.566: the two waves share one spread around means 10 times apart", scout)
	}
}

func TestWaveNoise_RefusesAnUnknownFlagAndAZeroLast(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	for name, args := range map[string][]string{
		"unknown flag":     {"noise", "--bogus"},
		"zero last":        {"noise", "--last", "0"},
		"negative last":    {"noise", "--last", "-3"},
		"last not number":  {"noise", "--last", "ten"},
		"last without val": {"noise", "--last"},
		"operand":          {"noise", "extra"},
	} {
		h := newWaveHarness()

		rc := h.run(append(args, "--project-root", p.root)...)

		if rc != exitUsage || h.stdout.Len() != 0 || !strings.Contains(h.stderr.String(), wavePrefix) || strings.Contains(h.stderr.String(), "unknown sub-verb") {
			t.Errorf("%s: rc = %d stdout %q stderr %q, want exitUsage, no report and the wave prefix", name, rc, h.stdout.String(), h.stderr.String())
		}
	}
}

func TestWaveNoise_ReportsAPlaneThatCannotBeResolvedOrRead(t *testing.T) {
	t.Parallel()
	p := noisePlane(t)
	h := newWaveHarness()
	h.rootErr = io.ErrUnexpectedEOF
	if rc := h.run("noise", "--project-root", p.root); rc != exitIO {
		t.Errorf("unresolvable root: rc = %d, want exitIO", rc)
	}

	broken := noisePlane(t)
	broken.write(".evolve/waves/wave-4.json", "{not json")
	h = newWaveHarness()
	if rc := h.run("noise", "--project-root", broken.root); rc != exitIO {
		t.Errorf("unreadable wave records: rc = %d, want exitIO", rc)
	}

	noRuns := noisePlane(t)
	if err := os.RemoveAll(filepath.Join(noRuns.evolveDir(), "runs")); err != nil {
		t.Fatal(err)
	}
	h = newWaveHarness()
	if rc := h.run("noise", "--project-root", noRuns.root); rc != exitIO {
		t.Errorf("no runs dir: rc = %d, want exitIO", rc)
	}
}

func TestWaveNoise_WithNoClosedWaveStillPrintsTheLaneRows(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.write(".evolve/runs/cycle-1/signals.ndjson", spanSignals(sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T10:10:00Z", "PASS"}))
	h := newWaveHarness()

	rc := h.run("noise", "--project-root", p.root)

	if rc != 0 || !strings.Contains(h.stdout.String(), "no closed wave") || !strings.Contains(h.stdout.String(), "lane time, all started cycles: n 0, n too small") {
		t.Errorf("rc = %d, output %q, want a no-closed-wave header and the lane rows", rc, h.stdout.String())
	}
}

func TestWaveNoise_TheTextRowPutsEachValueInItsColumn(t *testing.T) {
	t.Parallel()
	p := pooledNoisePlane(t)
	h := newWaveHarness()

	rc := h.run("noise", "--project-root", p.root)

	want := "scout call duration: n 8, geo mean 6m19s, s_log 0.57, MDE 3.10x, n per arm 20% 155, 2x 11\n"
	if rc != 0 || !strings.Contains(h.stdout.String(), want) {
		t.Errorf("rc = %d, output:\n%s\nwant the line %q (the s_log, the MDE and the two n per arm, each in its own column)", rc, h.stdout.String(), want)
	}
}
