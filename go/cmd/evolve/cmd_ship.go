package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var (
	shipRunFn        = ship.Run
	shipAbsoluteRoot = paths.AbsoluteRoot
)

func runShipCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve ship", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var class string
	var dryRun bool
	var bypassCommitGate bool
	var bypassPrefixGate bool
	var pushOnly bool
	var autoConfirm string
	var projectRoot string
	var pluginRoot string
	var pr shipPrRequest
	fs.BoolVar(&pr.enabled, "pr", false, "after a successful manual ship, open the pull request of the pushed branch (or report the open one)")
	fs.StringVar(&pr.bodyFile, "pr-body-file", "", "file holding the pull request body (requires --pr)")
	fs.StringVar(&class, "class", "cycle", "commit class (cycle|manual|release|trivial)")
	fs.StringVar(&autoConfirm, "auto-confirm", "", "manual class: skip the interactive confirmation; the value is the reason, which the ledger records (a bypass, refused inside an LLM cell)")
	fs.BoolVar(&pushOnly, "push-only", false, "push an already-committed, provenance-verified ahead set (the sanctioned completion after GIT_PUSH_REJECTED + sync-main); commits nothing")
	fs.BoolVar(&dryRun, "dry-run", false, "run all read-only checks but skip commit/push/release")
	fs.BoolVar(&bypassCommitGate, "bypass-commit-gate", false, "emergency: skip manual commit-gate attestation")
	fs.BoolVar(&bypassPrefixGate, "bypass-prefix-gate", false, "emergency: skip commit-prefix gate for manual class")
	pathsFlag := fs.String("paths", "", "manual class: stage and commit only these comma-separated paths instead of the whole tree")
	fs.StringVar(&projectRoot, "project-root", "", "project root (default: $EVOLVE_PROJECT_ROOT or cwd)")
	fs.StringVar(&pluginRoot, "plugin-root", "", "plugin root (default: $EVOLVE_PLUGIN_ROOT or project root)")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if !validShipArgs(fs, pushOnly, stderr) {
		return 1
	}
	if autoConfirm != "" && class != string(ship.ClassManual) {
		fmt.Fprintf(stderr, "evolve ship: --auto-confirm applies only to --class manual, not %q\n", class)
		return 1
	}

	projectRoot, rc := resolveShipRoot(projectRoot, stderr)
	if rc != 0 {
		return rc
	}
	if pluginRoot == "" {
		pluginRoot = os.Getenv("EVOLVE_PLUGIN_ROOT")
	}
	plan, planRc := resolveShipPlan(shipPlanRequest{pr: pr, class: class, pushOnly: pushOnly, root: projectRoot}, stderr)
	if planRc != 0 {
		return planRc
	}
	signals, closeSignals := shipRootSignals(projectRoot, stderr)
	defer closeSignals()
	if autoConfirm != "" && !dryRun {
		if auditRc := (shipAudit{root: projectRoot, signals: signals, stderr: stderr}).autoConfirm(autoConfirm); auditRc != 0 {
			return auditRc
		}
	}

	opts := ship.Options{
		Class:            ship.Class(class),
		CommitMessage:    fs.Arg(0),
		DryRun:           dryRun,
		BypassCommitGate: bypassCommitGate,
		BypassPrefixGate: bypassPrefixGate,
		PushOnly:         pushOnly,
		AutoConfirm:      autoConfirm,
		MainSource:       plan.mainSource,
		ProjectRoot:      projectRoot,
		PluginRoot:       pluginRoot,
		Stdin:            stdin,
		Stdout:           stdout, Stderr: stderr,
		Signals:   signals,
		HeldAudit: heldAuditPort(projectRoot, stderr), HeldAuditPlan: heldAuditPlanPort(projectRoot, stderr),
		StageEvidence: newStageEvidenceSite(projectRoot, ledger.New(paths.EvolveDirOf(projectRoot), ledger.WithSignals(signals)), signals).shipOpener(),
	}

	res, err := shipRunFn(ship.WithPaths(context.Background(), splitShipPaths(*pathsFlag)), opts)
	for _, line := range res.Logs {
		fmt.Fprintln(stderr, line)
	}

	if err != nil {
		if res.ExitCode != ship.ExitOK {
			return int(res.ExitCode)
		}
		return int(ship.ExitFailure)
	}
	if pr.enabled && !dryRun && res.ExitCode == ship.ExitOK {
		return openShipPr(pr, projectRoot, plan.prBranch, fs.Arg(0), stdout, stderr)
	}
	return int(res.ExitCode)
}

