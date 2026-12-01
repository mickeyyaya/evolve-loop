package guards

import "testing"

func TestProtectedSurface_ListsTheTreeIdentityDecider(t *testing.T) {
	for _, p := range []string{
		"go/internal/treeidentity/prove.go",
		"go/internal/treeidentity/scope.go",
		"go/internal/treeidentity/classify.go",
		"/wt/go/internal/treeidentity/prove_test.go",
	} {
		if !IsProtectedSurface(p) {
			t.Errorf("%s must be protected: a lane that edits the decider could make the skip of the composed re-check say yes", p)
		}
	}
	for _, p := range []string{
		"go/internal/treeidentityx/other.go",
		"go/internal/treefence/fence.go",
	} {
		if IsProtectedSurface(p) {
			t.Errorf("%s must stay ordinary cycle territory: the row names the treeidentity directory only", p)
		}
	}
}
