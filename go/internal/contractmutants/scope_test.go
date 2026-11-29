package contractmutants

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	harnessPackage  = "./internal/contractmutants"
	evolveTestsGlob = "../../cmd/evolve/*_test.go"
	nestedOverlay   = `"-overlay`
)

func usesNestedOverlay(body string) bool {
	return strings.Contains(body, nestedOverlay)
}

func TestUsesNestedOverlay_SeesTheSeparateAndTheJoinedForm(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		`args := []string{"-overlay", path}`:   true,
		`args := []string{"-overlay=" + path}`: true,
		`args := []string{"-run", name}`:       false,
	}

	for body, want := range cases {
		if got := usesNestedOverlay(body); got != want {
			t.Errorf("usesNestedOverlay(%q) = %v, want %v", body, got, want)
		}
	}
}

func TestCmdEvolveTests_StartNoNestedGoTestOfThePackage(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(evolveTestsGlob)
	if err != nil || len(files) == 0 {
		t.Fatalf("glob %s: %d files, err %v", evolveTestsGlob, len(files), err)
	}

	for _, file := range files {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if usesNestedOverlay(string(body)) {
			t.Errorf("%s runs go test with an overlay on cmd/evolve: move that harness into %s", file, harnessPackage)
		}
	}
}
