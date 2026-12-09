package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSignalsDocFixture(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "docs", "architecture", "signal-codes.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# Codes\n\n" + signalCodesBegin + "\n\nstale\n" + signalCodesEnd + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSignalsCodesProjectRootFlagWinsOverEnv(t *testing.T) {
	flagRoot, wrongRoot := t.TempDir(), t.TempDir()
	flagDoc := writeSignalsDocFixture(t, flagRoot)
	wrongDoc := writeSignalsDocFixture(t, wrongRoot)
	t.Setenv("EVOLVE_PROJECT_ROOT", wrongRoot)
	var out, errb bytes.Buffer
	if rc := runSignals([]string{"codes", "generate", "--project-root", flagRoot}, nil, &out, &errb); rc != 0 {
		t.Fatalf("generate rc=%d %s", rc, errb.String())
	}
	got, _ := os.ReadFile(flagDoc)
	if strings.Contains(string(got), "\nstale\n") {
		t.Errorf("flag doc not regenerated")
	}
	other, _ := os.ReadFile(wrongDoc)
	if !strings.Contains(string(other), "\nstale\n") {
		t.Errorf("env root doc was touched")
	}
}

func TestSignalsCodesProjectRootMissingValueIsUsage(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"codes", "check", "--project-root"}, {"codes", "--project-root", t.TempDir()}} {
		var out, errb bytes.Buffer
		if rc := runSignals(args, nil, &out, &errb); rc != 10 || !strings.Contains(errb.String(), "usage:") {
			t.Errorf("%v rc=%d %s", args, rc, errb.String())
		}
	}
}

func TestSignalDocRootFallsBackToCwdOutsideGit(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	prev, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(prev) })
	got, err := filepath.EvalSymlinks(signalDocRoot(""))
	if err != nil || got != dir {
		t.Errorf("got %q want %q (%v)", got, dir, err)
	}
	if signalDocRoot("/x") != "/x" {
		t.Errorf("explicit root not returned")
	}
}
