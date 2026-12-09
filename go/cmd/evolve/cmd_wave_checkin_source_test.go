package main

import (
	"context"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func TestCIStateOf_ReadsTheTypedSourceAndNeverTheWorkflowLabel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		source    string
		workflow  string
		wantLocal bool
	}{
		{"local source under the old label", policy.MainSourceLocal, "local-floor", true},
		{"local source under a renamed label", policy.MainSourceLocal, "renamed-floor", true},
		{"local source under no label", policy.MainSourceLocal, "", true},
		{"github source under the old local label", policy.MainSourceGitHub, "local-floor", false},
		{"github source under its own label", policy.MainSourceGitHub, "required.yml", false},
		{"no source under the old local label", "", "local-floor", false},
	}
	for _, c := range cases {
		run := statusCIRun{Workflow: c.workflow, Branch: "main", Status: "completed", Conclusion: "success"}
		got := ciStateOf(statusRemote{Available: true, Source: c.source, Items: []statusCIRun{run}})
		if got.Local != c.wantLocal {
			t.Errorf("%s: ciStateOf.Local = %t, want %t", c.name, got.Local, c.wantLocal)
		}
	}
}

func TestCIStateOf_AnUnavailableReadingKeepsItsSourceTable(t *testing.T) {
	t.Parallel()
	run := statusCIRun{Workflow: "renamed-floor", Branch: "main"}
	local := ciStateOf(statusRemote{Source: policy.MainSourceLocal, Error: "boom", Items: []statusCIRun{run}})
	if !local.Local || local.Available {
		t.Errorf("an unavailable local reading = %+v, want Local and not Available", local)
	}
	github := ciStateOf(statusRemote{Source: policy.MainSourceGitHub, Error: "boom", Items: []statusCIRun{{Workflow: "local-floor"}}})
	if github.Local || github.Available {
		t.Errorf("an unavailable github reading = %+v, want neither Local nor Available", github)
	}
}

func TestA6Table_ARenamedWorkflowLabelDoesNotChangeIt(t *testing.T) {
	t.Parallel()
	for _, verify := range []bool{false, true} {
		j, _ := stepJourney(t, "", "")
		if verify {
			j.run("verify")
		}
		remote := statusLocalMainCI(context.Background(), j.env, j.work.Dir)
		runs, ok := remote.Items.([]statusCIRun)
		if !ok || len(runs) != 1 {
			t.Fatalf("verify=%t: statusLocalMainCI items = %+v, want one run", verify, remote.Items)
		}
		before := a6Of(t, ciStateOf(remote))

		renamed := remote
		renamed.Items = []statusCIRun{{Workflow: "renamed-floor", Branch: runs[0].Branch, Status: runs[0].Status, Conclusion: runs[0].Conclusion, URL: runs[0].URL}}
		after := a6Of(t, ciStateOf(renamed))

		if !reflect.DeepEqual(before, after) {
			t.Errorf("verify=%t: a renamed workflow label changed the A6 table\nbefore %+v\nafter  %+v", verify, before, after)
		}
		if after.Result == wavehealth.ResultBrake {
			t.Errorf("verify=%t: a local reading under a renamed label fell to BRAKE: %+v", verify, after)
		}
	}
}

func TestA6Table_AGithubReadingUnderTheLocalLabelStaysOnTheGithubTable(t *testing.T) {
	t.Parallel()
	green := statusCIRun{Workflow: "local-floor", Branch: "main", Status: "completed", Conclusion: "success", URL: "https://github.com/o/r/actions/runs/7"}
	a6 := a6Of(t, ciStateOf(statusRemote{Available: true, Source: policy.MainSourceGitHub, Items: []statusCIRun{green}}))
	if a6.Result != wavehealth.ResultOK || a6.Threshold == "" || a6.Action != "" {
		t.Errorf("a green github reading = %+v, want OK on the github table", a6)
	}
	noRecord := statusCIRun{Workflow: "local-floor", Branch: "main", Status: wavehealth.LocalNoRecord}
	a6 = a6Of(t, ciStateOf(statusRemote{Available: true, Source: policy.MainSourceGitHub, Items: []statusCIRun{noRecord}}))
	if a6.Result != wavehealth.ResultBrake {
		t.Errorf("a github reading with status %q = %+v, want BRAKE on the github table", wavehealth.LocalNoRecord, a6)
	}
}

func TestStatusLocalMainCI_CarriesTheLocalSourceOnEveryPath(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", "")
	noRecord := statusLocalMainCI(context.Background(), j.env, j.work.Dir)
	j.run("verify")
	green := statusLocalMainCI(context.Background(), j.env, j.work.Dir)
	j.work.Git("update-ref", "-d", "refs/heads/main")
	unreadable := statusLocalMainCI(context.Background(), j.env, j.work.Dir)

	for name, got := range map[string]statusRemote{"no record": noRecord, "green record": green, "unreadable head": unreadable} {
		if got.Source != policy.MainSourceLocal {
			t.Errorf("%s: statusRemote.Source = %q, want %q", name, got.Source, policy.MainSourceLocal)
		}
	}
}
