package mergegate

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
)

type startCountingExecutor struct {
	starts    int
	rollbacks int
}

func (e *startCountingExecutor) Promote(context.Context, string, string) error {
	e.starts++
	return nil
}

func (e *startCountingExecutor) Rollback(context.Context, string) error {
	e.rollbacks++
	return nil
}

func TestBB4Counter_AnEnforcedPromotionStartsOneExecutorCallWithinTheRecord(t *testing.T) {
	t.Parallel()
	exec := &startCountingExecutor{}
	res := Promoter{Exec: exec}.Promote(context.Background(), PromoteInput{
		Stage: "enforce", Verdict: "PASS", IntegrationBranch: "integration/w1-b1", TargetBranch: "main",
	})
	if !res.Promoted || exec.rollbacks != 0 {
		t.Fatalf("promotion = %+v with %d rollback(s), want promoted with none", res, exec.rollbacks)
	}
	if err := counterbudget.Check(filepath.Join("testdata", "bb4-counter-promote.json"), exec.starts+exec.rollbacks); err != nil {
		t.Fatalf("promote: %v", err)
	}
}
