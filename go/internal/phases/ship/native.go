package ship

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/derived"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phaseio"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipjournal"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

type Class string

const (
	ClassCycle   Class = shipjournal.ClassCycle
	ClassManual  Class = "manual"
	ClassRelease Class = "release"
	ClassTrivial Class = "trivial"
)

func (c Class) IsValid() bool {
	switch c {
	case ClassCycle, ClassManual, ClassRelease, ClassTrivial:
		return true
	}
	return false
}

type ExitCode int

const (
	ExitOK         ExitCode = 0
	ExitFailure    ExitCode = 1
	ExitIntegrity  ExitCode = 2
	ExitMissingBin ExitCode = 127
)

type Options struct {
	Class Class

	CommitMessage string

	DryRun bool

	BypassCommitGate bool
	BypassPrefixGate bool
	PushOnly         bool
	AutoConfirm      string
	MainSource       string
	ResolveMain      MainResolver

	source string

	ProjectRoot string

	WorkspacePath string

	CycleID                         int
	AuditRound                      int
	ActiveWorktree                  string
	WorktreeBaseSHA                 string
	ExplanationDocumentationVersion int
	BuildExplanation                *phaseio.ExplanationView
	RequireBuildExplanationHandoff  bool

	ManifestGate string

	RunID string

	PluginRoot string

	ShipBinaryPath string

	ShipWindow shipwindow.Options

	Env map[string]string

	PhaseIO config.Stage

	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	NowFn func() Now

	Sleep func(time.Duration)

	Runner CmdRunner

	CredentialSource credsource.Source

	internalAuditBoundTreeSHA string
	internalAuditArtifactSHA  string

	internalConsumedPaths []string

	repairAttempted map[core.ShipErrorCode]bool

	shipLock func(path string) (release func(), err error)

	landWindow func(ctx context.Context, opts *Options, res *RunResult) (RunResult, bool, error)

	baseRun baseattr.Runner

	derivedRun derived.Generator

	mainCI ciwatch.Fetcher

	Signals *signalcenter.Center

	HeldAudit     HeldAuditPort
	HeldAuditPlan HeldAuditPlanPort

	land *landing.Landing

	relPath func(base, target string) (string, error)

	Integration *Integration

	StageEvidence StageOpener

	lockHolder func(ctx context.Context, path string) bool
}

type Now struct {
	Unix    int64
	RFC3339 string
}

type RunResult struct {
	ExitCode   ExitCode
	CommitSHA  string
	Delivered  bool
	ClassUsed  Class
	Provenance string
	Logs       []string
	DryRunPath string

	RepairAttempted string
	RepairOutcome   string
}

type MainResolver func(ctx context.Context, projectRoot string) (mainsource.Main, error)

func Run(ctx context.Context, opts Options) (RunResult, error) {
	res, resumed, err := resumeFirst(ctx, &opts)
	if resumed || err != nil {
		return res, err
	}
	return runStages(ctx, &opts, res)
}

func resumeFirst(ctx context.Context, opts *Options) (RunResult, bool, error) {
	res := RunResult{ClassUsed: opts.Class}
	if err := opts.validate(); err != nil {
		return res, false, err
	}
	opts.applyDefaults()
	if err := opts.resolveMainSource(ctx); err != nil {
		return res, false, err
	}
	if err := opts.refuseAtResolvedSource(); err != nil {
		return res, false, err
	}
	resumed, err := resumeLanding(ctx, opts, &res)
	if err != nil {
		out, ferr := finalize(ctx, opts, &res, err, "landing-resume")
		return out, true, ferr
	}
	if !resumed {
		return res, false, nil
	}
	if err := postShip(ctx, opts, &res); err != nil {
		res.Logs = append(res.Logs, "[ship] WARN: post-ship hook error: "+err.Error())
	}
	out, ferr := finalize(ctx, opts, &res, nil, landingResumed)
	return out, true, ferr
}

func (o *Options) validate() error {
	if o.CommitMessage == "" && !o.PushOnly {
		return shipErr(core.CodeArgs, core.ShipClassConfig, core.StageArgs,
			"ship: commit message required")
	}
	if !o.Class.IsValid() && !o.PushOnly {
		return shipErr(core.CodeInvalidClass, core.ShipClassConfig, core.StageArgs,
			"ship: invalid --class "+string(o.Class)+" (must be: cycle|manual|release|trivial)",
			"class", string(o.Class))
	}
	if o.ProjectRoot == "" {
		return shipErr(core.CodeArgs, core.ShipClassConfig, core.StageArgs,
			"ship: ProjectRoot required")
	}
	return nil
}

