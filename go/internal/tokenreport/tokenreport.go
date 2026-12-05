// Package tokenreport sums the rows of llm-calls.ndjson into the token report of evolve tokens report. See docs/architecture/packages/internal-tokenreport.md.
package tokenreport

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/llmcalls"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

const Unset = "(unset)"

var (
	ErrUnknownWeight    = errors.New("unknown weight")
	ErrNegativeWeight   = errors.New("weight must not be negative")
	ErrUnknownDimension = errors.New("unknown --by dimension")
)

var Dimensions = []string{"phase", "profile", "purpose", "cli", "family", "model"}

var cycleDir = regexp.MustCompile(`^cycle-(\d+)$`)

type Tokens struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
}

func (t Tokens) Add(o Tokens) Tokens {
	return Tokens{t.Input + o.Input, t.Output + o.Output, t.CacheRead + o.CacheRead, t.CacheWrite + o.CacheWrite}
}

type Weights struct {
	Input      float64
	CacheWrite float64
	CacheRead  float64
	Output     float64
}

func DefaultWeights() Weights {
	return Weights{Input: 1, CacheWrite: 1.25, CacheRead: 0.1, Output: 5}
}

func (w Weights) CWU(t Tokens) float64 {
	return (w.Input*float64(t.Input) + w.CacheWrite*float64(t.CacheWrite) + w.CacheRead*float64(t.CacheRead) + w.Output*float64(t.Output)) / 1e6
}

type WeightSet map[string]Weights

func (s WeightSet) For(cli string) Weights {
	if w, ok := s[llmroute.Family(cli)]; ok {
		return w
	}
	return DefaultWeights()
}

