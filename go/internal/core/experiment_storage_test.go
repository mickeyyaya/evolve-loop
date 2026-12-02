package core

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/experiment"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func cycleExperimentRow(id string) policy.Experiment {
	return policy.Experiment{
		ID: id, Class: "A", Design: policy.DesignConcurrent, Unit: policy.UnitCycle,
		Variants: []policy.ExperimentVariant{
			{Name: "control", Policy: map[string]any{"cover_changed.stage": "off"}},
			{Name: "treatment", Policy: map[string]any{"cover_changed.stage": "enforce"}},
		},
		Allocation: []int{50, 50},
		DeltaMin:   0.8,
	}
}

func experimentOrchestrator(storage Storage, base policy.Policy, policyPath string) *Orchestrator {
	return NewOrchestrator(storage, nil, nil, WithExperiments(base, policyPath, StampSources{}))
}

func stampedOrchestrator(t *testing.T, storage Storage, sources StampSources) *Orchestrator {
	t.Helper()
	policyPath := filepath.Join(t.TempDir(), "policy.json")
	return NewOrchestrator(storage, nil, nil, WithExperiments(policy.Policy{}, policyPath, sources))
}

func landingExperimentRow(id string) policy.Experiment {
	row := cycleExperimentRow(id)
	row.Unit = "landing"
	return row
}

func TestRunRecord_CarriesTheConfigHashAndRegistersTheRows(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	base := policy.Policy{Experiments: []policy.Experiment{landingExperimentRow("run-record")}}
	policyPath := filepath.Join(t.TempDir(), "policy.json")
	o := experimentOrchestrator(fs, base, policyPath)

	if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 41, Phase: "start"}); err != nil {
		t.Fatalf("write: %v", err)
	}

	want, err := experiment.Resolve(base, policy.UnitCycle, "41")
	if err != nil {
		t.Fatal(err)
	}
	if len(fs.cycleStateLog) != 1 {
		t.Fatalf("inner storage saw %d writes, want 1", len(fs.cycleStateLog))
	}
	got := fs.cycleStateLog[0]
	if got.ConfigHash != want.ConfigHash || len(got.Experiments) != 0 {
		t.Fatalf("run record = %+v %q, want no arms and %q", got.Experiments, got.ConfigHash, want.ConfigHash)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["config_hash"]; !ok {
		t.Fatalf("the run record has no config_hash field: %s", raw)
	}
	if _, ok := fields["harness_version"]; ok {
		t.Fatal("a cycle with no harness version source must write no placeholder")
	}
	if _, ok := fields["covariates"]; ok {
		t.Fatal("a cycle with no covariate source must write no covariates")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(policyPath), policy.ExperimentRegistryFile)); err != nil {
		t.Fatalf("the first assignment must write the registration record: %v", err)
	}
}

func TestExperimentStorage_AStampedRecordIsNotStampedAgain(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	base := policy.Policy{Experiments: []policy.Experiment{cycleExperimentRow("once")}}
	o := experimentOrchestrator(fs, base, filepath.Join(t.TempDir(), "policy.json"))
	stamped := CycleState{CycleID: 3, ConfigHash: "already"}
	if err := o.storage.WriteCycleState(context.Background(), stamped); err != nil {
		t.Fatal(err)
	}
	if got := fs.cycleStateLog[0]; got.ConfigHash != "already" || got.Experiments != nil {
		t.Fatalf("a stamped record changed: %+v", got)
	}
	if err := o.storage.WriteCycleState(context.Background(), CycleState{}); err != nil {
		t.Fatal(err)
	}
	if got := fs.cycleStateLog[1]; got.ConfigHash != "" {
		t.Fatalf("a record with no cycle id must stay unstamped: %+v", got)
	}
}

func TestExperimentStorage_ARefusedRegistrationFailsTheWrite(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	row := landingExperimentRow("frozen")
	policyPath := filepath.Join(dir, "policy.json")
	if err := policy.RegisterExperiments(policyPath, []policy.Experiment{row}); err != nil {
		t.Fatal(err)
	}
	changed := row
	changed.MaxN = 77
	fs := &fakeStorage{}
	o := experimentOrchestrator(fs, policy.Policy{Experiments: []policy.Experiment{changed}}, policyPath)
	err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 5})
	if !errors.Is(err, policy.ErrAnalysisFrozen) {
		t.Fatalf("got %v, want ErrAnalysisFrozen", err)
	}
	if len(fs.cycleStateLog) != 0 {
		t.Fatal("a refused registration must not write the run record")
	}
}

