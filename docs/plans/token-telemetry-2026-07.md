# Plan: Token-Usage Telemetry (per-phase + advisor + subagent) → Concurrency Token-Optimization Campaign

> **Status:** built, 2026-11-09 (8 of 8 slices on main; the advisor part of S5 is unverified). Superseded in part by [token-telemetry-2026-10](token-telemetry-2026-10.md), which adds phase, seat, round purpose and step. Earlier status: proposed, 2026-07-07.

> Supersedes the completed workspace-hygiene plan (preserved at docs/plans/workspace-hygiene-2026-07.md).

## Context

Token/quota burn blocks work — worst under concurrency (2 lanes) and provider rate-benching (codex benched 83% of last batch → all burn on claude). Operator directive: **measurement first** — "build the feature that monitors the token usage of each phase including orchestrator and advisor to better locate the max token usage"; research (2026 papers + OSS) stored as documented reports and turned into actionable tasks; **plan mode for design, evo loop for implementation**; strict TDD/clean-code/design-patterns; never stop the loop.

**Why measurement first**: every token field in the system is zero today under the default tmux drivers (`<phase>-usage.json` cost_usd=0; `BridgeResponse.Tokens` never populated). Local proxies show ~164 CLI session boots per 8-cycle batch, ~12 phase + advisor LLM calls/cycle, scout 5× any other phase, 20 fallback double-dispatches and 40 quota-exhaustion events per batch — but nothing attributes real tokens to phases. Optimization without a baseline would be blind.

## Design facts (verified by 3 Explore passes + 1 adversarial Plan review)

- **True single chokepoint = `bridge.Engine.Launch` (`go/internal/bridge/engine.go:323`)**. Every LLM call funnels through it: phase runners (runner.go:529), retro, swarm workers (swarmrunner.go:257), advisor Plan/RePlan/Propose (`advisorLaunch`, phase_advisor.go:250→277-293), failure-advisor (failure_advisor.go:115), plan-judge (phase_judge.go:67, unwired), campaign subagents, AND `evolve subagent run` (validateprofile.go:327-360 constructs the engine directly — bypasses the adapter, so the ADAPTER is NOT sufficient).
- **Canonical counts type exists and is wire-pinned**: `cyclestate.TokenUsage{Input, Output, CacheRead, CacheWrite}` (cyclestate/result.go:18-24; pinned by `TestTokenUsage_Wire`). `BridgeResponse.Tokens`/`CostUSD` (ports.go:293-294) and `PhaseResponse.Tokens` (phase.go:167) exist, zero-initialized. Runner already copies bres.Tokens→PhaseResponse on all return paths (runner.go:611-683). Do NOT mutate the counts type — provenance (source/cli/model/session) lives in the collector's own record.
- **Gaps that drop tokens today**: `recovery.PhaseOutcome` has CostUSD but no Tokens (outcome.go:44-47 → `phaseOutcomeFrom` drops them); swarm `LaunchResult` sums only CostUSD (swarmrunner.go:142,266); subagent `Result` drops them (subagent.go:70,231).
- **Per-attempt attribution is only possible at the Launch seam**: the CLI-fallback chain overwrites `bres` per candidate (runner.go:523-570; same in advisorLaunch) and the orchestrator retry loop overwrites per attempt (cyclerun_dispatch.go:164-171); `recordPhaseOutcome` (failure_learning.go:92-151) sees only the terminal response + attempt_count. 16+ terminal record sites — do NOT thread attempt arrays through them.
- **Ledger is the wrong sink** for telemetry: custom UnmarshalJSON wire struct silently drops unmapped fields (ports.go:129-223) + hash-chain bloat. Workspace ndjson sidecar is the right family.
- **Transcript reality (claude-tmux)**: pane cwd = worktree (driver_tmux_repl.go:110-121); fleet lanes have distinct worktrees → distinct `~/.claude/projects/<slug>/` dirs; **swarm readers share one worktree** → same slug dir, overlapping windows (the collision case); phase retries share the worktree but per-Launch windows are disjoint. Transcript lines carry their own `cwd`/`sessionId`, and every launch prompt embeds a unique artifact path (bridge.go:284-300) usable for content verification. Honor `CLAUDE_CONFIG_DIR`; treat slug format as an untrusted external contract.
- Aggregation rails exist: `phasetiming.Entry` (has CostUSD, no tokens) → `dossier.Build` projection; `cyclecost.PhaseCost` already has the 4 token fields (events-parse source, starved under tmux); `budgethistory.Collect` walks last-N cycles → `fleetbudget.Plan`.
- **No policy toggle**: always-on, fail-open (a read-only telemetry toggle would be feature-flag smell; add an ObserverPolicy-style block only when a real knob emerges).

