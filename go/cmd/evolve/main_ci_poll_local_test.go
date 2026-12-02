package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func TestMainCIPollIsOffAtLocalSource(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)

	if poll := newLoopMainCIPoll(j.work.Dir); poll != nil {
		t.Fatalf("the loop poll at a local source is %+v, want nil so that no ls-remote and no gh runs", poll)
	}
	j.noRemoteCalls(t)
}

func TestMainCIPollWithAnInvalidSourceChangesNoStopAndWarns(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	seedCIStop(t, j, "build=failure")
	before := j.stopBytes()
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte(`{"integration":{"main_source":"bogus"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	poll := newLoopMainCIPoll(j.work.Dir)
	if poll == nil {
		t.Fatal("an unreadable source must not turn the poll into a silent no-op")
	}
	poll.ci = func(context.Context, string, string) (bool, []string, error) {
		t.Error("the poll read a CI state at a source that it cannot read")
		return false, nil, nil
	}
	signals, _, _ := recordingLoopSignals()
	var warn bytes.Buffer

	poll.tick(time.Now(), signals, &warn)

	if j.stopBytes() != before {
		t.Error("the poll changed the stop")
	}
	if !strings.Contains(warn.String(), "WARN: main CI poll") || !strings.Contains(warn.String(), "no stop is opened or closed on an unknown state") {
		t.Errorf("warn = %q; want the WARN line of an unknown state", warn.String())
	}
}

func TestMainCIPollOfAnInvalidSourceReadsNoOriginAndNamesTheSourceError(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, localPolicy)
	if err := os.WriteFile(filepath.Join(j.evolveDir(), "policy.json"), []byte(`{"integration":{"main_source":"bogus"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	poll := newLoopMainCIPoll(j.work.Dir)
	if poll == nil {
		t.Fatal("an unreadable source must not turn the poll into a silent no-op")
	}

	sha, err := poll.originMain(context.Background())

	if err == nil || sha != "" || errors.Is(err, errOriginMainLSRemote) {
		t.Errorf("originMain = %q, %v; want the source error and no ls-remote of origin (D20)", sha, err)
	}
	j.noRemoteCalls(t)
}

func TestMainCIPollGreenReleasesNoFloorKey(t *testing.T) {
	t.Parallel()
	j := newLocalJourney(t, "")
	ci := baseattr.Key{Package: core.CIPackage, Test: "X"}
	seedKeyStop(t, j, oldGitHubMain, ci, floorVet)
	ticker := &scriptedCI{}
	poll := ticker.poll(j.work.Dir, time.Minute)
	signals, _, _ := recordingLoopSignals()

	poll.tick(time.Now(), signals, &bytes.Buffer{})

	stop := j.stop(t)
	if !stop.Holds() || !slices.Equal(stop.Keys, []baseattr.Key{floorVet}) {
		t.Errorf("stop = %+v; want a green GitHub main to release only the CI key", stop)
	}
	if j.inboxItems(t) != 1 {
		t.Error("the fix item left the inbox while a floor key holds")
	}
}
