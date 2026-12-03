package evalqualitycheck

import "testing"

const shadowSrc = `//go:build acs

package cycle9999

import (
	"os/exec"
	"testing"
)

const sweepPkg = "./..."

func run(pkg string) { _ = exec.Command("go", "test", pkg).Run() }

func TestShadow_LocalDefine(t *testing.T) {
	sweepPkg := "./internal/x"
	run(sweepPkg)
	_ = exec.Command("go", "test", sweepPkg).Run()
}

func TestShadow_Param(t *testing.T) {
	f := func(sweepPkg string) { _ = exec.Command("go", "test", sweepPkg).Run() }
	f("./internal/x")
}

func TestShadow_VarDecl(t *testing.T) {
	var sweepPkg = "./internal/x"
	_ = exec.Command("go", "test", sweepPkg).Run()
}

func TestShadow_Range(t *testing.T) {
	for _, sweepPkg := range []string{"./internal/x"} {
		_ = exec.Command("go", "test", sweepPkg).Run()
	}
}

func TestShadow_RangeKeyOnly(t *testing.T) {
	for sweepPkg := range []string{"./internal/x"} {
		_ = exec.Command("go", "test", string(rune(sweepPkg))).Run()
	}
}

func shadowNamedResult() (sweepPkg string) {
	sweepPkg = "./internal/x"
	_ = exec.Command("go", "test", sweepPkg).Run()
	return sweepPkg
}

func shadowHelper(sweepPkg string) { _ = exec.Command("go", "test", sweepPkg).Run() }

func TestShadow_PackageConstStillResolved(t *testing.T) {
	_ = exec.Command("go", "test", sweepPkg).Run()
}
`

func TestLintFlaky_LocalShadowingPackageConst_NotResolved(t *testing.T) {
	t.Parallel()
	fs := lintDir(t, shadowSrc)
	for _, fn := range []string{"TestShadow_LocalDefine", "TestShadow_Param", "TestShadow_VarDecl", "TestShadow_Range", "TestShadow_RangeKeyOnly", "shadowHelper", "shadowNamedResult"} {
		if f, ok := findingFor(fs, fn, "./..."); ok {
			t.Errorf("%s: a local shadowing the const must not take the const value; got %+v", fn, f)
		}
	}
	if _, ok := findingFor(fs, "TestShadow_PackageConstStillResolved", "./..."); !ok {
		t.Errorf("an unshadowed package const must still resolve; got %+v", fs)
	}
}
