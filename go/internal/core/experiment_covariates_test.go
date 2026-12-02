package core

import (
	"context"
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

func floatPtr(v float64) *float64 { return &v }

func intPtr(v int) *int { return &v }

type countingSources struct {
	covariateCalls int
	versionCalls   int
	load           float64
}

func (c *countingSources) sources(version string) StampSources {
	return StampSources{
		Covariates: func(cycleID int) cyclestate.Covariates {
			c.covariateCalls++
			c.load++
			return cyclestate.Covariates{LoadAvg1: floatPtr(c.load), LiveWidth: intPtr(cycleID), SizeClass: "small", CLIVersion: "2.3.16", ServedModel: "claude-opus-5-5"}
		},
		HarnessVersion: func() (string, error) {
			c.versionCalls++
			return version, nil
		},
	}
}

func TestCycleStart_RecordsTheCovariatesBeforeTheFirstPhase(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	counter := &countingSources{load: 1.5}
	o := stampedOrchestrator(t, fs, counter.sources("hv-1"))

	if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 12, Phase: "start"}); err != nil {
		t.Fatal(err)
	}
	first := fs.cycleStateLog[0]
	want := cyclestate.Covariates{LoadAvg1: floatPtr(2.5), LiveWidth: intPtr(12), SizeClass: "small", CLIVersion: "2.3.16", ServedModel: "claude-opus-5-5"}
	if first.Covariates == nil || *first.Covariates.LoadAvg1 != *want.LoadAvg1 || *first.Covariates.LiveWidth != 12 ||
		first.Covariates.SizeClass != "small" || first.Covariates.CLIVersion != "2.3.16" || first.Covariates.ServedModel != "claude-opus-5-5" {
		t.Fatalf("the first write holds %+v, want %+v", first.Covariates, want)
	}

	later := first
	later.Phase = "scout"
	later.Covariates = nil
	if err := o.storage.WriteCycleState(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	if err := o.storage.WriteCycleState(context.Background(), later); err != nil {
		t.Fatal(err)
	}
	if counter.covariateCalls != 1 {
		t.Fatalf("the covariates were read %d times, want once at the start", counter.covariateCalls)
	}
	if got := fs.cycleStateLog[1]; got.Covariates == nil || *got.Covariates.LoadAvg1 != 2.5 {
		t.Fatalf("a later write changed the covariates: %+v", got.Covariates)
	}
	if got := fs.cycleStateLog[2]; got.Covariates != nil {
		t.Fatalf("a stamped record is never filled in again: %+v", got.Covariates)
	}
}

func TestCovariates_TheLoadInsideTheCycleIsNeverRecorded(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	counter := &countingSources{load: 0.5}
	o := stampedOrchestrator(t, fs, counter.sources("hv"))

	if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 3}); err != nil {
		t.Fatal(err)
	}
	record := fs.cycleStateLog[0]
	counter.load = 99
	for _, phase := range []string{"scout", "build", "audit", "ship"} {
		record.Phase = phase
		if err := o.storage.WriteCycleState(context.Background(), record); err != nil {
			t.Fatal(err)
		}
	}
	for i, got := range fs.cycleStateLog {
		if got.Covariates == nil || *got.Covariates.LoadAvg1 != 1.5 {
			t.Fatalf("write %d holds load %+v, want the 1.5 read before the first phase", i, got.Covariates)
		}
	}
	if counter.covariateCalls != 1 {
		t.Fatalf("the load was read %d times, want once", counter.covariateCalls)
	}
}

func TestRunRecord_CarriesTheHarnessVersion(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	counter := &countingSources{}
	o := stampedOrchestrator(t, fs, counter.sources("judge-surface-abc"))

	if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 8}); err != nil {
		t.Fatal(err)
	}
	if err := o.storage.WriteCycleState(context.Background(), fs.cycleStateLog[0]); err != nil {
		t.Fatal(err)
	}
	for i, got := range fs.cycleStateLog {
		if got.HarnessVersion != "judge-surface-abc" {
			t.Fatalf("write %d: harness_version = %q", i, got.HarnessVersion)
		}
	}
	if counter.versionCalls != 1 {
		t.Fatalf("the harness version was computed %d times, want once", counter.versionCalls)
	}
}

func TestRunRecord_AHarnessVersionThatCannotBeComputedFailsTheWrite(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	boom := errors.New("unreadable judge file")
	o := stampedOrchestrator(t, fs, StampSources{HarnessVersion: func() (string, error) { return "", boom }})

	err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 8})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the harness version error", err)
	}
	if len(fs.cycleStateLog) != 0 {
		t.Fatal("a cycle with no harness version must not write its run record")
	}
}
