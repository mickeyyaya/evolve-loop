package layerreport

import (
	"fmt"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/critpath"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

func (t *Tree) add(s critpath.Span, seg Segment) {
	t.Spans = append(t.Spans, s)
	t.Segments[s.ID] = seg
}

func TreeOf(c lanetime.Cycle) Tree {
	if len(c.Spans) == 0 {
		return Tree{}
	}
	first, last := c.Spans[0].Start, c.Spans[0].End
	for _, s := range c.Spans[1:] {
		first, last = earlier(first, s.Start), later(last, s.End)
	}
	root := fmt.Sprintf("cycle-%d", c.ID)
	t := Tree{Root: root, Segments: map[string]Segment{}}
	t.add(critpath.Span{ID: root, Start: first, End: last}, Segment{layerLane, laneName})
	ids := make([]string, len(c.Spans))
	for i, s := range c.Spans {
		ids[i] = fmt.Sprintf("%s.%s.%d", root, s.Phase, i)
		t.add(critpath.Span{ID: ids[i], Parent: root, Start: s.Start, End: s.End}, Segment{layerPhase, s.Phase})
	}
	for k, call := range c.Calls {
		if i := c.SpanOfCall(call); i >= 0 {
			t.add(critpath.Span{ID: fmt.Sprintf("%s.call.%d", ids[i], k), Parent: ids[i], Start: call.Start, End: call.End}, Segment{layerUnit, call.Phase + " call"})
		}
	}
	for j, w := range c.LockWaits {
		if i := c.SpanOfLockWait(w); i >= 0 {
			t.add(critpath.Span{ID: fmt.Sprintf("%s.lock.%d", ids[i], j), Parent: ids[i], Start: w.At.Add(-w.Wait), End: w.At}, Segment{layerUnit, c.Spans[i].Phase + " lock wait"})
		}
	}
	return t
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func PathOf(c lanetime.Cycle) ([]OnPath, error) {
	tree := TreeOf(c)
	if tree.Root == "" {
		return nil, nil
	}
	res, err := critpath.Analyze(tree.Spans, tree.Root, Allowance)
	if err != nil {
		return nil, fmt.Errorf("layerreport: cycle %d: %w", c.ID, err)
	}
	path := make([]OnPath, len(res.Path))
	for i, n := range res.Path {
		path[i] = OnPath{Segment: tree.Segments[n.ID], Wall: n.End.Sub(n.Start), Exclusive: n.Exclusive}
	}
	return path, nil
}
