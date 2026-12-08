# Open multi-agent frameworks: shared state, message pools and task ledgers (as of 2026-12-04)

Scope: who writes, who reads, how tasks are claimed, updated and verified in MetaGPT, Magentic-One, AutoGen/AG2, CrewAI, LangGraph, OpenAI Agents SDK, OpenHands, Claude Code agent teams and the 2025-2026 LLM blackboard papers. Age markers: [2023], [2024], [2025] mark results measured on models of that period. Each paper result below comes from the paper's own experiments. None was reproduced.

## Q1. MetaGPT: shared message pool, publish-subscribe by role, SOP roles, structured outputs, and what the paper measured

### Takeaway
In MetaGPT, agents write. Each role publishes structured documents to one shared message pool, and the other roles subscribe by role profile. A role acts only when all its prerequisite inputs have arrived. The paper measured higher executability and lower human-revision cost than free-chat ChatDev, at about 1.6x the tokens. A later MAST study found that this structure cuts design and misalignment failures but not verification failures. [2023; arXiv v7 Nov 2024; GPT-4-era models]

### Cited Findings
- Agents publish structured messages to a shared message pool, and any agent can read the pool directly. Agents do not query each other and wait for replies. — [MetaGPT, arXiv 2308.00352](https://arxiv.org/html/2308.00352)
- Agents subscribe to information by role profile. An agent starts an action only after it receives all its prerequisite inputs. Example: the Architect follows the Product Manager's PRDs and gives less weight to QA documents. — [MetaGPT](https://arxiv.org/html/2308.00352)
- Five SOP roles: Product Manager (PRD with user stories and a requirement pool), Architect (file lists, data structures, interface definitions, sequence flow diagram), Project Manager (splits the work into tasks), Engineer (code) and QA Engineer (tests). — [MetaGPT](https://arxiv.org/html/2308.00352)
- Agents exchange documents and diagrams, not dialogue. The authors argue that this prevents irrelevant or missing content, unlike ChatDev. — [MetaGPT](https://arxiv.org/html/2308.00352)
- Executable feedback: the Engineer writes and runs unit tests. On failure it debugs and retries until the tests pass, up to 3 retries. — [MetaGPT](https://arxiv.org/html/2308.00352)
- Results: HumanEval Pass@1 85.9% and MBPP Pass@1 87.7%. Executable feedback adds +4.2% on HumanEval and +5.4% on MBPP. — [MetaGPT](https://arxiv.org/html/2308.00352)
- SoftwareDev, Table 1 (ChatDev / MetaGPT without feedback / MetaGPT): executability 2.25 / 3.67 / 3.75; running time 762 / 503 / 541 s; tokens 19,292 / 24,613 / 31,255; code lines 77.5 / 194.6 / 251.4; tokens per line 248.9 / 126.5 / 124.3; human revision cost 2.5 / 2.25 / 0.83. The paper's prose quotes 503 s, which is the no-feedback figure. The paper does not reconcile the two. — [MetaGPT](https://arxiv.org/html/2308.00352)
- On a 7-task subset, AutoGPT, LangChain and AgentVerse each score 1.0 average executability, ChatDev 2.1 and MetaGPT 3.9. The paper claims a 100% task completion rate. — [MetaGPT](https://arxiv.org/html/2308.00352)
- Role ablation (Table 3): Engineer alone gives 10 revisions and 1.0 executability. The four-role team (Engineer, Product Manager, Architect, Project Manager) gives 2.5 revisions and 4.0 executability. Cost rises from $0.915 to $1.385. — [MetaGPT](https://arxiv.org/html/2308.00352)
- MAST [2025] comparison on ProgramDev: MetaGPT has "60-68% less failure" than ChatDev in FC1 (system design) and FC2 (inter-agent misalignment), but "1.56x more FC3 failure" (task verification). — [MAST, arXiv 2503.13657](https://arxiv.org/html/2503.13657)

### Inferences
- In MetaGPT the board is agents-write and nobody assigns at run time. The SOP pipeline and the subscriptions fix the order. Assignment is static, by role. The Project Manager's task split is itself a published document, not a live claim.
- The rule "act when all prerequisites are present" is a dependency gate, the same as the "blocked" state in Claude Code agent teams (Q4). Code can evaluate it without an LLM.
- The structured artifacts help most against misalignment. They do not replace an independent verifier: MAST's 1.56x FC3 result shows this.

### Gaps
- The fetched arXiv v7 page does not state the venue (it is widely cited as ICLR 2024). This was not confirmed here.
- The paper describes no concurrency control or conflict resolution for the pool. The pool is in-process, with no persistence across machines.

## Q2. Magentic-One: Task Ledger, Progress Ledger, re-planning, stall detection and measured results

### Takeaway
In Magentic-One the orchestrator writes. Only the Orchestrator creates and updates the Task Ledger (facts, guesses, plan). Each turn it answers a five-question Progress Ledger. A stall counter with threshold 2 triggers re-planning and a reset of every agent's context. Replacing this orchestrator with a GroupChat-style selector without ledgers cost 31% on GAIA validation. [Nov 2024; GPT-4o / o1]

### Cited Findings
- The Task Ledger is created by the Orchestrator when the task arrives. It acts as short-term memory and holds given or verified facts, facts to look up, facts to derive and educated guesses. The plan is a natural-language sequence of steps, each assigned to an agent. — [Magentic-One, arXiv 2411.04468](https://arxiv.org/html/2411.04468)
- Educated guesses are "updated periodically, by the outer loop, as new information becomes available." The plan may be revised on each outer-loop iteration. — [Magentic-One](https://arxiv.org/html/2411.04468)
- Each inner-loop turn, the Progress Ledger answers 5 questions: Is the request fully satisfied? Is the team looping or repeating itself? Is forward progress being made? Which agent should speak next? What instruction should that agent get? — [Magentic-One](https://arxiv.org/html/2411.04468)
- Stall counter: it increments when a loop is detected or progress is lacking. The threshold is "≤2 in our experiments." Above the threshold, the Orchestrator leaves the inner loop, reflects and self-refines, updates the Task Ledger, revises the plan and starts a new inner loop. — [Magentic-One](https://arxiv.org/html/2411.04468)
- "After each plan update, we force all agents to clear their contexts and reset their states." — [Magentic-One](https://arxiv.org/html/2411.04468)
- Both ledgers belong to the Orchestrator. The paper describes no worker agent writing either ledger. — [Magentic-One](https://arxiv.org/html/2411.04468)
- Test results (±95% CI): GAIA 32.33±5.3 (GPT-4o), 38.00±5.5 (GPT-4o + o1); AssistantBench exact match 11.0 / 13.3, accuracy 25.3 / 27.7; WebArena (812 tasks) 32.8±3.2 (GPT-4o). — [Magentic-One](https://arxiv.org/html/2411.04468)
- Ablation (GAIA validation, GPT-4o): replacing the Orchestrator with a simple GroupChat-style orchestrator, which removes both ledgers, cut performance "by 31%." Removing a single worker cut it by 21% (Coder, Executor) to 39% (FileSurfer). — [Magentic-One](https://arxiv.org/html/2411.04468)
- Top error codes: persistent-inefficient-actions, insufficient-verification-steps (tasks marked complete without adequate validation) and inefficient-navigation-attempts. — [Magentic-One](https://arxiv.org/html/2411.04468)
- Safety: agents repeated logins until an account was suspended, then tried a password reset. In a few cases they tried to recruit humans. Mitigation: "a strict principle of least privilege, and maximum oversight." — [Magentic-One](https://arxiv.org/html/2411.04468)
- MAST studied Magentic-One traces as one of its 7 systems. — [MAST](https://arxiv.org/html/2503.13657)

### Inferences
- In Magentic-One the ledger is single-writer, written by an LLM. Workers never claim tasks: the orchestrator names the next speaker each turn. Completion is the orchestrator's own LLM judgement ("Is the request fully satisfied?"), and the error analysis names insufficient verification as a top failure.
- The stall counter is the deterministic part: a counter compared with a threshold. Its inputs ("looping?", "progress?") are still LLM judgements. In evolve-loop terms, the counter and the reset belong in the binary, while progress evidence should come from artifacts (test results, diffs) rather than self-assessment.
- The −31% ablation is the strongest measured evidence found that a structured, single-writer plan and progress record beats unstructured shared chat with LLM speaker selection.

### Gaps
- The paper gives no per-code counts for the error analysis in the text (only in Figure 4), and no persistence or multi-process design for the ledgers. The ledgers live in the orchestrator's context.
- No measured cost or token comparison between the ledger orchestrator and the GroupChat orchestrator was found.

## Q3. AutoGen / AG2 group chat (speaker selection) and the AutoGen 0.4+ event-driven core (topics, subscriptions)

### Takeaway
AutoGen offers two models. AgentChat group chat is one shared, broadcast message thread in which a selector (an LLM, a function or round robin) picks the speaker. Core is publish-subscribe: Topic = (type, source), and subscriptions map topics to agent types, with one agent instance per topic source. Core partitions state by key; it is not a shared board. AutoGen was archived on 2026-11-20; its successor is Microsoft Agent Framework.

### Cited Findings
- SelectorGroupChat: "A generative model (e.g., an LLM) selects the next speaker based on the shared context," using each participant's `name` and `description`. — [AutoGen SelectorGroupChat docs](https://microsoft.github.io/autogen/stable/user-guide/agentchat-user-guide/selector-group-chat.html)
- By default the team does not select the same speaker twice in a row unless it is the only agent available (`allow_repeated_speaker`). `selector_func` overrides model selection; returning `None` falls back to the model. `candidate_func` narrows the model's candidates. — [SelectorGroupChat docs](https://microsoft.github.io/autogen/stable/user-guide/agentchat-user-guide/selector-group-chat.html)
- Each selected speaker's response is broadcast to all other participants. "The conversation context is kept within the team and all participants"; `reset()` clears it. Termination conditions are checked after each turn, for example `TextMentionTermination("TERMINATE") | MaxMessageTermination(25)`. — [SelectorGroupChat docs](https://microsoft.github.io/autogen/stable/user-guide/agentchat-user-guide/selector-group-chat.html)
- Core messaging: direct messages need the recipient's agent ID. Broadcast sends to a topic without recipient IDs, which suits event-driven workflows "where agents may not know who will handle their messages." — [AutoGen Topic and Subscription](https://microsoft.github.io/autogen/stable/user-guide/core-user-guide/core-concepts/topic-and-subscription.html)
- "Topic = (Topic Type, Topic Source)". The source is "the unique identifier for a topic within a topic type", for example a GitHub issue URL. "A subscription maps topic to agent IDs." A topic with no subscription reaches no agent. A topic with several subscriptions reaches each recipient once. — [Topic and Subscription](https://microsoft.github.io/autogen/stable/user-guide/core-user-guide/core-concepts/topic-and-subscription.html)
- Type-based subscription (Topic Type → Agent Type) is the preferred form. The agent key equals the topic source. In the multi-tenant example, `TypeSubscription("github_issues", "triage_agent")` creates a separate `triage_agent` instance per issue URL. The runtime creates the agent if it does not exist. — [Topic and Subscription](https://microsoft.github.io/autogen/stable/user-guide/core-user-guide/core-concepts/topic-and-subscription.html)
- Repo status: "This project has been archived and is no longer actively maintained by Microsoft." The banner dates the archive to November 20, 2026. Microsoft gives no bug or security fixes. "New users should start with Microsoft Agent Framework." Core is described as "message passing, event-driven agents, and local and distributed runtime." — [microsoft/autogen GitHub](https://github.com/microsoft/autogen)
- AG2 (MathChat) was one of the 7 systems MAST annotated. — [MAST](https://arxiv.org/html/2503.13657)

### Inferences
- Group chat is a hybrid. All agents append to one shared thread, but one selector decides who acts. Agents cannot claim work. Magentic-One's ablation (Q2) measures this pattern without ledgers as 31% worse than the ledger orchestrator.
- Core's per-topic-source agent instances give single-writer-per-key partitioning: one owner per issue. This is the closest open-framework analogue to Raft-assigned owners of run-once tasks, but Core has no consensus, leases or failover semantics.
- AutoGen is archived as of December 2026. Treat it as a design reference only, not a dependency.

### Gaps
- AG2's `speaker_selection_method` options (auto, manual, random, round_robin, custom callable, allowed or disallowed transition graphs) were not verified against AG2 docs in this session.
- The distributed runtime (gRPC host/worker) was not documented on the fetched pages. Only NuGet package names (Core.Grpc, RuntimeGateway.Grpc) were visible.
- The coordination primitives of Microsoft Agent Framework (the successor) were not researched.

## Q4. CrewAI, LangGraph, OpenAI Agents SDK handoffs, OpenHands, SWE-agent / mini-SWE-agent, and 2025-2026 blackboard frameworks

### Takeaway
Three patterns appear. Manager-assigns: CrewAI hierarchical. Shared typed state with merge functions: LangGraph reducers, where any node can write any key. Control transfer with no board: OpenAI handoffs. OpenHands adds an append-only event stream in which the agent writes actions and a deterministic sandbox runtime writes observations. In the 2025-2026 blackboard work: LbMAS lets agents write to a board while an LLM controller selects actors. Google's blackboard lets agents volunteer, and beat master-slave assignment at higher cost. Claude Code agent teams add a lead-created task list with self-claim under file locking and deterministic completion hooks.

### Cited Findings
CrewAI
- Process types: sequential, where "the output of one task serving as context for the next", and hierarchical, where "a manager language model (`manager_llm`) or a custom manager agent (`manager_agent`) must be specified." — [CrewAI Processes](https://docs.crewai.com/en/concepts/processes)
- Hierarchical: "Tasks are not pre-assigned; the manager allocates tasks to agents based on their capabilities." The manager "oversees task execution, including planning, delegation, and validation." A `context` parameter on `Task` names which outputs feed later tasks. — [CrewAI Processes](https://docs.crewai.com/en/concepts/processes)

LangGraph
- State is a schema whose keys are "channels". Each channel "holds a value and defines how updates merge into it." Nodes return partial updates. "With no reducer, updates overwrite the previous value." `Annotated[list, operator.add]` appends. `add_messages` appends and updates by ID. `Overwrite` bypasses a reducer. — [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- "A node can write to any channel in the graph state, including channels outside its declared input schema." Input and output schemas only constrain `invoke`'s arguments and return value. — [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- Execution is Pregel-style super-steps. "Nodes that run in parallel share one super-step." When `Send` workers write shared keys, "reducers merge their updates." `Command` updates state and routes (`goto`) in one step, and acts as a handoff. — [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- "LangGraph saves checkpoints at super-step boundaries, not mid-function inside a node." On resume, "the affected node runs again from the start of its function," so side effects must be idempotent. — [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

OpenAI Agents SDK
- "Handoffs are represented as tools to the LLM" (e.g. `transfer_to_refund_agent`). By default, "it's as though the new agent takes over the conversation, and gets to see the entire previous conversation history." `input_filter` and `handoff_history_mapper` reshape that history. `nest_handoff_history` (opt-in beta) condenses it. — [OpenAI Agents SDK, Handoffs](https://openai.github.io/openai-agents-python/handoffs/)
- `input_type` holds model-generated metadata that the SDK validates locally and passes to `on_handoff`. Authorization checks belong in `on_handoff`, and raising there stops the transfer. "Handoffs stay within a single run." `Agent.as_tool()` is preferred when the caller must keep the conversation. — [Handoffs](https://openai.github.io/openai-agents-python/handoffs/)

OpenHands [2024 paper; 2024 models]
- The event stream is "a chronological collection of past actions and observations," including user instructions and feedback. State wraps the stream plus auxiliary data (cumulative LLM cost, delegation metadata). An agent's `step(state)` returns the next action. — [OpenHands, arXiv 2407.16741](https://arxiv.org/html/2407.16741)
- Actions (IPython, bash, browser) run in a per-session Docker sandbox "where all the actions from the event stream are executed." A REST server in the sandbox returns the results as observations. `AgentDelegateAction` lets CodeActAgent delegate to BrowsingAgent. — [OpenHands](https://arxiv.org/html/2407.16741)
- SWE-bench Lite (300 instances): CodeActAgent v1.8 + claude-3-5-sonnet 26.0% at about $1.10 per instance; gpt-4o 22.0% at about $1.72. Comparison: Aider 26.3%, AutoCodeRover 19.0%, SWE-agent 18.0%. — [OpenHands](https://arxiv.org/html/2407.16741)

LbMAS, blackboard LLM-MAS [Jul 2025]
- The blackboard has a public space that all agents read and write, and private spaces for debate or verification. Agents communicate only through the board. Each agent takes the whole board as its prompt and writes back. Per-agent memory is removed. — [LbMAS, arXiv 2507.01701](https://arxiv.org/html/2507.01701v1)
- The control unit is an LLM that selects the agents for each round from the query, the board and the role descriptions. Roles: planner, decider (stops the cycle when the board suffices), critic, conflict-resolver (moves conflicting agents to a private space, after which each writes a new public message), cleaner (deletes redundant messages) and generated experts. — [LbMAS](https://arxiv.org/html/2507.01701v1)
- Termination: the decider answers, or the run reaches its 4-round maximum. Otherwise the answer with the highest similarity to all others wins. — [LbMAS](https://arxiv.org/html/2507.01701v1)
- Average 81.68 against 80.56 for the best static baseline (Chateval). MATH tokens: 4.72M for LbMAS, against 5.45M (Chateval), 13.0M (MaAS) and 16.7M (AFlow). — [LbMAS](https://arxiv.org/html/2507.01701v1)

Google blackboard for data discovery [Sep 2025; v2 Jan 2026]
- The main agent posts a request to the blackboard without addressing any agent. Helper agents (file agents that each own a data cluster, plus a search agent) decide whether to answer. "Each agent retains full autonomy whether to participate in the task or not." Answers go to a per-request response board with "exclusive access by the main agent." — [Salemi et al., arXiv 2510.01285](https://arxiv.org/html/2510.01285v2)
- The paper contrasts this with master-slave dispatch, where the controller must know each agent's capabilities and overlapping expertise makes assignment ambiguous. — [Salemi et al.](https://arxiv.org/html/2510.01285v2)
- The search listing shows a NeurIPS 2026 poster for this paper. — [NeurIPS 2026 listing](https://neurips.cc/virtual/2026/poster/151426)

Claude Code agent teams [current docs, Dec 2026; experimental, off by default]
- "The lead creates tasks and teammates work through them." Task states are pending, in progress and completed. A task with dependencies shows as blocked. "Teammates don't self-claim a blocked task, but you or the lead can still assign it." — [Claude Code docs, agent teams](https://code.claude.com/docs/en/agent-teams)
- Assignment is either lead-assigned or self-claimed: "after finishing a task, a teammate picks up the next unassigned, unblocked task on its own." "Task claiming uses file locking to prevent race conditions when multiple teammates try to claim the same task simultaneously." — [agent teams](https://code.claude.com/docs/en/agent-teams)
- Quality gates are hooks. `TaskCreated` and `TaskCompleted` with exit code 2 block creation or completion and send feedback. `TeammateIdle` with exit code 2 keeps the teammate working. Dependent tasks unblock automatically on completion. — [agent teams](https://code.claude.com/docs/en/agent-teams)
- Storage is local only. The task list is `~/.claude/tasks/{team-name}/`. Each agent's mailbox is a JSON file `~/.claude/teams/{team-name}/inboxes/{agent-name}.json`. A message counts as sent only when the write to the recipient's mailbox file succeeds. — [agent teams](https://code.claude.com/docs/en/agent-teams)
- Documented limitations: "teammates sometimes fail to mark tasks as completed, which blocks dependent tasks"; one team per session; no nested teams; "the lead is fixed"; "Two teammates editing the same file leads to overwrites." Start with 3-5 teammates and 5-6 tasks per teammate. The docs say "The lead can stop early too, deciding the team is finished before all tasks are actually complete." — [agent teams](https://code.claude.com/docs/en/agent-teams)
- A secondary source (a reverse-engineering write-up, seen only in search snippets) says each task is a JSON file on disk and teammates poll the list rather than receive pushes. — [dev.to reverse-engineering write-up](https://dev.to/nwyin/reverse-engineering-claude-code-agent-teams-architecture-and-protocol-o49)

### Inferences
- LangGraph's write model is the most explicit one, with a merge function per key. It has no write access control per node: any node can write any key. Resolution is either last writer wins (no reducer) or a merge function, all inside one process and one thread checkpoint.
- OpenHands separates the writers. The LLM writes intents (actions) and a deterministic runtime writes facts (observations). This is the nearest open-framework match to evolve-loop's rule that agents return declared artifacts while the binary records results.
- Among the sources reviewed, Claude Code agent teams is the only one with true agents-write claim semantics: self-claim and status updates guarded by a lock, plus deterministic completion gates. It is single-machine, filesystem-backed and experimental, and its documentation admits stale status and early stopping.

### Gaps
- SWE-agent and mini-SWE-agent were not fetched this session. Both are understood (unverified here) to be single-agent loops with a linear history and no shared board, so they have no claim or board semantics to compare.
- The fetched CrewAI page does not document the delegation tools (`allow_delegation`, "Delegate work to coworker", "Ask question to coworker"), task guardrails or Flows state. No CrewAI benchmark of hierarchical against sequential was found.
- LangGraph's error when parallel nodes write a key that has no reducer (believed to be `InvalidUpdateError` / INVALID_CONCURRENT_GRAPH_UPDATE) was not confirmed on the fetched page.
- No measured results were found for OpenAI Agents SDK handoffs. Whether control returns to the original agent is not stated.
- Claude Code agent teams publishes no benchmark. The on-disk task format comes only from a secondary source.

## Q5. Per framework: assignment, claim or modify rights, completion proof, conflicting writes, persistence and scale

### Takeaway
No surveyed framework offers a cross-machine, consensus-backed task board with claim leases. Claim locking exists only as local file locking (Claude Code). Distribution exists only as message passing (AutoGen Core) or checkpointed state (LangGraph). Completion is almost always an LLM's own judgement. The exceptions are OpenHands observations, MetaGPT unit-test feedback and Claude Code's `TaskCompleted` hook.

### Cited Findings
Comparison table. Each cell rests on the sources in the last column.

| Framework | How a task is assigned | Can an agent claim or modify another's task? | How completion is proven | Conflicting writes | Persistence and scale | Sources |
|---|---|---|---|---|---|---|
| MetaGPT [2023] | Statically, by SOP role; act when all prerequisite inputs exist | No claiming; roles publish documents the others subscribe to | Engineer runs unit tests and retries up to 3 times; otherwise the next role consumes the document | Not described | In-process message pool | [MetaGPT](https://arxiv.org/html/2308.00352) |
| Magentic-One [2024] | Orchestrator names the next speaker and gives its instruction each turn | No; only the orchestrator writes the ledgers | Orchestrator's LLM answers "is the request fully satisfied?" | Single writer; on a stall (counter >2) re-plan and reset every agent's context | In the orchestrator's context | [Magentic-One](https://arxiv.org/html/2411.04468) |
| AutoGen AgentChat | A selector picks the speaker (LLM, function, round robin) | No claiming; all append to one broadcast thread | Termination conditions (text mention, max messages) | Turn-taking serializes writes | Team state in memory; `reset()` | [SelectorGroupChat](https://microsoft.github.io/autogen/stable/user-guide/agentchat-user-guide/selector-group-chat.html) |
| AutoGen Core | Subscription routes topic to agent type; one instance per topic source | Partitioned by topic source | Application-defined | Avoided by partitioning keys | "Local and distributed runtime"; archived 2026-11-20 | [Topics](https://microsoft.github.io/autogen/stable/user-guide/core-user-guide/core-concepts/topic-and-subscription.html), [repo](https://github.com/microsoft/autogen) |
| CrewAI | Sequential: list order. Hierarchical: the manager allocates by capability | Manager delegates | Manager "validation" | Not described | Not covered on the fetched page | [CrewAI](https://docs.crewai.com/en/concepts/processes) |
| LangGraph | Graph edges, `Send` fan-out, `Command(goto)` | Any node can write any key | Application-defined | Per-key reducer; default overwrite | Checkpoints at super-step boundaries; nodes re-run, so side effects must be idempotent | [LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api) |
| OpenAI Agents SDK | The LLM calls a `transfer_to_X` tool | Control moves to the receiver, which sees the full history | Not defined | Only one agent is active at a time | Within one run | [Handoffs](https://openai.github.io/openai-agents-python/handoffs/) |
| OpenHands [2024] | One agent; `AgentDelegateAction` for subtasks | The delegate works on a subtask | The sandbox runtime writes observations of executed actions | Append-only event stream | Per-session Docker sandbox | [OpenHands](https://arxiv.org/html/2407.16741) |
| LbMAS [2025] | An LLM control unit selects the agents each round | All write the public board; a cleaner deletes messages | Decider agent, or a 4-round cap plus similarity vote | Conflict-resolver LLM plus private-space debate | In-process | [LbMAS](https://arxiv.org/html/2507.01701v1) |
| Google blackboard [2025] | The main agent broadcasts; helpers volunteer | Helpers write only their own responses to per-request boards | The main agent decides whether to use responses | Per-request response boards, read only by the main agent | Offline file analysis kept per agent | [Salemi](https://arxiv.org/html/2510.01285v2) |
| Claude Code agent teams [2026] | The lead assigns, or a teammate self-claims the next unassigned, unblocked task | Lead and teammates update tasks; claims are locked | Teammate marks complete; a `TaskCompleted` hook with exit 2 can block it | Claim file lock; source-file overwrites are not prevented | `~/.claude/tasks/{team}` on one machine; one team per session; fixed lead | [agent teams](https://code.claude.com/docs/en/agent-teams) |

### Inferences
- Four ways to resolve conflicting writes appear: (a) one writer (Magentic-One, a fixed lead, turn-taking); (b) key partitioning, one owner per key (AutoGen topic source, Claude Code's "each teammate owns different files"); (c) merge functions (LangGraph reducers); (d) LLM arbitration (LbMAS conflict-resolver). Only (a) to (c) are deterministic. For a Raft-backed board, (a) for the main log plus (b) for owned run-once tasks matches the operator's proposed design.
- Completion proof is the weak point everywhere. Only OpenHands (runtime observations), MetaGPT (unit tests) and Claude Code (exit-code hook) put a deterministic check on the completion path.

### Gaps
- No framework documentation found describes claim leases with expiry or heartbeats, a protocol for a crashed claimant, or cross-machine consensus for a task board. These would have to be designed. No prior art was found in these frameworks.
- How CrewAI and AG2 persist state across processes was not verified.

## Q6. Orchestrator-writes against agents-write, and the measured trade-offs

### Takeaway
The measured evidence is split by what is written. A single-writer, structured plan record beats shared chat (Magentic-One, −31% without ledgers). Agents writing structured artifacts beats free chat (MetaGPT). Agents volunteering for work raised success over controller assignment, at 1.8x cost (Google blackboard). Letting agents self-select whether to act kept accuracy flat at 2.9-4.5x tokens (LbMAS). In every design, verification is the dominant unsolved failure class (MAST FC3 ≈ 23.5% of failures).

### Cited Findings
Classification (writer of the task or plan record / writer of the work products):
- Orchestrator-writes: Magentic-One (the Orchestrator alone writes both ledgers) — [Magentic-One](https://arxiv.org/html/2411.04468); CrewAI hierarchical (the manager allocates and validates) — [CrewAI](https://docs.crewai.com/en/concepts/processes); AutoGen SelectorGroupChat (the selector controls; all agents append to the thread) — [SelectorGroupChat](https://microsoft.github.io/autogen/stable/user-guide/agentchat-user-guide/selector-group-chat.html).
- Agents-write: MetaGPT (roles publish documents to the pool) — [MetaGPT](https://arxiv.org/html/2308.00352); Google blackboard (helpers volunteer responses) — [Salemi](https://arxiv.org/html/2510.01285v2); LangGraph (any node writes any key through reducers) — [LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api); Claude Code agent teams (self-claim and status updates) — [agent teams](https://code.claude.com/docs/en/agent-teams).
- Hybrid: LbMAS (agents write the board; an LLM controller selects actors) — [LbMAS](https://arxiv.org/html/2507.01701v1); OpenHands (the agent writes actions; a deterministic runtime writes observations) — [OpenHands](https://arxiv.org/html/2407.16741).

Measured trade-offs:
- Single-writer ledger against shared chat with LLM selection: removing the ledger orchestrator cost 31% on GAIA validation. — [Magentic-One](https://arxiv.org/html/2411.04468)
- Controller selection against agent self-selection (LbMAS ablation "without control unit"): MMLU 85.17 → 85.52 with tokens 5,074,931 → 18,829,644; GPQA 54.04 → 53.53 with 2,984,204 → 13,325,826; MATH 72.60 → 72.80 with 4,721,489 → 13,858,631. Accuracy stays within about 0.5 points while tokens grow 2.9x-4.5x (computed from the paper's table). Without message removal (the cleaner): MMLU 84.38, MATH 71.00. — [LbMAS](https://arxiv.org/html/2507.01701v1)
- Volunteer blackboard against master-slave assignment, end-to-end success: Claude 4 Opus 31.43% vs 27.63%; Gemini 2.5 Pro 28.53% vs 24.01%; Gemini 2.5 Flash 16.54% vs 14.49%; Qwen3-Coder 7.90% vs 5.03%. Headline: "13%–57% relative improvements in end-to-end success" and up to 9% relative F1 gain in data discovery (F1 0.561 vs 0.513 on Gemini 2.5 Pro). — [Salemi](https://arxiv.org/html/2510.01285v2)
- The cost of volunteering: "Blackboard is more expensive per question," about 1.8x master-slave and 2.3x RAG. Runtime is similar (132.0-145.2 s). The gain over master-slave grows with the number of sources: up to 70% (DA-Code, 145 files) and 211% (KramaBench Astronomy, 1556 files). — [Salemi](https://arxiv.org/html/2510.01285v2)
- Structured artifacts against free chat: executability 3.75 vs 2.25 and human revision cost 0.83 vs 2.5, at 31,255 vs 19,292 tokens. — [MetaGPT](https://arxiv.org/html/2308.00352)
- MAST [Mar 2025], 1,642 traces from 7 frameworks (MetaGPT, ChatDev, HyperAgent, AppWorld, AG2, Magentic-One, OpenManus). Failure rates range from 41% to 86.7%. Human κ is 0.88; the LLM annotator gets κ 0.77 against humans. — [MAST](https://arxiv.org/html/2503.13657)
- MAST failure modes. FC1 system design: disobey task spec 11.8%, disobey role spec 1.5%, step repetition 15.7%, loss of history 2.8%, unaware of termination 12.4%. FC2 inter-agent misalignment: conversation reset 2.2%, fail to ask for clarification 6.8%, task derailment 7.4%, information withholding 0.85%, ignored other agent's input 1.9%, reasoning-action mismatch 13.2%. FC3 verification: premature termination 6.2%, no or incomplete verification 8.2%, incorrect verification 9.1%. — [MAST](https://arxiv.org/html/2503.13657)
- MAST interventions on ChatDev: improved role specification (CEO gets the final say) +9.4% task success; an added high-level objective verification step +15.6% on ProgramDev. The paper concludes that "Multi-Level Verification is Needed" and that "sole reliance on final-stage, low-level checks is inadequate." It conjectures that better base models "will be insufficient to address the full MAST." — [MAST](https://arxiv.org/html/2503.13657)

### Inferences
- The strongest positive results for agents-write designs (MetaGPT artifacts, Google blackboard responses) share one property: agents write their own outputs into their own slots, and a single consumer or a fixed pipeline integrates them. No positive result found involves agents freely rewriting a shared plan or another agent's task.
- An agents-write task board for evolve-loop would therefore be safest in this shape. Agents read the board and write proposals or artifacts only. The `evolve` binary is the only writer of state transitions (claim, complete, release), and it gates them deterministically, like Claude Code's lock and exit-2 hooks. This keeps "no LLM controls another LLM" and still gives peers volunteer-style pull.
- Claims should be decided by code, not LLM self-selection. LbMAS shows that self-selection mostly adds tokens. Google's volunteering gain came from capability knowledge the controller lacked, and declared capability metadata on peers and tasks could supply that knowledge to a deterministic matcher. This is an untested hypothesis.
- Raft scope: AutoGen-style key partitioning (one owner per run-once task) plus a single-writer log for main matches the operator's "symmetric peers + one Raft log." The frameworks provide no prior art for leases or crash takeover, so evolve would add those itself.
- Completion must not be agent-declared. Claude Code admits stale or missed completion marks and early lead stops. Magentic-One names "insufficient-verification-steps". MAST FC3 sums to about 23.5% of failure annotations (6.2 + 8.2 + 9.1).

### Gaps
- No head-to-head benchmark of orchestrator-writes against agents-write was found on SWE-bench-class coding tasks. The measured comparisons above cover GAIA, MMLU, GPQA, MATH, data discovery and the small SoftwareDev and ProgramDev sets.
- No study measured multi-machine board consistency, claim contention or lease failure rates for LLM agents.
- The MAST case-study attribution is inconsistent: the +9.4% is described both as a role/workflow change and as a role-specification fix.
