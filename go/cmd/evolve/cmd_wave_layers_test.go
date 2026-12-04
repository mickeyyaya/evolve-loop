package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/latledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/layerreport"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

type layeredWave struct {
	cycles int
	build  time.Duration
}

func layeredPlane(t *testing.T, waves ...layeredWave) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	p.write(".evolve/signals.ndjson", `{"ts":"2026-10-19T10:00:00Z","kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"1","target":"4"}}`+"\n"+
		`{"ts":"2026-10-19T11:30:00Z","kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"0","target":"4"}}`+"\n")
	base := time.Date(2026, 10, 19, 10, 10, 0, 0, time.UTC)
	id := 0
	for n, w := range waves {
		floor := id
		for i := 0; i < w.cycles; i++ {
			id++
			buildEnd := base.Add(w.build + time.Duration(id)*5*time.Second).Format(time.RFC3339)
			lock := `{"schema_version":"signal/1.0","ts":"2026-10-19T10:28:00Z","phase":"build","kind":"host.lock","code":"HOST_VERIFY_LOCK_WAIT","fields":{"wait_ms":"180000"}}` + "\n"
			dir := fmt.Sprintf(".evolve/runs/cycle-%d/", id)
			p.write(dir+"signals.ndjson", spanSignals(
				sampledSpan{"scout", "2026-10-19T10:00:00Z", "2026-10-19T10:10:00Z", "PASS"},
				sampledSpan{"build", "2026-10-19T10:10:00Z", buildEnd, "PASS"},
			)+lock)
			p.write(dir+"llm-calls.ndjson", `{"schema_version":2,"phase":"build","cli":"claude-tmux","started_at":"2026-10-19T10:12:00Z","ended_at":"2026-10-19T10:22:00Z","duration_ms":600000}`+"\n")
		}
		rec := wave.Record{Number: n + 1, RunID: fmt.Sprintf("run-%d", n+1), CycleFloor: floor, StartedAt: time.Date(2026, 10, 19, 9+n, 0, 0, 0, time.UTC)}
		if n < len(waves)-1 {
			end := rec.StartedAt.Add(50 * time.Minute)
			rec.EndedAt = &end
		}
		if err := p.store().Save(rec); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func decodeLayers(t *testing.T, h *waveHarness, rc int) waveLayersReport {
	t.Helper()
	var got waveLayersReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\nstdout %s\nstderr %s", rc, err, h.stdout.String(), h.stderr.String())
	}
	return got
}

func layerRow(t *testing.T, rows []layerreport.Row, layer, segment string) layerreport.Row {
	t.Helper()
	for _, r := range rows {
		if r.Layer == layer && r.Segment == segment {
			return r
		}
	}
	t.Fatalf("no row %s %s in %+v", layer, segment, rows)
	return layerreport.Row{}
}

