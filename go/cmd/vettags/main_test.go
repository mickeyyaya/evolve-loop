package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain_ListsDerivedTagSetsAndExitsZero(t *testing.T) {
	root := t.TempDir()
	for rel, body := range map[string]string{
		"go.mod":            "module m\n\ngo 1.23\n",
		"pkg/a.go":          "package pkg\n",
		"pkg/alpha_test.go": "//go:build alpha\n\npackage pkg\nimport \"testing\"\nfunc TestAlpha(t *testing.T) {}\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pipeRead, pipeWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	code := -1
	oldExit, oldArgs, oldOut := exitProcess, os.Args, os.Stdout
	t.Cleanup(func() { exitProcess, os.Args, os.Stdout = oldExit, oldArgs, oldOut })
	exitProcess = func(c int) { code = c }
	os.Args = []string{"vettags", "-dir", root, "-list"}
	os.Stdout = pipeWrite

	main()

	os.Stdout = oldOut
	pipeWrite.Close()
	out, err := io.ReadAll(pipeRead)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 || strings.TrimSpace(string(out)) != "alpha" {
		t.Fatalf("main exited %d with %q; want 0 and alpha", code, out)
	}
}
