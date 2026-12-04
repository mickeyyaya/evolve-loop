// Package layerreport maps the time records of a wave to spans, finds the critical path of each cycle and builds the layered report of docs/architecture/layered-latency.md section 10. See docs/architecture/packages/internal-layerreport.md.
package layerreport

import (
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/critpath"
	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

const (
	Allowance = time.Second

	layerLane  = "L3"
	layerPhase = "L2"
	layerUnit  = "L0"
	laneName   = "lane"
)

type Segment struct {
	Layer string `json:"layer"`
	Name  string `json:"name"`
}

type Tree struct {
	Root     string
	Spans    []critpath.Span
	Segments map[string]Segment
}

type OnPath struct {
	Segment   Segment
	Wall      time.Duration
	Exclusive time.Duration
}

type Residual struct {
	Self time.Duration
	Wall time.Duration
}

type Collected struct {
	Cycles   int
	Lane     []float64
	Segments map[Segment][]float64
	Residual map[string]Residual
	Skipped  []int
}

type Row struct {
	Layer    string             `json:"layer"`
	Segment  string             `json:"segment"`
	N        int                `json:"n"`
	P50      *float64           `json:"p50_s,omitempty"`
	Rate     float64            `json:"rate"`
	RefN     int                `json:"ref_n"`
	RefP50   *float64           `json:"ref_p50_s,omitempty"`
	Verdict  latverdict.Verdict `json:"verdict"`
	P        float64            `json:"p,omitempty"`
	DeltaPct float64            `json:"delta_pct,omitempty"`
}

type ResidualRow struct {
	Phase string  `json:"phase"`
	Share float64 `json:"share"`
}

type Report struct {
	Cycles    int           `json:"cycles"`
	RefCycles int           `json:"ref_cycles"`
	Lane      Row           `json:"lane"`
	Rows      []Row         `json:"rows"`
	Residual  []ResidualRow `json:"residual"`
}
