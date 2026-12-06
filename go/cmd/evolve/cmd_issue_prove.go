package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

const proveUsage = `  evolve issue prove [--project-root P] <incident-id> --cause <id> --kind red-first|controlled-rerun [--fix <commit>] [--factor <name=val>] --cmd "<command>"`

type proveOptions struct {
	root   string
	id     string
	cause  string
	kind   string
	fix    string
	factor string
	cmd    string
}

type proveStep struct {
	commit string
	revert string
	env    []string
}

func runIssueProve(args []string, stdout, stderr io.Writer) int {
	opts, ok := parseProveArgs(args, stderr)
	if !ok {
		return 10
	}
	if !incidentkb.ValidID(opts.id) {
		fmt.Fprintf(stderr, "evolve issue prove: incident id %q must look like yyyy-mm-dd-slug\n", opts.id)
		return 1
	}
	recPath := incidentkb.RecordPath(opts.root, opts.id)
	raw, err := os.ReadFile(recPath)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	retro, err := incidentkb.ParseRetro(raw)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	if !hasRetroCause(retro, opts.cause) {
		fmt.Fprintf(stderr, "evolve issue prove: cause %q not found in %s\n", opts.cause, opts.id)
		return 1
	}
	steps, err := buildProveSteps(opts)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	grant, err := verifylock.AcquireProject(context.Background(), opts.root, stderr, verifylock.Claim{Source: "issue-prove", Caller: "evolve issue prove"})
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	defer grant.Release()
	return executeProve(opts, recPath, raw, steps, stdout, stderr)
}

