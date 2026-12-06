package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

const (
	latencyAlertFile   = "latency-alert.json"
	latencyAlertOpen   = "open"
	latencyAlertClosed = "closed"
	latencyAlertOwner  = "console"
	latencyTrendMargin = 0.02
)

type latencyAlert struct {
	ID         string   `json:"id"`
	State      string   `json:"state"`
	Seq        int      `json:"seq"`
	Item       string   `json:"item"`
	Owner      string   `json:"owner"`
	Count      int      `json:"count"`
	FirstWave  int      `json:"first_wave"`
	LastWave   int      `json:"last_wave"`
	Trend      string   `json:"trend"`
	Reasons    []string `json:"reasons"`
	LiveShare  *float64 `json:"live_share"`
	GateShare  *float64 `json:"gate_share"`
	NextAction string   `json:"next_action"`
}

func latencyNextAction(run []lanetime.Verdict) string {
	return fmt.Sprintf("Run evolve wave latency --wave %d, find where the live lanes or the host gate time went, and fix the cause at its source.", run[len(run)-1].Wave)
}

func latencyTrend(run []lanetime.Verdict) string {
	first, last := run[0], run[len(run)-1]
	delta := (last.LiveShare - first.LiveShare) - (last.GateShare - first.GateShare)
	switch {
	case delta > latencyTrendMargin:
		return "improving"
	case delta < -latencyTrendMargin:
		return "worsening"
	}
	return "steady"
}

func settleLatencyAlert(prev *latencyAlert, run []lanetime.Verdict) (alert *latencyAlert, opened bool) {
	if len(run) < lanetime.BreachRunToAlarm {
		if prev == nil {
			return nil, false
		}
		closed := *prev
		closed.State = latencyAlertClosed
		return &closed, false
	}
	newest := run[len(run)-1]
	live, gate := newest.LiveShare, newest.GateShare
	a := &latencyAlert{
		State: latencyAlertOpen, Owner: latencyAlertOwner, Count: len(run),
		FirstWave: run[0].Wave, LastWave: newest.Wave, Trend: latencyTrend(run),
		Reasons: newest.Reasons, LiveShare: &live, GateShare: &gate, NextAction: latencyNextAction(run),
	}
	if prev != nil && prev.State == latencyAlertOpen {
		a.ID, a.Seq, a.Item, a.FirstWave = prev.ID, prev.Seq, prev.Item, prev.FirstWave
		return a, false
	}
	a.Seq = 1
	if prev != nil {
		a.Seq = prev.Seq + 1
	}
	a.ID = fmt.Sprintf("latency-wave-alert-%d", a.Seq)
	a.Item = latencyBreachItem(run).ID
	return a, true
}

func loadLatencyAlert(evolveDir string) (*latencyAlert, error) {
	raw, err := os.ReadFile(filepath.Join(evolveDir, latencyAlertFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a latencyAlert
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, fmt.Errorf("read %s: %w", latencyAlertFile, err)
	}
	return &a, nil
}

func saveLatencyAlert(evolveDir string, a *latencyAlert) error {
	return atomicwrite.JSON(filepath.Join(evolveDir, latencyAlertFile), a)
}
