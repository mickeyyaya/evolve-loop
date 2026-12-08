package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	boundaryUsage       = "usage: evolve boundary run [--merge n,...] --goal-text-file F [--max-cycles N] [--only IDS] [--exclude IDS] [--focus IDS] [--dry-run] [--json] [--project-root P]"
	boundaryPrefix      = "evolve boundary run: "
	boundaryGCLeaseWait = "2m"
	boundaryLoopLog     = "boundary-loop.log"
)

type boundaryDispatch func(verb string, args []string, stdout, stderr io.Writer) int

type boundaryStep struct {
	verb     string
	args     []string
	desc     string
	advisory bool
}

func (s boundaryStep) String() string {
	if s.desc != "" {
		return s.desc
	}
	words := []string{"evolve", s.verb}
	for _, a := range s.args {
		if a == "" || strings.ContainsAny(a, " \t\n'\"\\") {
			a = strconv.Quote(a)
		}
		words = append(words, a)
	}
	return strings.Join(words, " ")
}

type boundaryArgs struct {
	prs                 []string
	goalText, maxCycles string
	projectRoot         string
	only, exclude       string
	focus               string
	runID               string
	dryRun              bool
	json                bool
}

func runBoundary(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return runBoundaryWith(dispatchBoundaryVerb, args, stdout, stderr)
}

func dispatchBoundaryVerb(verb string, args []string, stdout, stderr io.Writer) int {
	return dispatchPlaneVerbs(sysexec.DefaultRunner)(verb, args, stdout, stderr)
}

var prNumber = regexp.MustCompile(`^[1-9][0-9]*$`)

var planeBinaryVerbs = []string{"inbox", "selfheal", "gc", "code"}

func dispatchPlaneVerbs(run sysexec.RunFunc) boundaryDispatch {
	handlers := map[string]func([]string, io.Reader, io.Writer, io.Writer) int{
		"loop-stop": runLoopStop, "pr": runPR, "sync-main": runSyncMain, "quality": runQuality, "ci": runCI, "wave": runWave, "loop": gatedLoop(defaultDispatchGate), "issue": runIssue,
		boundaryLogVerb: runBoundaryLog, boundaryRatchetVerb: runBoundaryRatchetTighten, queueApplyVerb: runQueueApply,
		waveBuildVerb: func(args []string, _ io.Reader, stdout, stderr io.Writer) int {
			return runWaveBuild(run, args, stdout, stderr)
		},
	}
	for _, verb := range planeBinaryVerbs {
		handlers[verb] = func(args []string, _ io.Reader, stdout, stderr io.Writer) int {
			return runPlaneBinary(run, verb, args, stdout, stderr)
		}
	}
	return func(verb string, args []string, stdout, stderr io.Writer) int {
		h, ok := handlers[verb]
		if !ok {
			fmt.Fprintf(stderr, "%sno handler for step %q\n", boundaryPrefix, verb)
			return exitIO
		}
		return h(args, strings.NewReader(""), stdout, stderr)
	}
}

func gatedLoop(g dispatchGate) func([]string, io.Reader, io.Writer, io.Writer) int {
	return func(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		if g.refuse(append([]string{"loop"}, args...), stderr) {
			return exitDispatchRefused
		}
		return runLoop(args, stdin, stdout, stderr)
	}
}

func runBoundaryWith(dispatch boundaryDispatch, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "run" {
		fmt.Fprintln(stderr, boundaryUsage)
		return exitUsage
	}
	a, err := parseBoundaryArgs(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n%s\n", boundaryPrefix, err, boundaryUsage)
		return exitUsage
	}
	root, err := loopStopRoot(a.projectRoot, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", boundaryPrefix, err)
		return exitIO
	}
	a.runID = gcpolicy.LogRunID(time.Now())
	steps := boundarySteps(a, root)
	if a.json {
		return runBoundaryJSON(dispatch, a, steps, stdout, stderr)
	}
	if a.dryRun {
		fmt.Fprintln(stdout, "boundary: dry run; would run, in order:")
		for i, s := range steps {
			fmt.Fprintf(stdout, "  %d. %s\n", i+1, s)
		}
		return 0
	}
	return runBoundarySteps(dispatch, steps, stdout, stderr)
}

type boundaryRunResult struct {
	RunID  string           `json:"run_id"`
	DryRun bool             `json:"dry_run"`
	Plan   []string         `json:"plan"`
	Steps  []waveStepResult `json:"steps"`
}

