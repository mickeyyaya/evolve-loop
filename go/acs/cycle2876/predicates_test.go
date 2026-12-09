//go:build acs

package cycle2876

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const cmdPkg = "github.com/mickeyyaya/evolve-loop/go/cmd/evolve"

func assertNamedTestsPass(t *testing.T, names ...string) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-run", pattern, "-v", "-count=1", cmdPkg)
	if code == -1 {
		t.Fatalf("go test failed to launch: %v\n%s", err, stderr)
	}
	out := stdout + stderr
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name) {
			t.Errorf("RED: %s did not pass:\n%s", name, out)
		}
	}
}

func TestC2876_001_StatusTextShowsOneShipCountOnEachLine(t *testing.T) {
	assertNamedTestsPass(t, "TestWaveStatus_OneShipCount")
}

func TestC2876_002_StatusJSONShowsOneShipCountInTheOutcomeAndTheCost(t *testing.T) {
	assertNamedTestsPass(t, "TestWaveStatus_OneShipCountInTheJSONReport", "TestBuildWaveStatus_TheMeasureOfAWaveCountsTheCyclesOfTheOutcomeLine")
}

func TestC2876_003_AWaveWithNoResumedCycleKeepsItsCount(t *testing.T) {
	assertNamedTestsPass(t, "TestWaveStatus_AWaveWithNoResumedCycleKeepsItsCount")
}
