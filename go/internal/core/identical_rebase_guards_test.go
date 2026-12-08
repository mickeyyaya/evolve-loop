package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

const guardSelection = "selection-of-the-pack"

func (h *carryHarness) auditedKey(t *testing.T) TreeKey {
	t.Helper()
	audited := filepath.Join(t.TempDir(), "audited")
	h.fx.git("worktree", "add", "-q", "--detach", audited, h.fx.shipCommit)
	key, err := ReceiptTreeKey(context.Background(), ReviewInput{Worktree: audited, ProjectRoot: h.fx.root, Workspace: t.TempDir()})
	if err != nil || !key.Valid() {
		t.Fatalf("ReceiptTreeKey of the audited checkout: %v %v", key, err)
	}
	if key.String() != h.fx.auditedTree {
		t.Fatalf("the receipt key %q differs from the audited tree %q: a receipt of this key could never be read as tree0", key.String(), h.fx.auditedTree)
	}
	return key
}

func (h *carryHarness) greenGuards(t *testing.T) {
	t.Helper()
	h.receipt = &floorReceipt{Tier: tierPack, Tree: h.auditedKey(t).String(), Outcome: guardGreen, Selection: guardSelection}
	h.digest = func([]string) string { return guardSelection }
}

func TestIdentityCarry_TheSkipNeedsAGreenPackReceiptOfTheAuditedTreeAndSelection(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		receipt  func(key TreeKey) *floorReceipt
		noDigest bool
		want     string
		guards   string
	}{
		{"no receipt", func(TreeKey) *floorReceipt { return nil }, false, "false", "unjudged"},
		{"a stale tree", func(TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: "0000000000000000000000000000000000000000", Outcome: guardGreen, Selection: guardSelection}
		}, false, "false", "unjudged"},
		{"an unjudged receipt", func(k TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: k.String(), Outcome: guardUnjudged, Cause: causeDeadline, Selection: guardSelection}
		}, false, "false", "unjudged"},
		{"a red receipt", func(k TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: k.String(), Outcome: guardRed, Selection: guardSelection}
		}, false, "false", "unjudged"},
		{"an empty key in the receipt", func(TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Outcome: guardGreen, Selection: guardSelection}
		}, false, "false", "unjudged"},
		{"a narrow selection digest", func(k TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: k.String(), Outcome: guardGreen, Selection: "narrow"}
		}, false, "false", "unjudged"},
		{"a pack digest that was never wired", func(k TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: k.String(), Outcome: guardGreen, Selection: guardSelection}
		}, true, "false", "unjudged"},
		{"a green receipt of the audited tree", func(k TreeKey) *floorReceipt {
			return &floorReceipt{Tier: tierPack, Tree: k.String(), Outcome: guardGreen, Selection: guardSelection}
		}, false, "true", "green"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			h := pendedIdenticalLane(t)
			h.receipt = c.receipt(h.auditedKey(t))
			var changed []string
			if !c.noDigest {
				h.digest = func(paths []string) string {
					changed = paths
					return guardSelection
				}
			}

			run := h.routeAtStage(t, config.StageShadow, h.auditRow())

			if len(run.records) != 1 {
				t.Fatalf("records = %+v, want one decision", run.records)
			}
			f := run.records[0].fields
			if f["would_skip"] != c.want || f["guards"] != c.guards {
				t.Errorf("would_skip=%q guards=%q, want %q and %q", f["would_skip"], f["guards"], c.want, c.guards)
			}
			if !c.noDigest && (len(changed) == 0 || strconv.Itoa(len(changed)) != f["change_paths"]) {
				t.Errorf("the digest saw %v, want the %s change paths of the proof", changed, f["change_paths"])
			}
			if run.next != PhaseShip {
				t.Errorf("route = %s: the guard input changes the record and never the route at shadow", run.next)
			}
		})
	}
}

const (
	wave199PinRed   = "github.com/mickeyyaya/evolve-loop/go/internal/committedset.TestPinFileRefs_OnlyTheListedPlacesOutsideCommittedsetNameThePinFile"
	wave199ScopeRed = "github.com/mickeyyaya/evolve-loop/go/internal/cycleoutcome.TestLaneScopeProjection_SingleWireShapeDeclaration"
)

func TestReplay2800_TheRedsOfTheWholeTreeGuardsAreRefusedAndNeverCarriedForward(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	key := h.auditedKey(t)
	g := newGuardFixture(t, enforcePolicy)
	reds := []string{wave199PinRed, wave199ScopeRed}
	red := &countingPack{reds: reds, err: errors.New("exit status 1")}

	lines := g.tier(red, time.Second, steadyKey(key.String())).check(context.Background(), g.in)
	if len(lines) != 1 || !strings.Contains(lines[0], "TestPinFileRefs_") || !strings.Contains(lines[0], "TestLaneScopeProjection_SingleWireShapeDeclaration") {
		t.Fatalf("the Static tier must refuse the two reds of wave 199 by name: %q", lines)
	}
	g.recorded(red, steadyKey(key.String())).check(context.Background(), g.in)
	raw, err := os.ReadFile(filepath.Join(g.workspace, FloorPackReceiptFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.fx.workspace, FloorPackReceiptFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	h.digest = selectionDigestOf

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if len(run.records) != 1 || run.records[0].fields["would_skip"] != "false" || run.records[0].fields["guards"] != "unjudged" {
		t.Fatalf("a red pack receipt of the audited tree must never allow the skip: %+v", run.records)
	}
}

func TestPackSelectionWired_ReflectsWithPackSelectionDigest(t *testing.T) {
	t.Parallel()
	plain := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil))
	if plain.PackSelectionWired() {
		t.Fatal("PackSelectionWired = true on plain orchestrator, want false")
	}
	wired := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithPackSelectionDigest(func([]string) string { return "d" }))
	if !wired.PackSelectionWired() {
		t.Fatal("PackSelectionWired = false after WithPackSelectionDigest, want true")
	}
}
