package research

import (
	"context"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/kbgraph"
)

type NeighborSource interface {
	Neighbors(id string, hops int) (kbgraph.Subgraph, error)
}

type GraphKB struct {
	graph   NeighborSource
	seeds   KB
	recallK int
}

func NewGraphKB(g NeighborSource, seeds KB, recallK int) (*GraphKB, error) {
	if g == nil || seeds == nil {
		return nil, ErrNilSource
	}
	return newGraphKB(g, seeds, recallK), nil
}

func newGraphKB(g NeighborSource, seeds KB, recallK int) *GraphKB {
	if recallK <= 0 {
		recallK = maxResults
	}
	return &GraphKB{graph: g, seeds: seeds, recallK: recallK}
}

func (k *GraphKB) Lookup(ctx context.Context, q Query) ([]Lesson, error) {
	seedList, err := k.seeds.Lookup(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("research: graph seeds: %w", err)
	}
	out := make([]Lesson, 0, min(len(seedList), k.recallK))
	seen := make(map[string]struct{}, len(seedList))
	for _, s := range seedList {
		if s.ID == "" {
			continue
		}
		if _, dup := seen[s.ID]; dup {
			continue
		}
		seen[s.ID] = struct{}{}
		out = append(out, s)
		if len(out) >= k.recallK {
			return out, nil
		}
	}
	seedCount := len(out)
	for i := 0; i < seedCount; i++ {
		sub, err := k.graph.Neighbors("lesson:"+out[i].ID, kbgraph.MaxHops)
		if err != nil {
			continue
		}
		for _, n := range sub.Nodes {
			id := strings.TrimPrefix(n.ID, "lesson:")
			if n.Kind != "lesson" || id == n.ID || id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, Lesson{ID: id, Pattern: n.Label})
			if len(out) >= k.recallK {
				return out, nil
			}
		}
	}
	return out, nil
}
