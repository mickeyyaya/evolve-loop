package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

const unionAttributes = "doc.md merge=union\nlist.txt merge=union\n"

func newUnionLandHub(t *testing.T) (runtime string, seed *gittest.Repo) {
	t.Helper()
	return devHubFixtureFromTemplate(t, "cmd-evolve-land-union", func(r *gittest.Repo) {
		r.Write(".gitattributes", unionAttributes)
		r.Write("doc.md", "head\nhubRootOf bullet\nrerun bullet\ntail\n")
		r.Write("list.txt", "one\ntwo\n")
		r.Git("add", ".gitattributes", "doc.md", "list.txt")
		r.Git("commit", "-q", "-m", "union fixture")
	})
}

func patchFromEdit(t *testing.T, seed *gittest.Repo, rel, content string) string {
	t.Helper()
	writeE2File(t, filepath.Join(seed.Dir, rel), content)
	diff := seed.Git("diff")
	seed.Git("checkout", "--", rel)
	path := filepath.Join(t.TempDir(), "change.patch")
	writeE2File(t, path, diff+"\n")
	return path
}

func originEdits(t *testing.T, seed *gittest.Repo, rel, content string) {
	t.Helper()
	writeE2File(t, filepath.Join(seed.Dir, rel), content)
	seed.Git("commit", "-q", "-am", "origin edits "+rel)
	seed.Git("push", "-q", "origin", "main")
}

func landPatch(t *testing.T, runtime, branch, patch string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = runLand([]string{"--branch", branch, "--patch", patch, "--project-root", runtime}, nil, &out, &errb)
	return code, out.String(), errb.String()
}

func TestRunLand_AUnionMergeThatKeepsALineThePatchRemovesIsRefusedNamingTheFile(t *testing.T) {
	t.Parallel()
	runtime, seed := newUnionLandHub(t)
	patch := patchFromEdit(t, seed, "doc.md", "head\nrerun bullet v2\ntail\n")
	originEdits(t, seed, "doc.md", "head\nhubRootOf bullet edited\nrerun bullet\ntail\n")

	code, stdout, stderr := landPatch(t, runtime, "union/stale", patch)

	if code != exitRefused {
		t.Fatalf("code=%d, want exitRefused; stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "doc.md") {
		t.Fatalf("the refusal must name doc.md: %q", stderr)
	}
	if strings.Contains(stderr, "conflicts with origin/main") {
		t.Fatalf("the rebuilt tree had no conflict marker; the refusal must come from the rebuild check: %q", stderr)
	}
	if strings.Contains(stdout, "land: landed") {
		t.Fatalf("a refused rebuild reported success: %q", stdout)
	}
}

func TestRunLand_ARebuildThatEqualsThePatchPassesWithNoRefusal(t *testing.T) {
	t.Parallel()
	runtime, seed := newUnionLandHub(t)
	patch := patchFromEdit(t, seed, "doc.md", "head\nhubRootOf bullet\nrerun bullet v2\ntail\n")
	originEdits(t, seed, "doc.md", "head\nhubRootOf bullet\nrerun bullet\ntail\nappended upstream\n")

	code, stdout, stderr := landPatch(t, runtime, "union/clean", patch)

	if code != 0 || stderr != "" {
		t.Fatalf("code=%d stdout=%q stderr=%q; a rebuild equal to its patch must land", code, stdout, stderr)
	}
	dev := filepath.Join(filepath.Dir(runtime), "dev", "union-clean")
	got, err := os.ReadFile(filepath.Join(dev, "doc.md"))
	if err != nil || string(got) != "head\nhubRootOf bullet\nrerun bullet v2\ntail\nappended upstream\n" {
		t.Fatalf("doc.md = %q err=%v; the patch and the upstream append must both land", got, err)
	}
}

func TestRunLand_AUnionAppendOnAnAppendOnlyListIsNotRefused(t *testing.T) {
	t.Parallel()
	runtime, seed := newUnionLandHub(t)
	patch := patchFromEdit(t, seed, "list.txt", "one\ntwo\nmine\n")
	originEdits(t, seed, "list.txt", "one\ntwo\ntheirs\n")

	code, stdout, stderr := landPatch(t, runtime, "union/append", patch)

	if code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q; a keep-both append is the reason the union rule exists", code, stdout, stderr)
	}
	dev := filepath.Join(filepath.Dir(runtime), "dev", "union-append")
	got, err := os.ReadFile(filepath.Join(dev, "list.txt"))
	if err != nil || !strings.Contains(string(got), "mine\n") || !strings.Contains(string(got), "theirs\n") {
		t.Fatalf("list.txt = %q err=%v; both appended lines must survive", got, err)
	}
}

func TestRunLand_ASalvageLeafWithAUnionKeptStaleLineIsRefusedNamingTheFile(t *testing.T) {
	t.Parallel()
	runtime, seed := newUnionLandHub(t)
	raw, err := os.ReadFile(patchFromEdit(t, seed, "doc.md", "head\nrerun bullet v2\ntail\n"))
	if err != nil {
		t.Fatal(err)
	}
	writeE2File(t, filepath.Join(runtime, ".evolve", "operator-salvage", "union-leaf", "uncommitted.patch"), string(raw))
	originEdits(t, seed, "doc.md", "head\nhubRootOf bullet edited\nrerun bullet\ntail\n")
	var stdout, stderr bytes.Buffer

	code := runLand([]string{"--branch", "union/salvage", "--salvage", "union-leaf", "--project-root", runtime}, nil, &stdout, &stderr)

	if code != exitRefused || !strings.Contains(stderr.String(), "doc.md") || strings.Contains(stdout.String(), "land: landed") {
		t.Fatalf("code=%d stdout=%q stderr=%q; the salvage path must refuse a union-kept stale line naming doc.md", code, stdout.String(), stderr.String())
	}
}
