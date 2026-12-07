//go:build acs

package cycle2838

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runNamedTest(t *testing.T, name string) {
	t.Helper()
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", "^"+name+"$", "./cmd/evolve")
	if code < 0 {
		t.Fatalf("go test did not run: %v", err)
	}
	combined := out + errOut
	if code != 0 {
		t.Fatalf("%s is not green (exit %d):\n%s", name, code, acsassert.OutputTail(combined, 25))
	}
	if !strings.Contains(combined, "--- PASS: "+name) {
		t.Fatalf("%s did not run, so nothing is proven:\n%s", name, acsassert.OutputTail(combined, 10))
	}
}

func TestC2838_001_LocalHoldAdmitsATipWithNoRecordWhenOnlyOriginKeysHold(t *testing.T) {
	runNamedTest(t, "TestStopOriginKeys_LocalHoldAdmitsATipWithNoRecordWhenOnlyOriginKeysHold")
}

func TestC2838_002_LocalBatchRetiresOriginCIKeysAloneAndLands(t *testing.T) {
	runNamedTest(t, "TestStopOriginKeys_LocalBatchRetiresOriginCIKeysAloneAndLands")
}

func TestC2838_003_LocalBatchRetiresOnlyTheOriginKeysOfAMixedStop(t *testing.T) {
	runNamedTest(t, "TestStopOriginKeys_LocalBatchRetiresOnlyTheOriginKeysOfAMixedStop")
}

func TestC2838_004_GitHubBatchKeepsTheOriginKeys(t *testing.T) {
	runNamedTest(t, "TestStopOriginKeys_GitHubBatchKeepsTheOriginKeys")
}
