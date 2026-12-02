package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const defaultNoiseWaves = 10

type waveNoiseReport struct {
	Waves         []int               `json:"waves"`
	Rows          []lanetime.NoiseRow `json:"rows"`
	MissingCycles []int               `json:"missing_cycles,omitempty"`
	Warnings      []string            `json:"warnings,omitempty"`
}

func parseNoiseLast(flag string) (int, error) {
	n, err := strconv.Atoi(flag)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("--last wants a number of waves from 1 up, got %q", flag)
	}
	return n, nil
}

func runWaveNoise(env waveEnv, args []string, stdout, stderr io.Writer) int {
	var projectRoot, lastFlag string
	var asJSON bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &asJSON}).Values(map[string]*string{"--project-root": &projectRoot, "--last": &lastFlag}).Parse(args)
	if err == nil && len(operands) > 0 {
		err = fmt.Errorf("unexpected argument %q", operands[0])
	}
	last := defaultNoiseWaves
	if err == nil && lastFlag != "" {
		last, err = parseNoiseLast(lastFlag)
	}
	if err != nil {
		return waveUsageError(stderr, err)
	}
	plane, err := resolveWavePlane(env, projectRoot, stderr)
	var report waveNoiseReport
	if err == nil {
		report, err = buildWaveNoise(plane, last)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
		return exitIO
	}
	if asJSON {
		return writeWaveJSON(report, stdout, stderr)
	}
	writeWaveNoiseText(stdout, report)
	return 0
}

func closedWaveIndexes(records []wave.Record, last int) []int {
	var indexes []int
	for i := len(records) - 1; i >= 0 && len(indexes) < last; i-- {
		if records[i].EndedAt != nil {
			indexes = append(indexes, i)
		}
	}
	return indexes
}

func buildWaveNoise(plane wavePlaneDirs, last int) (waveNoiseReport, error) {
	records, err := plane.store.Records()
	if err != nil {
		return waveNoiseReport{}, err
	}
	report := waveNoiseReport{Waves: []int{}}
	indexes := closedWaveIndexes(records, last)
	if len(indexes) == 0 {
		report.Rows = lanetime.NoiseOf(nil)
		return report, nil
	}
	floor := wave.BoundsOf(records, indexes[len(indexes)-1]).Floor
	ceiling := wave.BoundsOf(records, indexes[0]).Ceiling
	all, warnings, err := lanetime.ReadCycles(plane.evolveDir, floor, ceiling)
	if err != nil {
		return waveNoiseReport{}, err
	}
	report.Warnings = warnings
	var perWave [][]lanetime.CycleSample
	for _, i := range indexes {
		bounds := wave.BoundsOf(records, i)
		var in []lanetime.Cycle
		var have []int
		for _, c := range all {
			if bounds.Holds(c.ID) {
				in = append(in, c)
				have = append(have, c.ID)
			}
		}
		report.Waves = append(report.Waves, records[i].Number)
		report.MissingCycles = append(report.MissingCycles, bounds.Missing(have)...)
		perWave = append(perWave, lanetime.SamplesOf(in))
	}
	report.Rows = lanetime.NoiseOf(perWave)
	return report, nil
}

func writeWaveNoiseText(w io.Writer, r waveNoiseReport) {
	if len(r.Waves) == 0 {
		fmt.Fprintln(w, "no closed wave")
	} else {
		names := make([]string, len(r.Waves))
		for i, n := range r.Waves {
			names[i] = strconv.Itoa(n)
		}
		fmt.Fprintf(w, "waves %s\n", strings.Join(names, ", "))
	}
	for _, row := range r.Rows {
		if row.TooSmall {
			fmt.Fprintf(w, "%s: n %d, n too small\n", row.Metric, row.N)
			continue
		}
		fmt.Fprintf(w, "%s: n %d, geo mean %s, s_log %.2f, MDE %.2fx, n per arm 20%% %d, 2x %d\n",
			row.Metric, row.N, roundSecond(row.GeoMean), row.SLog, row.MDE, row.PerArm20, row.PerArm2x)
	}
	for _, warning := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
}
