package research

import (
	"context"
	"fmt"
	"math"
	"sort"
)

type BM25Params struct {
	K1 float64
	B  float64
}

func DefaultBM25Params() BM25Params { return BM25Params{K1: 1.2, B: 0.75} }

type BM25KB struct {
	roots  []string
	recall int
	params BM25Params
}

func NewBM25KB(roots []string, recallK int) *BM25KB {
	return NewBM25KBWithParams(roots, recallK, DefaultBM25Params())
}

func NewBM25KBWithParams(roots []string, recallK int, p BM25Params) *BM25KB {
	if recallK <= 0 {
		recallK = maxResults
	}
	def := DefaultBM25Params()
	if p.K1 <= 0 {
		p.K1 = def.K1
	}
	if p.B < 0 || p.B > 1 {
		p.B = def.B
	}
	return &BM25KB{roots: roots, recall: recallK, params: p}
}

type bm25Doc struct {
	lesson Lesson
	tf     map[string]int
	length int
}

func (k *BM25KB) Lookup(ctx context.Context, q Query) ([]Lesson, error) {
	docs, err := k.load(ctx)
	if err != nil {
		return nil, err
	}
	terms := q.terms()
	df := map[string]int{}
	var totalLen int
	for _, d := range docs {
		totalLen += d.length
		for _, t := range terms {
			if d.tf[t] > 0 {
				df[t]++
			}
		}
	}
	var avgLen float64
	if len(docs) > 0 {
		avgLen = float64(totalLen) / float64(len(docs))
	}
	var ranked []scored
	for _, d := range docs {
		if s := k.scoreDoc(d, q, terms, df, len(docs), avgLen); s > 0 {
			ranked = append(ranked, scored{lesson: d.lesson, score: s})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].lesson.Confidence != ranked[j].lesson.Confidence {
			return ranked[i].lesson.Confidence > ranked[j].lesson.Confidence
		}
		return ranked[i].lesson.ID < ranked[j].lesson.ID
	})
	out := make([]Lesson, 0, min(len(ranked), k.recall))
	for i := 0; i < len(ranked) && i < k.recall; i++ {
		out = append(out, ranked[i].lesson)
	}
	return out, nil
}

func (k *BM25KB) load(ctx context.Context) ([]bm25Doc, error) {
	var docs []bm25Doc
	seen := map[string]struct{}{}
	for _, root := range k.roots {
		for _, file := range listLessonFiles(root) {
			if err := ctx.Err(); err != nil {
				return nil, fmt.Errorf("research: bm25 lookup: %w", err)
			}
			lessons, err := parseLessonFile(file)
			if err != nil {
				continue
			}
			for _, l := range lessons {
				if l.ID != "" {
					if _, dup := seen[l.ID]; dup {
						continue
					}
					seen[l.ID] = struct{}{}
				}
				docs = append(docs, newBM25Doc(l))
			}
		}
	}
	return docs, nil
}

func newBM25Doc(l Lesson) bm25Doc {
	toks := tokenize(l.Pattern + " " + l.Description + " " + l.PreventiveAction + " " + l.ErrorCategory)
	tf := make(map[string]int, len(toks))
	for _, t := range toks {
		tf[t]++
	}
	return bm25Doc{lesson: l, tf: tf, length: len(toks)}
}

func (k *BM25KB) scoreDoc(d bm25Doc, q Query, terms []string, df map[string]int, n int, avgLen float64) float64 {
	var s float64
	if q.Source != "" && q.Source == d.lesson.FailedStep {
		s += stepMatchWeight
	}
	norm := 1.0
	if avgLen > 0 {
		norm = 1 - k.params.B + k.params.B*float64(d.length)/avgLen
	}
	for _, t := range terms {
		tf := float64(d.tf[t])
		if tf == 0 {
			continue
		}
		idf := math.Log(1 + (float64(n)-float64(df[t])+0.5)/(float64(df[t])+0.5))
		s += idf * tf * (k.params.K1 + 1) / (tf + k.params.K1*norm)
	}
	return s
}
