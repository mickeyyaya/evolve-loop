//go:build acs

package cycle2811

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	corePackage = "./internal/core"
	wavePackage = "./internal/wave"
	cmdPackage  = "./cmd/evolve"
)

func requireNamedTestsPass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", pattern, pkg)
	out := stdout + stderr
	if err != nil || code != 0 {
		t.Errorf("go test -run %s %s exit=%d err=%v\n%s", pattern, pkg, code, err, acsassert.OutputTail(out, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s: %s did not pass", pkg, name)
		}
	}
}

func TestC2811_001_AMissingGoToolTailIsEnvAndAnyRealRedInTheSetKeepsTheSetRed(t *testing.T) {
	requireNamedTestsPass(t, corePackage, "TestComposedGateEnv_ClassOfAFailedGateSetIsDecidedByItsOutputTail")
}

func TestC2811_002_IdentityCarryRerunsOnceOnEnvAndSecondEnvStopsWithTheClassNamedAndNoReaudit(t *testing.T) {
	requireNamedTestsPass(t, corePackage,
		"TestComposedGateEnv_IdentityCarryRetriesOnceAndShipsWhenTheSecondRunIsGreen",
		"TestComposedGateEnv_IdentityCarrySecondEnvStopsWithTheClassNamedAndNoReaudit")
}

func TestC2811_003_ScopedCarryRerunsOnceOnEnvAndSecondEnvParksTheLaneWithTheClassNamed(t *testing.T) {
	requireNamedTestsPass(t, corePackage,
		"TestComposedGateEnv_ScopedCarryRetriesOnceAndCarriesWhenTheSecondRunIsGreen",
		"TestComposedGateEnv_ScopedCarrySecondEnvParksTheLaneWithTheClassNamed")
}

func TestC2811_004_ARealCompileErrorIsNeverRerunAndStaysClassRealOnBothCarryPaths(t *testing.T) {
	requireNamedTestsPass(t, corePackage,
		"TestComposedGateEnv_IdentityCarryRealCompileErrorStillReturnsToAuditWithoutARerun",
		"TestComposedGateEnv_ScopedCarryRealCompileErrorIsNotRerunAndIsNotParked")
}

func TestC2811_005_TheShadowRecordCarriesTheGateClassAndAGreenRecordCarriesNone(t *testing.T) {
	requireNamedTestsPass(t, corePackage,
		"TestComposedGateEnv_ShadowRecordCarriesTheGateClass",
		"TestComposedGateEnv_AGreenShadowRecordNamesNoRedClass")
}

func TestC2811_006_AnEnvClassedOptimisticFailureIsNotCountedByTheWaveMeasure(t *testing.T) {
	requireNamedTestsPass(t, wavePackage,
		"TestMeasureFacts_AnOptimisticFailureOfAnEnvGateIsNotCounted",
		"TestMeasureFacts_AnEnvFailureDoesNotHideARealFailureOfTheSameLane")
}

func TestC2811_007_TheOptimisticFailureOfAnEnvDeclineCarriesItsClassAndARealDeclineStillPublishes(t *testing.T) {
	requireNamedTestsPass(t, cmdPackage,
		"TestWatchOptimisticAdmission_AnEnvDeclineIsNeverPublishedAsARealFailure",
		"TestWatchOptimisticAdmission_ARealDeclineStillPublishesTheFailureWithItsClass")
}