## Slices (each cycle-sized, RED-first, apicover-named; loop-implemented)

| # | Content | Deps |
|---|---|---|
| **S1** | `internal/tokenusage` transcript scanner: config-root resolution (HOME + CLAUDE_CONFIG_DIR), slug-dir glob + **per-line cwd verification**, per-Launch window, usage summing with **message-id dedup**, content-verification tie-breaker (artifact path in first user message), source-confidence tags (`transcript` / `transcript-ambiguous` / `none`) | — |
| **S2** | Collector chain (fidelity order: transcript > eventsResult > scrollbackPeak) + refactor `cyclecost.parseEventsLog` per-phase extraction into a shared reusable func (no duplication) | S1 |
| **S3** | **`Engine.Launch` instrumentation**: populate `BridgeResponse.Tokens` + append one record per Launch to workspace `llm-calls.ndjson` `{ts, agent, phase, cli, model, attempt, tokens{in,out,cache_r,cache_w}, source, duration_ms, exit_code}` — per-attempt waste attribution falls out free; fail-open (collector error never fails a Launch) | S2 |
| **S4** | Terminal projection: add `Tokens` to `recovery.PhaseOutcome` + `phaseOutcomeFrom` + `phasetiming.Entry` + `<phase>-usage.json` sidecar; legacy read-compat for old artifacts | S3 |
| **S5** | Non-phase attribution: `AdvisorSpan` gains tokens (phase_advisor.go:330-338); swarm `LaunchResult` + subagent `Result` stop dropping tokens | S3 |
| **S6** | `phasetiming.Rollup` token rollups (totals, ByArchetype, cache-hit ratio = cache_read/(input+cache_read), wasted-on-failed-attempts from llm-calls.ndjson) + dossier `PhaseRecord` tokens | S4 |
| **S7** | `evolve tokens report [--last N]` (reuse budgethistory cycle walk): top consumers by phase/site/cycle/lane, cache-hit trend, waste class; `cyclecost` switches to sidecar-preferred source (events-parse fallback) | S6 |
| **S8** | Fleet join (shadow): `budgethistory.Throughput` gains median tokens/cycle (native units, never $); shadow-logged join with `quotastate.TightestRemaining` via existing `fleet.budget` spine — groundwork for admission control, zero behavior change | S6 |

### RED tests (verbatim)
- S1: `TestTranscriptScan_SumsUsageWithinWindow` · `TestTranscriptScan_DeduplicatesStreamedUsageByMessageID` · `TestTranscriptScan_ConcurrentSessionsSameDir_OnlyContentVerifiedCounted` · `TestTranscriptScan_MissingDirYieldsSourceNone`
- S2: `TestCollectorChain_FidelityOrderFirstNonEmptyWins`
- S3: `TestEngineLaunch_PopulatesBridgeResponseTokens` · `TestEngineLaunch_AppendsLLMCallRecordPerFallbackAttempt` · `TestEngineLaunch_CollectorErrorNeverFailsLaunch`
- S4: `TestRecordPhaseOutcome_ProjectsTokensToSidecarAndTiming` · `TestSidecar_LegacyWithoutTokensParses` · `TestTimingEntry_LegacyLogParses`
- S5: `TestAdvisorSpan_CarriesTokenUsage` · `TestSwarmMerge_SumsWorkerTokens` · `TestSubagentRun_RecordsUsage` (covers the adapter-bypass path)
- S6: `TestSummary_TokenRollupAndCacheHitRatio` · `TestBuild_ProjectsPhaseTokens`
- S7: `TestTokensReport_RanksPhasesByInputTokens` · `TestCycleCost_PrefersSidecarOverEvents`
- S8: `TestCollect_MedianTokensPerCycle` + fleetbudget shadow-log assertion

## Research base → stored deliverables (operator lands these after approval)

1. `docs/research/token-concurrency-2026/` — `README.md` (local burn evidence + priority translation), `papers.md` (18 sources: HiveMind admission −48-100% dead-agent waste/−96% eval cost; DeLM shared context −50%; "Don't Break the Cache" −41-80%; cache reads ITPM-exempt ≈5× effective quota; TokenDance 11-17× duplicated context; scoped contexts −82%; AGENTS.md files +>20% cost), `oss.md` (15 projects: SWE-agent masking −52.7%; aider repo-map/keepalive; OpenHands condenser; RTK −89%; Claude Code --resume/context-editing −84%; opencode uncached-tokens gotcha).
2. `docs/plans/token-telemetry-2026-07.md` — this design (loop-consumable).
3. Inbox items: S1 0.95 → S8 0.88 (deps noted) + phase-2 optimization items at 0.72-0.80 (gated on S7 baseline): cache-discipline audit, session-resume-on-retry, RTK-style tool-output compression hook, Go repo-map artifact, handoff digests, role-scoped instruction digests, tool-call memoization.

