package core

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeBuildFloorRetakeGreen  signalcenter.Code = "BUILD_FLOOR_RETAKE_GREEN"
	CodeBuildFloorRetakeRed    signalcenter.Code = "BUILD_FLOOR_RETAKE_RED"
	CodeBuildFloorFlakyNewTest signalcenter.Code = "BUILD_FLOOR_FLAKY_NEW_TEST"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeBuildFloorRetakeGreen, "a build floor test run was RED once and GREEN on its serialized retake under the integration-tier lock, so the build goes on. fields.pkg names the package or run; tests lists failed first-run names (used by evolve ci classify); retake=green")
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeBuildFloorRetakeRed, "a build floor test run was RED and its serialized retake under the integration-tier lock was RED again, so the floor fails. fields.pkg names the package or run; tests lists failed retake names (used by evolve ci classify); retake=red")
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeBuildFloorFlakyNewTest, "a build floor test run was RED on a package with a new test file, and its serialized retake was GREEN. The floor fails the run like the ship added-test backstop. Fields: fields.pkg, tests, retake=green, class=flaky_new_test")
}

func floorScopedPackages(pkgs []string, warn io.Writer) []string {
	scoped, envExclusive, _ := ciparity.TierScope(pkgs)
	noteEnvExclusive(envExclusive, warn)
	return scoped
}

func withoutEnvExclusive(pkgs []string, warn io.Writer) []string {
	var kept, skipped []string
	for _, p := range pkgs {
		if ciparity.EnvExclusivePkg(p) {
			skipped = append(skipped, p)
			continue
		}
		kept = append(kept, p)
	}
	noteEnvExclusive(skipped, warn)
	return kept
}

func noteEnvExclusive(skipped []string, warn io.Writer) {
	if len(skipped) > 0 {
		fmt.Fprintf(warn, "[build-floor] NOTE: env-exclusive package(s) %s are not run by this lane under a live loop, as at the audit tier; the cover run measures them under -tags %s without their tmux tier. Backstop: %s\n",
			strings.Join(skipped, ", "), strings.Join(ciparity.EnvExclusiveTags(), ","), ciparity.EnvExclusiveBackstopNote(skipped))
	}
}

type floorRetakeOutcome int

const (
	floorRetakeGreen floorRetakeOutcome = iota
	floorRetakeRed
	floorRetakeUnrunnable
	floorRetakeNewTestRed
	floorRetakeSkipped
)

func floorTestPackages(paths []string, warn io.Writer) []string {
	return floorScopedPackages(floorChangedPackages(paths), warn)
}

func (in ReviewInput) retakeFloorRun(label, first string, covered []string, rerun func() (string, bool)) (string, bool) {
	out, outcome := in.retakeFloorOutcome(label, first, covered, func() (string, floorRetakeOutcome) {
		out, ok := rerun()
		if ok {
			return out, floorRetakeGreen
		}
		return out, floorRetakeRed
	})
	return out, outcome == floorRetakeGreen
}

func (in ReviewInput) retakeFloorOutcome(label, first string, covered []string, rerun func() (string, floorRetakeOutcome)) (string, floorRetakeOutcome) {
	release := in.acquireFloorRetakeLock()
	plan := in.planFloorRetake(label, first)
	if stop, stopped := plan.admit(); stopped {
		release()
		in.emitFloorRetakeSkipped(label, first, stop)
		return first, floorRetakeSkipped
	}
	out, outcome := rerun()
	release()
	switch outcome {
	case floorRetakeGreen:
		if reds := in.added.newTestReds(first, covered); len(reds) > 0 {
			in.emitFloorRetake(redPackages(reds), redTests(reds), floorRetakeNewTestShape)
			return attachCorrection(floorRetakeNewTestShape.correction(reds), first), floorRetakeNewTestRed
		}
		_, tests := goTestFailureLines(first)
		in.emitFloorRetakeGreen(label, tests)
	case floorRetakeRed:
		_, tests := goTestFailureLines(out)
		in.emitFloorRetake(label, tests, floorRetakeRedShape.withClass(plan.settle(out)))
	default:
		fmt.Fprintf(in.errOut(), "[build-floor] WARN: the retake of %s could not run (%s), so the first red stands\n", label, strings.TrimSpace(out))
	}
	return out, outcome
}

func (in ReviewInput) retakeSelfCheckFailures(fails []selfCheckFailure, rerun func(pkg string) (string, bool)) []selfCheckFailure {
	var still []selfCheckFailure
	for _, f := range fails {
		if out, ok := in.retakeFloorRun(f.Pkg, f.Output, []string{f.Pkg}, func() (string, bool) { return rerun(f.Pkg) }); !ok {
			still = append(still, selfCheckFailure{Pkg: f.Pkg, Output: out})
		}
	}
	return still
}

const floorRetakeLockSource = "build-floor-retake"

