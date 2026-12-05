package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
)

func TestNewLaneLeases_TheDefaultStallLimitIsAtLeastTwoWaitBeats(t *testing.T) {
	t.Parallel()
	stall := time.Duration(policy.Policy{}.FleetConfig().Orchestrator.StallMinutes) * time.Minute
	if stall < 2*shipwindow.DefaultWaitBeat {
		t.Fatalf("the default stall limit %v is under two wait beats of %v: a lane that waits would read as stalled between two beats", stall, shipwindow.DefaultWaitBeat)
	}
}

func TestNewLaneLeases_AStallLimitUnderTwoWaitBeatsPrintsAWarning(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		stallMinutes int
		wantWarn     bool
	}{
		"under two beats": {9, true},
		"at two beats":    {10, false},
		"above two beats": {30, false},
	} {
		t.Run(name, func(t *testing.T) {
			oc := enforceOrchestrator
			oc.StallMinutes = tc.stallMinutes
			var stderr bytes.Buffer

			_, cfg := newLaneLeases(t.TempDir(), oc, nil, &stderr)

			warned := strings.Contains(stderr.String(), "[loop] WARN: orchestrator: stall limit")
			if warned != tc.wantWarn {
				t.Errorf("stall %dm: warned = %v, want %v\n%s", tc.stallMinutes, warned, tc.wantWarn, stderr.String())
			}
			if cfg.Stall != time.Duration(tc.stallMinutes)*time.Minute {
				t.Errorf("stall = %v: the warning must not change the limit", cfg.Stall)
			}
		})
	}
}
