//go:build acs

package cycle2774

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const orchestratorPkg = "./internal/orchestrator"

func runNamedTests(t *testing.T, tests ...string) {
	t.Helper()
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", "^("+strings.Join(tests, "|")+")$", orchestratorPkg)
	if err != nil || code != 0 {
		t.Fatalf("RED: go test %s exit=%d: %v\n%s", orchestratorPkg, code, err, acsassert.OutputTail(out+errOut, 30))
	}
	for _, name := range tests {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("RED: %s did not run and pass", name)
		}
	}
}

func TestC2774_001_AHolderThatFinishesAPackageEveryFewMinutesIsNotStalled(t *testing.T) {
	runNamedTests(t,
		"TestRunsHeartbeat_ComposedGateFinishingAPackageEveryFewMinutesIsNeverStalled",
		"TestRunsHeartbeat_ComposedGateTakesTheNewestFinishedPackageOfAnyGateLog",
		"TestRunsHeartbeat_ComposedGateNeverMovesTheHeartbeatBackwards",
	)
}

func TestC2774_002_AHolderWhoseGateOnlyWritesLogLinesIsStalled(t *testing.T) {
	runNamedTests(t,
		"TestRunsHeartbeat_ComposedGateLogWritesWithoutAFinishedPackageStall",
		"TestRunsHeartbeat_ComposedGateCountsOnlyTheLineOfAFinishedPackage",
		"TestRunsHeartbeat_ComposedGateWritesAfterTheLastFinishedPackageAreNotProgress",
	)
}