func (in ReviewInput) acquireFloorRetakeLock() func() {
	root := cmp.Or(in.ProjectRoot, in.Worktree)
	if root == "" {
		fmt.Fprintf(in.errOut(), "[build-floor] WARN: the integration-tier lock is unavailable (no project root), so the retake runs unserialized\n")
		return func() {}
	}
	path := ciparity.TierLockPath(root)
	release, held, err := flock.TryLock(path)
	if err == nil && !held {
		return release
	}
	if err != nil {
		fmt.Fprintf(in.errOut(), "[build-floor] WARN: the integration-tier lock is unavailable (%v), so the retake runs unserialized\n", err)
		return func() {}
	}
	start := time.Now()
	release, err = flock.LockWithin(path, floorRetakeLockWait, func() {})
	in.emitFloorRetakeLockWait(time.Since(start), err)
	if err == nil {
		return release
	}
	fmt.Fprintf(in.errOut(), "[build-floor] WARN: the integration-tier lock is unavailable (%v), so the retake runs unserialized\n", err)
	return func() {}
}

func (in ReviewInput) emitFloorRetakeLockWait(waited time.Duration, err error) {
	outcome, severity := "acquired", signalcenter.SeverityInfo
	if err != nil {
		outcome, severity = "unserialized", signalcenter.SeverityWarn
	}
	in.Signals.Emit(signalcenter.Event{
		Cycle:    in.Cycle,
		RunID:    in.RunID,
		Phase:    string(PhaseBuild),
		Module:   signalcenter.ModuleHost,
		Origin:   "ReviewInput.acquireFloorRetakeLock",
		Kind:     signalcenter.KindLoopWarning,
		Code:     signalcenter.CodeHostVerifyLockWait,
		Severity: severity,
		Reason:   fmt.Sprintf("%s waited %s at the host verification lock: %s", floorRetakeLockSource, waited.Round(time.Millisecond), outcome),
		Fields: map[string]string{
			"source":  floorRetakeLockSource,
			"wait_ms": strconv.FormatInt(waited.Milliseconds(), 10),
			"outcome": outcome,
		},
	})
}

var floorRetakeLockWait = ciparity.TierLockWait

type floorRetakeShape struct {
	code    signalcenter.Code
	verdict string
	kind    signalcenter.Kind
	class   string
	advice  string
}

var (
	floorRetakeGreenShape = floorRetakeShape{CodeBuildFloorRetakeGreen, "green", signalcenter.KindGatePassed, "", ""}
	floorRetakeRedShape   = floorRetakeShape{CodeBuildFloorRetakeRed, "red", signalcenter.KindGateRejected, "", ""}
)

var floorRetakeNewTestShape = floorRetakeShape{
	CodeBuildFloorFlakyNewTest, "green", signalcenter.KindGateRejected, "flaky_new_test",
	"A test that this cycle added gets no retake: the ship added-test backstop (phases/ship/repocontract.go) runs its package once and refuses a red. Make the test deterministic.",
}

func (s floorRetakeShape) withClass(class string) floorRetakeShape {
	s.class = class
	return s
}

func (s floorRetakeShape) correction(reds []baseattr.Key) string {
	return fmt.Sprintf("%s was red on the first run and green on the retake, but the cycle added a test to its package. %s", baseattr.Names(reds), s.advice)
}

func (in ReviewInput) emitFloorRetakeGreen(label string, tests []string) {
	in.emitFloorRetake(label, tests, floorRetakeGreenShape)
}

func (in ReviewInput) emitFloorRetakeRed(label string, tests []string) {
	in.emitFloorRetake(label, tests, floorRetakeRedShape)
}

func (in ReviewInput) emitFloorRetake(label string, tests []string, shape floorRetakeShape) {
	names := strings.Join(tests, ",")
	reason := fmt.Sprintf("build floor: %s was RED, and its serialized retake is %s; failed test(s): %s", label, strings.ToUpper(shape.verdict), cmp.Or(names, "none named in the output"))
	fmt.Fprintf(in.errOut(), "[build-floor] %s %s\n", shape.code, reason)
	fields := map[string]string{"pkg": label, "tests": names, "retake": shape.verdict}
	if shape.class != "" {
		fields["class"] = shape.class
	}
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: string(PhaseBuild),
		Module: signalcenter.ModuleBuild, Origin: "ReviewInput.emitFloorRetake", Kind: shape.kind,
		Severity: signalcenter.SeverityWarn, Code: shape.code, Reason: reason, Fields: fields,
	})
}

func goTestFailureLines(output string) (lines, tests []string) {
	for _, ln := range strings.Split(output, "\n") {
		ln = strings.TrimSpace(ln)
		if strings.HasPrefix(ln, "--- FAIL: ") {
			lines = append(lines, ln)
		} else if f := strings.Fields(ln); len(f) >= 2 && f[0] == "FAIL" {
			lines = append(lines, ln)
		}
	}
	return lines, baseattr.FailedTests(output)
}

type coverRed struct {
	out  string
	tags []string
}

func coverRetakeResult(first, retake coverRed, status int) (coverRed, int) {
	if retake.out == "" && status == coverStatusTestsFailed {
		return first, coverStatusTestsFailed
	}
	if status == coverStatusPlumbingError {
		return coverRed{out: first.out + "\nretake: " + retake.out, tags: first.tags}, coverStatusTestsFailed
	}
	return retake, status
}
