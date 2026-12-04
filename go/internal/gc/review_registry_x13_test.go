package gc

import (
	"context"
	"slices"
	"testing"
)

type orphanReviewCheck struct{}

func (orphanReviewCheck) Name() string { return "orphan-check" }

func (orphanReviewCheck) Scan(context.Context, CheckContext) ([]CheckItem, error) {
	return nil, nil
}

func (orphanReviewCheck) Apply(context.Context, CheckContext) error { return nil }

func TestX13Review_EveryRegisteredCheckHasAReviewRow(t *testing.T) {
	t.Parallel()
	registered := DefaultChecks()
	if len(registered) == 0 {
		t.Fatal("the registry holds no check")
	}
	if missing := missingReviewRows(registered); len(missing) != 0 {
		t.Errorf("registered checks with no review row: %v", missing)
	}
}

func TestX13Review_ACheckWithNoReviewRowIsNamedByTheGuard(t *testing.T) {
	t.Parallel()
	registered := append(DefaultChecks(), orphanReviewCheck{})
	got := missingReviewRows(registered)
	if !slices.Equal(got, []string{"orphan-check"}) {
		t.Errorf("missingReviewRows named %v, want exactly [orphan-check]", got)
	}
}
