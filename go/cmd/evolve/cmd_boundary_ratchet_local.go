package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func (r ratchetLocalRound) land() (err error) {
	dir, err := r.mkTemp("", "evolve-ratchet-tighten-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	r.wt = filepath.Join(dir, "main")
	if err := runGitSteps(r.root, []string{"worktree", "add", "--quiet", "--detach", r.wt, r.main.Ref}); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, runGitSteps(r.root, []string{"worktree", "remove", "--force", r.wt})) }()
	return r.run()
}

type localTighten struct {
	tight      bool
	branch     string
	head       string
	scanReason string
}

type ratchetLocalRound struct {
	root, wt string
	main     mainsource.Main
	stdout   io.Writer
	stderr   io.Writer
	mkTemp   func(dir, pattern string) (string, error)
}

type localRoundResult struct {
	stage      policy.RatchetMergeStage
	stageErr   error
	out        localTighten
	proposeErr error
}

func (r ratchetLocalRound) run() error {
	res := localRoundResult{}
	res.stage, res.stageErr = ratchetStage(r.root)
	res.out, res.proposeErr = tightenOnBranch(r.wt, r.stdout)
	if res.stage != policy.RatchetMergeOff {
		emitRatchetRecordDecision(r.root, r.stderr, r.settle(res))
	}
	return res.proposeErr
}

func tightenOnBranch(wt string, stdout io.Writer) (localTighten, error) {
	module := filepath.Join(wt, "go")
	all, err := regenerateLists(module)
	if err != nil {
		return localTighten{}, err
	}
	changed := changedLists(all)
	if len(changed) == 0 {
		fmt.Fprintln(stdout, "ratchet tighten: tight")
		return localTighten{tight: true}, nil
	}
	paths, changes, err := writeTightenedLists(module, changed)
	var scanErr *ratchetScanError
	if errors.As(err, &scanErr) {
		return localTighten{scanReason: scanErr.reason}, err
	}
	if err != nil {
		return localTighten{}, err
	}
	if err := runGitSteps(wt, append([]string{"commit", "--quiet", "-m", ratchetTightenMessage, "--"}, paths...)); err != nil {
		return localTighten{}, err
	}
	return branchKeeper{wt: wt, stdout: stdout}.keepOrMove(ratchetBranchPrefix+time.Now().UTC().Format("2006-01-02"), changes)
}

type branchKeeper struct {
	wt     string
	stdout io.Writer
}

func (k branchKeeper) keepOrMove(branch string, changes []string) (localTighten, error) {
	wt, stdout := k.wt, k.stdout
	head, err := ratchetCmd(wt, "git", "rev-parse", "HEAD")
	if err != nil {
		return localTighten{}, err
	}
	tree, err := ratchetCmd(wt, "git", "rev-parse", "HEAD^{tree}")
	if err != nil {
		return localTighten{}, err
	}
	ref := "refs/heads/" + branch
	if kept, err := ratchetCmd(wt, "git", "rev-parse", "--verify", "--quiet", ref+"^{tree}"); err == nil && kept == tree {
		tip, err := ratchetCmd(wt, "git", "rev-parse", ref)
		fmt.Fprintf(stdout, "ratchet tighten: unchanged, kept branch %s\n", branch)
		return localTighten{branch: branch, head: tip}, err
	}
	if err := runGitSteps(wt, []string{"update-ref", ref, head}); err != nil {
		return localTighten{}, err
	}
	fmt.Fprintln(stdout, strings.Join(changes, "\n"))
	fmt.Fprintf(stdout, "ratchet tighten: committed branch %s\n", branch)
	return localTighten{branch: branch, head: head}, nil
}

func (r ratchetLocalRound) settle(res localRoundResult) ratchetDecision {
	out := res.out
	d := ratchetDecision{stage: string(res.stage), decision: decisionNone, headGate: gateSkipped, contentGate: gateSkipped, scans: gateSkipped, candidate: gateSkipped}
	if refused, ok := (roundVerdict{res.stageErr, out.scanReason, res.proposeErr}).refusal(d); ok {
		return refused
	}
	if out.tight {
		return d
	}
	d.head, d.scans, d.headGate, d.contentGate, d.candidate = out.head, gatePass, gatePass, gatePass, gatePass
	if res.stage != policy.RatchetMergeEnforce {
		fmt.Fprintf(r.stdout, "ratchet record: would record branch %s\n", out.branch)
		d.decision = decisionWould
		return d
	}
	return r.record(d, out.branch)
}

func (r ratchetLocalRound) record(d ratchetDecision, branch string) ratchetDecision {
	if rec, ok := integration.FindConsoleRecord(r.root, integration.BranchRef(branch)); ok && rec.EndsAt(d.head) {
		d.decision = decisionAgain
		return d
	}
	err := r.recordBranch(branch)
	if err == nil {
		fmt.Fprintf(r.stdout, "ratchet record: recorded branch %s\n", branch)
		d.decision = decisionDone
		return d
	}
	return d.recordFailed(r.stderr, "branch "+branch, err)
}

func (r ratchetLocalRound) recordBranch(branch string) error {
	train, _ := productionIntegrationEnv(r.root, time.Now()).train(r.root, r.main.Source, r.stderr)
	_, err := train.RecordBranch(context.Background(), branch, ratchetListsBinder)
	return err
}
