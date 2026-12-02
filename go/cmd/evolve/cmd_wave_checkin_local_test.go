package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func a6Of(t *testing.T, state wavehealth.CIState) wavehealth.Step {
	t.Helper()
	report := wavehealth.Evaluate(wavehealth.Snapshot{
		Loop: wavehealth.Have(wavehealth.LoopState{Running: true}),
		CI:   wavehealth.Have(state),
	})
	for _, s := range report.Steps {
		if s.ID == "A6" {
			return s
		}
	}
	t.Fatalf("the report has no A6 step: %+v", report.Steps)
	return wavehealth.Step{}
}

func localA6(t *testing.T, j *localJourney) wavehealth.Step {
	t.Helper()
	fetch := func(ctx context.Context, root string) statusRemote {
		return statusLocalMainCI(ctx, j.env, root)
	}
	return a6Of(t, mainCIFrom(fetch)(j.work.Dir))
}

func TestCheckinA6ReadsLocalVerdictAtLocalSource(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		redOn   string
		verify  bool
		result  wavehealth.Result
		reading string
		action  string
	}{
		{"a green record", "", true, wavehealth.ResultOK, "completed success", ""},
		{"a red record", "cover-changed", true, wavehealth.ResultFixLocal, "completed failure", "evolve integration"},
		{"no record of the head", "", false, wavehealth.ResultFixLocal, "no record", "evolve integration verify"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			j, floor := stepJourney(t, c.redOn, testFailOutput)
			if c.verify {
				j.run("verify")
			}
			ranBefore := floor.ran()

			a6 := localA6(t, j)

			if a6.Result != c.result || !strings.Contains(a6.Reading, c.reading) || !strings.Contains(a6.Action, c.action) {
				t.Errorf("A6 = {%s %q %q}; want result %s, reading with %q, action with %q", a6.Result, a6.Reading, a6.Action, c.result, c.reading, c.action)
			}
			if strings.Contains(a6.Action, "ci classify") || strings.Contains(a6.Action, "doctor probe gh") {
				t.Errorf("A6 action %q names a GitHub verb at the local source", a6.Action)
			}
			if floor.ran() != ranBefore {
				t.Errorf("A6 ran %d tiers; it reads the record and runs none", floor.ran()-ranBefore)
			}
			j.noRemoteCalls(t)
		})
	}
}

func TestStatusMainCIAtLocalSourceReadsTheRecordWithoutGH(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	if rc, out, errb := j.run("verify"); rc != 0 {
		t.Fatalf("verify rc=%d out=%q err=%q", rc, out, errb)
	}

	got := statusMainCI(context.Background(), j.work.Dir)

	runs, _ := got.Items.([]statusCIRun)
	if !got.Available || len(runs) != 1 || runs[0].Status != "completed" || runs[0].Conclusion != "success" {
		t.Fatalf("statusMainCI at local = %+v, want one completed success run read from the record", got)
	}
}

func TestStatusMainCINamesAnUnreadableMainSourceAndCallsNoGH(t *testing.T) {
	t.Parallel()
	root := shipRootWithPolicy(t, `{"integration":{"main_source":"bogus"}}`)

	got := statusMainCI(context.Background(), root)

	if got.Available || got.Error == "" || strings.Contains(got.Error, "gh run list") {
		t.Errorf("statusMainCI with an unreadable main source = %+v, want an error from the source and no gh call", got)
	}
}

func TestStatusMainCIAtLocalSourceNamesAnUnreadableHead(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.work.Git("update-ref", "-d", "refs/heads/main")

	got := statusLocalMainCI(context.Background(), j.env, j.work.Dir)

	a6 := a6Of(t, ciStateOf(got))
	if got.Available || got.Error == "" || a6.Result != wavehealth.ResultFixLocal || !strings.Contains(a6.Action, "evolve integration verify") {
		t.Errorf("an unreadable head gave %+v and A6 %+v; want unavailable with an error and FIX-LOCAL naming evolve integration verify", got, a6)
	}
}

func TestStatusMainCIAtLocalSourceNamesAnUnsoundRecord(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	j.run("verify")
	head := j.mainHead()
	j.work.Write(".evolve/local-ci/"+head+".json", "{not json")

	got := statusLocalMainCI(context.Background(), j.env, j.work.Dir)

	if got.Available || !strings.Contains(got.Error, head) {
		t.Errorf("an unsound record gave %+v; want unavailable with an error that names the head", got)
	}
}