func TestLayeredReport_PrintsThePathOfEachLayer(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	h := newWaveHarness()

	rc := h.run("latency", "--layers", "--wave", "2", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	for _, want := range []string{
		"wave 2: layers (reference: wave 1)",
		"L4 wave",
		"L3 lane   n=10  p50 31m18s  ref p50 50m28s  DIFFERENT -38.0%",
		"DIFFERENT -47.4%",
		"L2 path   segment",
		"L0 path   segment",
		"build call",
		"build lock wait",
		"residual",
		"ledger    no row this wave",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Index(out, "L3 lane") > strings.Index(out, "L2 path") || strings.Index(out, "L2 path") > strings.Index(out, "L0 path") {
		t.Errorf("layers are not in order L3, L2, L0:\n%s", out)
	}
}

func TestLayeredReport_JSONHoldsTheSameRowsWithTheirVerdicts(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	h := newWaveHarness()

	rc := h.run("latency", "--layers", "--wave", "2", "--json", "--project-root", p.root)

	got := decodeLayers(t, h, rc)
	if got.Wave != 2 || len(got.ReferenceWaves) != 1 || got.ReferenceWaves[0] != 1 || got.Cycles != 10 || got.RefCycles != 10 {
		t.Fatalf("scope = wave %d reference %v cycles %d/%d", got.Wave, got.ReferenceWaves, got.Cycles, got.RefCycles)
	}
	build := layerRow(t, got.Rows, "L2", "build")
	if build.N != 10 || build.RefN != 10 || build.Rate != 1 || build.Verdict != latverdict.Different || build.P50 == nil || *build.P50 != 1277.5 || build.RefP50 == nil || *build.RefP50 != 2427.5 {
		t.Errorf("build row = %+v, want n 10, p50 1277.5 s against 2427.5 s, DIFFERENT", build)
	}
	if call := layerRow(t, got.Rows, "L0", "build call"); call.P50 == nil || *call.P50 != 600 || call.Verdict != latverdict.Same {
		t.Errorf("call row = %+v, want p50 600 s and SAME", call)
	}
}

func TestLayeredReport_SmallSampleSaysNTooSmall(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{5, 20 * time.Minute})
	h := newWaveHarness()

	rc := h.run("latency", "--layers", "--wave", "2", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	if !strings.Contains(out, "n too small") {
		t.Errorf("output lacks the words n too small:\n%s", out)
	}
	if strings.Contains(out, "DIFFERENT") || strings.Contains(out, "SAME") {
		t.Errorf("a sample under 8 gets no verdict:\n%s", out)
	}
	h2 := newWaveHarness()
	got := decodeLayers(t, h2, h2.run("latency", "--layers", "--wave", "2", "--json", "--project-root", p.root))
	if build := layerRow(t, got.Rows, "L2", "build"); build.P50 != nil || build.N != 5 || build.Verdict != latverdict.NTooSmall {
		t.Errorf("build row = %+v, want no p50 and n too small", build)
	}
}

func TestLayeredReport_WithoutAReferenceItSaysSo(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute})
	h := newWaveHarness()

	rc := h.run("latency", "--layers", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 || !strings.Contains(out, "no reference") || strings.Contains(out, "(reference:") {
		t.Errorf("rc %d output:\n%s", rc, out)
	}
}

func TestLayeredReport_RefNamesTheReferenceWaves(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	h := newWaveHarness()

	got := decodeLayers(t, h, h.run("latency", "--layers", "--wave", "3", "--ref", "1", "--json", "--project-root", p.root))
	if len(got.ReferenceWaves) != 1 || got.ReferenceWaves[0] != 1 || got.RefCycles != 10 {
		t.Errorf("reference = %v cycles %d, want wave 1 only", got.ReferenceWaves, got.RefCycles)
	}
	h2 := newWaveHarness()
	both := decodeLayers(t, h2, h2.run("latency", "--layers", "--wave", "3", "--json", "--project-root", p.root))
	if len(both.ReferenceWaves) != 2 || both.RefCycles != 20 {
		t.Errorf("default reference = %v cycles %d, want the two closed waves before", both.ReferenceWaves, both.RefCycles)
	}
}

func TestLayeredReport_TheLedgerRowsOfTheWaveAreListed(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	store := latledger.Store{Path: filepath.Join(p.evolveDir(), "latency", "changes.ndjson")}
	for _, r := range []latledger.Row{
		{ID: "t2a", Wave: 2, Layer: "L2", Segment: "build", Verdict: latverdict.Different, DeltaPct: -47.4},
		{ID: "t4d", Wave: 3, Layer: "L2", Segment: "ship", Verdict: latverdict.NotMeasured},
	} {
		if err := store.Append(r); err != nil {
			t.Fatal(err)
		}
	}
	h := newWaveHarness()

	rc := h.run("latency", "--layers", "--wave", "2", "--project-root", p.root)

	out := h.stdout.String()
	if rc != 0 || !strings.Contains(out, "ledger    t2a DIFFERENT -47.4% L2 build") || strings.Contains(out, "t4d") {
		t.Errorf("rc %d output:\n%s", rc, out)
	}
}

func TestLayeredReport_ACycleRangeNeedsNoWaveRecord(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute})
	h := newWaveHarness()

	got := decodeLayers(t, h, h.run("latency", "--layers", "--cycles", "1-4", "--json", "--project-root", p.root))
	if got.Wave != 0 || got.Cycles != 4 || len(got.ReferenceWaves) != 0 {
		t.Errorf("scope = wave %d cycles %d reference %v", got.Wave, got.Cycles, got.ReferenceWaves)
	}
}

