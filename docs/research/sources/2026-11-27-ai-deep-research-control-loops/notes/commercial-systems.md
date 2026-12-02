# Commercial / closed AI deep-research products: control loops as published by their makers

Scope note: research run 2026-11-27. Primary pages were fetched unless marked "(search summary)". Perplexity's own hub pages and the DRACO post returned HTTP 403 to the fetch tool, so all Perplexity facts are from search summaries or press. xAI has published almost nothing on DeepSearch internals. Source dates are given with each finding; designs from early 2025 are flagged as older.

Systems and the source dates the notes rely on:
- Anthropic Claude Research: engineering post of 2025-06-13, plus the open-source prompts in the cookbook (no date given, published with the post).
- OpenAI Deep Research: launch post 2025-02-02 with appended updates up to 2026-02-10; system card 2025-02-25; API cookbook (2025-06-26 model snapshots); help center (live page, 2026).
- Google Gemini Deep Research: consumer overview (launched Dec 2024; page now says Gemini 3); API blog 2025-12-11; Deep Research / Max blog 2026-04-21; API docs (2026).
- Perplexity Deep Research: launch Feb 2025; Opus 4.5 upgrade and DRACO benchmark Feb 2026 (search summary only).
- xAI Grok DeepSearch: 2025-02-19; DeeperSearch around March 2025 (press only).
- Moonshot Kimi-Researcher: 2025-06-20.
- Alibaba Tongyi DeepResearch: 2025-09-16, plus arXiv papers from May 2025 to Mar 2026.
- 2026 entrants: Gemini Deep Research Max (Apr 2026) is the only major new product with a primary source. The OpenAI deep research move to GPT-5.2 (Feb 2026) is a search summary only.

---

## Q1. What is the control loop, and who decides each step (fixed program, prompted LLM, or RL-trained policy)?

### Takeaway
Two families exist. (a) **Prompted orchestration**: Anthropic is fully documented. A lead LLM plans, spawns parallel subagents, reflects and loops, and a separate citation agent runs last. Every decision is made by a prompted LLM inside a thin fixed harness. (b) **End-to-end RL single-agent policies**: OpenAI, Kimi, Tongyi, and per Google also Gemini since Dec 2025. One model trained with RL decides when to search, read, backtrack and finish. A fixed product wrapper adds clarification and plan review before the run (OpenAI, Gemini), and the plan is shown to the user for editing. Tongyi adds a fixed "Heavy" outer loop (IterResearch rounds plus parallel agents with a synthesis agent) around the RL policy.

### Cited Findings

**Anthropic Claude Research (2025-06-13; multi-agent, prompted)**
- Architecture: a LeadResearcher analyzes the query, develops a strategy, and spawns parallel Subagents (count is flexible). The lead saves its plan to Memory because context beyond 200,000 tokens is truncated. Subagents search iteratively and evaluate results with interleaved thinking. A CitationAgent then attributes claims to sources. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Loop: (1) lead plans and saves the plan to memory; (2) spawns subagents with specific tasks; (3) subagents search, evaluate and report back; (4) lead synthesizes and decides whether more research is needed, either spawning more subagents or refining strategy; (5) when information is sufficient, the loop exits and the CitationAgent runs; (6) cited results go to the user. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Who decides: the lead decides decomposition, subagent count and roles. Subagents decide their own queries and tools within the brief. The CitationAgent decides citation placement. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Thinking: extended thinking is the lead's "controllable scratchpad" for planning. Subagents plan first, then use interleaved thinking after each tool result to judge quality, find gaps and refine queries. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- The lead prompt classifies each query as **depth-first** ("multiple perspectives on the same issue"), **breadth-first** ("distinct, independent sub-questions") or **straightforward**, and picks the plan shape from that. — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- The lead's role is "to coordinate, guide, and synthesize - NOT to conduct primary research yourself". The lead writes the final report itself ("NEVER create a subagent to generate the final report"). It must not insert citations: "a separate agent will be responsible for citations." — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- The subagent loop is prompted as an explicit OODA loop: observe what was gathered and what is still needed, orient toward the best tools and queries, decide, act, and repeat. — [research_subagent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_subagent.md)
- Execution is synchronous. The lead waits for each batch of subagents, cannot steer them mid-run, and subagents cannot coordinate with each other. Anthropic names this as a current limitation. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)

