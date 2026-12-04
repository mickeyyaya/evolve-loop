package recurrence_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispositionrouter"
	"github.com/mickeyyaya/evolve-loop/go/internal/recurrence"
)

func TestApplyBoundary_UncreatableInboxDirErrors(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	blocker := filepath.Join(root, "inbox-file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o := opts(root, 1062, false)
	o.InboxDir = blocker

	if _, err := recurrence.ApplyBoundary(o); err == nil {
		t.Fatal("ApplyBoundary with file as InboxDir returned nil error")
	}
}

func TestApplyBoundary_AutofileItemsFilesEachItem(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	escDir := filepath.Join(root, "escalations")
	if _, err := dispositionrouter.StageIntent(escDir, dispositionrouter.Intent{
		Cycle:         1062,
		Pattern:       "build|gate-block|class-1",
		ItemID:        "failure-class-1",
		Action:        dispositionrouter.ActionAutofile,
		Route:         dispositionrouter.RouteConsole,
		Recurrence:    2,
		Weight:        0.75,
		PriorityClass: "correctness",
		Items: []dispositionrouter.AutofileItem{
			{ID: "cause-a", Title: "Fix A", Summary: "cause A", Acceptance: []string{"stop class-1"}, Recurrence: 1},
			{ID: "cause-b", Title: "Fix B", Summary: "cause B", Acceptance: []string{"stop class-1"}, Recurrence: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}

	res, err := recurrence.ApplyBoundary(opts(root, 1062, false))
	if err != nil {
		t.Fatalf("ApplyBoundary: %v", err)
	}
	if len(res.Filed) != 1 || res.Filed[0] != "failure-class-1" {
		t.Fatalf("Filed = %v; want [failure-class-1]", res.Filed)
	}
	for _, id := range []string{"cause-a", "cause-b"} {
		if _, err := os.Stat(filepath.Join(root, "inbox", "auto-retro-1062-"+id+".json")); err != nil {
			t.Errorf("missing filed item for %s: %v", id, err)
		}
	}
}

func TestApplyBoundary_AFailedAutofileWriteReturnsTheError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	escDir := filepath.Join(root, "escalations")
	if _, err := dispositionrouter.StageIntent(escDir, dispositionrouter.Intent{
		Cycle:         1062,
		Pattern:       "build|gate-block|class-2",
		ItemID:        "failure-class-2",
		Action:        dispositionrouter.ActionAutofile,
		Route:         dispositionrouter.RouteConsole,
		Recurrence:    2,
		Weight:        0.75,
		PriorityClass: "correctness",
		Items:         []dispositionrouter.AutofileItem{{ID: "cause-x", Title: "Fix X", Summary: "cause X", Acceptance: []string{"stop"}, Recurrence: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "inbox", "auto-retro-1062-cause-x.json", "blocker"), 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := recurrence.ApplyBoundary(opts(root, 1062, false)); err == nil {
		t.Fatal("ApplyBoundary with an unwritable item path returned nil error")
	}
}
