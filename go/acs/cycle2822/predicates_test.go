//go:build acs

package cycle2822

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	corePkg     = "./internal/core"
	policyPkg   = "./internal/policy"
	ciparityPkg = "./internal/ciparity"
	cmdPkg      = "./cmd/evolve"
)

func runNamedTests(t *testing.T, pkg string, names ...string) {
	t.Helper()
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: pkg,
		Names:   names,
		Pattern: "^(" + strings.Join(names, "|") + ")$",
	})
}

func TestC2822_001_AGateStartedOnAChangedToolchainIsRefusedAsENVNamingBothVersions(t *testing.T) {
	runNamedTests(t, corePkg,
		"TestToolchainPin_AGateStartedOnAChangedToolchainIsRefusedAsENVNamingBothVersions",
		"TestToolchainPin_ARefusalIsAnInfraClassNotARed",
		"TestToolchainPin_AnErrorThatIsNotAToolchainErrorIsNoRefusal",
		"TestToolchainPin_TheVersionIsRecordedWhenThePinIsMadeNotWhenTheGateStarts",
		"TestToolchainPin_AWaveThatCannotReadTheToolchainAtStartReportsIt",
		"TestToolchainPin_AnUnreadableToolchainAtAdmissionIsRefusedAsChanged",
		"TestToolchainPin_ADoneContextIsNoToolchainChangeAndLeavesTheCauseToTheGate")
	runNamedTests(t, ciparityPkg, "TestCauseEnv_IsDistinctFromEveryOtherGateCause")
	runNamedTests(t, cmdPkg, "TestComposedGatePin_AChangedToolchainRefusesEveryGateAsENVAndRunsNone")
}

func TestC2822_002_AnUnchangedToolchainRunsTheGateAsToday(t *testing.T) {
	runNamedTests(t, corePkg,
		"TestToolchainPin_AnUnchangedToolchainAdmitsTheGateAndSetsNoEnv",
		"TestToolchainPin_ThePinOffNeverAsksForAToolchainByName",
		"TestToolchainPin_TheHostReaderReadsTheGoOnThePath",
		"TestToolchainPin_TheHostReaderReportsAFailingGoWithItsOutput")
	runNamedTests(t, cmdPkg, "TestComposedGatePin_AnUnchangedToolchainRunsTheGatesWithoutGOTOOLCHAIN")
}

func TestC2822_003_TheToolchainVersionIsWrittenIntoTheGateLogHeaderAndTheShadowRecord(t *testing.T) {
	runNamedTests(t, cmdPkg,
		"TestComposedGatePin_TheGateLogHeaderNamesTheToolchainAfterTheGOMAXPROCSLine",
		"TestComposedGatePin_TheShadowRecordNamesTheToolchainOfTheGates",
		"TestComposedGatePin_TheProductionRunnerLogsTheGoItRuns")
}

func TestC2822_004_APinPolicyPinsGOTOOLCHAINAndAMissingToolchainIsENVNotARed(t *testing.T) {
	runNamedTests(t, policyPkg, "TestPolicy_ToolchainPinReadsFromTheGatesKeyAndDefaultsOff")
	runNamedTests(t, corePkg,
		"TestToolchainPin_APinPolicySetsGOTOOLCHAINToTheRecordedVersionWhileTheHostMoved",
		"TestToolchainPin_AMissingPinnedToolchainIsENVAndNotARed",
		"TestToolchainPin_ARecordedVersionThatNamesNoToolchainCannotBePinned")
	runNamedTests(t, cmdPkg,
		"TestComposedGatePin_APinPolicyRunsTheGatesOnTheRecordedToolchainWhileTheHostMoved",
		"TestComposedGatePin_AMissingPinnedToolchainIsENVOnEveryGateAndNeverARed",
		"TestComposedGatePin_ThePinPolicyOfTheSiteProjectReachesTheProductionRunner")
}
