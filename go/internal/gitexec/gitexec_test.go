package gitexec_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/test/fixtures"
)

func TestGit_Capture_NonzeroExit_ReturnsCodeNotError(t *testing.T) {
	fake := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git diff": {ExitCode: 1},
	}}
	g := gitexec.Git{Dir: "/wt", Exec: fake.Run}

	stdout, _, code, err := g.Capture(context.Background(), "diff", "--quiet")
	if err != nil {
		t.Fatalf("Capture err = %v, want nil (non-zero exit is not an error)", err)
	}
	if code != 1 {
		t.Errorf("exitCode = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if len(fake.Calls) != 1 || fake.Calls[0].Name != "git" || fake.Calls[0].Dir != "/wt" {
		t.Fatalf("recorded call = %+v, want one git call in /wt", fake.Calls)
	}
	if got := fake.Calls[0].Args; !reflect.DeepEqual(got, []string{"diff", "--quiet"}) {
		t.Errorf("args = %v, want [diff --quiet]", got)
	}
}

func TestGit_Output_TrimsStdoutAndNonzeroIsError(t *testing.T) {
	ok := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git rev-parse": {Stdout: "  main\n"},
	}}
	got, err := (gitexec.Git{Exec: ok.Run}).Output(context.Background(), "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatalf("Output err = %v", err)
	}
	if got != "main" {
		t.Errorf("Output = %q, want trimmed %q", got, "main")
	}

	bad := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git rev-parse": {ExitCode: 128, Stderr: "fatal: not a git repository"},
	}}
	if _, err := (gitexec.Git{Exec: bad.Run}).Output(context.Background(), "rev-parse", "HEAD"); err == nil {
		t.Error("Output must return an error on non-zero exit")
	}
}

func TestGit_Run_SuccessNilFailureErr(t *testing.T) {
	ok := &fixtures.FakeExec{}
	if err := (gitexec.Git{Exec: ok.Run}).Run(context.Background(), "add", "-A"); err != nil {
		t.Errorf("Run success = %v, want nil", err)
	}
	if got := ok.Calls[0].Args; !reflect.DeepEqual(got, []string{"add", "-A"}) {
		t.Errorf("Run dispatched git %v, want git add -A", got)
	}
	bad := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{"git add": {ExitCode: 1}}}
	if err := (gitexec.Git{Exec: bad.Run}).Run(context.Background(), "add", "-A"); err == nil {
		t.Error("Run must return an error on non-zero exit")
	}
}

func TestGit_HEAD_ReturnsTrimmedRevParse(t *testing.T) {
	fake := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git rev-parse": {Stdout: "abc123def\n"},
	}}
	head, err := (gitexec.Git{Dir: "/r", Exec: fake.Run}).HEAD(context.Background())
	if err != nil {
		t.Fatalf("HEAD err = %v", err)
	}
	if head != "abc123def" {
		t.Errorf("HEAD = %q, want abc123def", head)
	}
	if fake.Calls[0].Key != "git rev-parse" ||
		!reflect.DeepEqual(fake.Calls[0].Args, []string{"rev-parse", "HEAD"}) {
		t.Errorf("ran %v args %v, want git rev-parse HEAD", fake.Calls[0].Key, fake.Calls[0].Args)
	}
}

func TestGit_DirtyPaths_SortedWithRenameOld(t *testing.T) {
	status := " M b.go\n?? a.txt\nR  old.go -> z.go\n"
	fake := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git status": {Stdout: status},
	}}
	paths, err := (gitexec.Git{Dir: "/r", Exec: fake.Run}).DirtyPaths(context.Background())
	if err != nil {
		t.Fatalf("DirtyPaths err = %v", err)
	}
	want := []string{"a.txt", "b.go", "old.go", "z.go"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("DirtyPaths = %v, want %v", paths, want)
	}
	if got := fake.Calls[0].Args; !reflect.DeepEqual(got, []string{"status", "--porcelain", "-uall"}) {
		t.Errorf("ran git %v, want git status --porcelain -uall", got)
	}
}

