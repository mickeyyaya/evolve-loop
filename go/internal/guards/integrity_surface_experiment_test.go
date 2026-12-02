package guards

import "testing"

func TestProtectedSurface_TheExperimentPackageIsAnAuditVerdictEntry(t *testing.T) {
	for _, path := range []string{
		"go/internal/experiment/experiment.go",
		"go/internal/experiment/experiment_test.go",
		"go/internal/core/experiment_storage.go",
		"go/internal/core/experiment_storage_test.go",
		"go/internal/core/experiment_stamp.go",
		"go/internal/core/experiment_stamp_test.go",
		"go/cmd/evolve/experiments_wiring.go",
		"go/cmd/evolve/experiments_wiring_test.go",
	} {
		if !IsProtectedSurface(path) {
			t.Errorf("%s must be on the protected surface from its first commit", path)
		}
		if got := ClassOf(path); got != AuditVerdictGuarantee {
			t.Errorf("ClassOf(%s) = %q, want %q", path, got, AuditVerdictGuarantee)
		}
	}
}

func TestProtectedSurface_TheHarnessVersionPackageIsAnAuditVerdictEntry(t *testing.T) {
	for _, path := range []string{
		"go/internal/harnessversion/harnessversion.go",
		"go/internal/harnessversion/harnessversion_test.go",
	} {
		if !IsProtectedSurface(path) {
			t.Errorf("%s must be on the protected surface from its first commit", path)
		}
		if got := ClassOf(path); got != AuditVerdictGuarantee {
			t.Errorf("ClassOf(%s) = %q, want %q", path, got, AuditVerdictGuarantee)
		}
	}
	if IsProtectedSurface("go/internal/harnessversionx/other.go") {
		t.Error("the harness version fragment must not match a package with a longer name")
	}
}

func TestProtectedSurface_TheRegistrationRecordAndItsCheckArePolicyEntries(t *testing.T) {
	for _, path := range []string{
		".evolve/experiments-registry.json",
		"go/internal/policy/experiments.go",
		"go/internal/policy/experiments_registry.go",
	} {
		if !IsProtectedSurface(path) {
			t.Errorf("%s must be on the protected surface: a lane that edits it can unfreeze an analysis plan", path)
		}
		if got := ClassOf(path); got != PolicyGuarantee {
			t.Errorf("ClassOf(%s) = %q, want %q", path, got, PolicyGuarantee)
		}
	}
	if IsProtectedSurface("go/internal/experimentx_other/other.go") {
		t.Error("the experiment package fragment must not match a package with a longer name")
	}
}
