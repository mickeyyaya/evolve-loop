package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/latledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

var (
	errNoRoot   = errors.New("no root")
	errDiskGone = errors.New("disk gone")
)

func changePlane(t *testing.T) wavePlane {
	t.Helper()
	return layeredPlane(t, layeredWave{10, 40 * time.Minute}, layeredWave{10, 40 * time.Minute}, layeredWave{10, 20 * time.Minute})
}

func ledgerRows(t *testing.T, p wavePlane) []latledger.Row {
	t.Helper()
	rows, err := latledger.Store{Path: filepath.Join(p.evolveDir(), "latency", "changes.ndjson")}.List()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func addChange(h *waveHarness, p wavePlane, extra ...string) int {
	args := append([]string{"change", "add", "--id", "t2a", "--layer", "L2", "--segment", "build", "--method", "wave", "--after", "3", "--project-root", p.root}, extra...)
	return h.run(args...)
}

func TestChangeAdd_ComputesTheRowFromTheWaveRecordsAndAppendsIt(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := addChange(h, p)

	if rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	rows := ledgerRows(t, p)
	if len(rows) != 1 {
		t.Fatalf("%d rows, want 1", len(rows))
	}
	row := rows[0]
	if row.ID != "t2a" || row.Kind != "landing" || row.Wave != 2 || row.Layer != "L2" || row.Segment != "build" || row.Method != "wave" {
		t.Errorf("identity = %+v, want the landing wave 2, the wave before the first wave after", row)
	}
	if len(row.Baseline.Waves) != 1 || row.Baseline.Waves[0] != 1 || row.Baseline.N != 10 || len(row.After.Waves) != 1 || row.After.Waves[0] != 3 || row.After.N != 10 {
		t.Errorf("baseline %+v after %+v, want wave 1 against wave 3, 10 cycles each", row.Baseline, row.After)
	}
	if row.Verdict != latverdict.Different || !row.Gain() || row.Hub != p.root || !row.RecordedAt.Equal(waveTestClock) {
		t.Errorf("row = %+v, want a DIFFERENT gain at the hub and the clock", row)
	}
	if !strings.Contains(h.stdout.String(), "t2a: DIFFERENT") {
		t.Errorf("stdout = %q", h.stdout.String())
	}
}

func TestChangeAdd_JSONPrintsTheRow(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := addChange(h, p, "--json", "--kind", "enforce-flip")

	var row latledger.Row
	if err := json.Unmarshal(h.stdout.Bytes(), &row); err != nil || rc != 0 || row.Kind != "enforce-flip" || row.Verdict != latverdict.Different {
		t.Errorf("rc %d err %v row %+v", rc, err, row)
	}
}

func TestChangeAdd_AClosedWaveAndTheOpenWaveAfterItBothCount(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "add", "--id", "t6", "--layer", "L2", "--segment", "build", "--method", "wave", "--after", "2,3", "--project-root", p.root)

	rows := ledgerRows(t, p)
	if rc != 0 || len(rows) != 1 || rows[0].After.N != 20 {
		t.Errorf("rc %d rows %+v, want 20 after cycles: wave 2 closed and wave 3 open", rc, rows)
	}
}

func TestChangeWaves_TheBaselineIsTheReferenceWindowOfTheLandingWave(t *testing.T) {
	t.Parallel()
	records := closedWaves(1, 2, 3, 4, 5, 6)
	records[3].EndedAt = nil
	landing, baseline, err := changeWaves(records, []int{6})
	if err != nil || landing != 5 || !slices.Equal(baseline, []int{1, 2, 3}) {
		t.Errorf("landing %d baseline %v err %v, want landing 5 over waves 1 2 3", landing, baseline, err)
	}
	landing, baseline, err = changeWaves(records, []int{5})
	if err != nil || landing != 4 || !slices.Equal(baseline, []int{1, 2, 3}) {
		t.Errorf("landing %d baseline %v err %v, want landing 4 over waves 1 2 3", landing, baseline, err)
	}
	if _, baseline, _ = changeWaves(records, []int{4}); !slices.Equal(baseline, []int{1, 2}) {
		t.Errorf("baseline %v, want 1 2", baseline)
	}
}

func TestChangeAdd_NoBaselineWaveIsNotMeasured(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "add", "--id", "t1", "--layer", "L2", "--segment", "build", "--method", "wave", "--after", "2", "--project-root", p.root)

	rows := ledgerRows(t, p)
	if rc != 0 || len(rows) != 1 || rows[0].Verdict != latverdict.NotMeasured || rows[0].Wave != 1 {
		t.Errorf("rc %d rows %+v, want one not-measured row for the landing wave 1", rc, rows)
	}
}

