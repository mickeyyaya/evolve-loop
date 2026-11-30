package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const (
	waveCapacityOp         = "wave capacity"
	capacityExitRefused    = 3
	laneTargetField        = "target"
	capacityVerdictAdmit   = "admitted"
	capacityVerdictRefused = "refused"
)

type waveCapacityVerdict struct {
	Admitted          bool     `json:"admitted"`
	Measure           string   `json:"measure,omitempty"`
	TargetWidth       int      `json:"target_width"`
	CapacityWidth     int      `json:"capacity_width,omitempty"`
	MeasuredWidth     int      `json:"measured_width"`
	Cycles            int      `json:"cycles"`
	LockTimeouts      int      `json:"lock_timeouts"`
	EnforceFlipChecks []string `json:"enforce_flip_checks"`
}

func runWaveCapacity(env waveEnv, args []string, stdout, stderr io.Writer) int {
	var projectRoot, widthFlag string
	var asJSON bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &asJSON}).Values(map[string]*string{"--project-root": &projectRoot, "--width": &widthFlag}).Parse(args)
	if err == nil && len(operands) > 0 {
		err = fmt.Errorf("unexpected argument %q", operands[0])
	}
	width, convErr := strconv.Atoi(widthFlag)
	if err == nil && (convErr != nil || width < 1) {
		err = errors.New("--width needs a whole number of lanes, 1 or more")
	}
	if err != nil {
		return waveUsageError(stderr, err)
	}
	plane, err := resolveWavePlane(env, projectRoot, stderr)
	if err == nil {
		if rc := checkRootHasEvolve(waveCapacityOp, plane.root, stderr); rc != 0 {
			return rc
		}
	}
	var measure policy.CapacityMeasure
	if err == nil {
		measure, err = measureWaveCapacity(plane, stderr)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
		return exitIO
	}
	cfg := policy.LoadOrDefaults(filepath.Join(plane.evolveDir, "policy.json"), stderr).FleetConfig()
	verdict := waveCapacityVerdict{Admitted: true, TargetWidth: width, MeasuredWidth: measure.Width, Cycles: measure.Cycles, LockTimeouts: measure.LockTimeouts, EnforceFlipChecks: cfg.EnforceFlipChecks(width)}
	if verdict.EnforceFlipChecks == nil {
		verdict.EnforceFlipChecks = []string{}
	}
	var refusal *policy.CapacityError
	if errors.As(cfg.AdmitWidth(width, measure), &refusal) {
		verdict.Admitted, verdict.Measure, verdict.CapacityWidth = false, refusal.Measure, refusal.Capacity
	}
	if asJSON {
		if rc := writeWaveJSON(verdict, stdout, stderr); rc != 0 {
			return rc
		}
	} else {
		writeWaveCapacityText(stdout, verdict, refusal)
	}
	if !verdict.Admitted {
		return capacityExitRefused
	}
	return 0
}

func writeWaveCapacityText(stdout io.Writer, v waveCapacityVerdict, refusal *policy.CapacityError) {
	if refusal != nil {
		fmt.Fprintf(stdout, "%s: %s\n", capacityVerdictRefused, refusal)
	} else {
		fmt.Fprintf(stdout, "%s: width %d is within the measured capacity (%d lock timeouts in %d cycles at width %d)\n", capacityVerdictAdmit, v.TargetWidth, v.LockTimeouts, v.Cycles, v.MeasuredWidth)
	}
	for _, check := range v.EnforceFlipChecks {
		fmt.Fprintf(stdout, "enforce flip precondition: %s\n", check)
	}
}

func measureWaveCapacity(plane wavePlaneDirs, stderr io.Writer) (policy.CapacityMeasure, error) {
	records, err := plane.store.Records()
	if err != nil || len(records) == 0 {
		return policy.CapacityMeasure{}, err
	}
	cur := records[len(records)-1]
	read, warnings := readWaveOf(plane, cur)
	writeWaveWarnings(warnings, stderr)
	measure := policy.CapacityMeasure{Width: laneTargetWidth(cur, read.Loop), Cycles: len(read.Cycles)}
	for _, c := range read.Cycles {
		events, err := dispatchevents.ReadEvents(paths.RunWorkspace(plane.root, c.ID))
		if err != nil {
			return policy.CapacityMeasure{}, err
		}
		for _, e := range events {
			if e.EventType == dispatchevents.EventVerifySingleFlightUnavailable {
				measure.LockTimeouts++
			}
		}
	}
	return measure, nil
}

func laneTargetWidth(cur wave.Record, events []signalcenter.Event) int {
	width := 0
	for _, e := range events {
		if e.Code != orchestrator.CodeLaneLaunched || (cur.PID != 0 && e.PID != cur.PID) {
			continue
		}
		if n, err := strconv.Atoi(e.Fields[laneTargetField]); err == nil {
			width = max(width, n)
		}
	}
	return width
}