**OpenAI Deep Research (launch 2025-02-02; RL-trained single agent, with a product wrapper)**
- Model: "a version of the upcoming OpenAI o3 model, optimized for web browsing and data analysis". It was trained with end-to-end RL on hard browsing and reasoning tasks, using the same RL methods as o1. It learns to "chart a multi-step course", "backtracking and reacting to real-time information where necessary." Runs take 5–30 minutes. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- System card (2025-02-25): the model learned "searching, clicking, scrolling, interpreting files", sandboxed Python, and how to "reason through and synthesize a large number of websites" through RL on browsing tasks. Training tasks range from auto-gradable tasks with ground truth to open-ended tasks with rubrics, "graded ... using a chain-of-thought model as a grader." — [OpenAI deep research system card (PDF)](https://cdn.openai.com/deep-research-system-card.pdf)
- Clarification is a separate, fixed pre-step. In ChatGPT, an intermediate model (the cookbook names gpt-4.1) clarifies intent before research starts, and "the Deep Research API skips this clarification step". The API model "will not ask for additional context." — [OpenAI cookbook, Deep Research API](https://developers.openai.com/cookbook/examples/deep_research_api/introduction_to_deep_research_api)
- API models: `o3-deep-research-2025-06-26` and `o4-mini-deep-research-2025-06-26`. Output contains intermediate items typed `reasoning`, `web_search_call`, `code_interpreter_call` and `mcp_call`. — [OpenAI cookbook](https://developers.openai.com/cookbook/examples/deep_research_api/introduction_to_deep_research_api)
- Current ChatGPT flow (help center, live 2026): it "may ask clarifying questions"; it "proposes a research plan, which you can review and modify before research starts"; progress shows in real time; the user can interrupt to refine focus or change sources. — [OpenAI Help Center](https://help.openai.com/en/articles/10500283-deep-research-in-chatgpt)
- The 2026-02-10 update appended to the launch post added real-time progress tracking, interruption with follow-ups or new sources, connections to any MCP server or app, and restriction of web search to trusted sites. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- Deep research moved onto GPT-5.2 in Feb 2026, with a planning step before research and reports that include research plans, charts and expandable citations. (search summary) — [technews.tw](https://technews.tw/2026/02/11/updates-to-deep-research-in-chatgpt/)
- 2025-07-17: a visual-browser variant became available through "agent mode" in ChatGPT agent. The original deep research stayed in the tools menu. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)

**Google Gemini Deep Research (consumer Dec 2024 to now; API Dec 2025 and Apr 2026)**
- Consumer loop: Gemini turns the query into a multi-point research plan that the user can edit. It then executes the plan and "decides which subtasks run in parallel and which in sequence". At each step it reasons over all gathered information, looks for gaps or inconsistencies, and follows up. While writing, it critiques its own output several times. An async task manager keeps shared planning and execution state so errors can be recovered without a full rerun. — [Gemini Deep Research overview](https://gemini.google/overview/deep-research/)
- Model history: Gemini 1.5 Pro at launch (Dec 2024), then 2.0 Flash Thinking, now Gemini 3. The design uses 1M-token context plus RAG. — [Gemini overview](https://gemini.google/overview/deep-research/)
- API agent (2025-12-11): Gemini 3 Pro core; it "formulates queries, reads results, identifies knowledge gaps, and searches again". Google says it scaled "multi-step reinforcement learning for search." — [Google blog, Build with Gemini Deep Research](https://blog.google/technology/developers/deep-research-agent-gemini-api/)
- 2026-04-21: Deep Research (speed) and Deep Research Max (comprehensiveness) on Gemini 3.1 Pro. Max "uses extended test-time compute to iteratively reason, search, and refine the final report." Collaborative planning lets users review and refine the plan before execution. — [Google blog, Deep Research Max](https://blog.google/innovation-and-ai/models-and-research/gemini-models/next-generation-gemini-deep-research/)
- API mechanics: agents `deep-research-preview-04-2026` and `deep-research-max-preview-04-2026`, available only through the Interactions API. The process is "Plan → Search → Read → Iterate → Output". `collaborative_planning: true` returns a proposed plan instead of a report, and the plan is refined over follow-up interactions. Setting it to false approves the plan. `background=true` is required. Default tools are google_search, url_context and code_execution, plus file_search and MCP. — [Gemini API docs](https://aistudio.google.com/docs/deep-research.md.txt)

**Perplexity Deep Research (Feb 2025; older design, later model swaps)**
- It "iteratively searches, reads documents, and reasons about what to do next", refining its plan as it learns, "similar to how a human might research a new topic". (search summary) — [Perplexity blog](https://perplexity.ai/hub/blog/introducing-perplexity-deep-research)
- Feb 2026: Deep Research moved to Claude Opus 4.5 running on Perplexity's own search engine and sandbox. Later reports say it moved to Opus 4.6, but the dates are unclear. (search summary) — [Analytics India Mag](https://analyticsindiamag.com/ai-news/perplexity-releases-advanced-deep-research-upgrade-open-sources-draco-benchmark); [aigazine](https://aigazine.com/industry/perplexity-upgrades-deep-research-to-anthropic-opus-46-819-benchmark-performance--s)

**xAI Grok DeepSearch (2025-02-19; older design, almost undocumented)**
- DeepSearch is described as a "lightning-fast AI agent" that reasons "about conflicting facts and opinions, and distill[s] clarity from complexity". Its "final summary trace results in a concise and comprehensive report." The launch page does not state that DeepSearch itself is RL-trained (only the Grok 3 Think models are). — [xAI Grok 3 post](https://x.ai/news/grok-3)
- DeeperSearch (around March 2025): xAI has published no technical description. One secondary guide claims it runs more iterations and traverses deeper, but says this is not documented by xAI. A The Decoder test saw about 6.5 minutes and fewer sources than DeepSearch. (search summary) — [The Decoder](https://the-decoder.com/grok-3-adds-deeper-search-and-ai-image-editing-capabilities/); [tryprofound](https://www.tryprofound.com/blog/understanding-grok-a-comprehensive-guide-to-grok-websearch-grok-deepsearch)

**Moonshot Kimi-Researcher (2025-06-20; end-to-end RL single agent)**
- A single autonomous agent on an internal Kimi k-series model, with three tools: parallel real-time search, a text browser and a coding tool. It is trained end to end with RL (mainly REINFORCE), strictly on-policy, with tool-call format enforcers disabled during training. The trajectory ends when the model's action is "finish". — [Kimi-Researcher tech report](https://moonshotai.github.io/Kimi-Researcher/)
- Rewards: a format reward penalizes invalid tool calls or exceeding the context or iteration limit; a correctness reward compares the answer with ground truth; a gamma-decay reward r×γ^(T−i) favors shorter correct trajectories. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)

**Alibaba Tongyi DeepResearch (2025-09-16; RL policy plus optional fixed outer loops)**
- Model: Tongyi DeepResearch-30B-A3B MoE with 128K context. The pipeline is agentic continual pre-training (AgentFounder), then SFT cold start (rejection-sampled ReAct and IterResearch trajectories), then on-policy RL with a customized GRPO (token-level loss, leave-one-out advantage, selective exclusion of negative samples such as over-length runs with no answer). — [Tongyi DeepResearch blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)
- Three rollout modes: **Native ReAct** (Thought-Action-Observation with "no prompt engineering"); **Heavy mode / IterResearch** (the task is split into rounds, each round rebuilds a compact workspace from the last round's key outputs and updates a central report, then the agent either gathers more or answers); **Research-Synthesis** (multiple research agents run IterResearch in parallel and a Synthesis Agent merges their reports). — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)
- IterResearch paper (arXiv 2511.07327, Nov 2025, ICLR 2026 camera-ready Jan 2026): an MDP-style architecture with "strategic workspace reconstruction" and an evolving report as memory instead of linear context growth. It is trained with Efficiency-Aware Policy Optimization (geometric reward discounting). — [arXiv IterResearch](https://arxiv.org/abs/2511.07327)
- ReSum (arXiv 2509.13313, v3 Mar 2026): a plug-in tool that periodically condenses interaction history into compact summaries so exploration can continue past the context limit. ReSum-GRPO uses "advantage broadcasting" across segmented trajectories. — [arXiv ReSum](https://arxiv.org/abs/2509.13313)
- WebWeaver (arXiv 2509.13312, Sep 2025): a Planner alternates between evidence gathering and outline refinement, producing a citation-grounded outline linked to an evidence memory bank. A Writer then writes section by section, retrieving only the cited evidence each section needs. — [arXiv WebWeaver](https://arxiv.org/abs/2509.13312)
- WebDancer (arXiv 2505.22648, May 2025): a ReAct agent with a four-stage pipeline (browsing data construction, trajectory sampling, SFT cold start, RL). — [arXiv WebDancer](https://arxiv.org/abs/2505.22648)

### Inferences
- In every published system the clarify → plan → user-edit step is a fixed product stage, not something the policy chooses: OpenAI uses a separate gpt-4.1 clarifier, and Gemini uses a `collaborative_planning` API flag. The browse/reflect/re-plan inner loop is left to the model, either prompted (Anthropic) or RL-trained (OpenAI, Kimi, Tongyi, Gemini).
- Reflection and gap detection are explicit prompt steps at Anthropic (interleaved thinking, the OODA loop), but at OpenAI, Kimi and Tongyi they are implicit behaviors learned in the RL policy. No RL maker publishes a separate "gap detector" module.
- Tongyi's Heavy mode is the clearest published hybrid: a fixed round structure (workspace reset, report update) wraps a learned policy. This works as a structural context-management device that also forces periodic synthesis.

### Gaps
- OpenAI has not published how GPT-5.x-era deep research differs internally from the o3 agent (for example, single agent or multi-agent). The GPT-5.2 claim comes only from a search summary.
- Gemini's internal loop for the API agents (single agent or parallel subagents) is not described. The consumer page says it "decides which subtasks run in parallel", but there is no architecture diagram.
- Perplexity has no primary architecture description. Its pages returned 403, and only press summaries were available.
- xAI DeepSearch and DeeperSearch: no maker documentation of the loop, model or training.

---

## Q2. How does the system decide how many searches, subagents or iterations, and when to stop?

### Takeaway
Anthropic is the only maker that publishes explicit numeric effort rules, and they live in the prompts: tiers of 1 agent and 3–10 calls, 2–4 subagents and 10–15 calls each, and 10+ subagents. Subagents have a 20-call / ~100-source hard kill limit and a "diminishing returns" stop rule. The RL makers let a learned "finish" action decide when to stop, shaped by length penalties: Kimi's γ-decay and Tongyi's efficiency-aware discounting. OpenAI and Google publish only wall-clock ranges and speed/depth tiers (o3 vs o4-mini; Deep Research vs Max). Token spend is the main driver of quality (Anthropic: 80% of BrowseComp variance).

### Cited Findings

**Anthropic**
- Effort-scaling rules embedded in prompts: simple fact-finding uses 1 agent with 3–10 tool calls; direct comparisons use 2–4 subagents with 10–15 calls each; complex research uses more than 10 subagents with divided responsibilities. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Open-source lead prompt (a slightly different scale): simple 1 subagent ("always create at least 1"); standard 2–3; medium 3–5; high 5–10 "(maximum 20)"; "default to using 3 subagents for most queries"; "Never create more than 20 subagents unless strictly necessary... Prefer fewer, more capable subagents". — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Lead stop rule: "when you have reached the point where further research has diminishing returns and you can give a good enough answer to the user, STOP FURTHER RESEARCH and do not create any new subagents." Time rule: "if you are running out of time... avoid deploying further subagents and instead just start composing the output report immediately." — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Subagent budget: the subagent sets its own "research budget". Simple tasks get under 5 tool calls, medium 5, hard about 10, very difficult up to 15. Hard limit: "stay under a limit of 20 tool calls and under about 100 sources... If you exceed this limit, the subagent will be terminated... whenever you get to around 15 tool calls or 100 sources... use the `complete_task` tool immediately." Novelty stop: "when you are no longer finding new relevant information and results are not getting better, STOP." (The prompt also contradicts itself: "Avoid using more than ten tool calls.") — [research_subagent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_subagent.md)
- Token economics: on BrowseComp, three factors explain 95% of performance variance, and token usage alone explains 80% (tool-call count and model choice are the other two). Agents use about 4× the tokens of chat, and multi-agent systems about 15×. The multi-agent setup (Opus 4 lead, Sonnet 4 subagents) beat single-agent Opus 4 by 90.2% on the internal research eval. Upgrading to Sonnet 4 gained more than doubling the token budget on Sonnet 3.7. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Parallelism: the lead spins up 3–5 subagents in parallel and subagents use 3+ tools in parallel, which cut research time by up to 90% for complex queries. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic's post gives no numeric sufficiency threshold for the lead. The lead exits when it judges the information sufficient. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)

**OpenAI**
- Runs take 5–30 minutes. The stop decision is internal to the RL-trained model, and no rule is published. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- Effort tiering is by model and quota, not by a prompt rule. 2025-04-24: Plus/Team/Enterprise/Edu get 25 queries a month, Pro 250, Free 5. After the full-model limit, queries fall back to a "lightweight" o4-mini version. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- The API ships two depth tiers, o3-deep-research ("deeper synthesis") and o4-mini-deep-research ("lighter and faster"). — [OpenAI cookbook](https://developers.openai.com/cookbook/examples/deep_research_api/introduction_to_deep_research_api)
- Launch benchmarks: HLE 26.6% (o1: 9.1%); GAIA 67.36 pass@1 and 72.57 cons@64. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)

**Google**
- Consumer: the model "weighs completeness against compute time and user wait time", and research ends once "the model judges it has gathered enough information". No explicit criteria are given. — [Gemini overview](https://gemini.google/overview/deep-research/)
- Dec 2025 API: performance improved when the agent "was allowed more searches and reasoning steps". No counts are published. Benchmarks: HLE 46.4%, DeepSearchQA 66.1%, BrowseComp 59.2%. — [Google blog Dec 2025](https://blog.google/technology/developers/deep-research-agent-gemini-api/)
- Apr 2026: tiering is by product. Deep Research is "optimized for speed and efficiency" for interactive use. Max uses "extended test-time compute" for "asynchronous background jobs, such as overnight report generation", and consults "significantly more sources". — [Google blog Apr 2026](https://blog.google/innovation-and-ai/models-and-research/gemini-models/next-generation-gemini-deep-research/)
- The API docs state no search counts, token budgets, max research time or stopping rules. Tasks "can take several minutes". — [Gemini API docs](https://aistudio.google.com/docs/deep-research.md.txt)

**Perplexity**
- A typical query "performs dozens of searches, reads hundreds of sources". HLE 21.1% at launch (Feb 2025). (search summary) — [Perplexity blog](https://perplexity.ai/hub/blog/introducing-perplexity-deep-research)

**Kimi-Researcher**
- Averages 23 reasoning steps, explores over 200 URLs per task, and can run 70+ search queries per trajectory. Context management extends rollouts beyond 50 iterations. In an ablation, the model with context management used 30% more iterations. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)
- Stopping is learned: the trajectory ends at the "finish" action. γ-decay rewards shorter correct paths, and the format reward penalizes exceeding the context or iteration limit. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)
- Results: HLE 26.9% pass@1 (up from 8.6% at the start of RL) and 40.17% pass@4; xbench-DeepSearch 69% pass@1. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)

**Tongyi**
- RL excludes negative samples that "exceed a length limit without a final answer". In Heavy mode the agent chooses each round between more research and a final answer. No separate stop rule is described. — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)
- IterResearch scales to 2048 interactions, with performance rising from 3.5% to 42.5%. EAPO uses geometric reward discounting "to encourage efficient exploration". — [arXiv IterResearch](https://arxiv.org/abs/2511.07327)
- ReSum: +4.5% over ReAct without training, and a further +8.2% with ReSum-GRPO (1K training samples). — [arXiv ReSum](https://arxiv.org/abs/2509.13313)
- Scores: HLE 32.9, BrowseComp 43.4, BrowseComp-ZH 46.7, xbench-DeepSearch 75. — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)

### Inferences
- Three stopping mechanisms appear: (1) prompted tiers plus a "diminishing returns / no new info" novelty check plus hard kill limits (Anthropic); (2) a learned finish action with a step-discount reward (Kimi γ-decay, Tongyi EAPO), which trades thoroughness against length during training; (3) product-level tiers (o3 vs o4-mini, Deep Research vs Max, quota fallback) that set the compute envelope from outside the model.
- Kimi's "over-verification" example and Anthropic's "endless searching" failure suggest the same pressure from opposite sides: RL without a length penalty over-searches, and prompts without hard caps also over-search. Both makers fix it with an explicit cost term or limit.
- No maker publishes a calibrated sufficiency or confidence threshold. Every stop decision is a model judgment within a budget envelope.

### Gaps
- No published per-task search, token or subagent counts for OpenAI, Gemini or current Perplexity.
- I found no source on whether OpenAI's GPT-5.x deep research or Gemini Max use multiple subagents.
- No xAI numbers.

---

## Q3. How do they get diverse perspectives and avoid confirmation bias or one-sided sources?

### Takeaway
Anthropic is the most explicit. Diversity comes from parallel subagents with distinct, non-overlapping briefs, from "3–5 methodological approaches or perspectives" (including steelmanning) on depth-first queries, from source-quality heuristics in the subagent prompt, and from a rule to pass unresolved conflicts up to the lead. RL makers report cross-verification as an emergent behavior (Kimi) or a trained goal (Gemini Max is "trained to draw on diverse sources and weigh conflicting evidence"). OpenAI admits the model "may struggle to separate authoritative information from rumors" and gives users site allow-lists. No maker documents an explicit "search for counter-evidence" step.

### Cited Findings
- Anthropic lead prompt: for depth-first queries, "Define 3-5 different methodological approaches or perspectives" and "Deploy subagents in sequence to explore different methodologies or perspectives". The example calls for "analyzing or steelmanning different viewpoints". Breadth-first queries split into independent sub-questions. — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Anthropic lead prompt: "Avoid overlap between subagents - every subagent should have distinct, clearly separate tasks". Synthesis uses "an ensemble approach and... critical reasoning". The lead should "Note any discrepancies you observe between sources". — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Anthropic briefs must "define what constitutes reliable information or high-quality sources for this task, and list any unreliable sources to avoid", for example "Prioritize original sources over news aggregators." — [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Anthropic subagent source heuristics: watch for "news aggregators rather than original sources..., false authority, pairing of passive voice with nameless sources, general qualifiers without specifics, unconfirmed reports, marketing language..., spin language, speculation, or misleading and cherry-picked data". Speculation ("could", "may", future-tense narratives) must be labeled as such. Conflicts: "prioritize based on recency, consistency with other facts, the quality of the sources... If unable to reconcile facts, include the conflicting information in your final task report for the lead researcher to resolve." — [research_subagent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_subagent.md)
- Anthropic: the "start wide, then narrow" principle means short, broad queries first, then drilling down. The fix for early agents that favored SEO content farms over academic PDFs or personal blogs was source-quality heuristics added to the prompts. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Gemini consumer: at each step the model "looks for gaps or inconsistencies". While writing, it flags "key findings and inconsistencies" and critiques its own output several times. — [Gemini overview](https://gemini.google/overview/deep-research/)
- Gemini Deep Research (Apr 2026) is "trained to draw on diverse sources and weigh conflicting evidence", citing SEC filings and open-access peer-reviewed journals as examples. — [Google blog Apr 2026](https://blog.google/innovation-and-ai/models-and-research/gemini-models/next-generation-gemini-deep-research/)
- Kimi-Researcher emergent behaviors: when sources conflict it "cross-checks versions and refines its hypotheses". In one example it found a miscount in a translation and corrected it against the original. It cross-validates even simple questions and re-verified a candidate answer several times. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)
- xAI says DeepSearch reasons "about conflicting facts and opinions". No mechanism is described. — [xAI Grok 3](https://x.ai/news/grok-3)
- OpenAI limitation: the model "may struggle to separate authoritative information from rumors". — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- OpenAI mitigation through user control: restrict to specific sites, or "prioritize these sites, but allow full-web search". — [OpenAI Help Center](https://help.openai.com/en/articles/10500283-deep-research-in-chatgpt). API prompting guidance tells developers to request primary sources (peer-reviewed papers, WHO/CDC, regulatory and earnings reports). — [OpenAI cookbook](https://developers.openai.com/cookbook/examples/deep_research_api/introduction_to_deep_research_api)
- Tongyi Research-Synthesis mode: several independent IterResearch agents run in parallel and a Synthesis Agent merges their reports. This is an ensemble, but the blog does not frame it as perspective diversity. — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)

### Inferences
- "Diversity" in shipped systems mostly means **coverage diversity** (decomposition into distinct sub-questions or angles) plus **source-quality filtering**. It rarely means adversarial diversity. Only Anthropic's "steelmanning different viewpoints" example approaches a deliberate counter-view step, and it sits only in the depth-first branch.
- Conflict handling is "detect and escalate or flag" (Anthropic subagent → lead; Gemini flags inconsistencies) rather than a dedicated debate or counter-evidence search. In RL systems it emerges from correctness rewards that pay off for cross-checking (Kimi), with no explicit mechanism.
- Parallel subagents with fresh contexts give each brief independent context windows. This plausibly reduces anchoring on early results, but no maker measured that effect directly.

### Gaps
- No maker published a measured effect of a diversity technique on bias or one-sidedness.
- OpenAI, Google and Perplexity publish no source-quality heuristic lists.
- No primary Perplexity statement on source ranking was available (403).

---

## Q4. What failure modes do the makers report, and how did they fix them?

### Takeaway
Anthropic gives the richest list: over-spawning (50 subagents for simple queries), endless searching for sources that do not exist, duplicated work from vague briefs, subagents distracting each other, SEO-farm bias, flawed tool descriptions and synchronous bottlenecks. The fixes are prompt rules (effort tiers, detailed briefs, source heuristics), a tool-testing agent and external memory. OpenAI reports hallucination, rumor vs authority confusion, poor calibration and prompt injection. Kimi and Tongyi report RL-specific issues (non-stationary search results, context growth, entropy collapse, long-rollout efficiency) and fix them with context management, negative-sample filtering and partial rollouts. Google says the newer Max has better coverage, but its search results report the older version kept an edge on consistency and faithfulness.

### Cited Findings
- Anthropic early failures: spawning 50 subagents for simple queries; endlessly searching for nonexistent sources; subagents distracting each other with excessive updates; duplicated work and vague task division. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic duplication example: with vague briefs, one subagent researched the 2021 chip crisis while two others duplicated 2025 supply-chain searches. The fix was briefs with an objective, output format, tool and source guidance, and task boundaries. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic tool-description failure: a tool-testing agent rewrote flawed MCP tool descriptions, cutting task completion time by 40%. The tool-selection heuristic is to examine all tools, match them to intent, and prefer specialized over generic tools. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic SEO bias: human testers caught agents favoring SEO-optimized content farms over authoritative sources. Automated evals missed it, and source-quality heuristics fixed it. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic "game of telephone": subagents write outputs to an external filesystem and return lightweight references to avoid information loss through the lead. Context limits are handled by saving plans to memory, summarizing completed phases, and spawning fresh subagents with clean handoffs. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic debugging method: "think like your agents" by simulating runs step by step in the Console to see failures. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- Anthropic synchronous-execution bottleneck: one slow subagent blocks the batch. Asynchronous execution would complicate result coordination, state consistency and error propagation. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- OpenAI stated limitations: hallucination ("notably lower rate" than prior ChatGPT models), difficulty separating authority from rumor, weak confidence calibration, and formatting errors in reports and citations at launch. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- OpenAI system card PersonQA results: deep research accuracy 0.86 and hallucination rate 0.13, against GPT-4o 0.50/0.30, o1 0.55/0.20 and o3-mini 0.22/0.15. OpenAI notes the rate "overstates" hallucination because some test-set answers were out of date. — [OpenAI system card](https://cdn.openai.com/deep-research-system-card.pdf)
- OpenAI prompt injection from web pages: the model was trained to resist malicious instructions found while browsing, and system-level mitigations reduce data exfiltration even after a successful injection. The Python tool has no internet access. — [OpenAI system card](https://cdn.openai.com/deep-research-system-card.pdf)
- Kimi challenges: search results change over time; long-horizon context growth (fixed with a context-management mechanism); data scarcity (fixed with an automated QA synthesis pipeline and Pass@N filtering); GPU under-use from long rollouts (fixed with turn-level partial rollout, ≥1.5× speedup); entropy collapse (fixed by discarding some negative samples); over-verification visible in examples. — [Kimi-Researcher](https://moonshotai.github.io/Kimi-Researcher/)
- Tongyi: 128K context is "insufficient for the most complex long-horizon tasks". Partial rollouts raise off-policy and distribution-shift issues. The tool sandbox caches results, retries failed calls and falls back to backup search providers. RL is trained against an offline Wikipedia simulated environment for stability. — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)
- IterResearch names the failure modes of mono-context agents as "context suffocation and noise contamination". The fix is workspace reconstruction with an evolving report. — [arXiv IterResearch](https://arxiv.org/abs/2511.07327)
- WebWeaver names static pipelines that separate planning from evidence gathering, and monolithic generation with redundant evidence, as causes of hallucination and weak citations. The fix is a dynamic outline plus section-by-section retrieval. — [arXiv WebWeaver](https://arxiv.org/abs/2509.13312)
- Google Apr 2026: Max catches nuances that the Dec 2025 version "often missed". Search results report that the older version held an edge in internal consistency and faithfulness, but the fetched blog text did not contain that statement (it may sit in a chart image). — [Google blog Apr 2026](https://blog.google/innovation-and-ai/models-and-research/gemini-models/next-generation-gemini-deep-research/); claim seen only in (search summary) via [the-decoder](https://the-decoder.com/google-launches-deep-research-and-deep-research-max-agents-to-automate-complex-research/)

### Inferences
- The failure modes split by paradigm. Prompted multi-agent systems fail at **coordination** (over-spawning, overlap, telephone loss), and the fixes are prompt rules and artifacts. RL single agents fail at **context and training stability** (context growth, entropy collapse, rollout cost), and the fixes are memory and summarization mechanisms plus RL recipe changes.
- "Stopping too early" is not explicitly reported by any maker. The reported runaway is mostly the opposite (over-searching, over-verifying). The Anthropic "good enough answer" stop rule and RL length penalties both lean against over-search, which suggests premature stopping is the less-measured risk.

### Gaps
- No maker reports a quantified premature-stopping rate.
- Perplexity and xAI published no failure-mode analysis.

---

## Q5. How is output structured, and how is citation accuracy checked?

### Takeaway
All systems output a long cited report. Plans are visible and editable in OpenAI (current), Gemini (consumer and API `collaborative_planning`), and Tongyi Heavy (as an internal evolving report). Anthropic alone documents a **separate CitationAgent** that inserts citations after the lead writes an uncited report. Its evals grade citation accuracy with an LLM-judge rubric. OpenAI cites at sentence or passage level and returns structured annotations (character offsets plus URL), with a chain-of-thought grader used in RL training. WebWeaver (Tongyi) binds citations to an evidence memory bank at the outline stage.

### Cited Findings
- Anthropic: after the loop exits, a CitationAgent processes the documents and the report to place citations. The lead prompt forbids the lead from writing citations or reference lists. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system); [research_lead_agent.md](https://github.com/anthropics/anthropic-cookbook/blob/main/patterns/agents/prompts/research_lead_agent.md)
- Anthropic evals: started with about 20 real-usage queries, because large effect sizes made small samples enough. An LLM-as-judge rubric scores factual accuracy, citation accuracy, completeness, source quality and tool efficiency. A single judge call that outputs 0.0–1.0 plus pass/fail matched human judgment best. End-state evaluation is preferred over checking each step. Human testers remain necessary because they caught the SEO bias. — [Anthropic engineering](https://www.anthropic.com/engineering/multi-agent-research-system)
- OpenAI: cites specific sentences or passages, can embed generated graphs and website images, and shows a sidebar summarizing steps and sources. — [OpenAI launch post](https://openai.com/index/introducing-deep-research/)
- OpenAI ChatGPT (2026): the fullscreen report has a table of contents, a sources-used section and an activity history, with export to Markdown, Word or PDF. — [OpenAI Help Center](https://help.openai.com/en/articles/10500283-deep-research-in-chatgpt)
- OpenAI API: annotations carry `start_index`, `end_index`, `title` and `url`, alongside intermediate `reasoning` and `web_search_call` items. — [OpenAI cookbook](https://developers.openai.com/cookbook/examples/deep_research_api/introduction_to_deep_research_api)
- OpenAI training grader: outputs were "graded against the ground truth answers or rubrics using a chain-of-thought model as a grader". — [OpenAI system card](https://cdn.openai.com/deep-research-system-card.pdf)
- Feb 2026 ChatGPT reports include research plans, charts and expandable citations. (search summary) — [technews.tw](https://technews.tw/2026/02/11/updates-to-deep-research-in-chatgpt/)
- Gemini Dec 2025 API: "granular citations for claims", JSON-schema structured outputs, and report structure controlled through the prompt. — [Google blog Dec 2025](https://blog.google/technology/developers/deep-research-agent-gemini-api/). Apr 2026: native charts and infographics, streamed thought summaries. — [Google blog Apr 2026](https://blog.google/innovation-and-ai/models-and-research/gemini-models/next-generation-gemini-deep-research/)
- Gemini consumer: multi-page report; Canvas conversions; audio summary; "thinking panel" showing what was learned and the next action. — [Gemini overview](https://gemini.google/overview/deep-research/)
- Google released DeepSearchQA: 900 hand-crafted "causal chain" tasks across 17 fields that score both precision and recall of exhaustive answer sets. — [Google blog Dec 2025](https://blog.google/technology/developers/deep-research-agent-gemini-api/)
- Perplexity open-sourced the DRACO benchmark (Feb 2026), with a reported normalized score of 67.15% for its Deep Research. These are self-reported figures. (search summary) — [Analytics India Mag](https://analyticsindiamag.com/ai-news/perplexity-releases-advanced-deep-research-upgrade-open-sources-draco-benchmark)
- WebWeaver: the planner produces a "citation-grounded outline" linked to an evidence memory bank. The writer retrieves only the cited evidence per section, which the authors say reduces citation hallucination. — [arXiv WebWeaver](https://arxiv.org/abs/2509.13312)
- Tongyi Heavy mode keeps a "central report" that is updated each round. — [Tongyi blog](https://tongyi-agent.github.io/blog/introducing-tongyi-deep-research/)

### Inferences
- Two citation strategies coexist. **Post-hoc attribution** uses a separate agent (Anthropic CitationAgent). **Grounding by construction** has the model cite inline as trained or prompted (OpenAI annotations, WebWeaver's evidence bank). Anthropic's split keeps the writer's context free of citation bookkeeping, at the cost of an extra pass.
- No maker documents a runtime check that a cited span supports a claim (a verifier that rejects unsupported citations). Citation accuracy is measured in evals (Anthropic LLM-judge) or trained in (OpenAI rubric grader), not enforced per claim at runtime.

### Gaps
- No published citation-accuracy numbers for any commercial product.
- The Anthropic CitationAgent prompt details were not fetched (only lead and subagent prompts were). Its exact verification rules are therefore unconfirmed here.
- Perplexity's citation pipeline is not documented in any accessible primary source.
