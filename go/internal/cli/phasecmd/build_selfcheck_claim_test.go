package phasecmd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func lockHoldingFloor(root string) BuildHandoffFloorFor {
	return func(string) core.BuildHandoffFloor {
		return core.BuildHandoffFloor{{Name: "lock", Run: func(ctx context.Context, in core.ReviewInput) []string {
			release, err := verifylock.Observer{Source: "build-floor", Cycle: in.Cycle, RunID: in.RunID}.Acquire(ctx, root, nil)
			if err != nil {
				return []string{err.Error()}
			}
			release()
			return nil
		}}}
	}
}

func streamEvents(t *testing.T, ws string) []signalcenter.Event {
	t.Helper()
	chunk, err := signalcenter.ReadStream(filepath.Join(ws, signalcenter.StreamFileName), 0)
	if err != nil {
		t.Fatalf("a seat claim must leave the stream of its workspace: %v", err)
	}
	return chunk.Events
}

func TestBuildSelfCheck_ASeatClaimOfTheLockEmitsWaitAndHeldWithCallerSeatAndTheTreeToTheWorkspaceStream(t *testing.T) {
	repo := gittest.Fixture(t)
	repo.Write("x.go", "package x\n")
	repo.Git("add", "x.go")
	root, ws := floorWorkspace(t)
	body, err := json.Marshal(core.CycleState{CycleID: 1788, RunID: "run-9", Phase: "build", WorkspacePath: ws, ActiveWorktree: repo.Dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, core.RunStateFile), body, 0o644); err != nil {
		t.Fatal(err)
	}
	var errb bytes.Buffer

	got, err := BuildSelfCheck{Floor: lockHoldingFloor(root), Probe: core.BuildHandoffProbe{Workspace: ws, EvolveDir: filepath.Join(root, ".evolve"), ProjectRoot: root}}.Verify(&errb)

	if err != nil {
		t.Fatalf("verify = %+v, %v (stderr %s)", got.Result, err, errb.String())
	}
	for _, v := range got.Violations {
		if v.Code == codeBuildHandoffFloor {
			t.Errorf("floor violation %+v: a lock claim that succeeds must not fail the floor", v)
		}
	}
	var receipt struct {
		Tree string `json:"tree"`
	}
	raw, rerr := os.ReadFile(filepath.Join(ws, core.SelfCheckReceiptFile))
	if rerr != nil || json.Unmarshal(raw, &receipt) != nil || receipt.Tree == "" {
		t.Fatalf("receipt = %s (%v), want a tree", raw, rerr)
	}
	byCode := map[signalcenter.Code]signalcenter.Event{}
	for _, e := range streamEvents(t, ws) {
		byCode[e.Code] = e
	}
	for _, code := range []signalcenter.Code{signalcenter.CodeHostVerifyLockWait, signalcenter.CodeHostVerifyLockHeld} {
		e, ok := byCode[code]
		if !ok || e.Fields["caller"] != "seat" || e.Fields["tree"] != receipt.Tree || e.Cycle != 1788 || e.PID == 0 {
			t.Errorf("%s = %+v (found %t), want caller seat, the tree of the receipt, cycle 1788 and a pid", code, e, ok)
		}
	}
}

func TestSeatSignals_AnUnboundRunHasNoWorkspaceAndSoNoStream(t *testing.T) {
	t.Parallel()
	if seatSignals("") != nil {
		t.Error("a run with no workspace must have no signal center")
	}
	ws := t.TempDir()
	if seatSignals(ws) == nil {
		t.Error("a run with a workspace must stream to it")
	}
}
