package integration

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
)

func TestLocalCIWatchKeepsTheTokensOfEachTierBesideItsSeconds(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Green: true, Tokens: 6}, nil }}
	vet := &scriptedTier{name: "vet", reply: func(int) (TestOutcome, error) { return TestOutcome{Green: true, Tokens: 6}, nil }}
	ci := newScriptedCI(t, build, vet)
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('f')}); err != nil {
		t.Fatal(err)
	}
	rec, _, err := ci.Read(sha('f'))
	if err != nil || len(rec.Tiers) != 2 || rec.Tiers[0].Tokens != 6 || rec.Tiers[1].Tokens != 6 || rec.Tiers[0].Seconds != 2 {
		t.Fatalf("record = %+v, %v; want two tiers with tokens 6 beside their seconds", rec, err)
	}
}

func TestLocalCIRerunKeepsTheTokensOfEachKeptTierAndStampsTheNewTier(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Green: true, Tokens: 6}, nil }}
	flaky := &scriptedTier{name: "flaky", reply: func(call int) (TestOutcome, error) {
		return TestOutcome{Green: call > 1, Tokens: 4 + call}, nil
	}}
	ci := newScriptedCI(t, build, flaky)
	pr := PR{Tip: sha('a')}
	if _, err := ci.Watch(context.Background(), pr); err != nil {
		t.Fatal(err)
	}
	build.reply = func(int) (TestOutcome, error) { return TestOutcome{Green: true, Tokens: 99}, nil }
	rec, err := ci.RerunRecord(context.Background(), pr)
	if err != nil || len(rec.Tiers) != 2 || rec.Tiers[0].Tokens != 6 || rec.Tiers[1].Tokens != 6 {
		t.Fatalf("rerun record = %+v, %v; want the kept build tier at tokens 6 and the new flaky tier at tokens 6", rec, err)
	}
}

func TestL2Pack_EachStepRecordsTheKOfItsContext(t *testing.T) {
	t.Parallel()
	checkout := func(context.Context, string) (string, func(), error) { return "/tree", func() {}, nil }
	run := func(context.Context, string, ...string) (string, int, error) { return "", 0, nil }
	for _, step := range L2Pack(checkout, run) {
		out, err := step.Run(lanebudget.WithProcs(context.Background(), 6), "tip", step.Name)
		if err != nil || out.Tokens != 6 {
			t.Errorf("step %s = %+v, %v, want Tokens 6", step.Name, out, err)
		}
		bare, err := step.Run(context.Background(), "tip", step.Name)
		if err != nil || bare.Tokens != 0 {
			t.Errorf("step %s with no k = %+v, %v, want Tokens 0", step.Name, bare, err)
		}
	}
}
