package lanetime

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

const (
	CodeShipWindowAcquired = "SHIP_WINDOW_ACQUIRED"
	CodeShipWindowReleased = "SHIP_WINDOW_RELEASED"

	holderShip     = "ship"
	holderRecovery = "recovery"
	outcomeGranted = "acquired"
	coverageBar    = 1.0
)

type BaseCheck struct {
	Name string `json:"name"`
	Pass bool   `json:"pass"`
}

type HolderWindow struct {
	N          int      `json:"n"`
	WaitTotalS *float64 `json:"wait_total_s"`
	WaitP50S   *float64 `json:"wait_p50_s"`
	WaitP90S   *float64 `json:"wait_p90_s"`
	HoldTotalS *float64 `json:"hold_total_s"`
	HoldP90S   *float64 `json:"hold_p90_s"`
}

type ShipWindow struct {
	N              int                     `json:"n"`
	Coverage       *float64                `json:"coverage"`
	Markers        int                     `json:"markers"`
	FirstCycle     *int                    `json:"first_cycle"`
	Checks         []BaseCheck             `json:"checks"`
	Citable        bool                    `json:"citable"`
	WaitTotalS     *float64                `json:"wait_total_s"`
	WaitP50S       *float64                `json:"wait_p50_s"`
	WaitP90S       *float64                `json:"wait_p90_s"`
	HoldTotalS     *float64                `json:"hold_total_s"`
	HoldP90S       *float64                `json:"hold_p90_s"`
	Unleased       int                     `json:"unleased"`
	OpenHolds      int                     `json:"open_holds"`
	AbandonedHolds int                     `json:"abandoned_holds"`
	ByHolder       map[string]HolderWindow `json:"by_holder"`
	HoldSplit      HoldSplit               `json:"hold_split"`
}

type Base struct {
	ShipWindow     ShipWindow     `json:"ship_window"`
	ComposedVerify ComposedVerify `json:"composed_verify"`
	Floor          CPUMeasure     `json:"floor"`
	Scan           CPUMeasure     `json:"scan"`
	Cache          CacheMeasure   `json:"cache"`
}

type windowKey struct {
	pid    int
	holder string
}

type windowLine struct {
	holder  string
	outcome string
	seconds float64
	known   bool
}

func windowLineOf(holder, outcome, millis string) windowLine {
	ms, err := strconv.ParseInt(millis, 10, 64)
	return windowLine{holder: holder, outcome: outcome, seconds: float64(ms) / 1000, known: err == nil}
}

type windowCycle struct {
	t0        t0Cycle
	id        int
	shipPass  bool
	grants    []windowLine
	releases  []windowLine
	open      int
	abandoned int
	orphans   int
	splits    []holdSample
}

type windowCollector struct {
	t0       t0Collector
	splits   []holdSample
	spans    spanBuilder
	grants   []windowLine
	releases []windowLine
	pending  map[windowKey][]*openHold
	scopeEnd map[windowKey]time.Time
	orphans  int
}

func newWindowCollector() *windowCollector {
	return &windowCollector{
		spans:    spanBuilder{open: map[string]time.Time{}},
		pending:  map[windowKey][]*openHold{},
		scopeEnd: map[windowKey]time.Time{},
	}
}

func (c *windowCollector) add(l signalLine) {
	c.spans.add(l)
	c.t0.add(l)
	c.noteScopeEnd(l)
	switch l.Code {
	case CodeIdenticalRebaseShadow:
		c.noteOpenHold(l.PID, func(h *openHold) { h.noteDecision(l) })
	case CodeShipLandStarted:
		c.noteOpenHold(l.PID, func(h *openHold) { h.noteLand(l.TS) })
	case CodeShipWindowAcquired:
		c.grant(l)
	case CodeShipWindowReleased:
		c.release(l)
	}
}

func (c *windowCollector) noteScopeEnd(l signalLine) {
	shipEnded := l.Phase == "ship" && (l.Kind == "phase.outcome" || l.Kind == "phase.aborted")
	otherDispatched := l.Phase != "ship" && l.Kind == "phase.dispatched"
	if shipEnded {
		c.scopeEnd[windowKey{l.PID, holderShip}] = l.TS
	}
	if shipEnded || otherDispatched {
		c.scopeEnd[windowKey{l.PID, holderRecovery}] = l.TS
	}
}

func (c *windowCollector) grant(l signalLine) {
	c.grants = append(c.grants, windowLineOf(l.Fields.Holder, l.Fields.Outcome, l.Fields.WaitMS))
	if l.Fields.Outcome == outcomeGranted {
		key := windowKey{l.PID, l.Fields.Holder}
		c.pending[key] = append(c.pending[key], &openHold{grant: l.TS})
	}
}

func (c *windowCollector) noteOpenHold(pid int, note func(*openHold)) {
	open := c.pending[windowKey{pid, holderRecovery}]
	if len(open) > 0 {
		note(open[len(open)-1])
	}
}

func (c *windowCollector) release(l signalLine) {
	c.releases = append(c.releases, windowLineOf(l.Fields.Holder, l.Fields.Outcome, l.Fields.HoldMS))
	key := windowKey{l.PID, l.Fields.Holder}
	if len(c.pending[key]) == 0 {
		c.orphans++
		return
	}
	if key.holder == holderRecovery {
		c.splits = append(c.splits, c.pending[key][0].split(l.Fields.HoldMS))
	}
	c.pending[key] = c.pending[key][1:]
}

