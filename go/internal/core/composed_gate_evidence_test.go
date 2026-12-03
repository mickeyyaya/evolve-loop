package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestScopedMergeCarryForward_ARedGateEventNamesItsLogFileAndItsRedPackage(t *testing.T) {
	t.Parallel()

	worktree, diff, patchID := divergedCompositionFixture(t)
	outcomes := allComposedGatesPass()
	outcomes["test"] = ciparity.GateOutcome{
		Status: "fail", Tail: "FAIL", LogPath: "/runs/cycle-9/composed-gate-test.log",
		Reds: baseattr.Reds{Packages: []string{"internal/a", "internal/b"}},
	}
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
	o := declineOrchestrator(t, center, diff, patchID, outcomes)

	if carryOnScopedRung(o, 9, CycleState{ActiveWorktree: worktree, RunID: "run-evidence"}) {
		t.Fatal("a red composed gate must not carry forward")
	}

	if len(events) != 1 {
		t.Fatalf("events = %+v, want one decline event", events)
	}
	f := events[0].Fields
	if f["log_test"] != "/runs/cycle-9/composed-gate-test.log" {
		t.Errorf("fields[log_test] = %q, want the gate log path", f["log_test"])
	}
	if f["red_package"] != "internal/a,internal/b" {
		t.Errorf("fields[red_package] = %q, want the red packages of the gate", f["red_package"])
	}
}

func TestIdentityCarry_TheShadowDecisionNamesTheRedPackage(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	h.gates["test"] = ciparity.GateOutcome{Status: "fail", Tail: "FAIL", Elapsed: time.Second, Reds: baseattr.Reds{Packages: []string{"internal/a", "internal/b"}}}

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if len(run.records) != 1 {
		t.Fatalf("stage records = %+v, want exactly one decision", run.records)
	}
	if got := run.records[0].fields["red_package"]; got != "internal/a,internal/b" {
		t.Errorf("red_package = %q, want the red packages of the gate", got)
	}
}

func TestRedPackageList_APackageRedInTwoGatesIsNamedOnceInGateOrder(t *testing.T) {
	t.Parallel()
	outcomes := map[string]ciparity.GateOutcome{
		"test":     {Reds: baseattr.Reds{Packages: []string{"internal/a", "internal/b"}}},
		"acs":      {Reds: baseattr.Reds{Packages: []string{"internal/b", "internal/c"}}},
		"apicover": {Reds: baseattr.Reds{Packages: []string{"internal/hidden"}}},
	}

	got := redPackageList(outcomes)

	if want := "internal/a,internal/b,internal/c,internal/hidden"; got != want {
		t.Errorf("redPackageList = %q, want %q", got, want)
	}
}

func TestRedPackageList_ManyRedPackagesAreBoundedAndMarkedCut(t *testing.T) {
	t.Parallel()
	var pkgs []string
	for i := 0; i < 40; i++ {
		pkgs = append(pkgs, fmt.Sprintf("example.com/module/internal/package%02d", i))
	}
	outcomes := map[string]ciparity.GateOutcome{"test": {Reds: baseattr.Reds{Packages: pkgs}}}

	got := redPackageList(outcomes)

	if len(got) > signalcenter.MaxLineBytes/4 {
		t.Errorf("len = %d, want at most %d", len(got), signalcenter.MaxLineBytes/4)
	}
	if !strings.HasPrefix(got, "…") {
		t.Errorf("redPackageList = %q, want the cut marked with a leading ellipsis", got)
	}
	if !strings.HasSuffix(got, "package39") {
		t.Errorf("redPackageList = %q, want the newest packages kept", got)
	}
	if runes := utf8.RuneCountInString(got); runes != signalFieldRunes {
		t.Errorf("runes = %d, want %d so the field keeps every package that fits its cap", runes, signalFieldRunes)
	}
}

func TestScopedMergeCarryForward_DeclineKeysEachLogByItsGateAndOmitsEmptyEvidence(t *testing.T) {
	t.Parallel()

	worktree, diff, patchID := divergedCompositionFixture(t)
	outcomes := allComposedGatesPass()
	outcomes["acs"] = ciparity.GateOutcome{Status: "fail", Tail: "FAIL", LogPath: "/runs/cycle-9/composed-gate-acs.log"}
	outcomes["compile"] = ciparity.GateOutcome{Status: "fail", Tail: "FAIL"}
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
	o := declineOrchestrator(t, center, diff, patchID, outcomes)

	if carryOnScopedRung(o, 9, CycleState{ActiveWorktree: worktree, RunID: "run-evidence"}) {
		t.Fatal("a red composed gate must not carry forward")
	}

	if len(events) != 1 {
		t.Fatalf("events = %+v, want one decline event", events)
	}
	f := events[0].Fields
	if f["log_acs"] != "/runs/cycle-9/composed-gate-acs.log" {
		t.Errorf("fields[log_acs] = %q, want the acs gate log path (all fields %v)", f["log_acs"], f)
	}
	for _, key := range []string{"log_compile", "log_test", "red_package"} {
		if v, present := f[key]; present {
			t.Errorf("fields[%s] = %q is present, want it omitted when the gate has no such evidence", key, v)
		}
	}
}

func TestIdentityCarry_AGreenShadowDecisionNamesNoRedPackage(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if len(run.records) != 1 {
		t.Fatalf("stage records = %+v, want exactly one decision", run.records)
	}
	got, present := run.records[0].fields["red_package"]
	if !present || got != "" {
		t.Errorf("red_package = %q (present %v), want an empty field on a green decision", got, present)
	}
}