type shipPlanRequest struct {
	pr       shipPrRequest
	class    string
	pushOnly bool
	root     string
}

type shipPlan struct {
	prBranch   string
	mainSource string
}

var errShipPrAtLocalSource = errors.New("--pr is refused while integration.main_source is local: GitHub receives only official releases (ADR-0177)")

func refuseShipPrAtLocalSource(pr shipPrRequest, mainSource string) error {
	if pr.enabled && mainSource == policy.MainSourceLocal {
		return errShipPrAtLocalSource
	}
	return nil
}

func resolveShipPlan(req shipPlanRequest, stderr io.Writer) (shipPlan, int) {
	mainSource, rc := resolveShipMainSource(req.root, stderr)
	if rc != 0 {
		return shipPlan{}, rc
	}
	if err := refuseShipPrAtLocalSource(req.pr, mainSource); err != nil {
		fmt.Fprintf(stderr, "evolve ship: %v\n", err)
		return shipPlan{}, shipPrRefusedExit
	}
	prBranch, rc := resolveShipPrBranch(req.pr, req.class, req.pushOnly, req.root, stderr)
	if rc != 0 {
		return shipPlan{}, rc
	}
	return shipPlan{prBranch: prBranch, mainSource: mainSource}, 0
}

type shipAudit struct {
	root    string
	signals *signalcenter.Center
	stderr  io.Writer
}

func (a shipAudit) autoConfirm(reason string) int {
	if err := newBypassAuditor(paths.EvolveDirOf(a.root), a.signals, a.stderr).record(bypassAutoConfirm, reason, "runShipCmd"); err != nil {
		fmt.Fprintf(a.stderr, "evolve ship: %v\n", err)
		return 1
	}
	return 0
}

func resolveShipMainSource(projectRoot string, stderr io.Writer) (string, int) {
	source, err := mainSourceOf(projectRoot)
	if err != nil {
		fmt.Fprintf(stderr, "evolve ship: %v\n", err)
		return "", 1
	}
	return source, 0
}

func validShipArgs(fs *flag.FlagSet, pushOnly bool, stderr io.Writer) bool {
	if pushOnly {
		if fs.NArg() > 0 {
			fmt.Fprintln(stderr, "evolve ship: --push-only takes no commit message (it commits nothing)")
			return false
		}
		return true
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, `evolve ship: usage: evolve ship [--class cycle|manual|release|trivial] [--dry-run] "<commit-message>" | evolve ship --push-only`)
		return false
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "evolve ship: extra positional args (only one commit message expected): %v\n", fs.Args()[1:])
		return false
	}
	return true
}

func shipRootSignals(projectRoot string, stderr io.Writer) (*signalcenter.Center, func()) {
	return newRoleSignalCenter(roleShip, projectRoot, paths.EvolveDirOf(projectRoot), stderr)
}

func resolveShipRoot(projectRoot string, stderr io.Writer) (string, int) {
	if projectRoot == "" {
		projectRoot = os.Getenv("EVOLVE_PROJECT_ROOT")
	}
	if projectRoot == "" {
		var err error
		projectRoot, err = processGetwd()
		if err != nil {
			fmt.Fprintf(stderr, "evolve ship: cwd: %v\n", err)
			return "", 1
		}
	}
	projectRoot = shipAbsoluteRoot("--project-root", projectRoot, func(m string) {
		fmt.Fprintf(stderr, "evolve ship: WARN: %s\n", m)
	})
	return projectRoot, 0
}

func splitShipPaths(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func init() {
	registerVerb(subcommand{Name: "ship", Summary: "Atomic commit + push", Group: "ship", Run: runShipCmd})
}
