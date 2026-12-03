// Package perfreadings builds the readings file of a wave, one row for each block and lane. See docs/architecture/packages/internal-perfreadings.md.
package perfreadings

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
)

const (
	FileName     = "perf-readings.ndjson"
	StateOK      = "ok"
	StateMissing = "missing"
)

var marshalRow = func(r Row) ([]byte, error) { return json.Marshal(r) }

type Row struct {
	Wave    int     `json:"wave"`
	Lane    string  `json:"lane"`
	Cycle   int     `json:"cycle"`
	Phase   string  `json:"phase"`
	Attempt int     `json:"attempt"`
	Block   string  `json:"block"`
	SLI     string  `json:"sli"`
	Value   float64 `json:"value"`
	Unit    string  `json:"unit"`
	N       int     `json:"n"`
	State   string  `json:"state"`
}

type laneInput struct {
	Cycle  lanetime.Cycle
	Timing []phasetiming.Entry
}

type waveInput struct {
	Wave    int
	Lanes   []laneInput
	Slots   lanetime.Slots
	Samples int
}

type reading struct {
	phase   string
	attempt int
	sli     string
	unit    string
	value   float64
	n       int
}

func laneKey(l laneInput) string { return fmt.Sprintf("cycle-%d", l.Cycle.ID) }

func build(in waveInput) []Row {
	var rows []Row
	for _, b := range blocks {
		if b.scope == waveScope {
			rows = append(rows, b.rows(in, laneInput{}, "")...)
			continue
		}
		if len(in.Lanes) == 0 {
			rows = append(rows, b.rows(in, laneInput{}, "")...)
		}
		for _, l := range in.Lanes {
			rows = append(rows, b.rows(in, l, laneKey(l))...)
		}
	}
	return rows
}

func (b block) rows(in waveInput, l laneInput, key string) []Row {
	var readings []reading
	if b.read != nil {
		readings = b.read(in, l)
	}
	if len(readings) == 0 {
		return []Row{{Wave: in.Wave, Lane: key, Cycle: l.Cycle.ID, Block: b.id, SLI: b.sli, Unit: b.unit, State: StateMissing}}
	}
	rows := make([]Row, 0, len(readings))
	for _, r := range readings {
		r = b.withDefaults(r)
		rows = append(rows, Row{Wave: in.Wave, Lane: key, Cycle: l.Cycle.ID, Phase: r.phase, Attempt: r.attempt, Block: b.id, SLI: r.sli, Value: r.value, Unit: r.unit, N: r.n, State: StateOK})
	}
	return rows
}

func (b block) withDefaults(r reading) reading {
	if r.sli == "" {
		r.sli, r.unit = b.sli, b.unit
	}
	return r
}

func encode(rows []Row) ([]byte, error) {
	var buf bytes.Buffer
	for _, r := range rows {
		line, err := marshalRow(r)
		if err != nil {
			return nil, fmt.Errorf("encode reading %s: %w", r.Block, err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}
