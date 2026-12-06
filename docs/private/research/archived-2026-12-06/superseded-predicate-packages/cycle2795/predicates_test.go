//go:build acs

package cycle2795

import (
	"regexp"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var passedLine = regexp.MustCompile(`(?m)^--- PASS: (\S+)`)

func requirePassing(t *testing.T, pkg, pattern string, want ...string) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-timeout", "10m", "-run", pattern, pkg)
	out := stdout + stderr
	var passed []string
	for _, m := range passedLine.FindAllStringSubmatch(out, -1) {
		passed = append(passed, m[1])
	}
	if err != nil || code != 0 {
		t.Errorf("go test -run %s %s exit=%d err=%v\n%s", pattern, pkg, code, err, acsassert.OutputTail(out, 40))
	}
	for _, name := range want {
		if !slices.Contains(passed, name) {
			t.Errorf("%s: %s did not pass", pkg, name)
		}
	}
}

func TestC2795_001_AToolchainMissingTailIsEnvAndARealCompileErrorIsNot(t *testing.T) {
	requirePassing(t, "./internal/core", "^TestComposedGateEnv_ClassOfAFailedGateSetIsDecidedByItsOutputTail$",
		"TestComposedGateEnv_ClassOfAFailedGateSetIsDecidedByItsOutputTail")
}

func TestC2795_002_AnEnvRedRerunsOnceThenStopsWithTheClassNamedAndNoReaudit(t *testing.T) {
	requirePassing(t, "./internal/core", "^TestComposedGateEnv_(IdentityCarry|ScopedCarry)(Retries|SecondEnv)",
		"TestComposedGateEnv_IdentityCarryRetriesOnceAndShipsWhenTheSecondRunIsGreen",
		"TestComposedGateEnv_IdentityCarrySecondEnvStopsWithTheClassNamedAndNoReaudit",
		"TestComposedGateEnv_ScopedCarryRetriesOnceAndCarriesWhenTheSecondRunIsGreen",
		"TestComposedGateEnv_ScopedCarrySecondEnvParksTheLaneWithTheClassNamed")
}

func TestC2795_003_ARealCompileErrorStaysARealRedOnBothCarryPaths(t *testing.T) {
	requirePassing(t, "./internal/core", "^TestComposedGateEnv_(IdentityCarryRealCompileError|ScopedCarryRealCompileError)",
		"TestComposedGateEnv_IdentityCarryRealCompileErrorStillReturnsToAuditWithoutARerun",
		"TestComposedGateEnv_ScopedCarryRealCompileErrorIsNotRerunAndIsNotParked")
}

func TestC2795_004_AnEnvClassedOptimisticFailureIsNotCountedInTheWaveMeasure(t *testing.T) {
	requirePassing(t, "./internal/wave", "^TestMeasureFacts_An(OptimisticFailureOfAnEnvGate|EnvFailureDoesNotHide)",
		"TestMeasureFacts_AnOptimisticFailureOfAnEnvGateIsNotCounted",
		"TestMeasureFacts_AnEnvFailureDoesNotHideARealFailureOfTheSameLane")
	requirePassing(t, "./cmd/evolve", "^TestWatchOptimisticAdmission_A(nEnvDecline|RealDecline)",
		"TestWatchOptimisticAdmission_AnEnvDeclineIsNeverPublishedAsARealFailure",
		"TestWatchOptimisticAdmission_ARealDeclineStillPublishesTheFailureWithItsClass")
}
