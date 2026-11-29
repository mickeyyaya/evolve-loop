package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var errMainCIUnread = errors.New("gh api check-runs failed")

type scriptedMainCI struct {
	red    bool
	err    error
	asked  []string
	failed []string
}

func (m *scriptedMainCI) read(_ context.Context, root, sha string) (bool, []string, error) {
	m.asked = append(m.asked, root+" "+sha)
	return m.red, m.failed, m.err
}

func (s *stopJourney) openJobKeyStop() string {
	s.t.Helper()
	main := s.originMain()
	s.fixItem = mainstop.FixItemID(main)
	if _, err := core.OpenMainCIRedStop(s.root, core.MainCIRed{Main: main, Failed: []string{"build=failure"}}); err != nil {
		s.t.Fatal(err)
	}
	return main
}

func (s *stopJourney) addTestKey() {
	s.t.Helper()
	_, err := mainstop.Update(s.evolveDir(), func(stop mainstop.Stop, _ bool) (mainstop.Stop, error) {
		return stop.Opened(baseattr.Verdict{MainRed: []baseattr.Key{stopJourneyKey}}, s.fixItem, stopJourneyNow), nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *stopJourney) admit() error {
	s.t.Helper()
	admit := s.env.stopGate(s.root, &strings.Builder{}).Admit
	landed, err := admit(context.Background(), "main-head", "batch-tip")
	if err == nil {
		landed()
	}
	return err
}

func TestStopJourney_ABatchOnAGreenMainReleasesAJobKeyOnlyStopAtEnforce(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.docsPR(1)
	main := s.openJobKeyStop()
	ci := &scriptedMainCI{}
	s.env.MainCI = ci.read

	rc, _, errb := s.batch("1")

	if rc != 0 || s.originMain() == main {
		t.Fatalf("rc=%d moved=%v err=%q, want a batch on a green main to land", rc, s.originMain() != main, errb)
	}
	stop := s.stop()
	if stop.Holds() || stop.ReleasedBy != "origin/main CI green at "+main {
		t.Errorf("stop = %+v, want a release by the green CI of the head the batch composed on", stop)
	}
	if !slices.Equal(ci.asked, []string{s.root + " " + main}) {
		t.Errorf("reader asked %v, want one read of the main head", ci.asked)
	}
	if !inboxProcessed(t, filepath.Join(s.evolveDir(), "inbox"), s.fixItem) || !slices.Equal(s.codes(), []signalcenter.Code{selfheal.CodeMainRedStopReleased}) {
		t.Errorf("codes %v, want the fix item in processed and one release event", s.codes())
	}
}

func TestStopJourney_AMixedStopKeepsItsTestKeyAndRefusesTheBatchOnAGreenMain(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.openJobKeyStop()
	s.addTestKey()
	s.red = []baseattr.Key{stopJourneyKey}
	s.env.MainCI = (&scriptedMainCI{}).read

	err := s.admit()

	if !errors.Is(err, selfheal.ErrMainRedHold) || !slices.Equal(s.stop().Keys, []baseattr.Key{stopJourneyKey}) {
		t.Errorf("err %v keys %v, want the hold and only the test key left", err, s.stop().Keys)
	}
}

func TestStopJourney_TodaysBehaviourACIOnlyStopOnARedMainRefusesTheFixBatch(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.openJobKeyStop()
	s.env.MainCI = (&scriptedMainCI{red: true, failed: []string{"build=failure"}}).read

	err := s.admit()

	if !errors.Is(err, selfheal.ErrMainRedHold) || !s.stop().Holds() {
		t.Errorf("err %v holds %v, want the hold to stay on a red main", err, s.stop().Holds())
	}
}

func TestStopGate_TheReaderOutcomesDecideTheReleaseOfTheJobKeys(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		ci       scriptedMainCI
		released bool
		warns    bool
	}{
		"red":   {ci: scriptedMainCI{red: true}},
		"error": {ci: scriptedMainCI{err: errMainCIUnread}, warns: true},
		"green": {ci: scriptedMainCI{}, released: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStopJourney(t, "enforce")
			s.openJobKeyStop()
			s.env.MainCI = c.ci.read
			var warn strings.Builder

			landed, err := s.env.stopGate(s.root, &warn).Admit(context.Background(), "main-head", "batch-tip")

			if (err == nil) != c.released || s.stop().Holds() == c.released {
				t.Fatalf("err %v holds %v, want released=%v", err, s.stop().Holds(), c.released)
			}
			if !c.released && !errors.Is(err, selfheal.ErrMainRedHold) {
				t.Errorf("err %v, want the hold as today", err)
			}
			if c.released {
				landed()
			}
			if got := strings.Contains(warn.String(), "could not be read"); got != c.warns {
				t.Errorf("warn %q, want a read warning = %v", warn.String(), c.warns)
			}
		})
	}
}

func TestStopGate_WithNoMainCIReaderTheJobKeysStayHeld(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.openJobKeyStop()

	if err := s.admit(); !errors.Is(err, selfheal.ErrMainRedHold) || !s.stop().Holds() {
		t.Errorf("err %v, want the hold with no reader", err)
	}
}

func TestStopGate_AStopWithoutJobKeysNeverReadsTheMainCI(t *testing.T) {
	t.Parallel()
	cases := map[string]func(s *stopJourney){
		"no stop":         func(*stopJourney) {},
		"test keys only":  func(s *stopJourney) { s.addTestKey(); s.red = []baseattr.Key{stopJourneyKey} },
		"unreadable stop": func(s *stopJourney) { s.write("main-red-stop.json", "{not json") },
	}
	for name, arrange := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStopJourney(t, "enforce")
			arrange(s)
			ci := &scriptedMainCI{}
			s.env.MainCI = ci.read

			_ = s.admit()

			if len(ci.asked) != 0 {
				t.Errorf("reader asked %v, want no main CI read without a held job key", ci.asked)
			}
		})
	}
}

func TestStopGate_AReleaseThatFailsWarnsAndAdmitJudgesAsToday(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.openJobKeyStop()
	s.env.MainCI = func(context.Context, string, string) (bool, []string, error) {
		s.write("main-red-stop.json", "{not json")
		return false, nil, nil
	}
	var warn strings.Builder

	_, err := s.env.stopGate(s.root, &warn).Admit(context.Background(), "main-head", "batch-tip")

	if err != nil || !strings.Contains(warn.String(), "main-red stop release") {
		t.Errorf("err %v warn %q, want a release warning and the batch judged on an unreadable record as today", err, warn.String())
	}
}

func TestStopJourney_ARedMainRefusesTheBatchBeforeAnyRelease(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.docsPR(1)
	s.openJobKeyStop()
	ci := &scriptedMainCI{}
	s.env.MainCI = ci.read
	s.gh.main.conclusion = "failure"

	rc, _, _ := s.batch("1")

	if rc == 0 || len(ci.asked) != 0 || !s.stop().Holds() {
		t.Errorf("rc %d asked %v holds %v, want a held batch that never read the CI", rc, ci.asked, s.stop().Holds())
	}
}

func TestStopJourney_ADryRunBatchNeverReadsTheMainCI(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	s.docsPR(1)
	s.openJobKeyStop()
	ci := &scriptedMainCI{}
	s.env.MainCI = ci.read

	s.run("batch", "--dry-run", "--project-root", s.root, "1")

	if len(ci.asked) != 0 || !s.stop().Holds() {
		t.Errorf("asked %v holds %v, want no read and the stop kept", ci.asked, s.stop().Holds())
	}
}
