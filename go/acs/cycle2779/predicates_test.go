//go:build acs

package cycle2779

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func requireCoreTestsPass(t *testing.T, names ...string) {
	t.Helper()
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-v", "-run", pattern, "./internal/core")
	if err != nil || code != 0 {
		t.Fatalf("go test ./internal/core -run %s: code=%d err=%v\n%s\n%s", pattern, code, err, stdout, stderr)
	}
	for _, name := range names {
		if !strings.Contains(stdout, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass:\n%s", name, stdout)
		}
	}
}

func TestC2779_001_TwoFingerprintsOfOneClassFileTwoItemsWithChecksAndErrorLines(t *testing.T) {
	requireCoreTestsPass(t,
		"TestFailureClassCause_TwoFingerprintsOfOneClassFileTwoItemsEachWithItsChecksAndErrorLines",
		"TestFailureClassItem_TheConsoleFilesOneItemPerFingerprintNamingItsOccurrencesAndTheClassToStop",
		"TestFailureClassItem_AFurtherOccurrenceOfAFingerprintUpdatesItsItem",
		"TestFailureClassItem_TheNineClassReplay",
	)
}

func TestC2779_002_AnItemFiledAfterTheRunDirIsRemovedStillCarriesTheCauseText(t *testing.T) {
	requireCoreTestsPass(t, "TestFailureClassCause_AnItemFiledAfterTheRunDirsAreRemovedStillCarriesTheCauseText")
}

func TestC2779_003_ARecurrenceOneClassWithNoReadableCauseFilesNoItem(t *testing.T) {
	requireCoreTestsPass(t,
		"TestFailureClassCause_ACauseFreeFirstFailureFilesNoItem",
		"TestFailureClassCause_ACauseFreeClassStillFilesOnceItRecursToTheFloor",
	)
}
