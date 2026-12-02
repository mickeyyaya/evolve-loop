# How multi-agent coding harnesses run parallel agents and handle conflicts (as of Nov 2026)

Scope note: facts below come from vendor docs, vendor engineering posts, GitHub READMEs and arXiv papers fetched on 2026-11-27. Where I relied on a search-engine summary rather than a fetched primary page, the bullet says "(search summary)". Where a vendor does not document something, the bullet says so.

## Q1. How does each harness run parallel agents? (isolation unit, max parallelism, conflict handling, merge path)

### Takeaway
Nearly every harness has the same shape: one isolated workspace per task (a git worktree locally, or a VM or container in the cloud), one branch or PR per task, and conflict handling left to merge time, usually by a human reviewing a PR. Almost none document a pre-write conflict check like evolve-loop's admission step. Documented caps are per-user or per-plan concurrency quotas, such as Jules at 3/15/60 concurrent tasks or Cursor's 25 retained worktrees. They are not about conflict safety.

### Cited Findings

**Claude Code: worktrees, subagents, background sessions**
- `claude --worktree <name>` makes a worktree under `.claude/worktrees/<name>/` on a new branch `worktree-<name>`. Running it again under another name starts a second isolated session — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)
- Subagents can run in their own worktrees "so parallel edits don't conflict", either when asked or through `isolation: worktree` in the subagent frontmatter. Subagent worktrees branch from the default branch unless `worktree.baseRef` is `"head"` — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)
- Isolation is enforced. An isolated session (and its subagents) is blocked from Edit/Write on main-checkout paths, from Bash whose cwd resolves to the main checkout, and from git redirects (`git -C`, `GIT_DIR`, etc.) into the main checkout. The docs say these checks do not track arbitrary shell writes such as `cp` — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)
- Worktrees share the repo's `.git` directory. With the sandbox on, `git commit` fails with an `index.lock` error if `claude` is run from a subdirectory of the worktree — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)
- **Garbage collection runs while agents are live; there is no boundary.** Claude Code takes a `git worktree lock` on each agent worktree so "concurrent cleanup can't remove it during the agent's first run", and backgrounded sessions hold the same lock while they run. A periodic sweep removes subagent and background-session worktrees older than `cleanupPeriodDays`. It skips worktrees that still hold changed or untracked files or unpushed commits, and it releases locks whose owning process has exited — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)
- Merge path: no automatic merge into main is documented. Worktrees with changes are kept for the user, and `/batch` subagents each publish their change as a pull request, or report what they published when they cannot open one — [Claude Code docs: worktrees](https://code.claude.com/docs/en/worktrees)

**Claude Code: agent teams (experimental, off by default)**
- One lead session plus teammates, each a separate Claude Code instance with its own context. They coordinate through a shared task list and file-based mailboxes (`~/.claude/teams/{team}/inboxes/{agent}.json`). Tasks are pending, in progress or completed, can depend on other tasks, and show as blocked until those finish — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- "Task claiming uses file locking to prevent race conditions when multiple teammates try to claim the same task simultaneously." Teammates self-claim the next unassigned, unblocked task after finishing one. Dependents unblock automatically when a dependency completes — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- Conflict handling is guidance only: "Two teammates editing the same file leads to overwrites. Break the work so each teammate owns a different set of files." Teams are not recommended for "same-file edits, or work with many dependencies" — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- Max parallelism: "There's no hard limit on the number of teammates." The docs recommend starting with 3–5 teammates and 5–6 tasks per teammate — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- Limits: one team per session; no nested teams; the lead is fixed; in-process teammates cannot run background subagents; "task status can lag" and so block dependents — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- Quality gates are hooks. `TaskCreated` and `TaskCompleted` can exit 2 to block a task, and `TeammateIdle` can keep a teammate working — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)

