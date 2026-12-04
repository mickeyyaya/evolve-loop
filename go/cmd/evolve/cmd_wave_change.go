package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/latledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	defaultChangeKind = "landing"
)

var (
	changeKinds  = []string{defaultChangeKind, "enforce-flip", "config"}
	changeLayers = []string{"L0", "L2", "L3"}
)

var changeVerbs = map[string]func(waveEnv, []string, io.Writer, io.Writer) int{
	"add": runWaveChangeAdd, "list": runWaveChangeList, "show": runWaveChangeShow,
}

func runWaveChange(env waveEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return waveUsageError(stderr, errors.New("change needs a sub-verb: add, list or show"))
	}
	run, ok := changeVerbs[args[0]]
	if !ok {
		return waveUsageError(stderr, fmt.Errorf("unknown change sub-verb %q", args[0]))
	}
	return run(env, args[1:], stdout, stderr)
}

func parseChangeAdd(args []string) (latledger.Spec, string, bool, error) {
	var projectRoot, id, layer, segment, method, after, kind string
	var asJSON bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &asJSON}).Values(map[string]*string{
		"--project-root": &projectRoot, "--id": &id, "--layer": &layer, "--segment": &segment, "--method": &method, "--after": &after, "--kind": &kind,
	}).Parse(args)
	if kind == "" {
		kind = defaultChangeKind
	}
	waves, waveErr := parseWaveList("--after", after)
	switch {
	case err != nil:
	case len(operands) > 0:
		err = fmt.Errorf("unexpected argument %q", operands[0])
	case id == "" || segment == "":
		err = errors.New("--id and --segment are required")
	case !slices.Contains(changeLayers, layer):
		err = fmt.Errorf("--layer wants one of %s, got %q", strings.Join(changeLayers, ", "), layer)
	case !slices.Contains(latledger.Methods, method):
		err = fmt.Errorf("--method wants one of %s, got %q", strings.Join(latledger.Methods, ", "), method)
	case !slices.Contains(changeKinds, kind):
		err = fmt.Errorf("--kind wants one of %s, got %q", strings.Join(changeKinds, ", "), kind)
	case waveErr != nil:
		err = waveErr
	case len(waves) == 0:
		err = errors.New("--after needs the waves after the change")
	}
	spec := latledger.Spec{ID: id, Kind: kind, Layer: layer, Segment: segment, Method: method, AfterWaves: waves}
	return spec, projectRoot, asJSON, err
}

func changeWaves(records []wave.Record, after []int) (int, []int, error) {
	for _, n := range after {
		if recordIndex(records, n) < 0 {
			return 0, nil, fmt.Errorf("wave %d is not recorded", n)
		}
	}
	landing := 0
	for _, r := range records {
		if r.Number < after[0] {
			landing = max(landing, r.Number)
		}
	}
	if landing == 0 {
		return 0, nil, fmt.Errorf("no wave is recorded before wave %d, so no wave holds the change", after[0])
	}
	baseline, err := referenceWaves(records, latencyScope{wave: landing}, nil)
	return landing, baseline, err
}

func runWaveChangeAdd(env waveEnv, args []string, stdout, stderr io.Writer) int {
	spec, projectRoot, asJSON, err := parseChangeAdd(args)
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
	landing, baseline, err := changeWaves(records, spec.AfterWaves)
	if err != nil {
		return waveUsageError(stderr, err)
	}
	spec.Wave, spec.BaselineWaves, spec.Hub, spec.Now, spec.NoiseFloor = landing, baseline, plane.root, env.now(), latencyNoiseFloor
	row, err := computeChangeRow(waveSource{read: lanetime.ReadCycles, plane: plane, records: records}, spec)
	if err == nil {
		err = ledgerStoreOf(plane).Append(row)
	}
	if err != nil {
		return waveIOError(stderr, err)
	}
	return writeChangeRow(stdout, stderr, row, asJSON)
}

func computeChangeRow(src waveSource, spec latledger.Spec) (latledger.Row, error) {
	before, err := src.collect(spec.BaselineWaves)
	if err != nil {
		return latledger.Row{}, err
	}
	after, err := src.collect(spec.AfterWaves)
	if err != nil {
		return latledger.Row{}, err
	}
	return latledger.NewRow(spec, before.Series(spec.Layer, spec.Segment), after.Series(spec.Layer, spec.Segment)), nil
}

