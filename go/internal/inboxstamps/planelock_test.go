package inboxstamps

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func freeLock(context.Context) (func(), error) { return func() {}, nil }

type lockProbe struct {
	events []string
	err    error
}

func (p *lockProbe) lock(context.Context) (func(), error) {
	if p.err != nil {
		return nil, p.err
	}
	p.events = append(p.events, "lock")
	return func() { p.events = append(p.events, "unlock") }, nil
}

type eventGit struct {
	probe *lockProbe
}

func (g eventGit) Capture(_ context.Context, args ...string) (string, string, int, error) {
	g.probe.events = append(g.probe.events, args[0])
	return "", "", 0, nil
}

var deadline = errors.New("lock wait deadline")

func commitVerbs(probe *lockProbe) map[string]func(PlaneLock) error {
	g := eventGit{probe: probe}
	ctx := context.Background()
	stamp := Stamp{Path: ".evolve/inbox/a.json"}
	return map[string]func(PlaneLock) error{
		"CommitKept":   func(l PlaneLock) error { return Plan{Kept: []Stamp{stamp}}.CommitKept(ctx, g, l) },
		"CommitReplay": func(l PlaneLock) error { return Plan{Replay: []Stamp{stamp}}.CommitReplay(ctx, g, l) },
		"CommitMoves": func(l PlaneLock) error {
			return CommitMoves(ctx, g, l, []Move{{Path: ".evolve/inbox/a.json", QuarantinePath: ".evolve/inbox/quarantine/a.json"}})
		},
		"commitPaths": func(l PlaneLock) error { return commitPaths(ctx, g, l, "msg", []string{"a"}) },
	}
}

func TestCommitVerbs_TakeThePlaneLockAroundEveryGitWrite(t *testing.T) {
	t.Parallel()
	for name := range commitVerbs(&lockProbe{}) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			probe := &lockProbe{}
			if err := commitVerbs(probe)[name](probe.lock); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(probe.events) < 3 || probe.events[0] != "lock" || probe.events[len(probe.events)-1] != "unlock" || !slices.Contains(probe.events, "commit") {
				t.Fatalf("%s events = %v, want lock, the git writes, unlock", name, probe.events)
			}
			if locks := slices.DeleteFunc(slices.Clone(probe.events), func(e string) bool { return e != "lock" }); len(locks) != 1 {
				t.Fatalf("%s took the lock more than once: %v", name, probe.events)
			}
		})
	}
}

func TestCommitVerbs_ANilLockPortRefusesBeforeAnyGitWrite(t *testing.T) {
	t.Parallel()
	for name := range commitVerbs(&lockProbe{}) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			probe := &lockProbe{}
			err := commitVerbs(probe)[name](nil)
			if !errors.Is(err, ErrNoPlaneLock) || len(probe.events) != 0 {
				t.Fatalf("%s: err = %v, git calls = %v; want ErrNoPlaneLock and none", name, err, probe.events)
			}
		})
	}
}

func TestCommitVerbs_ALockThatTimesOutRefusesBeforeAnyGitWrite(t *testing.T) {
	t.Parallel()
	for name := range commitVerbs(&lockProbe{}) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			probe := &lockProbe{err: deadline}
			err := commitVerbs(probe)[name](probe.lock)
			if !errors.Is(err, deadline) || len(probe.events) != 0 {
				t.Fatalf("%s: err = %v, git calls = %v; want the deadline and none", name, err, probe.events)
			}
		})
	}
}

func TestCommitVerbs_NothingToCommitNeedsNoLock(t *testing.T) {
	t.Parallel()
	probe := &lockProbe{}
	g := eventGit{probe: probe}
	ctx := context.Background()
	if err := (Plan{}).CommitKept(ctx, g, nil); err != nil {
		t.Fatal(err)
	}
	if err := (Plan{}).CommitReplay(ctx, g, nil); err != nil {
		t.Fatal(err)
	}
	if err := CommitMoves(ctx, g, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(probe.events) != 0 {
		t.Fatalf("calls = %v, want none", probe.events)
	}
}