func (o *Options) refuseAtResolvedSource() error {
	if o.PushOnly && o.source == policy.MainSourceLocal {
		return ErrPushOnlyAtLocalSource
	}
	return o.refusesLaneAtLocalSource()
}

func (o *Options) resolveMainSource(ctx context.Context) error {
	main, err := o.ResolveMain(ctx, o.ProjectRoot)
	if err != nil {
		return fmt.Errorf("ship: resolve integration.main_source: %w", err)
	}
	if o.MainSource != "" && o.MainSource != main.Source {
		return fmt.Errorf("%w: the caller read %q and the hub says %q", ErrMainSourceChanged, o.MainSource, main.Source)
	}
	o.source = main.Source
	return nil
}

func (o *Options) applyDefaults() {
	if o.Stdin == nil {
		o.Stdin = os.Stdin
	}
	if o.Stdout == nil {
		o.Stdout = os.Stdout
	}
	if o.Stderr == nil {
		o.Stderr = os.Stderr
	}
	if o.PluginRoot == "" {
		o.PluginRoot = o.ProjectRoot
	}
	if o.Runner == nil {
		o.Runner = sysexec.DefaultRunner
	}
	if o.NowFn == nil {
		o.NowFn = defaultNow
	}
	if o.landWindow == nil {
		o.landWindow = verifyAndLandInShipWindow
	}
	if o.ResolveMain == nil {
		o.ResolveMain = mainsource.Resolve
	}
}

func (o *Options) evolveDir() string {
	return filepath.Join(o.ProjectRoot, ".evolve")
}

func (o *Options) clock() time.Time {
	now := defaultNow
	if o.NowFn != nil {
		now = o.NowFn
	}
	return time.Unix(now().Unix, 0).UTC()
}

func runStages(ctx context.Context, opts *Options, res RunResult) (RunResult, error) {
	if err := verifyNativeExplanation(ctx, opts); err != nil {
		return finalize(ctx, opts, &res, shipErr(
			core.CodeExplanationDocumentation,
			core.ShipClassPrecondition,
			core.StageVerifyExplanation,
			"ship explanation documentation gate: "+err.Error(),
		), "verify-explanation-documentation")
	}
	if _, err := runStageWithRepair(ctx, opts, &res, func() error {
		return verifySelfSHA(ctx, opts, &res)
	}); err != nil {
		return finalize(ctx, opts, &res, err, "verify-self-sha")
	}
	if opts.PushOnly {
		return finalize(ctx, opts, &res, runPushOnly(ctx, opts, &res), "push-only")
	}
	if opts.Class == ClassCycle {
		commitSHA, idempotent, err := checkPostPushIdempotency(ctx, opts)
		if err == nil && idempotent {
			return reportPostPush(ctx, opts, &res, commitSHA)
		}
	}
	return shipVerified(ctx, opts, &res)
}

func reportPostPush(ctx context.Context, opts *Options, res *RunResult, commitSHA string) (RunResult, error) {
	if err := verifyPostPushPredicateEvidence(ctx, opts, res, commitSHA); err != nil {
		return finalize(ctx, opts, res, err, "verify-post-push-predicate-evidence")
	}
	res.CommitSHA = commitSHA
	res.Logs = append(res.Logs, fmt.Sprintf("[ship] post-push correction detected (HEAD is already the ship commit %s); succeeding report-only", res.CommitSHA))
	return finalize(ctx, opts, res, nil, "post-push-idempotency")
}

func shipVerified(ctx context.Context, opts *Options, res *RunResult) (RunResult, error) {
	out, landed, err := opts.landWindow(ctx, opts, res)
	if !landed {
		dispatchHeldAudit(ctx, opts, &out, err)
		return out, err
	}
	if err := postShip(ctx, opts, res); err != nil {
		res.Logs = append(res.Logs, "[ship] WARN: post-ship hook error: "+err.Error())
	}
	return finalize(ctx, opts, res, nil, "normal")
}

func verifyAndLandInShipWindow(ctx context.Context, opts *Options, res *RunResult) (RunResult, bool, error) {
	windowCtx, release := enterShipWindow(ctx, opts, res)
	defer release()
	out, landed, err := verifyAndLand(windowCtx, opts, res)
	if err != nil {
		syncMainAfterMovedMain(windowCtx, opts, res, err)
		out.Logs = res.Logs
	}
	return out, landed, err
}

