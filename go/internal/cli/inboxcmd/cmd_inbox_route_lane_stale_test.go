package inboxcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCmd_InboxRouteLane_RefusesAStaleFixAndNamesTheMissingPath(t *testing.T) {
	d := pipelineRepairInbox(t, "task-1", `{"id":"task-1","kind":"bug","files":["docs/plans/p.md"],"fix":"rewrite go/internal/gaterun/"}`)
	if err := os.MkdirAll(filepath.Join(d, "go", "internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EVOLVE_PROJECT_ROOT", d)
	var stdout, stderr bytes.Buffer

	rc := runInboxCmd([]string{"route-lane", "task-1", "operator"}, nil, &stdout, &stderr)

	if rc != 1 || !strings.Contains(stderr.String(), "go/internal/gaterun/") || !strings.Contains(stderr.String(), "absent at HEAD") {
		t.Errorf("rc = %d stderr = %q; want 1 naming the missing path", rc, stderr.String())
	}
}

func TestCmd_InboxRouteLane_RefusesAProtectedPathNamedOnlyInTheFixText(t *testing.T) {
	d := pipelineRepairInbox(t, "task-1", `{"id":"task-1","kind":"bug","files":["docs/plans/p.md"],"fix":"change go/internal/guards/phase.go"}`)
	t.Setenv("EVOLVE_PROJECT_ROOT", d)
	var stdout, stderr bytes.Buffer

	rc := runInboxCmd([]string{"route-lane", "task-1", "operator"}, nil, &stdout, &stderr)

	if rc != 1 || !strings.Contains(stderr.String(), "go/internal/guards/phase.go") || !strings.Contains(stderr.String(), "protected path") {
		t.Errorf("rc = %d stderr = %q; want 1 naming the path and the rule", rc, stderr.String())
	}
}

func TestCmd_InboxRouteLane_AdmitsAFixWhosePathsExist(t *testing.T) {
	d := pipelineRepairInbox(t, "task-1", `{"id":"task-1","kind":"bug","files":["docs/plans/p.md"],"fix":"rewrite go/internal/gaterun/"}`)
	if err := os.MkdirAll(filepath.Join(d, "go", "internal", "gaterun"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EVOLVE_PROJECT_ROOT", d)
	var stdout, stderr bytes.Buffer

	if rc := runInboxCmd([]string{"route-lane", "task-1", "operator"}, nil, &stdout, &stderr); rc != 0 {
		t.Errorf("rc = %d stderr = %q; want 0", rc, stderr.String())
	}
}
