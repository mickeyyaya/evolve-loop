//go:build acs

package cycle2837

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	githubRatchetLabel = "propose the tightened size-ratchet allowances as a pull request"
	syncMainPrefix     = "evolve sync-main "
)

var (
	pullRequestWording = regexp.MustCompile(`(?i)pull[ -]?request|\bPRs?\b`)

	builtOnce sync.Once
	builtPath string
	builtErr  string
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	builtOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2837-evolve-")
		if err != nil {
			builtErr = err.Error()
			return
		}
		builtPath = filepath.Join(dir, "evolve")
		_, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", builtPath, "./cmd/evolve")
		if code != 0 {
			builtErr = "go build exit " + strings.TrimSpace(stderr) + " " + runErr.Error()
		}
	})
	if builtErr != "" {
		t.Fatalf("build ./cmd/evolve: %s", builtErr)
	}
	return builtPath
}

type dryRunPlan struct {
	Data struct {
		Plan []string `json:"plan"`
	} `json:"data"`
}

func ratchetStepLabel(t *testing.T, policyJSON string) string {
	t.Helper()
	root := t.TempDir()
	if policyJSON != "" {
		if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policyJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goal := filepath.Join(root, "goal.txt")
	if err := os.WriteFile(goal, []byte("ship the wave"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), "boundary", "run", "--dry-run", "--json", "--goal-text-file", goal, "--project-root", root)
	if code != 0 {
		t.Fatalf("boundary run --dry-run exit=%d err=%v stderr=%s", code, err, acsassert.OutputTail(stderr, 8))
	}
	var plan dryRunPlan
	if err := json.Unmarshal([]byte(stdout), &plan); err != nil {
		t.Fatalf("dry-run stdout is not the plan JSON: %v\n%s", err, acsassert.OutputTail(stdout, 8))
	}
	for i, step := range plan.Data.Plan {
		if strings.HasPrefix(step, syncMainPrefix) && i > 0 {
			return plan.Data.Plan[i-1]
		}
	}
	t.Fatalf("no sync-main step in the plan %v", plan.Data.Plan)
	return ""
}

func TestC2837_001_LocalDryRunLabelNamesNoPullRequest(t *testing.T) {
	label := ratchetStepLabel(t, `{"integration":{"main_source":"local"}}`)
	if pullRequestWording.MatchString(label) {
		t.Errorf("RED: at local the ratchet-tighten step label names a pull request: %q", label)
	}
	if !strings.Contains(strings.ToLower(label), "ratchet") {
		t.Errorf("the local label %q no longer says what the step does (no ratchet wording)", label)
	}
}

func TestC2837_002_GitHubDryRunLabelIsUnchanged(t *testing.T) {
	if label := ratchetStepLabel(t, `{"integration":{"main_source":"github"}}`); label != githubRatchetLabel {
		t.Errorf("github label = %q, want %q", label, githubRatchetLabel)
	}
}

func TestC2837_003_UndeclaredSourceDefaultsToTheGitHubLabel(t *testing.T) {
	if label := ratchetStepLabel(t, ""); label != githubRatchetLabel {
		t.Errorf("label with no policy.json = %q, want the github label %q", label, githubRatchetLabel)
	}
}

func TestC2837_004_UnresolvableSourceDoesNotBreakTheDryRun(t *testing.T) {
	if label := ratchetStepLabel(t, `{"integration":{"main_source":"bogus"}}`); strings.TrimSpace(label) == "" {
		t.Errorf("dry run with an unresolvable main source printed an empty ratchet step label")
	}
}
