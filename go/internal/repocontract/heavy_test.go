package repocontract

import (
	"slices"
	"strings"
	"testing"
)

func TestHeavyPackage_IsExactlyTheThreeHeavyPackages(t *testing.T) {
	t.Parallel()
	for _, pkg := range []string{"./cmd/evolve", "./internal/bridge", "./internal/core"} {
		if !HeavyPackage(pkg) {
			t.Errorf("%s is heavy", pkg)
		}
	}
	for _, pkg := range []string{"", "./internal/guards", "./internal/core/sub", "./internal/corex", "./cmd/evolve/...", "internal/core"} {
		if HeavyPackage(pkg) {
			t.Errorf("%q is not heavy", pkg)
		}
	}
}

func TestHeavyPackage_NoWholePackagePatternIsHeavyAndEachHeavyPackageHasATreeReadingTest(t *testing.T) {
	t.Parallel()
	for _, pattern := range Packages() {
		if HeavyPackage(strings.TrimSuffix(pattern, "/...")) {
			t.Errorf("the whole-package pattern %s names a heavy package, so the fast tier would run it", pattern)
		}
	}
	selected := map[string]bool{}
	for _, selection := range TreeReadingTests() {
		selected[selection.Package] = true
	}
	heavy := 0
	for pkg := range selected {
		if HeavyPackage(pkg) {
			heavy++
		}
	}
	if heavy != 3 {
		t.Fatalf("each of the three heavy packages holds a tree-reading selection; found %d in %v", heavy, slices.Sorted(func(yield func(string) bool) {
			for pkg := range selected {
				if !yield(pkg) {
					return
				}
			}
		}))
	}
}
