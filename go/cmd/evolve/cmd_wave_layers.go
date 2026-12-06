package main

import (
	"fmt"
	"io"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/latledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/layerreport"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	layersFlag          = "--layers"
	defaultReferenceMax = 3
	percentScale        = 100
	latencyNoiseFloor   = latverdict.DefaultNoiseFloor
)

type waveSource struct {
	read    cycleReader
	plane   wavePlaneDirs
	records []wave.Record
}

type layersQuery struct {
	waveSource
	req   latencyRequest
	refs  []int
	scope latencyScope
	now   time.Time
}

type waveLayersReport struct {
	Wave           int            `json:"wave,omitempty"`
	ReferenceWaves []int          `json:"reference_waves"`
	Slots          lanetime.Slots `json:"slots"`
	layerreport.Report
	Ledger   []latledger.Row `json:"ledger"`
	Warnings []string        `json:"warnings,omitempty"`
}

func runWaveLatencyOrLayers(env waveEnv, args []string, stdout, stderr io.Writer) int {
	if i := slices.Index(args, layersFlag); i >= 0 {
		return runWaveLayers(env, slices.Delete(slices.Clone(args), i, i+1), stdout, stderr)
	}
	return runWaveLatency(env, args, stdout, stderr)
}

func waveIOError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
	return exitIO
}

func parseWaveList(flag, value string) ([]int, error) {
	if value == "" {
		return nil, nil
	}
	var waves []int
	for _, part := range strings.Split(value, ",") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("%s wants wave numbers from 1 up, got %q", flag, value)
		}
		waves = append(waves, n)
	}
	slices.Sort(waves)
	return slices.Compact(waves), nil
}

func runWaveLayers(env waveEnv, args []string, stdout, stderr io.Writer) int {
	var projectRoot, waveFlag, cyclesFlag, refFlag string
	var asJSON bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &asJSON}).Values(map[string]*string{"--project-root": &projectRoot, "--wave": &waveFlag, "--cycles": &cyclesFlag, "--ref": &refFlag}).Parse(args)
	if err == nil && len(operands) > 0 {
		err = fmt.Errorf("unexpected argument %q", operands[0])
	}
	var req latencyRequest
	var refs []int
	if err == nil {
		req, err = parseLatencyRequest(waveFlag, cyclesFlag)
	}
	if err == nil {
		refs, err = parseWaveList("--ref", refFlag)
	}
	if err != nil {
		return waveUsageError(stderr, err)
	}
	plane, err := resolveWavePlane(env, projectRoot, stderr)
	var records []wave.Record
	if err == nil {
		records, err = plane.store.Records()
	}
	if err != nil {
		return waveIOError(stderr, err)
	}
	source := waveSource{read: lanetime.ReadCycles, plane: plane, records: records}
	return writeWaveLayers(layersQuery{waveSource: source, req: req, refs: refs, now: env.now()}, asJSON, stdout, stderr)
}

func writeWaveLayers(q layersQuery, asJSON bool, stdout, stderr io.Writer) int {
	scope, err := q.req.scope(q.records)
	if err == nil {
		q.scope = scope
		q.refs, err = referenceWaves(q.records, scope, q.refs)
	}
	if err != nil {
		return waveUsageError(stderr, err)
	}
	report, err := buildWaveLayers(q)
	if err != nil {
		return waveIOError(stderr, err)
	}
	if asJSON {
		return writeWaveJSON(report, stdout, stderr)
	}
	writeWaveLayersText(stdout, report)
	return 0
}

func referenceWaves(records []wave.Record, scope latencyScope, asked []int) ([]int, error) {
	if len(asked) > 0 {
		for _, n := range asked {
			if recordIndex(records, n) < 0 {
				return nil, fmt.Errorf("wave %d is not recorded", n)
			}
		}
		return asked, nil
	}
	var refs []int
	for i := len(records) - 1; i >= 0 && len(refs) < defaultReferenceMax; i-- {
		if records[i].EndedAt != nil && records[i].Number < scope.wave {
			refs = append([]int{records[i].Number}, refs...)
		}
	}
	return refs, nil
}

func recordIndex(records []wave.Record, number int) int {
	return slices.IndexFunc(records, func(r wave.Record) bool { return r.Number == number })
}

type cycleReader func(evolveDir string, floor, ceiling int) ([]lanetime.Cycle, []string, error)

func (src waveSource) collect(numbers []int) (layerreport.Collected, error) {
	if len(numbers) == 0 {
		return layerreport.Collected{}, nil
	}
	var bounds []wave.Bounds
	floor, ceiling, open := math.MaxInt, 0, false
	for _, n := range numbers {
		b := wave.BoundsOf(src.records, recordIndex(src.records, n))
		bounds = append(bounds, b)
		floor, ceiling, open = min(floor, b.Floor), max(ceiling, b.Ceiling), open || b.Ceiling == 0
	}
	if open {
		ceiling = 0
	}
	all, _, err := src.read(src.plane.evolveDir, floor, ceiling)
	if err != nil {
		return layerreport.Collected{}, err
	}
	var in []lanetime.Cycle
	for _, c := range all {
		if slices.ContainsFunc(bounds, func(b wave.Bounds) bool { return b.Holds(c.ID) }) {
			in = append(in, c)
		}
	}
	return layerreport.Collect(in), nil
}

func ledgerStoreOf(plane wavePlaneDirs) latledger.Store {
	return latledger.Store{Path: filepath.Join(plane.evolveDir, "latency", "changes.ndjson")}
}

