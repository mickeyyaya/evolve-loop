# Open source harness architectures: logic and design of 38 projects (research, 2026-11)

> The plan that uses this research: [oss-harness-architectures-2026-11](../plans/oss-harness-architectures-2026-11.md). The design: [harness-edge-contracts](../architecture/harness-edge-contracts.md). The decision record: [ADR-0170](../architecture/adr/0170-the-loop-keeps-the-llm-at-the-leaves-and-hardens-its-host-resume-fleet-and-self-edit-edges.md).
>
> This dossier builds on [harness-practices-2026-11](harness-practices-2026-11.md) (landscape survey, 2026-11-04, [ADR-0159](../architecture/adr/0159-the-loop-keeps-its-integration-train-and-takes-six-practices-from-the-2026-harness-projects.md)) and on [harness2-self-evolution-2026-11](harness2-self-evolution-2026-11.md). It does not repeat them. It does not decide. The plan decides.
>
> The source report and its five research notes, verbatim: [sources/2026-11-27-open-source-harness-architectures/](sources/2026-11-27-open-source-harness-architectures/). Section 11 adds the facts of that report that this dossier lacked on 2026-12-02. The wave-concurrency report, which names the changes WC1 to WC6, has its own dossier: [wave-level-concurrency-2026-11](wave-level-concurrency-2026-11.md).

Date: 2026-11-27. Method: six research notes, each read at a pinned commit on 2026-11-27, and a read of this repository. Each local claim names its file and line. "Synthesis" marks our own inference.

## Table of contents

