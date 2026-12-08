package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/codeshape"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/pipelinerates"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/qualitypanel"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	qualityUsage      = "usage: evolve quality report|show --scope wave|tree|judges|replay [--json] --project-root P | evolve quality compare --index PQ1|PQ4 --a WINDOW --b WINDOW [--paired] [--json] --project-root P (WINDOW: wave:N or waves:A-B)"
	qualityPolicyPath = ".evolve/" + paths.PolicyFile
)

type qualityReader struct {
	index string
	read  func(root string) ([]qualitypanel.Reading, error)
}

type qualityEnv struct {
	scopes    map[string][]qualityReader
	newCenter func(root, evolveDir string, console io.Writer) (*signalcenter.Center, func())
	view      func(root string) (pipelinerates.WaveView, error)
}

var qualityScopes = map[string][]qualityReader{"wave": waveQualityReaders(), "tree": treeQualityReaders(), "judges": nil, "replay": nil}

func waveQualityReaders() []qualityReader {
	flows := newFlowCache(pipelinerates.LoadWaveFlows)
	return []qualityReader{
		pipelineReader("PQ1", func(cs []pipelinerates.Cycle, _ string) ([]qualitypanel.Reading, error) {
			return pipelinerates.ShipRate(cs), nil
		}),
		pipelineReader("PQ4", func(cs []pipelinerates.Cycle, _ string) ([]qualitypanel.Reading, error) {
			return pipelinerates.DeadlineRate(cs), nil
		}),
		pipelineReader("CQ2", func(cs []pipelinerates.Cycle, root string) ([]qualitypanel.Reading, error) {
			return pipelinerates.PackagesPerShip(cs, pipelinerates.GitShipPaths(root))
		}),
		shapeReader("CQ1", func(t codeshape.Tree, _ string) ([]qualitypanel.Reading, error) {
			return []qualitypanel.Reading{codeshape.TreeConformance(t)}, nil
		}),
		pipelineReader("CQ1", func(cs []pipelinerates.Cycle, root string) ([]qualitypanel.Reading, error) {
			return codeshape.ChangedConformance(root, cs)
		}),
		pipelineReader("PQ5", func(cs []pipelinerates.Cycle, _ string) ([]qualitypanel.Reading, error) {
			return pipelinerates.CostPerShip(cs), nil
		}),
		pipelineReader("PQ6", func(cs []pipelinerates.Cycle, _ string) ([]qualitypanel.Reading, error) {
			return pipelinerates.CalendarThroughput(cs, time.Now()), nil
		}),
		throughputReader(flows),
		flowReader("PQ7", flows.withSamples, pipelinerates.SlotUtilization),
		flowReader("PQ8", flows.withSamples, pipelinerates.IdleCauseShare),
		flowReader("PQ9", flows.phases, pipelinerates.GateShare),
		recoveryQualityReader(),
	}
}

func throughputReader(flows *flowCache) qualityReader {
	return qualityReader{index: "PQ5-PQ7", read: func(root string) ([]qualitypanel.Reading, error) {
		loaded, err := flows.withSamples(root)
		if err != nil {
			return nil, err
		}
		cycles, err := pipelinerates.LoadCycles(root)
		if err != nil {
			return nil, err
		}
		packages, packagesErr := pipelinerates.PackagesOfShips(cycles, pipelinerates.GitShipPaths(root))
		return pipelinerates.ThroughputReadings(loaded, cycles, packages), packagesErr
	}}
}

type flowCache struct {
	load   func(root string) (pipelinerates.FlowSet, error)
	mu     sync.Mutex
	loaded map[string]flowLoad
}

type flowLoad struct {
	set pipelinerates.FlowSet
	err error
}

func newFlowCache(load func(root string) (pipelinerates.FlowSet, error)) *flowCache {
	return &flowCache{load: load, loaded: map[string]flowLoad{}}
}

func (c *flowCache) get(root string) (pipelinerates.FlowSet, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.loaded[root]
	if !ok {
		l.set, l.err = c.load(root)
		c.loaded[root] = l
	}
	return l.set, l.err
}

func (c *flowCache) phases(root string) ([]pipelinerates.WaveFlow, error) {
	set, err := c.get(root)
	return set.Flows, err
}

func (c *flowCache) withSamples(root string) ([]pipelinerates.WaveFlow, error) {
	set, err := c.get(root)
	if err != nil {
		return nil, err
	}
	return set.WithSamples()
}