func TestLayeredReport_ASkippedCycleIsAWarning(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute})
	p.write(".evolve/runs/cycle-3/signals.ndjson", spanSignals(sampledSpan{"build", "2026-10-19T10:40:00Z", "2026-10-19T10:10:00Z", "PASS"}))
	h := newWaveHarness()

	got := decodeLayers(t, h, h.run("latency", "--layers", "--json", "--project-root", p.root))
	if got.Cycles != 9 || !strings.Contains(strings.Join(got.Warnings, "|"), "cycle(s) 3 skipped") {
		t.Errorf("cycles %d warnings %v", got.Cycles, got.Warnings)
	}
}

func TestLayeredReport_RefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	cases := map[string][]string{
		"a bad reference":         {"latency", "--layers", "--ref", "x"},
		"a reference of zero":     {"latency", "--layers", "--ref", "0"},
		"an unrecorded reference": {"latency", "--layers", "--ref", "9"},
		"the check flag":          {"latency", "--layers", "--check"},
		"both scopes":             {"latency", "--layers", "--wave", "1", "--cycles", "1-2"},
		"a stray operand":         {"latency", "--layers", "extra"},
		"ref without layers":      {"latency", "--ref", "1"},
	}
	for name, args := range cases {
		h := newWaveHarness()
		if rc := h.run(append(args, "--project-root", p.root)...); rc != exitUsage {
			t.Errorf("%s: rc = %d, want %d; stderr %s", name, rc, exitUsage, h.stderr.String())
		}
	}
}

func TestLayeredReport_ARootThatFailsIsAnIOError(t *testing.T) {
	t.Parallel()
	h := newWaveHarness()
	h.rootErr = fmt.Errorf("no root")
	if rc := h.run("latency", "--layers", "--project-root", t.TempDir()); rc != exitIO {
		t.Errorf("rc = %d, want %d", rc, exitIO)
	}
}

func TestLayeredReport_NoRecordedWaveIsAUsageError(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	h := newWaveHarness()
	if rc := h.run("latency", "--layers", "--project-root", p.root); rc != exitUsage {
		t.Errorf("rc = %d, want %d: %s", rc, exitUsage, h.stderr.String())
	}
}

func TestLayeredReport_ABadLedgerIsAnIOError(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute})
	p.write(".evolve/latency/changes.ndjson", "{broken\n")
	h := newWaveHarness()
	if rc := h.run("latency", "--layers", "--project-root", p.root); rc != exitIO {
		t.Errorf("rc = %d, want %d: %s", rc, exitIO, h.stderr.String())
	}
}

func TestLayeredReport_ACycleRangePrintsItsOwnSubjectAndTheDefaultReferenceNamesEachWave(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	h := newWaveHarness()
	if rc := h.run("latency", "--layers", "--cycles", "1-4", "--project-root", p.root); rc != 0 || !strings.HasPrefix(h.stdout.String(), "cycles: layers (no reference)\n") {
		t.Errorf("rc %d output:\n%s", rc, h.stdout.String())
	}
	h2 := newWaveHarness()
	if rc := h2.run("latency", "--layers", "--wave", "3", "--project-root", p.root); rc != 0 || !strings.HasPrefix(h2.stdout.String(), "wave 3: layers (reference: waves 1, 2)\n") {
		t.Errorf("rc %d output:\n%s", rc, h2.stdout.String())
	}
}

func TestLayeredReport_EachLedgerRowOfTheWaveGetsItsOwnLine(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	store := latledger.Store{Path: filepath.Join(p.evolveDir(), "latency", "changes.ndjson")}
	for _, id := range []string{"t2a", "t4d"} {
		if err := store.Append(latledger.Row{ID: id, Wave: 2, Layer: "L2", Segment: "ship", Verdict: latverdict.NotMeasured}); err != nil {
			t.Fatal(err)
		}
	}
	h := newWaveHarness()
	if rc := h.run("latency", "--layers", "--wave", "2", "--project-root", p.root); rc != 0 || !strings.Contains(h.stdout.String(), "ledger    t2a not measured L2 ship\n          t4d not measured L2 ship\n") {
		t.Errorf("rc %d output:\n%s", rc, h.stdout.String())
	}
}

