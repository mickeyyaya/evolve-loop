package ship

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxstamps"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipjournal"
)

func shipJournalPath(projectRoot string) string {
	return shipjournal.Path(paths.EvolveDirOf(projectRoot))
}

var marshalJSON = json.Marshal

func appendShipJournal(projectRoot string, e shipjournal.Entry) error {
	line, err := marshalJSON(e.Stamped(time.Now()))
	if err != nil {
		return err
	}
	path := shipJournalPath(projectRoot)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(line, '\n'))
	return errors.Join(werr, f.Close())
}

func readShipJournal(projectRoot string) map[string]shipjournal.Entry {
	entries := map[string]shipjournal.Entry{}
	j, err := shipjournal.Read(shipJournalPath(projectRoot))
	if err != nil {
		return entries
	}
	for _, e := range j.Entries {
		if e.SHA != "" {
			entries[e.SHA] = e
		}
	}
	return entries
}

func journalHasSHA(projectRoot, sha string) bool {
	_, found := readShipJournal(projectRoot)[sha]
	return found
}

func runPushOnly(ctx context.Context, opts *Options, res *RunResult) error {
	if exit, err := opts.run(ctx, "git", []string{"diff", "--cached", "--quiet"}, opts.Stdout, opts.Stderr); err != nil || exit != 0 {
		return fmt.Errorf("ship --push-only: staged changes present — push-only completes an already-committed strand; run a normal `evolve ship` for new work")
	}
	branchOut, err := captureGitOutput(ctx, opts, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return fmt.Errorf("ship --push-only: resolve branch: %w", err)
	}
	branch := strings.TrimSpace(branchOut)
	if err := fetchPushOnlyRefs(ctx, opts, branch); err != nil {
		return err
	}
	aheadOut, err := captureGitOutput(ctx, opts, pushOnlyAheadArgs(branch)...)
	if err != nil {
		return fmt.Errorf("ship --push-only: no origin/%s to compare against: %w", branch, err)
	}
	ahead := strings.Fields(aheadOut)
	if len(ahead) == 0 {
		res.Logs = append(res.Logs, fmt.Sprintf("[ship] PUSH-ONLY: origin/%s already carries HEAD — nothing to push", branch))
		return nil
	}
	var unprovenanced []string
	for _, sha := range ahead {
		if journalHasSHA(opts.ProjectRoot, sha) || isSyncMainMerge(ctx, opts, sha, branch) || isBookkeepingCommit(ctx, opts, sha) {
			continue
		}
		unprovenanced = append(unprovenanced, sha[:min(12, len(sha))])
	}
	if len(unprovenanced) > 0 {
		return fmt.Errorf("ship --push-only: REFUSED — %d ahead commit(s) lack ship provenance (not in %s, not a sync-main reconcile merge, not a bookkeeping commit of a dossier closeout or an inbox stamp): [%s]. Push-only is a recovery for attested strands, never a guard bypass; land un-provenanced work through a normal `evolve ship`",
			len(unprovenanced), shipjournal.FileName, strings.Join(unprovenanced, ", "))
	}
	if opts.DryRun {
		res.Logs = append(res.Logs, fmt.Sprintf("[ship] PUSH-ONLY DRY-RUN: would push %d attested commit(s) to origin/%s; nothing was pushed", len(ahead), branch))
		return nil
	}
	if err := pushWithRepair(ctx, opts, res, landing.PushRequest{Branch: branch, Site: landing.SitePushOnly}); err != nil {
		return err
	}
	res.Logs = append(res.Logs, fmt.Sprintf("[ship] PUSH-ONLY: pushed %d attested commit(s) to origin/%s", len(ahead), branch))
	for _, sha := range ahead {
		if journalHasSHA(opts.ProjectRoot, sha) {
			releaseLandedBindings(ctx, opts, res, sha)
		}
	}
	return nil
}

func pushOnlyBranches(branch string) []string {
	if branch == gitexec.MainBranch {
		return []string{branch}
	}
	return []string{gitexec.MainBranch, branch}
}

func fetchPushOnlyRefs(ctx context.Context, opts *Options, branch string) error {
	args := []string{"fetch", gitexec.Remote}
	for _, b := range pushOnlyBranches(branch) {
		args = append(args, "+refs/heads/"+b+":refs/remotes/"+gitexec.Remote+"/"+b)
	}
	exit, err := opts.run(ctx, "git", args, opts.Stdout, opts.Stderr)
	if err != nil {
		return fmt.Errorf("ship --push-only: REFUSED — git %s did not run (%w); the ahead set needs fresh remote refs, so nothing was pushed",
			strings.Join(args, " "), err)
	}
	if exit != 0 {
		return fmt.Errorf("ship --push-only: REFUSED — git %s exited %d; the ahead set needs fresh remote refs, so nothing was pushed",
			strings.Join(args, " "), exit)
	}
	return nil
}

func pushOnlyAheadArgs(branch string) []string {
	args := []string{"rev-list", "HEAD"}
	for _, b := range pushOnlyBranches(branch) {
		args = append(args, "^"+gitexec.Remote+"/"+b)
	}
	return args
}

func isSyncMainMerge(ctx context.Context, opts *Options, sha, branch string) bool {
	out, err := captureGitOutput(ctx, opts, "rev-list", "--parents", "-n", "1", sha)
	if err != nil {
		return false
	}
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return false
	}
	for _, parent := range fields[1:] {
		if exit, err := opts.run(ctx, "git", []string{"merge-base", "--is-ancestor", parent, "origin/" + branch}, opts.Stdout, opts.Stderr); err == nil && exit == 0 {
			return true
		}
	}
	return false
}

func isBookkeepingCommit(ctx context.Context, opts *Options, sha string) bool {
	parents, err := captureGitOutput(ctx, opts, "rev-list", "--parents", "-n", "1", sha)
	if err != nil || len(strings.Fields(parents)) != 2 {
		return false
	}
	subject, err := captureGitOutput(ctx, opts, "log", "-1", "--format=%s", sha)
	if err != nil {
		return false
	}
	changed, err := captureGitOutput(ctx, opts, "diff-tree", "--no-commit-id", "--name-only", "-r", "--no-renames", sha)
	if err != nil {
		return false
	}
	subject, files := strings.TrimSpace(subject), strings.Fields(changed)
	if dossier.IsCloseoutCommit(subject, files) {
		return true
	}
	stamp, err := inboxstamps.IsStampCommit(ctx, stampGit{opts: opts}, sha, subject)
	return err == nil && stamp
}

type stampGit struct {
	opts *Options
}

func (g stampGit) Capture(ctx context.Context, args ...string) (string, string, int, error) {
	var stdout, stderr bytes.Buffer
	exit, err := g.opts.run(ctx, "git", args, &stdout, &stderr)
	return stdout.String(), stderr.String(), exit, err
}

func ProveBookkeeping(ctx context.Context, projectRoot string, shas []string) []string {
	opts := &Options{ProjectRoot: projectRoot}
	var unproven []string
	for _, sha := range shas {
		if !isBookkeepingCommit(ctx, opts, sha) {
			unproven = append(unproven, sha)
		}
	}
	return unproven
}
