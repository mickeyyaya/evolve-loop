//go:build acs

package cycle2743

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const cmdEvolvePackage = "./cmd/evolve"

func goTestNamed(t *testing.T, names ...string) {
	t.Helper()
	goDir := filepath.Join(acsassert.RepoRoot(t), "go")
	run := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-v", "-run", run, cmdEvolvePackage)
	out := stdout + stderr
	if code != 0 {
		t.Fatalf("RED: go test -run %s %s exited %d\n%s", run, cmdEvolvePackage, code, acsassert.OutputTail(out, 25))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("RED: %s did not run and pass\n%s", name, acsassert.OutputTail(out, 25))
		}
	}
}

func TestC2743_001_WithdrawTakesARecordOutOfTheNextBatchAndKeepsItWithItsReason(t *testing.T) {
	goTestNamed(t,
		"TestWithdrawRemovesTheRecordFromTheNextBatchAndKeepsItReadableWithItsReason",
		"TestWithdrawRefusesWhatItCannotMoveAndLeavesTheOrderAlone",
	)
}
