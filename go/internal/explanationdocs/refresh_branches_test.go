package explanationdocs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (f fixture) sealedRequired(t *testing.T) {
	t.Helper()
	f.activate(t)
	f.prepareRequired(t)
	if failures := f.check(t); len(failures) != 0 {
		t.Fatal(failures)
	}
	if err := SealResult(context.Background(), f.binding()); err != nil {
		t.Fatal(err)
	}
}

func TestRefreshResult_ChangedMaterialContentRequiresBuild(t *testing.T) {
	f := newFixture(t)
	f.sealedRequired(t)
	f.write(t, "config/app.yaml", "enabled: maybe\n")

	requiresBuild, err := RefreshResult(context.Background(), f.binding())

	if err != nil || !requiresBuild {
		t.Fatalf("RefreshResult = (%v, %v), want (true, nil)", requiresBuild, err)
	}
}

func TestRefreshResult_ChangedDocumentRequiresBuild(t *testing.T) {
	f := newFixture(t)
	f.sealedRequired(t)
	doc := strings.Replace(f.validDocument(), "Enable the application", "Switch on the application", 1)
	f.write(t, cycleDocumentPath(f.cycle, f.runID), doc)

	requiresBuild, err := RefreshResult(context.Background(), f.binding())

	if err != nil || !requiresBuild {
		t.Fatalf("RefreshResult = (%v, %v), want (true, nil)", requiresBuild, err)
	}
}

func TestRefreshResult_AWorktreeGitCannotReadIsAnError(t *testing.T) {
	f := newFixture(t)
	f.sealedRequired(t)
	if err := os.RemoveAll(filepath.Join(f.worktree, ".git")); err != nil {
		t.Fatal(err)
	}

	requiresBuild, err := RefreshResult(context.Background(), f.binding())

	if requiresBuild || err == nil {
		t.Fatalf("RefreshResult = (%v, %v), want an error", requiresBuild, err)
	}
}

func TestRefreshResult_AMaterialPathOverTheDigestLimitIsAnError(t *testing.T) {
	f := newFixture(t)
	f.sealedRequired(t)
	f.write(t, "config/app.yaml", strings.Repeat("x", int(maxDiffDigestBytes)+1))

	requiresBuild, err := RefreshResult(context.Background(), f.binding())

	if requiresBuild || err == nil {
		t.Fatalf("RefreshResult = (%v, %v), want an error", requiresBuild, err)
	}
}

func TestRefreshResult_AnUnhashableReboundTreeIsAnError(t *testing.T) {
	f := newFixture(t).sealRequiredWithAnInboxItem(t)
	f.reboundThenConsumed(t)
	if err := os.RemoveAll(filepath.Join(f.worktree, "config")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.worktree, ".git", "HEAD"), filepath.Join(f.worktree, "config")); err != nil {
		t.Fatal(err)
	}
	binding := f.binding()
	binding.BaseSHA = f.git(t, "rev-parse", "HEAD")

	requiresBuild, err := RefreshResult(context.Background(), binding)

	if requiresBuild || err == nil {
		t.Fatalf("RefreshResult = (%v, %v), want an error", requiresBuild, err)
	}
}