func flowReader(index string, flows func(root string) ([]pipelinerates.WaveFlow, error), read func([]pipelinerates.WaveFlow) []qualitypanel.Reading) qualityReader {
	return qualityReader{index: index, read: func(root string) ([]qualitypanel.Reading, error) {
		loaded, err := flows(root)
		if err != nil {
			return nil, err
		}
		return read(loaded), nil
	}}
}

func treeQualityReaders() []qualityReader {
	return append(outcomeQualityReaders(), []qualityReader{
		shapeReader("CQ4", func(t codeshape.Tree, root string) ([]qualitypanel.Reading, error) {
			readings := []qualitypanel.Reading{codeshape.InterfaceDepth(t), codeshape.TreeDuplication(t)}
			cycles, err := pipelinerates.LoadCycles(root)
			if err != nil {
				return readings, err
			}
			r, err := codeshape.DiffDuplication(root, t, cycles)
			if err != nil {
				return readings, err
			}
			return append(readings, r), nil
		}),
		{index: "CQ5", read: func(root string) ([]qualitypanel.Reading, error) {
			lines, files, err := codeshape.RuleLines(root)
			return []qualitypanel.Reading{codeshape.JudgmentSurface(lines, files)}, err
		}},
	}...)
}

func shapeReader(index string, read func(codeshape.Tree, string) ([]qualitypanel.Reading, error)) qualityReader {
	return qualityReader{index: index, read: func(root string) ([]qualitypanel.Reading, error) {
		tree, err := codeshape.Scan(codeshape.GoRoot(root))
		if err != nil {
			return nil, err
		}
		return read(tree, root)
	}}
}

func pipelineReader(index string, read func([]pipelinerates.Cycle, string) ([]qualitypanel.Reading, error)) qualityReader {
	return qualityReader{index: index, read: func(root string) ([]qualitypanel.Reading, error) {
		cycles, err := pipelinerates.LoadCycles(root)
		if err != nil {
			return nil, err
		}
		return read(cycles, root)
	}}
}

func runQuality(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return runQualityWith(qualityEnv{scopes: qualityScopes, newCenter: newQualityCenter, view: liveWaveView}, args, stdout, stderr)
}

func liveWaveView(root string) (pipelinerates.WaveView, error) {
	return pipelinerates.ReadWaveView(root, time.Now())
}

func newQualityCenterWithAttach(root, evolveDir string, console io.Writer, attach rootEventsAttacher) (*signalcenter.Center, func()) {
	return newRoleSignalCenterWithAttach("quality", root, evolveDir, console, attach)
}

func newQualityCenter(root, evolveDir string, console io.Writer) (*signalcenter.Center, func()) {
	return newQualityCenterWithAttach(root, evolveDir, console, nil)
}

