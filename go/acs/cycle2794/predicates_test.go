//go:build acs

package cycle2794

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

func runOrchestratorTest(t *testing.T, name string) {
	t.Helper()
	out, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-v", "-run", "^"+name+"$", "./internal/orchestrator")
	if err != nil || code != 0 {
		t.Fatalf("go test %s exit=%d err=%v\n%s\n%s", name, code, err, acsassert.OutputTail(out, 30), acsassert.OutputTail(stderr, 10))
	}
	if !strings.Contains(out, "--- PASS: "+name) {
		t.Fatalf("test %s did not run and pass:\n%s", name, acsassert.OutputTail(out, 20))
	}
}

func TestC2794_001_TwoTodosOnOneNotesFileNeverRunAtOnce(t *testing.T) {
	runOrchestratorTest(t, "TestNotesFile_TwoPendingTodosOnOneNotesFileAreNeverAdmittedAtOnce")
	runOrchestratorTest(t, "TestNotesFile_AnInFlightLaneOnANotesFileHoldsAPendingTodoOnTheSameFile")
}

func TestC2794_002_TwoTodosOnDifferentNotesFilesStillRunTogether(t *testing.T) {
	runOrchestratorTest(t, "TestNotesFile_TwoTodosOnDifferentNotesFilesStillRunTogether")
}

func TestC2794_003_ATodoWithNoGoPathTakesAFootprintFromItsDeclaredFile(t *testing.T) {
	runOrchestratorTest(t, "TestNotesFile_ATodoWithNoGoPathTakesAFootprintFromItsDeclaredFile")
}
