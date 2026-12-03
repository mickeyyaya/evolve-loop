package mainsync_test

import (
	"context"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/counterbudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsync"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func countingGit(dir string, starts *atomic.Int64) gitexec.Git {
	return gitexec.Git{Dir: dir, Exec: func(ctx context.Context, name, wd string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		starts.Add(1)
		return sysexec.DefaultRunner(ctx, name, wd, args, env, stdin, stdout, stderr)
	}}
}

func TestBB4Counter_ProcessStartsPerSyncStayWithinTheRecord(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		behind  bool
		outcome mainsync.Outcome
	}{
		"current":     {behind: false, outcome: mainsync.OutcomeCurrent},
		"fastforward": {behind: true, outcome: mainsync.OutcomeFastForwarded},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tc.behind {
				f.peerCommits("peer.txt", "from origin\n")
			}
			var starts atomic.Int64
			res := mainsync.Run(context.Background(), countingGit(f.plane.Dir, &starts), mainsync.Policy{})
			if res.Outcome != tc.outcome {
				t.Fatalf("outcome = %s, want %s", res.Outcome, tc.outcome)
			}
			record := filepath.Join("testdata", "bb4-counter-"+name+".json")
			if err := counterbudget.Check(record, int(starts.Load())); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		})
	}
}