func runBoundaryJSON(dispatch boundaryDispatch, a boundaryArgs, steps []boundaryStep, stdout, stderr io.Writer) int {
	result := boundaryRunResult{RunID: a.runID, DryRun: a.dryRun, Plan: []string{}, Steps: []waveStepResult{}}
	for _, s := range steps {
		result.Plan = append(result.Plan, s.String())
	}
	rc := cliExitOK
	if !a.dryRun {
		rec := &waveStepRecorder{next: dispatch, steps: steps}
		rc = runBoundarySteps(rec.dispatch, steps, stderr, stderr)
		result.Steps = append(result.Steps, rec.results...)
	}
	return max(printVerbJSON("boundary run", result, stdout, stderr), rc)
}

func parseBoundaryArgs(args []string) (boundaryArgs, error) {
	var a boundaryArgs
	var merge, goalFile string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--dry-run": &a.dryRun, "--json": &a.json}).Values(map[string]*string{
		"--merge": &merge, "--goal-text-file": &goalFile, "--max-cycles": &a.maxCycles, "--project-root": &a.projectRoot,
		"--only": &a.only, "--exclude": &a.exclude, "--focus": &a.focus,
	}).Parse(args)
	switch {
	case err != nil:
		return a, err
	case len(operands) > 0:
		return a, fmt.Errorf("unexpected argument %q", operands[0])
	case goalFile == "":
		return a, errors.New("--goal-text-file is required")
	case focusWithOnly(a.focus, a.only):
		return a, errFocusWithOnly
	}
	if a.maxCycles != "" {
		if n, err := strconv.Atoi(a.maxCycles); err != nil || n <= 0 {
			return a, fmt.Errorf("--max-cycles %q must be a positive number", a.maxCycles)
		}
	}
	if a.prs, err = boundaryPRs(merge); err != nil {
		return a, err
	}
	goal, err := os.ReadFile(goalFile)
	if err != nil {
		return a, fmt.Errorf("--goal-text-file: %w", err)
	}
	if a.goalText = strings.TrimSpace(string(goal)); a.goalText == "" {
		return a, fmt.Errorf("--goal-text-file %s is empty", goalFile)
	}
	return a, nil
}

func boundaryPRs(merge string) ([]string, error) {
	if merge == "" {
		return nil, nil
	}
	prs := strings.Split(merge, ",")
	seen := map[string]bool{}
	for _, n := range prs {
		if !prNumber.MatchString(n) || seen[n] {
			return nil, fmt.Errorf("--merge %q: %q is not a distinct positive PR number", merge, n)
		}
		seen[n] = true
	}
	return prs, nil
}

func gcReviewStep(root string) boundaryStep {
	return boundaryStep{verb: "gc", args: []string{"review", "--project-root", root}, advisory: true}
}

func boundarySteps(a boundaryArgs, root string) []boundaryStep {
	steps := append(boundaryHaltSteps(a, root), gcReviewStep(root), codeRefreshStep(root))
	return append(steps, boundaryLaunchSteps(a, root)...)
}

func tolerateAbsentIndex(rc int) int {
	if rc == codeExitAbsent {
		return 0
	}
	return rc
}

func waveBuildStep(root string) boundaryStep {
	return boundaryStep{verb: waveBuildVerb, args: []string{"--project-root", root}, desc: "make -C " + filepath.Join(root, "go") + " build"}
}

func codeRefreshStep(root string) boundaryStep {
	return boundaryStep{verb: "code", args: []string{codeRefreshVerbName, "--project-root", root}}
}

func boundaryHaltSteps(a boundaryArgs, root string) []boundaryStep {
	at := []string{"--project-root", root}
	steps := []boundaryStep{{verb: "loop-stop", args: append([]string{"--wait"}, at...)}}
	if len(a.prs) > 0 {
		steps = append(steps, boundaryStep{verb: "pr", args: append(append([]string{"merge"}, a.prs...), at...)})
	}
	return append(steps, boundaryStep{verb: boundaryRatchetVerb, args: at, desc: boundaryRatchetDescFor(root)},
		boundaryStep{verb: "sync-main", args: at},
		boundaryStep{verb: queueApplyVerb, args: at, desc: queueApplyDesc}, waveBuildStep(root),
		boundaryStep{verb: "inbox", args: append([]string{"curate", "--apply"}, at...)},
		boundaryStep{verb: "selfheal", args: append([]string{"incidents"}, at...)},
		boundaryStep{verb: "selfheal", args: append([]string{"propose"}, at...)},
		boundaryStep{verb: "quality", args: append([]string{"report", "--scope", "wave"}, at...)},
		boundaryStep{verb: "wave", args: append([]string{"latency", "--check"}, at...), advisory: true},
		boundaryStep{verb: "gc", args: append([]string{"--lease-wait", boundaryGCLeaseWait}, at...)})
}

