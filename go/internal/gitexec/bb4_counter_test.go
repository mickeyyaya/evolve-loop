package gitexec

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

type startCounter struct {
	starts int
}

func (c *startCounter) run(_ context.Context, _, _ string, args, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
	c.starts++
	switch args[0] {
	case "rev-parse":
		_, _ = io.WriteString(stdout, "1111111111111111111111111111111111111111\n")
	case "rev-list":
		_, _ = io.WriteString(stdout, "0\t0\n")
	}
	return 0, nil
}

func TestBB4Counter_ProcessStartsPerOperationStayWithinTheRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := map[string]func(g Git) error{
		"fetch": func(g Git) error {
			_, _, _, err := g.FetchOriginBranch(ctx, FetchRetry{}, MainBranch)
			return err
		},
		"relation": func(g Git) error {
			_, err := g.RelationToRemote(ctx, RemoteMain)
			return err
		},
		"worktree-add": func(g Git) error {
			_, _, _, err := g.AddWorktreeWithRetry(ctx, WorktreeAddRetry{}, "wt")
			return err
		},
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			counter := &startCounter{}
			if err := op(Git{Exec: counter.run}); err != nil {
				t.Fatalf("operation: %v", err)
			}
			record := filepath.Join("testdata", "bb4-counter-"+name+".json")
			if err := counterbudget.Check(record, counter.starts); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
}