func (c *windowCollector) cycle(id int) windowCycle {
	w := windowCycle{t0: c.t0.cycle(), id: id, grants: c.grants, releases: c.releases, orphans: c.orphans, splits: c.splits}
	for _, s := range c.spans.spans {
		w.shipPass = w.shipPass || (s.Phase == "ship" && s.Verdict == "PASS")
	}
	for key, grantedAt := range c.pending {
		for _, at := range grantedAt {
			if c.scopeEnd[key].After(at.grant) {
				w.open++
			} else {
				w.abandoned++
			}
		}
	}
	return w
}

func readWindowCycle(dir string, id int) (windowCycle, error) {
	c := newWindowCollector()
	if _, err := forEachLine(filepath.Join(dir, signalsFile), c.add); err != nil {
		return windowCycle{}, err
	}
	return c.cycle(id), nil
}

func BaseOf(evolveDir string, floor, ceiling int) (Base, error) {
	runs := filepath.Join(evolveDir, "runs")
	entries, err := os.ReadDir(runs)
	if err != nil {
		return Base{}, err
	}
	var cycles []windowCycle
	for _, e := range entries {
		id, ok := cycleID(e.Name(), floor, ceiling)
		if !ok {
			continue
		}
		w, err := readWindowCycle(filepath.Join(runs, e.Name()), id)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Base{}, err
		}
		cycles = append(cycles, w)
	}
	sort.Slice(cycles, func(i, j int) bool { return cycles[i].id < cycles[j].id })
	return Base{ShipWindow: shipWindowOf(cycles), ComposedVerify: composedVerifyOf(cycles), Floor: cpuOf(cycles, sourceFloor), Scan: cpuOf(cycles, sourceScan), Cache: cacheOf(cycles)}, nil
}

func shipWindowOf(cycles []windowCycle) ShipWindow {
	w := ShipWindow{Checks: []BaseCheck{}, ByHolder: map[string]HolderWindow{}}
	var grants, releases []windowLine
	var splits []holdSample
	covered, orphans := 0, 0
	for _, c := range cycles {
		if c.shipPass {
			w.Markers++
			if len(c.grants) > 0 {
				covered++
			}
		}
		if w.FirstCycle == nil && len(c.grants)+len(c.releases) > 0 {
			first := c.id
			w.FirstCycle = &first
		}
		grants, releases = append(grants, c.grants...), append(releases, c.releases...)
		splits = append(splits, c.splits...)
		w.OpenHolds += c.open
		w.AbandonedHolds += c.abandoned
		orphans += c.orphans
	}
	w.N = len(grants)
	for _, g := range grants {
		if g.outcome != outcomeGranted {
			w.Unleased++
		}
	}
	w.WaitTotalS, w.WaitP50S, w.WaitP90S = waitStats(grants)
	w.HoldTotalS, w.HoldP90S = holdStats(releases)
	w.ByHolder = byHolder(grants, releases)
	w.HoldSplit = holdSplitOf(splits)
	w.Coverage = coverageOf(covered, w.Markers)
	if w.N+len(releases) > 0 {
		w.Checks = []BaseCheck{{"open_holds_zero", w.OpenHolds == 0}, {"release_has_grant", orphans == 0}}
	}
	w.Citable = citable(w.N, w.Coverage, w.Checks)
	return w
}

func coverageOf(covered, markers int) *float64 {
	if markers == 0 {
		return nil
	}
	v := float64(covered) / float64(markers)
	return &v
}

func citable(n int, coverage *float64, checks []BaseCheck) bool {
	if n == 0 || coverage == nil || *coverage < coverageBar {
		return false
	}
	for _, c := range checks {
		if !c.Pass {
			return false
		}
	}
	return true
}

func secondsOf(lines []windowLine) []float64 {
	var out []float64
	for _, l := range lines {
		if l.known {
			out = append(out, l.seconds)
		}
	}
	return out
}

func waitStats(grants []windowLine) (total, p50, p90 *float64) {
	v := secondsOf(grants)
	if len(v) == 0 {
		return nil, nil, nil
	}
	return ptr(sum(v)), ptr(percentile(v, 0.5)), ptr(percentile(v, 0.9))
}

func holdStats(releases []windowLine) (total, p90 *float64) {
	v := secondsOf(releases)
	if len(v) == 0 {
		return nil, nil
	}
	return ptr(sum(v)), ptr(percentile(v, 0.9))
}

func byHolder(grants, releases []windowLine) map[string]HolderWindow {
	out := map[string]HolderWindow{}
	for _, holder := range []string{holderShip, holderRecovery} {
		g, r := forHolder(grants, holder), forHolder(releases, holder)
		if len(g)+len(r) == 0 {
			continue
		}
		h := HolderWindow{N: len(g)}
		h.WaitTotalS, h.WaitP50S, h.WaitP90S = waitStats(g)
		h.HoldTotalS, h.HoldP90S = holdStats(r)
		out[holder] = h
	}
	return out
}

func forHolder(lines []windowLine, holder string) []windowLine {
	var out []windowLine
	for _, l := range lines {
		if l.holder == holder {
			out = append(out, l)
		}
	}
	return out
}

func ptr(v float64) *float64 { return &v }

func sum(values []float64) float64 {
	total := 0.0
	for _, v := range values {
		total += v
	}
	return total
}

func percentile(values []float64, p float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	rank := int(math.Ceil(p * float64(len(sorted))))
	return sorted[max(rank, 1)-1]
}
