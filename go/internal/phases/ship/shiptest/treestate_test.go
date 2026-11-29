package shiptest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"slices"
	"strings"
	"testing"
)

type faultTB struct {
	testing.TB
}

func (faultTB) Helper() {}

func (faultTB) Fatalf(format string, _ ...any) { panic(format) }

func TestShiptestFixture_UsesTreestate(t *testing.T) {
	t.Parallel()
	var gotName, gotDir string
	var gotArgs, gotEnv []string
	run := func(_ context.Context, name, dir string, args, env []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
		gotName, gotDir, gotArgs, gotEnv = name, dir, args, env
		_, _ = io.WriteString(stdout, "scripted diff\n")
		return 1, nil
	}

	got := treeStateSHAWith(t, run, "/repo")

	sum := sha256.Sum256([]byte("scripted diff\n"))
	if want := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("digest = %s, want %s: the fixture must hash the untrimmed treestate diff and tolerate exit 1", got, want)
	}
	if gotName != "git" || gotDir != "/repo" || !slices.Equal(gotArgs, []string{"diff", "HEAD"}) {
		t.Errorf("ran %s %q in %q, want git diff HEAD in /repo", gotName, gotArgs, gotDir)
	}
	if !slices.Equal(gotEnv, FilteredEnv()) {
		t.Errorf("env = %q, want the filtered fixture env", gotEnv)
	}
}

func TestTreeStateSHAWith_FailsTheTestOnAGitFault(t *testing.T) {
	t.Parallel()
	run := func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
		return 128, nil
	}
	defer func() {
		msg, _ := recover().(string)
		if !strings.Contains(msg, "tree state") {
			t.Errorf("recovered %q, want the fixture fatal naming the tree state", msg)
		}
	}()

	treeStateSHAWith(faultTB{TB: t}, run, "/repo")

	t.Error("a git fault must stop the test")
}
