//go:build acs

package cycle2781

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	signalcenterPkg = "./internal/signalcenter"
	mainPkg         = "./cmd/evolve"
)

func TestC2781_001_TheFieldLimitGuardFailsForACodeDeclaringMoreThanMaxFieldsAndNamesIt(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: signalcenterPkg,
		Pattern: "^(TestFieldLimit_DeclaredFieldKeysReadsTheKeysACodeDocNames|TestFieldLimit_DeclaredFieldKeysCountsTheLatencySpanDocPastTheLimit|TestFieldLimit_FieldOverflowsNamesEachCodeThatDeclaresMoreThanMaxFields|TestFieldLimit_FieldOverflowsOfNothingIsEmpty)$",
		Names: []string{
			"TestFieldLimit_DeclaredFieldKeysReadsTheKeysACodeDocNames",
			"TestFieldLimit_DeclaredFieldKeysCountsTheLatencySpanDocPastTheLimit",
			"TestFieldLimit_FieldOverflowsNamesEachCodeThatDeclaresMoreThanMaxFields",
			"TestFieldLimit_FieldOverflowsOfNothingIsEmpty",
		},
	})
}

func TestC2781_002_EmittingMoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: signalcenterPkg,
		Pattern: "^(TestEmit_MoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys|TestEmit_DroppedKeysMatchWhatTheNormalizedEventLost|TestEmit_FieldsWithinTheLimitEmitNoDrift|TestEmit_AKeyThatIsNotAValidFieldKeyDoesNotRaiseTheTruncationDrift|TestEmit_TheTruncationDriftIsRegisteredToTheSignalcenterModule)$",
		Names: []string{
			"TestEmit_MoreThanMaxFieldsAlsoEmitsOneDriftWarnNamingTheDroppedKeys",
			"TestEmit_DroppedKeysMatchWhatTheNormalizedEventLost",
			"TestEmit_FieldsWithinTheLimitEmitNoDrift",
			"TestEmit_AKeyThatIsNotAValidFieldKeyDoesNotRaiseTheTruncationDrift",
			"TestEmit_TheTruncationDriftIsRegisteredToTheSignalcenterModule",
		},
	})
}

func TestC2781_003_NoCodeRegisteredInTheSignalcenterPackageOrTheBinaryDeclaresMoreThanMaxFields(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: signalcenterPkg,
		Pattern: "^TestFieldLimit_NoCodeRegisteredInThisPackageDeclaresMoreThanMaxFields$",
		Names:   []string{"TestFieldLimit_NoCodeRegisteredInThisPackageDeclaresMoreThanMaxFields"},
	})
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: mainPkg,
		Pattern: "^TestSignals_NoCodeRegisteredInTheBinaryDeclaresMoreThanMaxFields$",
		Names:   []string{"TestSignals_NoCodeRegisteredInTheBinaryDeclaresMoreThanMaxFields"},
	})
}
