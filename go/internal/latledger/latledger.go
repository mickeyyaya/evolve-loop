// Package latledger holds the ledger of changes of layered latency: one row for each change with its baseline, its waves after, the two p values and the verdict. See docs/architecture/packages/internal-latledger.md.
package latledger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/latverdict"
)

const MethodShadow = "shadow"

var Methods = []string{"wave", "ab", "switchback", MethodShadow}

type Side struct {
	Waves   []int     `json:"waves"`
	N       int       `json:"n"`
	P50     float64   `json:"p50_s"`
	Samples []float64 `json:"samples_s"`
}

type Test struct {
	PMW        float64 `json:"p_mann_whitney"`
	PKS        float64 `json:"p_kolmogorov_smirnov"`
	NoiseFloor float64 `json:"noise_floor"`
}

type Row struct {
	ID         string             `json:"id"`
	Kind       string             `json:"kind"`
	Wave       int                `json:"wave"`
	Layer      string             `json:"layer"`
	Segment    string             `json:"segment"`
	Method     string             `json:"method"`
	Baseline   Side               `json:"baseline"`
	After      Side               `json:"after"`
	DeltaS     float64            `json:"delta_s"`
	DeltaPct   float64            `json:"delta_pct"`
	Test       Test               `json:"test"`
	Verdict    latverdict.Verdict `json:"verdict"`
	RecordedAt time.Time          `json:"recorded_at"`
	Hub        string             `json:"hub"`
}

type Spec struct {
	ID, Kind, Layer, Segment, Method string
	Wave                             int
	BaselineWaves, AfterWaves        []int
	Hub                              string
	Now                              time.Time
	NoiseFloor                       float64
}

type Store struct{ Path string }

func NewRow(spec Spec, baseline, after []float64) Row {
	row := Row{
		ID: spec.ID, Kind: spec.Kind, Wave: spec.Wave, Layer: spec.Layer, Segment: spec.Segment, Method: spec.Method,
		Baseline: sideOf(spec.BaselineWaves, baseline), After: sideOf(spec.AfterWaves, after),
		Verdict: latverdict.NotMeasured, RecordedAt: spec.Now, Hub: spec.Hub,
		Test: Test{NoiseFloor: spec.NoiseFloor},
	}
	if len(baseline) == 0 || len(after) == 0 {
		return row
	}
	j := latverdict.Judge(baseline, after, spec.NoiseFloor)
	row.DeltaS = row.After.P50 - row.Baseline.P50
	row.DeltaPct = j.DeltaPct()
	row.Test.PMW, row.Test.PKS = j.PMW, j.PKS
	row.Verdict = j.Verdict
	if j.Verdict == latverdict.NTooSmall || spec.Method == MethodShadow {
		row.Verdict = latverdict.Unknown
	}
	return row
}

func sideOf(waves []int, samples []float64) Side {
	return Side{Waves: waves, N: len(samples), P50: latverdict.Median(samples), Samples: samples}
}

func (r Row) Gain() bool { return r.Verdict == latverdict.Different && r.DeltaPct < 0 }

func (r Row) Loss() bool { return r.Verdict == latverdict.Different && r.DeltaPct > 0 }

func Latest(rows []Row, id string) (Row, bool) {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].ID == id {
			return rows[i], true
		}
	}
	return Row{}, false
}

func StatusOf(rows []Row, id string) latverdict.Verdict {
	if row, ok := Latest(rows, id); ok {
		return row.Verdict
	}
	return latverdict.NotMeasured
}

func Gained(rows []Row, id string) bool {
	row, ok := Latest(rows, id)
	return ok && row.Gain()
}

func (s Store) Append(r Row) error {
	line, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("latledger: encode row %q: %w", r.ID, err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return fmt.Errorf("latledger: %w", err)
	}
	f, err := os.OpenFile(s.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("latledger: %w", err)
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

func (s Store) List() ([]Row, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("latledger: %w", err)
	}
	var rows []Row
	for n, line := range bytes.Split(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var row Row
		if err := json.Unmarshal(line, &row); err != nil {
			return nil, fmt.Errorf("latledger: %s line %d: %w", s.Path, n+1, err)
		}
		rows = append(rows, row)
	}
	return rows, nil
}