func TestGit_DirtyPaths_CleanTreeReturnsEmpty(t *testing.T) {
	fake := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git status": {Stdout: ""},
	}}
	paths, err := (gitexec.Git{Exec: fake.Run}).DirtyPaths(context.Background())
	if err != nil {
		t.Fatalf("DirtyPaths err = %v", err)
	}
	if len(paths) != 0 {
		t.Errorf("clean tree DirtyPaths = %v, want empty", paths)
	}
}

func TestGit_DirtyPaths_NonzeroIsError(t *testing.T) {
	fake := &fixtures.FakeExec{Scripts: map[string]fixtures.ExecResponse{
		"git status": {ExitCode: 128, Stderr: "fatal: not a git repository"},
	}}
	if _, err := (gitexec.Git{Exec: fake.Run}).DirtyPaths(context.Background()); err == nil {
		t.Error("DirtyPaths must return an error on non-zero git status")
	}
}

func TestPorcelainPath_RenameAndPlain(t *testing.T) {
	cases := []struct{ line, path, old string }{
		{" M internal/foo.go", "internal/foo.go", ""},
		{"?? new.txt", "new.txt", ""},
		{"R  old.go -> new.go", "new.go", "old.go"},
		{"C  src.go -> copy.go", "copy.go", "src.go"},
		{"?? \"weird name.go\"", "weird name.go", ""},
		{"R  \"old name.go\" -> \"new name.go\"", "new name.go", "old name.go"},
		{"x", "", ""},
	}
	for _, c := range cases {
		if got := gitexec.PorcelainPath(c.line); got != c.path {
			t.Errorf("PorcelainPath(%q) = %q, want %q", c.line, got, c.path)
		}
		if got := gitexec.PorcelainOldPath(c.line); got != c.old {
			t.Errorf("PorcelainOldPath(%q) = %q, want %q", c.line, got, c.old)
		}
	}
}

func TestDefault_InjectsRunnerAndDir(t *testing.T) {
	g := gitexec.Default("/work")
	if g.Dir != "/work" {
		t.Errorf("Default Dir = %q, want /work", g.Dir)
	}
	if g.Exec == nil {
		t.Error("Default must inject a non-nil runner")
	}
}

func TestGit_DirtyPaths_OverridesAmbientOptionalLocks(t *testing.T) {
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	t.Setenv("GITEXEC_KEEP_ENV", "yes")
	var gotEnv []string
	run := func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		gotEnv = slices.Clone(env)
		return 0, nil
	}
	if _, err := (gitexec.Git{Dir: t.TempDir(), Exec: run}).DirtyPaths(context.Background()); err != nil {
		t.Fatalf("DirtyPaths: %v", err)
	}
	if !slices.Contains(gotEnv, "GIT_OPTIONAL_LOCKS=0") {
		t.Errorf("env lacks GIT_OPTIONAL_LOCKS=0")
	}
	if slices.Contains(gotEnv, "GIT_OPTIONAL_LOCKS=1") {
		t.Errorf("stale GIT_OPTIONAL_LOCKS=1 leaked into env")
	}
	if !slices.Contains(gotEnv, "GITEXEC_KEEP_ENV=yes") {
		t.Errorf("caller env dropped")
	}
}

func TestGit_ReadOnly_And_Isolated_DirtyPaths(t *testing.T) {
	r := gittest.Fixture(t)
	file := filepath.Join(r.Dir, "tracked.txt")
	if err := os.WriteFile(file, []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Git("add", "tracked.txt")
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(r.Dir, ".git", "index")
	before, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	got, err := gitexec.ReadOnly(r.Dir).DirtyPaths(context.Background())
	if err != nil || !slices.Equal(got, []string{"tracked.txt"}) {
		t.Fatalf("ReadOnly.DirtyPaths = %v, %v; want [tracked.txt]", got, err)
	}

	decoy := gittest.Fixture(t)
	t.Setenv("GIT_DIR", filepath.Join(decoy.Dir, ".git"))
	t.Setenv("GIT_WORK_TREE", decoy.Dir)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "decoy-index"))

	isolatedGot, err := gitexec.Isolated(r.Dir).DirtyPaths(context.Background())
	if err != nil || !slices.Equal(isolatedGot, []string{"tracked.txt"}) {
		t.Fatalf("Isolated.DirtyPaths = %v, %v; want [tracked.txt]", isolatedGot, err)
	}
	after, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Error("DirtyPaths rewrote the index under ReadOnly/Isolated")
	}
}