func writeChangeRow(stdout, stderr io.Writer, row latledger.Row, asJSON bool) int {
	if asJSON {
		return writeWaveJSON(row, stdout, stderr)
	}
	fmt.Fprintln(stdout, changeHeadline(row))
	return 0
}

func changeHeadline(r latledger.Row) string {
	return fmt.Sprintf("%s: %s (%s %s, wave %d, method %s, kind %s)", r.ID, changeVerdictText(r), r.Layer, r.Segment, r.Wave, r.Method, r.Kind)
}

func parseChangeRead(args []string, wantID bool) (string, string, bool, error) {
	var projectRoot string
	var asJSON bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &asJSON}).Values(map[string]*string{"--project-root": &projectRoot}).Parse(args)
	id := ""
	switch {
	case err != nil:
	case wantID && len(operands) != 1:
		err = errors.New("show wants one change id")
	case !wantID && len(operands) > 0:
		err = fmt.Errorf("unexpected argument %q", operands[0])
	case wantID:
		id = operands[0]
	}
	return id, projectRoot, asJSON, err
}

func readChangeLedger(env waveEnv, projectRoot string, stderr io.Writer) ([]latledger.Row, error) {
	plane, err := resolveWavePlane(env, projectRoot, stderr)
	if err != nil {
		return nil, err
	}
	return ledgerStoreOf(plane).List()
}

func runWaveChangeList(env waveEnv, args []string, stdout, stderr io.Writer) int {
	_, projectRoot, asJSON, err := parseChangeRead(args, false)
	if err != nil {
		return waveUsageError(stderr, err)
	}
	rows, err := readChangeLedger(env, projectRoot, stderr)
	if err != nil {
		return waveIOError(stderr, err)
	}
	if asJSON {
		return writeWaveJSON(append([]latledger.Row{}, rows...), stdout, stderr)
	}
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "no change is recorded")
	}
	for _, r := range rows {
		fmt.Fprintf(stdout, "%s  wave %d  %s %s  %s  %s\n", r.ID, r.Wave, r.Layer, r.Segment, r.Method, changeVerdictText(r))
	}
	return 0
}

func runWaveChangeShow(env waveEnv, args []string, stdout, stderr io.Writer) int {
	id, projectRoot, asJSON, err := parseChangeRead(args, true)
	if err != nil {
		return waveUsageError(stderr, err)
	}
	rows, err := readChangeLedger(env, projectRoot, stderr)
	if err != nil {
		return waveIOError(stderr, err)
	}
	row, found := latledger.Latest(rows, id)
	if !found {
		row = latledger.Row{ID: id, Verdict: latverdict.NotMeasured}
	}
	if asJSON {
		return writeWaveJSON(row, stdout, stderr)
	}
	if !found {
		fmt.Fprintf(stdout, "%s: %s (no row in the ledger)\n", id, row.Verdict)
		return 0
	}
	writeChangeDetail(stdout, row)
	return 0
}

func writeChangeDetail(w io.Writer, r latledger.Row) {
	fmt.Fprintln(w, changeHeadline(r))
	fmt.Fprintf(w, "  p Mann-Whitney %.4f, p Kolmogorov-Smirnov %.4f, noise floor %.0f%%\n", r.Test.PMW, r.Test.PKS, r.Test.NoiseFloor*percentScale)
	fmt.Fprintf(w, "  %s\n  %s\n", sideLine("baseline", r.Baseline), sideLine("after", r.After))
	fmt.Fprintf(w, "  samples baseline (s) %s\n  samples after (s) %s\n", samplesText(r.Baseline.Samples), samplesText(r.After.Samples))
}

func sideLine(name string, s latledger.Side) string {
	waves := make([]string, len(s.Waves))
	for i, n := range s.Waves {
		waves[i] = strconv.Itoa(n)
	}
	p50 := "n/a"
	if s.N > 0 {
		p50 = roundSecond(time.Duration(s.P50 * float64(time.Second))).String()
	}
	return fmt.Sprintf("%s waves %s  n %d  p50 %s", name, strings.Join(waves, ","), s.N, p50)
}

func samplesText(samples []float64) string {
	parts := make([]string, len(samples))
	for i, v := range samples {
		parts[i] = strconv.FormatFloat(v, 'f', 1, 64)
	}
	return strings.Join(parts, " ")
}
