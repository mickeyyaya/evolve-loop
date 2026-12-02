package ship

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPlaneOfMainResolvesTheDeclaredLocalPlaneWithTheDefaultResolver(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	policyJSON := []byte(`{"integration":{"main_source":"local"}}`)
	if err := os.WriteFile(filepath.Join(evolveDir, "policy.json"), policyJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	opts := &Options{ProjectRoot: root}

	plane, err := opts.planeOfMain(context.Background())

	if err != nil {
		t.Fatalf("planeOfMain: %v", err)
	}
	if plane != root {
		t.Errorf("plane = %q; want the project root %q the policy declares as local main", plane, root)
	}
}

func TestSamePathComparesAPlaneThatDoesNotExistByItsCleanedPath(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "absent", "plane")

	dotted := missing + string(filepath.Separator) + ".." + string(filepath.Separator) + "plane"
	if !samePath(missing, dotted) {
		t.Errorf("samePath: %q and its dotted spelling %q name one plane", missing, dotted)
	}
	if samePath(missing, filepath.Join(missing, "other")) {
		t.Errorf("samePath: %q and a child path are two planes", missing)
	}
	if got := resolvedPath(dotted); got != missing {
		t.Errorf("resolvedPath = %q, want the cleaned %q", got, missing)
	}
}

func TestPlaneOfMainRefusesAProjectThatDeclaresNoLocalMainWithTheDefaultResolver(t *testing.T) {
	t.Parallel()
	opts := &Options{ProjectRoot: t.TempDir()}

	plane, err := opts.planeOfMain(context.Background())

	if err == nil {
		t.Fatalf("planeOfMain = %q with no error; want a refusal for a github main", plane)
	}
	if plane != "" {
		t.Errorf("plane = %q; want none on a refusal", plane)
	}
}
