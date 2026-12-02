package policy

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

var (
	ErrExperimentsTable = errors.New("experiments table")
	ErrAnalysisFrozen   = errors.New("experiment analysis fields are frozen after the first unit")

	ErrExperimentRegistry = errors.New("experiments registry")
)

const (
	DesignConcurrent = "concurrent"
	DesignDuet       = "duet"
	UnitCycle        = "cycle"

	allocationTotal = 100
	maxLooks        = 4
	experimentsKey  = "experiments"
)

var (
	experimentClasses = []string{"A", "B", "C", "D", "E", "F"}
	experimentDesigns = []string{DesignConcurrent, DesignDuet, "switchback", "shadow", "equivalence"}
	experimentUnits   = []string{UnitCycle, "gate_run", "landing", "block"}
)

type ExperimentMetric struct {
	Metric string `json:"metric"`
	Layer  string `json:"layer,omitempty"`
	Better string `json:"better,omitempty"`
}

type ExperimentGuardrail struct {
	Metric  string  `json:"metric"`
	DeltaNI float64 `json:"delta_ni"`
}

type ExperimentVariant struct {
	Name   string         `json:"name"`
	Policy map[string]any `json:"policy"`
}

type Experiment struct {
	ID                 string                `json:"id"`
	Class              string                `json:"class"`
	Design             string                `json:"design"`
	Unit               string                `json:"unit"`
	Variants           []ExperimentVariant   `json:"variants"`
	Allocation         []int                 `json:"allocation,omitempty"`
	Primary            ExperimentMetric      `json:"primary"`
	DeltaMin           float64               `json:"delta_min"`
	DeltaNI            *float64              `json:"delta_ni,omitempty"`
	Guardrails         []ExperimentGuardrail `json:"guardrails,omitempty"`
	Strata             []string              `json:"strata,omitempty"`
	Covariates         []string              `json:"covariates,omitempty"`
	BlockHours         int                   `json:"block_hours,omitempty"`
	BufferBlocks       int                   `json:"buffer_blocks,omitempty"`
	Warmup             int                   `json:"warmup,omitempty"`
	MaxN               int                   `json:"max_n,omitempty"`
	Looks              []int                 `json:"looks,omitempty"`
	AttritionTolerance float64               `json:"attrition_tolerance,omitempty"`
	HarnessVersion     int                   `json:"harness_version,omitempty"`
}

func (e Experiment) EffectiveDeltaNI() float64 {
	if e.DeltaNI != nil {
		return *e.DeltaNI
	}
	return e.DeltaMin
}

type analysisFields struct {
	Primary    ExperimentMetric      `json:"primary"`
	DeltaMin   float64               `json:"delta_min"`
	DeltaNI    float64               `json:"delta_ni"`
	Guardrails []ExperimentGuardrail `json:"guardrails"`
	MaxN       int                   `json:"max_n"`
	Looks      []int                 `json:"looks"`
}

func (e Experiment) analysisFields() analysisFields {
	return analysisFields{e.Primary, e.DeltaMin, e.EffectiveDeltaNI(), e.Guardrails, e.MaxN, e.Looks}
}

func analysisFieldNames() []string {
	typ := reflect.TypeFor[analysisFields]()
	names := make([]string, typ.NumField())
	for i := range names {
		names[i], _, _ = strings.Cut(typ.Field(i).Tag.Get("json"), ",")
	}
	return names
}

func (e Experiment) validate() error {
	if e.ID == "" {
		return fmt.Errorf("%w: a row has no id", ErrExperimentsTable)
	}
	if !slices.Contains(experimentClasses, e.Class) {
		return fmt.Errorf("%w: %q: class %q is not one of %v", ErrExperimentsTable, e.ID, e.Class, experimentClasses)
	}
	if !slices.Contains(experimentDesigns, e.Design) {
		return fmt.Errorf("%w: %q: design %q is not one of %v", ErrExperimentsTable, e.ID, e.Design, experimentDesigns)
	}
	if !slices.Contains(experimentUnits, e.Unit) {
		return fmt.Errorf("%w: %q: unit %q is not one of %v", ErrExperimentsTable, e.ID, e.Unit, experimentUnits)
	}
	if len(e.Looks) > maxLooks {
		return fmt.Errorf("%w: %q: %d looks, at most %d", ErrExperimentsTable, e.ID, len(e.Looks), maxLooks)
	}
	if err := e.validateVariants(); err != nil {
		return err
	}
	return e.validateAllocation()
}

func (e Experiment) validateVariants() error {
	if len(e.Variants) < 2 {
		return fmt.Errorf("%w: %q: %d variants, at least 2", ErrExperimentsTable, e.ID, len(e.Variants))
	}
	names := map[string]bool{}
	for _, v := range e.Variants {
		if v.Name == "" || names[v.Name] {
			return fmt.Errorf("%w: %q: a variant name is empty or repeated: %q", ErrExperimentsTable, e.ID, v.Name)
		}
		names[v.Name] = true
		if err := e.validateVariantKeys(v); err != nil {
			return err
		}
	}
	return nil
}

func (e Experiment) validateVariantKeys(v ExperimentVariant) error {
	keys := slices.Sorted(maps.Keys(v.Policy))
	for i, key := range keys {
		if key == experimentsKey || !registeredKey(key) {
			return fmt.Errorf("%w: %q: variant %q key %q is not a registered policy key", ErrExperimentsTable, e.ID, v.Name, key)
		}
		for _, other := range keys[i+1:] {
			if keysOverlap(key, other) {
				return fmt.Errorf("%w: %q: variant %q sets key %q and key %q, and one holds the other", ErrExperimentsTable, e.ID, v.Name, key, other)
			}
		}
	}
	return nil
}

func keysOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

func (e Experiment) validateAllocation() error {
	if e.Design == DesignDuet {
		if len(e.Allocation) != 0 {
			return fmt.Errorf("%w: %q: a duet runs both arms on each unit and has no allocation", ErrExperimentsTable, e.ID)
		}
		return nil
	}
	if len(e.Allocation) != len(e.Variants) {
		return fmt.Errorf("%w: %q: allocation has %d weights for %d variants", ErrExperimentsTable, e.ID, len(e.Allocation), len(e.Variants))
	}
	sum := 0
	for _, w := range e.Allocation {
		if w < 0 {
			return fmt.Errorf("%w: %q: allocation has a negative weight", ErrExperimentsTable, e.ID)
		}
		sum += w
	}
	if sum != allocationTotal {
		return fmt.Errorf("%w: %q: allocation sums to %d, not %d", ErrExperimentsTable, e.ID, sum, allocationTotal)
	}
	return nil
}

func checkExperimentsTable(rows []Experiment) error {
	ids := map[string]bool{}
	type owned struct{ key, owner string }
	var taken []owned
	for _, row := range rows {
		if err := row.validate(); err != nil {
			return err
		}
		if ids[row.ID] {
			return fmt.Errorf("%w: id %q is used twice", ErrExperimentsTable, row.ID)
		}
		ids[row.ID] = true
		for _, key := range experimentKeys(row) {
			for _, other := range taken {
				if keysOverlap(other.key, key) {
					return fmt.Errorf("%w: experiments %q and %q both set key %q (%q)", ErrExperimentsTable, other.owner, row.ID, key, other.key)
				}
			}
		}
		for _, key := range experimentKeys(row) {
			taken = append(taken, owned{key, row.ID})
		}
	}
	return nil
}

func experimentKeys(row Experiment) []string {
	seen := map[string]bool{}
	var keys []string
	for _, v := range row.Variants {
		for key := range v.Policy {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	slices.Sort(keys)
	return keys
}
