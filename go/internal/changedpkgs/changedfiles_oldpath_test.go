package changedpkgs

import (
	"context"
	"io"
	"reflect"
	"slices"
	"sort"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
)

func commitMovableTree(t *testing.T) string {
	t.Helper()
	root := newRepoWithBaseline(t)
	writeFile(t, root, "go/a/x.go", "package a\n\nconst Body = \"a body long enough for git to see the same file after a move\"\n")
	writeFile(t, root, "go/a/keep.go", "package a\n")
	writeFile(t, root, "docs/x.md", "a document body long enough for git to see the same file after a move\n")
	writeFile(t, root, "go/internal/r/r.go", "package r\n\nconst Body = \"a body long enough for git to see the same file after a move\"\n")
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "commit", "-m", "tree")
	return root
}

func TestChangedFilesChecked_AMoveKeepsItsOldPathBesideTheNewOne(t *testing.T) {
	root := commitMovableTree(t)
	gitCmd(t, root, "mv", "go/a/x.go", "go/b_x.go")
	gitCmd(t, root, "mv", "docs/x.md", "docs/y.md")

	files, ok := ChangedFilesChecked(root, "HEAD")

	if !ok {
		t.Fatal("git answered")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	want := []ChangedFile{
		{Path: "docs/y.md", OldPath: "docs/x.md", Added: true},
		{Path: "go/b_x.go", OldPath: "go/a/x.go", Added: true},
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("files = %+v\nwant   %+v", files, want)
	}
}

func TestChangedFilesChecked_ACopyKeepsItsSourceAsTheOldPath(t *testing.T) {
	root := commitMovableTree(t)
	gitCmd(t, root, "config", "diff.renames", "copies")
	body := "package a\n\nconst Body = \"a body long enough for git to see the same file after a move\"\n"
	writeFile(t, root, "go/c/x.go", body)
	writeFile(t, root, "go/a/x.go", body+"\nconst Edited = true\n")
	gitCmd(t, root, "add", "-A")

	files, ok := ChangedFilesChecked(root, "HEAD")

	if !ok {
		t.Fatal("git answered")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	want := []ChangedFile{
		{Path: "go/a/x.go"},
		{Path: "go/c/x.go", OldPath: "go/a/x.go", Added: true},
	}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("files = %+v\nwant   %+v: a C line names its source, and the selection reads the source too", files, want)
	}
}

func TestChangedFilesWith_AnUntrackedListingThatFailsMakesTheChangeUnderivable(t *testing.T) {
	root := commitMovableTree(t)
	writeFile(t, root, "go/a/keep.go", "package a\n\nconst Edited = true\n")
	real := gitexec.Default(root)
	failing := gitexec.Git{Dir: root, Exec: func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if slices.Contains(args, "ls-files") {
			return 128, nil
		}
		return real.Exec(ctx, name, dir, args, env, stdin, stdout, stderr)
	}}

	files, ok := changedFilesWith(failing, "HEAD")

	if ok || files != nil {
		t.Errorf("files = %v ok = %v, want nil and false: a half-read change is never a clean one", files, ok)
	}
}

func TestChangedFilesChecked_APlainEditAndAnAddCarryNoOldPath(t *testing.T) {
	root := commitMovableTree(t)
	writeFile(t, root, "go/a/keep.go", "package a\n\nconst Edited = true\n")
	writeFile(t, root, "go/a/new.go", "package a\n")

	files, ok := ChangedFilesChecked(root, "HEAD")

	if !ok {
		t.Fatal("git answered")
	}
	for _, f := range files {
		if f.OldPath != "" {
			t.Errorf("%s carries the old path %q, want none", f.Path, f.OldPath)
		}
	}
}

func TestChangedFilesChecked_AMovedPackageGivesTheDerivationsOfTodayTheNewPathOnly(t *testing.T) {
	root := commitMovableTree(t)
	gitCmd(t, root, "mv", "go/internal/r", "go/internal/r2")

	files, ok := ChangedFilesChecked(root, "HEAD")
	patterns, patternsOK := FromGitChecked(root, "HEAD")

	if !ok || !patternsOK {
		t.Fatalf("git answered: files %v patterns %v", ok, patternsOK)
	}
	if len(files) != 1 || files[0].Path != "go/internal/r2/r.go" || !files[0].Added {
		t.Errorf("files = %+v, want one added entry at the destination", files)
	}
	if want := []string{"./internal/r2/..."}; !reflect.DeepEqual(patterns, want) {
		t.Errorf("FromGitChecked = %v, want %v: the old package directory no longer exists", patterns, want)
	}
}
