package selfheal

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const greenMainSHA = "9a9a9a9a9a9a9a9a"

var jobKey = baseattr.Key{Package: core.CIPackage, Test: "build=failure"}

func (f *boundFixture) onMainGreen(run *releaseRun) error {
	f.t.Helper()
	return StopRelease{
		EvolveDir: f.evolveDir, Now: t0.Add(time.Hour),
		Event: signalcenter.Event{Origin: "the caller"},
		Emit:  func(e signalcenter.Event) { f.events = append(f.events, e) },
		Consume: func(id string) error {
			run.consumed = append(run.consumed, id)
			return run.consumeErr
		},
	}.OnMainGreen(greenMainSHA)
}

func withJobKey(s mainstop.Stop) mainstop.Stop {
	s.Keys = append(slices.Clone(s.Keys), jobKey)
	return s
}

func onlyJobKey(s mainstop.Stop) mainstop.Stop {
	s.Keys = []baseattr.Key{jobKey}
	return s
}

func TestStopRelease_HeldCIKeysListsOnlyTheJobKeysOfAHeldStop(t *testing.T) {
	t.Parallel()
	f := newBoundFixture(t)
	release := StopRelease{EvolveDir: f.evolveDir}
	if keys, err := release.HeldCIKeys(); err != nil || len(keys) != 0 {
		t.Fatalf("no stop: keys %v err %v, want none", keys, err)
	}
	f.hold(withJobKey)
	if keys, err := release.HeldCIKeys(); err != nil || !slices.Equal(keys, []baseattr.Key{jobKey}) {
		t.Fatalf("mixed stop: keys %v err %v, want only the job key", keys, err)
	}
}

func TestStopRelease_OnMainGreenReleasesOnlyTheJobKeys(t *testing.T) {
	t.Parallel()
	f := newBoundFixture(t)
	f.hold(withJobKey)
	run := &releaseRun{}

	if err := f.onMainGreen(run); err != nil {
		t.Fatal(err)
	}

	stop := f.stop()
	if !stop.Holds() || !slices.Equal(stop.Keys, []baseattr.Key{boundKey}) || stop.ReleasedBy != "" {
		t.Errorf("stop = %+v, want the test key kept and the job key released", stop)
	}
	if len(run.consumed) != 0 || len(f.events) != 0 {
		t.Errorf("consumed %v events %v, want neither while a test key holds", run.consumed, f.events)
	}
}

func TestStopRelease_OnMainGreenOfAJobKeyOnlyStopReleasesItAndConsumesTheFixItem(t *testing.T) {
	t.Parallel()
	f := newBoundFixture(t)
	f.hold(onlyJobKey)
	run := &releaseRun{}

	if err := f.onMainGreen(run); err != nil {
		t.Fatal(err)
	}

	stop := f.stop()
	if stop.Holds() || stop.ReleasedBy != "origin/main CI green at "+greenMainSHA || stop.ReleasedAt == nil {
		t.Errorf("stop = %+v, want a release by the green main", stop)
	}
	if !slices.Equal(run.consumed, []string{boundFixItem}) || len(f.events) != 1 || f.events[0].Code != CodeMainRedStopReleased {
		t.Errorf("consumed %v events %v, want the fix item consumed and one release event", run.consumed, f.events)
	}
}

func TestStopRelease_OnMainGreenPassesTheConsumeErrorOn(t *testing.T) {
	t.Parallel()
	f := newBoundFixture(t)
	f.hold(onlyJobKey)
	boom := errors.New("inbox is read only")

	err := f.onMainGreen(&releaseRun{consumeErr: boom})

	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want the consume error", err)
	}
}

func TestStopRelease_OnMainGreenOfAnAbsentOrReleasedStopIsANoOp(t *testing.T) {
	t.Parallel()
	cases := map[string]func(f *boundFixture){
		"no record": func(*boundFixture) {},
		"released": func(f *boundFixture) {
			f.hold(func(s mainstop.Stop) mainstop.Stop { return s.Released(s.Keys, "main abc", t0) })
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newBoundFixture(t)
			prepare(f)
			run := &releaseRun{}

			if err := f.onMainGreen(run); err != nil || len(run.consumed) != 0 || len(f.events) != 0 {
				t.Errorf("err %v consumed %v events %v, want a no-op", err, run.consumed, f.events)
			}
		})
	}
}

func TestStopRelease_OnMainGreenReportsARecordThatDoesNotParse(t *testing.T) {
	t.Parallel()
	f := newBoundFixture(t)
	if err := os.WriteFile(mainstop.Path(f.evolveDir), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	run := &releaseRun{}

	if err := f.onMainGreen(run); err == nil || len(run.consumed) != 0 {
		t.Errorf("err %v consumed %v, want the read error and no release", err, run.consumed)
	}
}