func LoadWeights(policyPath string) (WeightSet, error) {
	data, err := os.ReadFile(policyPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read policy %s: %w", policyPath, err)
	}
	var doc struct {
		Telemetry struct {
			TokenWeights map[string]map[string]float64 `json:"token_weights"`
		} `json:"telemetry"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse policy %s: %w", policyPath, err)
	}
	set := WeightSet{}
	for family, named := range doc.Telemetry.TokenWeights {
		w := DefaultWeights()
		for name, value := range named {
			slot, ok := map[string]*float64{"input": &w.Input, "cache_write": &w.CacheWrite, "cache_read": &w.CacheRead, "output": &w.Output}[name]
			if !ok {
				return nil, fmt.Errorf("policy key telemetry.token_weights.%s.%s: %w", family, name, ErrUnknownWeight)
			}
			if value < 0 || math.IsNaN(value) {
				return nil, fmt.Errorf("policy key telemetry.token_weights.%s.%s: %w, got %v", family, name, ErrNegativeWeight, value)
			}
			*slot = value
		}
		set[family] = w
	}
	return set, nil
}

type Range struct {
	Lo, Hi int
}

func ParseRange(text string) (Range, error) {
	lo, hi, found := strings.Cut(strings.TrimSpace(text), "-")
	first, err := strconv.Atoi(lo)
	if err != nil || first <= 0 {
		return Range{}, fmt.Errorf("range %q: want N or LO-HI with positive numbers", text)
	}
	if !found {
		return Range{first, first}, nil
	}
	last, err := strconv.Atoi(hi)
	if err != nil || last < first {
		return Range{}, fmt.Errorf("range %q: want N or LO-HI with LO <= HI", text)
	}
	return Range{first, last}, nil
}

func ParseDimensions(text string) ([]string, error) {
	var dims []string
	for _, name := range strings.Split(text, ",") {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		known := false
		for _, d := range Dimensions {
			known = known || d == name
		}
		if !known {
			return nil, fmt.Errorf("%w %q (known: %s)", ErrUnknownDimension, name, strings.Join(Dimensions, ", "))
		}
		dims = append(dims, name)
	}
	return dims, nil
}

type Selection struct {
	Cycles *Range
	Waves  *Range
	Last   int
}

type Group struct {
	Key    map[string]string `json:"key"`
	Rows   int               `json:"rows"`
	Tokens Tokens            `json:"tokens"`
	CWU    float64           `json:"cwu_millions"`
}

type Wave struct {
	Wave    int      `json:"wave"`
	Cycles  int      `json:"cycles"`
	Shipped int      `json:"shipped"`
	CWU     float64  `json:"cwu_millions"`
	M2      *float64 `json:"m2_cwu_per_shipped"`
}

type Report struct {
	Cycles          []int    `json:"cycles"`
	Rows            int      `json:"rows"`
	UnmeasuredRows  int      `json:"unmeasured_rows"`
	UnmeasuredShare float64  `json:"unmeasured_share"`
	Totals          Tokens   `json:"totals"`
	CWU             float64  `json:"cwu_millions"`
	Shipped         int      `json:"shipped"`
	M2              *float64 `json:"m2_cwu_per_shipped"`
	Waves           []Wave   `json:"waves,omitempty"`
	By              []string `json:"by,omitempty"`
	Groups          []Group  `json:"groups,omitempty"`
}

type cycleSpan struct {
	id   int
	wave int
}

func Build(evolveDir string, sel Selection, by []string, weights WeightSet) (Report, error) {
	runsDir := filepath.Join(evolveDir, "runs")
	spans, waveOrder, err := selectCycles(evolveDir, runsDir, sel)
	if err != nil {
		return Report{}, err
	}
	rep := Report{By: by}
	acc := newAccumulator(by, weights)
	waves := map[int]*Wave{}
	for _, n := range waveOrder {
		waves[n] = &Wave{Wave: n}
	}
	for _, span := range spans {
		rep.Cycles = append(rep.Cycles, span.id)
		workspace := filepath.Join(runsDir, fmt.Sprintf("cycle-%d", span.id))
		read, err := llmcalls.ReadWorkspace(workspace)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Report{}, err
		}
		cycleCWU := acc.addRows(read)
		shipped := cycleShipped(workspace)
		if shipped {
			rep.Shipped++
		}
		if w := waves[span.wave]; w != nil {
			w.Cycles++
			w.CWU += cycleCWU
			if shipped {
				w.Shipped++
			}
		}
	}
	rep.Rows, rep.UnmeasuredRows, rep.Totals, rep.CWU, rep.Groups = acc.result()
	if rep.Rows > 0 {
		rep.UnmeasuredShare = float64(rep.UnmeasuredRows) / float64(rep.Rows)
	}
	rep.M2 = perShipped(rep.CWU, rep.Shipped)
	for _, n := range waveOrder {
		waves[n].M2 = perShipped(waves[n].CWU, waves[n].Shipped)
		rep.Waves = append(rep.Waves, *waves[n])
	}
	return rep, nil
}

func perShipped(cwu float64, shipped int) *float64 {
	if shipped == 0 {
		return nil
	}
	v := cwu / float64(shipped)
	return &v
}

func cycleShipped(workspace string) bool {
	data, err := os.ReadFile(filepath.Join(workspace, "run.json"))
	if err != nil {
		return false
	}
	var run struct {
		Shipped bool `json:"shipped"`
	}
	return json.Unmarshal(data, &run) == nil && run.Shipped
}

func cycleIDs(runsDir string) ([]int, error) {
	entries, err := os.ReadDir(runsDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", runsDir, err)
	}
	var ids []int
	for _, e := range entries {
		if m := cycleDir.FindStringSubmatch(e.Name()); m != nil && e.IsDir() {
			id, _ := strconv.Atoi(m[1])
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids, nil
}

func selectCycles(evolveDir, runsDir string, sel Selection) ([]cycleSpan, []int, error) {
	ids, err := cycleIDs(runsDir)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case sel.Waves != nil:
		return selectWaves(evolveDir, ids, *sel.Waves)
	case sel.Cycles != nil:
		var spans []cycleSpan
		for _, id := range ids {
			if id >= sel.Cycles.Lo && id <= sel.Cycles.Hi {
				spans = append(spans, cycleSpan{id: id})
			}
		}
		return spans, nil, nil
	}
	if sel.Last > 0 && len(ids) > sel.Last {
		ids = ids[len(ids)-sel.Last:]
	}
	spans := make([]cycleSpan, len(ids))
	for i, id := range ids {
		spans[i] = cycleSpan{id: id}
	}
	return spans, nil, nil
}

func selectWaves(evolveDir string, ids []int, want Range) ([]cycleSpan, []int, error) {
	records, err := wave.NewStore(evolveDir).Records()
	if err != nil {
		return nil, nil, err
	}
	var spans []cycleSpan
	var order []int
	for i, rec := range records {
		if rec.Number < want.Lo || rec.Number > want.Hi {
			continue
		}
		order = append(order, rec.Number)
		ceiling := math.MaxInt
		if i+1 < len(records) {
			ceiling = records[i+1].CycleFloor - 1
		}
		for _, id := range ids {
			if id >= rec.CycleFloor && id <= ceiling {
				spans = append(spans, cycleSpan{id: id, wave: rec.Number})
			}
		}
	}
	if len(order) == 0 {
		return nil, nil, fmt.Errorf("no wave record for waves %d-%d under %s", want.Lo, want.Hi, evolveDir)
	}
	return spans, order, nil
}

type accumulator struct {
	by        []string
	weights   WeightSet
	rows      int
	unmeasure int
	totals    Tokens
	cwu       float64
	groups    map[string]*Group
}

func newAccumulator(by []string, weights WeightSet) *accumulator {
	return &accumulator{by: by, weights: weights, groups: map[string]*Group{}}
}

func (a *accumulator) addRows(read llmcalls.ReadResult) float64 {
	a.rows += read.Skipped
	a.unmeasure += read.Skipped
	var cycleCWU float64
	for _, rec := range read.Records {
		tokens := Tokens{rec.Tokens.Input, rec.Tokens.Output, rec.Tokens.CacheRead, rec.Tokens.CacheWrite}
		cwu := a.weights.For(rec.CLI).CWU(tokens)
		a.rows++
		if rec.UsageStatus != llmcalls.UsageMeasured {
			a.unmeasure++
		}
		a.totals = a.totals.Add(tokens)
		a.cwu += cwu
		cycleCWU += cwu
		if len(a.by) > 0 {
			a.group(rec).add(tokens, cwu)
		}
	}
	return cycleCWU
}

func (g *Group) add(tokens Tokens, cwu float64) {
	g.Rows++
	g.Tokens = g.Tokens.Add(tokens)
	g.CWU += cwu
}

func (a *accumulator) group(rec llmcalls.Record) *Group {
	key := make(map[string]string, len(a.by))
	parts := make([]string, len(a.by))
	for i, dim := range a.by {
		key[dim] = dimensionValue(rec, dim)
		parts[i] = key[dim]
	}
	id := strings.Join(parts, "\x00")
	g, ok := a.groups[id]
	if !ok {
		g = &Group{Key: key}
		a.groups[id] = g
	}
	return g
}

func dimensionValue(rec llmcalls.Record, dim string) string {
	var v string
	switch dim {
	case "phase":
		v = rec.Phase
	case "profile":
		v = rec.Profile
	case "purpose":
		v = rec.Purpose
	case "cli":
		v = rec.CLI
	case "family":
		v = llmroute.Family(rec.CLI)
	case "model":
		v = rec.Model
	}
	if v == "" {
		return Unset
	}
	return v
}

func (a *accumulator) result() (rows, unmeasured int, totals Tokens, cwu float64, groups []Group) {
	for _, g := range a.groups {
		groups = append(groups, *g)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].CWU != groups[j].CWU {
			return groups[i].CWU > groups[j].CWU
		}
		return a.keyText(groups[i]) < a.keyText(groups[j])
	})
	return a.rows, a.unmeasure, a.totals, a.cwu, groups
}

func (a *accumulator) keyText(g Group) string {
	parts := make([]string, len(a.by))
	for i, dim := range a.by {
		parts[i] = g.Key[dim]
	}
	return strings.Join(parts, "\x00")
}

func Render(w io.Writer, r Report) {
	fmt.Fprintf(w, "Token report (llm-calls) - %d cycles\n", len(r.Cycles))
	fmt.Fprintf(w, "Rows: %d\n", r.Rows)
	fmt.Fprintf(w, "Unmeasured rows: %d/%d (%.1f%%)\n", r.UnmeasuredRows, r.Rows, r.UnmeasuredShare*100)
	fmt.Fprintf(w, "Tokens: input=%d output=%d cache_read=%d cache_write=%d\n", r.Totals.Input, r.Totals.Output, r.Totals.CacheRead, r.Totals.CacheWrite)
	fmt.Fprintf(w, "CWU %.1f M\n", r.CWU)
	fmt.Fprintf(w, "Landed cycles: %d\n", r.Shipped)
	fmt.Fprintf(w, "Overall %s\n", m2Text(r.M2))
	for _, wv := range r.Waves {
		fmt.Fprintf(w, "wave %d cycles %d landed %d CWU %.1f %s\n", wv.Wave, wv.Cycles, wv.Shipped, wv.CWU, m2Text(wv.M2))
	}
	if len(r.Groups) == 0 {
		return
	}
	fmt.Fprintf(w, "\nSplit by %s\n", strings.Join(r.By, ","))
	for _, g := range r.Groups {
		keys := make([]string, len(r.By))
		for i, dim := range r.By {
			keys[i] = g.Key[dim]
		}
		fmt.Fprintf(w, "%s rows=%d input=%d output=%d cache_read=%d cache_write=%d CWU %.1f M\n",
			strings.Join(keys, "/"), g.Rows, g.Tokens.Input, g.Tokens.Output, g.Tokens.CacheRead, g.Tokens.CacheWrite, g.CWU)
	}
}

func m2Text(m2 *float64) string {
	if m2 == nil {
		return "M2 not defined"
	}
	return fmt.Sprintf("M2 %.1f", *m2)
}