func closedWaves(numbers ...int) []wave.Record {
	records := make([]wave.Record, len(numbers))
	for i, n := range numbers {
		ended := waveTestClock.Add(time.Duration(n) * time.Hour)
		records[i] = wave.Record{Number: n, EndedAt: &ended}
	}
	return records
}

func TestReferenceWaves_TheDefaultIsTheLastThreeClosedWavesBeforeTheScope(t *testing.T) {
	t.Parallel()
	got, err := referenceWaves(closedWaves(1, 2, 3, 4, 5), latencyScope{wave: 6}, nil)
	if err != nil || !slices.Equal(got, []int{3, 4, 5}) {
		t.Errorf("reference = %v err %v, want 3 4 5", got, err)
	}
}

func TestReferenceWaves_AnUnendedWaveBeforeTheScopeIsNotAReference(t *testing.T) {
	t.Parallel()
	records := closedWaves(1, 2, 3)
	records[1].EndedAt = nil
	got, err := referenceWaves(records, latencyScope{wave: 4}, nil)
	if err != nil || !slices.Equal(got, []int{1, 3}) {
		t.Errorf("reference = %v err %v, want 1 3", got, err)
	}
}

func TestReferenceWaves_TheScopeWaveAndLaterWavesAreNotReferences(t *testing.T) {
	t.Parallel()
	got, err := referenceWaves(closedWaves(1, 2, 3, 4), latencyScope{wave: 3}, nil)
	if err != nil || !slices.Equal(got, []int{1, 2}) {
		t.Errorf("reference = %v err %v, want 1 2", got, err)
	}
}

func TestLayeredReport_AnUnknownRowShowsItsPValue(t *testing.T) {
	t.Parallel()
	got := layerVerdictText(layerreport.Row{Verdict: latverdict.Unknown, P: 0.034})
	if got != "UNKNOWN (p=0.03)" {
		t.Errorf("text = %q", got)
	}
}

func TestLayeredReport_AReferenceThatCannotBeReadFailsTheBuild(t *testing.T) {
	t.Parallel()
	p := layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
	records, err := p.store().Records()
	if err != nil {
		t.Fatal(err)
	}
	plane := wavePlaneDirs{root: p.root, evolveDir: p.evolveDir(), store: p.store()}
	scope, err := latencyRequest{wave: 2}.scope(records)
	if err != nil {
		t.Fatal(err)
	}
	failing := func(string, int, int) ([]lanetime.Cycle, []string, error) { return nil, nil, errDiskGone }
	if _, err := buildWaveLayers(layersQuery{waveSource: waveSource{read: failing, plane: plane, records: records}, scope: scope, refs: []int{1}}); !errors.Is(err, errDiskGone) {
		t.Errorf("err = %v, want the reader's error", err)
	}
}

func TestLayeredReport_AMissingRunsDirIsAnIOError(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	if err := p.store().Save(wave.Record{Number: 1, RunID: "r1", StartedAt: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()
	if rc := h.run("latency", "--layers", "--project-root", p.root); rc != exitIO {
		t.Errorf("rc = %d, want %d: %s", rc, exitIO, h.stderr.String())
	}
}

func TestLayeredReport_NoRunDirIsAWarningNotAFailure(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	if err := p.store().Save(wave.Record{Number: 1, RunID: "r1", StartedAt: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)}); err != nil {
		t.Fatal(err)
	}
	p.write(".evolve/signals.ndjson", "")
	p.write(".evolve/runs/.keep", "")
	h := newWaveHarness()
	rc := h.run("latency", "--layers", "--project-root", p.root)
	if rc != 0 || !strings.Contains(h.stdout.String(), "no run dir") {
		t.Errorf("rc %d output:\n%s\nstderr %s", rc, h.stdout.String(), h.stderr.String())
	}
}
