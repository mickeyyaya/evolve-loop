package mainsource

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	policyLocal  = `{"integration":{"main_source":"local"}}`
	policyGitHub = `{"integration":{"main_source":"github"}}`
	policyEmpty  = `{}`
)

type scratchHub struct {
	bare  *gittest.Repo
	plane string
	unit  string
}

func writePolicy(t *testing.T, dir, body string) {
	t.Helper()
	path := filepath.Join(dir, ".evolve", "policy.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func osMkdirGit(root string) error {
	return os.MkdirAll(filepath.Join(root, ".git"), 0o755)
}

func newScratchHubCommitting(t *testing.T, committed string) scratchHub {
	t.Helper()
	seed := gittest.Fixture(t)
	if committed != "" {
		seed.Write(".evolve/policy.json", committed)
	}
	seed.Write("base.txt", "base\n")
	seed.Git("add", ".")
	seed.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	bare := seed.CloneBare(seed.Dir, filepath.Join(root, ".repo.git"))
	plane := filepath.Join(root, "runtime")
	unit := filepath.Join(root, "console")
	bare.Git("worktree", "add", "-q", plane, "main")
	bare.Git("worktree", "add", "-q", "-b", "console", unit, "main")
	return scratchHub{bare: bare, plane: plane, unit: unit}
}

func newScratchHub(t *testing.T) scratchHub {
	t.Helper()
	return newScratchHubCommitting(t, policyEmpty)
}

func (h scratchHub) declare(value string) {
	h.bare.Git("config", "--local", "--replace-all", "evolve.mainSource", value)
}

func (h scratchHub) addHubValue(value string) {
	h.bare.Git("config", "--local", "--add", "evolve.mainSource", value)
}

func configValues(dir, scope string) string {
	out, _ := sysexec.Command(context.Background(), "git", "-C", dir, "config", scope, "--get-all", "evolve.mainSource").Output()
	return strings.TrimSpace(string(out))
}

func (h scratchHub) hubValues() string {
	return configValues(h.bare.Dir, "--local")
}

func (h scratchHub) worktreeValues() string {
	return configValues(h.unit, "--worktree")
}
