package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const CodeBuildFloorStepTimed signalcenter.Code = "BUILD_FLOOR_STEP_TIMED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeBuildFloorStepTimed, "one go test run of the build floor finished. fields.step is cover, naming, plain or tagged (a naming run has no tags); packages and tags name the run; wall_ms is the wall time of the go test process without the lock wait")
}

type floorStep struct {
	name       string
	pkgs, tags []string
}

func coverStepName(tags []string) string {
	if len(tags) == 0 {
		return "naming"
	}
	return "cover"
}

func (in ReviewInput) timeStep(step floorStep, run func()) {
	start := time.Now()
	run()
	in.emitStepTimed(step, time.Since(start))
}

func (in ReviewInput) timedSelfCheck(name string, run func(context.Context, string, string) (string, bool)) func(context.Context, string, string) (string, bool) {
	return func(ctx context.Context, moduleDir, pkg string) (out string, ok bool) {
		in.timeStep(floorStep{name: name, pkgs: []string{pkg}}, func() { out, ok = run(ctx, moduleDir, pkg) })
		return out, ok
	}
}

func (in ReviewInput) emitStepTimed(step floorStep, took time.Duration) {
	packages, tags := strings.Join(step.pkgs, ","), strings.Join(step.tags, ",")
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: string(PhaseBuild),
		Module: signalcenter.ModuleBuild, Origin: "ReviewInput.emitStepTimed", Kind: signalcenter.KindGatePassed,
		Severity: signalcenter.SeverityInfo, Code: CodeBuildFloorStepTimed,
		Reason: fmt.Sprintf("build floor: the %s run of %s took %s", step.name, packages, took.Round(time.Millisecond)),
		Fields: map[string]string{"step": step.name, "packages": packages, "tags": tags, "wall_ms": strconv.FormatInt(took.Milliseconds(), 10)},
	})
}
