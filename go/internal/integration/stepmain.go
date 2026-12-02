package integration

import "context"

type StepMainCI struct {
	MainCI
	After func(ctx context.Context, commit string) error
}

func (c StepMainCI) Watch(ctx context.Context, pr PR) (Verdict, error) {
	verdict, err := c.MainCI.Watch(ctx, pr)
	if err != nil {
		return verdict, err
	}
	return verdict, c.After(ctx, pr.Tip)
}

type StepMain struct {
	Main
	After func(ctx context.Context, commit string) error
}

func (m StepMain) FastForward(ctx context.Context, tip string) error {
	if err := m.Main.FastForward(ctx, tip); err != nil {
		return err
	}
	return m.After(ctx, tip)
}
