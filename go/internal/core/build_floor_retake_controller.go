package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/mickeyyaya/evolve-loop/go/internal/hostpressure"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

const (
	CodeBuildFloorRetakeSkipped signalcenter.Code = "BUILD_FLOOR_RETAKE_SKIPPED"

	floorClassDeterministic = "deterministic"
	floorClassVarying       = "varying"
	floorClassBudget        = "budget_exhausted"
	floorClassHostLoad      = "host_load"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeBuildFloorRetakeSkipped, "a build floor test run was RED and its serialized retake did not run, so the first red stands. fields.class names why: deterministic (two runs at one tree gave the same failed tests and failure lines), budget_exhausted (fields.budget retakes of the cycle are spent) or host_load (fields.load_per_core is over fields.threshold). fields.pkg names the package or run")
}

var floorHostPressure = hostpressure.SystemReader()

type floorRetakeLedger struct {
	mu      sync.Mutex
	retakes map[string]int
	settled map[string]string
}

var floorRetakes = &floorRetakeLedger{retakes: map[string]int{}, settled: map[string]string{}}

type floorRetakePlan struct {
	in        ReviewInput
	cycleKey  string
	labelKey  string
	tree      string
	signature string
	gates     policy.GatesConfig
}

type floorRetakeStop struct {
	class  string
	reason string
	fields map[string]string
}

var floorLineTiming = regexp.MustCompile(`(\s\(\d+(\.\d+)?s\)|\t\d+(\.\d+)?s)$`)

func floorFailureSignature(output string) string {
	lines, _ := goTestFailureLines(output)
	for i, ln := range lines {
		lines[i] = floorLineTiming.ReplaceAllString(ln, "")
	}
	return strings.Join(lines, "\n")
}

func floorTreeFingerprint(ctx context.Context, worktree string) string {
	if worktree == "" {
		return ""
	}
	diff, diffErr := treestate.Pinned(ctx, gitRunner, worktree, nil)
	listed, listCode, listErr := gitCapture(ctx, worktree, "ls-files", "--others", "--exclude-standard", "-z", "--", ".", ":(exclude).evolve")
	if diffErr != nil || listErr != nil || listCode != 0 {
		return ""
	}
	h := sha256.New()
	fmt.Fprint(h, diff)
	for _, p := range nulSeparated(listed) {
		body, _ := os.ReadFile(filepath.Join(worktree, p))
		fmt.Fprintf(h, "\x00%s\x00%s", p, body)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (in ReviewInput) planFloorRetake(label, first string) floorRetakePlan {
	root := cmp.Or(in.ProjectRoot, in.Worktree)
	cycleKey := ""
	if root != "" {
		cycleKey = root + "\x00" + strconv.Itoa(in.Cycle)
	}
	return floorRetakePlan{
		in:        in,
		cycleKey:  cycleKey,
		labelKey:  cycleKey + "\x00" + label,
		tree:      floorTreeFingerprint(context.Background(), in.Worktree),
		signature: floorFailureSignature(first),
		gates:     policy.LoadOrDefaults(filepath.Join(root, ".evolve", "policy.json"), in.errOut()).GatesConfig(),
	}
}

func (p floorRetakePlan) state() string { return p.tree + "\x00" + p.signature }

func (p floorRetakePlan) known() bool { return p.tree != "" && p.signature != "" }

func (p floorRetakePlan) admit() (floorRetakeStop, bool) {
	if stop, stopped := p.ledgerStop(); stopped {
		return stop, true
	}
	if stop, stopped := p.loadStop(); stopped {
		return stop, true
	}
	floorRetakes.mu.Lock()
	defer floorRetakes.mu.Unlock()
	if p.cycleKey != "" {
		floorRetakes.retakes[p.cycleKey]++
	}
	return floorRetakeStop{}, false
}

func (p floorRetakePlan) ledgerStop() (floorRetakeStop, bool) {
	floorRetakes.mu.Lock()
	defer floorRetakes.mu.Unlock()
	if p.known() && floorRetakes.settled[p.labelKey] == p.state() {
		return floorRetakeStop{
			class:  floorClassDeterministic,
			reason: "two runs at this tree gave the same failed tests and failure lines, so a further run adds load and no information",
		}, true
	}
	if budget := p.gates.FloorRetakeBudget; p.cycleKey != "" && floorRetakes.retakes[p.cycleKey] >= budget {
		return floorRetakeStop{
			class:  floorClassBudget,
			reason: fmt.Sprintf("the retake budget of %d for cycle %d is spent", budget, p.in.Cycle),
			fields: map[string]string{"budget": strconv.Itoa(budget)},
		}, true
	}
	return floorRetakeStop{}, false
}

func (p floorRetakePlan) loadStop() (floorRetakeStop, bool) {
	reading, err := floorHostPressure()
	if err != nil {
		fmt.Fprintf(p.in.errOut(), "[build-floor] NOTE: the host load reading is unavailable (%v), so the retake runs\n", err)
		return floorRetakeStop{}, false
	}
	perCore, threshold := reading.LoadPerCore(), p.gates.FloorRetakeLoadPerCore
	if perCore <= threshold {
		return floorRetakeStop{}, false
	}
	return floorRetakeStop{
		class:  floorClassHostLoad,
		reason: fmt.Sprintf("host load per core %.2f is over the threshold %.2f", perCore, threshold),
		fields: map[string]string{"load_per_core": fmt.Sprintf("%.2f", perCore), "threshold": fmt.Sprintf("%.2f", threshold)},
	}, true
}

func (p floorRetakePlan) settle(retakeOut string) string {
	if !p.known() || floorFailureSignature(retakeOut) != p.signature {
		return floorClassVarying
	}
	floorRetakes.mu.Lock()
	defer floorRetakes.mu.Unlock()
	floorRetakes.settled[p.labelKey] = p.state()
	return floorClassDeterministic
}

func (in ReviewInput) emitFloorRetakeSkipped(label, first string, stop floorRetakeStop) {
	_, tests := goTestFailureLines(first)
	reason := fmt.Sprintf("build floor: %s was RED and its retake was skipped (%s): %s", label, stop.class, stop.reason)
	fmt.Fprintf(in.errOut(), "[build-floor] %s %s\n", CodeBuildFloorRetakeSkipped, reason)
	fields := map[string]string{"pkg": label, "tests": strings.Join(tests, ","), "class": stop.class}
	for k, v := range stop.fields {
		fields[k] = v
	}
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: string(PhaseBuild),
		Module: signalcenter.ModuleBuild, Origin: "ReviewInput.emitFloorRetakeSkipped", Kind: signalcenter.KindGateRejected,
		Severity: signalcenter.SeverityWarn, Code: CodeBuildFloorRetakeSkipped, Reason: reason, Fields: fields,
	})
}
