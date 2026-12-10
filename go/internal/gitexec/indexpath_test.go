package gitexec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveIndexPath(t *testing.T) {
	root := t.TempDir()
	write := func(p, content string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	plain := filepath.Join(root, "plain")
	write(filepath.Join(plain, ".git", "index"), "x")
	write(filepath.Join(plain, "sub", "deep", "f"), "x")
	linked := filepath.Join(root, "linked")
	gitdir := filepath.Join(root, "plain", ".git", "worktrees", "linked")
	write(filepath.Join(linked, ".git"), "gitdir: "+gitdir+"\n")
	relLinked := filepath.Join(root, "rel")
	write(filepath.Join(relLinked, ".git"), "gitdir: ../plain/.git/worktrees/rel\n")
	broken := filepath.Join(root, "broken")
	write(filepath.Join(broken, ".git"), "garbage\n")
	emptyTarget := filepath.Join(root, "emptytarget")
	write(filepath.Join(emptyTarget, ".git"), "gitdir:   \n")
	notRepo := filepath.Join(root, "none")
	if err := os.MkdirAll(notRepo, 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		dir  string
		args []string
		env  []string
		want string
	}{
		{"plain repo", plain, []string{"diff"}, nil, filepath.Join(plain, ".git", "index")},
		{"nested dir walks up", filepath.Join(plain, "sub", "deep"), []string{"diff"}, nil, filepath.Join(plain, ".git", "index")},
		{"linked worktree", linked, []string{"diff"}, nil, filepath.Join(gitdir, "index")},
		{"relative gitdir", relLinked, []string{"diff"}, nil, filepath.Join(root, "plain", ".git", "worktrees", "rel", "index")},
		{"GIT_DIR in env", notRepo, []string{"diff"}, []string{"GIT_DIR=" + filepath.Join(plain, ".git")}, filepath.Join(plain, ".git", "index")},
		{"last GIT_DIR wins", notRepo, []string{"diff"}, []string{"GIT_DIR=/a", "GIT_DIR=" + filepath.Join(plain, ".git")}, filepath.Join(plain, ".git", "index")},
		{"relative GIT_DIR in env", plain, []string{"diff"}, []string{"GIT_DIR=.git"}, filepath.Join(plain, ".git", "index")},
		{"preset GIT_INDEX_FILE gives up", plain, []string{"diff"}, []string{"GIT_DIR=/x", "GIT_INDEX_FILE=/y/idx"}, ""},
		{"empty GIT_INDEX_FILE gives up", plain, []string{"diff"}, []string{"GIT_INDEX_FILE="}, ""},
		{"-C dir", notRepo, []string{"-C", plain, "diff"}, nil, filepath.Join(plain, ".git", "index")},
		{"-C relative to dir", root, []string{"-C", "plain", "diff"}, nil, filepath.Join(plain, ".git", "index")},
		{"-c option skipped", notRepo, []string{"-c", "k=v", "-C", plain, "diff"}, nil, filepath.Join(plain, ".git", "index")},
		{"empty gitdir target", emptyTarget, []string{"diff"}, nil, ""},
		{"--git-dir gives up", plain, []string{"--git-dir=/x", "diff"}, nil, ""},
		{"--work-tree gives up", plain, []string{"--work-tree=/y", "diff"}, nil, ""},
		{"unparsable .git file", broken, []string{"diff"}, nil, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := resolveIndexPath(c.dir, c.args, c.env); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestResolveIndexPath_OutsideARepoFindsNoIndex(t *testing.T) {
	dir := t.TempDir()
	got := resolveIndexPath(dir, []string{"diff"}, nil)
	if got == "" {
		return
	}
	want := indexUnder(filepath.Dir(filepath.Dir(got)))
	if got != want {
		t.Fatalf("got %q for a directory outside a repo", got)
	}
	t.Skipf("temp root sits inside a repo: %s", got)
}

func TestResolveIndexPath_UnreadableDotGitAndAbsFailure(t *testing.T) {
	root := t.TempDir()
	dotGit := filepath.Join(root, ".git")
	if err := os.WriteFile(dotGit, []byte("gitdir: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dotGit, 0); err != nil {
		t.Fatal(err)
	}
	if got := indexUnder(root); got != "" && os.Geteuid() != 0 {
		t.Errorf("unreadable .git file gave %q", got)
	}
	orig := absPath
	defer func() { absPath = orig }()
	absPath = func(string) (string, error) { return "", os.ErrInvalid }
	if got := resolveIndexPath(root, []string{"diff"}, nil); got != "" {
		t.Errorf("abs failure gave %q", got)
	}
	absPath = orig
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := resolveIndexPath("", []string{"diff"}, nil), resolveIndexPath(wd, []string{"diff"}, nil); got != want {
		t.Errorf("empty dir gave %q, want %q", got, want)
	}
}

func TestCommandDir_OptionOnlyAndTrailingDirOptionNeverIndexPastTheEnd(t *testing.T) {
	for _, args := range [][]string{{"--no-pager"}, {"-C"}, {"-c"}, {"--no-pager", "-C"}} {
		dir, ok := commandDir("/base", args)
		if !ok || dir != "/base" {
			t.Errorf("%v gave %q, %v", args, dir, ok)
		}
	}
}

func TestCommandDir_StopsAtTheVerb(t *testing.T) {
	dir, ok := commandDir("/base", []string{"diff", "-C", "/other", "--git-dir=/x"})
	if !ok || dir != "/base" {
		t.Errorf("options after the verb changed the result: %q, %v", dir, ok)
	}
}

func TestCommandDir_AnOptionValueThatLooksLikeAGitDirOptionIsSkipped(t *testing.T) {
	for _, args := range [][]string{
		{"-c", "--work-tree=/x", "diff"},
		{"--namespace", "--git-dir=/x", "diff"},
	} {
		dir, ok := commandDir("/base", args)
		if !ok || dir != "/base" {
			t.Errorf("%v: the option value was read as an option: %q, %v", args, dir, ok)
		}
	}
}

func TestResolveIndexPath_EmptyDirResolvesFromTheCurrentDirectory(t *testing.T) {
	orig := absPath
	defer func() { absPath = orig }()
	var seen string
	absPath = func(p string) (string, error) {
		seen = p
		return "", os.ErrInvalid
	}
	resolveIndexPath("", []string{"diff"}, nil)
	if seen != "." {
		t.Errorf("abs got %q, want \".\"", seen)
	}
}

func TestResolveIndexPath_AbsFailureNeverFallsBackToTheCurrentDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()
	orig := absPath
	defer func() { absPath = orig }()
	absPath = func(string) (string, error) { return "", os.ErrInvalid }
	if got := resolveIndexPath("x", []string{"diff"}, nil); got != "" {
		t.Errorf("abs failure gave %q", got)
	}
}

func TestResolveIndexPath_EmptyGitDirIsIgnored(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := resolveIndexPath(root, []string{"diff"}, []string{"GIT_DIR="})
	if want := filepath.Join(root, ".git", "index"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
