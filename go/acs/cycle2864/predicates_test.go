//go:build acs

package cycle2864

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	binDirSentinel   = "SENTINEL_BIN_DIR"
	zeroExportPkg    = "./cmd/vettags"
	falseGreenPkg    = "./internal/apicover"
	emptyCoverageTxt = "mode: set\n"
)

func runMake(t *testing.T, args ...string) (string, int) {
	t.Helper()
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "make", append([]string{"-f", "Makefile"}, args...)...)
	return stdout + stderr, code
}

func emptyProfile(t *testing.T) string {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "profile.txt")
	if err := os.WriteFile(profile, []byte(emptyCoverageTxt), 0o644); err != nil {
		t.Fatal(err)
	}
	return profile
}

func blockedBinDir(t *testing.T) (binDir, blocker string) {
	t.Helper()
	blocker = filepath.Join(t.TempDir(), "protected-file")
	if err := os.WriteFile(blocker, []byte("protected"), 0o444); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(blocker, "bin"), blocker
}

func assertBlockerUntouched(t *testing.T, blocker string) {
	t.Helper()
	info, err := os.Stat(blocker)
	if err != nil || !info.Mode().IsRegular() {
		t.Errorf("RED: the protected blocker %s was altered: %v", blocker, err)
	}
}

func TestC2864_001_ApicoverPlansNameNoBinDir(t *testing.T) {
	for _, target := range []string{"apicover-check", "apicover"} {
		plan, code := runMake(t, "-n", "BIN_DIR="+binDirSentinel, target)
		if code != 0 {
			t.Fatalf("make -n %s exit %d:\n%s", target, code, plan)
		}
		if strings.Contains(plan, binDirSentinel) {
			t.Errorf("RED: make %s still writes under BIN_DIR:\n%s", target, plan)
		}
	}
}

func TestC2864_002_ApicoverCheckPassesWithUnwritableBinDir(t *testing.T) {
	binDir, blocker := blockedBinDir(t)
	out, code := runMake(t, "apicover-check", "APICOVER_PKGS="+zeroExportPkg, "COVER_PROFILE="+emptyProfile(t), "BIN_DIR="+binDir)
	if code != 0 {
		t.Errorf("RED: apicover-check exit %d with an unwritable BIN_DIR:\n%s", code, out)
	}
	if !strings.Contains(out, "0 exported") {
		t.Errorf("RED: apicover-check did not run the helper binary:\n%s", out)
	}
	assertBlockerUntouched(t, blocker)
}

func TestC2864_003_ApicoverEnforcePassesWithLinkedBinDir(t *testing.T) {
	binDir, blocker := blockedBinDir(t)
	linkedBin := filepath.Join(t.TempDir(), "bin")
	if err := os.Symlink(binDir, linkedBin); err != nil {
		t.Fatal(err)
	}
	out, code := runMake(t, "apicover-enforce", "APICOVER_PKGS="+zeroExportPkg, "BIN_DIR="+linkedBin)
	if code != 0 {
		t.Errorf("RED: apicover-enforce exit %d with BIN_DIR linked to an unwritable path:\n%s", code, out)
	}
	if !strings.Contains(out, "0 exported") {
		t.Errorf("RED: apicover-enforce did not run the helper binary:\n%s", out)
	}
	assertBlockerUntouched(t, blocker)
	if _, err := os.Lstat(binDir); err == nil {
		t.Errorf("RED: apicover-enforce created %s through the link", binDir)
	}
}

func TestC2864_004_DefaultRunLeavesWorktreeBinUnchanged(t *testing.T) {
	binPath := filepath.Join(acsassert.RepoRoot(t), "go", "bin")
	existed := acsassert.PathExists(binPath)
	var before []string
	if existed {
		before = acsassert.DirEntryNames(t, binPath)
	}
	t.Cleanup(func() {
		if !existed {
			os.RemoveAll(binPath)
			return
		}
		keep := map[string]bool{}
		for _, name := range before {
			keep[name] = true
		}
		for _, name := range acsassert.DirEntryNames(t, binPath) {
			if !keep[name] {
				os.RemoveAll(filepath.Join(binPath, name))
			}
		}
	})
	out, code := runMake(t, "apicover-check", "APICOVER_PKGS="+zeroExportPkg, "COVER_PROFILE="+emptyProfile(t))
	if code != 0 {
		t.Fatalf("apicover-check exit %d:\n%s", code, out)
	}
	if acsassert.PathExists(binPath) != existed {
		t.Fatalf("RED: apicover-check changed whether %s exists", binPath)
	}
	if existed {
		if after := acsassert.DirEntryNames(t, binPath); !reflect.DeepEqual(before, after) {
			t.Errorf("RED: apicover-check wrote into %s: before %v after %v", binPath, before, after)
		}
	}
}

func TestC2864_005_ApicoverCheckStillFailsOnFalseGreenExports(t *testing.T) {
	binDir, _ := blockedBinDir(t)
	out, code := runMake(t, "apicover-check", "APICOVER_PKGS="+falseGreenPkg, "COVER_PROFILE="+emptyProfile(t), "BIN_DIR="+binDir)
	if code == 0 {
		t.Errorf("apicover-check must still fail on uncovered or false-green exports:\n%s", out)
	}
	if !strings.Contains(out, "false-green") {
		t.Errorf("RED: apicover-check did not reach the enforcement report:\n%s", out)
	}
}

func TestC2864_006_OtherTargetsKeepBinDir(t *testing.T) {
	plan, code := runMake(t, "-n", "BIN_DIR="+binDirSentinel, "build")
	if code != 0 {
		t.Fatalf("make -n build exit %d:\n%s", code, plan)
	}
	if !strings.Contains(plan, binDirSentinel) {
		t.Errorf("make build must keep building into BIN_DIR:\n%s", plan)
	}
}
