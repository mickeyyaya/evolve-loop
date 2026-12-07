package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const keysRetiredCode = "GATE_REPO_MAIN_RED_STOP_KEYS_RETIRED"

func TestStopOriginKeys_LocalBatchRetiresOriginCIKeysAloneAndLands(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.docsPR(t)
	j.enforce(t)
	seedCIStop(t, j, "build=failure", "lint=failure")
	before := j.mainHead()

	rc, _, errb := j.run("batch")

	if rc != 0 || j.mainHead() == before {
		t.Fatalf("batch rc=%d err=%q moved=%v; want a landing: no origin CI exists at a local source to clear an origin key", rc, errb, j.mainHead() != before)
	}
	if j.stop(t).Holds() {
		t.Errorf("stop = %+v; want the origin keys retired so that nothing holds", j.stop(t))
	}
	if !slices.Contains(j.codes(), keysRetiredCode) {
		t.Errorf("signals = %v; want %s", j.codes(), keysRetiredCode)
	}
	j.noRemoteCalls(t)
}

func TestStopOriginKeys_LocalHoldAdmitsATipWithNoRecordWhenOnlyOriginKeysHold(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.enforce(t)
	head := j.mainHead()
	seedCIStop(t, j, "build=failure")
	hold := stopWiring{env: j.env, projectRoot: j.work.Dir, warn: io.Discard}.hold()
	tipWithNoRecord := strings.Repeat("c", 40)

	_, err := hold.Admit(context.Background(), head, tipWithNoRecord)

	if err != nil {
		t.Fatalf("Admit err = %v; want no hold: no origin CI exists at a local source to clear an origin key", err)
	}
	if j.stop(t).Holds() {
		t.Errorf("stop = %+v; want the origin keys retired", j.stop(t))
	}
	if !slices.Contains(j.codes(), keysRetiredCode) {
		t.Errorf("signals = %v; want %s", j.codes(), keysRetiredCode)
	}
}

func TestStopOriginKeys_LocalBatchRetiresOnlyTheOriginKeysOfAMixedStop(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.docsPR(t)
	j.enforce(t)
	seedCIStop(t, j, "build=failure")
	seedKeyStop(t, j, j.mainHead(), keyA)
	j.keyRed = []baseattr.Key{keyA}
	before := j.mainHead()

	rc, _, errb := j.run("batch")

	if rc == 0 || j.mainHead() != before {
		t.Fatalf("batch rc=%d err=%q moved=%v; want a hold: keyA is still red and no landing fixes it", rc, errb, j.mainHead() != before)
	}
	if got := j.stop(t).Keys; !slices.Equal(got, []baseattr.Key{keyA}) {
		t.Errorf("keys = %v; want the lane key alone, with the origin key retired", got)
	}
	if !slices.Contains(j.codes(), keysRetiredCode) {
		t.Errorf("signals = %v; want %s", j.codes(), keysRetiredCode)
	}
}

func TestStopOriginKeys_GitHubBatchKeepsTheOriginKeys(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.docsPR(1)
	originKey := baseattr.Key{Package: core.CIPackage, Test: "build=failure"}
	main := s.originMain()
	s.fixItem = mainstop.FixItemID(main)
	_, err := mainstop.Update(s.evolveDir(), func(stop mainstop.Stop, _ bool) (mainstop.Stop, error) {
		return stop.Opened(baseattr.Verdict{MainRed: []baseattr.Key{originKey}, Main: main}, s.fixItem, stopJourneyNow), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before := s.originMain()

	rc, _, errb := s.batch("1")

	if rc != exitRefused || s.originMain() != before {
		t.Fatalf("batch rc=%d err=%q; want a hold with main unmoved, because an origin CI can clear an origin key at a github source", rc, errb)
	}
	if got := s.stop().Keys; !slices.Equal(got, []baseattr.Key{originKey}) {
		t.Errorf("keys = %v; want the origin key kept", got)
	}
	if slices.Contains(s.codes(), signalcenter.Code(keysRetiredCode)) || slices.Contains(s.codes(), selfheal.CodeMainRedStopReleased) {
		t.Errorf("signals = %v; want no retire and no release at a github source", s.codes())
	}
	if !strings.Contains(errb, "is held") {
		t.Errorf("stderr = %q; want the hold", errb)
	}
}

func TestStopOriginKeys_RetireFailureWarnsAndKeepsTheStop(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.enforce(t)
	seedCIStop(t, j, "build=failure")
	dir := filepath.Dir(mainstop.Path(paths.EvolveDirOf(j.work.Dir)))
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	var warn bytes.Buffer

	stopWiring{env: j.env, projectRoot: j.work.Dir, warn: &warn}.retireOriginKeysAtLocal()

	if !strings.Contains(warn.String(), "main-red stop retire") {
		t.Errorf("warn = %q; want the retire failure reported", warn.String())
	}
	if !j.stop(t).Holds() {
		t.Errorf("stop = %+v; want the stop kept after a failed retire", j.stop(t))
	}
}
