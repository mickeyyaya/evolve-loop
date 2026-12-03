package testtelemetry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeys_AreTheNamesTheCIJobExportsAndTheAllowlistPermits(t *testing.T) {
	t.Parallel()
	workflow := readRepoFile(t, ".github", "workflows", "go.yml")
	allowlist := readRepoFile(t, "go", "acs", "regression", "envtaint", "antirename.go")
	for _, key := range []string{PackageEnv, SpawnOutEnv} {
		if !strings.Contains(allowlist, `"`+key+`"`) {
			t.Errorf("envtaint allowlist does not permit %s", key)
		}
	}
	if !strings.Contains(workflow, SpawnOutEnv+":") {
		t.Errorf("go.yml does not export %s", SpawnOutEnv)
	}
}

func TestKeys_AreDistinctAndNotEmpty(t *testing.T) {
	t.Parallel()
	if PackageEnv == "" || SpawnOutEnv == "" || PackageEnv == SpawnOutEnv {
		t.Fatalf("keys must be distinct and not empty: %q %q", PackageEnv, SpawnOutEnv)
	}
}

func readRepoFile(t *testing.T, parts ...string) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(append([]string{root}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
