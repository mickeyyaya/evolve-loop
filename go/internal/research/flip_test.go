package research

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func goldScore(k, queries int, recall, mrr float64) RecallScore {
	return RecallScore{K: k, Queries: queries, Recall: recall, MRR: mrr}
}

func TestFlip_BeatsBaselineIsADataRule(t *testing.T) {
	base := goldScore(5, 36, 0.5, 0.5)
	margin := FlipMargin{Recall: 0.0625, MRR: 0.0625}
	cases := []struct {
		name      string
		baseline  RecallScore
		candidate RecallScore
		margin    FlipMargin
		want      bool
	}{
		{"beats both by more than the margin", base, goldScore(5, 36, 0.625, 0.625), margin, true},
		{"beats both by exactly the margin", base, goldScore(5, 36, 0.5625, 0.5625), margin, true},
		{"beats recall only", base, goldScore(5, 36, 0.625, 0.5), margin, false},
		{"beats mrr only", base, goldScore(5, 36, 0.5, 0.625), margin, false},
		{"below the margin on recall", base, goldScore(5, 36, 0.53125, 0.625), margin, false},
		{"below the margin on mrr", base, goldScore(5, 36, 0.625, 0.53125), margin, false},
		{"equal to the baseline", base, base, margin, false},
		{"worse than the baseline", base, goldScore(5, 36, 0.25, 0.25), margin, false},
		{"zero margin never flips", base, goldScore(5, 36, 0.75, 0.75), FlipMargin{}, false},
		{"zero recall margin never flips", base, goldScore(5, 36, 0.75, 0.75), FlipMargin{MRR: 0.0625}, false},
		{"negative margin never flips", base, goldScore(5, 36, 0.75, 0.75), FlipMargin{Recall: -1, MRR: -1}, false},
		{"different k is not comparable", base, goldScore(3, 36, 0.75, 0.75), margin, false},
		{"different query count is not comparable", base, goldScore(5, 12, 0.75, 0.75), margin, false},
	}
	for _, tc := range cases {
		if got := BeatsBaseline(tc.baseline, tc.candidate, tc.margin); got != tc.want {
			t.Errorf("%s: BeatsBaseline = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFlip_FlipMarginRoundTripsAsJSONData(t *testing.T) {
	raw, err := json.Marshal(FlipMargin{Recall: 0.05, MRR: 0.03})
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]float64
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back["recall"] != 0.05 || back["mrr"] != 0.03 {
		t.Errorf("FlipMargin JSON = %s, want keys recall and mrr", raw)
	}
}

func TestGoldSet_ShadowStageMeasuresBothRankersAndPlanScoreEqualsBaseline(t *testing.T) {
	set, err := LoadGoldSet(filepath.Join("testdata", "gold_set.json"))
	if err != nil {
		t.Fatalf("LoadGoldSet: %v", err)
	}
	roots := []string{filepath.Join("testdata", "gold_corpus")}
	ctx := context.Background()

	baseline, err := ScoreRecall(ctx, NewFileKBWithRecall(roots, 5), set, 5)
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	var recorded struct {
		Recall float64 `json:"recall_at_5"`
		MRR    float64 `json:"mrr"`
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "gold_baseline.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &recorded); err != nil {
		t.Fatal(err)
	}
	if math.Abs(baseline.Recall-recorded.Recall) > 1e-9 || math.Abs(baseline.MRR-recorded.MRR) > 1e-9 {
		t.Fatalf("FileKB baseline %+v differs from testdata/gold_baseline.json %+v", baseline, recorded)
	}

	shadowPath := filepath.Join(t.TempDir(), "kb-shadow.ndjson")
	shadow, err := NewKB(KBConfig{Roots: roots, RecallK: 5, Stage: StageShadow, ShadowPath: shadowPath, Graph: emptyGraph(t)})
	if err != nil {
		t.Fatalf("NewKB shadow: %v", err)
	}
	planScore, err := ScoreRecall(ctx, shadow, set, 5)
	if err != nil {
		t.Fatalf("shadow score: %v", err)
	}
	if planScore != baseline {
		t.Errorf("shadow-stage plan score %+v differs from baseline %+v", planScore, baseline)
	}
	if got := len(readShadowRecords(t, shadowPath)); got != len(set.Queries) {
		t.Errorf("shadow log has %d records, want one per gold query (%d)", got, len(set.Queries))
	}

	fused, err := NewFusedKB(5, RRFDefaultK, NewBM25KB(roots, 20), NewFileKBWithRecall(roots, 20))
	if err != nil {
		t.Fatalf("NewFusedKB: %v", err)
	}
	for name, kb := range map[string]KB{"bm25": NewBM25KB(roots, 5), "fused": fused} {
		s, err := ScoreRecall(ctx, kb, set, 5)
		if err != nil {
			t.Fatalf("%s score: %v", name, err)
		}
		if s.Queries != len(set.Queries) || s.Recall < 0 || s.Recall > 1 || s.MRR < 0 || s.MRR > 1 || s.Recall == 0 {
			t.Errorf("%s score %+v is not a measurement of the gold set", name, s)
		}
	}
}