func TestChangeAdd_ASegmentNoCycleHadIsNotMeasured(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "add", "--id", "t1", "--layer", "L2", "--segment", "ship", "--method", "wave", "--after", "3", "--project-root", p.root)

	if rows := ledgerRows(t, p); rc != 0 || len(rows) != 1 || rows[0].Verdict != latverdict.NotMeasured {
		t.Errorf("rc %d rows %+v, want not measured: no cycle ran ship", rc, rows)
	}
}

func TestChangeAdd_AShadowRowStaysUnknown(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "add", "--id", "t4d", "--layer", "L2", "--segment", "build", "--method", "shadow", "--after", "3", "--project-root", p.root)

	if rows := ledgerRows(t, p); rc != 0 || len(rows) != 1 || rows[0].Verdict != latverdict.Unknown {
		t.Errorf("rc %d rows %+v, want UNKNOWN for a shadow row", rc, rows)
	}
}

func TestChangeAdd_TheLaneLayerReadsTheLaneSeries(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "add", "--id", "t5", "--layer", "L3", "--segment", "lane", "--method", "ab", "--after", "3", "--project-root", p.root)

	if rows := ledgerRows(t, p); rc != 0 || len(rows) != 1 || rows[0].Baseline.N != 10 || rows[0].Verdict != latverdict.Different {
		t.Errorf("rc %d rows %+v", rc, rows)
	}
}

func TestChangeAdd_RefusesABadRequestAndWritesNoRow(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	base := []string{"change", "add", "--id", "t2a", "--layer", "L2", "--segment", "build", "--method", "wave", "--after", "3"}
	swap := func(flag, value string) []string {
		out := append([]string{}, base...)
		for i, a := range out {
			if a == flag {
				out[i+1] = value
			}
		}
		return append(out, "--project-root", p.root)
	}
	cases := map[string][]string{
		"no id":                                swap("--id", ""),
		"a bad layer":                          swap("--layer", "L1"),
		"a bad method":                         swap("--method", "guess"),
		"no segment":                           swap("--segment", ""),
		"an unrecorded wave":                   swap("--after", "9"),
		"a bad wave":                           swap("--after", "x"),
		"a wave of zero":                       swap("--after", "0"),
		"no wave after":                        swap("--after", ""),
		"a stray operand":                      append(append([]string{}, swap("--id", "t2a")...), "extra"),
		"an unknown flag":                      append(append([]string{}, swap("--id", "t2a")...), "--nope"),
		"the first wave has no wave before it": swap("--after", "1"),
	}
	for name, args := range cases {
		h := newWaveHarness()
		if rc := h.run(args...); rc != exitUsage {
			t.Errorf("%s: rc = %d, want %d; stderr %s", name, rc, exitUsage, h.stderr.String())
		}
	}
	if rows := ledgerRows(t, p); len(rows) != 0 {
		t.Errorf("%d rows written by refused requests", len(rows))
	}
}

func TestChangeAdd_ALedgerThatCannotBeWrittenIsAnIOError(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	p.write(".evolve/latency", "a file where the directory should be")
	h := newWaveHarness()
	if rc := addChange(h, p); rc != exitIO {
		t.Errorf("rc = %d, want %d; stderr %s", rc, exitIO, h.stderr.String())
	}
}

func TestChangeAdd_ARootThatFailsIsAnIOError(t *testing.T) {
	t.Parallel()
	h := newWaveHarness()
	h.rootErr = errNoRoot
	args := []string{"change", "add", "--id", "a", "--layer", "L2", "--segment", "build", "--method", "wave", "--after", "3", "--project-root", t.TempDir()}
	if rc := h.run(args...); rc != exitIO {
		t.Errorf("rc = %d, want %d", rc, exitIO)
	}
}

func TestChangeList_PrintsEachRowAndNamesAnEmptyLedger(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()
	if rc := h.run("change", "list", "--project-root", p.root); rc != 0 || !strings.Contains(h.stdout.String(), "no change is recorded") {
		t.Errorf("empty ledger: rc %d out %q", rc, h.stdout.String())
	}
	addChange(newWaveHarness(), p)
	if rc := h.run("change", "list", "--project-root", p.root); rc != 0 || !strings.Contains(h.stdout.String(), "t2a  wave 2  L2 build  wave  DIFFERENT -45.3%") {
		t.Errorf("list: rc %d out %q", rc, h.stdout.String())
	}
	if rc := h.run("change", "list", "--json", "--project-root", p.root); rc != 0 {
		t.Fatalf("json: rc %d", rc)
	}
	var rows []latledger.Row
	if err := json.Unmarshal(h.stdout.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Errorf("json rows %v err %v", rows, err)
	}
}

func TestChangeList_AnEmptyLedgerIsAnEmptyJSONList(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()
	if rc := h.run("change", "list", "--json", "--project-root", p.root); rc != 0 || strings.TrimSpace(h.stdout.String()) != "[]" {
		t.Errorf("rc %d out %q, want []", rc, h.stdout.String())
	}
}

