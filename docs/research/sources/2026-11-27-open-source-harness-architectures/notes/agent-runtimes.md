# Internal architecture of open-source terminal coding-agent runtimes (as of 2026-11-27)

Method note: every fact below comes from a source file or doc read directly from the repository at the pinned commit (raw.githubusercontent.com, GitHub API trees), unless it is marked "[training knowledge, not verified]" or "[inferred from file name]". No search-engine summaries were used. Commits read (default-branch HEAD, fetched 2026-11-27 through `gh api repos/OWNER/REPO/commits/BRANCH`):

| Repo | Default branch | Commit read | Commit date |
|---|---|---|---|
| openai/codex | main | `bee5dc55ac118d9136171fed55ffd89af26f8d21` | 2026-11-27 |
| anomalyco/opencode | dev | `449c128a5b225efcf986201d57519697d8bb7fe1` | 2026-11-26 |
| google-gemini/gemini-cli | main | `60f8082b14ffa7f10b608270232f3f57b5abbec8` | 2026-11-25 |
| cline/cline | main | `cbc7d1419a74464c622117a740fdfe87a5e0a7b2` | 2026-11-26 |
| aaif-goose/goose | main | `c546eaa1cd02696e4cd628e203df51429e158175` | 2026-11-26 |
| Aider-AI/aider | main | `5dc9490bb35f9729ef2c95d00a19ccd30c26339c` | 2026-05-22 |

Permalink bases used below:
- CX = https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/
- OC = https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/
- GC = https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/
- CL = https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/
- GS = https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/
- AD = https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/

(Links below are written out in full.)

## Q1. What is each project's core loop and where is it in the source? (components, loop, state, context, providers, extensions, recovery)

### Takeaway
All six run the same basic cycle (sample the model, run the tool calls, feed results back, stop when the model answers without tools). They differ in where that loop lives. Codex has a Rust `run_turn` loop. Gemini-cli's loop is split: core streams one turn and the CLI or headless driver re-submits tool results. Cline has a stateless `AgentRuntime.execute()` loop under a stateful core. Opencode has no in-memory tool loop: each step is one `llm.stream` call over history reloaded from an event-sourced SQLite store. Goose has a re-entrant state machine of ordered "operations" over persisted state. Aider has a Python `Coder.run_one` loop whose "tools" are edit blocks plus lint and test reflection.

### Cited Findings

