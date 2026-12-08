package repocontract

import "slices"

var heavyPackages = []string{"./cmd/evolve", "./internal/bridge", "./internal/core"}

func HeavyPackage(pkg string) bool {
	return slices.Contains(heavyPackages, pkg)
}
