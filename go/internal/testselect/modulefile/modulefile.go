// Package modulefile names the paths of the Go module that change the build of every package.
// See docs/architecture/packages/internal-testselect-modulefile.md.
package modulefile

import "strings"

func ChangesEveryPackage(rel string) bool {
	return rel == "go.mod" || rel == "go.sum" || strings.HasPrefix(rel, "vendor/")
}
