package core

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/docrefs"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

func docrefsFloorRepo(t *testing.T) (*gittest.Repo, string, string) {
	t.Helper()
	repo, base := sizeFloorRepo(t, "go", 0)
	return repo, base, filepath.Join(repo.Dir, "go", filepath.FromSlash(docrefs.BaselineRelPath))
}

func TestDocrefsFloorFailures_RefusesABaselineRowThatTheBaseDidNotHold(t *testing.T) {
	t.Parallel()
	repo, base, path := docrefsFloorRepo(t)
	writeFile(t, path, `{"docs/architecture/a.md":["go/old.go:1","go/ghost.go:9"]}`+"\n")
	in := ReviewInput{Phase: string(PhaseBuild), Worktree: repo.Dir, WorktreeBaseSHA: base}

	failures := docrefsFloorFailures(context.Background(), in)

	if len(failures) != 1 || !strings.Contains(failures[0], "docs/architecture/a.md: baseline row go/ghost.go:9") || !strings.Contains(failures[0], "do not edit "+docrefs.BaselineRelPath) {
		t.Fatalf("the floor must refuse the grown row and name the rule: %v", failures)
	}
	writeFile(t, path, `{}`+"\n")
	if failures := docrefsFloorFailures(context.Background(), in); failures != nil {
		t.Errorf("a shrink is never a failure: %v", failures)
	}
}

func TestDocrefsFloorFailures_IsSilentWithoutAWorktreeAndFailsOpenOnAnUnreadableBase(t *testing.T) {
	t.Parallel()
	if failures := docrefsFloorFailures(context.Background(), ReviewInput{}); failures != nil {
		t.Errorf("no worktree: %v", failures)
	}
	repo, _ := sizeFloorRepo(t, ".", 0)
	var stderr bytes.Buffer
	in := ReviewInput{Worktree: repo.Dir, WorktreeBaseSHA: strings.Repeat("0", 40), Stderr: &stderr}
	if failures := docrefsFloorFailures(context.Background(), in); failures != nil || !strings.Contains(stderr.String(), "[build-floor] WARN doc citation floor") {
		t.Errorf("an unreadable base fails open with a WARN: failures=%v stderr=%q", failures, stderr.String())
	}
}

func TestDocrefsFloorFailures_FailsOpenWhenTheModuleIsOutsideTheWorktree(t *testing.T) {
	t.Parallel()
	repo, base, _ := docrefsFloorRepo(t)
	var stderr bytes.Buffer
	in := ReviewInput{Worktree: repo.Dir + "/go/..", WorktreeBaseSHA: base, Stderr: &stderr}
	if failures := docrefsFloorFailures(context.Background(), in); failures != nil {
		t.Errorf("an odd worktree path must not fail the floor: %v", failures)
	}
}

func TestStaticBuildFloorChecks_RunsTheDocCitationFloor(t *testing.T) {
	t.Parallel()
	repo, base, path := docrefsFloorRepo(t)
	writeFile(t, path, `{"docs/architecture/a.md":["go/old.go:1","go/ghost.go:9"]}`+"\n")

	failures := StaticBuildFloorChecks(context.Background(), ReviewInput{Phase: string(PhaseBuild), Worktree: repo.Dir, WorktreeBaseSHA: base})

	if !strings.Contains(strings.Join(failures, "\n"), "baseline row go/ghost.go:9") {
		t.Fatalf("the production build floor does not run the doc citation floor: %v", failures)
	}
}
