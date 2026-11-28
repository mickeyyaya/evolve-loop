package research

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

var ErrNoFlipMargin = errors.New("research: flip margin must have positive recall and mrr")

type FlipMargin struct {
	Recall float64 `json:"recall"`
	MRR    float64 `json:"mrr"`
}

type FlipDecision struct {
	Baseline  RecallScore `json:"baseline"`
	Candidate RecallScore `json:"candidate"`
	Margin    FlipMargin  `json:"margin"`
	Flip      bool        `json:"flip"`
}

func LoadFlipMargin(path string) (FlipMargin, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return FlipMargin{}, fmt.Errorf("read flip margin %s: %w", path, err)
	}
	var m FlipMargin
	if err := json.Unmarshal(raw, &m); err != nil {
		return FlipMargin{}, fmt.Errorf("parse flip margin %s: %w", path, err)
	}
	if m.Recall <= 0 || m.MRR <= 0 {
		return FlipMargin{}, ErrNoFlipMargin
	}
	return m, nil
}

func JudgeFlip(ctx context.Context, baseline, candidate KB, set GoldSet, k int, m FlipMargin) (FlipDecision, error) {
	baseScore, err := ScoreRecall(ctx, baseline, set, k)
	if err != nil {
		return FlipDecision{}, fmt.Errorf("research: baseline score: %w", err)
	}
	candScore, err := ScoreRecall(ctx, candidate, set, k)
	if err != nil {
		return FlipDecision{}, fmt.Errorf("research: candidate score: %w", err)
	}
	return FlipDecision{
		Baseline:  baseScore,
		Candidate: candScore,
		Margin:    m,
		Flip:      BeatsBaseline(baseScore, candScore, m),
	}, nil
}

func BeatsBaseline(baseline, candidate RecallScore, m FlipMargin) bool {
	if baseline.K != candidate.K || baseline.Queries != candidate.Queries {
		return false
	}
	if m.Recall <= 0 || m.MRR <= 0 {
		return false
	}
	return candidate.Recall-baseline.Recall >= m.Recall && candidate.MRR-baseline.MRR >= m.MRR
}
