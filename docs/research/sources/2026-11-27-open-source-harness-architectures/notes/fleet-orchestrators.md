# Fleet orchestrators for coding agents: internal architecture (November 2026)

Method and evidence levels (read this first):
- On 2026-11-27, shallow clones (`--depth 1`) of all eleven repositories were taken at the HEAD commits listed in Q4. Each permalink below is pinned to that commit.
- The researcher read Symphony (SPEC.md and the Elixir orchestrator) directly.
- Four read-only sub-researchers read the other repositories in the local clones. They did not run any build, test, or project script. One of them parsed Python docstrings with `ast` (no code execution).
- The researcher re-checked about 25 load-bearing constants against the code with `grep`. All of them matched; they are marked **[re-verified]**.
- Line ranges from the sub-researchers are accurate to within a few lines. For the very large files (gastown `daemon.go`, paperclip `queue.ts`, AO `manager.go`), treat them as "near line N".
- Facts that come only from a web search summary are marked **[search summary only]**.
- Not in scope: the earlier 2026-11-04 landscape dossier (star history, positioning).

## Q1. Where is each scheduler or control loop, and how does each project work inside? (eight dimensions per project)

### Takeaway
There are three families of control loop:
- **Tracker-poll reconcilers:** Symphony, agent-orchestrator (AO), paperclip.
- **Patrol daemons over a work ledger:** Gas Town and Gas City over beads.
- **UI- or RPC-driven session managers with no scheduler:** claude-squad, vibe-kanban, omnigent, google/ax.

Orca is the exception among the desktop tools. It has a real coordinator with a SQLite task graph, a 3-strike circuit breaker and a stale-base admission check.

Only Gas Town has a true merge train (Bors-style batch-then-bisect refinery with a serialized push slot). The others either land through per-agent PRs (Symphony, AO, omnigent, vibe-kanban) or do not merge at all (ax, paperclip core, claude-squad).

### Cited Findings

#### 1.1 openai/symphony (Elixir reference implementation of SPEC.md)
1. **Control plane**
   - The scheduler is one GenServer, `SymphonyElixir.Orchestrator`. It has these parts:
     - Constants: `@continuation_retry_delay_ms 1_000` and `@failure_retry_base_ms 10_000`. — [orchestrator.ex L13-16](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L13-L16)
     - The `State` struct: `running`, `completed`, `claimed`, `blocked`, `retry_attempts`, `codex_totals`, `codex_rate_limits`. — [orchestrator.ex L24-45](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L24-L45)
     - The tick: `handle_info(:tick)`, then `:run_poll_cycle`, then `maybe_dispatch` and `schedule_tick`. — [orchestrator.ex L83-126](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L83-L126)
   - `maybe_dispatch` first reconciles the running issues, then the blocked issues. After that it validates config, fetches active-state issues and checks the slots. — [orchestrator.ex L256-308](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L256-L308)
   - Workers are `Task.Supervisor` children that the GenServer monitors with `Process.monitor`. — [orchestrator.ex L953-1004](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L953-L1004); [agent_runtime_supervisor.ex](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/agent_runtime_supervisor.ex)
