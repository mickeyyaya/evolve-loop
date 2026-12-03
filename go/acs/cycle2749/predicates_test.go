//go:build acs

package cycle2749

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	guardPackage = "./internal/repocontract"
	guardRoot    = "-ignoredgofiles.root="
	armTestFile  = "foo_arm_test.go"
)

var (
	guardPassed = regexp.MustCompile(`--- PASS: Test\w*IgnoredGoFiles`)
	guardFailed = regexp.MustCompile(`--- FAIL: Test\w*IgnoredGoFiles`)
	guardListed = regexp.MustCompile(`(?m)^Test\w*IgnoredGoFiles`)
)

func writeFixtureModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files["go.mod"] = "module fixture\n\ngo 1.23\n"
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runGuard(t *testing.T, extraArgs ...string) (output string, code int) {
	t.Helper()
	args := append([]string{"test", "-count=1", "-v", "-run", "IgnoredGoFiles", guardPackage}, extraArgs...)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	return stdout + stderr, code
}

func TestC2749_001_FixtureWithUntaggedArchSuffixedFilesFailsTheGuard(t *testing.T) {
	fixture := writeFixtureModule(t, map[string]string{
		"foo.go":            "package foo\n",
		armTestFile:         "package foo\n\nimport \"testing\"\n\nfunc TestArm(t *testing.T) {}\n",
		"foo_s390x_test.go": "package foo\n\nimport \"testing\"\n\nfunc TestS390x(t *testing.T) {}\n",
		"bar_wasm.go":       "//go:build wasm\n\npackage foo\n",
	})
	output, code := runGuard(t, "-args", guardRoot+fixture)
	if code == 0 {
		t.Errorf("guard passed on a fixture holding untagged %s:\n%s", armTestFile, output)
	}
	if !guardFailed.MatchString(output) {
		t.Fatalf("no IgnoredGoFiles guard test failed on the fixture; output:\n%s", output)
	}
	for _, offender := range []string{armTestFile, "foo_s390x_test.go"} {
		if !strings.Contains(output, offender) {
			t.Errorf("guard failure does not name the offender %s:\n%s", offender, output)
		}
	}
	if strings.Contains(output, "bar_wasm.go") {
		t.Errorf("guard names the tagged file bar_wasm.go as an offender:\n%s", output)
	}
}

func TestC2749_002_FixtureWhoseIgnoredFilesAllCarryABuildLinePassesTheGuard(t *testing.T) {
	fixture := writeFixtureModule(t, map[string]string{
		"foo.go":       "package foo\n",
		armTestFile:    "//go:build arm\n\npackage foo\n\nimport \"testing\"\n\nfunc TestArm(t *testing.T) {}\n",
		"foo_wasm.go":  "//go:build wasm\n\npackage foo\n",
		"generator.go": "//go:build ignore\n\npackage main\n\nfunc main() {}\n",
	})
	output, code := runGuard(t, "-args", guardRoot+fixture)
	if code != 0 || guardFailed.MatchString(output) {
		t.Fatalf("guard failed a fixture whose ignored files all carry a build line (exit %d):\n%s", code, output)
	}
	if !guardPassed.MatchString(output) {
		t.Errorf("no IgnoredGoFiles guard test ran and passed; output:\n%s", output)
	}
}

func TestC2749_003_TheRealTreePassesTheGuardWithItsAllowlistedLinuxFiles(t *testing.T) {
	output, code := runGuard(t)
	if code != 0 || guardFailed.MatchString(output) {
		t.Fatalf("guard failed on the real tree (exit %d):\n%s", code, output)
	}
	if !guardPassed.MatchString(output) {
		t.Fatalf("no IgnoredGoFiles guard test ran and passed on the real tree; output:\n%s", output)
	}
	allowlisted := []string{"cmd_loop_detach_sid_linux_test.go", "term_linux.go"}
	packageDir := filepath.Join(acsassert.GoModuleDir(t), "internal", "repocontract")
	var holders int
	err := filepath.WalkDir(packageDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if slices.ContainsFunc(allowlisted, func(name string) bool { return !strings.Contains(string(body), name) }) {
			return nil
		}
		holders++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if holders == 0 {
		t.Errorf("no file under %s names both allowlisted Linux-only files %v", packageDir, allowlisted)
	}
}

func TestC2749_004_TheRepoContractPackTheCommitGateRunsContainsTheGuardTest(t *testing.T) {
	covered := slices.ContainsFunc(repocontract.Packages(), func(pattern string) bool {
		return pattern == guardPackage || pattern == guardPackage+"/..."
	})
	if !covered {
		t.Fatalf("repocontract.Packages() does not cover %s: %v", guardPackage, repocontract.Packages())
	}
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-list", "IgnoredGoFiles", guardPackage)
	if code != 0 {
		t.Fatalf("go test -list exited %d:\n%s%s", code, stdout, stderr)
	}
	if !guardListed.MatchString(stdout) {
		t.Errorf("package %s lists no Test*IgnoredGoFiles test, so the pack never runs the guard:\n%s", guardPackage, stdout)
	}
}