## Also at next batch boundary (operator, pre-approved chores)
Reconcile diverged local main (quiet tree: clear stray `.tmp.37299` from index — tracked-junk class, staging-guard item exists — then `git merge origin/main --no-edit`, no push; next lane ship pushes FF) → verify next main go CI run green (closes the CI investigation).

## Verification
- Per slice: `go test -race` on touched pkgs + repo-wide vet/gofmt + apicover -enforce (CI-parity); loop's own gates apply.
- End-to-end acceptance (after S7 soaks one batch): `evolve tokens report --last 8` shows non-zero per-phase tokens with source=transcript for claude-tmux phases, advisor calls attributed, per-attempt waste visible for any fallback chain, cache-hit ratio computed; dossiers carry token blocks; then phase-2 optimization items get their baseline weights re-ranked by MEASURED top consumers.

## First measurement outcome (2026-07-08)

Batch bkm5wr3ey (cycles 612-619, first full S1-S7 binary): report structure correct, **all token counts zero** — root cause: `Deps.TokenResolver` was wired at no composition root (`withDefaults` leaves nil = silently disabled; fail-open masked it). Full post-mortem + diagnostic recipe: [docs/research/code-audit-2026-07/token-telemetry-zero-postmortem.md](../research/code-audit-2026-07/token-telemetry-zero-postmortem.md). Fix queued as inbox item `token-resolver-production-wiring` (0.96). Acceptance for the NEXT boundary: non-zero `source=transcript` tokens per phase.

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| S1 transcript scanner | done | `go/internal/tokenusage/scanner.go`; tests `TestTranscriptScan_*` in `scanner_test.go`. First landing: [`84bdb5e`](https://github.com/mickeyyaya/evolve-loop/commit/84bdb5e47), [`dca6398`](https://github.com/mickeyyaya/evolve-loop/commit/dca6398cb) (2026-07-07) | none |
| S2 collector chain | done | `go/internal/tokenusage/chain.go`; [`98691af`](https://github.com/mickeyyaya/evolve-loop/commit/98691afad) (cycle 596) | none |
| S3 `Engine.Launch` records and `llm-calls.ndjson` | done | `go/internal/bridge/engine_launch_tokens_test.go`; `go/internal/llmcalls/record.go` ([`705559a`](https://github.com/mickeyyaya/evolve-loop/commit/705559a09)) | none |
| S4 terminal projection and sidecar | done | `go/internal/core/orchestrator_tokens_projection_test.go` | none |
| S5 advisor, swarm and subagent tokens | partial | Swarm: `swarm_tokens_test.go`. Subagent: `subagent_tokens_test.go`. The advisor span test `TestAdvisorSpan_CarriesTokenUsage` does not exist. Unverified for the advisor. | none; covered by the 2026-10 plan, superseded in part by [token-telemetry-2026-10](token-telemetry-2026-10.md) (phase, seat, round purpose and step; T1 to T9) |
| S6 phase rollups and dossier tokens | done | `go/internal/phasetiming/tokens_rollup_test.go` | none |
| S7 `evolve tokens report` | done | `go/cmd/evolve/cmd_tokens.go`; test `TestTokensReport_RanksPhasesByInputTokens`; [`8ff4a85`](https://github.com/mickeyyaya/evolve-loop/commit/8ff4a85fb) (cycle 593) | none; the follow-up `tokens-report-from-llm-calls` is open |
| S8 fleet join (shadow) | done | `MedianTokensPerCycle` in `go/internal/budgethistory/budgethistory.go:24` | none |
| Post-mortem fix: wire the token resolver | done | [`7e6bfa8`](https://github.com/mickeyyaya/evolve-loop/commit/7e6bfa8f8) (2026-11-09); `tokenusage.HostResolver` at the composition roots | none |
| Phase-2 optimization items (cache audit, session resume, handoff digests) | partial | Handoff digests: [`849a9c3`](https://github.com/mickeyyaya/evolve-loop/commit/849a9c3dd) (cycle 1942). Cache audit: the operator directives now go under the cycle-context boundary, and `go/acs/cycle534` pins the bridge-composed prefix (console build of `tokenopt-cache-discipline-audit`). Session resume is open. | `tokenopt-cache-discipline-audit`, `tokenopt-session-resume-on-retry` |

The measurement slices S1 to S8 are on main, and the token resolver is wired. The 2026-10 plan carries the work that remains: seat, round purpose and step. The advisor token part of S5 has no test of the named kind. No follow-up draft exists, because the 2026-10 plan covers it. ADR-0071 status was not checked.
