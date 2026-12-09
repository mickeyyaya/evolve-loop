//go:build acs

package cycle2869

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	regionBegin = "<!-- GENERATED:signal-codes BEGIN — do not edit by hand; run `evolve signals codes generate` -->"
	regionEnd   = "<!-- GENERATED:signal-codes END -->"
	exitStale   = 2
)

var (
	builtBinary string
	buildOnce   sync.Once
	buildErr    string
	binaryDir   string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binaryDir != "" {
		os.RemoveAll(binaryDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2869-evolve-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		binaryDir = dir
		out := filepath.Join(dir, "evolve")
		moduleDir, err := acsassert.ModuleDir(".")
		if err != nil {
			buildErr = err.Error()
			return
		}
		stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", moduleDir, "build", "-o", out, "./cmd/evolve")
		if code != 0 || err != nil {
			buildErr = "go build ./cmd/evolve exited " + strconv.Itoa(code) + ": " + stdout + stderr
			return
		}
		builtBinary = out
	})
	if buildErr != "" {
		t.Fatalf("cannot build the evolve binary: %s", buildErr)
	}
	return builtBinary
}

func signalDocPath(root string) string {
	return filepath.Join(root, "docs", "architecture", "signal-codes.md")
}

func writeSignalDoc(t *testing.T, root, region string) string {
	t.Helper()
	path := signalDocPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# Codes\n\n" + regionBegin + "\n\n" + region + regionEnd + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func isolatedEnv(t *testing.T, wrongProjectRoot string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("EVOLVE_WORKTREE_ROOT", "")
	t.Setenv("EVOLVE_PROJECT_ROOT", wrongProjectRoot)
}

func runSignalsCodes(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(dir, evolveBinary(t), append([]string{"signals", "codes"}, args...)...)
	if code == -1 {
		t.Fatalf("evolve signals codes %s did not launch: %v", strings.Join(args, " "), err)
	}
	return stdout, stderr, code
}

func generateDocUnder(t *testing.T, root string) {
	t.Helper()
	stdout, stderr, code := runSignalsCodes(t, t.TempDir(), "generate", "--project-root", root)
	if code != 0 {
		t.Fatalf("setup: generate --project-root %s exited %d: %s%s", root, code, stdout, stderr)
	}
}

func TestC2869_001_GenerateWritesTheDocUnderProjectRootFlagNotTheEnvRoot(t *testing.T) {
	flagRoot := t.TempDir()
	wrongEnvRoot := t.TempDir()
	writeSignalDoc(t, flagRoot, "stale\n")
	wrongDoc := writeSignalDoc(t, wrongEnvRoot, "wrong-root-untouched\n")
	isolatedEnv(t, wrongEnvRoot)
	stdout, stderr, code := runSignalsCodes(t, t.TempDir(), "generate", "--project-root", flagRoot)
	if code != 0 {
		t.Fatalf("generate --project-root %s exited %d: %s%s", flagRoot, code, stdout, stderr)
	}
	flagDoc, err := os.ReadFile(signalDocPath(flagRoot))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(flagDoc), "\nstale\n") || !strings.Contains(string(flagDoc), "| Code | Meaning |") {
		t.Errorf("the doc under --project-root was not regenerated:\n%.400s", flagDoc)
	}
	if _, stderr, code = runSignalsCodes(t, t.TempDir(), "check", "--project-root", flagRoot); code != 0 {
		t.Errorf("the regenerated doc under --project-root must check in sync: exit %d: %s", code, stderr)
	}
	untouched, err := os.ReadFile(wrongDoc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(untouched), "wrong-root-untouched") {
		t.Errorf("generate wrote the doc under the wrong EVOLVE_PROJECT_ROOT instead of --project-root:\n%.400s", untouched)
	}
}

func TestC2869_002_CheckAcceptsProjectRootFlagAndSeesDriftThere(t *testing.T) {
	flagRoot := t.TempDir()
	wrongEnvRoot := t.TempDir()
	writeSignalDoc(t, flagRoot, "stale\n")
	writeSignalDoc(t, wrongEnvRoot, "stale\n")
	isolatedEnv(t, wrongEnvRoot)
	generateDocUnder(t, flagRoot)
	stdout, stderr, code := runSignalsCodes(t, t.TempDir(), "check", "--project-root", flagRoot)
	if code != 0 || !strings.Contains(stdout, "in sync") {
		t.Fatalf("check --project-root %s on an in-sync doc: exit %d: %s%s", flagRoot, code, stdout, stderr)
	}
	writeSignalDoc(t, flagRoot, "stale\n")
	_, stderr, code = runSignalsCodes(t, t.TempDir(), "--project-root", flagRoot, "check")
	if code != exitStale || !strings.Contains(stderr, signalDocPath(flagRoot)) {
		t.Errorf("check with the flag before the verb must read %s and exit %d on drift: exit %d: %s", signalDocPath(flagRoot), exitStale, code, stderr)
	}
}

func TestC2869_003_WrongEnvProjectRootIsIgnoredWhenTheFlagNamesAnotherRoot(t *testing.T) {
	goodEnvRoot := t.TempDir()
	flagRootWithoutDoc := t.TempDir()
	writeSignalDoc(t, goodEnvRoot, "stale\n")
	isolatedEnv(t, goodEnvRoot)
	generateDocUnder(t, goodEnvRoot)
	_, stderr, code := runSignalsCodes(t, goodEnvRoot, "check", "--project-root", flagRootWithoutDoc)
	if code != 1 || !strings.Contains(stderr, signalDocPath(flagRootWithoutDoc)) {
		t.Errorf("the flag root has no doc; the verb must fail naming %s and must not fall back to the env root: exit %d: %s", signalDocPath(flagRootWithoutDoc), code, stderr)
	}
}

func TestC2869_004_WrongEnvProjectRootIsIgnoredWithoutTheFlag(t *testing.T) {
	repo := gittest.Fixture(t)
	writeSignalDoc(t, repo.Dir, "stale\n")
	subDir := filepath.Join(repo.Dir, "go", "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrongEnvRoot := t.TempDir()
	isolatedEnv(t, wrongEnvRoot)
	generateDocUnder(t, repo.Dir)
	stdout, stderr, code := runSignalsCodes(t, subDir, "check")
	if code != 0 || !strings.Contains(stdout, "in sync") {
		t.Errorf("with no flag the verb must resolve the repo root and ignore EVOLVE_PROJECT_ROOT=%s: exit %d: %s%s", wrongEnvRoot, code, stdout, stderr)
	}
}

func TestC2869_005_SignalDocRootSourceReadsNoProjectRootEnv(t *testing.T) {
	root := acsassert.RepoRoot(t)
	acsassert.FileNotContains(t, filepath.Join(root, "go", "cmd", "evolve", "cmd_signals.go"), "EVOLVE_PROJECT_ROOT")
}
