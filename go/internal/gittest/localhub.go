package gittest

import (
	"path/filepath"
	"testing"
)

type LocalHub struct {
	Bare  *Repo
	Plane string
	Unit  string
}

func NewLocalHub(tb testing.TB) LocalHub {
	tb.Helper()
	seed := Fixture(tb)
	seed.Write(".evolve/policy.json", "{}")
	seed.Write("base.txt", "base\n")
	seed.Git("add", ".")
	seed.Git("commit", "-q", "-m", "base")
	root := tb.TempDir()
	bare := seed.CloneBare(seed.Dir, filepath.Join(root, ".repo.git"))
	plane, unit := filepath.Join(root, "runtime"), filepath.Join(root, "console")
	bare.Git("worktree", "add", "-q", plane, "main")
	bare.Git("worktree", "add", "-q", "-b", "console", unit, "main")
	bare.Git("config", "--local", "evolve.mainSource", "local")
	return LocalHub{Bare: bare, Plane: plane, Unit: unit}
}