func parseProveArgs(args []string, stderr io.Writer) (proveOptions, bool) {
	var o proveOptions
	fs := flag.NewFlagSet("evolve issue prove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.root, "project-root", ".", "repository root")
	fs.StringVar(&o.cause, "cause", "", "cause id")
	fs.StringVar(&o.kind, "kind", "", "proof kind (red-first or controlled-rerun)")
	fs.StringVar(&o.fix, "fix", "", "fix commit sha")
	fs.StringVar(&o.factor, "factor", "", "changed factor for controlled-rerun")
	fs.StringVar(&o.cmd, "cmd", "", "shell command to execute")
	pos, ok := parseInterleavedFlags(fs, args)
	if !ok || len(pos) != 1 || o.cause == "" || o.cmd == "" || (o.kind != incidentkb.ProofRedFirst && o.kind != incidentkb.ProofControlledRerun) {
		fmt.Fprintln(stderr, proveUsage)
		return proveOptions{}, false
	}
	if o.kind == incidentkb.ProofRedFirst && o.fix == "" {
		fmt.Fprintln(stderr, proveUsage)
		return proveOptions{}, false
	}
	if o.kind == incidentkb.ProofControlledRerun && o.factor == "" {
		fmt.Fprintln(stderr, proveUsage)
		return proveOptions{}, false
	}
	o.id = pos[0]
	return o, true
}

func parseInterleavedFlags(fs *flag.FlagSet, args []string) ([]string, bool) {
	var pos []string
	cur := args
	for len(cur) > 0 {
		if err := fs.Parse(cur); err != nil {
			return nil, false
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		if len(cur) > len(rest) && cur[len(cur)-len(rest)-1] == "--" {
			pos = append(pos, rest...)
			break
		}
		pos = append(pos, rest[0])
		cur = rest[1:]
	}
	return pos, true
}

func hasRetroCause(r incidentkb.Retro, id string) bool {
	for _, c := range r.Causes {
		if c.ID == id {
			return true
		}
	}
	return false
}

func buildProveSteps(o proveOptions) ([]proveStep, error) {
	git := gitexec.Default(o.root)
	ctx := context.Background()
	if o.kind == incidentkb.ProofControlledRerun {
		ref := "HEAD"
		if o.fix != "" {
			ref = o.fix
		}
		sha, err := git.Output(ctx, "rev-parse", "--verify", ref+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("resolve %s: %w", ref, err)
		}
		return []proveStep{
			{commit: sha},
			{commit: sha, env: factorEnv(o.factor)},
		}, nil
	}
	fixSHA, err := git.Output(ctx, "rev-parse", "--verify", o.fix+"^{commit}")
	if err != nil {
		return nil, fmt.Errorf("resolve fix %s: %w", o.fix, err)
	}
	parentSHA, err := git.Output(ctx, "rev-parse", "--verify", fixSHA+"^^{commit}")
	if err != nil {
		return nil, fmt.Errorf("resolve parent of %s: %w", fixSHA, err)
	}
	headSHA, err := git.Output(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return nil, fmt.Errorf("resolve HEAD: %w", err)
	}
	return []proveStep{
		{commit: parentSHA},
		{commit: fixSHA},
		{commit: headSHA, revert: fixSHA},
	}, nil
}

func factorEnv(factor string) []string {
	if strings.Contains(factor, "=") {
		return []string{factor}
	}
	return []string{"EVOLVE_PROVE_FACTOR=" + factor}
}

func executeProve(o proveOptions, recPath string, raw []byte, steps []proveStep, stdout, stderr io.Writer) int {
	pol := policy.LoadOrDefaults(filepath.Join(o.root, ".evolve", "policy.json"), stderr)
	lim := incidentbundle.Limits{
		BudgetBytes:     pol.IncidentEvidenceBudgetBytes(),
		SourceCapBytes:  pol.IncidentEvidenceSourceCapBytes(),
		ArchiveCapBytes: pol.IncidentEvidenceArchiveCapBytes(),
	}
	var runs []incidentkb.RetroProofRun
	for i, step := range steps {
		run, err := runProofStep(o, i+1, step, lim)
		if err != nil {
			fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
			return 1
		}
		runs = append(runs, run)
		if i == 0 && run.Exit == 0 {
			fmt.Fprintf(stderr, "evolve issue prove: %s %s stayed hypothesis (baseline run exited 0)\n", o.id, o.cause)
			return 1
		}
		if o.kind == incidentkb.ProofRedFirst && i == 1 && run.Exit != 0 {
			return writeProveOutcome(o, recPath, raw, incidentkb.CauseRefuted, runs, stdout, stderr)
		}
	}
	status := incidentkb.CauseConfirmed
	if (o.kind == incidentkb.ProofRedFirst && runs[2].Exit == 0) || (o.kind == incidentkb.ProofControlledRerun && runs[1].Exit != 0) {
		status = incidentkb.CauseRefuted
	}
	return writeProveOutcome(o, recPath, raw, status, runs, stdout, stderr)
}

func writeProveOutcome(o proveOptions, recPath string, raw []byte, status string, runs []incidentkb.RetroProofRun, stdout, stderr io.Writer) int {
	proof := incidentkb.RetroProof{Kind: o.kind, Factor: o.factor, Runs: runs}
	updated, err := incidentkb.UpdateRetroCauseProof(raw, o.cause, status, proof)
	if err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	if err := atomicwrite.Bytes(recPath, updated); err != nil {
		fmt.Fprintf(stderr, "evolve issue prove: %v\n", err)
		return 1
	}
	for i, r := range runs {
		fmt.Fprintf(stdout, "run %d tree=%s exit=%d out_sha256=%s ev=%s\n", i+1, r.Tree, r.Exit, r.OutSHA256, r.Ev)
	}
	fmt.Fprintf(stdout, "%s %s %s kind=%s\n", o.id, o.cause, status, o.kind)
	if status != incidentkb.CauseConfirmed {
		return 1
	}
	return 0
}

func runProofStep(o proveOptions, index int, step proveStep, lim incidentbundle.Limits) (incidentkb.RetroProofRun, error) {
	wtDir, err := os.MkdirTemp("", "evolve-prove-wt-*")
	if err != nil {
		return incidentkb.RetroProofRun{}, err
	}
	wtDir = filepath.Join(wtDir, "wt")
	ctx := context.Background()
	git := gitexec.Default(o.root)
	if _, serr, code, err := git.AddWorktreeWithRetry(ctx, gitexec.WorktreeAddRetry{}, "--detach", wtDir, step.commit); err != nil || code != 0 {
		_ = os.RemoveAll(filepath.Dir(wtDir))
		return incidentkb.RetroProofRun{}, fmt.Errorf("worktree add (%s): %v %s", step.commit, err, strings.TrimSpace(serr))
	}
	defer func() {
		_, _, _, _ = git.Capture(ctx, "worktree", "remove", "--force", wtDir)
		_ = os.RemoveAll(filepath.Dir(wtDir))
	}()
	wtGit := gitexec.Default(wtDir)
	if step.revert != "" {
		if _, serr, code, err := wtGit.Capture(ctx, "revert", "--no-commit", step.revert); err != nil || code != 0 {
			return incidentkb.RetroProofRun{}, fmt.Errorf("revert %s on %s: %v %s", step.revert, step.commit, err, strings.TrimSpace(serr))
		}
	}
	treeSHA, err := wtGit.Output(ctx, "write-tree")
	if err != nil {
		return incidentkb.RetroProofRun{}, fmt.Errorf("write-tree: %w", err)
	}
	out, exitCode, err := runShellInTree(wtDir, o.cmd, step.env)
	if err != nil {
		return incidentkb.RetroProofRun{}, err
	}
	sum := sha256.Sum256(out)
	outSHA := hex.EncodeToString(sum[:])
	logBody := formatProofRunLog(o, index, treeSHA, exitCode, outSHA, out)
	logName := fmt.Sprintf("prove-%s-%s-run-%d.log", o.cause, o.kind, index)
	res, err := incidentbundle.AddBytes(o.root, o.id, logName, logBody, lim, time.Now())
	if err != nil {
		return incidentkb.RetroProofRun{}, err
	}
	return incidentkb.RetroProofRun{
		Tree:      treeSHA,
		Cmd:       o.cmd,
		Exit:      exitCode,
		OutSHA256: outSHA,
		Ev:        res.Entry.ID,
	}, nil
}

func runShellInTree(dir, command string, extraEnv []string) ([]byte, int, error) {
	c := sysexec.Command(context.Background(), "sh", "-c", command)
	c.Dir = dir
	if len(extraEnv) > 0 {
		c.Env = append(os.Environ(), extraEnv...)
	}
	out, err := c.CombinedOutput()
	if err == nil {
		return out, 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out, ee.ExitCode(), nil
	}
	return nil, -1, fmt.Errorf("run %q: %w", command, err)
}

func formatProofRunLog(o proveOptions, index int, treeSHA string, exitCode int, outSHA string, out []byte) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "cause: %s\nkind: %s\nrun: %d\ntree: %s\ncmd: %s\nexit: %d\nout_sha256: %s\n",
		o.cause, o.kind, index, treeSHA, o.cmd, exitCode, outSHA)
	if o.factor != "" {
		fmt.Fprintf(&b, "factor: %s\n", o.factor)
	}
	b.WriteByte('\n')
	b.Write(out)
	return []byte(b.String())
}