func TestExperimentStorage_AFailingHarnessVersionRegistersNoRow(t *testing.T) {
	t.Parallel()
	policyPath := filepath.Join(t.TempDir(), "policy.json")
	base := policy.Policy{Experiments: []policy.Experiment{landingExperimentRow("unregistered")}}
	versionErr := errors.New("judge unreadable")
	sources := StampSources{HarnessVersion: func() (string, error) { return "", versionErr }}
	fs := &fakeStorage{}
	o := NewOrchestrator(fs, nil, nil, WithExperiments(base, policyPath, sources))

	err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 6})

	if !errors.Is(err, versionErr) {
		t.Fatalf("got %v, want the version error", err)
	}
	if len(fs.cycleStateLog) != 0 {
		t.Fatal("a failed version must not write the run record")
	}
	registry := filepath.Join(filepath.Dir(policyPath), policy.ExperimentRegistryFile)
	if _, statErr := os.Stat(registry); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the registry must not exist after a failed version: stat err = %v", statErr)
	}
}

func TestExperimentStorage_ALiveCycleRowIsRefusedUntilTheArmValuesReachThePhases(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "policy.json")
	fs := &fakeStorage{}
	base := policy.Policy{Experiments: []policy.Experiment{landingExperimentRow("fine"), cycleExperimentRow("live")}}
	o := experimentOrchestrator(fs, base, policyPath)
	err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 5})
	var refusal armValuesNotWiredError
	if !errors.As(err, &refusal) {
		t.Fatalf("got %v, want armValuesNotWiredError", err)
	}
	if refusal.row != "live" || refusal.slice != "eval-p0b2-arm-values-reach-each-phase" {
		t.Fatalf("the refusal names row %q and slice %q", refusal.row, refusal.slice)
	}
	if len(fs.cycleStateLog) != 0 {
		t.Fatal("a refused cycle must not write the run record")
	}
	if _, statErr := os.Stat(filepath.Join(dir, policy.ExperimentRegistryFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a refused cycle must not register a row: %v", statErr)
	}
}

func TestExperimentStorage_APolicyThatCannotBeHashedFailsTheWrite(t *testing.T) {
	t.Parallel()
	base := policy.Policy{CLIHealth: &policy.CLIHealthConfig{UsageHoldPercent: math.NaN()}}
	fs := &fakeStorage{}
	o := experimentOrchestrator(fs, base, filepath.Join(t.TempDir(), "policy.json"))
	if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: 5}); err == nil {
		t.Fatal("a policy that cannot be hashed must fail the write")
	}
}

func TestExperimentStorage_KeepsTheStateUpdaterOfTheInnerStorage(t *testing.T) {
	t.Parallel()
	plain := experimentOrchestrator(&fakeStorage{}, policy.Policy{}, "")
	if _, ok := plain.storage.(StateUpdater); ok {
		t.Fatal("a storage with no updater must not gain one")
	}
	inner := &fakeUpdaterStorage{}
	inner.mem.st = State{LastCycleNumber: 9}
	o := experimentOrchestrator(inner, policy.Policy{}, "")
	su, ok := o.storage.(StateUpdater)
	if !ok {
		t.Fatal("the wrapper dropped the StateUpdater of the inner storage")
	}
	got, err := su.UpdateState(context.Background(), func(s *State) { s.LastCycleNumber++ })
	if err != nil || got.LastCycleNumber != 10 {
		t.Fatalf("UpdateState = %+v %v, want LastCycleNumber 10", got, err)
	}
}

func TestExperimentStorage_NoRowsStampsTheHashOfTheBasePolicy(t *testing.T) {
	t.Parallel()
	fs := &fakeStorage{}
	base := policy.Policy{CoverChanged: &policy.CoverChangedPolicy{Stage: "shadow"}}
	o := experimentOrchestrator(fs, base, filepath.Join(t.TempDir(), "policy.json"))
	for cycle := 1; cycle <= 2; cycle++ {
		if err := o.storage.WriteCycleState(context.Background(), CycleState{CycleID: cycle}); err != nil {
			t.Fatal(err)
		}
	}
	want, err := experiment.ConfigHash(base)
	if err != nil {
		t.Fatal(err)
	}
	for i, got := range fs.cycleStateLog {
		if got.ConfigHash != want || len(got.Experiments) != 0 {
			t.Fatalf("cycle %s: %+v %q, want no arms and %q", strconv.Itoa(i+1), got.Experiments, got.ConfigHash, want)
		}
	}
}
