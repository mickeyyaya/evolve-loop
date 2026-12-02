package landcmd

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func pathWithGitAndNoGh(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(git, filepath.Join(dir, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestPrVerbsRefuseAtLocal(t *testing.T) {
	pathWithGitAndNoGh(t)
	root := windowPlane(t, `{"integration":{"main_source":"local"}}`)
	files := writeWindowFile(t, filepath.Join(t.TempDir(), "files"), "docs/a.md\n")
	if err := prSourceCheck(root); !errors.Is(err, ErrPRAtLocalSource) {
		t.Fatalf("prSourceCheck = %v; want ErrPRAtLocalSource", err)
	}
	verbs := map[string][]string{
		"merge":    {"merge", "7", "--project-root", root},
		"window":   {"window", "--files-from", files, "--project-root", root},
		"boundary": {"boundary", "--project-root", root},
	}
	for name, args := range verbs {
		var stdout, stderr bytes.Buffer
		code := runPRCmd(args, nil, &stdout, &stderr)
		if code != exitRefused || stdout.Len() != 0 {
			t.Errorf("pr %s at local: exit %d, stdout %q, stderr %q; want exit %d and no stdout", name, code, stdout.String(), stderr.String(), exitRefused)
		}
	}
}

func TestPrVerbsAtLocalFailClosedOnAPolicyThatDoesNotLoad(t *testing.T) {
	pathWithGitAndNoGh(t)
	root := windowPlane(t, `{"integration":{"main_source":"sideways"}}`)
	if err := prSourceCheck(root); err == nil || errors.Is(err, ErrPRAtLocalSource) {
		t.Fatalf("prSourceCheck = %v; want the resolve error", err)
	}
	var stdout, stderr bytes.Buffer
	code := runPRCmd([]string{"merge", "7", "--project-root", root}, nil, &stdout, &stderr)
	if code != exitIO || stdout.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q; want exit %d", code, stdout.String(), stderr.String(), exitIO)
	}
}

func TestRefusePRAtLocalSourceFailsClosedWhenTheSourceDoesNotResolve(t *testing.T) {
	pathWithGitAndNoGh(t)
	root := windowPlane(t, `{"integration":{"main_source":"sideways"}}`)
	var stderr bytes.Buffer

	code, refused := refusePRAtLocalSource("pr merge: ", root, &stderr)

	if code != exitIO || !refused || !bytes.Contains(stderr.Bytes(), []byte("pr merge: resolve integration.main_source")) {
		t.Fatalf("refusePRAtLocalSource = (%d, %v), stderr %q; want (%d, true) and the resolve error: a source that does not resolve must stop the verb before any gh call", code, refused, stderr.String(), exitIO)
	}
}

func TestPrVerbsAtGithubStillRun(t *testing.T) {
	t.Parallel()
	root := windowPlane(t, `{"integration":{"main_source":"github"}}`)
	files := writeWindowFile(t, filepath.Join(t.TempDir(), "files"), "docs/a.md\n")
	if err := prSourceCheck(root); err != nil {
		t.Fatalf("prSourceCheck = %v; want nil at github", err)
	}
	var stdout, stderr bytes.Buffer
	code := runPRCmd([]string{"window", "--files-from", files, "--project-root", root}, nil, &stdout, &stderr)
	if stdout.Len() == 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q; want the window decision at github", code, stdout.String(), stderr.String())
	}
}
