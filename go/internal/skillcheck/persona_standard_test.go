package skillcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func replaceAgentsWithFile(t *testing.T, root string) {
	t.Helper()
	agents := filepath.Join(root, "agents")
	if err := os.RemoveAll(agents); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agents, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReportPersonaStandard_MissingAgentsDirIsSkipped(t *testing.T) {
	var stderr strings.Builder
	if err := reportPersonaStandard(t.TempDir(), &stderr); err != nil {
		t.Fatalf("missing agents/ returned %v, want nil", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestReportPersonaStandard_UnreadableAgentsIsAnError(t *testing.T) {
	root := t.TempDir()
	replaceAgentsWithFile(t, root)
	var stderr strings.Builder
	if err := reportPersonaStandard(root, &stderr); err == nil {
		t.Fatal("agents/ as a file returned no error")
	}
}

func TestRun_PersonaLintFailureExitsOne(t *testing.T) {
	tmp := prepareSkillsTree(t)
	replaceAgentsWithFile(t, tmp)
	var stdout, stderr strings.Builder
	if code := Run(tmp, false, &stdout, &stderr); code != 1 {
		t.Fatalf("Run exit %d, want 1; stderr=%q", code, stderr.String())
	}
}
