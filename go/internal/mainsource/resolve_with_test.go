package mainsource

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

type fakeReply struct {
	out  string
	code int
	err  error
}

type fakeGit struct {
	mu      sync.Mutex
	replies map[string]fakeReply
	calls   []string
}

func (f *fakeGit) run(_ context.Context, _ string, args ...string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(args, " ")
	f.calls = append(f.calls, line)
	for prefix, reply := range f.replies {
		if strings.HasPrefix(line, prefix) {
			return reply.out, reply.code, reply.err
		}
	}
	return "", 0, nil
}

func hubListing(t *testing.T) (listing, dir string) {
	t.Helper()
	dir = t.TempDir()
	return "worktree " + dir + "\nHEAD aaaa\nbranch refs/heads/main\n\n", dir
}

func TestResolveWithRunsOnlyTheReadOnlyCommandsOfTheResolver(t *testing.T) {
	t.Parallel()
	listing, dir := hubListing(t)
	writePolicy(t, dir, policyEmpty)
	git := &fakeGit{replies: map[string]fakeReply{
		"worktree list":   {out: listing},
		"config":          {code: 1},
		"rev-parse":       {code: 1},
		"unexpected-verb": {},
	}}
	fakeRoot := t.TempDir()
	if err := osMkdirGit(fakeRoot); err != nil {
		t.Fatal(err)
	}

	m, err := ResolveWith(context.Background(), git.run, fakeRoot)

	if err != nil || m.Source != "github" {
		t.Fatalf("ResolveWith = %+v, %v; want github", m, err)
	}
	want := []string{"worktree list --porcelain", "config --local --get-all evolve.mainSource", "rev-parse --verify --quiet refs/heads/main:.evolve/policy.json"}
	if strings.Join(git.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("git calls = %v; want only %v", git.calls, want)
	}
}

func TestResolveWithFailsClosedWhenGitFailsAtEachStep(t *testing.T) {
	t.Parallel()
	listing, dir := hubListing(t)
	writePolicy(t, dir, policyEmpty)
	boom := errors.New("boom")
	committedBlob := "0123456789abcdef0123456789abcdef01234567\n"

	for name, replies := range map[string]map[string]fakeReply{
		"the list cannot run":           {"worktree list": {err: boom}},
		"the list exits non-zero":       {"worktree list": {code: 128}},
		"the hub read cannot run":       {"worktree list": {out: listing}, "config": {err: boom}},
		"the hub read exits 128":        {"worktree list": {out: listing}, "config": {code: 128}},
		"the committed find cannot run": {"worktree list": {out: listing}, "config": {code: 1}, "rev-parse": {err: boom}},
		"the committed find exits 128":  {"worktree list": {out: listing}, "config": {code: 1}, "rev-parse": {code: 128}},
		"the blob read fails":           {"worktree list": {out: listing}, "config": {code: 1}, "rev-parse": {out: committedBlob}, "cat-file": {code: 128}},
		"the blob does not parse":       {"worktree list": {out: listing}, "config": {code: 1}, "rev-parse": {out: committedBlob}, "cat-file": {out: "{"}},
	} {
		git := &fakeGit{replies: replies}
		root := t.TempDir()
		if err := osMkdirGit(root); err != nil {
			t.Fatal(err)
		}

		m, err := ResolveWith(context.Background(), git.run, root)

		if err == nil || m.Source != "" {
			t.Errorf("%s: got %+v, %v; want an error and no source", name, m, err)
		}
	}
}

func TestResolveWithNamesTheHubReadWhenGitConfigExitsOtherThanZeroOrOne(t *testing.T) {
	t.Parallel()
	listing, _ := hubListing(t)

	for _, code := range []int{2, 3, 128, 129} {
		git := &fakeGit{replies: map[string]fakeReply{"worktree list": {out: listing}, "config": {code: code}, "rev-parse": {code: 1}}}
		root := t.TempDir()
		if err := osMkdirGit(root); err != nil {
			t.Fatal(err)
		}

		m, err := ResolveWith(context.Background(), git.run, root)

		if err == nil || errors.Is(err, ErrMainSourceConflict) || m.Source != "" {
			t.Errorf("git config exit %d: got %+v, %v; want the error of the hub read and no source, never github", code, m, err)
		}
		if want := []string{"worktree list --porcelain", "config --local --get-all evolve.mainSource"}; strings.Join(git.calls, "|") != strings.Join(want, "|") {
			t.Errorf("git config exit %d: git calls = %v; want the resolver to stop at the hub read, %v", code, git.calls, want)
		}
	}
}

func TestResolveFailsClosedWithoutAGitStoreWhenTheRootPolicyDoesNotLoad(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writePolicy(t, root, `{"integration":`)

	m, err := Resolve(context.Background(), root)

	if err == nil || m.Source != "" {
		t.Fatalf("got %+v, %v; want an error and no source", m, err)
	}
}

func TestResolveFailsClosedWhenNoPlaneAndTheDurableDeclarationsDisagree(t *testing.T) {
	t.Parallel()
	h := newScratchHubCommitting(t, policyGitHub)
	h.declare("local")
	h.bare.Git("-C", h.plane, "checkout", "-q", "--detach")

	m, err := resolveFrom(t, h.unit)

	if !errors.Is(err, ErrMainSourceConflict) || m.Source != "" {
		t.Fatalf("got %+v, %v; want ErrMainSourceConflict", m, err)
	}
}

func TestHasGitStoreFindsAGitEntryInAParentAndFailsWhenTheRootCannotBeMadeAbsolute(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := osMkdirGit(root); err != nil {
		t.Fatal(err)
	}
	identity := func(p string) (string, error) { return p, nil }
	nested := root + "/a/b"

	stored, err := hasGitStore(nested, identity)
	if err != nil || !stored {
		t.Fatalf("hasGitStore(%s) = %v, %v; want true from the parent", nested, stored, err)
	}
	noCwd := func(string) (string, error) { return "", errors.New("no cwd") }
	_, err = hasGitStore(root, noCwd)
	if err == nil {
		t.Fatal("an absolute-path failure was swallowed")
	}
	m, err := resolveVia(context.Background(), SysGit(), noCwd, root)
	if err == nil || m.Source != "" {
		t.Fatalf("resolveVia = %+v, %v; want the absolute-path error and no source", m, err)
	}
}

func TestSetHubDeclarationFailsWhenGitFailsOrReadsBackAnotherValue(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for name, replies := range map[string]map[string]fakeReply{
		"the write cannot run":     {"config --local --replace-all": {err: boom}},
		"the write exits non-zero": {"config --local --replace-all": {code: 5}},
		"the read back differs":    {"config --local --get-all": {out: "github\n"}},
		"the read back cannot run": {"config --local --get-all": {err: boom}},
	} {
		git := &fakeGit{replies: replies}

		err := SetHubDeclaration(context.Background(), git.run, t.TempDir(), "local")

		if err == nil {
			t.Errorf("%s: SetHubDeclaration returned nil", name)
		}
	}
}