#### openai/codex (codex-rs)
**Components (all under `codex-rs/`, one Cargo workspace of about 130 crates):**
- `core` holds the session, turn loop, tools, compaction, exec policy, guardian and MCP calls. Key files: `core/src/session/turn.rs` (163 KB), `core/src/session/mod.rs`, `core/src/client.rs` (Responses API client), `core/src/thread_manager.rs`, `core/src/codex_thread.rs`, `core/src/tools/{registry,parallel,spec_plan}.rs`, `core/src/exec_policy.rs`, `core/src/compact*.rs`, `core/src/hook_runtime.rs`, `core/src/agent/control/spawn.rs` (multi-agent) — [tree at SHA](https://github.com/openai/codex/tree/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs)
- Other crates: `protocol` (shared types such as `AskForApproval` and `SandboxPolicy`), `exec` (headless CLI), `app-server` + `app-server-protocol` + `app-server-transport` + `app-server-client` + `app-server-daemon` (JSON-RPC host protocol), `sandboxing` (Seatbelt, bwrap, Windows), `linux-sandbox` (helper binary), `execpolicy` + `execpolicy-rules`, `hooks`, `codex-mcp` + `rmcp-client` (MCP client), `rollout` + `state` + `thread-store` (persistence), `model-provider` + `model-provider-info` + `ollama` + `lmstudio` + `codex-api` (providers), `network-proxy`, `skills`, `plugin*`, `tui`, `cli` — [crate list in tree](https://github.com/openai/codex/tree/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs)
- `codex` CLI subcommands include `exec`, `review`, `mcp` ("Manage external MCP servers"), `app-server` ("[experimental] Run the app server"), an app-server daemon command, `sandbox` ("Run commands within a Codex-provided sandbox"), `execpolicy`, `apply` (git-apply the latest diff), `resume`, `fork` and `cloud` — [cli/src/main.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/cli/src/main.rs)

**Agent loop:** `run_turn` is at line 228 of [core/src/session/turn.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L214-L235). Its doc comment says each sampling request returns either function calls, which are executed and sent back in the next request, or an assistant message only, which completes the turn. Steps in the loop (line 557 onward):
1. Drain pending user input ("steer") from `sess.input_queue` if the work budget allows.
2. Run hooks and record input (`run_hooks_and_record_input_entries`, PersistContext::SteeredUserInput).
3. Capture one `step_context` so that "context, advertised tools, and tool calls share one request view".
4. Sample with `run_sampling_request`. On success, read `needs_follow_up`.
5. Drain async hook results "only after sampling and its tools have finished".
6. Compute the token status and call `async_compaction::maybe_start` (MidTurn or PostTurn). Run `run_auto_compact` when the limit is reached.
7. If no follow-up is needed, run the Stop hooks (`completion_hooks.run_stop`). A Stop hook can block and keep the turn going.

Source for all steps: [turn.rs L557-L880](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L557-L880)

**Compaction:** pre-sampling (`run_pre_sampling_compact`), mid-turn and post-turn, and a "previous model inline compact" when the model changes (`maybe_run_previous_model_inline_compact`). `run_auto_compact` dispatches to one of three strategies: `compact_token_budget::run_inline_auto_compact_task`, `compact_remote_v2::run_inline_remote_auto_compact_task`, or local `compact::run_inline_auto_compact_task` — [turn.rs L1752-L1990](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L1752-L1990). Local compaction uses `SUMMARIZATION_PROMPT` and prefixes the summary with `SUMMARY_PREFIX` from the `codex_prompts` crate — [core/src/compact.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/compact.rs). Remote v2 likely means server-side compaction through the Responses API [inferred from file name `compact_remote_v2.rs`].

**State and persistence:** each thread is written to a rollout file named `rollout-{timestamp}-{thread_id}.jsonl` — [rollout/src/rollout_file_name.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/rollout/src/rollout_file_name.rs). Files go under the `sessions` subdirectory, with `archived_sessions` for archives — [rollout/src/lib.rs L88-89](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/rollout/src/lib.rs#L88-L89). The rollout crate also has `state_db.rs`, `session_index.rs`, `writer_lock.rs`, `compression.rs` and `reverse_jsonl_scanner.rs` (a SQLite index, single-writer lock and compression [inferred from file names]). `core/src/session/rollout_reconstruction_tests.rs` shows that sessions are rebuilt from the rollout on resume [inferred]. The default root is `~/.codex` [training knowledge, not verified].

**Providers:** `client.rs` targets the OpenAI Responses API. Retry policy lives in `core/src/responses_retry.rs`: "Shared retry and transport fallback decisions for Responses requests … Server advice controls timing without extending configured retry limits". The retry limit is `provider.info().stream_max_retries()`. After the limit, or when HTTP fallback is required, the transport switches. Connection retries use their own delay and backoff — [responses_retry.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/responses_retry.rs); [turn.rs L2132-L2299](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/core/src/session/turn.rs#L2101-L2299). There are separate `ollama`, `lmstudio` and `model-provider` crates. The app-server README documents Amazon Bedrock and GCP provider accounts — [app-server/README.md](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server/README.md).

**Extensions:**
- Hooks. The event names `PreToolUse`, `PostToolUse`, `PermissionRequest`, `PreCompact`, `PostCompact`, `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `Stop` and `SubagentStop` appear in [hooks/src/schema.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/hooks/src/schema.rs).
- MCP client (`codex-mcp`, `rmcp-client`).
- Skills and plugins (`skills`, `plugin`, `core-plugins`, plus app-server `plugin/*` and `skills/*` methods).
- Multi-agent "collab" tools `SpawnAgent`, `SendInput`, `Wait` and `CloseAgent` — [exec/src/exec_events.rs L223-227](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/exec/src/exec_events.rs#L223-L227).

#### anomalyco/opencode
**Components (TypeScript on Bun, built on Effect):** `packages/schema` → `packages/core` + `packages/protocol` → `packages/server`. AGENTS.md states the rule: "Client runtime code may depend on Schema and Protocol but never Core or Server; `sdk` composes Client, Core, and Server". The other packages are `packages/cli` (CLI/TUI entry, `src/index.ts`), `packages/tui`, `packages/app`, `packages/desktop`, `packages/ai` (provider protocols), `packages/plugin`, `packages/client` (generated from OpenAPI) and `packages/cli-rs` (2,161 files; purpose not examined) — [AGENTS.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md); [tree](https://github.com/anomalyco/opencode/tree/449c128a5b225efcf986201d57519697d8bb7fe1/packages). Note: the old `packages/opencode` layout is gone at this SHA.
- Client/server split. The server process runs the Effect HTTP API and "owns all domain state: sessions, database, plugins, permissions". The TUI "runs no application logic itself — it's an HTTP/SSE client". Clients discover a shared daemon through `~/.local/state/opencode/service.json` (`{id, version, url, pid, password}`, HTTP Basic auth) and health-check `GET /api/info`. `--standalone` spawns a private `serve --stdio --port 0` child — [.opencode/skills/opencode-dev/SKILL.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/.opencode/skills/opencode-dev/SKILL.md)

**Agent loop (event-sourced):**
1. `Session.prompt(...)` publishes `session.inbox.enqueued`. Its projection inserts a durable `session_inbox` row, and then `SessionExecution.wake(sessionID)` is scheduled.
2. Delivery publishes `session.inbox.delivered`.
3. "Each step is one explicit `llm.stream` call that continues from reloaded history. Do not add an in-memory tool loop."
4. `SessionRunCoordinator` coalesces wakeups, and different sessions run concurrently.
5. Steers are delivered "at safe step boundaries", and steered compaction has priority.

Sources: [AGENTS.md "Session Core"](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md). The step lives in `SessionStep.attempt` in [packages/core/src/session/runner/step.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/runner/step.ts#L79). It streams the provider, starts a tool fiber for each `tool-call` event that the provider did not execute, and returns an `Outcome`: `Completed{needsContinuation}`, `Retry{error, decision}`, `RecoverFull`, `Compacted` or `OutputLimit` ([step.ts L30-41](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/runner/step.ts#L30-L41)). After the maximum agent steps, tools are disabled (`toolChoice none`): "Tools are disabled after the maximum agent steps" ([step.ts L121-124](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/runner/step.ts#L121-L124)).

**State:** SQLite at `~/.local/share/opencode/opencode.db`, with ordered `event` rows as the durable history and projections such as `session` and `session_inbox`. Logs are `key=value` lines in `~/.local/share/opencode/log/opencode.log`, tagged `role=server|cli` and `run=<id>` — [opencode-dev SKILL.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/.opencode/skills/opencode-dev/SKILL.md). The rule is "Keep durable events minimal: record irreducible new facts" — [AGENTS.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md).

**Failure recovery:** a write-ahead execution claim marks a busy period. A startup sweep resumes claimed sessions "with durable per-execution attempt accounting". Recovery is "at-least-once: local coordination prevents concurrent drains, not repeated external side effects after a crash". "Running subagent Jobs own recovery of the children they represent" — [packages/core/src/session/execution/restart.ts L64-79](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/execution/restart.ts#L64-L79); [AGENTS.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md). Retries go through `SessionRunnerRetry` (`runner/retry.ts`), which is imported by step.ts.

**Context management:** [packages/core/src/session/compaction.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/session/compaction.ts) (64 KB):
- Reserve: "Unset keeps 15%, and at least 16k, free".
- Background summaries start a fixed token lead before the ceiling, because "Writing one takes 30–60 s".
- A background summary starts only while enough of the prompt-cache lifetime remains.
- The verbatim tail is capped at 40% of the budget.
- On a provider "too long" rejection (`reason: "overflow"`), the next attempt aims at a share of the rejected size.
- Summary transcripts are shortened in levels: whole; tool outputs cut; tool outputs omitted; user text only.

**Providers:** opencode has its own `packages/ai` with protocol adapters `anthropic-messages`, `open-responses`, `openai-chat`, `openai-responses`, `bedrock-converse`, `gemini`, `google-interactions`, `mistral-chat`, `cohere-chat`, `venice-chat` and others, plus `route/executor.ts` — [packages/ai/src](https://github.com/anomalyco/opencode/tree/449c128a5b225efcf986201d57519697d8bb7fe1/packages/ai/src). There is also a `models-dev` module in core.

**Extensions:**
- Plugins load asynchronously. Handlers never wait for them, and hooks run through `hooks.trigger(...)` — [AGENTS.md "Plugin Loading"](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md).
- MCP client with OAuth and a connection pool (`packages/core/src/mcp/{client,oauth,pool,connection}.ts`).
- A subagent tool takes `description` and `prompt`, plus an optional id to "Send a follow-up to an existing subagent, running or finished" — [packages/core/src/tool/plugin/subagent.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/tool/plugin/subagent.ts).
- ACP support lives in `packages/cli/src/acp/{service,sessions,turn,translate}.ts`.

#### google-gemini/gemini-cli
**Components:** `packages/core` "is the backend portion … handling communication with the Gemini API, managing tools, and processing requests sent from `packages/cli`" — [docs/core/index.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/core/index.md).
- Core files: `core/client.ts` (GeminiClient), `core/geminiChat.ts`, `core/turn.ts`, `core/contentGenerator.ts`, `scheduler/{scheduler,tool-executor,state-manager,confirmation}.ts`, `policy/{policy-engine,toml-loader,config}.ts`, `hooks/*`, `context/{chatCompressionService,contextManager,contextCompressionService}.ts`, `services/{chatRecordingService,loopDetectionService,shellExecutionService,gitService,sandboxManager}.ts` and `agents/*` (local and remote subagents) — [tree](https://github.com/google-gemini/gemini-cli/tree/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src).
- Other packages: `packages/a2a-server`, `packages/sdk` and `packages/vscode-ide-companion`.

**Agent loop:** `GeminiClient.sendMessageStream(...)` ([client.ts L954](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/core/client.ts#L954)) is bounded by `MAX_TURNS = 100` (L86). `processTurn` (L655) does the following:
- Calls `tryCompressChat` and yields `ChatCompressed`. It yields `ContextWindowWillOverflow` when compression cannot help.
- Runs `loopDetector.turnStarted` and `addAndCheck` on each event, which yields `LoopDetected`.
- When the model stops, `checkNextSpeaker` asks whether the model should continue.

Event types are `content`, `tool_call_request`, `tool_call_response`, `tool_call_confirmation`, `user_cancelled`, `error`, `chat_compressed`, `thought`, `max_session_turns`, `finished`, `loop_detected`, `citation`, `retry`, `context_window_will_overflow`, `invalid_stream`, `model_info`, `agent_execution_stopped` and `agent_execution_blocked` — [turn.ts L55-74](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/core/turn.ts#L55-L74). The tool round trip is driven outside core. In headless mode, [packages/cli/src/nonInteractiveCli.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/cli/src/nonInteractiveCli.ts#L358-L680) runs `while (true)`:
1. Call `sendMessageStream`.
2. Collect the tool requests and pass them to `scheduler.schedule(...)` (L559).
3. Gather `toolResponseParts`.
4. Set `currentMessages = [{role:'user', parts: toolResponseParts}]` and loop.

The `Scheduler` moves calls through Validating → Scheduled → Executing → Success, Error or Cancelled, with a policy check (`checkPolicy`) and confirmation — [scheduler/scheduler.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/scheduler/scheduler.ts).

**Context:** [context/chatCompressionService.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/context/chatCompressionService.ts):
- `DEFAULT_COMPRESSION_TOKEN_THRESHOLD = 0.5` of the window.
- `COMPRESSION_PRESERVE_THRESHOLD = 0.3`: keep the latest 30%.
- `RECENT_TURNS_PROTECTED = 3`.
- Older function responses collapse to 2 KB each once history passes 256 KB, and retrieval tools are exempt up to 64 KB.
- A "Reverse Token Budget" truncation applies to function responses.
- The summary is written with `getCompressionPrompt`.

A `PreCompress` hook exists ([docs/hooks/reference.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/hooks/reference.md)). A token-caching doc also exists (`docs/cli/token-caching.md`, not read).

**State:**
- Sessions are stored under `~/.gemini/tmp/<project_hash>/chats/` and resumed with `gemini --resume [index|uuid]` or `/resume` — [docs/cli/session-management.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/session-management.md).
- `ChatRecordingService` writes `session-*.jsonl` (legacy `.json` is converted to `.jsonl`), and subagent chats nest under the parent session id — [services/chatRecordingService.ts L748-805](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/services/chatRecordingService.ts#L748-L805).
- Checkpointing makes a shadow-git commit in `~/.gemini/history/<project_hash>` before each approved file-modifying tool. It saves the conversation and the pending tool call to `~/.gemini/tmp/<project_hash>/checkpoints`. `/restore` reverts the files and re-proposes the tool call. The feature is disabled by default (`general.checkpointing.enabled`) — [docs/cli/checkpointing.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/checkpointing.md).

**Retries:** `DEFAULT_MAX_ATTEMPTS = 10`, `initialDelayMs 5000`, `maxDelayMs 30000`. Retries cover 429 and 5xx (plus retryable SSL codes), with an `onPersistent429` callback — [utils/retry.ts](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/packages/core/src/utils/retry.ts). The callback is presumably used for model fallback [inferred].

**Providers:** `contentGenerator.ts` and `loggingContentGenerator.ts` abstract the model, and a `modelConfigService.ts` exists. Docs cover model routing and local Gemma routing (`docs/cli/model-routing.md`, `docs/core/gemma-setup.md`; not read in depth).

**Extensions:**
- Hooks: `BeforeTool`, `AfterTool`, `BeforeAgent`, `AfterAgent`, `BeforeModel`, `BeforeToolSelection`, `AfterModel`, `SessionStart`, `SessionEnd`, `Notification` and `PreCompress` ([hooks reference](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/hooks/reference.md)).
- Extensions (`docs/extensions/*`), MCP, and skills.
- Subagents "are exposed to the main agent as a tool of the same name", each with its own system prompt, restricted tools and "independent context window" — [docs/core/subagents.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/core/subagents.md).
- Remote subagents (`agents/remote-subagent-protocol.ts`, `docs/core/remote-agents.md`, A2A server package).

#### cline/cline
**Components:** a layered SDK: `@cline/shared` → `@cline/llms` → `@cline/agents` → `@cline/core` → host apps (`apps/vscode`, `apps/cli`, `apps/cline-hub`). `agents` "Owns the stateless runtime loop", and `core` "Owns stateful orchestration": session lifecycle, storage, plugins, compaction policy and the hub server — [sdk/ARCHITECTURE.md](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md). A hub-backed runtime runs one detached hub daemon per machine. Clients connect over WebSocket, and "Hosts attach and detach from shared sessions without stopping the authority runtime" — [ARCHITECTURE.md "Hub-Backed Runtime"](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md).

**Agent loop:** `AgentRuntime.execute()` in [sdk/packages/agents/src/agent-runtime.ts L801](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/agents/src/agent-runtime.ts#L801) runs `while (maxIterations === undefined || iteration < maxIterations)`:
1. Run the model turn and read the `finishReason` (aborted, error, content-filter, max-tokens or unknown, each handled separately).
2. Record the assistant message.
3. If there are no tool calls, inject a "completion reminder", or else finish the run (`run-finished`).
4. Otherwise run `executeToolCalls` and push the tool messages.
5. A completing tool (`submit_and_exit`, the SDK analog of `attempt_completion`) ends the run.
6. The loop throws when `maxIterations` is exceeded.

Source: [agent-runtime.ts L955-L1040](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/agents/src/agent-runtime.ts#L955-L1040). The hooks are `beforeRun`, `beforeModel`, `afterModel`, `beforeTool`, `afterTool` and `afterRun` (L329-332, L560). Plan/act mode is a host-level toggle (`apps/vscode/src/core/controller/state/togglePlanActModeProto.ts`). The CLI uses `-p/--plan` — [docs/cli/cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx).

**Compaction:** owned by `core` through a prepare-turn pipeline and a strategy registry. "Canonical session history lives in the session messages artifact at full fidelity; compaction state lives separately in `${sessionId}.compaction.json`". On resume, the saved state is reused "only after validating a hash of the canonical prefix". Automatic compaction needs a known context window — [ARCHITECTURE.md §9](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md). The CLI flag is `--compaction agentic|basic|off` (default `agentic`) — [cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx).

**State:** the default data dir is `~/.cline/data`. SQLite holds `cron.db` (`.cline/data/db/cron.db`) and `tasks.db` (agenda queue) — [ARCHITECTURE.md L905-L1054](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md). Checkpoints use a shadow Git repo with a commit after each tool use. Restore offers three options: Files, Task Only, or Files & Task. Checkpoints are on by default — [docs/core-workflows/checkpoints.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/core-workflows/checkpoints.mdx). Each session keeps a persistent `GIT_INDEX_FILE` so untracked files are not re-hashed every turn — [sdk/packages/core/src/hooks/checkpoint-hooks.ts](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/core/src/hooks/checkpoint-hooks.ts).

**Providers:** `@cline/llms` holds provider config, model catalogs and a gateway registry over "AI SDK-backed provider execution code" — [ARCHITECTURE.md](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md).

**Extensions and recovery:**
- Extensions register runtime contributions, and hooks intercept lifecycle stages (§8).
- Plugins (`docs/sdk/plugins.mdx`), MCP via the hub `mcp.*` commands, multi-agent teams (`docs/sdk/guides/multi-agent-teams.mdx`), and cron scheduling (`CronService`).
- `--retries <count>` sets the "Maximum consecutive mistakes (retries) before exiting (default: 3)" — [cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx).

#### aaif-goose/goose
**Components:**
- Crates: `goose` (agent, sessions, recipes, scheduler, security, context management), `goose-cli`, `goose-mcp`, `goose-acp-types`/`-macros`, and the published `oi-kit-*` crates (`oi-kit-agent`, `oi-kit-providers`, `oi-kit-provider-types`, `oi-kit-context-management`, `oi-kit-bindings`, `oi-kit-local-inference`, `oi-kit-download-manager`).
- `ui/desktop` is Electron. `ui/text` is a "deprecated ACP TUI" — [AGENTS.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/AGENTS.md); [tree](https://github.com/aaif-goose/goose/tree/c546eaa1cd02696e4cd628e203df51429e158175/crates).
- There is no `goose-server` crate at this SHA.

**Agent loop (re-entrant state machine):** oi-kit-agent describes "an agent here is an ordered list of steps. Each step gets a chance to look at the conversation and either decline or produce effects. The machine walks the list, applies the first step that applies, and starts over from the top — so the whole agent's behavior is a function of the persisted conversation". The `Inference` step runs "whenever the conversation ends on a user or tool message". The machine "reloads the session between passes; it never caches it". Statuses are `Continuing`, `Yielded` and `Cancelled` — [crates/oi-kit-agent/README.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/oi-kit-agent/README.md).

Goose's driver is `run()` in [crates/goose/src/agents/state_machine/session.rs L257](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src/agents/state_machine/session.rs#L257). It loops: `runtime.load(session_id)` → `machine.step` → fire pre-tool hooks (denials are appended as messages) → `machine.apply` → break unless `Continuing` → `machine.finalize`.

The operation order is set in [crates/goose/src/agents/state_machine_builder.rs](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src/agents/state_machine_builder.rs#L141-L210): BangCommand → ContextRelevance (optional) → Compaction → FinalOutput → ToolApproval → Recipe → PlatformExtension → SubdirectoryHint → McpPrompt → ExpiredTools → Extension (MCP tools) → ToolDeferral → UnhandledToolCalls → Subagent (default max concurrency 5). The file also imports MaxTurns, Steer, ExitOnError, EmptyResponse, Retry, StopHook and ThinkingRecovery operations.

**State:** SQLite `sessions.db` at schema version 18 — [crates/goose/src/session/session_manager.rs L38-40](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src/session/session_manager.rs#L38-L40). Session import formats exist for `claude_code`, `codex` and `pi` (`session/import_formats/`).

**Context:** `DEFAULT_COMPACTION_THRESHOLD` comes from `oi-kit-context-management`. Compaction "starts … with headroom below OpenAI's long-context price tier (above 272k input tokens)" — [crates/goose/src/context_mgmt/mod.rs](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src/context_mgmt/mod.rs). The architecture doc says goose "summarizes with faster and smaller LLMs" and deletes old or irrelevant content — [goose-architecture.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/goose-architecture/goose-architecture.md). There is also a tool-pair compaction operation (`ops_tool_pair_compaction.rs`).

**Recovery:** agent errors (unknown tool, bad parameters, tool failure) become a `ToolResult` error "passed back to the LLM", and transport errors go to the caller (`anyhow`) — [error-handling.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/goose-architecture/error-handling.md). `ops_retry.rs` "Decides whether a completed response should finish, continue, or retry the turn". Attempts are counted on the kickoff message because "a retry replaces the conversation with everything up to and including it" — [ops_retry.rs](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src/agents/state_machine/ops_retry.rs).

**Providers:** `oi-kit-providers`. Goose can also use external ACP agents ("like Claude Code or Codex") as providers, passing its extensions through as MCP servers — [goose-architecture.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/goose-architecture/goose-architecture.md).

**Extensions:** "extensions" are MCP servers. Recipes are YAML agent configurations with `--params` and `--sub-recipe`. The scheduler lives in `crates/goose/src/scheduler/full.rs` with a `schedule_tool.rs`. Subagents are handled by `subagent_handler.rs`, `subagent_execution_tool/` and `prompts/subagent_system.md` — [cli.rs](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose-cli/src/cli.rs); [tree](https://github.com/aaif-goose/goose/tree/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src).

#### Aider-AI/aider
**Components:** each edit format has its own `Coder` subclass in `aider/coders/` (`editblock`, `editblock_fenced`, `wholefile`, `udiff`, `udiff_simple`, `patch`, `architect`, `ask`, `context`, `help`, and the `editor_*` variants), with matching `*_prompts.py` files. The repo map is in `aider/repomap.py` and chat summarization in `aider/history.py` — [tree](https://github.com/Aider-AI/aider/tree/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders).

**Agent loop:** `Coder.run()` → `run_one()` ([base_coder.py L924-944](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/base_coder.py#L924-L944)) loops `while message`:
1. `send_message(message)`.
2. If `reflected_message` is set, resend it, up to `max_reflections = 3`.

After a reply, `apply_updates()` parses the edit blocks and applies them. Then:
- `auto_commit(edited)` makes a git commit.
- With `auto_lint`, lint errors become the reflected message ("Attempt to fix lint errors?").
- Suggested shell commands run.
- With `auto_test`, test failures become the reflected message.

Source: [base_coder.py L1580-1625](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/base_coder.py#L1580-L1625). Architect mode: `ArchitectCoder.reply_completed` asks "Edit the files?" (unless auto-accept is on), then creates an editor `Coder` with `main_model.editor_model` and `editor_edit_format`, `map_tokens=0`, and `cache_prompts=False`, and runs it on the architect's text — [architect_coder.py](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/architect_coder.py).

**Context:**
- Repo map: tree-sitter tags (via `grep_ast`) feed a `networkx.MultiDiGraph`. Files are ranked with `nx.pagerank`, personalized toward chat files, mentioned files and mentioned identifiers. The map is fitted to `max_map_tokens`, which grows by `map_mul_no_files=8` when no files are in the chat. Tags are cached in `.aider.tags.cache.v{N}` — [repomap.py](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/repomap.py).
- History: `ChatSummary` (`max_tokens=1024` by default) recursively summarizes older halves with a model — [history.py](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/history.py).
- Prompt caching covers the system prompt, read-only files, the repo map and the editable files — [docs/usage/caching.md](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/website/docs/usage/caching.md).

**Recovery:** in `send_message`, `retry_delay` starts at 0.125 s and doubles until it exceeds `RETRY_TIMEOUT`. `ContextWindowExceededError` sets `exhausted` and calls `show_exhausted_error` — [base_coder.py L1449-1546](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/base_coder.py#L1419-L1546). Git auto-commits are the undo mechanism.

**Providers:** `aider.models.Model`. The LiteLLM backend is [training knowledge, not verified in this pass].

**Extensions:** no MCP. A search of the tree at this SHA found 0 file paths that contain "mcp" ([tree](https://github.com/Aider-AI/aider/tree/5dc9490bb35f9729ef2c95d00a19ccd30c26339c)).

**Activity:** the last push to the default branch was 2026-05-22 (GitHub API `pushed_at`), six months before the other five, which were all pushed within the last two days — [api.github.com/repos/Aider-AI/aider](https://api.github.com/repos/Aider-AI/aider).

### Inferences
- Three of the six persist state before acting and reload it on each pass: opencode (event-sourced SQLite, "no in-memory tool loop"), goose (state machine that reloads each pass) and cline (canonical transcript plus a separate compaction artifact). This makes crash-resume a property of the store, not of the process. Codex gets a similar effect with append-only rollout JSONL plus reconstruction.
- Cline and goose split the stateless loop from stateful orchestration. Cline does it as `@cline/agents` vs `@cline/core`. Goose does it as `oi-kit-agent` vs `goose`, and both ship the loop as a library.
- Gemini-cli is the only one whose headless tool round trip lives in the CLI package, not in core. Its `nonInteractiveCli.ts` is a compact reference for a minimal driver.

### Gaps
- Codex: I did not read `core/src/session/mod.rs`, `tools/registry.rs` or the guardian module in depth. The guardian/auto-review semantics come only from app-server method names and README notes. The `~/.codex` root path was not confirmed in source.
- Opencode: I did not examine `packages/cli-rs` (2,161 files). It could be a Rust rewrite of the CLI, which would matter to a host. The headless CLI flag name (`--format json`) is inferred from the `format: "default" | "json"` option in `noninteractive.ts`.
- Aider: the LiteLLM dependency and the exact `RETRY_TIMEOUT` value were not checked.
- Goose: I did not confirm which transport the desktop app uses at this SHA, given that the goose-server crate is absent.

## Q2. Which projects expose a machine-readable protocol for a host, and what events does it carry?

### Takeaway
Codex has the richest host protocol: app-server JSON-RPC with thread, turn and item lifecycles, server-to-client approval requests and replay on reconnect, plus a simpler `exec --json` JSONL stream. Opencode is natively client/server, with an OpenAPI HTTP API, SSE `/api/event`, and a JSONL `run` mode. Gemini-cli, goose and cline each offer a `stream-json` or `--json` headless mode plus ACP (JSON-RPC over stdio). Aider has no event protocol, only `--message`, `--yes` and a Python API.

### Cited Findings
**codex exec --json** emits `ThreadEvent` records: `thread.started`, `turn.started`, `turn.completed`, `turn.failed`, `item.started`, `item.updated`, `item.completed` and `error`. Item kinds are AgentMessage, Reasoning, CommandExecution (status in_progress, completed, failed or declined), FileChange (add, delete or update), McpToolCall, CollabToolCall (spawn_agent, send_input, wait, close_agent), WebSearch, TodoList and Error — [exec/src/exec_events.rs L11-L232](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/exec/src/exec_events.rs#L11-L232). Exec flags include `--json`, `--output-last-message FILE`, `--output-schema FILE`, `--ephemeral`, `--skip-git-repo-check`, `--ignore-user-config`, `--ignore-rules`, `--strict-config`, `--remote` and `--remote-auth-token-env`. Subcommands are `resume SESSION_ID|--last|--all` and `review --uncommitted|--base|--commit` — [exec/src/cli.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/exec/src/cli.rs).

**codex app-server (JSON-RPC 2.0)** methods include the following (all from [app-server-protocol/src/protocol/common.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server-protocol/src/protocol/common.rs)):
- Thread methods: `thread/start`, `thread/resume`, `thread/fork`, `thread/read`, `thread/list`, `thread/search`, `thread/rollback`/`thread/revert`, `thread/compact/start`, `thread/archive`, `thread/queue/*` and `thread/goal/*`.
- Turn methods: `turn/start`, `turn/steer` and `turn/interrupt`.
- Others: `review/start`, `command/exec` (with `outputDelta`, `write`, `resize` and `terminate`), `process/spawn`, `fs/*`, `model/list`, `config/*`, `mcp`, `plugin/*` and `skills/*`.
- Notifications: `thread/started`, `turn/started`, `turn/completed`, `item/started`, `item/completed`, `item/agentMessage/delta`, `item/reasoning/textDelta`, `item/commandExecution/outputDelta`, `item/fileChange/outputDelta`, `turn/diff/updated`, `turn/plan/updated`, `thread/tokenUsage/updated`, `thread/compacted`, `hook/started`, `hook/completed` and `account/rateLimits/updated`.
- Server-to-client requests: `item/commandExecution/requestApproval`, `item/fileChange/requestApproval`, `item/permissions/requestApproval`, `item/tool/requestUserInput` and `item/tool/call` (client-side tools).
- The README notes that approval prompts "use the normal approval replay flow when a capable client reconnects. With no capable connection when approval is requested, the command is rejected". Clients opt in with `initialize.capabilities.experimentalApi`, and errors use the standard JSON-RPC codes (-32600, -32602 and -32603). Connections can be "local stdio" or "in-process", and there is a remote-control WebSocket transport (`app-server-transport/src/transport/remote_control/websocket.rs`) — [app-server/README.md](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server/README.md).
- An older protocol is described in [codex-rs/docs/protocol_v1.md](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/docs/protocol_v1.md).

**opencode server API:**
- `/api/session` endpoints: create, list, get, fork, `prompt`, `command`, `shell`, `compact`, `interrupt`, `background`, `revert/stage|commit`, `diff`, `context`, `inbox` (list, cancel, update), `form` (questions to the user), `switchAgent` and `switchModel`. Experimental endpoints are `session.wait`, `session.log`, `export` and `import` — [packages/protocol/src/groups/session.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/protocol/src/groups/session.ts).
- `GET /api/event` (`event.subscribe`) is the event stream — [groups/event.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/protocol/src/groups/event.ts).
- `GET /openapi.json` is served, and the SDK is generated from it — [opencode-dev SKILL.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/.opencode/skills/opencode-dev/SKILL.md).
- Long-lived clients refresh on `*.updated` events (`model.updated`, `agent.updated`, `plugin.updated`, …) — [AGENTS.md](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/AGENTS.md).
- The headless `run` with json format writes one JSON object per line, `{type, timestamp, sessionID, ...}`. Types include `tool_use`, `step_start`, `step_finish`, `error`, `background_wait`, `retry` and the part kinds. The run sets `process.exitCode = 1` on failure — [packages/cli/src/run/noninteractive.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/cli/src/run/noninteractive.ts).

**gemini-cli:**
- Headless mode starts with `-p` or when stdin is not a TTY. `--output-format json` returns `{response, stats, error?}`. `stream-json` emits JSONL events `init` (session id, model), `message`, `tool_use`, `tool_result`, `error` and `result` (aggregated stats with per-model tokens).
- Exit codes: `0` success, `1` general/API error, `42` input error, `53` turn limit exceeded — [docs/cli/headless.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/headless.md).
- `gemini --acp` speaks ACP ("JSON-RPC protocol over stdio") — [docs/cli/acp-mode.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/acp-mode.md).
- There is also an A2A server (`packages/a2a-server`, with `agent/executor.ts` and `agent/task.ts`) and a TypeScript SDK (`packages/sdk/src/{agent,session,tool}.ts`).

**goose:**
- `goose run` takes `--output-format text|json|stream-json`, `--quiet`, `--max-turns`, `--recipe`, `--params`, `--sub-recipe`, `--render-recipe`, `--name` and `--resume` — [crates/goose-cli/src/cli.rs](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose-cli/src/cli.rs).
- The stream-json `StreamEvent` (serde `tag="type"`, snake_case) has the variants `Message`, `Notification` (data `Log` or `Progress`), `Error` and `Complete` — [crates/goose-cli/src/session/mod.rs L148-200](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose-cli/src/session/mod.rs#L148-L200).
- `goose acp` runs an ACP server over stdio — [goose-architecture.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/goose-architecture/goose-architecture.md).
- The library API streams `AgentEvent`s: `Message`, `Usage`, `MessageUsage`, `McpNotification` and `HistoryReplaced` — [oi-kit-agent README](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/oi-kit-agent/README.md).

**cline:**
- The CLI has `--json` ("Output messages as JSON"), `--id <session-id>` to resume, `-t/--timeout`, `--acp`, `-z/--zen` (background hub session), `--worktree`, `--data-dir` and `--hooks-dir` — [docs/cli/cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx).
- SDK events: `content_start`, `content_update`, `content_end`, `iteration_start`, `iteration_end`, `usage`, `notice`, `done` and `error` — [docs/sdk/events.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/sdk/events.mdx).
- The hub forwards text and reasoning deltas, tool start, update and finish, and `run.started` with the `requestId` and `clientId` — [ARCHITECTURE.md](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/ARCHITECTURE.md).
- The runtime emits `turn-finished`, `message-added` and `run-finished` internally — [agent-runtime.ts](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/agents/src/agent-runtime.ts#L955-L1035).

**aider:** `--message`/`-m`, `--message-file`, `--yes`, `--auto-commits`, `--dry-run` and `--commit`, plus the Python API `Coder.create(main_model=Model(...), fnames=[...]).run("...")`. There is no structured event output — [aider/website/docs/scripting.md](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/website/docs/scripting.md).

### Inferences
- ACP is now the common denominator: gemini-cli (`--acp`), goose (`goose acp`), cline (`--acp`) and opencode (`packages/cli/src/acp/*`) all implement it. Codex does not list ACP among its CLI subcommands, but goose's docs say Codex and Claude Code can be used as ACP agents (probably through adapters). One ACP adapter in the bridge could drive four of the six CLIs with structured events and permission requests, instead of tmux screen-scraping.
- Codex app-server is the only protocol I read that documents approval replay on reconnect and auto-rejection when no capable client is connected. This fits a bridge that may restart.
- Gemini-cli's documented exit codes (42 input error, 53 turn limit) are the only explicit exit-code contract among the six.

### Gaps
- I did not read the full JSON schema of gemini `stream-json` events or of cline `--json` output. The field-level shapes are not captured.
- The opencode SSE event payload taxonomy (`groups/event.ts`) was read only for its route, not its event union.

## Q3. How does each one isolate and approve tool actions?

### Takeaway
Only codex and gemini-cli ship OS-level sandboxes:
- Codex has Seatbelt, bubblewrap+seccomp (with Landlock now legacy) and a Windows sandbox, combined with an approval policy and execpolicy rules.
- Gemini-cli has Seatbelt profiles, Docker/Podman, gVisor and LXC, behind a TOML policy engine.

Opencode, cline, goose and aider rely on approval rules or prompts and git checkpoints, with no OS confinement. Cline and goose default to auto-approve.

### Cited Findings
**codex:**
- `SandboxPolicy` has four variants: `DangerFullAccess`, `ReadOnly{network}`, `ExternalSandbox{network}` ("the process is already in an external sandbox") and `WorkspaceWrite{writable roots…}`.
- `AskForApproval` has four variants: `UnlessTrusted` ("Commands require approval unless an explicit exec policy rule allows them"), `OnRequest` ("The model decides when to ask"), `Granular` (per category: sandbox escalation, execpolicy `prompt` rules, skill scripts, `request_permissions` tool, MCP elicitation) and `Never` ("Failures are immediately returned to the model, and never escalated").
- Sources for both enums: [protocol/src/protocol.rs L1173-L1300](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/protocol/src/protocol.rs#L1165-L1300).
- macOS: the Seatbelt base policy starts "closed-by-default" `(deny default)`, is "inspired by Chrome's sandbox policy", and lets child processes inherit it — [sandboxing/src/seatbelt_base_policy.sbpl](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/sandboxing/src/seatbelt_base_policy.sbpl). Separate network and read-only platform policies exist.
- Linux: "The helper uses bubblewrap for filesystem and namespace isolation, and seccomp for syscall filtering … it also retains the legacy Landlock filesystem implementation". Transparent TCP and managed SOCKS5 proxying are supported — [linux-sandbox/README.md](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/linux-sandbox/README.md). The crate list also includes Windows (`windows-sandbox-rs`, `windows-sandbox-service`) and `network-proxy`.
- Managed `requirements.toml` prefix rules with `decision = "prompt-user"` force a fresh human decision that "Session and persistent approvals cannot satisfy" — [app-server/README.md](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server/README.md).
- An automatic reviewer ("guardian") exists, judging by `item/autoApprovalReview/*` and `thread/approveGuardianDeniedAction` in [common.rs](https://github.com/openai/codex/blob/bee5dc55ac118d9136171fed55ffd89af26f8d21/codex-rs/app-server-protocol/src/protocol/common.rs) and `core/src/guardian/` [semantics inferred].

**gemini-cli:**
- Policy engine rules (TOML) decide `allow`, `deny` or `ask_user`, and "In non-interactive mode, [ask_user] is treated as `deny`".
- Tiers are Default, Workspace, User and Admin, with `final_priority = tier_base + toml_priority/1000`.
- Rules can be scoped to approval modes `default`, `autoEdit`, `plan` (read-only) and `yolo`.
- Source for the policy engine: [docs/reference/policy-engine.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/reference/policy-engine.md).
- Sandboxes are selected with `GEMINI_SANDBOX=true|docker|podman|sandbox-exec|runsc|lxc`. macOS Seatbelt profiles are `permissive-open` (default), `permissive-proxied`, `restrictive-open` and `restrictive-proxied`. Docker/Podman images can be custom. `runsc` runs `docker run --runtime=runsc` (gVisor). There is also a Windows native sandbox — [docs/cli/sandbox.md](https://github.com/google-gemini/gemini-cli/blob/60f8082b14ffa7f10b608270232f3f57b5abbec8/docs/cli/sandbox.md).
- `sandbox/utils/commandSafety.ts` exists for classifying shell commands [inferred from file name].

**opencode:**
- The permission policy evaluates `(action, resource)` wildcard rules in composed layers: `override` ("ordered last-match-wins layers (defaults -> agent -> session)"), `restrict` ("monotone deny-wins restrictions … cannot be undone") and `fallback` ("ask-settling layers (e.g. saved approvals), never overrides deny or allow").
- Path actions are `external_directory`, `read` and `edit`, matched case-insensitively on macOS — [packages/core/src/permission/policy.ts](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/core/src/permission/policy.ts).
- Headless `run` auto-rejects permission requests and returns this feedback to the model: "This non-interactive run cannot ask the user for permission, so the request was rejected. Continue without this action." Questions are cancelled the same way — [noninteractive.ts L50-60, L102](https://github.com/anomalyco/opencode/blob/449c128a5b225efcf986201d57519697d8bb7fe1/packages/cli/src/run/noninteractive.ts#L50-L104).
- No OS sandbox: the only paths containing "sandbox" in the tree are two UI icon SVGs ([tree](https://github.com/anomalyco/opencode/tree/449c128a5b225efcf986201d57519697d8bb7fe1)).

**cline:**
- SDK `toolPolicies` take `{autoApprove: true|false}` or `{enabled: false}` per tool. "Tool names not listed in `toolPolicies` default to enabled and auto-approved" — [docs/sdk/guides/permission-handling.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/sdk/guides/permission-handling.mdx).
- The CLI with a prompt "Runs in yolo mode by default; pass --auto-approve false (or --act/--plan) to opt out". ACP mode defaults to auto-approve false — [cli-reference.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/cli/cli-reference.mdx).
- `runtime/tools/subprocess-sandbox.ts` and `worker-sandbox.ts` are child-process or worker isolation for tool and plugin execution (idle shutdown, IPC lifetime), not OS confinement — [subprocess-sandbox.ts](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/sdk/packages/core/src/runtime/tools/subprocess-sandbox.ts).
- Shadow-git checkpoints after each tool use are the safety net ([checkpoints.mdx](https://github.com/cline/cline/blob/cbc7d1419a74464c622117a740fdfe87a5e0a7b2/docs/core-workflows/checkpoints.mdx)).

**goose:**
- Permission modes are Completely Autonomous (default: "`Autonomous Mode` is applied by default"), Manual Approval and Smart Approval (risk-based auto-approval of low-risk actions), switched with `/mode auto|approve|smart_approve` — [goose-permissions.md](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/documentation/docs/guides/managing-tools/goose-permissions.md).
- In the kit, `ToolApprovalOperation` returns `Allow`, `Deny` (the reason becomes the tool error) or `Ask` for each call. It sees all calls from one reply together, and `on_confirmation` can remember always-allow or always-deny. "Tool execution does not require approval" unless the policy step is installed — [oi-kit-agent README](https://github.com/aaif-goose/goose/blob/c546eaa1cd02696e4cd628e203df51429e158175/crates/oi-kit-agent/README.md).
- Security inspectors live in `crates/goose/src/security/{scanner,adversary_inspector,egress_inspector,patterns}.rs` and `permission/permission_inspector.rs`, with an LLM judge prompt in `prompts/permission_judge.md` — [tree](https://github.com/aaif-goose/goose/tree/c546eaa1cd02696e4cd628e203df51429e158175/crates/goose/src). No OS sandbox crate was found.

**aider:** `io.confirm_ask` prompts for lint/test fixes, architect edits and shell commands, and `--yes` accepts everything. Isolation is git auto-commits only ([base_coder.py](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/coders/base_coder.py#L1580-L1625); [scripting.md](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/website/docs/scripting.md)).

### Inferences
- The headless approval defaults differ, so a host must set them explicitly:
  - Gemini turns ask into deny.
  - Opencode auto-rejects with feedback text.
  - Codex `Never` returns failures to the model.
  - Cline CLI and goose default to auto-approve everything.
  - Aider needs `--yes`.
- For opencode, cline, goose and aider, the worktree or container boundary must come from the orchestrator. The tool has none of its own.

### Gaps
- I did not verify how goose Smart Approval classifies risk (LLM judge vs. pattern scanner).
- The exact default sandbox mode and approval policy for `codex exec` were not read from source.

## Q4. What current star counts does the GitHub API report today?

### Takeaway
As of 2026-11-27, opencode leads by a wide margin (229k), ahead of codex (137k) and gemini-cli (109k).

### Cited Findings
Values are `stargazers_count`, fetched 2026-11-27 from `https://api.github.com/repos/OWNER/REPO`:

| Repo | Stars | Forks | Last push | Source |
|---|---|---|---|---|
| anomalyco/opencode | 229,434 | 31,248 | 2026-11-27 | [API](https://api.github.com/repos/anomalyco/opencode) |
| openai/codex | 136,592 | 21,652 | 2026-11-27 | [API](https://api.github.com/repos/openai/codex) |
| google-gemini/gemini-cli | 109,201 | 15,008 | 2026-11-27 | [API](https://api.github.com/repos/google-gemini/gemini-cli) |
| cline/cline | 71,929 | 7,975 | 2026-11-26 | [API](https://api.github.com/repos/cline/cline) |
| aaif-goose/goose | 57,042 | 6,678 | 2026-11-26 | [API](https://api.github.com/repos/aaif-goose/goose) |
| Aider-AI/aider | 50,276 | 5,190 | 2026-05-22 | [API](https://api.github.com/repos/Aider-AI/aider) |

### Inferences
- Aider has had no pushes for about six months. It is a reference design (repo map, edit formats, architect/editor) more than an active runtime to integrate.

### Gaps
- None for this question.

## Q5. Cross-project comparison and the design ideas most relevant to an orchestrator that drives these CLIs

### Takeaway
For evolve-loop's bridge, the biggest wins are:
- Replace tmux screen-scraping with structured channels: codex app-server or `exec --json`; ACP for gemini, goose, cline and opencode; opencode HTTP/SSE.
- Set approval and sandbox policy explicitly for each CLI, because the defaults diverge.
- Use the tools' own durable session ids for resume, not pane state.

### Cited Findings
Every cell below restates a finding cited in Q1–Q3 (see the links there).

| Aspect | codex | opencode | gemini-cli | cline | goose | aider |
|---|---|---|---|---|---|---|
| Language / shape | Rust workspace; core + app-server | TS/Bun/Effect; server owns state, TUI is a client | TS; core + cli split | TS SDK layers shared→llms→agents→core→apps; hub daemon | Rust; goose + oi-kit library | Python; Coder per edit format |
| Core loop | `run_turn` in `core/src/session/turn.rs` | `SessionStep.attempt` in `core/src/session/runner/step.ts`; one `llm.stream` per step, no in-memory loop | `GeminiClient.sendMessageStream` in `core/src/core/client.ts` + driver in `cli/src/nonInteractiveCli.ts` | `AgentRuntime.execute` in `sdk/packages/agents/src/agent-runtime.ts` | `run()` in `agents/state_machine/session.rs` over the oi-kit state machine | `Coder.run_one` in `coders/base_coder.py` |
| Stop condition | no follow-up + Stop hooks | `Completed{needsContinuation:false}`; tools off after max steps | no tool calls; next-speaker check; MAX_TURNS 100; loop detection | no tool calls (+ completion reminder) or `submit_and_exit`; maxIterations | status not `Continuing`; `--max-turns` | no reflected message; max 3 reflections |
| Persistence | rollout-*.jsonl under `sessions/` + state DB | SQLite event log + projections (`opencode.db`) | `~/.gemini/tmp/<hash>/chats/session-*.jsonl` | session messages artifact + `${id}.compaction.json`; SQLite cron/tasks | SQLite `sessions.db` (schema v18) | git commits; chat history file |
| Resume | `resume`/`fork`, `thread/resume` | reuse session id; claim-based crash recovery | `--resume` | `--id`; hub attach/detach | `--resume --name` | n/a |
| Compaction | auto pre/mid/post-turn; local summary, remote v2, token budget | reserve 15%/16k; background summaries; overflow recovery | at 50% of window; keep 30%; collapse old tool outputs | core-owned; agentic/basic/off; hash-validated | threshold from oi-kit; small-model summaries | ChatSummary (weak model); repo map budget |
| Approval | AskForApproval + execpolicy + guardian | layered allow/deny/ask rules; headless auto-reject | TOML policy tiers; ask→deny headless | toolPolicies; CLI yolo by default | Autonomous (default) / Manual / Smart | confirm_ask / `--yes` |
| OS sandbox | Seatbelt, bwrap+seccomp, Windows | none | Seatbelt, Docker/Podman, gVisor, LXC, Windows | none (process isolation only) | none (inspectors only) | none |
| Host protocol | app-server JSON-RPC; `exec --json` | OpenAPI HTTP + SSE; `run` JSONL; ACP | `--output-format stream-json`; ACP; A2A; SDK | `--json`; ACP; hub WebSocket; SDK | `--output-format stream-json`; ACP; recipes | `--message`; Python API |
| Extensions | MCP, hooks (10 events), skills, plugins, multi-agent tools | plugins, MCP, subagent tool, skills | MCP, extensions, hooks (11 events), skills, subagents | plugins, hooks, MCP, teams, cron | MCP extensions, recipes, scheduler, subagents (≤5 concurrent) | none (no MCP) |
| Checkpoint/undo | `apply`, `thread/revert`, `thread/rollback` | `revert/stage|commit` | shadow git + `/restore` (off by default) | shadow git after each tool (on by default) | n/a found | git auto-commit |

### Inferences
Design ideas most relevant to evolve-loop (Go bridge driving CLIs as replaceable phase workers):
1. **Structured channel per CLI.**
   - Codex: drive `codex app-server` over stdio JSON-RPC. Map `turn/started|completed`, `item/*` and `requestApproval` to bridge events. Fall back to `codex exec --json` for one-shot phases (scout, audit), using `--output-schema` for typed phase reports and `--output-last-message` for the final text.
   - Gemini, goose, cline and opencode: one ACP client in Go covers all four.
2. **Explicit headless policy contract.** Pin each worker's approval mode at launch:
   - codex `-a never` with workspace-write, or app-server answering approvals;
   - gemini policy TOML plus `GEMINI_SANDBOX`;
   - cline `--auto-approve` stated explicitly;
   - goose `/mode` or config;
   - opencode permission rules.

   Treat "permission rejected" feedback in the stream (opencode, gemini) as a signal to surface, not silent success.
3. **Supply isolation where the CLI has none.** Opencode, cline, goose and aider need the bridge's worktree plus an OS sandbox (Seatbelt or container). Codex and gemini can sandbox themselves. Codex's `ExternalSandbox` mode exists for running inside an outer sandbox, so the bridge can sandbox once and tell codex.
4. **Durable ids over pane state.** Record each CLI's session id (the codex thread id from `thread.started`, the gemini `init` session id, the opencode `ses_…`, cline `--id`, goose `--name`). Resume through the CLI, not by re-attaching tmux. Opencode's write-ahead claim plus at-least-once recovery is a model for the bridge's own phase ledger.
5. **Event-sourced, reload-every-step loops** (opencode, goose) show that keeping the agent behavior "a function of the persisted conversation" makes crash recovery and steering trivial. The bridge can apply the same rule to phases.
6. **Stop and limit signals to normalize:** gemini exit 53 (turn limit) and 42 (input), the `LoopDetected` and `ContextWindowWillOverflow` events, codex `turn.failed`, cline `--retries` (consecutive mistakes) and `--timeout`, goose `--max-turns`, and opencode `OutputLimit`/`Retry` outcomes. Map them to one bridge failure taxonomy (logic vs. process failure).
7. **Compaction is a phase-boundary concern.** Thresholds vary widely (gemini 50%, opencode 15% reserve, goose below 272k). Short single-phase sessions with fresh context avoid lossy mid-task compaction. Cline's practice of keeping the canonical transcript separate from compaction state, with hash validation, is a good audit pattern.
8. **Checkpoint semantics differ.** Cline and gemini commit to a shadow git outside the project, aider commits into the project repo, and codex and opencode expose revert APIs. The bridge's worktree-per-phase already gives the strongest version, so turn off in-repo auto-commits (aider `--no-auto-commits`) to keep the ship phase single-writer.
9. **Architect/editor split** (aider) and the plan/act modes (cline `-p`, gemini `plan`) correspond to evolve-loop's scout/tdd vs. build phases. Running the planner read-only (gemini `plan` mode, cline `--plan`, codex `ReadOnly`) enforces the phase role at the tool layer.

### Gaps
- No benchmarks or measurements compare protocol overhead or reliability between ACP, app-server and stream-json. The recommendations are design judgments.
- ACP method and event coverage for each CLI (for example, whether each sends `session/request_permission`) was not checked.