func verifyAndLand(ctx context.Context, opts *Options, res *RunResult) (RunResult, bool, error) {
	resumed, err := runStageWithRepair(ctx, opts, res, func() error {
		return verifyClass(ctx, opts, res)
	})
	if err != nil {
		if _, isClean := err.(*cleanExitError); isClean {
			res.ExitCode = ExitOK
			writeDryRunJournal(ctx, opts, res, "no-staged-changes")
			return *res, false, nil
		}
		out, ferr := finalize(ctx, opts, res, err, "verify-class")
		return out, false, ferr
	}
	res.Logs = append(res.Logs, "[ship] provenance: "+res.Provenance)
	if !resumed {
		if _, err := runStageWithRepair(ctx, opts, res, func() error {
			return atomicShip(ctx, opts, res)
		}); err != nil {
			out, ferr := finalize(ctx, opts, res, err, "atomic-ship")
			return out, false, ferr
		}
	}
	return *res, true, nil
}

func finalize(ctx context.Context, opts *Options, res *RunResult, err error, exitReason string) (RunResult, error) {
	journalMinted(opts, res)
	if err == nil {
		res.ExitCode = ExitOK
		writeDryRunJournal(ctx, opts, res, exitReason)
		return *res, err
	}
	if se, ok := core.AsShipError(err); ok && se.Class == core.ShipClassIntegrity {
		res.ExitCode = ExitIntegrity
		res.Logs = append(res.Logs, "[ship] INTEGRITY-FAIL: "+err.Error())
	} else {
		res.ExitCode = ExitFailure
		res.Logs = append(res.Logs, "[ship] FAIL: "+err.Error())
	}
	writeDryRunJournal(ctx, opts, res, exitReason)
	return *res, err
}

func (o *Options) envBool(key string) bool {
	if v, ok := o.Env[key]; ok {
		return v == "1"
	}
	return os.Getenv(key) == "1"
}

func (o *Options) envStr(key string) string {
	if v, ok := o.Env[key]; ok {
		return v
	}
	return os.Getenv(key)
}

func checkPostPushIdempotency(ctx context.Context, opts *Options) (string, bool, error) {
	cid, ok, err := cycleIDForShip(opts)
	if err != nil || !ok {
		return "", false, err
	}
	bindingPath := filepath.Join(core.RunWorkspacePath(opts.ProjectRoot, cid), dossier.ShipBindingFile)
	bindingMap, err := readStateMap(bindingPath)
	if err != nil {
		return "", false, err
	}
	bindingCycle, hasCycle := stateInt(bindingMap, "cycle")
	bindingCommitSHA := stateString(bindingMap, "commit_sha")
	committedTree := stateString(bindingMap, "tree_sha_committed")
	auditTree := stateString(bindingMap, "audit_bound_tree_sha")
	if !hasCycle || bindingCycle != cid || bindingCommitSHA == "" || committedTree == "" || auditTree == "" {
		return "", false, nil
	}
	head, err := captureGitOutput(ctx, opts, "rev-parse", "HEAD")
	if err != nil {
		return "", false, err
	}
	head = strings.TrimSpace(head)
	if head != bindingCommitSHA {
		return "", false, nil
	}
	headTree, err := captureGitOutput(ctx, opts, "rev-parse", "HEAD^{tree}")
	if err != nil {
		return "", false, err
	}
	headTree = strings.TrimSpace(headTree)
	if headTree == "" || headTree != committedTree {
		return "", false, nil
	}
	if ok, _ := auditBindingSatisfied(ctx, resumedAuditView(opts, auditTree), "", committedTree); !ok {
		return "", false, nil
	}
	return head, true, nil
}

func journalMinted(opts *Options, res *RunResult) {
	if res.CommitSHA == "" || opts.DryRun || opts.PushOnly || journalHasSHA(opts.ProjectRoot, res.CommitSHA) {
		return
	}
	cid, _, cerr := cycleIDForShip(opts)
	err := errors.Join(cerr, appendShipJournal(opts.ProjectRoot, shipjournal.Entry{SHA: res.CommitSHA, Class: string(opts.Class), Cycle: cid}))
	if err != nil {
		res.Logs = append(res.Logs, fmt.Sprintf("[ship] WARN: the ship journal entry of %s is not complete: %v", res.CommitSHA, err))
	}
}

func runIDForShip(opts *Options) (string, error) {
	if opts.RunID != "" {
		return opts.RunID, nil
	}
	state, err := readStateMap(opts.cycleStateFile())
	if err != nil {
		return "", err
	}
	return stateString(state, "run_id"), nil
}

func cycleIDForShip(opts *Options) (int, bool, error) {
	if opts.CycleID > 0 {
		return opts.CycleID, true, nil
	}
	state, err := readStateMap(opts.cycleStateFile())
	if err != nil {
		return 0, false, err
	}
	cycle, ok := stateInt(state, "cycle_id")
	return cycle, ok && cycle > 0, nil
}
