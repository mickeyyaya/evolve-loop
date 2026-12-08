package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
)

func TestRepoContractFastPackSeam_DefaultsToShipsFastPack(t *testing.T) {
	t.Parallel()
	want := reflect.ValueOf(ship.RunRepoContractFastPack).Pointer()
	if got := reflect.ValueOf(repoContractFastPack).Pointer(); got != want {
		t.Fatal("the Static tier must run ship's own fast pack, so the fast selection has one home")
	}
}

func TestPackSelectionDigestSeam_DefaultsToShipsDigest(t *testing.T) {
	t.Parallel()
	want := reflect.ValueOf(ship.PackSelectionDigest).Pointer()
	if got := reflect.ValueOf(packSelectionDigest).Pointer(); got != want {
		t.Fatal("the receipt writer and the T2a reader must share ship's digest, so the selection has one home")
	}
}

func TestCompositionOptions_WireThePackSelectionDigestForTheT2aGuardInput(t *testing.T) {
	t.Parallel()
	o := core.NewOrchestrator(nil, nil, nil, compositionOptions()...)
	if !o.PackSelectionWired() {
		t.Fatal("the production orchestrator must carry the pack selection digest: without it T2a reads no guard and never skips")
	}
}

func TestProductionStaticFloorChecks_RunsTheFastGuardTierAtTheEnd(t *testing.T) {
	repo := gittest.Fixture(t)
	repo.Write("go/go.mod", "module github.com/mickeyyaya/evolve-loop/go\n\ngo 1.23\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(`{"gates": {"floor_guard_tier": {"stage": "enforce"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	const red = "github.com/mickeyyaya/evolve-loop/go/internal/committedset.TestPinFileRefs_OnlyTheListedPlacesOutsideCommittedsetNameThePinFile"
	prev := repoContractFastPack
	t.Cleanup(func() { repoContractFastPack = prev })
	calls := 0
	repoContractFastPack = func(context.Context, string, string, []string) ([]string, string, error) {
		calls++
		return []string{red}, "", errors.New("exit status 1")
	}
	in := core.ReviewInput{Phase: string(core.PhaseBuild), Worktree: repo.Dir, ProjectRoot: root, Workspace: t.TempDir()}

	got := productionStaticFloorChecks(context.Background(), in)

	if calls != 1 {
		t.Fatalf("the Static tier ran the fast pack %d times, want once", calls)
	}
	if !strings.Contains(strings.Join(got, "\n"), "TestPinFileRefs_") {
		t.Fatalf("the Static tier must name the red of the fast pack; got %v", got)
	}
}
