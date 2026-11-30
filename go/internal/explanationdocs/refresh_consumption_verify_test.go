package explanationdocs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/phaseio"
)

func (f fixture) verifyRebound(t *testing.T) error {
	t.Helper()
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")
	_, _, err := Verify(context.Background(), binding)
	return err
}

func TestVerify_AReboundSealAcceptsShipsConsumptionLandedAfterTheRebind(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)

	if err := f.verifyRebound(t); err != nil {
		t.Fatalf("Verify refused ship's whole consumption pair after the rebind: %v", err)
	}
}

func TestVerify_AReboundSealStillRefusesARealChangeBesideConsumption(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	f.write(t, "config/app.yaml", "enabled: false\n")

	if err := f.verifyRebound(t); err == nil {
		t.Fatal("Verify accepted a real Build change beside ship's consumption")
	}
}

func TestVerify_AnUnreadableConsumedCopyOnAReboundSealIsAnError(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	consumed := filepath.Join(f.worktree, filepath.FromSlash(consumedInboxItem))
	if err := os.WriteFile(consumed, make([]byte, maxArtifactBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}

	err := f.verifyRebound(t)

	if !errors.Is(err, errArtifactTooLarge) {
		t.Fatalf("Verify = %v, want the oversize consumed copy as the cause", err)
	}
}

func TestSealedDiffHolds_RefusesAnEmptySealAndAnUnreboundMismatch(t *testing.T) {
	ctx := context.Background()
	if ok, err := sealedDiffHolds(ctx, boundTree{root: t.TempDir(), base: "HEAD"}, &phaseio.ExplanationView{}); ok || err != nil {
		t.Fatalf("an empty seal gave (%v, %v)", ok, err)
	}
	f := newFixture(t)
	tree := boundTree{root: f.worktree, base: f.base}
	if ok, err := sealedDiffHolds(ctx, tree, &phaseio.ExplanationView{DiffSHA256: "a"}); ok || err != nil {
		t.Fatalf("a mismatch on a seal that was never rebound gave (%v, %v)", ok, err)
	}
	if ok, err := sealedDiffHolds(ctx, boundTree{root: t.TempDir(), base: "HEAD"}, &phaseio.ExplanationView{DiffSHA256: "a"}); ok || err == nil {
		t.Fatalf("a tree git cannot read gave (%v, %v), want an error", ok, err)
	}
}

func TestSealedDiffHolds_AnUnreboundSealNeverMatchesOnTheLaneDigest(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	tree := boundTree{root: f.worktree, base: f.base}
	lane, err := diffSHA256WithoutShipConsumption(ctx, tree.root, tree.base)
	if err != nil {
		t.Fatal(err)
	}
	full, err := diffSHA256(ctx, tree.root, tree.base)
	if err != nil {
		t.Fatal(err)
	}
	if lane == full {
		t.Fatal("the fixture must land ship's consumption, so that the lane digest differs from the full digest")
	}

	ok, err := sealedDiffHolds(ctx, tree, &phaseio.ExplanationView{DiffSHA256: lane})

	if ok || err != nil {
		t.Fatalf("an unrebound seal on the lane digest gave (%v, %v), want (false, nil): only a rebound seal may leave out ship's consumption", ok, err)
	}
}

func TestSealResult_AnUnreadableConsumedCopyOnAReboundSealIsAnError(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	consumed := filepath.Join(f.worktree, filepath.FromSlash(consumedInboxItem))
	if err := os.WriteFile(consumed, make([]byte, maxArtifactBytes+1), 0o644); err != nil {
		t.Fatal(err)
	}
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")

	err := SealResult(context.Background(), binding)

	if !errors.Is(err, errArtifactTooLarge) {
		t.Fatalf("SealResult = %v, want the oversize consumed copy as the cause", err)
	}
}

func TestSealResult_AReboundSealAfterShipsConsumptionIsANoOp(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")
	before := f.hostState(t)

	if err := SealResult(context.Background(), binding); err != nil {
		t.Fatalf("SealResult refused a rebound seal that Verify and Refresh accept: %v", err)
	}
	if f.hostState(t) != before {
		t.Error("SealResult rewrote a rebound seal that still holds")
	}
}

func TestVerify_AReboundSealStillRefusesAStrayConsumedCopy(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	f.write(t, ".evolve/inbox/consumed/stray.json", "{\"id\":\"stray\"}\n")

	if err := f.verifyRebound(t); err == nil {
		t.Fatal("Verify accepted a stray consumed copy")
	}
}
