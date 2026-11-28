package ship

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func carriedOverASecondMain(t *testing.T) laneCarriedOntoAPeer {
	t.Helper()
	c := auditedLaneThenMainMoved(t)
	writeCarry(t, c.lane, c.ref, c.lane.tree0)
	rev := func(dir string, args ...string) string { return strings.TrimSpace(runGitOut(t, dir, args...)) }
	mustWrite(t, filepath.Join(c.lane.repo, "later.txt"), "a later peer\n")
	runGit(t, c.lane.repo, "add", "later.txt")
	runGit(t, c.lane.repo, "-c", "commit.gpgsign=false", "commit", "-q", "-m", "later peer")
	base2 := rev(c.lane.repo, "rev-parse", "HEAD")
	wt := c.lane.worktree
	runGit(t, wt, "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "carrier")
	runGit(t, wt, "-c", "commit.gpgsign=false", "rebase", "-q", base2)
	runGit(t, wt, "reset", "-q", "--soft", base2)
	c.lane.base1, c.lane.tree1 = base2, rev(wt, "write-tree")
	return c
}

func TestVerifyAuditBinding_ASecondMovedMainShipsOnTheLatestCarryOfTheSameAudit(t *testing.T) {
	t.Parallel()
	c := carriedOverASecondMain(t)
	writeCarry(t, c.lane, c.ref, c.lane.tree0)

	res, err := c.ship(t)

	if err != nil {
		t.Fatalf("verifyAuditBinding = %v; the latest carry of the audit names the second main and re-proves the audited change from the audited base, so the audit re-binds with no audit round", err)
	}
	if logs := strings.Join(res.Logs, "\n"); !strings.Contains(logs, "re-bound to "+c.lane.base1) {
		t.Errorf("logs = %q, want the binding to name the second main %s", logs, c.lane.base1)
	}
}

func TestVerifyAuditBinding_ASecondMovedMainRefusesTheEarlierCarryThatNamesTheFirstMain(t *testing.T) {
	t.Parallel()
	c := carriedOverASecondMain(t)

	_, err := c.ship(t)

	wantShipErr(t, err, core.CodeAuditBindingHeadMoved, core.ShipClassPrecondition, "carry not re-bound: the carry of cycle 1715 names main at ")
}
