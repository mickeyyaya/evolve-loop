package stageevidence_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

func entryWithActor(withActor bool) gatecontract.Entry {
	shadow := &gatecontract.Shadow{PolicyKey: "a.stage"}
	if withActor {
		shadow.Enforce = func(context.Context, gatecontract.StageInput, gatecontract.Decision) error { return nil }
	}
	return gatecontract.Entry{Name: "a.stage", Shadow: shadow}
}

func TestStageGateRefusesNotReadyVerdict(t *testing.T) {
	t.Parallel()
	notReady := stageevidence.Result{Key: "a.stage", Ready: false, NotReady: stageevidence.ReasonConflictsUnmeasured}
	err := stageevidence.GateFlip(entryWithActor(true), notReady)
	var typed *stageevidence.NotReadyError
	if !errors.Is(err, stageevidence.ErrNotReady) || !errors.As(err, &typed) || typed.Reason != stageevidence.ReasonConflictsUnmeasured {
		t.Fatalf("err = %v, want ErrNotReady carrying the reason", err)
	}
	broken := stageevidence.Result{Key: "a.stage", Ready: false, Error: "broken-chain"}
	if err := stageevidence.GateFlip(entryWithActor(true), broken); !errors.As(err, &typed) || typed.Code != "broken-chain" {
		t.Fatalf("err = %v, want the broken-chain code", err)
	}
	if err := stageevidence.GateFlip(entryWithActor(true), stageevidence.Result{Ready: true}); err != nil {
		t.Fatalf("a ready verdict with an actor was refused: %v", err)
	}
}

func TestStageGateRefusesEnforceWithoutActor(t *testing.T) {
	t.Parallel()
	ready := stageevidence.Result{Ready: true}
	if err := stageevidence.GateFlip(entryWithActor(false), ready); !errors.Is(err, stageevidence.ErrNoEnforceActor) {
		t.Fatalf("err = %v, want ErrNoEnforceActor", err)
	}
	if err := stageevidence.RequireEnforceActor(entryWithActor(true)); err != nil {
		t.Fatalf("an entry with an actor was refused: %v", err)
	}
	if err := stageevidence.GateFlip(gatecontract.Entry{Name: "bare"}, ready); !errors.Is(err, stageevidence.ErrNoEnforceActor) {
		t.Fatalf("an entry with no shadow contract: err = %v, want ErrNoEnforceActor", err)
	}
}

func TestCheckResultErrIsTypedOnlyForAnActiveCheckWithUnrecordedKeys(t *testing.T) {
	t.Parallel()
	findings := []stageevidence.Finding{{Key: "b.stage"}, {Key: "a.stage"}}
	err := stageevidence.CheckResult{Mode: stageevidence.ModeActive, Findings: findings}.Err()
	var typed *stageevidence.UnrecordedError
	if !errors.Is(err, stageevidence.ErrEnforceWithoutFlipRecord) || !errors.As(err, &typed) || !slices.Equal(typed.Keys, []string{"b.stage", "a.stage"}) {
		t.Fatalf("active with findings: err = %v", err)
	}
	if err := (stageevidence.CheckResult{Mode: stageevidence.ModeInactive, Findings: findings}).Err(); err != nil {
		t.Errorf("inactive with findings: err = %v, want nil (report only)", err)
	}
	if err := (stageevidence.CheckResult{Mode: stageevidence.ModeActive}).Err(); err != nil {
		t.Errorf("active without findings: err = %v, want nil", err)
	}
	if err := (stageevidence.CheckResult{Mode: stageevidence.ModeRefuse}).Err(); !errors.Is(err, stageevidence.ErrGenesisRequired) {
		t.Errorf("refuse: err = %v, want ErrGenesisRequired", err)
	}
}

