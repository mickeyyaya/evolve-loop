package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const localCodePolicy = `{"integration":{"main_source":"local"},"code_index":{"trail_bin":"/abs/trail","index_dir":"/abs/index"}}`

func localCodePolicyRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeCodePolicy(t, root, localCodePolicy)
	return root
}

var localRefresh = []string{
	"git rev-parse --show-toplevel",
	"git status --porcelain --untracked-files=normal",
	"git rev-parse HEAD main",
	"git rev-list --count HEAD..main",
	"git checkout --quiet --detach main",
	"/abs/trail build -- /abs/index",
}

func TestCodeRefresh_AtLocalMovesTheIndexToTheLocalMainWithNoFetch(t *testing.T) {
	t.Parallel()
	rr := &refreshRunner{}

	rc, stdout, stderr := refreshWith(t, refreshHost(rr), "--project-root", localCodePolicyRoot(t))

	if rc != 0 || !slices.Equal(rr.argvs(), localRefresh) {
		t.Fatalf("rc=%d argvs=%q, want 0 and %q; stderr:\n%s", rc, rr.argvs(), localRefresh, stderr)
	}
	want := "code refresh: /abs/index is at main (222222222222), 3 commit(s) after 111111111111\n"
	if stdout != want || stderr != "" {
		t.Errorf("stdout=%q stderr=%q, want %q and no message", stdout, stderr, want)
	}
}

func TestCodeRefresh_ASourceThatDoesNotResolveExitsFourAndFetchesNothing(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCodePolicy(t, root, `{"integration":{"main_source":"origin"},"code_index":{"trail_bin":"/abs/trail","index_dir":"/abs/index"}}`)
	rr := &refreshRunner{}

	rc, _, stderr := refreshWith(t, refreshHost(rr), "--project-root", root)

	if rc == 0 || slices.ContainsFunc(rr.argvs(), func(c string) bool { return strings.Contains(c, "fetch") }) {
		t.Fatalf("rc=%d argvs=%q stderr=%q; want a failure and no fetch", rc, rr.argvs(), stderr)
	}
}

func TestCodeFreshness_AtLocalComparesTheIndexWithTheLocalMainAndNamesIt(t *testing.T) {
	t.Parallel()
	rr := &refreshRunner{}
	handle, err := buildCodeIndex(localCodePolicyRoot(t), refreshHost(rr))
	if err != nil {
		t.Fatal(err)
	}

	f, err := handle.freshness(context.Background())

	if err != nil || f.Main != "2222222222222222" || f.Name != "main" {
		t.Fatalf("freshness = %+v, %v; want the local main named main", f, err)
	}
	if want := []string{"git rev-parse HEAD main", "git rev-list --count HEAD..main"}; !slices.Equal(rr.argvs(), want) {
		t.Fatalf("argvs = %q, want %q", rr.argvs(), want)
	}
	gap := checkCodeFreshness(context.Background(), handle, "find")
	if len(gap.warnings) != 1 || !strings.Contains(gap.warnings[0], fmt.Sprintf("behind %s (", "main")) || strings.Contains(gap.warnings[0], "origin/") {
		t.Fatalf("warnings = %q; want the gap against main and never origin/main", gap.warnings)
	}
}

func TestCodeFreshness_ASourceThatDoesNotResolveIsAFreshnessError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeCodePolicy(t, root, `{"integration":{"main_source":"origin"},"code_index":{"trail_bin":"/abs/trail","index_dir":"/abs/index"}}`)
	rr := &refreshRunner{}
	handle, err := buildCodeIndex(root, refreshHost(rr))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := handle.freshness(context.Background()); err == nil || len(rr.argvs()) != 0 {
		t.Fatalf("freshness err=%v argvs=%q; want the error of the resolver and no git command", err, rr.argvs())
	}
}
