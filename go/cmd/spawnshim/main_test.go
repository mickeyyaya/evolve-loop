package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const helperEnv = "SPAWNSHIM_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(helperEnv) == "shim" {
		main()
	}
	os.Exit(m.Run())
}

func writeScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

type shimRig struct {
	shimDir string
	realDir string
	out     string
}

func newRig(t *testing.T, realBody string) shimRig {
	t.Helper()
	rig := shimRig{shimDir: t.TempDir(), realDir: t.TempDir(), out: filepath.Join(t.TempDir(), "spawns.tsv")}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(rig.shimDir, "git")); err != nil {
		t.Fatal(err)
	}
	writeScript(t, rig.realDir, "git", realBody)
	return rig
}

func (r shimRig) invoke(t *testing.T, env []string, args ...string) (code int, stdout string) {
	t.Helper()
	cmd := exec.Command(filepath.Join(r.shimDir, "git"), args...)
	cmd.Env = append([]string{"PATH=" + r.shimDir + string(os.PathListSeparator) + r.realDir, helperEnv + "=shim"}, env...)
	var so bytes.Buffer
	cmd.Stdout = &so
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), so.String()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, so.String()
}

func readOut(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(raw)
}

func TestShim_OneGitCallUnderPackage_AddsOneCountToThatPackage(t *testing.T) {
	t.Parallel()
	rig := newRig(t, `echo "real:$*"`)
	code, stdout := rig.invoke(t, []string{"TESTRUSAGE_PKG=internal/core", "TESTRUSAGE_SPAWN_OUT=" + rig.out}, "status", "-s")
	if code != 0 || stdout != "real:status -s\n" {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
	if got := readOut(t, rig.out); got != "internal/core\tgit\n" {
		t.Fatalf("counts=%q", got)
	}
	rig.invoke(t, []string{"TESTRUSAGE_PKG=internal/core", "TESTRUSAGE_SPAWN_OUT=" + rig.out}, "log")
	if got := readOut(t, rig.out); strings.Count(got, "internal/core\tgit\n") != 2 {
		t.Fatalf("counts after second call=%q", got)
	}
}

func TestShim_FailingRealCommand_KeepsItsExitCode(t *testing.T) {
	t.Parallel()
	rig := newRig(t, `exit 7`)
	code, _ := rig.invoke(t, []string{"TESTRUSAGE_PKG=p", "TESTRUSAGE_SPAWN_OUT=" + rig.out})
	if code != 7 {
		t.Fatalf("code=%d want 7", code)
	}
	if got := readOut(t, rig.out); got != "p\tgit\n" {
		t.Fatalf("counts=%q", got)
	}
}

func TestShim_MissingPackage_RunsCommandAndWritesNothing(t *testing.T) {
	t.Parallel()
	rig := newRig(t, `echo ran`)
	code, stdout := rig.invoke(t, []string{"TESTRUSAGE_SPAWN_OUT=" + rig.out})
	if code != 0 || stdout != "ran\n" {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
	if got := readOut(t, rig.out); got != "" {
		t.Fatalf("counts=%q want none", got)
	}
}

func TestShim_MissingCountFile_RunsCommandAndWritesNothing(t *testing.T) {
	t.Parallel()
	rig := newRig(t, `echo ran`)
	code, stdout := rig.invoke(t, []string{"TESTRUSAGE_PKG=p"})
	if code != 0 || stdout != "ran\n" {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
}

func TestShim_NoRealBinary_Exits127(t *testing.T) {
	t.Parallel()
	rig := newRig(t, `echo ran`)
	if err := os.Remove(filepath.Join(rig.realDir, "git")); err != nil {
		t.Fatal(err)
	}
	code, stdout := rig.invoke(t, []string{"TESTRUSAGE_PKG=p", "TESTRUSAGE_SPAWN_OUT=" + rig.out})
	if code != exitNotFound || stdout != "" {
		t.Fatalf("code=%d stdout=%q", code, stdout)
	}
	if got := readOut(t, rig.out); got != "" {
		t.Fatalf("counts=%q want none", got)
	}
}

func TestRealBinary_SkipsSelfEmptyDirsNonExecutablesAndDirectories(t *testing.T) {
	t.Parallel()
	shimDir, noExec, withDir, good := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	selfPath := writeScript(t, shimDir, "git", "exit 0")
	if err := os.WriteFile(filepath.Join(noExec, "git"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(withDir, "git"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := writeScript(t, good, "git", "exit 0")
	self, err := os.Stat(selfPath)
	if err != nil {
		t.Fatal(err)
	}
	list := strings.Join([]string{"", filepath.Join(t.TempDir(), "absent"), shimDir, noExec, withDir, good}, string(os.PathListSeparator))
	got, err := realBinary("git", list, self)
	if err != nil || got != want {
		t.Fatalf("got=%q err=%v want=%q", got, err, want)
	}
}

func TestRealBinary_EmptyPathEntry_IsNotTheCurrentDirectory(t *testing.T) {
	cwd, good, shimDir := t.TempDir(), t.TempDir(), t.TempDir()
	writeScript(t, cwd, "git", "exit 0")
	want := writeScript(t, good, "git", "exit 0")
	selfPath := writeScript(t, shimDir, "git", "exit 0")
	self, err := os.Stat(selfPath)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(origin); err != nil {
			t.Error(err)
		}
	})
	list := strings.Join([]string{"", good}, string(os.PathListSeparator))
	got, err := realBinary("git", list, self)
	if err != nil || got != want {
		t.Fatalf("got=%q err=%v want=%q", got, err, want)
	}
}

func TestRealBinary_NotFound_ReturnsSentinel(t *testing.T) {
	t.Parallel()
	self, err := os.Stat(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := realBinary("git", t.TempDir(), self); !errors.Is(err, ErrRealBinaryNotFound) {
		t.Fatalf("err=%v", err)
	}
}

func TestRecordSpawn_AppendsOneLinePerCall(t *testing.T) {
	out := filepath.Join(t.TempDir(), "spawns.tsv")
	environ := []string{pkgEnv + "=cmd/x", outEnv + "=" + out}
	recordSpawn("git", environ)
	recordSpawn("go", environ)
	if got := readOut(t, out); got != "cmd/x\tgit\ncmd/x\tgo\n" {
		t.Fatalf("counts=%q", got)
	}
}

func TestLookupEnv_ReturnsExactKeyValueOrEmpty(t *testing.T) {
	t.Parallel()
	environ := []string{"XPATH=/wrong", "PATH=/a:/b", "EMPTY="}
	if got := lookupEnv(environ, "PATH"); got != "/a:/b" {
		t.Fatalf("PATH=%q", got)
	}
	if got := lookupEnv(environ, "EMPTY"); got != "" {
		t.Fatalf("EMPTY=%q", got)
	}
	if got := lookupEnv(environ, "MISSING"); got != "" {
		t.Fatalf("MISSING=%q", got)
	}
}

func TestRecordSpawn_MissingPackageOrFile_WritesNothing(t *testing.T) {
	out := filepath.Join(t.TempDir(), "spawns.tsv")
	recordSpawn("git", []string{pkgEnv + "=", outEnv + "=" + out})
	recordSpawn("git", []string{pkgEnv + "=p", outEnv + "="})
	if got := readOut(t, out); got != "" {
		t.Fatalf("counts=%q", got)
	}
}

func TestRecordSpawn_UnopenableCountFile_IsIgnored(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent-dir")
	recordSpawn("go", []string{pkgEnv + "=p", outEnv + "=" + filepath.Join(missing, "spawns.tsv")})
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat err=%v want not-exist", err)
	}
}

func TestRun_ExecutableLookupFailure_Exits127(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	executablePath = func() (string, error) { return "", errors.New("no exe") }
	var se bytes.Buffer
	if code := run([]string{"git"}, []string{}, &se); code != exitNotFound || !strings.Contains(se.String(), "no exe") {
		t.Fatalf("code=%d stderr=%q", code, se.String())
	}
}

func TestRun_ExecutableStatFailure_Exits127(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	executablePath = func() (string, error) { return filepath.Join(t.TempDir(), "gone"), nil }
	var se bytes.Buffer
	if code := run([]string{"git"}, []string{}, &se); code != exitNotFound || se.Len() == 0 {
		t.Fatalf("code=%d stderr=%q", code, se.String())
	}
}

func TestRun_ExecFailure_ReportsAndExits127(t *testing.T) {
	realDir := t.TempDir()
	out := filepath.Join(t.TempDir(), "spawns.tsv")
	writeScript(t, realDir, "go", "exit 0")
	old := execProcess
	t.Cleanup(func() { execProcess = old })
	var gotPath string
	var gotArgv, gotEnv []string
	execProcess = func(path string, argv []string, env []string) error {
		gotPath, gotArgv, gotEnv = path, argv, env
		return errors.New("exec boom")
	}
	environ := []string{"PATH=" + realDir, pkgEnv + "=cmd/x", outEnv + "=" + out}
	var se bytes.Buffer
	code := run([]string{"/x/go", "build", "./..."}, environ, &se)
	if code != exitNotFound || !strings.Contains(se.String(), "exec boom") {
		t.Fatalf("code=%d stderr=%q", code, se.String())
	}
	if gotPath != filepath.Join(realDir, "go") || strings.Join(gotArgv, " ") != "go build ./..." {
		t.Fatalf("path=%q argv=%v", gotPath, gotArgv)
	}
	if strings.Join(gotEnv, "\n") != strings.Join(environ, "\n") {
		t.Fatalf("env=%v want the explicit environ", gotEnv)
	}
	if got := readOut(t, out); got != "cmd/x\tgo\n" {
		t.Fatalf("counts=%q", got)
	}
}

func TestRun_NoRealBinaryOnPath_ReportsSentinelText(t *testing.T) {
	var se bytes.Buffer
	if code := run([]string{"/x/go"}, []string{"PATH=" + t.TempDir()}, &se); code != exitNotFound || !strings.Contains(se.String(), "go") {
		t.Fatalf("code=%d stderr=%q", code, se.String())
	}
}

func TestMain_UsesProcessArgsAndExits(t *testing.T) {
	realDir := t.TempDir()
	writeScript(t, realDir, "git", "exit 0")
	t.Setenv("PATH", realDir)
	t.Setenv(pkgEnv, "")
	t.Setenv(outEnv, "")
	oldExit, oldExec, oldArgs := exitProcess, execProcess, os.Args
	t.Cleanup(func() { exitProcess, execProcess, os.Args = oldExit, oldExec, oldArgs })
	got := -1
	exitProcess = func(code int) { got = code }
	var gotEnv []string
	execProcess = func(path string, argv []string, env []string) error {
		gotEnv = env
		return errors.New("exec boom")
	}
	os.Args = []string{"git"}
	main()
	if got != exitNotFound {
		t.Fatalf("exit=%d want %d", got, exitNotFound)
	}
	if lookupEnv(gotEnv, "PATH") != realDir {
		t.Fatalf("main did not pass the process environment: %v", gotEnv)
	}
}
