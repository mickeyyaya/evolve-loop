package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/derived"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

const (
	integrationUsage      = "usage: evolve integration watch --tip SHA\n       evolve integration status [--pool N] [--wave N] [--project-root P] [--json]\n       evolve integration record-pr --pr N (--reviewed | --class NAME)\n       evolve integration record --branch B (--reviewed | --class NAME)\n       evolve integration withdraw --branch B --reason R [--landing SHA] [--project-root P]\n       evolve integration batch [--dry-run] [--main-red-fix] [--project-root P] [PR...]\n       evolve integration rerun [--tip SHA] [--project-root P]\n       evolve integration verify [--tip SHA] [--project-root P]\n       evolve integration main-source set <github|local> [--project-root P]\n  watch: exit 0 = CI green, 1 = CI red, 2 = no run to watch or gh failed, 10 = usage\n  status: exit 0 = clean, 1 = not clean, no evidence or an unreadable record; 2 = an absent root, an unreadable wave store, or a wave number that the store does not know; 10 = usage\n  record-pr, record and batch: exit 0 = done, 1 = refused, a PR was ejected, main CI is not green or a main-red stop holds the batch, 2 = git or gh failed or an absent root, 10 = usage\n  withdraw: exit 0 = done, 1 = refused or no live record, 2 = IO or an absent root, 10 = usage\n  rerun: exit 0 = green, 1 = still red or integration.main_source is github, 2 = git or IO failed, no verdict record, or an absent root, 10 = usage\n  verify: exit 0 = green, 1 = red or integration.main_source is github, 2 = git, IO, policy or main-state failed, or a root that is not the plane, 10 = usage\n  main-source: exit 0 = the declaration is written and read back, 2 = the declarations disagree or do not read, git failed or an absent root, 10 = usage"
	integrationWatchUsage = "usage: evolve integration watch --tip SHA"
	integrationPrefix     = "evolve integration: "
)

var integrationTip = regexp.MustCompile(`^[0-9a-f]{40}$`)

type integrationEnv struct {
	Gh             integration.GhFunc
	Git            integration.GitFunc
	Root           string
	ProjectRootEnv string
	Wave           string
	Now            time.Time
	Derived        func(worktree string) derived.Worktree
	Chain          integration.ChainPort
	Version        func(root string) func() (string, error)

	CloseoutGit gitexec.Git
	MkTemp      func(dir, pattern string) (string, error)

	Run    integration.Command
	Tokens *consoleTokens
	Settle func(ctx context.Context) error
	Emit   stopEmit
	KeyRun stopKeyRun
}

func (e integrationEnv) deciderVersion(root string) func() (string, error) {
	var port func() (string, error)
	if e.Version != nil {
		port = e.Version(root)
	}
	if port == nil {
		return nil
	}
	return sync.OnceValues(port)
}

type integrationVerb func(env integrationEnv, args []string, stdout, stderr io.Writer) int

var integrationVerbs = map[string]integrationVerb{
	"watch":     watchVerb,
	"batch":     batchVerb,
	"record-pr": recordPRVerb,
	"record":    recordBranchVerb,
	"withdraw":  withdrawVerb,
	"rerun":     rerunVerb,
	"verify":    verifyVerb,
	"status":    statusVerb,

	"main-source": mainSourceVerb,
}

func chooseRoot(flag, envValue, fallback string) string {
	return cmp.Or(flag, envValue, fallback)
}

const registrationWait = 5 * time.Second

func runIntegration(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return runIntegrationAt(os.Getwd, args, stdout, stderr)
}

func runIntegrationAt(getwd func() (string, error), args []string, stdout, stderr io.Writer) int {
	root, err := getwd()
	if err != nil {
		fmt.Fprintf(stderr, "%sread the working directory: %v\n", integrationPrefix, err)
		return exitIO
	}
	return runIntegrationEnv(productionIntegrationEnv(root, time.Now()), args, stdout, stderr)
}

func productionIntegrationEnv(root string, now time.Time) integrationEnv {
	return integrationEnv{
		Gh:             integration.SysGh(),
		Git:            integration.SysGit(),
		Root:           root,
		ProjectRootEnv: os.Getenv("EVOLVE_PROJECT_ROOT"),
		Wave:           "pr" + now.UTC().Format("20060102t150405"),
		Now:            now,
		Derived:        core.DerivedWorktree,
		Chain:          ledgerChain{root: root},
		Version:        deciderVersionOf,
		CloseoutGit:    gitexec.Isolated(root),
		MkTemp:         os.MkdirTemp,
		Run:            sysL2Command,
		Tokens:         &consoleTokens{},
		Settle:         pauseFor(registrationWait),
		Emit:           emitIntegrationSignal,
		KeyRun:         attributedKeyRun(baseattr.GoTestRunner(ipcenv.GoTestEnv())),
	}
}

func pauseFor(d time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
			return nil
		}
	}
}

func runIntegrationEnv(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || integrationVerbs[args[0]] == nil {
		fmt.Fprintf(stderr, "%sname the sub-verb watch, status, record-pr, record, withdraw, rerun, verify, main-source or batch\n%s\n", integrationPrefix, integrationUsage)
		return exitUsage
	}
	return integrationVerbs[args[0]](env, args[1:], stdout, stderr)
}

func watchVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	gh := env.Gh
	var tip string
	var help bool
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help}).Values(map[string]*string{"--tip": &tip}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationWatchUsage)
		return 0
	}
	if err == nil && len(operands) > 0 {
		err = fmt.Errorf("unexpected operand %q", operands[0])
	}
	if err == nil && !integrationTip.MatchString(tip) {
		err = fmt.Errorf("--tip %q must be a 40-character commit id", tip)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n%s\n", integrationPrefix, err, integrationUsage)
		return exitUsage
	}
	return watchIntegrationTip(gh, env.Settle, tip, stdout, stderr)
}

func watchIntegrationTip(gh integration.GhFunc, settle func(context.Context) error, tip string, stdout, stderr io.Writer) int {
	verdict, err := integration.GhCI{Gh: gh, Settle: settle}.Watch(context.Background(), integration.PR{Tip: tip})
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", integrationPrefix, err)
		return exitIO
	}
	fmt.Fprintln(stdout, verdict)
	if verdict == integration.Red {
		return exitRefused
	}
	return 0
}

func init() {
	registerVerb(subcommand{Name: "integration", Summary: "Console PR train: integration watch | record-pr | batch", Group: "ship", Run: runIntegration})
}