func TestChangeShow_ANamedChangeWithNoRowIsNotMeasured(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()

	rc := h.run("change", "show", "t9z", "--project-root", p.root)

	if rc != 0 || strings.TrimSpace(h.stdout.String()) != "t9z: not measured (no row in the ledger)" {
		t.Errorf("rc %d out %q", rc, h.stdout.String())
	}
	h2 := newWaveHarness()
	rc = h2.run("change", "show", "t9z", "--json", "--project-root", p.root)
	var row latledger.Row
	if err := json.Unmarshal(h2.stdout.Bytes(), &row); err != nil || rc != 0 || row.ID != "t9z" || row.Verdict != latverdict.NotMeasured {
		t.Errorf("json: rc %d err %v row %+v", rc, err, row)
	}
}

func TestChangeShow_PrintsTheLatestRowWithItsSamples(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	addChange(newWaveHarness(), p)
	h := newWaveHarness()

	rc := h.run("change", "show", "t2a", "--project-root", p.root)

	out := h.stdout.String()
	for _, want := range []string{"t2a: DIFFERENT", "p Mann-Whitney", "p Kolmogorov-Smirnov", "noise floor 10%", "baseline waves 1  n 10  p50 40m28s", "after waves 3  n 10  p50", "samples after"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	h2 := newWaveHarness()
	rc2 := h2.run("change", "show", "t2a", "--json", "--project-root", p.root)
	var row latledger.Row
	if err := json.Unmarshal(h2.stdout.Bytes(), &row); err != nil || rc != 0 || rc2 != 0 || len(row.After.Samples) != 10 {
		t.Errorf("json: rc %d err %v samples %d", rc2, err, len(row.After.Samples))
	}
}

func TestChangeVerbs_RefuseWhatTheyCannotRead(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	cases := map[string][]string{
		"no sub-verb":          {"change"},
		"an unknown sub-verb":  {"change", "drop"},
		"list with an operand": {"change", "list", "x"},
		"show with no id":      {"change", "show"},
		"show with two ids":    {"change", "show", "a", "b"},
		"list with a bad flag": {"change", "list", "--nope"},
		"show with a bad flag": {"change", "show", "a", "--nope"},
	}
	for name, args := range cases {
		h := newWaveHarness()
		if rc := h.run(append(args, "--project-root", p.root)...); rc != exitUsage {
			t.Errorf("%s: rc = %d, want %d; stderr %s", name, rc, exitUsage, h.stderr.String())
		}
	}
}

func TestChangeVerbs_ASubVerbIsRequired(t *testing.T) {
	t.Parallel()
	h := newWaveHarness()
	if rc := h.run("change"); rc != exitUsage || !strings.Contains(h.stderr.String(), "add, list or show") {
		t.Errorf("rc %d stderr %s", rc, h.stderr.String())
	}
}

func TestChangeAdd_ABadKindIsRefused(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	h := newWaveHarness()
	if rc := addChange(h, p, "--kind", "guess"); rc != exitUsage {
		t.Errorf("rc = %d, want %d", rc, exitUsage)
	}
}

func TestChangeAdd_ACycleReadThatFailsFailsTheRowOfEitherSide(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	records, err := p.store().Records()
	if err != nil {
		t.Fatal(err)
	}
	plane := wavePlaneDirs{root: p.root, evolveDir: p.evolveDir(), store: p.store()}
	failing := func(string, int, int) ([]lanetime.Cycle, []string, error) { return nil, nil, errDiskGone }
	for name, baseline := range map[string][]int{"baseline": {1}, "after": nil} {
		spec := latledger.Spec{Layer: "L2", Segment: "build", Wave: 2, BaselineWaves: baseline, AfterWaves: []int{3}}
		if _, err := computeChangeRow(waveSource{read: failing, plane: plane, records: records}, spec); !errors.Is(err, errDiskGone) {
			t.Errorf("%s: err = %v, want the reader's error", name, err)
		}
	}
}

func TestChangeVerbs_ABadLedgerIsAnIOError(t *testing.T) {
	t.Parallel()
	p := changePlane(t)
	p.write(".evolve/latency/changes.ndjson", "{broken\n")
	for _, args := range [][]string{{"change", "list"}, {"change", "show", "a"}} {
		h := newWaveHarness()
		if rc := h.run(append(args, "--project-root", p.root)...); rc != exitIO {
			t.Errorf("%v: rc = %d, want %d", args, rc, exitIO)
		}
	}
}

func TestChangeVerbs_ARootThatFailsIsAnIOError(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"change", "list"}, {"change", "show", "a"}} {
		h := newWaveHarness()
		h.rootErr = errNoRoot
		if rc := h.run(append(args, "--project-root", t.TempDir())...); rc != exitIO {
			t.Errorf("%v: rc = %d, want %d", args, rc, exitIO)
		}
	}
}
