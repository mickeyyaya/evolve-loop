package explanationdocs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func (f fixture) reboundThenConsumed(t *testing.T) {
	t.Helper()
	newBase := f.commitPeer(t, map[string]string{"peer.txt": "a peer lane's change\n"})
	if !f.rebind(t, newBase) {
		t.Fatal("the fixture rebase did not rebind")
	}
	f.consume(t)
}

func (f fixture) refreshRebound(t *testing.T) bool {
	t.Helper()
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")
	requiresBuild, err := RefreshResult(context.Background(), binding)
	if err != nil {
		t.Fatalf("RefreshResult: %v", err)
	}
	return requiresBuild
}

func TestRefreshResult_ShipsConsumptionAfterARebindDoesNotRequireBuild(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)

	if f.refreshRebound(t) {
		t.Fatal("a refresh over ship's whole consumption pair, landed after the rebind, sent the lane back to Build")
	}
}

func TestRefreshResult_ConsumptionBeforeARebindStillMatchesTheSeal(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.consume(t)
	newBase := f.commitPeer(t, map[string]string{"peer.txt": "a peer lane's change\n"})
	if !f.rebind(t, newBase) {
		t.Fatal("the fixture rebase did not rebind")
	}

	if f.refreshRebound(t) {
		t.Fatal("a refresh over a rebound seal that already holds ship's consumption required Build")
	}
}

func TestRefreshResult_ConsumptionDoesNotHideARealBuildChange(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	f.write(t, "config/app.yaml", "enabled: false\n")

	if !f.refreshRebound(t) {
		t.Fatal("a real Build change beside ship's consumption was not reported")
	}
}

func TestRefreshResult_ShipConsumptionSpoilsStillRequireBuild(t *testing.T) {
	cases := map[string]func(t *testing.T, f fixture){
		"a stray consumed copy": func(t *testing.T, f fixture) {
			f.write(t, ".evolve/inbox/consumed/stray.json", "{\"id\":\"stray\"}\n")
		},
		"an edited consumed copy": func(t *testing.T, f fixture) {
			f.write(t, consumedInboxItem, "{\"id\":\"item\",\"priority_class\":\"security\"}\n")
		},
		"a partial pair": func(t *testing.T, f fixture) {
			if err := os.Remove(filepath.Join(f.worktree, filepath.FromSlash(consumedInboxItem))); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t).sealRequiredWithAnInboxItem(t)
			f.reboundThenConsumed(t)
			spoil(t, f)

			if !f.refreshRebound(t) {
				t.Fatal("an inbox change that is not ship's whole pair was taken as consumption")
			}
		})
	}
}

func TestRefreshResult_AnUnreadableConsumedCopyIsAnError(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	consumed := filepath.Join(f.worktree, filepath.FromSlash(consumedInboxItem))
	if err := os.Remove(consumed); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.worktree, "config", "app.yaml"), consumed); err != nil {
		t.Fatal(err)
	}
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")

	requiresBuild, err := RefreshResult(context.Background(), binding)

	if requiresBuild || err == nil {
		t.Fatalf("RefreshResult = (%v, %v), want an error for a consumed copy that is not a regular file", requiresBuild, err)
	}
}

func TestDiffSHA256WithoutShipConsumption_FailsLoudlyOnEachUnreadableInput(t *testing.T) {
	t.Run("a worktree git cannot read", func(t *testing.T) {
		if _, err := diffSHA256WithoutShipConsumption(context.Background(), t.TempDir(), "HEAD"); err == nil {
			t.Fatal("hashed the diff of a directory that is no repository")
		}
	})
	t.Run("a changed path that cannot be hashed", func(t *testing.T) {
		f := newFixture(t)
		if err := os.RemoveAll(filepath.Join(f.worktree, "config")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(f.worktree, ".git", "HEAD"), filepath.Join(f.worktree, "config")); err != nil {
			t.Fatal(err)
		}
		if _, err := diffSHA256WithoutShipConsumption(context.Background(), f.worktree, f.base); err == nil {
			t.Fatal("hashed a path below a symlinked parent")
		}
	})
}
