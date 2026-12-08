package gccmd

import (
	"context"
	"io"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

func TestGCSeatPipeReaders_DryRunListFailureFailsTheStep(t *testing.T) {
	root := t.TempDir()
	h := &fakeGCProcessHost{Table: seatPipeTable(root)}
	withGCProcessHost(t, h)
	InjectedProcessHost.List = func(context.Context) ([]proctree.Process, error) { return nil, io.ErrUnexpectedEOF }
	r := newGCRun(context.Background(), true, io.Discard, io.Discard, testDeps())
	if failed := r.seatPipeReaders(root); !failed || len(h.Sent) != 0 {
		t.Errorf("failed=%v signals=%v, want a failed step with no signal", failed, h.Sent)
	}
}
