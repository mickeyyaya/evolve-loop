// Package gotreeskip holds the one rule for the directories that a Go source walk skips.
package gotreeskip

import "strings"

func SkipDir(name string) bool {
	if name == "." {
		return false
	}
	return name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}
