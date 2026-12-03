package core

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type bb3StartCounter struct {
	starts int
	origin bool
}

func (c *bb3StartCounter) run(_ context.Context, _, _ string, args, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
	c.starts++
	switch {
	case args[0] == "config" && c.origin:
		_, _ = io.WriteString(stdout, "https://example.invalid/repo.git\n")
	case args[0] == "symbolic-ref" && c.origin:
		_, _ = io.WriteString(stdout, "origin/main\n")
	case args[0] == "rev-parse":
		_, _ = io.WriteString(stdout, "1111111111111111111111111111111111111111\n")
	case args[0] == "rev-list":
		_, _ = io.WriteString(stdout, "0\t0\n")
	}
	return 0, nil
}

func TestBB3Counter_WorktreeProvisionAndTeardownStartsStayWithinTheRecord(t *testing.T) {
	cases := map[string]func(t *testing.T, root string) error{
		"create": func(t *testing.T, root string) error {
			_, err := gitWorktree{baseOverride: filepath.Join(root, "wt")}.Create(root, 7)
			return err
		},
		"create-origin": func(t *testing.T, root string) error {
			_, err := gitWorktree{baseOverride: filepath.Join(root, "wt")}.Create(root, 7)
			return err
		},
		"create-from": func(t *testing.T, root string) error {
			_, err := gitWorktree{baseOverride: filepath.Join(root, "wt")}.CreateFrom(root, 7, "HEAD")
			return err
		},
		"cleanup": func(t *testing.T, root string) error {
			return gitWorktree{}.Cleanup(root, filepath.Join(root, "wt", "cycle-7"))
		},
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			counter := &bb3StartCounter{origin: name == "create-origin"}
			orig := gitRunner
			gitRunner = sysexec.RunFunc(counter.run)
			t.Cleanup(func() { gitRunner = orig })
			if err := op(t, t.TempDir()); err != nil {
				t.Fatalf("operation: %v", err)
			}
			record := filepath.Join("testdata", "bb3-counter-"+name+".json")
			if err := counterbudget.Check(record, counter.starts); err != nil {
				t.Fatalf("%s (%d starts): %v", name, counter.starts, err)
			}
		})
	}
}
