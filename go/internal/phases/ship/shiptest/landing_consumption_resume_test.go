//go:build integration

package shiptest_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/shiptest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func stopBeforeTheCommitObject() sysexec.RunFunc {
	return func(ctx context.Context, name, cwd string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if name == "git" && slices.Contains(args, "commit-tree") {
			return 128, nil
		}
		return sysexec.DefaultRunner(ctx, name, cwd, args, env, stdin, stdout, stderr)
	}
}

func (l landingLane) landedFiles(t *testing.T, commit string) string {
	t.Helper()
	return shiptest.RunGitOut(t, l.Repo, "show", "--name-status", "--format=", commit)
}

func TestRun_AStopBetweenTheInboxConsumptionAndTheLandingRecordLeavesNoStrandedConsumption(t *testing.T) {
	t.Parallel()
	l := laneReadyToLand(t)

	_, err := runShip(t, l.Repo, l.options(stopBeforeTheCommitObject(), &shiptest.SleepLog{}))

	shiptest.WantShipErr(t, err, core.CodeGitCommitFailed, core.ShipClassPrecondition, "")
	if _, found := shiptest.ReadIntentAt(t, l.IntentFile()); found {
		t.Fatalf("precondition: the stop came before the landing record, so no intent may exist at %s", l.IntentFile())
	}
	if _, statErr := os.Stat(filepath.Join(l.WT, ".evolve", "inbox", "consumed", filepath.Base(shiptest.LandingItem))); statErr != nil {
		t.Fatalf("precondition: the first ship must leave the inbox consumption staged in the lane: %v", statErr)
	}

	res, err := runShip(t, l.Repo, l.options(sysexec.DefaultRunner, &shiptest.SleepLog{}))

	if err != nil || res.ExitCode != ship.ExitOK {
		t.Fatalf("the second ship must land the audited change, got exit=%d err=%v logs=%v", res.ExitCode, err, res.Logs)
	}
	if got := shiptest.RemoteHeadSHA(t, l.Repo); got != res.CommitSHA || res.CommitSHA == l.Base {
		t.Errorf("origin=%s result=%s base=%s, want the audited landing on origin", got, res.CommitSHA, l.Base)
	}
	files := l.landedFiles(t, res.CommitSHA)
	for _, want := range []string{"fixture.txt", "consumed/" + filepath.Base(shiptest.LandingItem)} {
		if !strings.Contains(files, want) {
			t.Errorf("landed files %q lack %q", files, want)
		}
	}
}

func TestRun_ANormalLandingCarriesTheConsumedItemInTheLandingCommit(t *testing.T) {
	t.Parallel()
	l := laneReadyToLand(t)

	res, err := runShip(t, l.Repo, l.options(sysexec.DefaultRunner, &shiptest.SleepLog{}))

	if err != nil || res.ExitCode != ship.ExitOK {
		t.Fatalf("the landing must succeed, got exit=%d err=%v logs=%v", res.ExitCode, err, res.Logs)
	}
	files := l.landedFiles(t, res.CommitSHA)
	base := filepath.Base(shiptest.LandingItem)
	if !strings.Contains(files, "D\t"+shiptest.LandingItem) || !strings.Contains(files, "A\t.evolve/inbox/consumed/"+base) {
		t.Errorf("landed files %q must move the inbox item into consumed/", files)
	}
	if !shiptest.ContainsLog(res.Logs, "consumed inbox item") {
		t.Errorf("logs %v lack the consumption line", res.Logs)
	}
}