**OpenAI Codex (cloud)**
- Each task has its own workspace, and published environments keep "each task's working state separate". Results come back for review: "Inspect changed files and check results, request follow-up changes, and commit or open a pull request when you're ready" — [Codex cloud docs](https://learn.chatgpt.com/docs/cloud)
- Not documented on the current page: concurrency limit, best-of-N count, conflict handling. The developers.openai.com/codex/cloud URL now redirects to learn.chatgpt.com — [Codex cloud docs](https://learn.chatgpt.com/docs/cloud)

**Cursor (Agents Window, worktrees, best-of-n)**
- The isolation unit is a git worktree: "Each task gets its own files, dependencies, and changes while your main checkout stays untouched." Setup runs from `.cursor/worktrees.json` — [Cursor docs: worktrees](https://cursor.com/docs/configuration/worktrees)
- The retained-worktree cap defaults to 25 per machine, shared across workspaces (`cursor.worktreeMaxCount`). Cleanup runs on an interval (`cursor.worktreeCleanupIntervalHours`), and creating a worktree past the cap triggers an immediate cleanup (Cursor 3.5+). No cap on parallel agents is documented — [Cursor docs: worktrees](https://cursor.com/docs/configuration/worktrees)
- Merge path: commit or open a PR from the worktree, or run `/apply-worktree` into the main checkout. `/best-of-n` runs one task across several models, each in its own worktree, and "compares runs only"; the user picks a winner. Conflict resolution is not documented — [Cursor docs: worktrees](https://cursor.com/docs/configuration/worktrees)

**GitHub Copilot coding agent**
- Environments are "a cloud sandbox, a GitHub Actions runner, or a remote custom environment". Actions-based sessions work in a single repository and have a hard 59-minute limit. Cloud-sandbox sessions can span repositories — [GitHub docs: about coding agent](https://docs.github.com/en/copilot/concepts/agents/coding-agent/about-coding-agent)
- "Copilot can only work on one branch at a time and can open one pull request per task." The docs do not say whether several tasks can run at once — [GitHub docs](https://docs.github.com/en/copilot/concepts/agents/coding-agent/about-coding-agent)
- Conflicts are handled after the fact by "Agent Merge", which "works on the blockers you select: failed GitHub Actions workflows, merge conflicts, or both" on an existing PR. Conflicts between parallel tasks are not covered — [GitHub docs](https://docs.github.com/en/copilot/concepts/agents/coding-agent/about-coding-agent)

**Google Jules**
- Concurrency caps by plan: Free 3 concurrent / 15 per day, AI Pro 15 / 100, AI Ultra 60 / 300, on a rolling 24 h window. At the cap, the new-task button is disabled — [Jules limits](https://jules.google/docs/usage-limits/) (search summary of the official page)
- Older figures, now superseded: 5 concurrent and 60 per day (changelog of 2025-05-30), and 2 concurrent at launch — [Jules changelog](https://jules.google/docs/changelog/2025-05-30) (search summary)
- Each task runs in its own cloud VM. The VM disk was raised to 20 GB in Aug 2025 — [Jules changelog](https://jules.google/docs/changelog) (search summary). I did not find documentation of conflict handling between Jules tasks.

**Devin (Cognition)**
- "Managed Devins" (launched 2026-03-19): a coordinator session splits work across child sessions, each in its own VM. The coordinator scopes the work, monitors it, "resolves conflicts", and compiles the results into a set of PRs. It can message, pause or stop children, and it is woken when a child finishes rather than polling — [Cognition blog](https://cognition.com/blog/devin-can-now-manage-devins); [Devin docs: advanced capabilities](https://docs.devin.ai/work-with-devin/advanced-capabilities); [Devin enterprise docs](https://docs.devin.ai/enterprise/features/advanced-mode) (search summaries)
- Dynamic workflows (a Python script API): a separate-VM agent "cannot see the orchestrating session's files", so code is handed off through git branches. Shared-VM agents share the working tree, uncommitted changes included, so "parallel writers must be given strictly non-overlapping files or directories". Shared-VM agents "run at a lower concurrency cap". No number is given — [Devin docs: dynamic workflows](https://docs.devin.ai/work-with-devin/dynamic-workflows.md)
- The doc does not describe how child branches are combined. In the "batch 3 agents" example, Devin picks a winner or combines the outputs into one PR — [Devin use case](https://docs.devin.ai/use-cases/gallery/batch-3-agents-best-solution) (search summary)

**OpenHands / CAID**
- The OpenHands SDK runs agents concurrently with async/await, and supports parallel tool execution with a concurrency limit. The docs warn of race conditions for tools that share state — [OpenHands SDK async guide](https://docs.openhands.dev/sdk/guides/convo-async); [parallel tool execution](https://docs.openhands.dev/sdk/guides/parallel-tool-execution) (search summary)
- CAID, built on OpenHands: a manager builds a dependency graph. Engineer agents each work in their own git worktree and communicate through structured JSON and git commits. The manager `git merge`s each branch into main, resolves conflicts, and updates the plan before assigning the next subtask — [OpenHands blog, 2026-04-27](https://openhands.dev/blog/asynchronous-software-engineering-agents)

**Factory (Droids / Missions)**
- Missions runs features in order: "A programmatic runner takes the feature list and spawns a worker for each feature in order." Each worker starts with fresh context and writes tests first. Validators run after every milestone, and the orchestrator creates "fix features" for the gaps they find — [Factory: missions architecture, 2026-04-10](https://factory.com/news/missions-architecture)
- Example numbers for a Slack clone: 16.5 h runtime (implementation 60.5%, validation 37.2%, orchestration 2.3%); 185 agent runs (63 workers, 27 validators); 778.5M tokens; 6 milestones, each converging in 2–4 validation rounds; 21 fix features against 61 implementation features — [Factory](https://factory.com/news/missions-architecture)
- The 2025 launch post treats parallel execution as a risk ("Agents conflict, duplicate work, and drift without structure"). The design keeps parallel reads and serial writes — [Factory missions](https://factory.ai/news/missions) (search summary)

**Conductor, Sculptor, claude-squad, container-use, uzi**
- Conductor (Mac app) runs several Claude Code or Codex agents, each in its own git worktree, with a diff viewer; the user reviews and merges — [Conductor workflows](https://www.conductor.build/workflows) (search summary)
- Sculptor (Imbue): sources disagree. Imbue says each agent runs in its own container ("without the hassle of git worktrees"), while its product page and third parties describe per-agent worktrees with an experimental container backend. "Pairing mode" syncs an agent's work into the local checkout — [Imbue Sculptor](https://imbue.com/sculptor/); [GitHub](https://github.com/imbue-ai/sculptor) (search summary; the isolation model is unresolved)
- claude-squad runs one tmux session plus one git worktree (branch) per session. `s` commits and pushes the branch, `c` commits and pauses. The README claims "no conflicts" but documents no merge-conflict handling and no session cap — [claude-squad README](https://github.com/smtg-ai/claude-squad)
- container-use (Dagger, MCP server) gives each agent a container plus a git worktree on branch `container-use/<env_name>`. Conflicts appear only when those branches are merged — [container-use](https://container-use.com/introduction); [Dagger blog](https://dagger.io/blog/agent-container-use) (search summary)
- uzi runs one worktree per agent under tmux, with no containers — [zazencodes](https://zazencodes.substack.com/p/parallel-coding-agents-with-container) (search summary)

**Amp (Sourcegraph / Amp Inc.)**
- The fetched manual page does not describe parallel subagents, isolation or conflicts. It mentions "Orbs" (a machine per thread, keeps working after you close the laptop) and "Puck", which "launches and coordinates agents" — [Amp manual](https://ampcode.com/manual)

### Inferences
- The industry default is to isolate at write time and resolve at merge time. Isolation is cheap (worktree or VM per task). Conflict detection is deferred to git merge, a PR review, or an LLM "merge agent" (Copilot Agent Merge, the Devin coordinator, the CAID manager). Evolve-loop's admission check on packages and families is more conservative than any vendor default I found.
- Claude Code's worktree GC is the closest documented answer to evolve-loop's "GC only at the boundary" constraint. It locks each live worktree (`git worktree lock`, released on process exit) and runs a periodic sweep that skips locked or dirty worktrees. GC runs at any time, and liveness comes from a lock, not from a global quiet period.
- Factory, one of the most autonomous long-horizon systems, chose serial feature writes with parallel reads and validation. That suggests write parallelism is not where its throughput gains come from.

### Gaps
- Codex cloud: current concurrency cap, best-of-N count, and any conflict handling are not on the current docs page.
- Copilot coding agent: whether several tasks per repo run at once, and the cap if so, is not documented on the fetched page.
- Jules and Conductor: conflict handling between concurrent tasks is undocumented or was not found.
- Amp: subagent parallelism docs ("Models & Subagents", "Agent to Agent" pages) were not fetched.
- Sourcegraph (other than Amp): nothing found.
- The Sculptor isolation model (container vs worktree) is contradictory across sources.

## Q2. Single orchestrator vs independent orchestrators on one repo; how is shared state (claims, locks, leases) coordinated?

### Takeaway
Almost every documented system has a single orchestrator per run: a team lead, coordinator, manager, planner hierarchy or mission runner. Independent runs on one repo, such as several Claude Code worktree sessions, Codex tasks or Jules tasks, are allowed only because they share nothing but git, and they meet at PR merge time. The only documented shared-state mechanisms are file-locked task claims (Claude agent teams), git worktree locks (Claude Code GC), and Cursor's experiment with locks and then optimistic concurrency, which it abandoned for a planner hierarchy.

### Cited Findings
- Claude agent teams: one team per session, a fixed lead, no nesting. Task claims use file locking, and the task list lives at `~/.claude/tasks/{team}/`. Separate sessions in separate worktrees have no automatic coordination, only optional cross-session messaging — [Agent teams docs](https://code.claude.com/docs/en/agent-teams); [worktrees docs](https://code.claude.com/docs/en/worktrees)
- Cursor (Wilson Lin, 2026-01-14), first attempt with locks: "Agents would hold locks for too long, or forget to release them entirely… Twenty agents would slow down to the effective throughput of two or three, with most time spent waiting" — [Cursor blog: scaling agents](https://cursor.com/blog/scaling-agents)
- Cursor, second attempt with optimistic concurrency: "Agents could read state freely, but writes would fail if the state had changed since they last read it." It was "simpler and more robust", but with a flat structure "No agent took responsibility for hard problems or end-to-end implementation" — [Cursor blog](https://cursor.com/blog/scaling-agents)
- Cursor's final design: planners "continuously explore the codebase and create tasks" and can spawn sub-planners. Workers do not coordinate with each other. "Hundreds of workers run concurrently", pushing "to the same branch" with "minimal conflicts". An integrator role for conflicts was removed because it caused bottlenecks; "Workers were already capable of handling conflicts themselves" — [Cursor blog](https://cursor.com/blog/scaling-agents)
- Devin: one coordinator per batch, children in separate VMs, handoff through git branches — [Devin dynamic workflows](https://docs.devin.ai/work-with-devin/dynamic-workflows.md)
- CAID: a centralized manager with a dependency-aware plan; integration is serialized through the manager's git merge — [arXiv 2603.21489](https://arxiv.org/abs/2603.21489); [OpenHands blog](https://openhands.dev/blog/asynchronous-software-engineering-agents)
- Orchestrator-free coordination measured (ParallACT, 155 two-agent tasks, Claude Opus 4.8 in Claude Code): contradictory-task joint pass was 62% for a single-agent oracle against 16% for parallel-unaware agents. A Redis inbox sync gave 32%, and a sequential A→B hand-off gave 54%. Complementary tasks: oracle 86%, parallel-unaware 57%, Redis sync 77% — [arXiv 2611.00314](https://arxiv.org/html/2611.00314)
- Claim Plane (Nikolaev, 2026-08) adds deterministic pre-write admission using versioned, file-level declared scopes frozen from a planner. Writes outside the declared scope are blocked. This is a claim/admission scheme close to evolve-loop's admission step — [arXiv 2608.00947](https://arxiv.org/abs/2608.00947)

### Inferences
- No vendor documents two independent orchestrators sharing one task queue with leases. The closest are agent-team file-lock claims, which are single-lead, and Cursor's OCC, which was abandoned for structural reasons rather than for correctness.
- Cursor's lock experience (20 agents effectively 2–3) is a direct warning against coarse, long-held locks. Evolve-loop's wave barrier is a long-held global lock in effect.

### Gaps
- I found no documented lease or TTL semantics for task claims in any vendor harness. Claude agent teams say "file locking" without detail.
- No source documents running two orchestrators against one inbox or queue at the same time.

## Q3. Papers and posts (2024–2026) that measure conflicts or propose conflict avoidance; numbers

### Takeaway
2026 produced a cluster of measurements. About 28% of agent PRs on GitHub textually conflict with their base. Parallel agents lose 25–45 points of joint pass rate against a single agent on conflicting tasks. Pre-write admission or scheduling recovers much of that, but mostly by serializing. Branch-and-merge with a dependency-aware manager (CAID) gives net gains.

### Cited Findings
- **AgenticFlict** (arXiv 2604.03551, v2 May 2026): 142,652 agent PRs from 59,412 repos; 107,026 simulated; 29,609 conflicting, an overall rate of **27.67%**. By agent (table values): Copilot 15.24%, Cursor 19.75%, Devin 22.85%, Claude Code 25.93%, Codex 31.85%. The paper's prose gives slightly different figures. Mean per conflicting PR: 4.36 files (median 2), 11.36 regions, 540 lines. Conflict rate rises with size: about 9.9% at a median churn of 2 lines, about 30% at 25 lines, 32–33% at 46–185 lines — [AgenticFlict](https://arxiv.org/html/2604.03551v2)
- **CooperBench** (arXiv 2601.13295, ICLR 2026): about a 30% average success drop when two agents work together versus alone on possibly conflicting features. Failure modes: jammed communication, broken commitments, wrong assumptions about the partner's plan — [CooperBench](https://arxiv.org/html/2601.13295); [ICLR listing](https://iclr.cc/virtual/2026/10018462) (search summary)
- **ParallACT** (arXiv 2611.00314): see the numbers in Q2. 58% of contradictory parallel failures are "integration" failures (each patch passes alone, no combination passes), and 98% of those produce a git merge conflict. On complementary tasks, 53% of failures merge cleanly but diverge on names, signatures or data shapes. Post-hoc reconciliation (an LLM reconciler) "recovers only a small part of the gap" — [ParallACT](https://arxiv.org/html/2611.00314)
- **Claim Plane** (arXiv 2608.00947): 30 CooperBench pairs × 3 seeds × 4 arms, 360 runs. Pair pass went from 23.3% unconstrained to 50.0% with static admission (+26.7 pp, CI 9.6–60.0); integration success from 65.6% to 96.7%; conflict-labeled pairs from 6.7% to 60.0%. However, static admission **serialized 96.7% of executions, including 93.3% of clean cases**. Dynamic admission serialized 66.7% of conflict cases and 13.3% of clean cases, but 46 of 90 runs failed closed on undeclared scope and pass fell to 22.2%; 45 of those 46 blocks hit files already declared, due to region undercoverage. No useful wall-clock speedup was shown — [Claim Plane](https://arxiv.org/abs/2608.00947)
- **NP-Bench / scheduling planner** (arXiv 2610.07261): in a deterministic simulation the planner cut merge conflicts from 13 to 0 and raised clean-integration success from 1/9 to 9/9 scenarios. The benefit grows with agent count — [NP-Bench](https://arxiv.org/html/2610.07261) (search summary)
- **CodeCRDT** (arXiv 2510.18893): lock-free coordination through CRDTs over a shared state. Reported zero merge failures, but an estimated 5–10% semantic conflicts needing reconciliation, and lower quality scores for parallel output — [CodeCRDT](https://arxiv.org/html/2510.18893v1) (search summary)
- **CAID** (Geng & Neubig, arXiv 2603.21489, v2 Jul 2026): centralized delegation, asynchronous execution and isolated worktrees, merged by git. +25.6 pp on PaperBench and +14.7 over single-agent on Commit0 (the blog says +14.3 and +26.7%; abstract and blog differ slightly). Removing worktree isolation causes a "significant performance drop", but the number is not in the fetched text. Returns diminish beyond the number of parallelizable subtasks in the dependency graph — [arXiv 2603.21489](https://arxiv.org/abs/2603.21489); [OpenHands blog](https://openhands.dev/blog/asynchronous-software-engineering-agents)
- **Parallel subagents for repo construction** (arXiv 2611.33893): a small gain at several times the cost on typical tasks, bigger gains on hard tasks — [arXiv 2611.33893](https://arxiv.org/pdf/2611.33893v1) (search summary)
- **Dynamic concurrency of sub-agents in long-horizon tasks** (arXiv 2610.10263) exists; I did not fetch it — [arXiv 2610.10263](https://arxiv.org/pdf/2610.10263)
- Cursor (Jan 2026): coarse locks reduced 20 agents to the throughput of 2–3 — [Cursor blog](https://cursor.com/blog/scaling-agents)

### Inferences
- Claim Plane is the closest published analog to evolve-loop's admission step. Its main lesson: conservative static scope admission buys reliability by collapsing to serial execution, and finer dynamic admission fails closed when declared scopes undercover the real edits. Evolve-loop's package/family admission likely has the same trade-off, and the paper's numbers are evidence for measuring evolve-loop's serialization rate on clean pairs.
- AgenticFlict's churn curve (about 10% to about 30% as PRs grow) supports small lanes and frequent integration over large batches.
- ParallACT shows that textual conflicts are only part of the risk. On complementary tasks, most failures merge cleanly but break semantically, so a post-merge joint test gate (as CAID uses) is needed whatever conflict-avoidance scheme is chosen.

### Gaps
- I found no paper measuring conflict rates for parallel agents under a rolling scheduler against a barrier scheduler.
- I did not get the CAID worktree-ablation numbers or the CodeCRDT primary numbers (the latter is a search summary).
- arXiv 2607.21909, the Claim Plane predecessor, was not fetched.

## Q4. Patterns for starting new work while earlier work runs (continuous or rolling) vs fixed batches with a barrier

### Takeaway
Rolling scheduling is the documented norm. Claude agent teams self-claim the next unblocked task as soon as one finishes. Devin's `pipeline()` has "no barrier between stages". CAID's manager merges each branch as it finishes and dispatches the next ready subtask. GitHub merge queue serializes integration speculatively without stopping new work. Barriers survive only at coarse points: Cursor's end-of-cycle judge, Factory's per-milestone validation, Devin's `parallel()`. Maintenance such as GC runs concurrently, guarded by per-resource locks (Claude Code, Cursor).

### Cited Findings
- Claude agent teams: "after finishing a task, a teammate picks up the next unassigned, unblocked task on its own". Completing a task unblocks its dependents automatically — [Agent teams docs](https://code.claude.com/docs/en/agent-teams)
- Devin dynamic workflows: `pipeline()` has "no barrier between stages, so item A can be in stage 3 while item B is still in stage 1". By contrast, `parallel()` "runs async callables concurrently and waits for all of them" — [Devin docs](https://docs.devin.ai/work-with-devin/dynamic-workflows.md)
- CAID: when an engineer finishes, the manager merges its branch into main, resolves conflicts, updates the plan, and assigns the next subtask whose dependencies are met. Integration is serialized per finish event, not per batch — [OpenHands blog](https://openhands.dev/blog/asynchronous-software-engineering-agents)
- Cursor: planners create tasks continuously and workers push continuously to one branch. There is still a coarse sync point: "At the end of each cycle, a judge agent determined whether to continue, then the next iteration would start fresh", which the post says is needed against drift — [Cursor blog](https://cursor.com/blog/scaling-agents)
- Factory Missions: workers run serially within a milestone, and validation runs when all of a milestone's features are complete. That is a per-milestone barrier, repeated 2–4 rounds per milestone in the example — [Factory](https://factory.com/news/missions-architecture)
- GitHub merge queue (a rolling integration primitive): each PR is tested in a `merge_group` made of the base branch plus all PRs ahead of it. Build concurrency is 1–100 concurrent `merge_group` builds. Group size is a min/max range with a wait timeout. On a failure, the PR is removed and later groups are rebuilt without it. Moving a PR to the front rebuilds all in-progress groups — [GitHub docs: merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- Concurrent GC guarded by locks: Claude Code locks live agent worktrees and runs a periodic sweep that skips locked or dirty worktrees and releases locks of dead processes. Cursor cleans worktrees on an interval and on demand when the cap is reached — [Claude Code worktrees](https://code.claude.com/docs/en/worktrees); [Cursor worktrees](https://cursor.com/docs/configuration/worktrees)
- Claude Code worktrees branch from a "fresh" `origin/HEAD` by default. It is re-fetched if older than 24 h, with a 5 s cap, so new lanes start from current main without waiting for others — [Claude Code worktrees](https://code.claude.com/docs/en/worktrees)

### Inferences
- These sources suggest three ways for evolve-loop to remove its global wave stop:
  1. Per-lane admission against the set of *currently running* lanes, as in agent-team claims and Claim Plane, rather than per wave. A new lane starts whenever a slot frees and its package/family scope is disjoint from the live lanes.
  2. Merge each lane when it finishes, through a merge-queue-style speculative integrator (GitHub merge queue, CAID's manager) rather than a boundary batch.
  3. Run maintenance (GC, inbox publish) under per-resource locks or leases, as Claude Code's `git worktree lock` with dead-process release does, so it can run while lanes are live.
- Rebuilding the pipeline binary is the step no source addresses directly. A versioned binary per lane, where new lanes pick up the new build and running lanes keep theirs, would follow the same pattern as Claude Code's model and permission settings, which are "fixed when it spawns" for teammates. That is an analogy, not a documented practice.
- Even the most continuous system documented (Cursor) keeps a periodic judge or fresh-start barrier, for drift rather than for maintenance. A periodic coarse sync may still be worth keeping, but it does not need to block lane starts.

### Gaps
- No vendor documents how it upgrades its own orchestrator binary while agents run.
- No source compares rolling against barrier scheduling for coding agents with measured throughput or conflict rates.
- The merge-queue concept beyond GitHub (Bors, Uber SubmitQueue, Zuul speculative gating) was not researched here.
