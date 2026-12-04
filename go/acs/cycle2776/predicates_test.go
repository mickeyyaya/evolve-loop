//go:build acs

package cycle2776

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	gccmdPackage  = "./internal/cli/gccmd"
	dryRunTest    = "TestGCSockets_ADryRunNamesADeadSocketAndLeavesItInPlace"
	siblingDeadPN = 99999998
)

func plantSiblingRegistry(t *testing.T) (siblingSocket string) {
	t.Helper()
	tmp := t.TempDir()
	siblingDir := filepath.Join(tmp, "sibling-binary", "tmux-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(siblingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	siblingSocket = filepath.Join(siblingDir, "evolve-bridge-p"+strconv.Itoa(siblingDeadPN))
	if err := os.WriteFile(siblingSocket, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(tmp, "evolve-test-socket-dirs")
	if err := os.MkdirAll(registry, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(registry, "sibling"), []byte(siblingDir), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	return siblingSocket
}

func runDryRunTest(t *testing.T, count int) (output string, code int) {
	t.Helper()
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t),
		"go", "test", "-v", "-count="+strconv.Itoa(count), "-run", "^"+dryRunTest+"$", gccmdPackage)
	return stdout + stderr, code
}

func TestC2776_001_TheDryRunSurvivesASiblingBinarysDeadSocketInTheSharedRegistry(t *testing.T) {
	sibling := plantSiblingRegistry(t)

	output, code := runDryRunTest(t, 1)

	if code != 0 {
		t.Fatalf("RED: the dry-run test fails when a sibling test binary has registered a socket dir holding a dead per-run socket (exit %d)\n%s", code, acsassert.OutputTail(output, 25))
	}
	if !strings.Contains(output, "--- PASS: "+dryRunTest) {
		t.Fatalf("the dry-run test did not run and pass:\n%s", acsassert.OutputTail(output, 25))
	}
	if !acsassert.PathExists(sibling) {
		t.Errorf("the sibling binary's socket %s was touched by a dry run", sibling)
	}
}

func TestC2776_002_TheDryRunPasses200Of200UnderTheSiblingRegistry(t *testing.T) {
	plantSiblingRegistry(t)
	const runs = 200

	output, code := runDryRunTest(t, runs)

	passed := strings.Count(output, "--- PASS: "+dryRunTest)
	if code != 0 || passed != runs {
		t.Fatalf("RED: %d of %d runs passed (exit %d)\n%s", passed, runs, code, acsassert.OutputTail(output, 25))
	}
}

func TestC2776_003_TheDryRunStillNamesItsOwnDeadSocketWhenNoSiblingExists(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	output, code := runDryRunTest(t, 1)

	if code != 0 || !strings.Contains(output, "--- PASS: "+dryRunTest) {
		t.Fatalf("the dry-run test fails with an empty registry (exit %d)\n%s", code, acsassert.OutputTail(output, 25))
	}
}
