package research

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

const RRFDefaultK = 60

var (
	ErrNoSources = errors.New("research: fused kb has no sources")
	ErrNilSource = errors.New("research: kb source is nil")
)

type rrfEntry struct {
	lesson   Lesson
	score    float64
	bestRank int
}

func FuseRRF(k int, lists ...[]Lesson) []Lesson {
	if len(lists) == 0 {
		return nil
	}
	if k <= 0 {
		k = RRFDefaultK
	}
	entries := map[string]*rrfEntry{}
	for _, list := range lists {
		seen := map[string]struct{}{}
		rank := 0
		for _, l := range list {
			if l.ID == "" {
				continue
			}
			if _, dup := seen[l.ID]; dup {
				continue
			}
			seen[l.ID] = struct{}{}
			rank++
			e, ok := entries[l.ID]
			if !ok {
				e = &rrfEntry{lesson: l, bestRank: rank}
				entries[l.ID] = e
			}
			e.score += 1 / float64(k+rank)
			e.bestRank = min(e.bestRank, rank)
		}
	}
	ordered := make([]*rrfEntry, 0, len(entries))
	for _, e := range entries {
		ordered = append(ordered, e)
	}
	sort.Slice(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.bestRank != b.bestRank {
			return a.bestRank < b.bestRank
		}
		return a.lesson.ID < b.lesson.ID
	})
	out := make([]Lesson, len(ordered))
	for i, e := range ordered {
		out[i] = e.lesson
	}
	return out
}

type FusedKB struct {
	sources []KB
	recall  int
	k       int
}

func NewFusedKB(recallK, k int, sources ...KB) (*FusedKB, error) {
	if len(sources) == 0 {
		return nil, ErrNoSources
	}
	for _, s := range sources {
		if s == nil {
			return nil, ErrNilSource
		}
	}
	if recallK <= 0 {
		recallK = maxResults
	}
	if k <= 0 {
		k = RRFDefaultK
	}
	return newFusedKB(recallK, k, sources), nil
}

func newFusedKB(recallK, k int, sources []KB) *FusedKB {
	return &FusedKB{sources: sources, recall: recallK, k: k}
}

func (f *FusedKB) Lookup(ctx context.Context, q Query) ([]Lesson, error) {
	lists := make([][]Lesson, 0, len(f.sources))
	for i, s := range f.sources {
		got, err := s.Lookup(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("research: fused source %d: %w", i, err)
		}
		lists = append(lists, got)
	}
	fused := FuseRRF(f.k, lists...)
	if len(fused) > f.recall {
		fused = fused[:f.recall]
	}
	return fused, nil
}
