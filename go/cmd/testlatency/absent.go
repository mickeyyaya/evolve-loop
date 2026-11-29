package main

import (
	"errors"
	"fmt"
	"io"
	"sort"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

const (
	absentHeading = "## Packages absent from the CPU judge"
	absentRunCPU  = referenceCPU
)

var errAbsentStage = errors.New("-absent-stage: want shadow, enforce or off")

func parseAbsentStage(value string) (config.Stage, error) {
	stage, ok := config.GateStage(value)
	if !ok {
		return config.StageOff, fmt.Errorf("%w, got %q", errAbsentStage, value)
	}
	return stage, nil
}

func absentFails(stage config.Stage) bool {
	return stage == config.StageEnforce
}

func describeAbsentStage(stage config.Stage) string {
	if absentFails(stage) {
		return "enforce: each line fails the step"
	}
	return "shadow: reported only"
}

func (rf *ratchetFile) runsWithoutBaseline(usage map[string]float64, goos string) []string {
	var lines []string
	for name, run := range usage {
		if run >= absentRunCPU && rf.Packages[name].CPU[goos] <= 0 {
			lines = append(lines, fmt.Sprintf("%s used %.2fs of CPU and has no cpu baseline for %s", name, run, goos))
		}
	}
	sort.Strings(lines)
	return lines
}

func writeAbsentSection(w io.Writer, lines []string, stage config.Stage) {
	fmt.Fprintf(w, "\n%s\n\n", absentHeading)
	if len(lines) == 0 {
		fmt.Fprint(w, "_(none)_\n")
		return
	}
	fmt.Fprintf(w, "Stage %s.\n\n", describeAbsentStage(stage))
	for _, line := range lines {
		fmt.Fprintf(w, "- %s\n", line)
	}
}
