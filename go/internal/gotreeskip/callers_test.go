package gotreeskip

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var walkerPackages = []string{"rawgitratchet", "sizeratchet", "coversplit", "emptytests", "testrefs", "testaudit", "testdup"}

func TestWalkers_HoldNoPrivateCopyOfTheSkipRule(t *testing.T) {
	t.Parallel()
	for _, pkg := range walkerPackages {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no sources for %s: %v", pkg, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(src), `"vendor"`) {
				t.Errorf("%s names vendor itself; call gotreeskip.SkipDir", file)
			}
		}
	}
}
