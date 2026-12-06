//go:build integration

package ship

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/shiptest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
)

type landingWindow struct {
	clock *shipwindowtest.Clock
	beats *shipwindowtest.Beats
	lease *shipwindow.Lease
	lost  chan *shipwindow.LostError
	ctx   context.Context
}

func holdTheLandingWindow(t *testing.T, l shiptest.Lane) *landingWindow {
	t.Helper()
	h := &landingWindow{clock: shipwindowtest.NewClock(), beats: shipwindowtest.NewBeats(), lost: make(chan *shipwindow.LostError, 1)}
	w := windowOptions(h.clock, h.beats, nil, 101)
	w.OnLost = func(e *shipwindow.LostError) { h.lost <- e }
	lease, err := shipwindow.Acquire(context.Background(), filepath.Join(l.Repo, ".evolve"), w)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Release() })
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	h.lease, h.ctx = lease, shipwindow.WithHeld(ctx, lease)
	return h
}

func (h *landingWindow) loseAtTheCap(t *testing.T) {
	t.Helper()
	h.clock.Advance(shipwindow.DefaultMaxHold)
	h.beats.Tick(t, h.clock.Now())
	select {
	case <-h.lost:
	case <-time.After(5 * time.Second):
		t.Fatal("the hold at the cap was not marked lost")
	}
}

func TestLandLostLease_ALeaseLostBeforeTheLandStepDeliversNoRecord(t *testing.T) {
	l := shiptest.LaneReadyToLand(t)
	h := holdTheLandingWindow(t, l)
	h.loseAtTheCap(t)
	rr := &recordingRunner{}

	res, err := Run(h.ctx, laneOptions(l, rr.run(), fleetIntegration(policy.FleetIntegrationEnforce)))

	if err == nil {
		t.Fatalf("a lane whose lease was lost shipped: exit=%v logs=%v", res.ExitCode, res.Logs)
	}
	se, ok := core.AsShipError(err)
	if !ok || se.Code != core.CodeGitFleetRebaseNeeded || se.Class != core.ShipClassTransient {
		t.Fatalf("err = %v, want the transient %s so the recovery rebases and ships again", err, core.CodeGitFleetRebaseNeeded)
	}
	if res.Delivered {
		t.Error("the result reports a delivery for a landing that did not happen")
	}
	if _, statErr := os.Stat(integration.RecordPath(waveDirOf(l), shiptest.LandingCycle)); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("a delivered record exists for a landing under a lost lease (stat err=%v)", statErr)
	}
	if rr.pushs != 0 {
		t.Errorf("%d push(es) ran under a lost lease", rr.pushs)
	}
}

func TestLandLostLease_ALiveLeaseDeliversAndTheLandStepSparesItAtTheCap(t *testing.T) {
	l := shiptest.LaneReadyToLand(t)
	h := holdTheLandingWindow(t, l)
	rr := &recordingRunner{}

	res, err := Run(h.ctx, laneOptions(l, rr.run(), fleetIntegration(policy.FleetIntegrationEnforce)))

	if err != nil || !res.Delivered {
		t.Fatalf("a lane under a live lease must deliver: delivered=%v err=%v logs=%v", res.Delivered, err, res.Logs)
	}
	if _, statErr := os.Stat(integration.RecordPath(waveDirOf(l), shiptest.LandingCycle)); statErr != nil {
		t.Fatalf("no delivered record under a live lease: %v", statErr)
	}
	h.clock.Advance(shipwindow.DefaultMaxHold)
	h.beats.Tick(t, h.clock.Now())
	h.beats.Tick(t, h.clock.Now())
	if lost := h.lease.Err(); lost != nil {
		t.Fatalf("the ship landing did not mark the land step, so the cap took the lease at MaxHold: %v", lost)
	}
	h.clock.Advance(shipwindow.DefaultLandGrace)
	h.beats.Tick(t, h.clock.Now())
	select {
	case e := <-h.lost:
		if e.Step != shipwindow.StepLand {
			t.Errorf("LostError.Step = %q, want %q", e.Step, shipwindow.StepLand)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the cap did not take the lease after MaxHold plus the land grace")
	}
}