func runQualityWith(env qualityEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "compare" {
		return runQualityCompare(env, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "show" {
		return runQualityShow(env, args, stdout, stderr)
	}
	a, err := parseQualityArgs("report", args, env.scopes)
	if err != nil {
		fmt.Fprintf(stderr, "quality: %v\n%s\n", err, qualityUsage)
		return exitUsage
	}
	human := humanWriter(stdout, a.json)
	readers := env.scopes[a.scope]
	if len(readers) == 0 {
		fmt.Fprintf(human, "quality report: scope %s has no index readers yet (ADR-0153 components Q2 to Q10 add them)\n", a.scope)
	}
	center, closeCenter := env.newCenter(a.root, paths.EvolveDirOf(a.root), stderr)
	defer closeCenter()
	t := collectQuality(center.Emit, a.root, readers)
	result := t.result(a.scope)
	if a.scope == "wave" && env.view != nil {
		if v, err := env.view(a.root); err == nil {
			result.WaveView = &v
		}
	}
	if a.json {
		return printVerbJSON("quality report", result, stdout, stderr)
	}
	fmt.Fprintf(stdout, "quality report: scope %s: %d reading(s), %d breach(es), %d warning(s)\n", a.scope, t.readings, t.breaches, t.warnings)
	if result.WaveView != nil {
		fmt.Fprintln(stdout, result.WaveView.Line())
	}
	return 0
}

type qualityReportArgs struct {
	scope, root string
	json        bool
}

type qualityReportResult struct {
	Scope    string `json:"scope"`
	Readings int    `json:"readings"`
	Breaches int    `json:"breaches"`
	Warnings int    `json:"warnings"`

	WaveView *pipelinerates.WaveView `json:"wave_view,omitempty"`
}

func parseQualityArgs(verb string, args []string, scopes map[string][]qualityReader) (qualityReportArgs, error) {
	var a qualityReportArgs
	if len(args) == 0 || args[0] != verb {
		return a, fmt.Errorf("want the %s verb", verb)
	}
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--json": &a.json}).Values(map[string]*string{"--scope": &a.scope, "--project-root": &a.root}).Parse(args[1:])
	switch {
	case err != nil:
		return a, err
	case len(operands) > 0:
		return a, fmt.Errorf("unexpected argument %q", operands[0])
	case a.root == "":
		return a, errors.New("--project-root is required")
	}
	if _, ok := scopes[a.scope]; !ok {
		return a, fmt.Errorf("scope %q is not wave, tree, judges or replay", a.scope)
	}
	a.root = paths.AbsoluteRoot("--project-root", a.root, nil)
	return a, nil
}

type qualityTally struct {
	sink                         func(signalcenter.Event)
	readings, breaches, warnings int
}

func collectQuality(sink func(signalcenter.Event), root string, readers []qualityReader) qualityTally {
	t := qualityTally{sink: sink}
	stages := t.stages(root)
	for _, rd := range readers {
		readings, err := rd.read(root)
		if err != nil {
			t.emit(readerWarning(rd.index, err))
		}
		t.publish(readings, stages)
	}
	return t
}

func (t qualityTally) result(scope string) qualityReportResult {
	return qualityReportResult{Scope: scope, Readings: t.readings, Breaches: t.breaches, Warnings: t.warnings}
}

func (t *qualityTally) stages(root string) map[string]qualitypanel.Stage {
	stages, err := policy.QualityStagesFor(root)
	if err != nil {
		t.emit(qualitypanel.SourceWarning("", qualitypanel.CodeSourceUnreadable, qualityPolicyPath, err.Error()))
	}
	return stages
}

func (t *qualityTally) publish(readings []qualitypanel.Reading, stages map[string]qualitypanel.Stage) {
	for _, r := range readings {
		for _, e := range qualitypanel.Events(r, qualitypanel.StageFor(r.Index, stages)) {
			t.emit(e)
		}
	}
}

func (t *qualityTally) emit(e signalcenter.Event) {
	switch e.Kind {
	case signalcenter.KindQualityReading:
		t.readings++
	case signalcenter.KindQualityBreach:
		t.breaches++
	default:
		t.warnings++
	}
	t.sink(e)
}

func readerWarning(index string, err error) signalcenter.Event {
	var pathErr *fs.PathError
	if errors.Is(err, fs.ErrNotExist) && errors.As(err, &pathErr) {
		return qualitypanel.SourceWarning(index, qualitypanel.CodeSourceAbsent, pathErr.Path, err.Error())
	}
	return qualitypanel.SourceWarning(index, qualitypanel.CodeSourceUnreadable, "", err.Error())
}

type qualityShowResult struct {
	qualityReportResult
	Events []signalcenter.Event `json:"events"`
}

func runQualityShow(env qualityEnv, args []string, stdout, stderr io.Writer) int {
	a, err := parseQualityArgs("show", args, env.scopes)
	if err != nil {
		fmt.Fprintf(stderr, "quality show: %v\n%s\n", err, qualityUsage)
		return exitUsage
	}
	events := []signalcenter.Event{}
	t := collectQuality(func(e signalcenter.Event) { events = append(events, e) }, a.root, env.scopes[a.scope])
	result := qualityShowResult{t.result(a.scope), events}
	if a.json {
		return printVerbJSON("quality show", result, stdout, stderr)
	}
	for _, e := range events {
		fmt.Fprintln(stdout, signalcenter.FormatLine(e))
	}
	fmt.Fprintf(stdout, "quality show: scope %s: %d reading(s), %d breach(es), %d warning(s)\n", a.scope, t.readings, t.breaches, t.warnings)
	return cliExitOK
}

func init() {
	registerVerb(subcommand{Name: "quality", Summary: "Quality index readings of a scope: quality report | compare", Group: "inspect", Run: runQuality})
}
