package landcmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

const (
	localRunFirstAttempt = 1
	localRunsScanLimit   = 200
)

var errLocalRunsTarget = errors.New("landcmd: the local verdict records resolve only a sha target")

var errLocalRunsNoTarget = errors.New("landcmd: no sha target was resolved, so no record can run again")

var errLocalRunsRunMismatch = errors.New("landcmd: the run id is not the record of the resolved target")

type localRuns struct {
	ci     integration.LocalCI
	target string
}

func NewLocalRuns(ci integration.LocalCI) ciwatch.ClassifySource {
	return &localRuns{ci: ci}
}

func (l *localRuns) git(ctx context.Context, args ...string) (string, error) {
	return l.ci.Repo.Git(ctx, l.ci.Repo.Dir, "", args...)
}

func (l *localRuns) statusOf(rec integration.VerdictRecord, attempt int) ciwatch.RunStatus {
	conclusion := ciwatch.ConclusionSuccess
	if rec.Verdict == integration.Red {
		conclusion = ciwatch.ConclusionFailure
	}
	return ciwatch.RunStatus{
		Status: ciwatch.StatusCompleted, Conclusion: conclusion, RunID: rec.FinishedAt.Unix(),
		RunURL: integration.VerdictPath(l.ci.Dir, rec.Commit), HeadSHA: rec.Commit, Attempt: attempt,
		CreatedAt: rec.FinishedAt, FailingTests: failingRows(rec),
	}
}

func failingRows(rec integration.VerdictRecord) []ciwatch.FailingTest {
	if rec.Verdict != integration.Red {
		return nil
	}
	var rows []ciwatch.FailingTest
	for _, key := range core.FloorRedKeys(rec) {
		row := ciwatch.FailingTest{Package: key.Package, Test: key.Test, Jobs: rec.Red}
		if core.IsFloorKey(key) {
			row.Step, row.Jobs = key.Test, []string{key.Test}
		}
		rows = append(rows, row)
	}
	return rows
}

func (l *localRuns) LatestRunOn(_ context.Context, sha string) (ciwatch.RunStatus, error) {
	rec, coverage, err := l.ci.Read(sha)
	if err != nil || coverage != integration.Covers {
		return ciwatch.RunStatus{}, err
	}
	return l.statusOf(rec, localRunFirstAttempt), nil
}

func (l *localRuns) Resolve(ctx context.Context, t ciwatch.Target) (ciwatch.Change, error) {
	ch := ciwatch.Change{Target: t}
	if t.Kind != ciwatch.TargetSHA {
		return ch, fmt.Errorf("%w: %s", errLocalRunsTarget, t)
	}
	head, err := l.git(ctx, "rev-parse", "--verify", "--end-of-options", t.Value+"^{commit}")
	if err != nil {
		return ch, fmt.Errorf("landcmd: resolve %s: %w", t, err)
	}
	ch.HeadSHA, l.target = strings.TrimSpace(head), strings.TrimSpace(head)
	if ch.Run, err = l.LatestRunOn(ctx, ch.HeadSHA); err != nil {
		return ch, err
	}
	parents, err := l.git(ctx, "rev-list", "--parents", "-n", "1", "--end-of-options", ch.HeadSHA)
	if err != nil {
		return ch, fmt.Errorf("landcmd: read the parent of %s: %w", ch.HeadSHA, err)
	}
	if fields := strings.Fields(parents); len(fields) > 1 {
		ch.BaseSHA = fields[1]
		ch.Files, err = l.changedFiles(ctx, ch.BaseSHA, ch.HeadSHA)
	}
	return ch, err
}

func (l *localRuns) changedFiles(ctx context.Context, from, to string) ([]string, error) {
	out, err := l.git(ctx, "diff-tree", "-r", "--name-only", "-z", "--end-of-options", from, to)
	if err != nil {
		return nil, fmt.Errorf("landcmd: list the paths from %s to %s: %w", from, to, err)
	}
	var files []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

func (l *localRuns) MainRunsBefore(ctx context.Context, before time.Time, limit int) ([]ciwatch.RunStatus, error) {
	head, err := integration.LocalMain{Repo: l.ci.Repo}.Head(ctx)
	if err != nil {
		return nil, err
	}
	out, err := l.git(ctx, "rev-list", "--first-parent", "-n", fmt.Sprint(localRunsScanLimit), "--end-of-options", head)
	if err != nil {
		return nil, fmt.Errorf("landcmd: walk the first parents of %s: %w", head, err)
	}
	var runs []ciwatch.RunStatus
	for _, sha := range strings.Fields(out) {
		if len(runs) >= limit {
			break
		}
		run, err := l.LatestRunOn(ctx, sha)
		if err != nil {
			return nil, err
		}
		if run.RunID != 0 && run.CreatedAt.Before(before) {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

func (l *localRuns) RerunFailed(ctx context.Context, runID int64, afterAttempt int, _, _ time.Duration) (ciwatch.RunStatus, error) {
	if l.target == "" {
		return ciwatch.RunStatus{}, errLocalRunsNoTarget
	}
	current, err := l.LatestRunOn(ctx, l.target)
	if err != nil {
		return ciwatch.RunStatus{}, err
	}
	if current.RunID != runID {
		return ciwatch.RunStatus{}, fmt.Errorf("%w: run %d, the record of %s is run %d", errLocalRunsRunMismatch, runID, l.target, current.RunID)
	}
	rec, err := l.ci.RerunRecord(ctx, integration.PR{Tip: l.target})
	if err != nil {
		return ciwatch.RunStatus{}, err
	}
	return l.statusOf(rec, afterAttempt+1), nil
}
