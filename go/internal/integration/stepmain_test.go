package integration

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func stepRecorder(err error) (func(context.Context, string) error, *[]string) {
	var seen []string
	return func(_ context.Context, commit string) error {
		seen = append(seen, commit)
		return err
	}, &seen
}

func TestStepMainCI_CallsTheStepWithTheWatchedTipAfterAKnownVerdict(t *testing.T) {
	t.Parallel()
	for _, verdict := range []Verdict{Green, Red} {
		step, seen := stepRecorder(nil)
		inner := &mainCIStub{verdict: verdict}

		got, err := StepMainCI{MainCI: inner, After: step}.Watch(context.Background(), PR{Tip: sha('a')})

		if got != verdict || err != nil || !slices.Equal(*seen, []string{sha('a')}) {
			t.Errorf("%s: verdict=%q err=%v steps=%v; want the verdict and one step at the tip", verdict, got, err, *seen)
		}
	}
}

func TestStepMainCI_CallsNoStepWhenTheVerdictIsUnknown(t *testing.T) {
	t.Parallel()
	step, seen := stepRecorder(nil)
	pending := errors.New("pending")

	_, err := StepMainCI{MainCI: &mainCIStub{err: pending}, After: step}.Watch(context.Background(), PR{Tip: sha('a')})

	if !errors.Is(err, pending) || len(*seen) != 0 {
		t.Errorf("err=%v steps=%v; want the watch error and no step", err, *seen)
	}
}

func TestStepMainCI_ReturnsAStepErrorWithTheVerdictItJudged(t *testing.T) {
	t.Parallel()
	boom := errors.New("step failed")
	step, _ := stepRecorder(boom)

	got, err := StepMainCI{MainCI: &mainCIStub{verdict: Red}, After: step}.Watch(context.Background(), PR{Tip: sha('a')})

	if !errors.Is(err, boom) || got != Red {
		t.Errorf("verdict=%q err=%v; want the red verdict and the step error", got, err)
	}
}

func TestStepMain_CallsTheStepAfterTheFastForwardOnly(t *testing.T) {
	t.Parallel()
	step, seen := stepRecorder(nil)
	inner := &fakeMain{head: sha('0')}

	err := StepMain{Main: inner, After: step}.FastForward(context.Background(), sha('b'))

	if err != nil || !slices.Equal(inner.landed, []string{sha('b')}) || !slices.Equal(*seen, []string{sha('b')}) {
		t.Errorf("err=%v landed=%v steps=%v; want the move, then one step at the new head", err, inner.landed, *seen)
	}
}

func TestStepMain_CallsNoStepWhenTheFastForwardFails(t *testing.T) {
	t.Parallel()
	step, seen := stepRecorder(nil)
	moveErr := errors.New("not a fast-forward")

	err := StepMain{Main: &fakeMain{head: sha('0'), ffErr: moveErr}, After: step}.FastForward(context.Background(), sha('b'))

	if !errors.Is(err, moveErr) || len(*seen) != 0 {
		t.Errorf("err=%v steps=%v; want the move error and no step", err, *seen)
	}
}

func TestStepMain_ReturnsAStepErrorAfterTheLanding(t *testing.T) {
	t.Parallel()
	boom := errors.New("step failed")
	step, _ := stepRecorder(boom)
	inner := &fakeMain{head: sha('0')}

	err := StepMain{Main: inner, After: step}.FastForward(context.Background(), sha('b'))

	if !errors.Is(err, boom) || len(inner.landed) != 1 {
		t.Errorf("err=%v landed=%v; want the step error and a landing that already happened", err, inner.landed)
	}
}
