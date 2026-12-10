package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

func TestBatchOperandRef_ANumberIsAPRAndANameIsAConsoleBranch(t *testing.T) {
	t.Parallel()
	for operand, want := range map[string]struct {
		ref    int
		branch string
	}{
		"1883": {1883, ""},
		"cl/console-fix-main-red-e54e3d23-apicover-fixture": {integration.BranchRef("cl/console-fix-main-red-e54e3d23-apicover-fixture"), "cl/console-fix-main-red-e54e3d23-apicover-fixture"},
		"feature/x": {integration.BranchRef("feature/x"), "feature/x"},
	} {
		if ref, branch, err := batchOperandRef(operand); err != nil || ref != want.ref || branch != want.branch {
			t.Errorf("batchOperandRef(%q) = %d, %q, %v; want %d, %q", operand, ref, branch, err, want.ref, want.branch)
		}
	}
	for _, bad := range []string{"0", "x"} {
		if _, _, err := batchOperandRef(bad); err == nil {
			t.Errorf("batchOperandRef(%q) = nil error; an operand is a positive PR number or a branch with a slash", bad)
		}
	}
}

func TestBatchVerb_TheMainRedFixNamesAConsoleBranch(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer

	rc := batchVerb(integrationEnv{Root: t.TempDir()}, []string{"--dry-run", "--main-red-fix", "cl/no-such-unit"}, &out, &errb)

	want := "integration: branch cl/no-such-unit has no recorded review binding"
	if rc != 1 || !strings.Contains(errb.String(), want) {
		t.Fatalf("rc=%d stderr=%q; want rc 1 and %q: the branch is the one named unit, looked up by its record", rc, errb.String(), want)
	}
}

func TestBatchVerb_AnOperandThatIsNeitherAPRNorABranchIsAUsageError(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer

	rc := batchVerb(integrationEnv{Root: t.TempDir()}, []string{"--dry-run", "x"}, &out, &errb)

	if rc != exitUsage {
		t.Fatalf("rc=%d stderr=%q; want the usage exit %d before any record is read", rc, errb.String(), exitUsage)
	}
}
