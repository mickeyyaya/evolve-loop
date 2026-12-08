//go:build acs

package cycle2859

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	modulePath    = "github.com/mickeyyaya/evolve-loop/go/"
	cliContract   = "docs/architecture/cli-contract.md"
	agentcmdPkg   = "internal/cli/agentcmd"
	treefencePkg  = "internal/treefence"
	revertWarnTst = "TestAgentRun_ASeatThatEditsAnExistingFileOfAWritableDirIsRevertedAndTheWarnNamesTheFileThePatchAndTheRule"
)

func requireTestsPass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	args := []string{"test", "-v", "-count=1", "-run", "^(" + strings.Join(names, "|") + ")$", modulePath + pkg}
	stdout, stderr, code, _ := acsassert.SubprocessOutput("go", args...)
	if code != 0 {
		t.Fatalf("RED: go %v exited %d\n%s", args, code, acsassert.OutputTail(stdout+stderr, 30))
	}
	for _, name := range names {
		if !strings.Contains(stdout, "--- PASS: "+name) {
			t.Fatalf("RED: %s never ran to PASS in %s\n%s", name, pkg, acsassert.OutputTail(stdout+stderr, 30))
		}
	}
}

func TestC2859_001_TheUsageAndTheCliContractStateOneDecisionNewFilesOnlyUnderAWritableDir(t *testing.T) {
	requireTestsPass(t, agentcmdPkg, "TestAgentRun_TheUsageStatesTheWritableDirGrant")
	root := acsassert.RepoRoot(t)
	path := filepath.Join(root, filepath.FromSlash(cliContract))

	// acs-predicate: config-check
	if !acsassert.LineContainsAll(path, "--writable-dir", "new file", "existing file", "--writable") {
		t.Errorf("RED: %s has no line that states --writable-dir grants new files and an existing file needs --writable", cliContract)
	}
	if _, _, code, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--error-unmatch", cliContract); code != 0 {
		t.Errorf("RED: %s is not tracked by git", cliContract)
	}
}

func TestC2859_002_ASeatThatEditsAnExistingFileUnderADirIsRevertedWithAClearWarnThroughAgentRun(t *testing.T) {
	requireTestsPass(t, agentcmdPkg,
		revertWarnTst,
		"TestAgentRun_TheConsoleRerunsASeatWithTheExistingFileGrantedByWritableAndTheEditSurvives")
}

func TestC2859_003_TheRevertWarnNamesTheFilesTheSavedPatchAndTheRuleForAWriterAndNotForAReadOnlyPhase(t *testing.T) {
	requireTestsPass(t, treefencePkg,
		"TestOutcome_AWriterThatEditedAnExistingFileOfAGrantedDirIsToldTheRuleAndTheFileAndThePatch",
		"TestOutcome_AReadOnlyPhaseKeepsItsReadOnlyWarningWithoutTheWritableDirRule")
	requireTestsPass(t, agentcmdPkg,
		"TestAgentRun_TheWarnOfAnExistingFileRevertUnderAWritableDirNamesASavedPatchThatHoldsTheFile")
}

func TestC2859_004_TheExistingFenceBehaviourIsPreserved(t *testing.T) {
	requireTestsPass(t, agentcmdPkg,
		"TestAgentRun_TheBuildSeatKeepsANewFileInAWritableDirAndRestoresAnExistingFileOutsideIt",
		"TestAgentRun_ASeatThatTampersWithAnExistingFileOutsideItsGrantGetsAWarnLineThatNamesTheRestoredPath",
		"TestAgentRun_AFenceRevertedPatchSurvivesBesideTheLaunchRecordAndApplies")
}
