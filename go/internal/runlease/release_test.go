package runlease

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRelease_RemovesTheLeaseAndToleratesAMissingOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := Write(dir, Lease{RunID: "r", OwnerPID: os.Getpid()}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, live := LiveOwner(dir, time.Now()); !live {
		t.Fatal("precondition: the lease is live")
	}

	if err := Release(dir); err != nil {
		t.Fatal(err)
	}

	if _, live := LiveOwner(dir, time.Now()); live {
		t.Error("lease still live after Release")
	}
	if err := Release(dir); err != nil {
		t.Errorf("second Release = %v, want nil", err)
	}
}

func TestRelease_ReportsALeaseThatCannotBeRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(PathIn(dir), "held"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Release(dir); err == nil {
		t.Error("Release of an unremovable lease = nil error")
	}
}
