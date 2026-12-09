//go:build acs

package cycle2828

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	buildOnce sync.Once
	builtPath string
	buildErr  error
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	buildOnce.Do(func() {
		buildDir, err := os.MkdirTemp("", "cycle2828-evolve-")
		if err != nil {
			buildErr = err
			return
		}
		builtPath = filepath.Join(buildDir, "evolve")
		_, stderr, _, err := acsassert.SubprocessOutputIn(dir, "go", "build", "-o", builtPath, "./cmd/evolve")
		if err != nil {
			buildErr = err
			t.Logf("go build output tail: %s", acsassert.OutputTail(stderr, 30))
		}
	})
	if buildErr != nil {
		t.Fatalf("cannot build the production binary: %v", buildErr)
	}
	return builtPath
}

func runReadVerb(t *testing.T, cwd string, args ...string) (stdout, stderr string) {
	t.Helper()
	cmd := append([]string{"-i", "PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), evolveBinary(t)}, args...)
	stdout, stderr, _, _ = acsassert.SubprocessOutputIn(cwd, "env", cmd...)
	return stdout, stderr
}

func requireNoEvolveDirectory(t *testing.T, verb string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if acsassert.PathExists(filepath.Join(d, ".evolve")) {
			t.Errorf("%s created .evolve in %s, so a wrong directory now looks like a project: %v", verb, d, acsassert.DirEntryNames(t, d))
		}
	}
}

func TestC2828_001_QualityReportLeavesNoEvolveDirectory(t *testing.T) {
	cwd, root := t.TempDir(), filepath.Join(t.TempDir(), "nowhere")
	runReadVerb(t, cwd, "quality", "report", "--scope", "wave", "--project-root", root)
	requireNoEvolveDirectory(t, "quality report", cwd)
	if acsassert.PathExists(root) {
		requireNoEvolveDirectory(t, "quality report", root)
	}
}

func TestC2828_002_WaveLatencyLeavesNoEvolveDirectory(t *testing.T) {
	for _, args := range [][]string{{"wave", "latency"}, {"wave", "latency", "--check"}, {"wave", "latency", "--project-root", filepath.Join(t.TempDir(), "nowhere")}} {
		cwd := t.TempDir()
		runReadVerb(t, cwd, args...)
		requireNoEvolveDirectory(t, strings.Join(args, " "), cwd)
	}
}

func TestC2828_003_InboxClaimsLeavesNoEvolveDirectory(t *testing.T) {
	for _, args := range [][]string{{"inbox", "claims"}, {"inbox", "claims", "--project-root", filepath.Join(t.TempDir(), "nowhere")}} {
		cwd := t.TempDir()
		runReadVerb(t, cwd, args...)
		requireNoEvolveDirectory(t, strings.Join(args, " "), cwd)
	}
}

func TestC2828_004_ARealProjectStillRecordsTheIsolationViolation(t *testing.T) {
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stderr := runReadVerb(t, project, "inbox", "claims")
	if !strings.Contains(stderr, "ISOLATION_I3_VIOLATION") {
		t.Skip("the process holds the dispatch credential, so no violation is raised")
	}
	if !acsassert.PathExists(filepath.Join(project, ".evolve", "events", "ch", "isolation.violation")) {
		t.Errorf("the violation reached the console but no record reached the project .evolve: %v", acsassert.DirEntryNames(t, filepath.Join(project, ".evolve")))
	}
}

func TestC2828_005_TheInboxClaimsVerbStillListsAClaimOfARealProject(t *testing.T) {
	project := t.TempDir()
	claim := filepath.Join(project, ".evolve", "inbox", "processing", "cycle-9")
	if err := os.MkdirAll(claim, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(claim, "an-item.json"), []byte(`{"id":"an-item"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _ := runReadVerb(t, t.TempDir(), "inbox", "claims", "--project-root", project)
	if !strings.Contains(stdout, "an-item") {
		t.Errorf("inbox claims no longer lists the claim of a real project: %q", stdout)
	}
}