2. **Task model**
   - The task is the tracker issue. Linear is used in WORKFLOW.md, and the adapters are linear, github, gitlab, jira, asana and memory. — [lib/symphony_elixir tree](https://github.com/openai/symphony/tree/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir)
   - A claim is an in-memory `MapSet` entry. There is no lease and no durable ledger.
   - Before spawn, a dispatch re-fetches the issue by ID (`revalidate_issue_for_dispatch`). This prevents a stale dispatch. — [orchestrator.ex L907-1024](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L907-L1024)
   - Retries are `Process.send_after` timers with a `retry_token` reference, so stale timers are ignored. The old timer is cancelled on reschedule. — [orchestrator.ex L1034-1073](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L1034-L1073)
3. **Supervision**
   - Stall detection uses the elapsed time since `last_codex_timestamp`, or since `started_at` if no event has arrived. Past the limit the worker is terminated and a retry is scheduled. — [orchestrator.ex L581-657](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L581-L657)
   - **Beyond the spec, the implementation adds a `blocked` map.** If the last event was `:turn_input_required` or `:approval_required`, a stalled or exited worker is parked as *blocked* and is not retried. — [orchestrator.ex L208-254](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L208-L254); [L747-780](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L747-L780)
   - The blocked map is re-checked against the tracker every tick. — [L335-359](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/orchestrator.ex#L335-L359)
   - Symphony has no cost budget. It only accounts tokens and rate limits. — [SPEC §13.5](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1419-L1449)
4. **Isolation**
   - The workspace is a plain directory `<root>/<sanitized identifier>`. When sanitization changes the identifier, a sha256 suffix is appended. — [workspace.ex L262-286](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/workspace.ex#L262-L286)
   - In OpenAI's own WORKFLOW.md, the `after_create` hook is `git clone --depth 1`. It is a full clone, not a worktree. — [WORKFLOW.md L1-34](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/WORKFLOW.md#L1-L34)
   - Cleanup runs only for terminal issues: at startup, during reconciliation and on retry refresh.
5. **Merge back**
   - The orchestrator does not merge. The agent does it under the prompt: Linear states `Todo → In Progress → Human Review → Merging → Rework`. — [WORKFLOW.md L105-129](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/WORKFLOW.md#L105-L129)
   - In `Merging`, the agent runs the `land` skill: check mergeability, pull and merge `origin/main` to resolve conflicts, watch checks, fix failures, then squash-merge. — [.codex/skills/land/SKILL.md](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/.codex/skills/land/SKILL.md)
   - Parallel conflicts are resolved one PR at a time by each agent. There is no queue.
6. **CLI driving**
   - Codex only, through `codex app-server` (JSON-RPC over stdio).
   - The sequence is `initialize` → `thread/start` → `turn/start`, and the client waits for `turn/completed`, `turn/failed` or `turn/cancelled`. Approval requests are auto-answered by policy. — [codex/app_server.ex L275-560](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/codex/app_server.ex#L275-L560)
   - The worker loops over turns on one thread, up to `max_turns`. After each turn it re-reads the issue state. — [agent_runner.ex L88-173](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/lib/symphony_elixir/agent_runner.ex#L88-L173)
7. **Concurrency:** `max_concurrent_agents` (default 10) plus per-state caps and per-SSH-host caps. — [SPEC §5.3.5](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L444-L461); [SPEC App. A](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L2252-L2292)
8. **Persistence:** none, by design. After a restart, recovery comes from re-polling the tracker and from the preserved workspaces. — [SPEC §14.3](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1690-L1704)
- **Status:** the README says "Symphony Elixir is prototype software intended for evaluation only". — [elixir/README.md](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/elixir/README.md)
- OpenAI says it does not plan to maintain Symphony as a standalone product. — [OpenAI blog, 2026-04-27](https://openai.com/index/open-source-codex-orchestration-symphony)

#### 1.2 gastownhall/gastown (`gt`, Go)
1. **Control plane**
   - The daemon heartbeat loop is `Run` and `heartbeat()`. — [internal/daemon/daemon.go L446-516, L853-1017](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/daemon.go#L853-L1017)
   - The default interval is `DefaultRecoveryHeartbeatInterval = 3 * time.Minute` **[re-verified]**. — [internal/config/operational.go L48](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/config/operational.go#L48)
   - One tick runs these steps in order:
     1. Check the e-stop and the shutdown lock.
     2. Ensure Dolt is running.
     3. Ensure Deacon, then Boot, then the Deacon heartbeat check.
     4. Ensure a Witness and a Refinery for each rig.
     5. Ensure the Mayor.
     6. Run the dog handlers.
     7. `checkGUPPViolations`.
     8. `checkOrphanedWork`.
     9. `checkPolecatSessionHealth`.
     10. `reapIdlePolecats`.
     11. Prune orphans and branches.
     12. `dispatchQueuedWork`.
     — [daemon.go L853-1017](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/daemon.go#L853-L1017)
   - The scheduler package is `internal/scheduler/capacity/`. `PlanDispatch` dispatches `min(capacity, batch, ready)`. — [pipeline.go L135-180](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/scheduler/capacity/pipeline.go#L135-L180)
   - Scheduler config: `max_polecats` (-1 means direct dispatch), `batch_size` (default 1) and `spawn_delay`. — [config.go L20-70](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/scheduler/capacity/config.go#L20-L70); [docs/design/scheduler.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/scheduler.md)
   - An optional pressure gate (CPU load, memory, session count) applies only to polecats, refineries and dogs. It is off by default. — [internal/daemon/pressure.go L43-80](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/pressure.go#L43-L80)
2. **Task model:** all work is beads (see Q3).
   - The scheduling state lives in a separate ephemeral "sling-context" bead, not in the work bead. It carries the label `gt:sling-context`, a `tracks` dependency to the work bead, and the fields `dispatch_failures`, `target_rig` and `formula`. — [docs/design/scheduler.md L96-142](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/scheduler.md#L96-L142)
   - A circuit breaker quarantines a work item after N dispatch failures. The documentation gives 3. — [pipeline.go L190-198](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/scheduler/capacity/pipeline.go#L190-L198); [scheduler.md L158-167](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/scheduler.md#L158-L167)
3. **Supervision**
   - Roles:
     - Mayor (coordinator).
     - Deacon (LLM patrol agent).
     - Boot (ephemeral Deacon watchdog).
     - Dogs (reaper, compactor, doctor, quota).
     - Witness (per-rig polecat health).
     - Refinery (per-rig merge queue).
     - Polecats (workers).
     - Crew (humans).
     — [docs/design/architecture.md L62-80](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/architecture.md#L62-L80)
   - Polecat states: `working, idle, done, review-needed, stuck, stalled` (tmux dead but work assigned) and `zombie` (a session with no worktree). — [internal/polecat/types.go L34-68](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/polecat/types.go#L34-L68)
   - Each session writes a heartbeat file `.runtime/heartbeats/<session>` with the state working, idle, exiting or stuck. A file older than 3 min is stale. — [internal/polecat/heartbeat.go L13-60](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/polecat/heartbeat.go#L13-L60)
   - The docs warn: do not declare an agent stuck from one heartbeat store. — [docs/concepts/heartbeats.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/concepts/heartbeats.md)
   - `GUPPViolationTimeout = 30m` catches a hooked agent that makes no progress. — [daemon/lifecycle.go L1068-1130](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/daemon/lifecycle.go#L1068-L1130)
   - Other thresholds: idle polecat reap after 15 min, Witness startup stall 90 s. — [operational.go L41, L110-115](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/config/operational.go#L110-L115)
   - Deacon stuck detection: ping timeout 30 s, a force-kill after 3 consecutive failures, a 5 min cooldown. — [internal/deacon/stuck.go L15-20](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/deacon/stuck.go#L15-L20)
   - Witness zombie detection: `DetectZombiePolecats` and `handleZombieRestart`. — [internal/witness/handlers.go ~L1627-2110](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/witness/handlers.go#L1627)
4. **Isolation**
   - Each polecat (and the refinery) gets a git worktree of the canonical rig clone on branch `polecat/<name>-<ts>`.
   - Creation takes per-polecat and pool flocks and rolls back on failure.
   - Removal is refused while the cleanup state is unsafe or an MR is still active. — [internal/polecat/manager.go L218-234, L725-878, L1138, L1310-1345](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/polecat/manager.go#L725-L878)
   - Pool reconcile: [manager.go L1977-2085](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/polecat/manager.go#L1977-L2085).
5. **Merge back:** the Refinery batch-and-bisect merge queue (details in Q3).
6. **CLI driving**
   - tmux `SendKeys` and `NudgeSession` with a per-session nudge lock. `WaitForRuntimeReady` and `WaitForIdle` handle readiness. — [internal/tmux/tmux.go L1347, L1699-1777, L3363-3410](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/tmux/tmux.go#L1699-L1777)
   - Agent presets: claude, gemini, codex, kiro, cursor, auggie, amp, opencode, copilot, pi and others. Each preset has fields such as `ResumeFlag`, `ReadyPromptPrefix` ("❯ ") and `ReadyDelayMs`. — [internal/config/agents.go L20-258](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/config/agents.go#L20-L130)
   - Integration by tool:
     - Claude and Gemini get generated `settings.json` hooks.
     - OpenCode gets a JS plugin.
     - Codex gets only a startup-nudge fallback.
     - `gt prime`, run at SessionStart, re-injects the role context and the formula checklist.
     — [docs/HOOKS.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/HOOKS.md); [docs/agent-provider-integration.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/agent-provider-integration.md)
7. **Concurrency**
   - `scheduler.max_polecats` plus `batch_size` per 3-minute tick.
   - The refinery has `MaxConcurrent: 1` **[re-verified]**. — [internal/refinery/engineer.go L183-200](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L183-L200)
8. **Persistence**
   - Durable state is Dolt (beads), `.runtime/` heartbeat and pid files, and `daemon/state.json`.
   - "ZFC": live state is derived from the tmux sessions, not from files. — [internal/refinery/types.go L1-5](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/types.go#L1-L5)
   - Recovery follows GUPP: the work stays on the agent's hook, so a restarted session picks it up again. — [docs/concepts/propulsion-principle.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/concepts/propulsion-principle.md)
- **Status:** Simon Willison (2026-08-04) quotes Yegge's essay "The Shape of Things to Come": "Gas Town fell apart at the seams with Opus 4.7" and "Gas Town effectively burned down". — [simonwillison.net](https://simonwillison.net/2026/Aug/4/steve-yegge/)
  - The repository was still active on 2026-11-12 (the HEAD commit date, from the GitHub API).

#### 1.3 gastownhall/gascity (`gc`, Go: an SDK that rebuilds Gas Town from packs)
1. **Control plane**
   - A supervisor hosts one `CityRuntime` per city. The loop is `run`. — [cmd/gc/city_runtime.go L692-1041](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/city_runtime.go#L692)
   - `tick()` runs an ordered list of phases. — [city_runtime.go L1422-1560](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/city_runtime.go#L1422-L1560)
     - reconcile_pool_deaths, config_reload, fs_pressure_gate
     - load_session_snapshot, reap_closed_bead_worktrees
     - demand_desired_state_and_sync, bead_reconcile_tick, wisp_gc
   - The default is `patrol_interval = 30s` **[re-verified]**. — [internal/config/config.go L2914](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/config/config.go#L2914)
   - "Reconciler v2" replaces the single tick with keyed worker queues. — [cmd/gc/city_runtime_v2.go L36-52](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/city_runtime_v2.go#L36-L52); [engdocs/architecture/reconciler-v2.md](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/engdocs/architecture/reconciler-v2.md)
   - Doc drift: controller.md says the loop is `controllerLoop`, but in code that is only a shim over `CityRuntime.run()`. — [cmd/gc/controller.go L1393-1399](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/controller.go#L1393-L1399)
   - Six primitives: Agent, Bead, Formula, Rig, Pack, Event. Go does "transport, not judgment". — [engdocs/architecture/nine-concepts.md](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/engdocs/architecture/nine-concepts.md)
   - Gas Town is a pack imported from an external `gascity-packs` repo. That repo is not in this clone. — [examples/gastown/pack.toml](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/examples/gastown/pack.toml)
2. **Task model**
   - The store is beads, and gascity shells out to `bd`. Agent selection is done by "sling":
     - Fixed agent: `--assignee`.
     - Pool: `--label=pool:<agent>`.
     — [internal/beads/bdstore.go](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/beads/bdstore.go); [cmd/gc/cmd_sling.go](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/cmd_sling.go)
   - `gc hook --claim` is the startup claim protocol. It has a drain fence, an exclude-claimants list and a worktree-affinity check. — [cmd/gc/cmd_hook_claim.go](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/cmd_hook_claim.go)
   - The work ladder is a pure function `Decide` with these values:
     - Grace 90 s.
     - Backoff from 3 min, capped at 60 min.
     - `MaxRecycles = 1`.
     - It recycles or releases stale claims via CAS.
     — [internal/workladder/policy.go L7-31](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/workladder/policy.go#L7-L31)
   - The claims-stall guard (`claimStallDeadline = 3m`) was motivated by an incident: 1,400 seats spawned in 10 h with none claimed. — [cmd/gc/claim_stall_guard.go L1-45](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/cmd/gc/claim_stall_guard.go#L1-L45)
3. **Supervision**
   - Pools have `min_active_sessions`, `max_active_sessions` and `scale_check`.
   - Crash-loop quarantine: `max_restarts` 5 within a `restart_window` of 1 h. This state is in memory only.
   - `max_session_age` with jitter. A config-drift fingerprint causes a restart.
   — [internal/config/config.go L638-840, L2915-2931](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/config/config.go#L2915-L2931); [engdocs/architecture/health-patrol.md](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/engdocs/architecture/health-patrol.md)
4. **Isolation**
   - A transactional worktree owner provides `Ensure`, `Verify`, `Cleanup` and `RollbackAttempt`, and writes a provenance file.
   - A reaper phase removes the worktrees of closed beads.
   — [internal/worktree/worktree.go L254-656](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/worktree/worktree.go#L345)
5. **Merge back**
   - Gascity has no refinery in Go.
   - The core formula `mol-polecat-commit` commits directly. It fetches, rebases and retries up to 3 times, then escalates by mail. — [internal/bootstrap/packs/core/formulas/mol-polecat-commit.toml](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/bootstrap/packs/core/formulas/mol-polecat-commit.toml)
6. **CLI driving**
   - The `runtime.Provider` interface has `Start`, `Stop`, `Interrupt`, `IsRunning`, `Attach`, `Nudge([]ContentBlock)` and `Peek`.
   - The implementations are tmux, subprocess, exec, k8s, ACP and hybrid.
   — [internal/runtime/runtime.go L521+](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/internal/runtime/runtime.go#L521)
7. **Persistence**
   - Durable state is beads and Dolt, plus `.gc/events.jsonl` (monotonic sequence numbers).
   - A controller flock prevents a second controller.
   - The design is "let it crash" with declarative re-creation. — [engdocs/architecture/health-patrol.md](https://github.com/gastownhall/gascity/blob/79853e03cb4afb734d53387abe77a2495795ad6b/engdocs/architecture/health-patrol.md)

#### 1.4 OrchestratorInc/agent-orchestrator (AO; the current tree is a Go daemon with SQLite)
1. **Control plane**
   - The pattern is OBSERVE, then UPDATE durable facts, then DERIVE the display status on read. Observers only report; the lifecycle manager (LCM) is the only writer of session facts. — [docs/architecture.md L38-66](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/docs/architecture.md#L38-L66)
   - LCM `mutate`: [backend/internal/lifecycle/manager.go L421-447](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/lifecycle/manager.go#L421-L447).
   - Observers:
     - The runtime reaper ticks every `5 * time.Second` **[re-verified]**. — [observe/reaper/reaper.go L23](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/reaper/reaper.go#L21-L35)
     - The SCM observer ticks every 30 s and polls review threads every 2 min. — [observe/scm/observer.go L32-54](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/scm/observer.go#L32-L54)
     - Tracker intake ticks every 1 min. — [observe/trackerintake/observer.go L27-37](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/trackerintake/observer.go#L27-L37)
   - The automation scheduler `Tick` completes or adopts runs, materializes due runs, then claims and dispatches them. — [service/automation/scheduler.go L14-100](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/service/automation/scheduler.go#L14-L100)
2. **Task model**
   - A session row is `{project}-{num}`. Its only stored status facts are `activity_state` (`active|idle|waiting_input|blocked|exited`) and `is_terminated`. — [domain/activity.go L21-25](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/domain/activity.go#L21-L25)
   - Updates are optimistic: `WHERE id=? AND revision=?`, retried at most 3 times. — [queries/sessions.sql L79](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/storage/sqlite/queries/sessions.sql#L79)
   - Tracker intake dedupes issues against the non-terminated sessions. This is a soft claim with no lease. — [trackerintake/observer.go L120-259](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/trackerintake/observer.go#L120-L259)
   - Automation runs have a real atomic claim and lease:
     - The claim is `UPDATE ... SET status='spawning', attempt_count+1, lease_expires_at=? WHERE status='pending' AND NOT EXISTS (active sibling)`. — [queries/automations.sql L112-135](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/storage/sqlite/queries/automations.sql#L112-L135)
     - The lease is `spawnLease = 2 * time.Minute` **[re-verified]**.
     - `Reconcile` releases claims whose lease has expired. — [scheduler.go L185-240](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/service/automation/scheduler.go#L185-L240)
3. **Supervision**
   - Death rule: the probe must be `ProbeDead` and there must be no activity in the last 60 s. A failed probe "is not proof of death". — [lifecycle/runtime.go L10-28](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/lifecycle/runtime.go#L10-L28); [manager.go L467-558](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/lifecycle/manager.go#L467-L558)
   - A `RuntimeLaunchID` fence stops a stale probe from killing a newly relaunched session.
   - Mass-death breaker: when `massDeadMinSessions = 5` sessions or more are present and 50% or more look dead in one cycle, the reaper treats it as an outage and skips the terminations **[re-verified]**. — [reaper.go L21-35](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/observe/reaper/reaper.go#L21-L35)
   - Activity signals come from CLI hooks that AO installs, for example in Claude's `.claude/settings.local.json`. — [adapters/agent/claudecode/hooks.go L11-40](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/adapters/agent/claudecode/hooks.go#L11-L40)
   - Every pane write passes `sessionguard`. It re-reads the session and refuses if the session is terminated, blocked or waiting for the user. The unknown case fails closed. — [sessionguard/guard.go L1-60](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/sessionguard/guard.go#L1-L60)
   - Reactions:
     - CI failure: the agent is nudged, deduplicated by a signature of the failed checks.
     - Review comments: at most `reviewMaxNudge = 3` nudges **[re-verified]**.
     - Merge conflict: an urgent nudge, re-armed when mergeability clears.
     - The send happens first, then the in-memory update, then the persist. A crash therefore causes at most one extra nudge, never a lost one.
     — [lifecycle/reactions.go L15-450, L1045-1122](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/lifecycle/reactions.go#L1045-L1122)
   - AO has no stall timeout and no cost budget. These were found by absence (sub-researcher grep).
4. **Isolation**
   - Worktrees are at `worktrees/<project>/<session>` on branch `orchestrator/<slug>/root`. — [docs/architecture.md L465-480](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/docs/architecture.md#L465-L480)
   - `StashUncommitted` saves dirty work to `refs/ao/preserved/<session>` without touching the stash stack. `Destroy` refuses a dirty tree. — [ports/outbound.go L408-433](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/ports/outbound.go#L408-L433)
   - The runtime is PTY or ConPTY by default, with tmux as the legacy option. — [adapters/runtime/tmux/commands.go](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/adapters/runtime/tmux/commands.go)
5. **Merge back**
   - Each session has its own PR. `SCMMergeRequest{ExpectedHeadSHA}` is a CAS: the merge is refused if the head has moved. There is also an `SCMEnqueueRequest` for the GitHub merge queue. — [ports/scm_actions.go L54-75](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/ports/scm_actions.go#L54-L75)
   - Stacked PRs are recognized. There is no integration branch and no admission control.
6. **CLI driving**
   - The Agent port provides `GetLaunchCommand`, `GetPromptDeliveryStrategy`, `GetAgentHooks` and `GetRestoreCommand`. — [ports/agent.go L225-251](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/ports/agent.go#L225-L251)
   - There are about 55 adapter directories under `adapters/agent/`. A session runs in TUI mode (a PTY) or Chat mode (ACP or the Codex app protocol).
   - Claude sessions are pinned with `--session-id` at launch and continued with `--resume`. — [adapters/agent/claudecode/claudecode.go L151-160](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/adapters/agent/claudecode/claudecode.go#L151-L160)
7. **Concurrency**
   - AO has no global session cap.
   - Only one in-flight run is allowed per automation.
   - Each project has a workspace gate.
8. **Recovery**
   - `ReconcileStartupSafety` marks sessions that were still provisioning as failed, then runs a live pass and `RestoreAll`. `RestoreAll` re-creates the worktree, replays the preserved ref and relaunches. — [session_manager/manager.go L4990, L5195-5260](https://github.com/OrchestratorInc/agent-orchestrator/blob/1b492326894ca8ab54c3340e3951d5742f94eab1/backend/internal/session_manager/manager.go#L4990)

#### 1.5 paperclipai/paperclip (TypeScript, Postgres via Drizzle)
1. **Control plane**
   - `heartbeatService` is the composition root over about 20 modules. — [server/src/services/heartbeat.ts L889](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat.ts#L889)
   - The scheduler interval is `max(10000, env || 30000)` ms. — [server/src/config.ts L442-443](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/config.ts#L442-L443)
   - `tickAgentTimers` claims a due timer with an atomic `UPDATE agents SET last_heartbeat_at=now WHERE last_heartbeat_at <= dueBefore`, then enqueues a wakeup. — [heartbeat/scheduling.ts L1404-1425](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/scheduling.ts#L1404-L1425); [heartbeat/queue.ts L410-440](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/queue.ts#L410-L440)
2. **Task model**
   - Issue statuses: `backlog|todo|in_progress|in_review|done|blocked|cancelled`.
   - Run statuses: `queued|scheduled_retry|running|succeeded|interrupted|failed|cancelled|timed_out`.
   - Wakeup statuses: `queued|deferred_issue_execution|claimed|coalesced|skipped|completed|failed|cancelled`.
   — [packages/shared/src/constants.ts L198-206, L1085-1117](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/shared/src/constants.ts#L1085-L1117)
   - The issue checkout is one transactional `UPDATE ... WHERE status IN expected AND (assignee IS NULL OR ...) AND (executionRunId IS NULL OR =this run) RETURNING`. On a miss it can adopt a stale checkout or execution lock. — [server/src/services/issues.ts L12861-13090](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/issues.ts#L12861)
   - The run claim takes `FOR UPDATE` locks and checks the slots inside the transaction. — [queue.ts ~L1880-1925](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/queue.ts#L1880-L1925)
   - Transient retry delays are `[30_000, 60_000]` **[re-verified]**. — [heartbeat/retries.ts L150-161](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/retries.ts#L150-L161)
3. **Supervision, budgets and governance**
   - The controller lease is `LEGACY_CONTROLLER_LEASE_MS = 60_000`, renewed every 10 s **[re-verified]**. — [services/legacy-controller-lease.ts L17-18](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/legacy-controller-lease.ts#L17-L18)
   - Orphan proof uses pid, start time and host hash, checked with `process.kill(pid,0)`. — [heartbeat/recovery.ts L322-333, L2534-2538, L3075](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/recovery.ts#L322-L333)
   - Stall rules:
     - A run that stays queued for more than 1 h is cancelled and replaced. — [heartbeat/stalled-queued-run.ts L5-7](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/stalled-queued-run.ts#L5-L7)
     - The run-intake stall limit is 30 s. — [services/run-intake-stall-watch.ts L5](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/run-intake-stall-watch.ts#L5)
     - A task watchdog classifies a stopped subtree. — [services/task-watchdogs.ts L44, L381](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/task-watchdogs.ts#L381)
     - A run-liveness classifier reads the run output and labels it `completed|advanced|plan_only|empty_response|blocked|failed|needs_followup`. — [services/run-liveness.ts](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/run-liveness.ts)
   - Budgets:
     - Scopes are company, agent and project. The metric is billed cents. The window is a UTC calendar month or lifetime.
     - Defaults: `warnPercent` 80, `hardStopEnabled` true, unpriced usage `block`.
     - Admission control runs inside the transaction (`evaluateAdmissionInTransaction`).
     - A pause bumps `enforcementVersion`, which cancels runs that were already admitted.
     — [services/budgets.ts L357-407, L805-860](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/budgets.ts#L805-L860)
   - Org chart: `agents.reportsTo`. Approvals cover `hire_agent`, `approve_ceo_strategy`, `budget_override_required` and `request_board_approval`. — [packages/db/src/schema/agents.ts L16-50](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/db/src/schema/agents.ts#L16-L50); [constants.ts L867-872](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/shared/src/constants.ts#L867-L872)
4. **Isolation:** the strategy is `project_primary` or `git_worktree`, with worktrees at `<repo>/.paperclip/worktrees/<branch>`. The service detects base drift and tracks branch ownership. — [services/workspace-runtime.ts L188, L3540-3552](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/workspace-runtime.ts#L3540-L3552)
5. **Merge back:** the core has none. Delivery state `merged_via_pr|merged_by_ancestry|unmerged|unknown` only decides whether a workspace is safe to clean up. — [services/execution-workspaces.ts L430-438](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/execution-workspaces.ts#L430-L438)
6. **CLI driving**
   - Adapters are headless child processes: `process`, `http`, `claude_local`, `codex_local`, `gemini_local`, `opencode_local`, `pi_local`, `cursor` and others. — [constants.ts L36-52](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/shared/src/constants.ts#L36-L52)
   - `claude_local` runs `claude --print --output-format stream-json --verbose [--resume <id>]`. If the saved session is unknown, it retries without resume. — [packages/adapters/claude-local/src/server/execute.ts L881-909](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/adapters/claude-local/src/server/execute.ts#L881-L909)
   - The adapter contract is `ServerAdapterModule`. — [packages/adapter-utils/src/types.ts L508-560](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/adapter-utils/src/types.ts#L508-L560)
7. **Concurrency**
   - The per-agent `maxConcurrentRuns` defaults to `AGENT_DEFAULT_MAX_CONCURRENT_RUNS = 20` **[re-verified]**, clamped to 1..50. — [constants.ts L86](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/packages/shared/src/constants.ts#L86); [heartbeat/run-slot-admission.ts L15-28](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/run-slot-admission.ts#L15-L28)
   - Dispatch fairness: every 4th start goes to the oldest run that has waited more than 60 min. — [heartbeat/queued-run-dispatch-order.ts](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/queued-run-dispatch-order.ts)
   - Wake coalescing: a new wake for an issue that already has a run is merged into that run (`coalesced`) or deferred until the lock is released (`deferred_issue_execution`). — [queue.ts L2785, ~L4900-4960, ~L5370-5395](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/services/heartbeat/queue.ts#L2785)
8. **Recovery:** the server is stateless over Postgres.
   - Startup runs `resumeFreshQueuedRunsAtStartup` and then the orphan reap.
   - A reattach phase holds back new starts for up to 150 s until runs from the previous process are reached.
   — [server/src/index.ts L1364-1383](https://github.com/paperclipai/paperclip/blob/dadbc495b3cbdc171fddc40d09aafcc3e9206305/server/src/index.ts#L1364-L1383)

#### 1.6 stablyai/orca (TypeScript and Electron; desktop, mobile and remote runtime)
1. **Control plane**
   - The `Coordinator` uses `DEFAULT_POLL_MS = 2000` and `MAX_CONCURRENT_DEFAULT = 4` **[re-verified]**. Its phases are `decomposing|dispatching|monitoring|merging|done`. — [src/main/runtime/orchestration/coordinator/coordinator.ts L15-137](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/coordinator.ts#L27-L137)
   - Each tick runs `processMessages`, then `reblockTasksWithPendingGates`, then `dispatchReadyTasks`, then `checkConvergence`.
   - At most one worker terminal is spawned per tick. — [coordinator.ts L190-262](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/coordinator.ts#L190-L262)
2. **Task model**
   - Task statuses: `pending|ready|dispatched|completed|failed|blocked`.
   - Dispatch statuses: `pending|dispatched|completed|failed|circuit_broken`.
   — [db/orchestration-records.ts L23-44](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/orchestration-records.ts#L23-L44)
   - Worker dispatch states include `start_unknown` and `stop_unknown` for the case where the outcome is unknown after a crash. — [db/schema/create-core-tables-sql.ts L144-166](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/schema/create-core-tables-sql.ts#L144-L166)
   - `claimTaskForStart` is "the one claim every start of a Task passes, inside its caller's write transaction". Only a `ready` task can start. A retry must come from the latest settled dispatch. — [db/tasks/task-start-claim.ts L15-119](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/tasks/task-start-claim.ts#L15-L119)
   - Circuit breaker: `DISPATCH_CIRCUIT_BREAK_FAILURES = 3` **[re-verified]**. — [db/dispatch-context/dispatch-circuit-breaker.ts L1](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/db/dispatch-context/dispatch-circuit-breaker.ts#L1); [coordinator/escalation/coordinator-escalation-triage.ts L30-62](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/escalation/coordinator-escalation-triage.ts#L30-L62)
   - **Stale-base admission:** dispatch is refused when `baseDrift.behind > DISPATCH_STALE_THRESHOLD (=20)` **[re-verified]**. The task stays `ready` and the refusal does not count against the breaker. — [coordinator/dispatch/coordinator-task-dispatch.ts L74-87](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/dispatch/coordinator-task-dispatch.ts#L74-L87)
3. **Supervision**
   - The primary signal is agent hooks that POST to a loopback server. When no hooks are present, or they have been silent for 2 min, the fallback is OSC 7501 status in the PTY stream. Per-agent JSON rule files (title and text regions) cover agents without hooks. — [src/main/agent-hooks/README.md](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/agent-hooks/README.md); [src/main/runtime/agent-state-rules/](https://github.com/stablyai/orca/tree/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/agent-state-rules)
   - Status states are `working|blocked|waiting|done`. A `done` → `working` flap is suppressed with `AGENT_DONE_QUIET_MS = 1_500`. — [src/shared/agent-status/lifecycle/agent-transitions.ts L11](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/shared/agent-status/lifecycle/agent-transitions.ts#L11)
   - Worker restart and resume waits 120 s. — [workers/restart-resume/terminal-worker-restart-resume.ts L14-17](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/workers/restart-resume/terminal-worker-restart-resume.ts#L14-L17)
   - The spawn gate is a token bucket:
     - 3 concurrent automatic spawns, 1 per second, burst 3.
     - At most 8 live automatic terminals.
     - Host cap of 256 terminals.
     — [src/shared/terminal/pty/admission/spawn-admission-contract.ts L130-138](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/shared/terminal/pty/admission/spawn-admission-contract.ts#L130-L138)
4. **Isolation**
   - Worktrees are named with collision suffixes `-2` and up, at most 100 attempts. — [src/main/git/worktrees/creation/worktree-create-candidates.ts L3](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/git/worktrees/creation/worktree-create-candidates.ts#L3)
   - Before removal, a preflight check and an at-risk-files check run.
5. **Merge back**
   - The `merge_ready` message and the `merging` phase exist, but `processMessages` ignores `merge_ready`. There is no automatic merge train. — [coordinator.ts L165-188](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/runtime/orchestration/coordinator/coordinator.ts#L165-L188)
6. **CLI driving:** the coordinator types the turns into PTYs (`sendAgentTurn`). Workers report back through the `orca` CLI into a SQLite mailbox.
7. **Persistence**
   - A SQLite schema at migration v52.
   - An out-of-process PTY daemon that survives an app restart, with respawn throttled to 5 attempts in 60 s. — [src/main/daemon/launch/daemon-respawn-throttle.ts L11-12](https://github.com/stablyai/orca/blob/3569127d3bc224efa401d06517d50bfe0597efe1/src/main/daemon/launch/daemon-respawn-throttle.ts#L11-L12)

#### 1.7 BloopAI/vibe-kanban (Rust)
- **Status:** the README says "**Vibe Kanban is sunsetting.**" **[re-verified]**. The last commit was on 2026-11-15. — [README.md L19](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/README.md#L19)
1. **Control plane**
   - Trait `ContainerService`: `start_workspace`, `try_start_next_action` and `cleanup_orphan_executions`. — [crates/services/src/services/container.rs L84-1426](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/services/src/services/container.rs#L1081-L1165)
   - The local implementation is `spawn_exit_monitor`. It races the OS exit of the agent against an executor "exit signal", because some agents do not exit after a turn. — [crates/local-deployment/src/container.rs L479-812](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/local-deployment/src/container.rs#L479-L812)
2. **Task model**
   - SQLite tables: issue, workspace (formerly `task_attempts`), session, execution_process.
   - Task statuses: `Todo|InProgress|InReview|Done|Cancelled`.
   - Process statuses: `Running|Completed|Failed|Killed`.
   - Actions form a chain: setup, then coding agent, then cleanup.
   — [crates/db/migrations/20251216142123_refactor_task_attempts_to_workspaces_sessions.sql](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/db/migrations/20251216142123_refactor_task_attempts_to_workspaces_sessions.sql); [crates/executors/src/actions/mod.rs L25-38](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/executors/src/actions/mod.rs#L25-L38)
   - There is no atomic claim.
3. **Supervision**
   - Supervision is at process level only.
   - At startup, every row that is still `Running` is marked `Failed`. Nothing restarts automatically. — [services/container.rs L277-335](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/services/src/services/container.rs#L277-L335)
4. **Isolation**
   - A workspace holds one worktree per repo. Creation takes a per-path lock. — [crates/worktree-manager/src/worktree_manager.rs L16-104](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/worktree-manager/src/worktree_manager.rs#L16-L104)
   - Expiry cleanup runs every 30 min. A workspace expires after 72 h, or after 1 h if archived. — [crates/db/src/models/workspace.rs L255-306](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/db/src/models/workspace.rs#L255-L306)
5. **Merge back**
   - Direct squash-merge is refused with `BranchesDiverged` if the base branch has moved, so the user must rebase first.
   - Conflict detection covers rebase, merge, cherry-pick and revert. Resolution is manual.
   — [crates/git/src/lib.rs L575+, L1283-1307](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/git/src/lib.rs#L1283-L1307)
   - A PR monitor polls every 60 s. — [crates/services/src/services/pr_monitor.rs](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/services/src/services/pr_monitor.rs)
6. **CLI driving**
   - Executors: ClaudeCode, Amp, Gemini, Codex, Opencode, CursorAgent, QwenCode, Copilot, Droid, AcpServer.
   - Claude runs with `--output-format=stream-json --input-format=stream-json --permission-prompt-tool=stdio` and resumes with `--resume`/`--resume-session-at`.
   - Codex runs as `codex app-server` over JSON-RPC: `initialize`, `thread/start`, `thread/fork`, `turn/start`.
   - Logs are normalized into `NormalizedEntryType`.
   — [crates/executors/src/executors/mod.rs L106-361](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/executors/src/executors/mod.rs#L106-L120); [executors/claude.rs L168-376](https://github.com/BloopAI/vibe-kanban/blob/3f095f0186f6e68d67143d38b02da2238f6524d8/crates/executors/src/executors/claude.rs#L168-L191)
7. **Concurrency:** no global cap was found.

#### 1.8 google/ax (Go; "Agent Executor")
1. **Control plane**
   - An imperative gRPC server over Postgres. `task.go` says it "runs no reconcile loop" **[re-verified, comment ending at L64]**. — [internal/controller/task.go L62-65](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/internal/controller/task.go#L62-L65)
   - DESIGN.md gives the reason for not using CRDs: "Storing millions of short-lived tasks as Kubernetes CRDs pushes etcd past its comfort zone". The table entry still uses the word "reconciles". — [DESIGN.md L5, L34](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/DESIGN.md#L5)
   - Handlers: `CreateTask`, `ResumeTask`, `SuspendTask`, `DeleteTask`. — [internal/server/server.go L159-379](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/internal/server/server.go#L159-L379)
2. **Task model**
   - States: `RESUMING, RUNNING, SUSPENDING, SUSPENDED, CRASHED, DELETING, REVERTING`, plus the AX-only `QUEUED=200` (a transient resume failure that is safe to repeat). — [pkg/apis/v1alpha1/task.proto L108-132](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/pkg/apis/v1alpha1/task.proto#L108-L132)
   - Tasks are immutable after create. There is no Succeeded or Failed state. The store keeps only the fields AX owns; the live actor state is re-read from Agent Substrate on every read. — [server.go L461-663](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/internal/server/server.go#L575-L663)
3. **Supervision**
   - The runner is PID 1. It sends SIGTERM to the process group, waits 10 s, then kills. There is no restart, no heartbeat and no stall detection. — [runner/runner.go L54-55, L278-356](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/runner/runner.go#L278-L356)
   - Budgets exist only on the roadmap. — [docs/roadmap.md](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/docs/roadmap.md)
   - Postgres lease locks:
     - `pg_advisory_xact_lock`, plus a row with an expiry on the database clock.
     - `LockTTL` 30 s, renewed every TTL/3 **[re-verified]**.
     — [internal/store/postgres/lock.go L133-245](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/internal/store/postgres/lock.go#L133-L180); [store.go L44-72](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/internal/store/postgres/store.go#L44-L72)
4. **Isolation:** a gVisor actor per task, with a durable `/workspace` volume that is snapshotted on suspend. — [docs/runner.md](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/docs/runner.md)
5. **Merge back:** none.
6. **CLI driving:** no adapter layer. Any image that contains `/usr/local/bin/ax-runner` works; the task's `spec.commands` says what to run. — [docs/runner.md](https://github.com/google/ax/blob/0484e74dedd591862c3d8be87a32f1b411c6c6d4/docs/runner.md)
7. **Concurrency:** per-resource locks only. Capacity is the Substrate WorkerPool.
8. **Recovery:** the lock leases expire after about 30 s, and the state is re-derived from Substrate.

#### 1.9 omnigent-ai/omnigent (Python; a meta-harness over many CLIs)
1. **Control plane**
   - The topology is Server (FastAPI) → Host daemon (over a WebSocket) → Runner (one process per session) → harness adapters. — [omnigent/host/frames.py L241+](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/host/frames.py#L241)
   - The only scheduler is for "automations". — [omnigent/server/scheduled/dispatch_scheduler.py L158-950](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/server/scheduled/dispatch_scheduler.py#L614)
     - Poll every 15 s, lease 120 s, renew every 30 s, at most 100 startups.
     - The lease covers only the startup of a run. — [server/scheduled/config.py L11-35](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/server/scheduled/config.py#L11-L35)
2. **Task model**
   - The task is a session (a conversation). `live_status` is `idle|running|waiting|failed`.
   - There is an append-only session journal (`status, note, dispatch, dispatch_result, plan, plan_status`) with a monotonic position and idempotency keys. It is not hash-chained. — [omnigent/db/db_models.py L1918-2066](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/db/db_models.py#L1918-L2066); [docs/session-journal.md](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/docs/session-journal.md)
   - Turn recovery: `MAX_RECOVERY_ATTEMPTS = 3`, `RECOVERY_MAX_AGE_S = 86400` **[re-verified]**. A recovered turn gets the notice "[System: session resumed]". — [omnigent/session_recovery.py L11-50](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/session_recovery.py#L11-L26)
3. **Supervision**
   - Runner and host liveness TTL is 90 s (3 missed 30 s refreshes).
   - The pane reaper closes a pane after 3600 s idle. "Busy" means any of: an active turn, PTY activity, or recent human input.
   — [omnigent/terminals/pane_reaper.py L55-91](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/terminals/pane_reaper.py#L55-L91)
   - Policy builtins:
     - `cost_budget`
     - `max_tool_calls_per_session(limit=100)`
     - `detect_loop(window=10, threshold=3)`: a SHA-256 of the tool name and arguments
     - `spawn_bounds(max_dispatches_per_turn=5)`
     - `worktree_guard`
     — [omnigent/policies/builtins/safety.py L120-178](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/policies/builtins/safety.py#L120-L178); [orchestration.py L425-563](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/policies/builtins/orchestration.py#L425); [cost.py L416](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/policies/builtins/cost.py#L416)
4. **Isolation**
   - Host-side worktrees at `<parent>/<repo>-worktrees/<branch>`, with collision suffixes up to `-50`. — [omnigent/host/git_worktree.py L49, L419-510](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/host/git_worktree.py#L419-L440)
   - Process sandboxes: bubblewrap with seccomp, or seatbelt.
   - Remote sandbox providers: k8s, e2b, modal, daytona and others.
5. **Merge back:** PRs per session. There is no merge queue and no admission control.
6. **CLI driving (the most detailed adapter layer of the set)**
   - The `Executor` contract has `run_turn`, `interrupt_session` and `enqueue_session_message`, with normalized events. — [omnigent/inner/executor.py L117-363, L753-872](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/inner/executor.py#L753-L872)
   - Capability axes: `IntegrationMode {SDK_IN_PROCESS, CLI_SUBPROCESS, ACP_SUBPROCESS, NATIVE_TUI, NATIVE_SERVER}` and `Resume {NONE, WARM_REATTACH, COLD_ONLY}`. — [omnigent/harness_capabilities.py L24-100](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harness_capabilities.py#L24-L100)
   - claude-native is a tmux pane:
     - The input goes in as one bracketed paste (`load-buffer` + `paste-buffer -p`), then a separate Enter.
     - The bridge confirms that the draft has left the input box. The verify timeout is 20 s, with retries from 1 s to 8 s.
     - Failures are typed, for example `ClaudeInputBoxOccupied` and `ClaudeMessageNotAccepted`.
     — [omnigent/harnesses/claude_native/bridge.py L333-435, L4986, L5325](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harnesses/claude_native/bridge.py#L389-L435)
   - codex-native is `codex app-server` with `thread/resume` and `turn/steer`. — [omnigent/harnesses/codex_native/app_server.py L1110-1160](https://github.com/omnigent-ai/omnigent/blob/2227bc630dabbc3663180b9074f180e128a0c639/omnigent/harnesses/codex_native/app_server.py#L1110-L1160)

#### 1.10 smtg-ai/claude-squad (Go; a TUI)
1. **Control plane**
   - A bubbletea TUI with a 500 ms metadata tick and `GlobalInstanceLimit = 10` **[re-verified]**. — [app/app.go L24, L954-982](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/app/app.go#L954-L982)
   - An optional detached daemon auto-accepts prompts, polling every 1000 ms. — [daemon/daemon.go L19-88](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/daemon/daemon.go#L19-L88)
2. **Task model**
   - The only entity is an Instance (`Running|Ready|Loading|Paused`), saved in `~/.claude-squad/state.json`.
   - The write is non-atomic: `os.WriteFile`, with no temp file and no rename.
   — [config/state.go L90-106](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/config/state.go#L90-L106); [session/instance.go L18-28](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/instance.go#L18-L28)
3. **Supervision**
   - A sha256 of `tmux capture-pane` is compared with the previous hash. A change means Running; no change means Ready.
   - The tool matches fixed prompt strings per CLI, for example "No, and tell Claude what to do differently".
   — [session/tmux/tmux.go L203-267](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/tmux/tmux.go#L203-L267)
4. **Isolation**
   - A worktree under `~/.claude-squad/worktrees/`, based on the current HEAD (not on main).
   - Pause auto-commits the work, then removes the worktree and keeps the branch.
   — [session/git/worktree_ops.go L83-150](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/git/worktree_ops.go#L83-L113); [session/instance.go L423-571](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/instance.go#L423-L505)
5. **Merge back**
   - `git add .`, `commit --no-verify`, `push`. A browser then opens for the PR.
   - There is no conflict logic. — [session/git/worktree_git.go L71-122](https://github.com/smtg-ai/claude-squad/blob/070eb9387cda2be2e64aa1a32ee81be160c457a1/session/git/worktree_git.go#L71-L122)

### Inferences
- **Two supervision philosophies** appear:
  - **Event-silence timers:** Symphony's `stall_timeout_ms` measures the time since the last protocol event.
  - **Multi-signal liveness with a refusal to infer death from ambiguity:** AO ("failed probes are not proof of death", plus the mass-death breaker), orca (`*_unknown` dispatch states), Gas Town (do not judge stuck from one heartbeat store), omnigent (three busy signals before a reap).
  - The mature systems converge on the second philosophy.
- **The work item and the scheduling state are kept apart** in the better designs:
  - Gas Town stores the dispatch counters in a separate sling-context bead.
  - Paperclip stores every wake as a receipt row that is coalesced or deferred.
  - AO stores no display status.
- **Each project has exactly one fact writer:** the Symphony GenServer, the AO lifecycle manager, and the orca coordinator transaction. The fact writer is a common invariant.

### Gaps
- The gastown pack for gascity is in an external repo (`gascity-packs`) and was not read. The gascity merge path is therefore unverified.
- Paperclip `queue.ts` (5,901 lines) and gastown `witness/handlers.go` (3,577 lines) were read only in part.
- Orca's PR creation path was located but not traced.
- The ax line ranges in `task.go` are approximate, within about 3 lines.

## Q2. What does the Symphony spec require of an orchestrator, section by section?

### Takeaway
SPEC.md (Draft v1, 2,312 lines) defines a polling daemon:
- One authoritative in-memory state.
- An issue tracker treated as a read-only scheduling source.
- One sanitized workspace directory per issue.
- Codex app-server sessions with multi-turn continuation.
- Exponential retry, stall kill and state-driven reconciliation.
- No durable database. Merging and ticket writes are left to the agent and its tools.

### Cited Findings
- **Header and normative language:** "Status: Draft v1 (language-agnostic)". The keywords follow RFC 2119. "Implementation-defined" behavior MUST be documented. — [SPEC L1-14](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1-L14)
- **§1 Problem statement**
  - Symphony is "a scheduler/runner and tracker reader".
  - Ticket writes are done by the agent through provider tools.
  - A successful run may end at a handoff state such as `Human Review`.
  — [SPEC L16-44](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L16-L44)
- **§2 Goals and non-goals**
  - Goals: bounded-concurrency polling, a single authoritative state, deterministic preserved workspaces, stopping runs that became ineligible, exponential backoff, a repo-owned WORKFLOW.md, structured logs, and restart recovery "without requiring a persistent database".
  - Non-goals: a rich UI, a multi-tenant system, a general workflow engine, and mandated sandboxing.
  — [SPEC L46-69](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L46-L69)
- **§3 System overview**
  - Eight components: Workflow Loader, Config Layer, Issue Tracker Adapter, Orchestrator, Workspace Manager, Agent Runner, Status Surface (optional), Logging.
  - Six layers: Policy, Configuration, Coordination, Execution, Integration, Observability.
  - Host tracker secrets SHOULD NOT reach the agent child process.
  — [SPEC L71-150](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L71-L150)
- **§4 Domain model**
  - Issue: `id` (opaque), `identifier`, `state`, `priority`, `labels` (lowercase), `blocked_by`, and a required `dispatchable` boolean derived by the adapter.
  - Run Attempt: `attempt` is null on the first run.
  - Live Session: `session_id = <thread_id>-<turn_id>`, token counters, `turn_count`.
  - Retry Entry: `due_at_ms` on the monotonic clock.
  - Runtime State: `running`, `claimed`, `retry_attempts`, `completed` (bookkeeping only), `codex_totals`, `codex_rate_limits`.
  - Workspace key: characters outside `[A-Za-z0-9._-]` become `_`. If sanitization changes the identifier, a hash suffix of at least 64 bits is added.
  — [SPEC L152-317](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L152-L317)
- **§5 Workflow contract (WORKFLOW.md)**
  - Front matter keys: `tracker`, `polling`, `workspace`, `hooks`, `agent`, `codex`. Unknown keys are ignored.
  - Defaults:
    - `polling.interval_ms` 30000
    - `hooks.timeout_ms` 60000
    - `agent.max_concurrent_agents` 10, `agent.max_turns` 20, `agent.max_retry_backoff_ms` 300000
    - `codex.command` `codex app-server`
    - `turn_timeout_ms` 3600000, `read_timeout_ms` 5000, `stall_timeout_ms` 300000 (a value ≤ 0 disables stall detection)
  - Hook semantics: a failure in `after_create` or `before_run` is fatal. A failure in `after_run` or `before_remove` is logged and ignored.
  - The prompt is rendered by a strict Liquid-compatible engine: an unknown variable or filter MUST fail.
  — [SPEC L318-531](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L355-L531)
- **§6 Configuration**
  - Resolution order: path, YAML, defaults, `$VAR`, coerce.
  - Environment variables do not override YAML globally.
  - Dynamic reload is REQUIRED. An invalid reload keeps the last known good config.
  - Per-tick preflight: on failure, skip dispatch but keep reconciling.
  — [SPEC L533-633](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L533-L633)
- **§7 State machine**
  - Claim states: `Unclaimed`, `Claimed`, `Running`, `RetryQueued`, `Released`.
  - Run phases: `PreparingWorkspace` … `Succeeded`, `Failed`, `TimedOut`, `Stalled`, `CanceledByReconciliation`.
  - After a normal worker exit, a continuation retry is scheduled after about 1 s.
  - "claimed and running checks are REQUIRED before launching any worker". Reconciliation runs before dispatch on every tick.
  — [SPEC L635-731](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L635-L731)
- **§8 Polling, scheduling and reconciliation**
  - Tick order: reconcile, validate, fetch, sort, dispatch, notify.
  - Eligibility: the issue is active and not terminal, `dispatchable`, has the required labels, is not running or claimed, and global and per-state slots are free.
  - Sort order: priority 1..4 first, then oldest `created_at`, then identifier.
  - Backoff:
    - Continuation: 1000 ms.
    - Failure: `min(10000 * 2^(attempt-1), max_retry_backoff_ms)`.
  - Stall check: `elapsed > stall_timeout_ms`, then kill and retry.
  - Reconciliation by tracker state:
    - Terminal state: kill the run and clean the workspace.
    - Non-active or unroutable: kill the run but keep the workspace.
    - Refresh failure: keep the workers running.
  - At startup, the workspaces of terminal issues are removed.
  — [SPEC L733-849](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L733-L849)
- **§9 Workspaces**
  - A workspace is reused across runs and is not deleted after success.
  - VCS population is implementation-defined (hooks).
  - Three invariants: cwd equals the workspace path; the path stays inside the root; the key is sanitized.
  — [SPEC L851-948](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L851-L948)
- **§10 Agent runner protocol**
  - The Codex app-server protocol is the source of truth for the wire format.
  - Launch is `bash -lc <codex.command>` in the workspace, with a 10 MB max line.
  - Continuation turns use the same thread and send only continuation guidance.
  - Emitted events include `session_started`, `turn_completed`, `turn_failed`, `turn_input_required`, `approval_auto_approved` and `unsupported_tool_call`.
  - Approval and input requests "MUST NOT leave a run stalled indefinitely".
  - An unsupported tool call returns a failure and the session continues.
  - Provider tools run host-side and never expose the raw token.
  - Error categories: `codex_not_found`, `turn_timeout`, `port_exit` and others.
  — [SPEC L950-1177](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L950-L1177)
- **§11 Tracker contract**
  - Only two REQUIRED reads: `fetch_issues_by_states` and `fetch_issues_by_ids`.
  - An ID refresh MUST fail rather than silently drop a malformed record, because omission means "no longer visible".
  - The orchestrator MUST NOT branch on provider semantics.
  - Error categories: `tracker_request`, `tracker_status`, `tracker_rate_limited` and others.
  — [SPEC L1179-1322](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1179-L1322)
- **§12 Prompt construction**
  - Inputs are `issue` and `attempt`.
  - `attempt` does not tell a continuation from a failure retry. A `retry_kind` field is optional.
  - A render failure fails the attempt.
  — [SPEC L1324-1357](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1324-L1357)
- **§13 Observability**
  - Logs carry `issue_id`, `issue_identifier` and `session_id`.
  - The snapshot interface is optional.
  - Token accounting prefers absolute thread totals and tracks deltas against the last report.
  - The HTTP extension (`/`, `/api/v1/*`) "MUST NOT become REQUIRED for orchestrator correctness".
  — [SPEC L1359-1632](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1419-L1500)
- **§14 Failure model:** five failure classes (workflow and config, workspace, agent session, tracker, observability), each with its recovery behavior. Restart restores no timers and no sessions. — [SPEC L1634-1717](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1634-L1717)
- **§15 Security**
  - Each implementation declares its own trust boundary.
  - Mandatory filesystem rules.
  - `$VAR` secrets that are never logged.
  - Hooks are fully trusted and MUST have timeouts.
  - Hardening guidance: tighter sandbox, container or VM, filtered issue sources, narrowed tools.
  — [SPEC L1719-1797](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1719-L1797)
- **§16 Reference algorithms:** pseudocode for startup, tick, reconcile, dispatch, worker attempt, worker exit and retry timer. On a retry timer the issue is re-fetched by ID: if it is gone, the claim is released; if it is ineligible, the claim is released; if no slot is free, the retry is requeued with "no available orchestrator slots". — [SPEC L1799-2047](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L1995-L2047)
- **§17 Test matrix**
  - Core conformance tests for parsing, workspaces, the tracker, orchestration, the app-server client, observability and the CLI.
  - A skipped real-integration test "SHOULD be reported as skipped, not silently treated as passed".
  — [SPEC L2049-2202](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L2049-L2202)
- **§18 Definition of done**
  - Eighteen REQUIRED items.
  - TODOs that are still open: "Persist retry queue and session metadata across process restarts".
  — [SPEC L2204-2250](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L2204-L2250)
- **Appendix A (SSH workers)**
  - One central orchestrator. The app-server runs over SSH stdio, with a per-host cap.
  - When all hosts are full, dispatch "SHOULD wait rather than silently falling back".
  - A rerun after a side effect is a new attempt, not an invisible failover.
  — [SPEC L2252-2312](https://github.com/openai/symphony/blob/be10a1b79df723d6d7612b5651c8522704dafb2e/SPEC.md#L2252-L2312)
- **Context from OpenAI**
  - Announced 2026-04-27.
  - The team had Codex generate TypeScript, Go, Rust, Java and Python implementations to find ambiguities in the spec.
  - Some teams saw landed PRs rise by about 500% in the first three weeks.
  - Before Symphony, engineers managed about 3–5 interactive sessions.
  - Source: [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony). The page was read through a summarizing fetch tool, so verify the exact wording before quoting.
  - A Chinese-language version reportedly says "sixfold". **[search summary only]**

### Inferences
- The spec puts every judgment-heavy step (merging, ticket transitions, conflict resolution) in the prompt (WORKFLOW.md and skills). The orchestrator stays deterministic.
- For evolve-loop, the useful split is a small deterministic scheduler, a "dispatchable" bit that the adapter owns, and policy that is versioned in the repo.
- Symphony does not persist the retry queue. evolve-loop does persist through its ledger, which already goes beyond the spec. Symphony itself lists this persistence as a TODO.
- The reference implementation goes beyond the spec with a `blocked` state for input-required or approval-required runs. The state is not retried and is re-checked against the tracker each tick. This is a concrete pattern for "operator-needed" lanes.

### Gaps
- §13.3–13.4 and the full §13.7 REST endpoint list were not read in full. Only the headings and §13.5–13.7 enablement were read.

## Q3. How do Gas Town and beads model work items and the merge queue?

### Takeaway
- **Beads** is a Dolt-backed issue graph with:
  - hash IDs;
  - a persisted `is_blocked` flag that drives `bd ready`;
  - a compare-and-swap claim with a 5-minute lease and a heartbeat;
  - a `row_lock` cell that forces Dolt merge conflicts so a reclaim cannot overwrite a concurrent close.
- **Gas Town** models everything as beads: work, MRs, agents, mail and convoys. Its per-rig Refinery runs:
  - a merge queue derived from MR beads;
  - Bors-style batching (at most 5, 30 s wait) with bisection;
  - parallel gates;
  - a bead-backed merge slot that serializes pushes;
  - conflicts sent back to a polecat as new tasks (5 retries, then the Mayor).

### Cited Findings
- **Beads storage**
  - Dolt, embedded or server. `.beads/issues.jsonl` is export only, and sync goes over `refs/dolt/data` on the git remote. — [docs/core-concepts/sync-concepts.md](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/docs/core-concepts/sync-concepts.md); [docs/architecture/dolt.md](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/docs/architecture/dolt.md)
  - IDs are `<prefix>-<base36>` from a sha256 of `title|description|creator|timestampNanos|nonce`. The length adapts from 3 to 8. Hierarchical IDs look like `bd-a3f8e9.1`. — [internal/idgen/hash.go L54-95](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/idgen/hash.go#L54-L95)
- **Beads schema**
  - Statuses: `open, in_progress, blocked, deferred, closed, pinned, hooked`, plus custom statuses with categories.
  - Types include `message`, `molecule`, `gate` and `event`.
  - Lease fields: `lease_expires_at`, `heartbeat_at`.
  - Also `defer_until`, `close_reason`, `closed_by_session`.
  — [internal/types/types.go L20-140, L607-615, L809-827](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/types/types.go#L607-L615)
  - Dependency types include `blocks`, `parent-child`, `conditional-blocks`, `waits-for` (fan-out gate), `discovered-from`, `tracks`, `supersedes` and `validates`. — [types.go L1473-1503](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/types/types.go#L1473-L1503)
- **Ready computation:** one shared SQL builder. It keeps open or active issues that are not pinned, not blocked (using the persisted `is_blocked`), not ephemeral, past their `defer_until`, and not under a deferred parent. — [internal/storage/sqlbuild/ready.go L241-300](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/sqlbuild/ready.go#L241-L300)
- **Atomic claim**
  - `ClaimIssueInTx` is a CAS. It sets the assignee to the actor and the status to `in_progress` only if the status is claimable and the assignee is empty, equal to the actor, or in the pool alias. Otherwise it returns `ErrAlreadyClaimed` **[re-verified]**. — [internal/storage/issueops/claim.go L25-130](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/issueops/claim.go#L25-L130)
  - `bd ready --claim` selects and claims in one step and skips rows that a racing claimer already took. — [issueops/readyclaimer.go](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/issueops/readyclaimer.go)
- **Lease**
  - `DefaultLeaseTTL = 5 * time.Minute` **[re-verified]**. `Heartbeat` extends the lease. `LeaseReclaimer` / `bd reclaim` reverts issues whose lease has expired.
  - Every mutation of status or ownership rewrites a random `row_lock` cell, which forces a Dolt cell conflict so a reclaim cannot silently overwrite a concurrent close.
  — [internal/storage/issueops/lease.go L21-70](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/issueops/lease.go#L21-L70)
- **Molecules, wisps, formulas, gates**
  - A molecule is an epic whose children flow through `bd ready`. `bd cook` turns a formula into a proto, and `bd mol pour` instantiates it. — [docs/workflows/molecules.md](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/docs/workflows/molecules.md)
  - Wisps are ephemeral molecules in separate tables, with TTL classes from 6 h to 7 d. — [docs/workflows/wisps.md](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/docs/workflows/wisps.md); [types.go L968-990](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/types/types.go#L968-L990)
  - Gates are `await_type` human, timer, `gh:run`, `gh:pr` or bead, and are closed by `bd gate check`. — [docs/workflows/gates.md](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/docs/workflows/gates.md)
  - The compactor summarizes closed issues with an LLM. — [internal/compact/compactor.go](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/compact/compactor.go)
- **Gas Town work model**
  - Two-level Dolt databases (town `hq-*` and per-rig prefixes) on port 3307, with `routes.jsonl` mapping prefixes to rigs. — [docs/design/architecture.md L5-30, L148-204](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/architecture.md#L148-L204)
  - The "hook" is the work assigned to an agent bead (`hook_bead`). GUPP: "if you have work on your hook, you run it". — [docs/concepts/propulsion-principle.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/concepts/propulsion-principle.md)
  - Convoys (`hq-cv-*` beads with `tracks` dependencies) close automatically when every tracked issue has closed. — [docs/concepts/convoy.md](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/concepts/convoy.md)
- **Refinery merge queue**
  - The queue is derived from MR beads: `ListReadyMRs`, `ListBlockedMRs`, `ListQueueAnomalies`. — [internal/refinery/engineer.go L2073-2234](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L2073-L2234)
  - MR phases are `ready, claimed, preparing, prepared, merging, merged, rejected, failed`, with an explicit `ValidPhaseTransitions` map. — [internal/refinery/types.go L56-108](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/types.go#L56-L108)
  - `ClaimMR` sets the assignee only; it is not a CAS. `DefaultStaleClaimTimeout = 30 * time.Minute` **[re-verified]**. — [engineer.go L41, L2322-2338](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L2322-L2338)
  - Config defaults **[re-verified]**:
    - `OnConflict: "assign_back"`
    - `GatesParallel: true`
    - `RetryFlakyTests: 1`
    - `PollInterval: 30s`
    - `MaxConcurrent: 1`
    - stale-claim warning at 2 h, critical at 6 h
    - `MaxRetryCount: 5`
    - `AutoPush: true`
    — [engineer.go L183-200](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L183-L200)
  - Batch and bisect, with `MaxBatchSize: 5`, `BatchWaitTime: 30s`, `RetryBatchOnFlaky: true` **[re-verified]**:
    - `AssembleBatch`, then `BuildRebaseStack`; MRs that conflict are split out.
    - `ProcessBatch` tests the tip, then `fastForwardBatch`.
    - On failure, `bisectBatch` and `bisectRight` find the culprit.
    — [internal/refinery/batch.go L11-35, L58-553](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/batch.go#L11-L35)
  - Doc drift: architecture.md says these phases are "in progress/blocked", but the code is present. — [docs/design/architecture.md L227-237](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/docs/design/architecture.md#L227-L237)
  - The push is serialized through a "merge slot" bead: `acquireMainPushSlot` with a unique holder and backoff from 500 ms to 10 s. — [engineer.go L1030-1080](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L1030-L1080); [beads internal/storage/merge_slot.go](https://github.com/gastownhall/beads/blob/7f182234705efd21ca86d24638b50880479a4e76/internal/storage/merge_slot.go)
  - Conflict handling:
    - `createConflictResolutionTaskForMR` makes a task bead for a polecat (formula `mol-polecat-conflict-resolve`). It increments `retry_count` and escalates to the Mayor after `MaxRetryCount`.
    - Mergeability is re-checked before the merge (`recheckMRStillMergeable`).
    - There is a post-merge proof (`verifyMRInfoPostMergeProof`).
    — [engineer.go L899-1909, L1538](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L1769)
  - After a merge, `postMergeConvoyCheck` runs. — [engineer.go L2346-2400](https://github.com/gastownhall/gastown/blob/94cc82289d2ead275a62e1db4ef1d4ada4a1f98e/internal/refinery/engineer.go#L2346-L2400)
- **Author context**
  - Yegge calls Beads the secret sauce that makes Gas Town and Gas City possible. He also says Beads "is completely unaware of Gas Town". — [Medium, "Gas Town: from clown show to v1.0"](https://steve-yegge.medium.com/gas-town-from-clown-show-to-v1-0-c239d9a407ec) **[search summary only; the page returned HTTP 403]**
  - A critique reports that Yegge started with batches of ten and bisection on failure, and saw the merge queue grow past 100 and then to 166 entries. It argues that a merge queue "keeps main buildable, it does not keep main good". — [julien.danjou.info](https://julien.danjou.info/blog/steve-yegge-deleted-the-wrong-thing) **[search summary only]**
  - Note: the code default is a batch size of 5, not 10.

### Inferences
- The Refinery is the closest open-source analogue to evolve-loop's merge train. The useful differences:
  - The queue is derived from ledger rows, not held in memory.
  - Batches are rebased as a stack, tested at the tip, and bisected on failure.
  - Pushes are serialized through a ledger-backed slot.
  - A conflict becomes a new routed work item with a retry cap, not an in-place fix.
- The beads claim (a CAS on status and assignee, a lease separate from the history, a heartbeat, a reclaimer) maps directly onto the evolve-loop inbox claim.
- The `row_lock` trick is specific to Dolt. In a hash-chained ledger, the equivalent is to require that a reclaim and a close refer to the same prior record hash.

### Gaps
- The Refinery patrol formula text (`mol-refinery-patrol`) and `refinery/safety_stop.go` were not read.
- The Yegge Medium posts could not be fetched (HTTP 403), so the author's intent is known only from search summaries.

## Q4. What star counts does the GitHub API report today?

### Takeaway
These are the counts from `api.github.com/repos/OWNER/REPO` on 2026-11-27, with the commit each permalink in these notes is pinned to.

### Cited Findings
| Repository | Stars | Language | Default branch HEAD (pinned) | HEAD date |
|---|---|---|---|---|
| stablyai/orca | 140,663 | TypeScript | 3569127d3bc2 | 2026-11-27 |
| paperclipai/paperclip | 117,410 | TypeScript | dadbc495b3cb (master) | 2026-11-26 |
| gastownhall/beads | 29,133 | Go | 7f182234705e | 2026-11-27 |
| BloopAI/vibe-kanban | 28,832 | Rust | 3f095f0186f6 | 2026-11-15 |
| openai/symphony | 28,178 | Elixir | be10a1b79df7 | 2026-09-15 |
| gastownhall/gastown | 18,913 | Go | 94cc82289d2e | 2026-11-12 |
| OrchestratorInc/agent-orchestrator | 15,192 | TypeScript (repo metadata; current backend is Go) | 1b492326894c | 2026-11-26 |
| google/ax | 14,910 | Go | 0484e74dedd5 | 2026-11-26 |
| omnigent-ai/omnigent | 11,581 | Python | 2227bc630dab | 2026-11-27 |
| smtg-ai/claude-squad | 8,873 | Go | 070eb9387cda | 2026-11-13 |
| gastownhall/gascity | 1,591 | Go | 79853e03cb4a | 2026-11-27 |

Sources (API endpoints; the full SHAs are in the permalinks above):
- [orca](https://api.github.com/repos/stablyai/orca)
- [paperclip](https://api.github.com/repos/paperclipai/paperclip)
- [beads](https://api.github.com/repos/gastownhall/beads)
- [vibe-kanban](https://api.github.com/repos/BloopAI/vibe-kanban)
- [symphony](https://api.github.com/repos/openai/symphony)
- [gastown](https://api.github.com/repos/gastownhall/gastown)
- [agent-orchestrator](https://api.github.com/repos/OrchestratorInc/agent-orchestrator)
- [ax](https://api.github.com/repos/google/ax)
- [omnigent](https://api.github.com/repos/omnigent-ai/omnigent)
- [claude-squad](https://api.github.com/repos/smtg-ai/claude-squad)
- [gascity](https://api.github.com/repos/gastownhall/gascity)

Symphony had "over 15K" stars on 2026-04-23. — [OpenAI blog](https://openai.com/index/open-source-codex-orchestration-symphony)

### Inferences
- Symphony's last push was on 2026-09-15, which matches OpenAI's "not maintained as a product" stance.
- vibe-kanban is sunsetting.
- The stars do not track architectural depth. gascity (1.6k stars) has one of the most complete reconcilers.

### Gaps
- None. The counts change daily.

## Q5. Comparison and the ideas most relevant to evolve-loop's wave, inbox, admission and merge train

### Takeaway
No project combines all four of: a bounded parallel wave, an atomically claimed inbox, conflict admission, and a serialized merge train to an integration branch.
- Gas Town (refinery and beads) comes closest on the merge train and the claim.
- Orca comes closest on admission and its circuit breaker.
- AO and paperclip come closest on crash-safe supervision and the single fact writer.
- Symphony is the cleanest spec for the scheduler core.

### Cited Findings (comparison table; each cell is backed by the Q1 and Q3 citations)
| Project | Control loop (path) | Work ledger and claim | Stall and supervision | Isolation | Merge back | CLI driving | Concurrency default | Crash recovery |
|---|---|---|---|---|---|---|---|---|
| Symphony | GenServer tick, `elixir/lib/symphony_elixir/orchestrator.ex` | Tracker issue; claim in memory (MapSet); retry timers | Event-silence stall 5 min; `blocked` for input-required | Directory per issue (hook clones) | Agent runs `land` skill and squash-merges its PR | Codex app-server JSON-RPC | 10 global, per-state caps | None; re-poll tracker |
| Gas Town | Daemon heartbeat, `internal/daemon/daemon.go` (3 min) | beads; hook; sling-context bead; breaker 3 | Heartbeat files (3 min stale); GUPP 30 min; Witness zombies; Deacon/Boot | Worktree per polecat | **Refinery**: batch 5 + bisect, merge slot, conflict → task | tmux nudge + hooks + `gt prime` | `max_polecats`; refinery 1 | Dolt + "hook persists" |
| Gas City | `CityRuntime.run`/`tick`, `cmd/gc/city_runtime.go` (30 s) | beads; `gc hook --claim`; work ladder CAS | Restart quarantine 5/1 h; claims-stall 3 min | Transactional worktree owner | Formula direct-commit + rebase retry 3 | `runtime.Provider` (tmux/exec/ACP/k8s) | Pool min/max + `scale_check` | Beads + events.jsonl; re-create |
| beads | (library/CLI) | Dolt, CAS claim, 5 min lease, heartbeat, reclaim | Lease expiry | n/a | merge-slot primitive | n/a | n/a | Dolt history |
| agent-orchestrator | Observers + LCM, `backend/internal/lifecycle/manager.go` | SQLite sessions with revision CAS; automation lease 2 min | Probe dead + 60 s no activity; mass-death breaker | Worktree + preserved ref | PR per session; head-SHA CAS merge; GitHub merge queue | Ports + ~55 adapters; PTY/tmux or ACP/Codex | No global cap | Startup safety reconcile + RestoreAll |
| paperclip | `heartbeatService`, `server/src/services/heartbeat/` (30 s) | Postgres; issue checkout CAS; wake receipts coalesce/defer | Controller lease 60 s; pid+host proof; liveness classifier | Worktree option | None in core | Headless `claude --print stream-json`, http, process | 20 per agent | Stateless; reattach phase 150 s |
| orca | `Coordinator`, `src/main/runtime/orchestration/coordinator/coordinator.ts` (2 s) | SQLite tasks/dispatches; `claimTaskForStart` | Hooks + OSC 7501 + rule files; breaker 3; `*_unknown` | Worktree (suffix ≤100) | `merge_ready` ignored; no train | PTY turns + `orca` CLI mailbox | 4; spawn gate 3/s | PTY daemon survives; resume 120 s |
| vibe-kanban (sunsetting) | `ContainerService`, `crates/local-deployment/src/container.rs` | SQLite workspace/session/process; no claim | Exit monitor only | Worktree per repo; 72 h expiry | Squash merge refused if base moved; PR monitor | stream-json / app-server / ACP | None | Running → Failed at boot |
| google/ax | None (imperative gRPC), `internal/server/server.go` | Postgres specs; lease locks 30 s | None (runner PID 1) | gVisor actor + snapshot | None | Any image + `ax-runner` | Substrate pool | Lease expiry; re-derive |
| omnigent | Server/host/runner; automations scheduler | Sessions + append-only journal; startup lease 120 s | TTL 90 s; pane reaper 1 h; policies | Worktree + bwrap/seatbelt/remote | PRs | Executor contract; tmux paste + verify; app-server | `spawn_bounds` 5 per turn | Turn recovery ×3 |
| claude-squad | TUI tick 500 ms, `app/app.go` | `state.json` (non-atomic) | Pane-hash diff + prompt strings | Worktree off HEAD | Push + browser PR | tmux send-keys | 10 instances | tmux survives; re-attach |

### Inferences (ideas for evolve-loop; these are the researcher's synthesis, not claims made by the projects)
1. **Wave admission**
   - Adopt orca's stale-base refusal. If a lane's base is more than N commits behind the integration branch, refuse dispatch. Keep the item `ready` and do not charge it a failure.
   - Add a per-item dispatch circuit breaker at 3 failures (orca, Gas Town). Store the counter in a scheduling record that is separate from the inbox item, like the Gas Town sling-context bead.
2. **Inbox claim**
   - Model the claim on beads: a CAS on (status, owner), a lease kept outside the history (5 min plus heartbeat), and an explicit reclaimer.
   - Bind a close to the lease holder so a reclaim cannot overwrite a concurrent close. In a hash-chained ledger, require the close and the reclaim to cite the same prior entry hash (the analogue of the beads `row_lock`).
   - For startup-only leases, AO's automation claim (`spawning` + `lease_expires_at` + `NOT EXISTS` active sibling) and omnigent's (lease 120 s, renewal at lease/4) are compact templates.
3. **Merge train**
   - Consider the Refinery shape: build the queue from ledger rows, batch at most 5, rebase as a stack, test the tip, then fast-forward.
   - On a red result, bisect.
   - Serialize the push through a ledger-held slot.
   - Turn a conflict into a new routed inbox item, capped at 5 retries, then escalate.
   - Add AO's `ExpectedHeadSHA` CAS on the final merge.
4. **Stall observer**
   - Combine three signals, as AO, Gas Town and omnigent do:
     - protocol or hook events (silence timer, Symphony default 5 min);
     - a self-reported heartbeat file (Gas Town, 3 min stale);
     - a runtime probe (tmux alive).
   - Never declare death on an ambiguous probe.
   - Add a mass-death breaker. If at least 50% of the lanes look dead in one pass, treat it as an infrastructure fault and do not reap.
   - Fence probes by launch ID.
5. **Operator-needed state:** park a lane that is waiting for input or approval as `blocked`, and do not retry it (Symphony implementation). Refuse automated pane writes into a blocked lane (AO `sessionguard`).
6. **tmux delivery**
   - Use omnigent's claude-native pattern: bracketed paste, then a separate Enter, then confirm the draft has left the input box, with backoff retries and typed failures.
   - This is more robust than plain `send-keys`, and it removes a class of "prompt never submitted" stalls.
7. **Spawn pacing:** start at most one lane per tick (orca), or use a token bucket (orca spawn gate 3/s, burst 3). Apply a pressure gate (CPU, memory) only to workers, never to supervisors (Gas Town).
8. **Restart semantics:** use `*_unknown` states rather than collapsing "can't tell" into "dead" (orca). At boot, mark lanes that were still provisioning as failed, then restore the lanes that have a shutdown marker (AO).
9. **Cost and safety policies:** paperclip's in-transaction budget admission with versioned cancellation, and omnigent's `detect_loop` (a hash of the tool call, repeated 3 times in a window of 10), are cheap additions at the lane level.

### Gaps
- None of the eleven projects has a hash-chained ledger. Omnigent's journal is append-only with idempotency keys, and Gas City uses `events.jsonl` with monotonic sequence numbers. Neither has hash chaining, so there is no external design to compare evolve-loop's ledger with.
- None documents measured merge-train throughput or false-stall rates in its repository. Only anecdotes exist (the critique's report of a queue past 166 entries, search summary only).
