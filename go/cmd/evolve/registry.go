package main

import (
	"fmt"
	"io"
	"os"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/contextcmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/guardcmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/opscmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/phasecmd"
	"github.com/mickeyyaya/evolve-loop/go/pkg/version"
)

type subcommand struct {
	Name     string
	Aliases  []string
	Summary  string
	Group    string
	Subverbs []string
	Help     string
	Run      func(args []string, stdin io.Reader, stdout, stderr io.Writer) int
}

var commands = withVerbHelp([]subcommand{
	{Name: "version", Aliases: []string{"--version", "-v"}, Summary: "Print build version", Group: "setup", Run: runVersion},
	{Name: "help", Aliases: []string{"--help", "-h"}, Summary: "Show usage", Group: "setup", Run: runHelp},
	{Name: "rebuild", Summary: "Rebuild the plane binary from HEAD (rebuild [--project-root P] [--repin])", Group: "setup", Run: runRebuild},

	{Name: "doctor", Summary: "Probe environment", Group: "setup", Run: opscmd.RunDoctor},
	{Name: "console-lease", Summary: "Time-bounded operator lease for runtime-tree paths (ADR-0080 S4)", Group: "ship", Run: opscmd.RunConsoleLease},
	{Name: "setup", Summary: "Onboarding: detect CLIs, validate per-phase models, mark first-run", Group: "setup", Run: runSetup},
	{Name: "install", Summary: "Manual install of agents + loop skill into ~/.claude (install [--ci])", Group: "setup", Run: runInstall},
	{Name: "uninstall", Summary: "Remove manually-installed agents + loop skill from ~/.claude (uninstall [--ci])", Group: "setup", Run: runUninstall},
	{Name: "guard", Summary: "Run a trust-kernel guard", Group: "check", Subverbs: guardcmd.Names, Run: guardcmd.Run(guardDenialCenter)},
	{Name: "msg", Summary: "Agent messaging of one cycle: msg send | wait | reply (ADR-0129)", Group: "backlog", Run: runMsg},
	{Name: "ledger", Summary: "Verify or tail the ledger", Group: "inspect", Subverbs: []string{"verify", "tail"}, Run: runLedger},
	{Name: "dossier", Summary: "Read and verify cycle dossiers (dossier verify)", Group: "inspect", Subverbs: []string{"verify", "show", "publish", "sweep"}, Run: runDossier},
	{Name: "audit", Summary: "Analyze auditor calibration evidence (audit calibration)", Group: "inspect", Run: runAudit},
	{Name: "salvage", Summary: "Report and list salvaged bad-verdict work (salvage report | list)", Group: "ship", Run: runSalvage},
	{Name: "archive", Summary: "Restore a failed cycle from its archive leaf (archive restore)", Group: "ship", Run: runArchive},
	{Name: "soak-report", Summary: "Render the EVOLVE_PHASE_RECOVERY soak evidence table (read-only)", Group: "inspect", Run: runSoakReport},
	{Name: "dashboard", Summary: "Serve the read-only live pipeline dashboard (--addr, --snapshot)", Group: "inspect", Run: runDashboard},
	{Name: "names", Summary: "Guard naming after a rename: names check | names fix", Group: "check", Run: runNames},
	{Name: "acs", Summary: "Run ACS predicates", Group: "check", Run: runACS},
	{Name: "apicover", Summary: "Measure public-API coverage of Go packages", Group: "check", Run: runApicover},
	{Name: "inbox", Summary: "Operate the backlog: inbox list|show|add|edit|verify|withdraw|consume", Group: "backlog", Subverbs: []string{"list", "show", "rank", "add", "edit", "verify", "withdraw", "consume"}, Run: runInbox},
	{Name: "phase", Summary: "Run a single phase in-process", Group: "run", Run: runPhase},
	{Name: "agent", Summary: "Run one phase agent with no cycle: agent run | list | capabilities", Group: "agents", Subverbs: []string{"run", "list", "capabilities"}, Run: runAgentCommand},
	{Name: "logs", Summary: "Read the logs of one cycle: logs digest|events|failures|index|show", Group: "inspect", Run: runLogs},
	{Name: "cloud", Summary: "List the cloud sessions of cloud seats (cloud list [--json])", Group: "agents", Run: runCloudCommand},
	{Name: "phases", Summary: "List/validate/scaffold phase definitions (the phase catalog)", Group: "run", Run: phasecmd.RunPhases},
	{Name: "serve-phase", Summary: "Envelope-framed phase subprocess", Group: "run", Run: phasecmd.NewRunServePhase(rootRouterInstaller)},
	{Name: "cycle", Summary: "Run one full cycle", Group: "run", Run: runCycle},
	{Name: "fleet", Summary: "Launch N concurrent cycles (ADR-0049 S6)", Group: "run", Run: runFleet},
	{Name: "campaign", Summary: "Multi-cycle campaign planner (study|replan|run|status)", Group: "run", Run: runCampaign},
	{Name: "worktree", Summary: "Manage per-cycle worktrees", Group: "ship", Run: runWorktree},
	{Name: "land", Summary: "Land a patch or a salvage on a dev worktree; never commits or pushes", Group: "ship", Run: runLand},
	{Name: "branches", Summary: "Audit/prune superseded orphan cycle-* branches (branches audit|prune)", Group: "ship", Run: runBranches},
	{Name: "continuation", Summary: "Inspect, release or adopt continuation bindings", Group: "run", Run: runContinuation},
	{Name: "carryover", Summary: "Apply reviewed decisions to carried-over todos (carryover apply-decisions)", Group: "backlog", Run: runCarryover},
	{Name: "swarm", Summary: "Inspect/reap swarm worker sessions (ADR-0032)", Group: "run", Run: runSwarm},
	{Name: "checkpoint", Summary: "Save uncommitted work as checkpoint refs: save|list|restore|prune", Group: "ship", Subverbs: []string{"save", "list", "restore", "prune"}, Run: runCheckpoint},
	{Name: "treewalk", Summary: "Guard test tiers against leaked files: treewalk snapshot | check", Group: "check", Run: runTreewalk},
	{Name: "kb", Summary: "Query the read-only knowledge-base graph and recall scorer", Group: "backlog", Run: runKB},
	{Name: "issue", Summary: "Check, render and list incident records: issue evidence|check|render|list", Group: "backlog", Run: runIssue},
	{Name: "gc", Summary: "Release the sessions, processes, worktrees and run dirs of finished cycles", Group: "setup", Run: runGC},
	{Name: "verdicts", Summary: "Read or empty the shared verdict store: verdicts stats | wipe", Group: "ship", Run: runVerdicts},
	{Name: "failures", Summary: "Inspect and clear failed approaches: failures list | reset | prune", Group: "backlog", Run: runFailures},
	{Name: "loop", Summary: "Drive the dispatcher loop", Group: "run", Run: runLoop},
	{Name: "loop-stop", Summary: "Stop a running loop after its current wave (loop-stop [--release])", Group: "run", Run: runLoopStop},
	{Name: "pr", Summary: "Merge reviewed PRs at a wave boundary: pr merge | window | refresh", Group: "ship", Run: runPR},
	{Name: "boundary", Summary: "Run the low-level wave boundary chain (boundary run); prefer wave next", Group: "run", Run: runBoundary},
	{Name: "postmortem", Summary: "Attempt postmortem of a phase dispatch: postmortem collect | show", Group: "backlog", Run: runPostmortem},
	{Name: "landing", Summary: "Decide on a held proposal: landing list | approve | reject", Group: "ship", Run: runLanding},
	{Name: "wave", Summary: "Waves for the operator and LLM: wave next|status|supply|checkin|watch|note", Group: "run", Subverbs: []string{"next", "status", "supply", "checkin", "watch", "note"}, Run: runWave},
	{Name: "handoff", Summary: "Phase handoff exit check, read-only: handoff check | show", Group: "backlog", Run: runHandoff},
	{Name: "integration", Summary: "Console PR train: integration watch | record-pr | batch", Group: "ship", Run: runIntegration},
	{Name: "ci", Summary: "Classify red CI runs and watch a CI run: ci classify | watch | darwin-set", Group: "ship", Run: runCI},
	{Name: "comments", Summary: "Comment-campaign proof tools: comments rank|check|verify|history|strip", Group: "check", Run: runComments},
	{Name: "events", Summary: "Read the event channels: events channels | kinds | watch", Group: "inspect", Run: runEvents},
	{Name: "auth", Summary: "The Claude Code login: auth store-times | seat-token set|clear", Group: "agents", Run: runAuth},
	{Name: "status", Summary: "Read-only report: loop, cycles, ship streak, open PRs, failing CI jobs", Group: "inspect", Run: runStatus},
	{Name: "ship", Summary: "Atomic commit + push", Group: "ship", Run: runShipCmd},
	{Name: "reset-sha", Summary: "Re-pin the ship-gate binary SHA to the running binary (provenance-gated)", Group: "ship", Run: runResetSHA},
	{Name: "sync-main", Summary: "Reconcile a diverged local main with origin by merge only", Group: "ship", Run: runSyncMain},
	{Name: "quality", Summary: "Quality index readings of a scope: quality report | compare", Group: "inspect", Run: runQuality},
	{Name: "selfheal", Summary: "The incident detector (selfheal incidents); it never acts, it only records", Group: "inspect", Run: runSelfheal},
	{Name: "commit-gate", Summary: "Pre-commit quality gate (lint + targeted tests + attestation)", Group: "ship", Run: guardcmd.RunCommitGate},
	{Name: "guidance", Summary: "The rule registry under guidance/rules: guidance build | check | index", Group: "backlog", Run: runGuidance},
	{Name: "scan", Summary: "Scan the staged diff or a ref range for secrets (scan secrets)", Group: "ship", Run: runScan},
	{Name: "bridge", Summary: "Native-Go multi-CLI agent bridge (launch|probe)", Group: "agents", Run: runBridge},

	{Name: "detect-cli", Summary: "Identify driving AI CLI", Group: "agents", Run: runDetectCLI},
	{Name: "detect-nested-claude", Summary: "Detect nested claude -p", Group: "agents", Run: runDetectNested},
	{Name: "phase-order", Summary: "List phases from registry", Group: "run", Run: phasecmd.RunPhaseOrder},
	{Name: "routing", Summary: "Explain a recorded routing decision, or ask the advisor for a plan", Group: "agents", Run: runRouting},
	{Name: "convergence", Summary: "The convergence policy (ADR-0126): convergence decide | metrics", Group: "run", Run: runConvergence},
	{Name: "cli-routing", Summary: "CLI routing: show|check|explain; init|set|unset|migrate write policy.json", Group: "agents", Subverbs: []string{"show", "check", "explain", "set", "unset", "init", "migrate"}, Run: runCLIRouting},
	{Name: "estimate-quota-reset", Summary: "Predict quota reset timestamp", Group: "agents", Run: runQuotaReset},
	{Name: "build-invocation-context", Summary: "Emit subagent bedrock prefix", Group: "run", Run: runBedrock},
	{Name: "resolve-llm", Summary: "Route phase role → cli + model", Group: "agents", Run: runResolveLLM},
	{Name: "consensus-dispatch", Summary: "Cross-CLI consensus auditor", Group: "run", Run: runConsensusDispatch},
	{Name: "cycle-simulator", Summary: "No-LLM cycle plumbing simulator", Group: "run", Run: runCycleSimulator},
	{Name: "phase-watchdog", Summary: "Activity-based stall watchdog", Group: "run", Run: phasecmd.RunPhaseWatchdog},
	{Name: "aggregator", Summary: "Merge fan-out worker artifacts", Group: "run", Run: runAggregator},
	{Name: "fanout-dispatch", Summary: "Bounded-concurrency parallel dispatcher", Group: "run", Run: runFanoutDispatch},
	{Name: "preflight-environment", Summary: "Probe host capabilities", Group: "check", Run: guardcmd.RunPreflight},
	{Name: "phase-observer", Summary: "Stream-json tail + stall detect", Group: "run", Run: phasecmd.RunPhaseObserver},
	{Name: "subagent", Summary: "Subagent helpers", Group: "run", Run: runSubagent},
	{Name: "changelog-gen", Summary: "Generate changelog from git log", Group: "release", Run: opscmd.RunChangelogGen},
	{Name: "version-bump", Summary: "Atomic version bump", Group: "release", Run: opscmd.RunVersionBump},
	{Name: "marketplace-poll", Summary: "Verify marketplace propagation", Group: "release", Run: opscmd.RunMarketplacePoll},
	{Name: "release-preflight", Summary: "Pre-publish 5-step gate", Group: "release", Run: opscmd.RunReleasePreflight},
	{Name: "rollback", Summary: "Auto-revert failed release", Group: "release", Run: opscmd.RunRollback},
	{Name: "release", Aliases: []string{"release-pipeline"}, Summary: "Self-healing release pipeline", Group: "release", Run: opscmd.RunReleasePipeline},
	{Name: "prune-ephemeral", Summary: "TTL retention for .ephemeral/", Group: "setup", Run: runPruneEphemeral},
	{Name: "postedit-validate", Summary: "PostToolUse validator", Group: "check", Run: guardcmd.RunPostEditValidate},
	{Name: "inbox-mover", Summary: "Inbox lifecycle ops", Group: "backlog", Run: runInboxMover},
	{Name: "commit-prefix-gate", Summary: "Conventional-commits prefix check", Group: "ship", Run: guardcmd.RunCommitPrefixGate},
	{Name: "release-consistency", Summary: "Verify version markers", Group: "release", Run: opscmd.RunReleaseConsistency},
	{Name: "release-verify-clis", Summary: "Verify the release installs + performs for every LLM CLI", Group: "release", Run: runReleaseVerifyCLIs},
	{Name: "release-verify-binaries", Summary: "Verify every prebuilt binary + checksums is published on a release tag", Group: "release", Run: runReleaseVerifyBinaries},
	{Name: "release-promote", Summary: "Re-promote a demoted release after the workflow and assets check", Group: "release", Run: runReleasePromote},
	{Name: "backups", Summary: "Verify backup bundles/patches already exist elsewhere (backups verify [--dir D])", Group: "release", Run: runBackups},

	{Name: "skill-inventory", Summary: "Build skill inventory cache", Group: "setup", Run: runSkillInventory},
	{Name: "skills", Summary: "Project phase facts into skill docs (skills generate|check|publish)", Group: "setup", Run: runSkills},
	{Name: "flags", Summary: "Project the EVOLVE_* flag registry into control-flags.md (generate|check)", Group: "setup", Run: runFlags},
	{Name: "signals", Summary: "Signal Center: signals codes generate | check (signal-codes.md)", Group: "inspect", Run: runSignals},
	{Name: "phase-inventory", Summary: "Build phase inventory cache (the advisor's phase index)", Group: "run", Run: phasecmd.RunPhaseInventory},
	{Name: "eval", Summary: "Eval-quality + verify subcommands", Group: "check", Run: guardcmd.RunEval},
	{Name: "docs", Summary: "Documentation tools: docs ste-lint | docs index", Group: "check", Subverbs: []string{"ste-lint", "index"}, Help: docsUsage, Run: runDocs},
	{Name: "solution", Summary: "Document deliverable contract: solution check <solutions/slug>", Group: "check", Run: runSolution},
	{Name: "cycle-health", Summary: "11-signal cycle integrity fingerprint", Group: "inspect", Run: runCycleHealth},
	{Name: "selfcheck", Summary: "Build self-check of the deliverable contract and handoff floor", Group: "check", Run: runSelfcheck},
	{Name: "plan-and-execute", Summary: "Two-pass dispatch: plan → execute", Group: "run", Run: runPlanAndExecute},
	{Name: "compose", Summary: "Ad-hoc phase composition", Group: "run", Run: runCompose},
	{Name: "models", Summary: "Model catalog and attempt performance: refresh | list | performance", Group: "agents", Run: runModels},
	{Name: "tokens", Summary: "Token-usage telemetry: report [--last N] (ranked per-phase consumers)", Group: "agents", Run: runTokens},
	{Name: "lessons", Summary: "Lesson analytics: lessons recurrence (the recurrence ledger by count)", Group: "backlog", Run: runLessons},
	{Name: "reachability", Summary: "Import-cycle-safety probe for structural test pins (reachability check-pin)", Group: "check", Run: runReachability},
	{Name: "clihealth", Aliases: []string{"cli-health"}, Summary: "CLI quota and credential benches: clihealth list | clear | usage", Group: "agents", Run: runClihealth},
	{Name: "cli", Summary: "Update the LLM CLIs and lint the CLI surface (cli update | cli lint)", Group: "agents", Run: runCLICommand},
	{Name: "practice", Summary: "CLI practice watch: practice watch [--dry-run] [--json]", Group: "backlog", Run: runPracticeCommand},
	{Name: "ratchet", Summary: "Size and raw-git ratchets: check [size|rawgit] | tighten [--check]", Group: "check", Run: runRatchet},
	{Name: "test", Summary: "Audit test quality against baseline shards (test audit [--check])", Group: "check", Run: runTest},
	{Name: "floor", Summary: "Run the CI floor, tier by tier", Group: "check", Run: runFloor},
	{Name: "yaml", Summary: "YAML and workflow check of the working tree: yaml check [--root DIR]", Group: "check", Run: runYAML},
	{Name: "test-scoped", Summary: "Run tests of changed packages and their importers (test-scoped)", Group: "check", Run: runTestScoped},
	{Name: "cover", Summary: "Coverage gate over a change: cover changed | cover strict", Group: "check", Run: runCover},
	{Name: "code", Summary: "Read-only code index: code callers | api | find | map | usage", Group: "inspect", Subverbs: []string{"callers", "api", "find", "map", "usage"}, Run: runCodeCommand},
	{Name: "ladder", Summary: "Retry ladder telemetry: ladder report [--json] [--project-root P]", Group: "inspect", Run: runLadderCommand},
	{Name: "context", Summary: "The cell context index of a phase agent: context index | open", Group: "agents", Run: contextcmd.New(contextcmd.Deps{Env: os.Getenv})},
	{Name: "context-fill", Summary: "Context-window fill telemetry: correlate (peak fill band vs cycle final verdict)", Group: "inspect", Run: runContextFill},
	{Name: "stage", Summary: "Shadow stage verification: stage verify | report", Group: "inspect", Run: runStage},
})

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
