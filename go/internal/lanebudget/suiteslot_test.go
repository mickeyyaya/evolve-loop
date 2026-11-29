package lanebudget

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func aliveOnly(t *testing.T, alive ...int) {
	t.Helper()
	prev := processAlive
	processAlive = func(pid int) bool {
		for _, a := range alive {
			if a == pid {
				return true
			}
		}
		return false
	}
	t.Cleanup(func() { processAlive = prev })
}

func TestClaimSuiteSlot_ALiveHolderRefusesASecondClaimAndNamesItself(t *testing.T) {
	aliveOnly(t, 111)
	path := SuiteSlotPath(t.TempDir())

	holder, release, err := ClaimSuiteSlot(path, 111)
	if err != nil || holder != 0 || release == nil {
		t.Fatalf("first claim = holder %d, release nil=%v, err %v; want a free slot", holder, release == nil, err)
	}
	holder, second, err := ClaimSuiteSlot(path, 222)
	if err != nil || holder != 111 || second != nil {
		t.Fatalf("second claim = holder %d, release nil=%v, err %v; want a refusal naming 111", holder, second == nil, err)
	}
	release()
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("slot file after release: %v, want it gone", statErr)
	}
	if holder, _, err := ClaimSuiteSlot(path, 222); err != nil || holder != 0 {
		t.Fatalf("claim after release = holder %d, err %v; want a free slot", holder, err)
	}
}

func TestClaimSuiteSlot_ADeadHolderIsReclaimed(t *testing.T) {
	aliveOnly(t, 222)
	path := SuiteSlotPath(t.TempDir())
	if err := os.WriteFile(path, []byte(`{"pid":111}`), 0o644); err != nil {
		t.Fatal(err)
	}
	holder, release, err := ClaimSuiteSlot(path, 222)
	if err != nil || holder != 0 || release == nil {
		t.Fatalf("claim over a dead holder = holder %d, release nil=%v, err %v; want a reclaim", holder, release == nil, err)
	}
	if got := readSlotPID(path); got != 222 {
		t.Fatalf("slot pid = %d, want 222", got)
	}
}

func TestClaimSuiteSlot_AReleaseKeepsTheSlotOfAnotherHolder(t *testing.T) {
	aliveOnly(t, 111, 222)
	path := SuiteSlotPath(t.TempDir())
	_, release, _ := ClaimSuiteSlot(path, 111)
	if err := os.WriteFile(path, []byte(`{"pid":222}`), 0o644); err != nil {
		t.Fatal(err)
	}
	release()
	if got := readSlotPID(path); got != 222 {
		t.Fatalf("slot pid after a stale release = %d, want 222 kept", got)
	}
}

func TestClaimSuiteSlot_AnUnwritableDirectoryIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", SuiteSlotFile)
	if _, _, err := ClaimSuiteSlot(path, 1); err == nil {
		t.Fatal("claim in a missing directory = nil error, want one")
	}
}

func TestClaimSuiteSlot_AnUnremovableDeadSlotIsAnError(t *testing.T) {
	aliveOnly(t)
	path := SuiteSlotPath(t.TempDir())
	if err := os.MkdirAll(filepath.Join(path, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, release, err := ClaimSuiteSlot(path, 1); err == nil || release != nil {
		t.Fatalf("claim over an unremovable slot = release nil=%v, err %v; want an error", release == nil, err)
	}
}

func TestClaimSuiteSlot_ContendedReclaimsGiveUp(t *testing.T) {
	aliveOnly(t)
	prev := linkSlot
	linkSlot = func(string, int) error { return fs.ErrExist }
	t.Cleanup(func() { linkSlot = prev })
	_, release, err := ClaimSuiteSlot(SuiteSlotPath(t.TempDir()), 1)
	if !errors.Is(err, errSlotContended) || release != nil {
		t.Fatalf("claim = release nil=%v, err %v; want errSlotContended", release == nil, err)
	}
}

func TestReadSlotPID_MissingOrCorruptFileIsNoHolder(t *testing.T) {
	dir := t.TempDir()
	if got := readSlotPID(filepath.Join(dir, "none")); got != 0 {
		t.Fatalf("missing file pid = %d, want 0", got)
	}
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(bad, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readSlotPID(bad); got != 0 {
		t.Fatalf("corrupt file pid = %d, want 0", got)
	}
}
