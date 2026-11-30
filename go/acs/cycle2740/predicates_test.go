//go:build acs

package cycle2740

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	evolveCmdPkg    = "./cmd/evolve"
	fixturesRel     = "cmd/evolve/testdata/wavecheckin"
	planDocRel      = "docs/plans/fleet-host-adaptive-window-2026-11.md"
	measureLockWait = "lock_timeouts_per_cycle"
)

type verdict struct {
	Admitted          bool     `json:"admitted"`
	Measure           string   `json:"measure"`
	TargetWidth       int      `json:"target_width"`
	EnforceFlipChecks []string `json:"enforce_flip_checks"`
}

func TestC2740_001_AWidthOverTheMeasuredCapacityIsRefusedThroughThePolicyEntryPoint(t *testing.T) {
	policyFile := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(policyFile, []byte(`{"fleet":{"count":8}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := policy.Load(policyFile)
	if err != nil {
		t.Fatalf("policy.Load: %v", err)
	}
	cfg := loaded.FleetConfig()

	overCapacity := policy.CapacityMeasure{Width: 8, Cycles: 9, LockTimeouts: 88}
	var refusal *policy.CapacityError
	if err := cfg.AdmitWidth(8, overCapacity); !errors.As(err, &refusal) {
		t.Fatalf("AdmitWidth(8) over 88 lock timeouts in 9 cycles = %v, want a *policy.CapacityError", err)
	}
	if refusal.Measure != policy.MeasureLockTimeoutsPerCycle || refusal.Measure != measureLockWait {
		t.Errorf("refusal names %q, want the measure %q", refusal.Measure, measureLockWait)
	}

	withinCapacity := policy.CapacityMeasure{Width: 8, Cycles: 7, LockTimeouts: 7}
	if err := cfg.AdmitWidth(5, withinCapacity); err != nil {
		t.Errorf("AdmitWidth(5) over 7 lock timeouts in 7 cycles = %v, want admitted", err)
	}
	if err := cfg.AdmitWidth(12, policy.CapacityMeasure{Width: 8}); !errors.As(err, &refusal) {
		t.Errorf("AdmitWidth(12) with no measured cycle = %v, want a refusal: no record proves no capacity", err)
	}
}

func TestC2740_002_Wave185DataFailsAtWidthEightAndWave184DataPassesAtWidthFive(t *testing.T) {
	root := acsassert.RepoRoot(t)
	binary := filepath.Join(t.TempDir(), "evolve")
	if stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", binary, evolveCmdPkg); err != nil || code != 0 {
		t.Fatalf("go build %s: exit %d: %v\n%s%s", evolveCmdPkg, code, err, stdout, stderr)
	}
	for name, tc := range map[string]struct {
		fixture  string
		width    string
		admitted bool
	}{
		"wave 185 at width 8 is refused":  {fixture: "wave185", width: "8", admitted: false},
		"wave 184 at width 5 is admitted": {fixture: "wave184", width: "5", admitted: true},
	} {
		project := t.TempDir()
		if err := os.MkdirAll(filepath.Join(project, ".evolve"), 0o755); err != nil {
			t.Fatal(err)
		}
		fixture := filepath.Join(root, "go", fixturesRel, tc.fixture) + string(filepath.Separator) + "."
		if _, stderr, code, err := acsassert.SubprocessOutput("cp", "-R", fixture, filepath.Join(project, ".evolve")); err != nil || code != 0 {
			t.Fatalf("%s: copy the fixture: exit %d: %v\n%s", name, code, err, stderr)
		}
		stdout, stderr, code, _ := acsassert.SubprocessOutputIn(t.TempDir(), binary, "wave", "capacity", "--project-root", project, "--width", tc.width, "--json")
		if (code == 0) != tc.admitted {
			t.Errorf("%s: exit = %d\n%s%s", name, code, stdout, stderr)
		}
		var got verdict
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Errorf("%s: decode the JSON verdict: %v\n%s%s", name, err, stdout, stderr)
			continue
		}
		if got.Admitted != tc.admitted {
			t.Errorf("%s: admitted = %v, want %v", name, got.Admitted, tc.admitted)
		}
		if !tc.admitted && got.Measure != measureLockWait {
			t.Errorf("%s: the refusal names %q, want %q", name, got.Measure, measureLockWait)
		}
	}
}

func TestC2740_003_TheVerbReportsTheCapacityCheckAsThePreconditionOfTheFlipAtTwelveLanes(t *testing.T) {
	root := acsassert.RepoRoot(t)
	binary := filepath.Join(t.TempDir(), "evolve")
	if stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "build", "-o", binary, evolveCmdPkg); err != nil || code != 0 {
		t.Fatalf("go build %s: exit %d: %v\n%s%s", evolveCmdPkg, code, err, stdout, stderr)
	}
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "go", fixturesRel, "wave184") + string(filepath.Separator) + "."
	if _, stderr, code, err := acsassert.SubprocessOutput("cp", "-R", fixture, filepath.Join(project, ".evolve")); err != nil || code != 0 {
		t.Fatalf("copy the fixture: exit %d: %v\n%s", code, err, stderr)
	}
	for width, wantCheck := range map[string]bool{"12": true, "4": false} {
		stdout, stderr, _, _ := acsassert.SubprocessOutputIn(t.TempDir(), binary, "wave", "capacity", "--project-root", project, "--width", width, "--json")
		var got verdict
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Errorf("width %s: decode the JSON verdict: %v\n%s%s", width, err, stdout, stderr)
			continue
		}
		if has := slices.Contains(got.EnforceFlipChecks, policy.CheckCapacity); has != wantCheck {
			t.Errorf("width %s: enforce_flip_checks = %v, holds %q = %v, want %v", width, got.EnforceFlipChecks, policy.CheckCapacity, has, wantCheck)
		}
	}
}

// acs-predicate: config-check
func TestC2740_004_ThePlanNamesTheCapacityVerbInTheEnforceFlipStep(t *testing.T) {
	doc := filepath.Join(acsassert.RepoRoot(t), planDocRel)
	if !acsassert.LineContainsAll(doc, "evolve wave capacity", "enforce") {
		t.Errorf("%s: no line names `evolve wave capacity` as the precondition of the enforce flip", planDocRel)
	}
}