func TestStateOfSeparatesEachFlipState(t *testing.T) {
	t.Parallel()
	verified := stageevidence.Flip{V: 1, Key: "v.stage", Value: "enforce", Origin: stageevidence.OriginVerified}
	set := stageevidence.FlipSet{
		Flips:   []stageevidence.Flip{verified, grandfather("g.stage"), {V: 1, Key: "p.stage", Value: "enforce", Origin: stageevidence.OriginVerified}},
		Genesis: genesisOf("g.stage"),
	}
	cases := []struct {
		key, effective string
		want           stageevidence.FlipState
	}{
		{"v.stage", "enforce", stageevidence.StateVerified},
		{"g.stage", "enforce", stageevidence.StateGrandfathered},
		{"u.stage", "enforce", stageevidence.StateUnrecorded},
		{"p.stage", "shadow", stageevidence.StateFlipPending},
		{"s.stage", "shadow", stageevidence.StateNotEnforced},
		{"o.stage", "off", stageevidence.StateNotEnforced},
	}
	for _, c := range cases {
		if got := stageevidence.StateOf(c.key, c.effective, set); got != c.want {
			t.Errorf("%s at %s: state %q, want %q", c.key, c.effective, got, c.want)
		}
	}
	if !stageevidence.HasVerifiedFlip("v.stage", set) || stageevidence.HasVerifiedFlip("g.stage", set) {
		t.Error("HasVerifiedFlip must be true for a verified record and false for a grandfather record")
	}
}

func TestTypedGateErrorsDescribeThemselves(t *testing.T) {
	t.Parallel()
	notReady := &stageevidence.NotReadyError{Key: "a.stage", Reason: stageevidence.ReasonConflictsUnmeasured}
	unrecorded := &stageevidence.UnrecordedError{Keys: []string{"a.stage"}}
	if fmt.Sprint(notReady) == "" || fmt.Sprint(unrecorded) == "" || !errors.Is(notReady, stageevidence.ErrNotReady) || !errors.Is(unrecorded, stageevidence.ErrEnforceWithoutFlipRecord) {
		t.Fatal("typed errors must describe themselves and unwrap to their sentinels")
	}
}

func TestHasVerifiedFlipReadsTheLatestRecordOfTheKey(t *testing.T) {
	t.Parallel()
	verified := stageevidence.Flip{V: 1, Key: "v.stage", Value: "enforce", Origin: stageevidence.OriginVerified}
	rollback := stageevidence.Flip{V: 1, Key: "v.stage", Value: "shadow", Origin: "rollback"}
	regrant := grandfather("v.stage")
	otherKey := stageevidence.Flip{V: 1, Key: "w.stage", Value: "enforce", Origin: stageevidence.OriginVerified}
	cases := map[string]struct {
		flips []stageevidence.Flip
		want  bool
	}{
		"verified alone":                        {[]stageevidence.Flip{verified}, true},
		"verified then a rollback":              {[]stageevidence.Flip{verified, rollback}, false},
		"verified then a grandfather record":    {[]stageevidence.Flip{verified, regrant}, false},
		"rollback then a new verified":          {[]stageevidence.Flip{verified, rollback, verified}, true},
		"verified then a record of another key": {[]stageevidence.Flip{verified, otherKey}, true},
		"no record":                             {nil, false},
	}
	for name, c := range cases {
		set := stageevidence.FlipSet{Flips: c.flips}
		if got := stageevidence.HasVerifiedFlip("v.stage", set); got != c.want {
			t.Errorf("%s: HasVerifiedFlip = %v, want %v", name, got, c.want)
		}
	}
	set := stageevidence.FlipSet{Flips: []stageevidence.Flip{verified, rollback}}
	if got := stageevidence.StateOf("v.stage", "enforce", set); got == stageevidence.StateVerified {
		t.Errorf("StateOf after a later rollback = %q, want not verified", got)
	}
}

func TestErrorCodeConstantsNameEachTypedFault(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		err  error
		code string
	}{
		"broken chain":  {stageevidence.ErrBrokenChain, stageevidence.ErrorCodeBrokenChain},
		"empty chain":   {stageevidence.ErrEmptyChain, stageevidence.ErrorCodeEmptyChain},
		"ledger broken": {stageevidence.ErrLedgerBroken, stageevidence.ErrorCodeLedgerBroken},
		"corrupt store": {stageevidence.ErrCorruptStore, stageevidence.ErrorCodeCorruptStore},
		"untyped":       {errors.New("x"), stageevidence.ErrorCodeUntyped},
	}
	for name, c := range cases {
		if got := stageevidence.ErrorCode(c.err); got != c.code {
			t.Errorf("%s: ErrorCode = %q, want %q", name, got, c.code)
		}
	}
}