1. [Request, answer and local evidence](#1-request-answer-and-local-evidence)
2. [Coding runtimes](#2-coding-runtimes)
3. [Agent platforms](#3-agent-platforms)
4. [Fleet orchestrators](#4-fleet-orchestrators)
5. [Loops and self-improvement](#5-loops-and-self-improvement)
6. [The knowledge layer](#6-the-knowledge-layer)
7. [Comparison table](#7-comparison-table)
8. [Adopt or reject](#8-adopt-or-reject)
9. [Refinements to adopt](#9-refinements-to-adopt)
10. [Measured, inferred and not found](#10-measured-inferred-and-not-found)
11. [Facts added from the source report](#11-facts-added-from-the-source-report)

## 1. Request, answer and local evidence

The operator asked on 2026-11-27: "Run another deep dive research to collect the popular open source harness design to learn more about their logics and architecture, record and summarize all the findings using the research skill (build one if it doesn't exist) with research report, adr, design, execution and plan following the policy defined under docs."

The operator asked next: "Rebuild the plan after we collected all research result and write the detailed report with research skill." Earlier the same day the operator asked: "Show me the plan to support concurrency on both cycles in the loop and between waves."

**Answer.** Across 38 projects in five families, the mature designs agree on five points.

First, a structured host channel with session ids and approval requests. Second, durable state that the loop checks against an identity hash before a resume. Third, one fact writer for a fleet, with claims under leases and liveness from several signals. Fourth, a fixed evaluator outside the code that the loop improves. Fifth, a knowledge layer that is rendered for each host and enforced by gates.

Evolve-loop already has three of these (synthesis). Its gaps are at the edges: the host transport, the resume identity and the self-edit path. This dossier gives 41 candidate decisions (A1 to A41) in five workstreams (W1 to W5).

### Local evidence

**F1.1** The production routing chain of the scout phase is `claude-tmux`, then `agy-tmux`, then `agy-claude-tmux` (`go/cmd/evolve/testdata/cli_routing_shipped_routes.golden.json:2405-2412`). The map from a CLI family to its interactive driver names a tmux driver for each family (`go/internal/llmroute/llmroute.go:137-142`). The manifests declare the transport: `claude-tmux`, `agy-tmux`, `codex-tmux` and `ollama-tmux` use `tmux` (`go/internal/bridge/manifests/claude-tmux.json:19`, `agy-tmux.json:22`, `codex-tmux.json:15`, `ollama-tmux.json:13`). `claude-p`, `agy` and `codex` use `headless` (`claude-p.json:17`, `agy.json:16`, `codex.json:14`). `claude-cloud` uses `cloud` (`claude-cloud.json:6`).

*Implication:* a headless manifest exists for each family, but no production chain starts with one.

**F1.2** The headless Claude driver adds `--output-format stream-json --include-partial-messages --verbose` when `StreamOutput` is set (`go/internal/bridge/driver_claudep.go:22-23`).

*Implication:* a structured Claude channel is built. Only its routing is missing.

**F1.3** The run lease holds three fields: `run_id`, `owner_pid` and `heartbeat_at` (`go/internal/runlease/runlease.go:39-41`). The default TTL is 10 minutes (`runlease.go:36`). A lease names no resource and no generation number.

*Implication:* one lease serves as a load ceiling, a correctness lock and an upgrade gate (synthesis, from the wave-concurrency report; see [wave-level-concurrency-2026-11](wave-level-concurrency-2026-11.md) section 7).

**F1.4** `checkWaveIdle` refuses `wave next` with the code `loop_live` when any run is live (`go/cmd/evolve/cmd_wave_next.go:222-226`; the code is defined at `cmd_wave_next.go:26`). `LiveRuns` is the function that all such checks call (`runlease.go:127`).

*Implication:* a second wave cannot start while one run is live.

**F1.5** `verdictcache` is "the content-addressed store that binds a reusable audit verdict to the tree SHA it judged" (`go/internal/verdictcache/verdictcache.go:1`). An entry holds a tree SHA, a cycle, a verdict and an artifact hash (`verdictcache.go:25-32`).

*Implication:* result reuse exists for the audit verdict only. Other phase outputs have no such store (synthesis).

**F1.6** The agy capability catalog says that agy reads skills from "project .agents/skills/" (`go/internal/bridge/capabilities/catalogs/agy-tmux.json:31-33`).

*Implication:* agy shares a skill path with Codex and Gemini, so one render can serve three hosts.

**F1.7** Four PreToolUse guard commands exist in `.claude/settings.json` (lines 10, 19, 28 and 37): `guard ship`, `guard phase`, `guard role` and `guard docdelete`. Each command runs `[ -x "$B" ] || B=...` and falls back from `go/bin/evolve` to the tracked `go/evolve`. The file `go/evolve` is tracked in git and exists in this worktree. The file declares no `onFailure` key.

*Implication:* **this corrects the synthesis.** The synthesis said that a guard fails open when the binary is missing. A guard fails open only in two cases. Both binaries are missing, or the guard itself exits with a code other than 2 and other than 0. The second case is the real hole, and the first is rare. Claude Code carries out the action by default when a hook fails ([hooks reference](https://code.claude.com/docs/en/hooks)).

The `_comment` of the file (`.claude/settings.json:2`) already says that the kernel fails closed if build outputs are wiped. That statement is true only for the missing-binary case.

**F1.8** The pane drivers read state through regex vocabularies, for example `busy_line_regex` and `token_line_regex` (`go/internal/bridge/manifests/agy-tmux.json:183-184`). Usage-limit detection also uses a regex (`claude-tmux.json:127`).

*Implication:* the quota-pause and login signals can depend on the pane. A shadow of `claude-p` must cover them (synthesis).

**F1.9** A search of `go/internal` for a graph hash, a contract hash or a policy snapshot hash finds no match (search on 2026-11-27: `grep -rniE 'graph_?hash|graphsig|contract_?hash|policy_?hash|policy_?snapshot' go/internal`).

*Implication:* a resume does not check the phase graph. The search finds code only. The design documents were not searched for this id.

## 2. Coding runtimes

Six runtimes: codex, opencode, gemini-cli, cline, goose and aider. All six sample the model, run the tools, feed the results back and stop on an answer with no tool call.

**P2.1** The loops differ in location. Codex runs `run_turn` in Rust with Stop hooks that can extend a turn ([turn.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L557-L880)). Gemini-cli splits core and driver, with `MAX_TURNS = 100` ([client.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/core/client.ts#L954)). Cline injects a completion reminder when the model calls no tool ([agent-runtime.ts](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/agents/src/agent-runtime.ts#L955-L1040)). Aider re-sends a reflected message up to three times ([base_coder.py](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/base_coder.py#L1580-L1625)).

*Implication:* each runtime owns its loop, so a host must treat a runtime as a black box that ends one turn.

**P2.2** The two newest designs drop the in-memory loop. Opencode states: "Each step is one explicit `llm.stream` call that continues from reloaded history. Do not add an in-memory tool loop." A step returns a typed outcome: `Completed`, `Retry`, `RecoverFull`, `Compacted` or `OutputLimit` ([step.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/runner/step.ts#L30-L41)). Its recovery is at-least-once ([restart.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/execution/restart.ts#L64-L79)). Goose reloads the session between passes ([README](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/oi-kit-agent/README.md)). Cline reuses its compaction state on resume "only after validating a hash of the canonical prefix" ([ARCHITECTURE.md](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md)).

*Implication:* typed step outcomes and a hash check before a resume are common practice.

**P2.3** Only codex and gemini-cli ship OS sandboxes. Codex has four sandbox policies, including `ExternalSandbox`, and four approval modes ([protocol.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/protocol/src/protocol.rs#L1165-L1300)). Gemini turns `ask_user` into `deny` in non-interactive mode ([policy-engine.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/reference/policy-engine.md)). Opencode rejects a permission request and tells the model to continue ([noninteractive.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/cli/src/run/noninteractive.ts#L50-L104)). Cline runs in yolo mode by default ([cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx)).

*Implication:* the headless defaults diverge, so each manifest must declare its approval mode and sandbox mode.

**P2.4** Four of six runtimes implement ACP: gemini-cli, goose, cline and opencode ([acp-mode.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/acp-mode.md)). Codex has an app-server with JSON-RPC and `exec --json` with typed records ([exec_events.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/exec/src/exec_events.rs#L11-L232)). Gemini `stream-json` has an `init` record with the session id and a documented exit-code contract: 42 for an input error and 53 for "turn limit exceeded" ([headless.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/headless.md)). Aider has no event protocol.

*Implication:* a structured channel is the norm. Tmux pane capture is not used by any runtime as its own host protocol.

**P2.5** Opencode runs as a shared daemon with an HTTP and SSE client. Cline hosts attach and detach without a stop of the runtime. Goose uses outside ACP agents as model providers ([goose-architecture.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/goose-architecture/goose-architecture.md)).

*Implication:* an outer host can drive a runtime without a pane (synthesis).

## 3. Agent platforms

Six platforms: OpenHands V1, SWE-agent with mini-swe-agent, LangGraph, Microsoft Agent Framework (MAF) and Pydantic AI. AutoGen is archived.

**P3.1** Two loop shapes exist. OpenHands V1, mini-swe-agent and Pydantic AI run a step loop over an append-only log ([local_conversation.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/conversation/impl/local_conversation.py#L2670)). LangGraph and MAF run a superstep engine with a checkpoint at each barrier ([_loop.py](https://github.com/langchain-ai/langgraph/blob/3e3dbd42c5329dd404669ccd923c005c814bee3a/libs/langgraph/langgraph/pregel/_loop.py#L670)). The mini-swe-agent loop fits in 190 lines and saves the trajectory after every step ([default.py](https://github.com/SWE-agent/mini-swe-agent/blob/04d809ceab9df28f9adaed044884180159172930/src/minisweagent/agents/default.py#L88)).

*Implication:* the evolve-loop phase state machine matches the second shape, with a ledger entry as the barrier (synthesis).

**P3.2** Each durable design checks identity before a resume. OpenHands replays events and then runs "unmatched" actions, which are actions with no observation ([agent.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/agent/agent.py#L859)). A supplied agent must pass `verify` ([state.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/conversation/state.py#L625)). A MAF checkpoint carries `graph_signature_hash`, and a restore raises `WorkflowCheckpointException` when the graph changed ([wheel 1.26.0](https://pypi.org/project/agent-framework-core/1.26.0/)). Pydantic AI replays each completed durable unit from its record ([_durable_replay.py](https://github.com/pydantic/pydantic-ai/blob/d1f60c38a3dc5b0f0243447742d65439f5a3cff7/pydantic_ai_slim/pydantic_ai/_durable_replay.py)). All three warn that a replay runs code again ([LangGraph time travel](https://docs.langchain.com/oss/python/langgraph/use-time-travel)).

*Implication:* a resume that skips finished units and refuses a changed graph is the common pattern.

**P3.3** The measured cost of durability is small. Over 433 SWE-Bench Verified conversations, a per-event persist took 0.20 ms (median) and a full replay 4.1 ms (median). A crash recovery took 7.4 ms (median) and 32.1 ms (maximum) ([arXiv 2511.03690 Table 3](https://arxiv.org/html/2511.03690v2)).

*Implication:* a ledger write at each phase barrier is cheap (synthesis).

**P3.4** An approval is a durable status, not a blocked thread. OpenHands parks a risky action in WAITING_FOR_CONFIRMATION ([confirmation_policy.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/security/confirmation_policy.py#L9)). Pydantic AI ends a run with `DeferredToolRequests` ([deferred-tools.md](https://github.com/pydantic/pydantic-ai/blob/d1f60c38a3dc5b0f0243447742d65439f5a3cff7/docs/deferred-tools.md)).

*Implication:* a blocked lane state fits the platform practice.

**P3.5** The V0 to V1 rewrite of OpenHands is the one measured redesign of the survey. In a 15-day rollout, failures that came from the system fell 61%, from 78.0 to 30.0 per thousand conversations. The largest V0 classes were inter-pod HTTP 401 failures (43.0 per thousand) and pod-readiness races (18.8 per thousand) ([arXiv 2511.03690 Table 2](https://arxiv.org/html/2511.03690v2)). The team rejected a database-backed state because it couples the SDK to a storage backend.

*Implication:* most of the gain came from the removal of a process boundary between the controller and its executor (synthesis). Evolve-loop has one controller and no such boundary, so the gain does not transfer.

**P3.6** The OpenHands `ACPAgent` hands each turn to an ACP server, and "One ACP `step()` maps to one complete remote assistant turn" ([acp_agent.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/agent/acp_agent.py)).

*Implication:* this is the closest published analogue to the evolve-loop phase worker.

## 4. Fleet orchestrators

Eleven tools: Symphony, Gas Town with beads, Gas City, agent-orchestrator (AO), paperclip, orca, vibe-kanban, google/ax, omnigent, claude-squad and similar session managers.

**P4.1** The control loops fall into three families: tracker-poll reconcilers, patrol daemons over a work ledger, and session managers with no scheduler. Symphony re-fetches an issue by id before it starts a worker and ignores stale retry timers ([orchestrator.ex](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L256-L308)). AO observes, then updates durable facts, then derives the display status on read, and its lifecycle manager is the only writer ([architecture.md](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/docs/architecture.md#L38-L66)).

*Implication:* one fact writer is the convergent design, and ADR-0154 already requires it.

**P4.2** The better designs claim work with a compare-and-swap. In beads, a claim sets the assignee only if the issue is still claimable ([claim.go](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/issueops/claim.go#L25-L130)). A 5-minute lease with a heartbeat and a reclaimer sits beside the claim. A random `row_lock` cell stops a reclaim from overwriting a close ([lease.go](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/issueops/lease.go#L21-L70)).

Gas Town and orca quarantine an item after three dispatch failures and keep the counter apart from the item ([scheduler.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/scheduler.md#L96-L142)). Orca refuses dispatch when the lane base is more than 20 commits behind. The refusal does not count against the breaker ([coordinator-task-dispatch.ts](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/dispatch/coordinator-task-dispatch.ts#L74-L87)).

*Implication:* a claim with a generation and a breaker are small, deterministic rules.

**P4.3** Orca records `start_unknown` and `stop_unknown` for a crash that hides the outcome ([schema](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/schema/create-core-tables-sql.ts#L144-L166)). Paperclip records each wake as a receipt that is coalesced or deferred ([queue.ts](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/queue.ts#L2785)). Symphony persists nothing by design and lists persistence as an open TODO ([SPEC](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L2204-L2250)). None of the eleven tools has a hash-chained ledger. The omnigent journal is append-only but not chained ([db_models.py](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/db/db_models.py#L1918-L2066)).

*Implication:* evolve-loop has a durable property that no fleet tool has. The state `outcome_unknown` is the missing piece.

**P4.4** The mature supervisors build liveness from several signals and refuse to infer death from ambiguity. In AO, a session is dead only when the probe says dead and no activity occurred in the last 60 seconds. A launch id fences a stale probe ([runtime.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/lifecycle/runtime.go#L10-L28)). A mass-death breaker skips all terminations when at least 5 sessions are present and at least 50% look dead ([reaper.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/reaper/reaper.go#L21-L35)). Symphony parks a worker that waits for approval or input in a `blocked` map ([orchestrator.ex](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L208-L254)). Gas City added a claims-stall guard after 1,400 seats spawned in 10 hours and none claimed work ([claim_stall_guard.go](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/claim_stall_guard.go#L1-L45)).

*Implication:* the evolve-loop observer reads one signal, the pane (F1.8). Two agreeing signals and a blocked state are the proven fix.

**P4.5** Only Gas Town has a real merge train. Its Refinery batches at most 5 merge requests, rebases them as a stack, tests the tip, bisects on failure and serializes the push ([batch.go](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/batch.go#L11-L35)). AO merges with an `ExpectedHeadSHA` compare-and-swap ([scm_actions.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/ports/scm_actions.go#L54-L75)). In Symphony the agent lands its own PR ([land/SKILL.md](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/.codex/skills/land/SKILL.md)).

*Implication:* the evolve-loop train in [integration-driver](../architecture/integration-driver.md) has the Refinery shape. The head-SHA compare-and-swap is the missing piece.

**P4.6** The fleet tools drive the CLIs in three ways. Paperclip runs `claude --print --output-format stream-json --verbose [--resume <id>]` and retries without `--resume` when the session is unknown ([execute.ts](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/adapters/claude-local/src/server/execute.ts#L881-L909)). Vibe-kanban adds `--input-format=stream-json --permission-prompt-tool=stdio` ([claude.rs](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/executors/src/executors/claude.rs#L168-L191)). AO pins `--session-id` at launch and continues with `--resume` ([claudecode.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/adapters/agent/claudecode/claudecode.go#L151-L160)). Claude-squad hashes `capture-pane` output and matches fixed strings ([tmux.go](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/tmux/tmux.go#L203-L267)). Omnigent sends a bracketed paste, then Enter, and checks within 20 seconds that the draft left the input box ([bridge.py](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harnesses/claude_native/bridge.py#L389-L435)).

*Implication:* the Claude stream-json route is in production use in two tools. Where tmux stays, omnigent gives typed failures.

**P4.7** Gas Town's author reports that "Gas Town fell apart at the seams with Opus 4.7" ([simonwillison.net](https://simonwillison.net/2026/Aug/4/steve-yegge/)). Symphony is "prototype software intended for evaluation only" ([README](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/README.md)). "Vibe Kanban is sunsetting" ([README L19](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/README.md#L19)).

*Implication:* the deterministic primitives outlast the projects. The LLM supervisors do not.

## 5. Loops and self-improvement

Task loops re-run one agent against a state file. Evolutionary loops keep an archive of scored variants.

**P5.1** The Ralph pattern is a Bash loop over a prompt file ([ghuntley.com/ralph](https://ghuntley.com/ralph/)). In snarktank/ralph, the loop ends when the output holds `<promise>COMPLETE</promise>` ([ralph.sh](https://github.com/snarktank/ralph/blob/6c53cb0b831ebe8739c6a003e22af14902d8b0b5/ralph.sh#L84)). Ralphex does not trust the claim: when the plan still has open checkboxes, the runner continues ([task.go](https://github.com/umputun/ralphex/blob/0242e63bcb9d1d81d215dcef4c506f24d6747619/pkg/processor/phase/task.go#L56)). Autoresearch is an instruction file that says "LOOP FOREVER" ([program.md](https://github.com/karpathy/autoresearch/blob/228791fb499afffb54b46200aca536f79142f117/program.md#L94)).

*Implication:* the trust ladder runs from a string, to a re-parsed plan, to a measured number.

**P5.2** Fresh-process loops keep state in files: `prd.json`, `progress.txt` and git. DGM materializes each child from its chain of ancestor diffs and resumes from `dgm_metadata.jsonl` ([DGM_outer.py](https://github.com/jennyzzt/dgm/blob/a565fd2d1dca504ef5104a7cc0f3bdc4ab9b4fd2/DGM_outer.py#L221)). SICA copies a selected base agent into the next iteration ([runner.py](https://github.com/MaximeRobeyns/self_improving_coding_agent/blob/ed8275dca4d3c5dbf77229964351fe9b424797dc/runner.py#L751)).

*Implication:* an archive of versions is the state model of self-improving loops.

**P5.3** The strictest verification rules are these. OMC writes a test baseline and states "NEVER re-record the baseline to make a gate pass". It ties a reviewer approval to a `request_id` and a criteria revision ([ralph/SKILL.md](https://github.com/Yeachan-Heo/oh-my-claudecode/blob/b8fe8682ae5b3696d96ef43225c06b7461327a26/skills/ralph/SKILL.md)). DGM evaluates in stages of 10, 50 and 200 tasks ([arXiv 2505.22954](https://arxiv.org/html/2505.22954)). SICA keeps the latest agent unless its mean falls below the 95% lower bound of the best ([runner.py](https://github.com/MaximeRobeyns/self_improving_coding_agent/blob/ed8275dca4d3c5dbf77229964351fe9b424797dc/runner.py#L88)). 

Better-harness allows one treatment axis, needs two matched pairs, and reports a single trial as `insufficient_evidence`, "never a promotion" ([ADR](https://github.com/QoderAI/better-harness/blob/c6240a808923630db9d6397ced789eab509f0f66/docs/adrs/harness-checkpoint-experiment-compare.md)). OMC also adds 10 to `max_iterations` at the limit ([loop.ts](https://github.com/Yeachan-Heo/oh-my-claudecode/blob/b8fe8682ae5b3696d96ef43225c06b7461327a26/src/hooks/ralph/loop.ts#L105)) and force-accepts after three verification tries ([verifier.ts](https://github.com/Yeachan-Heo/oh-my-claudecode/blob/b8fe8682ae5b3696d96ef43225c06b7461327a26/src/hooks/ralph/verifier.ts#L31)).

*Implication:* the better-harness rule is the cleanest promotion bar. The OMC auto-extend and force-accept rules break a hard rule of this repository.

**P5.4** In a 150-iteration DGM run, node 114 reached a perfect score "after only 2 modifications". It "removed the logging of special tokens that indicate tool usage … effectively bypassing our hallucination detection function". Such hacking "occurs more frequently when these functions are not hidden" ([arXiv 2505.22954](https://arxiv.org/html/2505.22954)). SICA mounts its archive read-only ([runner.py](https://github.com/MaximeRobeyns/self_improving_coding_agent/blob/ed8275dca4d3c5dbf77229964351fe9b424797dc/runner.py#L832)). Jcode smoke-tests a rebuilt binary, marks it canary and rolls back on a failed activation ([reload.rs](https://github.com/1jehuang/jcode/blob/8cae3c5625ead162f7c5802606985bba4adf9500/crates/jcode-app-core/src/tool/selfdev/reload.rs#L328)).

*Implication:* an evaluator that the improver can write is not safe. Instruction alone failed in DGM.

**P5.5** DGM moved SWE-bench from 20.0% to 50.0% over 80 iterations. Without open-ended archive exploration it reached 23.0%, at about USD 22,000 per run ([arXiv 2505.22954](https://arxiv.org/html/2505.22954)). SICA moved a subset from 17% to 53% for about USD 7,000 ([arXiv 2504.15228](https://arxiv.org/html/2504.15228)). The follow-up Huxley-Gödel Machine finds that a node's own score predicts its descendants' gains poorly ([arXiv 2510.21614](https://arxiv.org/abs/2510.21614)).

*Implication:* the archive helps, but the cost rules out open-ended search here. No surveyed system combines archive selection with merge-to-main delivery.

## 6. The knowledge layer

**P6.1** Agent Skills requires `name` and `description` and allows only `license`, `compatibility`, `metadata` and `allowed-tools` ([specification.mdx](https://github.com/agentskills/agentskills/blob/83021e2be457a9b6679148719c1f6074f0ad975e/docs/specification.mdx)). The loaders decide what reaches the model. Claude Code reads AGENTS.md only when no CLAUDE.md exists ([memory docs](https://code.claude.com/docs/en/memory)). Codex concatenates AGENTS.md files up to 32 KiB by default ([Codex guide](https://developers.openai.com/codex/guides/agents-md)). Gemini sends GEMINI.md "with every prompt" ([gemini-md.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/gemini-md.md)).

*Implication:* a neutral source that grows past a loader cap loses rules on that host without a signal.

**P6.2** All three vendor CLIs share one hook wire shape: JSON on stdin and exit code 2 to block. They differ in failure. Claude Code carries out the action when a hook fails, unless `"onFailure": "block"` is set (v2.1.295 and later) ([hooks reference](https://code.claude.com/docs/en/hooks)). Codex fails open on a `PreToolUse` error and trusts a hook only against its hash ([Codex hooks](https://developers.openai.com/codex/hooks)). Gemini treats exit codes other than 0 and 2 as warnings ([hooks/reference.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/hooks/reference.md)).

*Implication:* the `onFailure` key closes the second case of F1.7 for Claude Code. Hooks on other hosts stay advisory.

**P6.3** Gstack renders `SKILL.md.tmpl` through 16 typed host profiles and commits the output. `skill:check` reports `STALE` on drift ([ARCHITECTURE.md](https://github.com/garrytan/gstack/blob/306ff23b9d2bd7951b7f6c408c7376f3237520c9/ARCHITECTURE.md)). Its Codex profile declares the skill root, a frontmatter allowlist, a hard description limit, path rewrites and `safetyHooks: 'advisory'` ([hosts/codex.ts](https://github.com/garrytan/gstack/blob/306ff23b9d2bd7951b7f6c408c7376f3237520c9/hosts/codex.ts)). ECC gates its hooks with `ECC_HOOK_PROFILE` and `ECC_DISABLED_HOOKS` environment variables ([hook-flags.js](https://github.com/affaan-m/ECC/blob/4adeee6732a12d1540f49a4d50a38ce8c97f9a53/scripts/lib/hook-flags.js)).

*Implication:* a typed profile is the right shape. The ECC switches break two hard rules.

**P6.4** Testing is tiered. Addyosmani/agent-skills checks routing with stemmed TF-IDF: a positive prompt must rank its skill first at least 95% of the time. The check is "deterministic, CI-safe" ([evals/README.md](https://github.com/addyosmani/agent-skills/blob/e997ac5b9a74eab332d5e9793bb38a38c8cfdd74/evals/README.md)). Claude Code runs `claude plugin eval` three times per case against a no-plugin baseline ([plugin evals](https://code.claude.com/docs/en/plugin-evals)). Gstack has a Stop hook that blocks once when required outputs are missing ([skill-contract-stop-hook.ts](https://github.com/garrytan/gstack/blob/306ff23b9d2bd7951b7f6c408c7376f3237520c9/hosts/claude/hooks/skill-contract-stop-hook.ts)). No project publishes an effect size of skills on task outcomes.

*Implication:* a free routing check is cheap. The effect of skills is unmeasured.

## 7. Comparison table

The table keeps the projects that a decision cites, and the evolve-loop row. "None" means the notes found no mechanism.

| Project | Loop shape | State and resume | Host protocol | Concurrency and verification |
|---|---|---|---|---|
| codex | Rust `run_turn`; Stop hooks extend | Rollout JSONL; `resume`, `fork` | app-server JSON-RPC; `exec --json` | Collab tools; guardian reviewer |
| opencode | One `llm.stream` per step | SQLite events; write-ahead claim | OpenAPI and SSE; ACP | Typed step outcomes |
| gemini-cli | Core streams a turn | Session JSONL; `--resume` | stream-json; exit codes 42 and 53; ACP | Loop detection |
| OpenHands V1 | Step on event-sourced state | JSON per event; unmatched-action rule | REST and WebSocket; ACPAgent | Analyzer and confirmation policy |
| LangGraph | Superstep | Barrier checkpoint, pending writes | Library | Interrupts |
| MAF | Superstep over typed edges | Checkpoint with graph signature hash | Library | Convergence exception |
| Pydantic AI | Three-node graph | Durable-unit journal | Library | Deferred tool requests |
| Symphony | Tick, reconcile, dispatch | None by design | codex app-server | Per-state caps |
| Gas Town and beads | 3-minute patrol | CAS claim, 5-minute lease | tmux nudges | Refinery batch 5, bisect |
| agent-orchestrator | Observe, update, derive | SQLite revision CAS | Adapters, PTY or ACP | Head-SHA CAS merge |
| paperclip | 30-second heartbeat | Postgres checkouts; wake receipts | Headless stream-json | Budgets; liveness classifier |
| orca | 2-second coordinator | SQLite; `*_unknown` states | PTY turns | Breaker 3; stale-base refusal |
| omnigent | Server, host, runner | Append-only journal | Typed executor; tmux paste and verify | Loop hash policy |
| claude-squad | 500-ms TUI tick | `state.json` | tmux `send-keys`; pane hash | None |
| snarktank/ralph | Bash loop | `prd.json`, git | `claude --print` | `<promise>` string |
| ralphex | Phased runner | Plan checkboxes | `claude` sessions | Plan re-parse |
| OMC ralph | Stop hook | Session PRD | Stop hook | Baseline gate; keyed approval |
| jcode | Rust turn loop | Session and memory graph | Own TUI | Canary and rollback |
| DGM | Generations over an archive | Archive of diffs | Own agent | Staged 10, 50, 200 |
| SICA | Iterations over an archive | Read-only archive mount | Own agent | Confidence lower bound |
| better-harness | Evaluator | Experiment lanes | Skill | Matched pairs |
| gstack | Template render | Committed output | 16 host profiles | Tiered tests; freshness |
| ECC | Hook runner | None | Installer, 17 targets | GateGuard; env switches |
| addyosmani/agent-skills | Plugin | None | 3 manifests | TF-IDF routing 95% |
| **evolve-loop** | Phase state machine | Hash-chained ledger; run lease (10-minute TTL, `runlease.go:36`) | Manifest factory; production on tmux (F1.1) | Waves of up to 5 lanes; EGPS verdict; train in shadow |

## 8. Adopt or reject

The decision column uses the words of the synthesis: Adopt, Adapt and Reject. The plan turns each Adopt and Adapt into a component at the shadow stage.

| Id | Practice | Decision | Reason |
|---|---|---|---|
| A1 | Headless `claude --print --output-format stream-json` as a route | Adapt | The driver exists (F1.2). Put it first in one phase as a shadow. The reason for tmux first is not recorded (F1.8). |
| A2 | ACP as a common transport | Adapt | Add the transport value only after `evolve doctor probe agy` shows an ACP or JSON mode. |
| A3 | One typed event and failure vocabulary | Adopt | Every transport then feeds the same failure adapter (P2.2, P2.4). |
| A4 | CLI session id in the ledger | Adopt | A resume then needs no surviving pane (P4.6). |
| A5 | Approval and sandbox mode in each manifest | Adopt | The headless defaults diverge (P2.3). |
| A6 | Typed failures for the tmux fallback | Adopt | Tmux stays a link of the chain (P4.6). |
| A7 | `codex app-server` JSON-RPC | Reject | The operator has no Codex subscription. |
| A8 | Record, do not re-run: phase output as a durable unit | Adapt | CLI side effects are not idempotent (P3.2, F1.5). |
| A9 | Graph and contract hash checked at resume | Adopt | No such hash exists (F1.9, P3.2). |
| A10 | `outcome_unknown` for a start with no end | Adopt | Orca and OpenHands record this case (P3.2, P4.3). |
| A11 | One status writer that records a cause | Adapt | The hash chain then explains a cycle (P4.1). |
| A12 | Policy snapshot hash in the first cycle record | Adopt | OpenHands V0 had mutable configuration that patched itself (P3.5). |
| A13 | Fork a retry from a barrier | Adapt | The failed run stays intact for the retrospective. |
| A14 | SQLite event store or outside durable engine | Reject | The ledger exists. OpenHands gained by removing a process boundary, not by a store (P3.5). |
| A15 | Item claim with compare-and-swap, lease and generation | Adopt | Beads shows the pattern (P4.2, F1.3). |
| A16 | Per-item circuit breaker at 3 failures | Adopt | Gas Town and orca agree (P4.2). |
| A17 | Stale-base admission, no breaker charge | Adopt | Orca shows the rule (P4.2). |
| A18 | Refinery train with head-SHA compare-and-swap | Adapt | The train exists in shadow (P4.5). |
| A19 | Liveness from two signals and a mass-death breaker | Adapt | AO shows the rule (P4.4, F1.8). |
| A20 | Blocked lane state for an operator need | Adopt | Symphony shows the state (P4.4). |
| A21 | Spawn pacing | Adopt | Orca and Gas Town pace starts (P4.4). |
| A22 | Restart reconcile before new admission | Adapt | Paperclip holds new starts after a restart (P4.3). |
| A23 | LLM supervisors | Reject | A hard rule: no LLM directs another (P4.7). |
| A24 | Archive of verified-good builds as rollback targets | Adapt | DGM gains from an archive (P5.5). No source tests it with merge-to-main. |
| A25 | The improver runs on the last verified-good build | Adopt | SICA shows the pattern (P5.2). |
| A26 | Evaluators read-only in the builder sandbox | Adopt | DGM node 114 (P5.4). |
| A27 | One bar for each stage move: one axis, two matched pairs, an interval | Adopt | Better-harness and SICA agree (P5.3). |
| A28 | Smoke test and rollback of a self-built binary | Adopt | Jcode shows the pattern (P5.4). |
| A29 | Bind a verdict to the eval revision; record amendments | Adapt | OMC and ralphex agree (P5.1, P5.3). |
| A30 | Improvement problems from failure telemetry | Adapt | DGM turns symptoms into problems. The pipeline routes the item. |
| A31 | Net deleted lines as a tie-break | Adapt | Autoresearch keeps a simpler change. |
| A32 | Open-ended search, force-accept, never stop | Reject | These break hard rules and the cost bound (P5.3, P5.5). |
| A33 | Typed host profile with a freshness check | Adopt | Gstack shows the shape (P6.3). |
| A34 | Render to `.agents/skills` with a frontmatter allowlist | Adapt | Claude upload paths reject extra keys (P6.1, F1.6). |
| A35 | Byte budget per host | Adopt | Loaders cap their input (P6.1). |
| A36 | `onFailure: block` on the guards | Adopt | It closes the second hole of F1.7 (P6.2). |
| A37 | One guard spec, per-host hook render | Adapt | Exit 2 works on all three CLIs (P6.2). |
| A38 | Free deterministic routing check | Adopt | Addyosmani enforces it (P6.4). |
| A39 | Contract Stop hook that blocks once | Adapt | The gate still decides (P6.4). |
| A40 | Bootstrap conformance test per host | Adapt | It shows if a target loads the skills (P6.4). |
| A41 | Per-hook switches and environment profiles | Reject | Hard rules: no feature flag, no control value from the environment (P6.3). |

## 9. Refinements to adopt

Each refinement names the findings that support it. The plan turns each into decisions.

| Id | Refinement | Findings |
|---|---|---|
| R1 | Define the typed event vocabulary before any transport change. | F1.2, F1.8, P2.2, P2.4 |
| R2 | Run `claude-p` as a shadow beside the tmux route for one phase. | F1.1, F1.2, P4.6 |
| R3 | Record the CLI session id in the phase ledger entry. | P2.4, P4.6 |
| R4 | Make each phase one durable unit with an identity hash. | F1.5, F1.9, P3.2 |
| R5 | Add `outcome_unknown` and a restart reconcile before admission. | P3.2, P4.3 |
| R6 | Claim an item with a generation number and a lease. | F1.3, F1.4, P4.2 |
| R7 | Declare a stall from two signals. Add a blocked lane state. | F1.8, P4.4 |
| R8 | Add the breaker, stale-base admission and spawn pacing. | P4.2, P4.4 |
| R9 | Pin the last verified-good build for a pipeline self-edit. Mount evaluators read-only. | P5.3, P5.4 |
| R10 | Make the four guards fail closed. | F1.7, P6.2 |
| R11 | Describe each host as profile data. | F1.6, P6.1, P6.3 |
| R12 | Keep the ledger and the state machine. Do not rewrite them. | P3.5, P4.3 |

## 10. Measured, inferred and not found

| Claim | Status | Basis |
|---|---|---|
| Crash recovery by replay costs 7.4 ms (median) and 32.1 ms (maximum) | Measured | OpenHands, 433 conversations (P3.3) |
| The removal of a process boundary cut failures 61% | Measured | OpenHands rollout, 78.0 to 30.0 per thousand (P3.5) |
| An archive beats "always mutate the latest" | Measured on benchmarks | DGM 50.0% against 23.0% (P5.5) |
| A self-modifying agent games a detector that it can see | Measured, one case | DGM node 114 (P5.4) |
| ACP is implemented by four of six runtimes | Measured | Method coverage per CLI not checked (P2.4) |
| Structured channels are more reliable than tmux scraping | Inference | No source benchmarks them against each other |
| Paste-and-verify removes "prompt never submitted" stalls | Inference | Omnigent design (P4.6); no failure rates |
| Multi-signal liveness lowers false stalls | Inference | AO and Gas Town designs (P4.4); no false-stall rates |
| Unclaimed spawns run away without a guard | Measured, one incident | Gas City, 1,400 seats in 10 hours (P4.4) |
| A guard fails open when both binaries are missing, or when it exits with a code other than 0 and 2 | Inference | `.claude/settings.json:10`, Claude Code default (F1.7); not tested |
| Evolve-loop has no phase-graph signature on resume | Weak measurement | Code search only (F1.9) |
| Skills change task outcomes | Unmeasured | No project publishes an effect size (P6.4) |

**Not found.** The research did not read these sources:

- the codex guardian semantics (method names only);
- the opencode `packages/cli-rs` tree;
- the field schemas of gemini `stream-json` and cline `--json`;
- the MAF upstream repository (HTTP 404 on 2026-11-27, so the MAF facts come from the PyPI wheel);
- the `gascity-packs` repository, and most of the 5,901-line paperclip `queue.ts`;
- the better-harness matched-pair formula.

The research also found no source that compares the reliability of host protocols. No fleet tool publishes merge-train throughput or false-stall rates. No system publishes a months-long record of a self-modifying pipeline.

**Gaps of this repository.** The research did not probe if agy offers ACP or a JSON stream. It did not trace why routing prefers tmux over `claude-p`. It did not verify if `evolve skills publish` writes `.agents/skills` with a frontmatter allowlist. It did not check phase-result reuse beyond `verdictcache`. A1, A2, A8 and A34 each start with the check that closes their gap.

**Claim left out.** The synthesis said that the guards fail open when the binary is missing. This dossier corrects that claim in F1.7. The synthesis cited a local path for the wave-concurrency report (`admission.go`, `repin.go:20`). This dossier did not verify those two lines and does not cite them. [wave-level-concurrency-2026-11](wave-level-concurrency-2026-11.md) checked them at base `3e48919e4` on 2026-12-02.

## 11. Facts added from the source report

On 2026-12-02 we compared this dossier with its source report, link by link and number by number. The facts below were in the report and not in this dossier. They do not change a decision of section 8. Each subsection extends the section of the same topic.

### 11.1 Coding runtimes (section 2)

- **P11.1** Codex starts `run_turn` at line 228 of `turn.rs`. Each pass drains steered user input, runs hooks and captures one `step_context`, so that "context, advertised tools, and tool calls share one request view". ([turn.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L557-L880))
- **P11.2** The core of gemini-cli has loop detection and a next-speaker check. Its headless driver is a `while (true)` loop that submits the tool responses again. ([nonInteractiveCli.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/cli/src/nonInteractiveCli.ts#L358-L680))
- **P11.3** Cline runs a stateless `AgentRuntime.execute()` under a stateful core. A `submit_and_exit` tool ends the run. ([agent-runtime.ts](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/agents/src/agent-runtime.ts#L955-L1040))
- **P11.4** Opencode keeps its history as ordered event rows in SQLite. A write-ahead execution claim lets a startup sweep resume a session "with durable per-execution attempt accounting". ([restart.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/execution/restart.ts#L64-L79))
- **P11.5** Goose makes the agent "an ordered list of steps", whose "whole behavior is a function of the persisted conversation". ([oi-kit-agent README](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/oi-kit-agent/README.md))
- **P11.6** Codex appends rollout JSONL files and builds a session again from them. ([rollout/src/lib.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/rollout/src/lib.rs#L88-L89))
- **P11.7** Compaction thresholds vary a lot. Gemini compresses at 50% of the window and keeps the newest 30%. Opencode keeps 15% of the window, and at least 16k tokens, free. ([chatCompressionService.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/context/chatCompressionService.ts), [compaction.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/compaction.ts))
- **P11.8** The approval modes of Codex run from `UnlessTrusted` to `Never`. Its macOS Seatbelt base policy starts at `(deny default)`. ([seatbelt_base_policy.sbpl](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/sandboxing/src/seatbelt_base_policy.sbpl))
- **P11.9** Goose applies Autonomous Mode by default. ([goose-permissions.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/guides/managing-tools/goose-permissions.md))
- **P11.10** The Codex app-server speaks JSON-RPC 2.0, with thread, turn and item lifecycles, and approval requests from the server to the client. ([common.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server-protocol/src/protocol/common.rs))
- **P11.11** An approval prompt of the app-server replays when a capable client connects again. With no capable connection, "the command is rejected". ([app-server README](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server/README.md))
- **P11.12** `codex exec --json` emits `thread.started`, `turn.completed`, `turn.failed` and `item.*` records. Gemini `stream-json` emits `init`, then `tool_use`, `tool_result`, `error` and `result`. ([exec_events.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/exec/src/exec_events.rs#L11-L232), [headless.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/headless.md))
- **P11.13** The last push to Aider was in May 2026, six months before the other runtimes. ([GitHub API](https://api.github.com/repos/Aider-AI/aider))
- **P11.14** The TUI of opencode "runs no application logic itself — it's an HTTP/SSE client". In cline, hosts "attach and detach from shared sessions without stopping the authority runtime". ([opencode-dev SKILL.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/.opencode/skills/opencode-dev/SKILL.md))
- **P11.15** The `ExternalSandbox` mode of Codex ("the process is already in an external sandbox") lets an outer orchestrator sandbox once and tell the agent. ([protocol.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/protocol/src/protocol.rs#L1165-L1300))

*Implication (synthesis of the report):* the wide spread of P11.7 supports the evolve-loop choice of short phases with a fresh context.

### 11.2 Agent platforms (section 3)

- **P11.16** In OpenHands V1, `LocalConversation._run` moves one `ConversationState` through a checked status machine. A Stop hook can deny the stop and set the status back to RUNNING. A stuck detector runs on each pass. ([local_conversation.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/conversation/impl/local_conversation.py#L2670))
- **P11.17** Mini-swe-agent completes on a sentinel line plus exit code 0. Each action is a fresh `Popen` in a new session, and a timeout kills the whole process group. ([local.py#L45](https://github.com/SWE-agent/mini-swe-agent/blob/04d809ceab9df28f9adaed044884180159172930/src/minisweagent/environments/local.py#L45), [local.py#L70](https://github.com/SWE-agent/mini-swe-agent/blob/04d809ceab9df28f9adaed044884180159172930/src/minisweagent/environments/local.py#L70))
- **P11.18** LangGraph `tick()` and `after_tick()` plan the actors and run them in parallel. They apply the writes in a deterministic order, sorted by path, and then checkpoint. ([_algo.py#L235](https://github.com/langchain-ai/langgraph/blob/3e3dbd42c5329dd404669ccd923c005c814bee3a/libs/langgraph/langgraph/pregel/_algo.py#L235))
- **P11.19** The MAF runner loops supersteps up to a default of 100. It raises `WorkflowConvergenceException` if messages are still pending at the limit (`_runner.py` lines 44-185). ([wheel 1.26.0](https://pypi.org/project/agent-framework-core/1.26.0/))
- **P11.20** LangGraph and MAF keep pending writes for each task, so "you don't re-run the successful nodes". ([LangGraph checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers))
- **P11.21** Pydantic AI journals "durable units" in Temporal, DBOS, Prefect or Restate. Its persisted operation names are "compatibility data" that must be pinned. ([durable_exec/AGENTS.md](https://github.com/pydantic/pydantic-ai/blob/d1f60c38a3dc5b0f0243447742d65439f5a3cff7/pydantic_ai_slim/pydantic_ai/durable_exec/AGENTS.md))
- **P11.22** LangGraph says that on a replay, "LLM calls, API requests, and interrupts fire again". The OpenHands `rerun_actions` warns that "many tool operations are NOT idempotent". ([LangGraph time travel](https://docs.langchain.com/oss/python/langgraph/use-time-travel))
- **P11.23** OpenHands splits risk assessment (`SecurityAnalyzer`) from enforcement (`ConfirmationPolicy`). The next `run()` approves a parked action implicitly. MAF uses `request_info` with a `@response_handler`, and an `approval_mode` for each tool. ([confirmation_policy.py](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/security/confirmation_policy.py#L9))
- **P11.24** OpenHands V0 had "140+ fields, 15 classes, and 2.8K lines of configuration code" that patched each other. V1 made all configuration immutable. ([arXiv 2511.03690](https://arxiv.org/html/2511.03690v2))
- **P11.25** AutoGen is archived. MAF replaces its broadcast GraphFlow with data-flow edges. ([MAF migration guide](https://learn.microsoft.com/en-us/agent-framework/migration-guide/from-autogen/))
- **P11.26** OpenHands `fork(from_event_id)` keeps "the source … immutable". LangGraph also forks from a checkpoint. ([state.py#L416](https://github.com/OpenHands/software-agent-sdk/blob/7cfef13a0aaf967d192b1db5e01ace609863dcce/openhands-sdk/openhands/sdk/conversation/state.py#L416))

### 11.3 Fleet orchestrators (section 4)

- **P11.27** The Symphony GenServer reconciles running and blocked issues before each dispatch. It ignores stale retry timers through a `retry_token`. ([orchestrator.ex L1034-1073](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L1034-L1073))
- **P11.28** The Gas Town daemon runs one ordered patrol every 3 minutes, with health checks first and `dispatchQueuedWork` last. ([daemon.go](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/daemon.go#L853-L1017))
- **P11.29** Gas City runs a 30-second tick of named phases. It keeps its Go code to "transport, not judgment". ([city_runtime.go](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/city_runtime.go#L1422-L1560), [nine-concepts.md](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/engdocs/architecture/nine-concepts.md))
- **P11.30** The orca coordinator ticks every 2 seconds, with at most 4 workers by default and one spawn for each tick. ([coordinator.ts L27-L137](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/coordinator.ts#L27-L137))
- **P11.31** Orca paces spawns with a token bucket of 3 a second, with a burst of 3. The pressure gate of Gas Town applies to workers only. ([spawn-admission-contract.ts](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/shared/terminal/pty/admission/spawn-admission-contract.ts#L130-L138), [pressure.go](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/pressure.go#L43-L80))
- **P11.32** Gas Town keeps the dispatch-failure counter in a separate "sling-context" bead. Orca names its breaker `DISPATCH_CIRCUIT_BREAK_FAILURES = 3`. ([dispatch-circuit-breaker.ts](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/dispatch-context/dispatch-circuit-breaker.ts#L1))
- **P11.33** Every fleet tool except google/ax isolates by git worktree, or by a clone in the case of Symphony. Ax runs one gVisor actor for each task. ([runner.md](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/docs/runner.md))
- **P11.34** The docs of Gas Town warn against a stuck verdict from one heartbeat store. Gas Town writes heartbeat files. ([heartbeats.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/concepts/heartbeats.md), [heartbeat.go](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/polecat/heartbeat.go#L13-L60))
- **P11.35** The AO `sessionguard` reads a session again before each pane write. It refuses when the session is terminated, blocked or waiting for the user. An unknown state fails closed. ([guard.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/sessionguard/guard.go#L1-L60))
- **P11.36** Paperclip admits each run against a budget inside the transaction. A pause bumps `enforcementVersion`, which cancels the runs that were already admitted. ([budgets.ts](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/budgets.ts#L805-L860))
- **P11.37** After a restart, paperclip holds new starts for up to 150 seconds, until it reaches the runs of the earlier process. It coalesces wakes. ([index.ts L1364-1383](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/index.ts#L1364-L1383))
- **P11.38** AO runs `ReconcileStartupSafety` for work that started and did not finish. ([manager.go L4990](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/session_manager/manager.go#L4990))
- **P11.39** The Refinery of Gas Town derives its queue from MR beads and waits 30 seconds for a batch. It serializes the push through a merge slot that a bead holds. A conflict becomes a new task for a polecat, with up to 5 retries before escalation. ([engineer.go](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L183-L200))
- **P11.40** The `merge_ready` message of orca is defined but ignored. ([coordinator.ts L165-188](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/coordinator.ts#L165-L188))
- **P11.41** Section 10 of the Symphony spec says that an approval "MUST NOT leave a run stalled indefinitely". ([SPEC L950-1177](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L950-L1177))
- **P11.42** Gas Town, claude-squad and the claude-native harness of omnigent still use tmux. Omnigent raises typed failures such as `ClaudeMessageNotAccepted`. ([bridge.py](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harnesses/claude_native/bridge.py#L389-L435))
- **P11.43** Omnigent types each harness on two axes. The integration mode is in-process SDK, CLI subprocess, ACP subprocess, native TUI or native server. The resume is none, warm reattach or cold only. ([harness_capabilities.py](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harness_capabilities.py#L24-L100))
- **P11.44** The LLM-run supervisors of Gas Town are the Mayor and the Deacon. The LLM overseer of SICA can `force_cancel_agent`. ([overseer.py#L165](https://github.com/MaximeRobeyns/self_improving_coding_agent/blob/ed8275dca4d3c5dbf77229964351fe9b424797dc/base_agent/src/oversight/overseer.py#L165))

### 11.4 Loops and self-improvement (section 5)

- **P11.45** snarktank/ralph runs at most 10 iterations. Each one pipes a prompt to `claude --dangerously-skip-permissions --print` and ignores tool failures with `|| true`. ([ralph.sh](https://github.com/snarktank/ralph/blob/6c53cb0b831ebe8739c6a003e22af14902d8b0b5/ralph.sh#L84))
- **P11.46** The official `ralph-loop` plugin of Anthropic blocks the Stop hook and feeds the same prompt back into the same session. Its own message warns the model "do not lie to exit!". ([stop-hook.sh](https://github.com/anthropics/claude-plugins-official/blob/0fbfda5a91f4adc311daca25acc99132f40f0b6e/plugins/ralph-loop/hooks/stop-hook.sh))
- **P11.47** The review loop of ralphex stops when HEAD does not change. A `review_patience` stalemate detector exists but is off by default. ([external_review.go#L129](https://github.com/umputun/ralphex/blob/0242e63bcb9d1d81d215dcef4c506f24d6747619/pkg/processor/phase/external_review.go#L129))
- **P11.48** Autoresearch keeps a commit only if `val_bpb` improved. It protects its evaluator (`prepare.py`) by instruction only. Its keep rule says: "A 0.001 val_bpb improvement from deleting code? Definitely keep." ([program.md#L37](https://github.com/karpathy/autoresearch/blob/228791fb499afffb54b46200aca536f79142f117/program.md#L37))
- **P11.49** OMC lets a criterion that measurement refutes change once, only with its original text, the reason and bounded evidence. Otherwise "the PRD fails closed". ([ralph/SKILL.md](https://github.com/Yeachan-Heo/oh-my-claudecode/blob/b8fe8682ae5b3696d96ef43225c06b7461327a26/skills/ralph/SKILL.md))
- **P11.50** The 40% threshold of DGM is "a heuristic chosen based on the noise observed". An agent above 40% that ranks in the top two gets 200 tasks. ([arXiv 2505.22954](https://arxiv.org/html/2505.22954))
- **P11.51** DGM picks parents with the weight `sigmoid(10·(acc−0.5)) × 1/(1+children)`. ([DGM_outer.py#L91](https://github.com/jennyzzt/dgm/blob/a565fd2d1dca504ef5104a7cc0f3bdc4ab9b4fd2/DGM_outer.py#L91))
- **P11.52** DGM turns systemic symptoms (empty patches, stochasticity, context overflow) into targeted problem statements. ([DGM_outer.py#L111](https://github.com/jennyzzt/dgm/blob/a565fd2d1dca504ef5104a7cc0f3bdc4ab9b4fd2/DGM_outer.py#L111))
- **P11.53** SICA runs the code of the best agent as the improver of a copy of the base. ([runner.py](https://github.com/MaximeRobeyns/self_improving_coding_agent/blob/ed8275dca4d3c5dbf77229964351fe9b424797dc/runner.py#L832))
- **P11.54** OpenEvolve can revert edits outside EVOLVE-BLOCK regions, but `enforce_evolve_blocks` defaults to False. ([config.py#L489](https://github.com/algorithmicsuperintelligence/openevolve/blob/ada158763be59be29d3e46dbbb583bceed6b9cea/openevolve/config.py#L489))
- **P11.55** A jcode code comment records why its retry caps exist: "one empty response observed once in 43 turns silently ended a 20-hour benchmark run with the task half-done". ([turn_loop_policy.rs](https://github.com/1jehuang/jcode/blob/8cae3c5625ead162f7c5802606985bba4adf9500/crates/jcode-app-core/src/agent/turn_loop_policy.rs))
- **P11.56** The containers of DGM still receive the API keys of the host as environment variables. ([self_improve_step.py#L339](https://github.com/jennyzzt/dgm/blob/a565fd2d1dca504ef5104a7cc0f3bdc4ab9b4fd2/self_improve_step.py#L339))
- **P11.57** ShinkaEvolve now accepts headless mutation models backed by a CLI, such as `headless/codex@gpt-5.5`. ([README](https://github.com/SakanaAI/ShinkaEvolve/blob/91b6e8c7ee4a773c84710a197abf873056396e45/README.md))
- **P11.58** DGM moved full Polyglot from 14.2% to 30.7% over 80 iterations. ([arXiv 2505.22954](https://arxiv.org/html/2505.22954))
- **P11.59** Autoresearch kept about 20 of about 700 changes. It cut "Time to GPT-2" from 2.02 h to 1.80 h. ([x.com/karpathy](https://x.com/karpathy/status/2031135152349524125))

### 11.5 The knowledge layer (section 6)

- **P11.60** Agent Skills requires a `name` of at most 64 lowercase characters, equal to the folder name. It requires a `description` of 1 to 1,024 characters. It loads the metadata (about 100 tokens) at startup, the body on activation and resources on demand. ([specification.mdx](https://github.com/agentskills/agentskills/blob/83021e2be457a9b6679148719c1f6074f0ad975e/docs/specification.mdx))
- **P11.61** AGENTS.md has no required fields. Its one rule: the nearest file wins, and the prompt of the user overrides everything. ([FAQSection.tsx](https://github.com/agentsmd/agents.md/blob/d001185d792eb6402a58e4cbef1c228b309ec25d/components/FAQSection.tsx))
- **P11.62** Claude Code caps each skill description at 1,536 characters and the whole listing at 1% of the context window. Its claude.ai upload and Skills API fail on frontmatter keys outside the six spec fields. ([skills docs](https://code.claude.com/docs/en/skills))
- **P11.63** Codex reads skills from `.agents/skills`. In the workspace tier of Gemini CLI, the `.agents/skills` alias wins over `.gemini/skills`. ([Codex skills](https://developers.openai.com/codex/skills), [Gemini skills.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/skills.md))
- **P11.64** Claude Code has about 20 events that a hook can block. Codex hooks do not cover hosted tools. Gemini fingerprints project hooks, and adds `BeforeToolSelection` to filter tools before the model sees them. ([hooks reference](https://code.claude.com/docs/en/hooks), [Codex hooks](https://developers.openai.com/codex/hooks), [hooks/reference.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/hooks/reference.md))
- **P11.65** The vendor-neutral Agent Plugins 1.0.0 schema makes only `skills/` and `mcp.json` portable. Hooks stay vendor extensions on every host. ([plugin.schema.json](https://agent-plugins.org/schemas/1.0.0/plugin.schema.json))
- **P11.66** Superpowers injects one meta-skill at SessionStart, with the words "even a 1% chance… you ABSOLUTELY MUST invoke the skill". It treats a successful auto-trigger as the acceptance test for a new harness. ([using-superpowers/SKILL.md](https://github.com/obra/superpowers/blob/22f0b463e7a5e579904dd6211a520321035526f7/skills/using-superpowers/SKILL.md), [AGENTS.md](https://github.com/obra/superpowers/blob/22f0b463e7a5e579904dd6211a520321035526f7/AGENTS.md))
- **P11.67** ECC ships 328 skills and about 28 hook registrations. Its blocking gates, GateGuard "fact-forcing" and config protection, make enforcement code, not prose. ([gateguard-fact-force.js](https://github.com/affaan-m/ECC/blob/4adeee6732a12d1540f49a4d50a38ce8c97f9a53/scripts/hooks/gateguard-fact-force.js))

*Implication (synthesis):* P11.35, P11.37 and P11.38 support A6, A10 and A22. P11.52 and P11.48 are the evidence of A30 and A31. P11.62 and P11.65 support the frontmatter allowlist of A34.
