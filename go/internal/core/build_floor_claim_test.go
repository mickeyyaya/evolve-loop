package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func coverPassFloor(moduleDir string) BuildHandoffFloor {
	return BuildHandoffFloor{{Name: "cover", Run: func(context.Context, ReviewInput) []string { return nil }, Tests: func(ctx context.Context, in ReviewInput) []string {
		profile, _, status, _ := scopedCoverProfile(ctx, in, moduleDir, []string{"./internal/x"}, nil)
		_ = os.RemoveAll(filepath.Dir(profile))
		if status != coverStatusOK {
			return []string{"cover pass failed"}
		}
		return nil
	}}}
}

func claimFixture(t *testing.T) (moduleDir string, hold func(code signalcenter.Code, events []signalcenter.Event) signalcenter.Event) {
	t.Helper()
	laneWithFakeGo(t)
	moduleDir = filepath.Join(t.TempDir(), "go")
	if err := os.MkdirAll(moduleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return moduleDir, func(code signalcenter.Code, events []signalcenter.Event) signalcenter.Event {
		t.Helper()
		for _, e := range events {
			if e.Code == code {
				return e
			}
		}
		t.Fatalf("no %s event in %d events", code, len(events))
		return signalcenter.Event{}
	}
}

func TestBuilderSelfCheck_TheBeforeCloseFloorEmitsWaitAndHeldWithCallerBeforeCloseTheTreeAndTheHolderShare(t *testing.T) {
	t.Setenv(ipcenv.FleetWidthKey, "10")
	t.Setenv(ipcenv.FleetLiveWidthKey, "")
	moduleDir, find := claimFixture(t)
	check, events := newSelfCheck(t, config.StageEnforce, &countingFloor{})
	check.floor = coverPassFloor(moduleDir)
	wantTree, err := worktreeTreeDigest(context.Background(), check.in.Worktree)
	if err != nil || wantTree == "" {
		t.Fatalf("tree digest = %q, %v", wantTree, err)
	}

	message, _ := check.beforeClose(context.Background())

	if message != "" {
		t.Errorf("message = %q, want none: a lock claim must not change the findings", message)
	}
	share := strconv.Itoa(lanebudget.HolderProcs(runtime.NumCPU(), 10))
	for _, code := range []signalcenter.Code{signalcenter.CodeHostVerifyLockWait, signalcenter.CodeHostVerifyLockHeld} {
		e := find(code, *events)
		if e.Fields["caller"] != "before-close" || e.Fields["tree"] != wantTree || e.Fields["tokens"] != share || e.Fields["source"] != "build-floor" {
			t.Errorf("%s fields = %v, want caller before-close, tree %s, tokens %s (the holder share at width 10), source build-floor", code, e.Fields, wantTree, share)
		}
	}
	if held := find(signalcenter.CodeHostVerifyLockHeld, *events); held.Fields["cpu_ms"] == "" {
		t.Errorf("held fields = %v, want cpu_ms", held.Fields)
	}
}

func TestBuildHandoffFloor_AGateClaimOfTheFloorIsTheGateClassWithNoTreeAndTheHolderShare(t *testing.T) {
	t.Setenv(ipcenv.FleetWidthKey, "10")
	t.Setenv(ipcenv.FleetLiveWidthKey, "")
	moduleDir, find := claimFixture(t)
	center := signalcenter.New()
	in := ReviewInput{Cycle: 4, Workspace: t.TempDir(), Signals: center}

	failures := coverPassFloor(moduleDir).Failures(context.Background(), in)

	if len(failures) != 0 {
		t.Fatalf("failures = %v, want none", failures)
	}
	share := strconv.Itoa(lanebudget.HolderProcs(runtime.NumCPU(), 10))
	for _, code := range []signalcenter.Code{signalcenter.CodeHostVerifyLockWait, signalcenter.CodeHostVerifyLockHeld} {
		e := find(code, center.Recent())
		_, hasTree := e.Fields["tree"]
		if e.Fields["caller"] != "gate" || hasTree || e.Fields["tokens"] != share {
			t.Errorf("%s fields = %v, want caller gate, no tree and tokens %s", code, e.Fields, share)
		}
	}
}

func TestLockClaimContext_AWorktreeThatCannotBeDigestedGivesAnEmptyTreeAndKeepsTheClass(t *testing.T) {
	t.Parallel()
	center := signalcenter.New()
	for _, worktree := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		ctx := LockClaimContext(context.Background(), ReviewInput{Worktree: worktree}, signalcenter.LockCallerSeat, center)
		release, err := verifylock.Observer{Source: "build-floor"}.Acquire(ctx, t.TempDir(), nil)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	if got := len(center.Recent()); got != 4 {
		t.Fatalf("events = %d, want a wait and a held for each of the two claims", got)
	}
	for _, e := range center.Recent() {
		if _, hasTree := e.Fields["tree"]; hasTree || e.Fields["caller"] != "seat" {
			t.Errorf("%s fields = %v, want caller seat and no tree", e.Code, e.Fields)
		}
	}
}