func boundaryLoopLogPath(root, runID string) string {
	return gcpolicy.LoopLogPath(filepath.Join(root, ".evolve"), runID)
}

func boundaryLaunchSteps(a boundaryArgs, root string) []boundaryStep {
	at := []string{"--project-root", root}
	launch := []string{"--detach", "--relaunch", "--log", boundaryLoopLogPath(root, a.runID), "--goal-text", a.goalText}
	if a.maxCycles != "" {
		launch = append(launch, "--max-cycles", a.maxCycles)
	}
	if a.only != "" {
		launch = append(launch, "--only", a.only)
	}
	if a.exclude != "" {
		launch = append(launch, "--exclude", a.exclude)
	}
	if a.focus != "" {
		launch = append(launch, "--focus", a.focus)
	}
	return []boundaryStep{
		{verb: "issue", args: append([]string{"restart-check"}, at...)},
		{verb: "loop-stop", args: append([]string{"--release"}, at...)},
		{verb: boundaryLogVerb, args: append([]string{"--run-id", a.runID}, at...), desc: boundaryLogStepDesc(a.runID)},
		{verb: "loop", args: append(launch, at...)},
	}
}

func runBoundarySteps(dispatch boundaryDispatch, steps []boundaryStep, stdout, stderr io.Writer) int {
	released := false
	for i, s := range steps {
		fmt.Fprintf(stdout, "boundary: step %d/%d: %s\n", i+1, len(steps), s)
		if rc, tail := dispatchKeepingStderrTail(dispatch, s.verb, s.args, stdout, stderr); rc != 0 && rc != exitUsage && s.advisory {
			fmt.Fprintf(stderr, "%sWARN: step %d/%d (%s) failed rc=%d; the step is advisory, the boundary continues\n", boundaryPrefix, i+1, len(steps), s, rc)
			writeStderrTail(stderr, tail)
		} else if rc != 0 {
			brake := "the loop-stop brake stays engaged"
			if released {
				brake = "the brake was already released"
			}
			fmt.Fprintf(stderr, "%sstep %d/%d (%s) failed rc=%d; stopped there, %s\n", boundaryPrefix, i+1, len(steps), s, rc, brake)
			writeStderrTail(stderr, tail)
			return rc
		}
		released = released || slices.Contains(s.args, "--release")
	}
	return 0
}

const (
	stepStderrTailLines   = 40
	stepStderrLineMaxSize = 4096
)

type stderrTail struct {
	lines   []string
	partial []byte
}

func (t *stderrTail) Write(p []byte) (int, error) {
	rest := append(t.partial, p...)
	for {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			break
		}
		t.keep(string(clipStderrLine(rest[:i])))
		rest = rest[i+1:]
	}
	t.partial = bytes.Clone(clipStderrLine(rest))
	return len(p), nil
}

func (t *stderrTail) keep(line string) {
	t.lines = append(t.lines, line)
	if over := len(t.lines) - stepStderrTailLines; over > 0 {
		t.lines = slices.Clone(t.lines[over:])
	}
}

func (t *stderrTail) Lines() []string {
	lines := slices.Clone(t.lines)
	if len(t.partial) > 0 {
		lines = append(lines, string(t.partial))
	}
	return lines[max(0, len(lines)-stepStderrTailLines):]
}

func clipStderrLine(line []byte) []byte {
	return line[max(0, len(line)-stepStderrLineMaxSize):]
}

func dispatchKeepingStderrTail(dispatch boundaryDispatch, verb string, args []string, stdout, stderr io.Writer) (int, []string) {
	tail := &stderrTail{}
	rc := dispatch(verb, args, stdout, io.MultiWriter(stderr, tail))
	return rc, tail.Lines()
}

func writeStderrTail(w io.Writer, tail []string) {
	if len(tail) == 0 {
		return
	}
	fmt.Fprintf(w, "%sstderr tail of the failed step (last %d lines):\n", boundaryPrefix, len(tail))
	for _, line := range tail {
		fmt.Fprintf(w, "  | %s\n", line)
	}
}

func init() {
	registerVerb(subcommand{Name: "boundary", Summary: "Run the low-level wave boundary chain (boundary run); prefer wave next", Group: "run", Run: runBoundary})
}
