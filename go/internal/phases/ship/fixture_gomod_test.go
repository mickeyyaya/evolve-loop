package ship

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var fixtureGoLine = regexp.MustCompile(`\\n\\ngo \d`)

func TestFixtureGoMod_DeclaresTheRepoGoFloor(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	floor := ""
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(line, "go "); ok {
			floor = strings.TrimSpace(v)
		}
	}
	if floor == "" {
		t.Fatal("go/go.mod has no go line")
	}

	if got, want := fixtureGoMod("example.com/m"), "module example.com/m\n\ngo "+floor+"\n"; got != want {
		t.Fatalf("fixtureGoMod declares %q, want the repo floor go %s: a fixture above the floor fails on the oldest CI toolchain under GOTOOLCHAIN=local", got, floor)
	}
}

func TestFixtureGoMod_IsTheOnlyFixtureGoLineInThePackageTests(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var sites []string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if fixtureGoLine.MatchString(line) {
				sites = append(sites, f+":"+strconv.Itoa(i+1))
			}
		}
	}
	if len(sites) != 1 || !strings.HasPrefix(sites[0], "repocontract_test.go:") {
		t.Fatalf("fixture go.mod lines outside fixtureGoMod: %v; write every fixture go.mod through fixtureGoMod", sites)
	}
}
