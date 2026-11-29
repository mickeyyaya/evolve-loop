package integration

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const bb4Tip = "1111111111111111111111111111111111111111"

func bb4Counting(inner GitFunc, starts *atomic.Int64) GitFunc {
	return func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		starts.Add(1)
		return inner(ctx, dir, stdin, args...)
	}
}

func bb4Canned(out string) GitFunc {
	return func(context.Context, string, string, ...string) (string, error) { return out, nil }
}

func bb4CheckRecord(t *testing.T, name string, starts *atomic.Int64) {
	t.Helper()
	record := filepath.Join("testdata", "bb4-counter-"+name+".json")
	if err := counterbudget.Check(record, int(starts.Load())); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestBB4Counter_ProcessStartsPerOperationStayWithinTheRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	cases := map[string]func(t *testing.T, starts *atomic.Int64){
		"compose": func(t *testing.T, starts *atomic.Int64) {
			f := newComposeFixture(t)
			rec := f.lane(t, 501, map[string]string{"a.txt": "a\n"})
			batch := f.batch(t)
			repo := Repo{Dir: f.g.Dir, Git: bb4Counting(SysGit(), starts)}
			c := Composer{Repo: repo, Stage: policy.FleetIntegrationEnforce, Gate: (&gateLog{}).gate}
			if _, err := c.Compose(ctx, batch, rec); err != nil {
				t.Fatalf("Compose: %v", err)
			}
		},
		"patch-id": func(t *testing.T, starts *atomic.Int64) {
			f := newComposeFixture(t)
			repo := Repo{Dir: f.g.Dir, Git: bb4Counting(SysGit(), starts)}
			if _, err := repo.PatchID(ctx, f.base); err != nil {
				t.Fatalf("PatchID: %v", err)
			}
		},
		"sync-moved": func(t *testing.T, starts *atomic.Int64) {
			origin := gittest.Bare(t)
			work := gittest.Clone(t, origin.Dir)
			work.Write("a.txt", "a\n")
			work.Git("add", ".")
			work.Git("commit", "-q", "-m", "one")
			work.Git("push", "-q", "origin", "HEAD:refs/heads/main")
			other := gittest.Clone(t, origin.Dir)
			other.Write("b.txt", "b\n")
			other.Git("add", ".")
			other.Git("commit", "-q", "-m", "two")
			other.Git("push", "-q", "origin", "HEAD:refs/heads/main")
			got, err := SyncToOrigin(ctx, Repo{Dir: work.Dir, Git: bb4Counting(SysGit(), starts)})
			if err != nil || got != SyncMoved {
				t.Fatalf("SyncToOrigin = %q, %v, want %q", got, err, SyncMoved)
			}
		},
		"main-head": func(t *testing.T, starts *atomic.Int64) {
			m := GitMain{Repo: Repo{Git: bb4Counting(bb4Canned(bb4Tip+"\trefs/heads/main\n"), starts)}}
			if _, err := m.Head(ctx); err != nil {
				t.Fatalf("Head: %v", err)
			}
		},
		"fast-forward": func(t *testing.T, starts *atomic.Int64) {
			m := GitMain{Repo: Repo{Git: bb4Counting(bb4Canned(""), starts)}}
			if err := m.FastForward(ctx, bb4Tip); err != nil {
				t.Fatalf("FastForward: %v", err)
			}
		},
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var starts atomic.Int64
			op(t, &starts)
			if starts.Load() == 0 {
				t.Fatalf("%s: the operation started no process", name)
			}
			bb4CheckRecord(t, name, &starts)
		})
	}
}
