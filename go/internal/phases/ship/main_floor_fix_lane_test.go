package ship

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var floorVetKey = baseattr.Key{Package: core.FloorPackage, Test: "vet"}

func (l *baseRedLane) holdFloorStop(t *testing.T, tier string, keys ...baseattr.Key) {
	t.Helper()
	rec := integration.VerdictRecord{Commit: l.base, Verdict: integration.Red, Red: []string{tier}, Keys: keys}
	if _, err := core.OpenMainFloorRedStop(l.repo, rec); err != nil {
		t.Fatalf("open the floor stop: %v", err)
	}
}

type capturedRun struct {
	reds [][]baseattr.Key
}

func (c *capturedRun) run(_ context.Context, _ string, reds baseattr.Reds) ([]baseattr.Key, error) {
	c.reds = append(c.reds, slices.Clone(reds.Keys))
	return nil, nil
}

func TestShipStop_TheFloorFixLaneIsAdmittedByTheStopCheckWithNoKeyRun(t *testing.T) {
	t.Parallel()
	l := newBaseRedLane(t)
	l.enforceStop(t)
	l.holdFloorStop(t, "vet")
	held := l.stop(t)
	l.laneScopeNames(t, held.FixItem)
	run := &scriptedBase{answers: [][]baseattr.Key{nil}}
	opts := l.options(run.run)
	opts.WorkspacePath = filepath.Join(l.repo, ".evolve", "runs", "cycle-1")

	got := stopCheckOf(t, opts)

	if got.err != nil {
		t.Errorf("the stop check refused the lane that carries the fix item %s of a floor stop: %v", held.FixItem, got.err)
	}
	if run.calls != 0 {
		t.Errorf("the proof ran %d times; a floor key names a tier, so no lane can run it", run.calls)
	}
}

func TestShipStop_AFloorStopRefusesALaneThatDoesNotCarryTheFixItem(t *testing.T) {
	t.Parallel()
	l := newBaseRedLane(t)
	l.enforceStop(t)
	l.holdFloorStop(t, "vet")
	l.laneScopeNames(t, "some-other-inbox-item")
	run := &scriptedBase{answers: [][]baseattr.Key{nil}}
	opts := l.options(run.run)
	opts.WorkspacePath = filepath.Join(l.repo, ".evolve", "runs", "cycle-1")

	got := stopCheckOf(t, opts)

	var se *shiperr.ShipError
	if !errors.As(got.err, &se) || se.Code != shiperr.CodeMainRedPark {
		t.Errorf("err = %v, want a main-red park for a lane that carries another item", got.err)
	}
}

func TestShipStop_AMixedFloorAndLaneStopProvesOnlyTheLaneKeyAndNeverRunsTheFloorKey(t *testing.T) {
	t.Parallel()
	l := newBaseRedLane(t)
	l.enforceStop(t)
	l.holdFloorStop(t, "vet", redKey)
	held := l.stop(t)
	l.laneScopeNames(t, held.FixItem)
	run := &capturedRun{}
	opts := l.options(run.run)
	opts.WorkspacePath = filepath.Join(l.repo, ".evolve", "runs", "cycle-1")

	got := stopCheckOf(t, opts)

	if len(run.reds) != 1 || !slices.Equal(run.reds[0], []baseattr.Key{redKey}) {
		t.Errorf("key runs = %v, want one run of the lane key alone: a floor key names no package, so the run never gets it", run.reds)
	}
	if got.err != nil || !slices.Equal(got.green, []baseattr.Key{redKey}) {
		t.Errorf("err = %v green = %v, want only the lane key proven green and the floor key left red", got.err, got.green)
	}
}

func TestHeldCIFixItem_NamesTheFixItemOfAHeldFloorStop(t *testing.T) {
	t.Parallel()
	l := newBaseRedLane(t)
	l.holdFloorStop(t, "vet")

	if got := heldCIFixItem(&Options{ProjectRoot: l.repo}, nil); got != l.stop(t).FixItem {
		t.Errorf("heldCIFixItem = %q, want the fix item %q of the floor stop", got, l.stop(t).FixItem)
	}
}

func TestLaneThatCarriesTheFloorFixItemAtLocalRefusesWithNoPush(t *testing.T) {
	t.Parallel()
	t.Run("a held floor stop", func(t *testing.T) {
		t.Parallel()
		assertFloorFixLaneRefusedAtLocal(t, false)
	})
	t.Run("a released floor stop", func(t *testing.T) {
		t.Parallel()
		assertFloorFixLaneRefusedAtLocal(t, true)
	})
}

func assertFloorFixLaneRefusedAtLocal(t *testing.T, released bool) {
	t.Helper()
	h := newLocalDoorHub(t, "local")
	rec := integration.VerdictRecord{Commit: strings.TrimSpace(h.bare.Git("rev-parse", "refs/heads/main")), Verdict: integration.Red, Red: []string{"vet"}}
	if _, err := core.OpenMainFloorRedStop(h.unit, rec); err != nil {
		t.Fatal(err)
	}
	evolveDir := filepath.Join(h.unit, ".evolve")
	stop, _, err := mainstop.Read(evolveDir)
	if err != nil {
		t.Fatal(err)
	}
	if released {
		release := selfheal.StopRelease{EvolveDir: evolveDir, Now: time.Now(), Emit: func(signalcenter.Event) {}, Consume: func(string) error { return nil }}
		if err := release.Keys(stop.Keys, "local floor green at "+rec.Commit); err != nil {
			t.Fatal(err)
		}
	}
	ws := filepath.Join(h.unit, ".evolve", "runs", "cycle-1")
	mustWrite(t, filepath.Join(ws, "triage-decision.json"), `{"schema_version":1,"top_n":[{"id":"`+stop.FixItem+`"}]}`)
	before := h.refs()
	spy := &doorRunner{}

	_, err = New(Config{Runner: spy.run}).Run(context.Background(), core.PhaseRequest{ProjectRoot: h.unit, Workspace: ws, Cycle: 1})

	if errors.Is(err, ErrLanesNeedSliceS3) {
		t.Errorf("err = %v, the lane refusal is lifted at local", err)
	}
	if pushes := spy.pushes(); len(pushes) != 0 {
		t.Errorf("the ship pushed at local: %v", pushes)
	}
	if after := h.refs(); after != before {
		t.Errorf("refs moved:\nbefore %s\nafter  %s", before, after)
	}
}