func buildWaveLayers(q layersQuery) (waveLayersReport, error) {
	base, in, err := buildWaveLatency(q.plane, q.scope, q.now)
	if err != nil {
		return waveLayersReport{}, err
	}
	ref, err := q.collect(q.refs)
	if err != nil {
		return waveLayersReport{}, err
	}
	rows, err := ledgerStoreOf(q.plane).List()
	if err != nil {
		return waveLayersReport{}, err
	}
	current := layerreport.Collect(in)
	report := waveLayersReport{Wave: q.scope.wave, ReferenceWaves: q.refs, Slots: base.Slots, Report: layerreport.Build(current, ref, latencyNoiseFloor), Warnings: base.Warnings}
	for _, r := range rows {
		if q.scope.wave > 0 && r.Wave == q.scope.wave {
			report.Ledger = append(report.Ledger, r)
		}
	}
	report.Warnings = append(report.Warnings, skippedWarning("", current.Skipped)...)
	report.Warnings = append(report.Warnings, skippedWarning("reference ", ref.Skipped)...)
	return report, nil
}

func skippedWarning(label string, ids []int) []string {
	if len(ids) == 0 {
		return nil
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = strconv.Itoa(id)
	}
	return []string{fmt.Sprintf("%scycle(s) %s skipped: a span ends before it starts", label, strings.Join(names, ", "))}
}

func writeWaveLayersText(w io.Writer, r waveLayersReport) {
	fmt.Fprintf(w, "%s: layers (%s)\n", layersSubject(r.Wave), referenceText(r.ReferenceWaves))
	writeLayersSlots(w, r.Slots)
	lane := r.Lane
	fmt.Fprintf(w, "L3 lane   n=%d  p50 %s  ref p50 %s  %s\n", lane.N, secondsOf(lane.P50, "n too small"), secondsOf(lane.RefP50, "n/a"), layerVerdictText(lane))
	writeLayerRows(w, layerTable{label: "L2 path", timeHead: "p50", layer: "L2"}, r.Rows)
	writeLayerRows(w, layerTable{label: "L0 path", timeHead: "excl p50", layer: "L0"}, r.Rows)
	writeLayersResidual(w, r.Residual)
	writeLayersLedger(w, r.Ledger)
	for _, warning := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
}

func layersSubject(number int) string {
	if number == 0 {
		return "cycles"
	}
	return fmt.Sprintf("wave %d", number)
}

func referenceText(waves []int) string {
	if len(waves) == 0 {
		return "no reference"
	}
	names := make([]string, len(waves))
	for i, n := range waves {
		names[i] = strconv.Itoa(n)
	}
	if len(waves) == 1 {
		return "reference: wave " + names[0]
	}
	return "reference: waves " + strings.Join(names, ", ")
}

func writeLayersSlots(w io.Writer, s lanetime.Slots) {
	if s.Window == 0 {
		fmt.Fprintln(w, "L4 wave   no orchestration sample lies in the window")
		return
	}
	fmt.Fprintf(w, "L4 wave   window %s  avg live %.2f of %.2f\n", roundSecond(s.Window), s.AvgLive, s.CapacitySlotHours/s.Window.Hours())
}

func secondsOf(v *float64, none string) string {
	if v == nil {
		return none
	}
	return roundSecond(time.Duration(*v * float64(time.Second))).String()
}

func layerVerdictText(r layerreport.Row) string {
	if r.Verdict == latverdict.Unknown {
		return fmt.Sprintf("UNKNOWN (p=%.2f)", r.P)
	}
	return verdictText(r.Verdict, r.DeltaPct)
}

type layerTable struct{ label, timeHead, layer string }

func writeLayerRows(w io.Writer, t layerTable, rows []layerreport.Row) {
	label, timeHead := t.label, t.timeHead
	var in []layerreport.Row
	width := len("segment")
	for _, r := range rows {
		if r.Layer == t.layer {
			in = append(in, r)
			width = max(width, len(r.Segment))
		}
	}
	if len(in) == 0 {
		return
	}
	fmt.Fprintf(w, "%-9s %-*s %9s %5s %4s %9s  %s\n", label, width, "segment", timeHead, "rate", "n", "ref p50", "verdict")
	for _, r := range in {
		fmt.Fprintf(w, "%-9s %-*s %9s %5.2f %4d %9s  %s\n", "", width, r.Segment, secondsOf(r.P50, "n too small"), r.Rate, r.N, secondsOf(r.RefP50, "n/a"), layerVerdictText(r))
	}
}

func writeLayersResidual(w io.Writer, rows []layerreport.ResidualRow) {
	if len(rows) == 0 {
		return
	}
	parts := make([]string, len(rows))
	for i, r := range rows {
		parts[i] = fmt.Sprintf("%s %.1f%%", r.Phase, r.Share*percentScale)
	}
	fmt.Fprintf(w, "residual  %s\n", strings.Join(parts, "  "))
}

func writeLayersLedger(w io.Writer, rows []latledger.Row) {
	if len(rows) == 0 {
		fmt.Fprintln(w, "ledger    no row this wave")
		return
	}
	for i, r := range rows {
		label := "ledger"
		if i > 0 {
			label = ""
		}
		fmt.Fprintf(w, "%-9s %s %s %s %s\n", label, r.ID, changeVerdictText(r), r.Layer, r.Segment)
	}
}

func changeVerdictText(r latledger.Row) string {
	return verdictText(r.Verdict, r.DeltaPct)
}

func verdictText(v latverdict.Verdict, deltaPct float64) string {
	if v == latverdict.Different {
		return fmt.Sprintf("%s %+.1f%%", v, deltaPct)
	}
	return string(v)
}
