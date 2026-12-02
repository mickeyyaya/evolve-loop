package modulefile

import "testing"

func TestChangesEveryPackage_OnlyTheModuleFilesAndTheVendorTreeChangeEachBuild(t *testing.T) {
	t.Parallel()
	for rel, want := range map[string]bool{
		"go.mod":               true,
		"go.sum":               true,
		"vendor/modules.txt":   true,
		"vendor/x/y.go":        true,
		"Makefile":             false,
		"internal/a/a.go":      false,
		"internal/a/go.mod":    false,
		"internal/vendor/x.go": false,
		"vendored/x.go":        false,
		"":                     false,
	} {
		if got := ChangesEveryPackage(rel); got != want {
			t.Errorf("ChangesEveryPackage(%q) = %v, want %v", rel, got, want)
		}
	}
}
