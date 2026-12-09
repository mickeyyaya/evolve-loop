package main

import (
	"fmt"
	"io"
	"sort"

	"github.com/mickeyyaya/evolve-loop/go/pkg/version"
)

type subcommand struct {
	Name      string
	Aliases   []string
	Summary   string
	Group     string
	Subverbs  []string
	Help      string
	Successor string
	Run       func(args []string, stdin io.Reader, stdout, stderr io.Writer) int
}

var commands []subcommand

var commandOrder = buildCommandOrder([]string{"version", "help", "rebuild", "doctor", "console-lease", "setup", "install", "uninstall", "guard", "msg", "ledger", "dossier", "audit", "salvage", "archive", "soak-report", "dashboard", "names", "acs", "apicover", "inbox", "phase", "agent", "logs", "cloud", "phases", "serve-phase", "cycle", "fleet", "campaign", "worktree", "land", "branches", "continuation", "carryover", "swarm", "checkpoint", "treewalk", "kb", "issue", "gc", "verdicts", "failures", "loop", "loop-stop", "pr", "boundary", "postmortem", "landing", "wave", "handoff", "integration", "ci", "comments", "events", "auth", "status", "ship", "reset-sha", "sync-main", "quality", "selfheal", "commit-gate", "guidance", "scan", "bridge", "detect-cli", "routing", "convergence", "cli-routing", "phase-watchdog", "aggregator", "fanout-dispatch", "preflight-environment", "phase-observer", "subagent", "changelog-gen", "version-bump", "marketplace-poll", "release-preflight", "rollback", "release", "prune-ephemeral", "postedit-validate", "inbox-mover", "commit-prefix-gate", "release-consistency", "release-verify-clis", "release-verify-binaries", "release-promote", "backups", "skill-inventory", "skills", "flags", "signals", "phase-inventory", "eval", "docs", "solution", "cycle-health", "selfcheck", "compose", "models", "tokens", "lessons", "reachability", "clihealth", "cli", "practice", "ratchet", "test", "floor", "yaml", "test-scoped", "cover", "code", "ladder", "context", "context-fill", "stage"})

func buildCommandOrder(names []string) map[string]int {
	order := make(map[string]int, len(names))
	for i, name := range names {
		order[name] = i
	}
	return order
}

func registerVerb(c subcommand) {
	for _, existing := range commands {
		if existing.Name == c.Name {
			panic(fmt.Sprintf("duplicate verb %q", c.Name))
		}
	}
	commands = append(commands, wrapVerbHelp(withDeprecationNotice(c)))
	sort.Slice(commands, func(i, j int) bool {
		oi, okI := commandOrder[commands[i].Name]
		oj, okJ := commandOrder[commands[j].Name]
		if okI != okJ {
			return okI
		}
		if okI && oi != oj {
			return oi < oj
		}
		return commands[i].Name < commands[j].Name
	})
	helpRegistry = commands
	usage = renderHelp(commands)
}

func lookupCommand(name string) *subcommand {
	for i := range commands {
		if commands[i].Name == name {
			return &commands[i]
		}
		for _, a := range commands[i].Aliases {
			if a == name {
				return &commands[i]
			}
		}
	}
	return nil
}

func runVersion(_ []string, _ io.Reader, stdout, _ io.Writer) int {
	fmt.Fprintln(stdout, version.Get())
	return 0
}

func runHelp(_ []string, _ io.Reader, stdout, _ io.Writer) int {
	fmt.Fprint(stdout, usage)
	return 0
}
