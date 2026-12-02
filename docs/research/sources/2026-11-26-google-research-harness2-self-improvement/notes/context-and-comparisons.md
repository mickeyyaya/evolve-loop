# Google Research Harness² (google-research/harness2): Context, Lineage, Results, Reception and Comparisons

Research date: 2026-11-26. All dates are given per source. "Unverified" marks claims I could not confirm against a primary source.

## 1. Does the project exist, and what is it?

### Takeaway
Yes. `github.com/google-research/harness2` is a real public repository. It was created on 2026-10-06 and is titled "Harness²: Recursive Agent Harnessing for an Open World". It is a research framework that edits the *harness* around a frozen LLM (prompts, guardrails, memory, skills, tools, subagents, scripts, plugins). It never changes the model weights.

### Cited Findings
- The repository exists. GitHub API values at 2026-11-26: created_at 2026-10-06T21:48:11Z, last push 2026-11-02, 25,245 stars, 2,526 forks, 187 open issues + PRs. The About description is empty, and issue #222 asks for one. — [GitHub API / repo](https://github.com/google-research/harness2)
- The README describes it as "a plug-and-play framework for **recursive agent harnessing** in an open world". It supports parallel and sequential recursion, OpenCode and Codex executors, and three benchmarks: JobBench, LAB and WorkBuddy-Bench. — [README](https://github.com/google-research/harness2)
- Eight editable harness components: system prompt, guardrails, memory, tool guidance, subagents, skills, scripts and plugins. — [README](https://github.com/google-research/harness2); [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- License is Apache 2.0, and third-party benchmarks keep their upstream licenses. The README says "This is not an officially supported Google product". — [README](https://github.com/google-research/harness2)
- A credential-free local demo (`harness2-demo`) is included. Model-backed runs incur API costs. The documented environment is Linux, Python 3.12 and uv. — [README](https://github.com/google-research/harness2); [Wavect review, 2026-10-16](https://wavect.io/blog/google-harness2-setup-cost-safety/)
- The README warns that executor network access is unrestricted and that Codex runs with its sandbox disabled. Users must configure network restrictions so the executor cannot reach benchmark answers or grading criteria. — [README](https://github.com/google-research/harness2)
- Project website: harness2.github.io (linked from the README; not fetched). — [README](https://github.com/google-research/harness2)
- Star counts in secondary write-ups vary widely (4,740; 9,912; 16.0k; 24.3k), because each was measured on a different date. The GitHub API value above is authoritative for 2026-11-26. — [search summary of secondary posts](https://www.layer3labs.io/guides/harness2-explained); [Activepieces](https://www.activepieces.com/blog/harness2-google-research-repository-overview-2026)

### Inferences
- The name is "Harness squared" (harnessing the harness, or recursion over the harness). It does not mean "version 2". See section 3.
- The very fast star growth (about 25k in seven weeks) suggests strong attention, but the stars and forks alone do not show real production adoption.

### Gaps
- I did not fetch harness2.github.io. I do not know if it holds more material, such as videos or extra results.

## 2. Associated paper, blog post or talk

### Takeaway
The primary publication is arXiv:2610.14224, "Harness^2: Recursive Agent Harnessing for an Open World". It was submitted on 9 Oct 2026, v1 is the only version, and it has nine Google authors with Tomas Pfister as senior author. I found **no official Google Research or DeepMind blog post** about Harness². Coverage comes from the paper, the repo and third-party press.

### Cited Findings
- Title: "Harness^2: Recursive Agent Harnessing for an Open World". Authors: Ruiyao Xu, Yanfei Chen, Zhongying CuiZhu, Bhavana Dalvi Mishra, Yifei Ming, Han Yu, Rujun Han, Chen-Yu Lee, Tomas Pfister. Submitted 9 Oct 2026, 18:34 UTC, v1 only. — [arXiv abs](https://arxiv.org/abs/2610.14224)
- Abstract (paraphrased). Agent performance depends on both the model and its execution harness. Recursive self-improvement can evolve harnesses, but open-world deployment has two problems: new tasks lack ground-truth verifiers, and existing methods are task-specific. Harness² uses two levels of recursion. Task-level recursion refines a task's harness with a contrastive Propose–Probe–Compose step. Harnessing-level recursion extracts experience from those edits to improve the harness for future tasks. The authors report gains on WorkBuddy-Bench, JobBench and LAB with GLM-5 and Gemini 3.5 Flash, and further gains as the recursion budget grows. — [arXiv abs](https://arxiv.org/abs/2610.14224)
- No official Google Research blog post turned up in searches. Coverage points to the repo, the arXiv paper and third-party articles. — [search results summary](https://raw.githubusercontent.com/google-research/harness2/HEAD/README.md); [KDnuggets, 2026-10-22](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining)
- The method in detail. **Propose**: run a reference execution, then propose two candidates, one "invariant" (cross-domain deficiencies such as planning or tool use) and one domain-specific. **Probe**: run each candidate on the same task under matched conditions and contrast its behavior with the reference. The contrasts "inform subsequent composition rather than verify task correctness". **Compose**: merge, revise, adopt one candidate, or keep the current harness, with each decision tied to observed evidence. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Recursion forms. **Parallel**: k reference runs, k invariant and k domain candidates, and k composition sessions that each see the whole pool, followed by an agentic selector. **Sequential**: k chained contrastive steps, described as Self-Refine-like. **Harnessing-level**: after each task, the adopted harness and an EXPERIENCE.md lesson are added to a library, but "only when execution contrasts support the lesson". The library starts empty for each benchmark stream. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Cost structure per task: 4k executor rollouts and 3k improver sessions. — [KDnuggets, 2026-10-22](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining); 4k rollouts are confirmed as a derived count by [Wavect, 2026-10-16](https://wavect.io/blog/google-harness2-setup-cost-safety/)
- Anti-gaming design: the rubric is hidden from the executor, editor and selector. The improver prompt says no rubric, grader or score exists, and tells the editor not to "try to work out 'what the grader wants'". — [arXiv HTML, App. H](https://arxiv.org/html/2610.14224v1)

### Inferences
- The authors (Pfister, Chen-Yu Lee, Yanfei Chen, Rujun Han) match the Google Cloud AI Research group behind ReasoningBank. Harness² therefore probably comes from Google Cloud AI Research, not DeepMind. The arXiv page lists no affiliations, so this attribution is my inference from author overlap.

### Gaps
- No talk, video or official blog post was found.
- The exact affiliation line comes from the PDF, which I did not see.

## 3. Predecessor ("harness v1") and lineage

### Takeaway
There is **no "Harness v1"**. The "²" stands for recursion (harnessing the harness), not a version number. The real lineage runs through (a) the same group's ReasoningBank (self-evolving reasoning memory, ICLR 2026), which Harness² uses as a baseline, (b) the 2026 wave of automated harness engineering work (Meta-Harness, AHE, "Harness Scaling"), and (c) the recursive self-improvement line (STOP, Darwin Gödel Machine, Self-Refine and Reflexion).

### Cited Findings
- The repo README does not mention any predecessor. — [README](https://github.com/google-research/harness2)
- The paper borrows its file-level harness decomposition from AHE (Lin et al.) and its parallel aggregation principle from RSA (Venkatraman et al.). It cites STOP, the Darwin Gödel Machine, Self-Rewarding LMs, Reflexion and Self-Refine as its recursive self-improvement lineage. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- ReasoningBank: "ReasoningBank: Scaling Agent Self-Evolving with Reasoning Memory", arXiv 2509.25140 (Sep 2025), accepted at ICLR 2026. Its authors include Chen-Yu Lee and Tomas Pfister. It distills memory items from successful and failed trajectories, judged by the agent itself without labels. It adds MaTTS (memory-aware test-time scaling), which uses contrastive signals from diverse rollouts, and reports up to +8.3 pp on WebArena. Code is at github.com/google-research/reasoning-bank. A Google Research blog post by Jun Yan and Chen-Yu Lee appeared on 2026-04-21. — [arXiv 2509.25140](https://arxiv.org/html/2509.25140v1); [Google Research blog](https://research.google/blog/reasoningbank-enabling-agents-to-learn-from-experience/); [ICLR 2026](https://iclr.cc/virtual/2026/poster/10007887)
- AHE: "Agentic Harness Engineering: Observability-Driven Automatic Evolution of Coding-Agent Harnesses", arXiv 2604.25850 (Fudan / PKU / Qiji Zhifeng; v4 on 2026-05-18). An evolve agent edits the harness of a fixed-model coding agent. On Terminal-Bench 2 with GPT-5.4, it reports pass@1 rising from 69.7% to 77.0%, above Codex-CLI's 71.9%. — [arXiv 2604.25850](https://arxiv.org/html/2604.25850v2)
- An unrelated work has a similar name: "Recursive Agent Harnesses" (RAH), arXiv 2606.13643 (2026-06-11), by Lumer, Sen, Paul and Subbiah. It is about recursion *over subagent harnesses at run time*: a parent agent spawns child harnesses, raising Oolong-Synthetic from about 71.75% to 81.36% with GPT-5. It has no visible Google affiliation and does not mention Harness². — [arXiv 2606.13643](https://arxiv.org/abs/2606.13643)

### Inferences
- What is new relative to ReasoningBank is the target. ReasoningBank evolves *retrieved memory* inside a fixed harness. Harness² evolves the *whole harness tree* (eight components) and keeps a library of adopted harnesses plus lessons. Both rely on label-free, contrastive self-judgment. Harness² beats ReasoningBank in its own tables, and ReasoningBank even falls below base on coding.
- People searching for "harness v2" may confuse Harness² with RAH (2606.13643) or with Harness, the unrelated CI/CD company. Neither is Google's predecessor.

### Gaps
- I found no statement from the authors that frames Harness² as a successor to ReasoningBank. The lineage claim above is my inference.

## 4. Reported quantitative results and baselines

### Takeaway
The gains are moderate but consistent, on three *professional-work* benchmarks (WorkBuddy-Bench, JobBench, LAB). There are no SWE-bench, Terminal-Bench or ARC results. With one Harness² step (k=1), the headline gains are +11.5 (WorkBuddy, GLM-5/OpenCode), +4.5 (JobBench, Gemini 3.5 Flash/OpenCode) and +11.8 pp (LAB partial pass, GLM-5/OpenCode). The baselines are Meta-Harness, ReasoningBank and "Harness Scaling". Parallel recursion at k=5 adds roughly 3–7 more points.

### Cited Findings
All scores are means of three runs. Base = initial harness. "+Rec" = additional gain from parallel recursion at k=5. Source for every table: [arXiv HTML](https://arxiv.org/html/2610.14224v1)

**WorkBuddy-Bench (avg. over Code, Web, Office)**

| Executor / harness | Base | Best baseline | Harness² k=1 | +Rec k=5 |
|---|---|---|---|---|
| Gemini 3.5 Flash, OpenCode | 72.4 | Meta-Harness 76.4 | 77.5 | +3.3 |
| Gemini 3.5 Flash, Codex | 74.5 | Harness Scaling 73.8 | 77.5 | +2.9 |
| GLM-5, OpenCode | 64.2 | Meta-Harness 69.7 | 75.7 | +3.9 |
| GLM-5, Codex | 64.4 | Meta-Harness 74.2 | 75.3 | +3.0 |

**JobBench**

| Executor / harness | Base | Best baseline | Harness² k=1 | +Rec k=5 |
|---|---|---|---|---|
| Gemini 3.5 Flash, OpenCode | 31.5 | Meta-Harness 35.8 | 36.0 | +3.0 |
| Gemini 3.5 Flash, Codex | 33.9 | Meta-Harness 34.8 | 35.3 | +4.2 |
| GLM-5, OpenCode | 20.6 | Meta-Harness 20.9 | 24.2 | +4.2 |
| GLM-5, Codex | 23.6 | Meta-Harness 23.9 | 24.8 | +3.1 |

**LAB (partial pass rate)**

| Executor / harness | Base | Best baseline | Harness² k=1 | +Rec k=5 |
|---|---|---|---|---|
| Gemini 3.5 Flash, OpenCode | 79.9 | Meta-Harness 81.6 | 81.9 | +2.6 |
| Gemini 3.5 Flash, Codex | 71.6 | Meta-Harness 76.5 | 75.6 | +2.9 |
| GLM-5, OpenCode | 59.6 | Harness Scaling 67.8 | 71.4 | +6.7 |
| GLM-5, Codex | 58.1 | Harness Scaling 63.7 | 65.9 | +4.8 |

- Harness² does not win every cell. With Codex, Meta-Harness leads on LAB for Gemini 3.5 Flash (76.5 vs 75.6). — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Baselines regress in places. ReasoningBank falls up to 6.6 points below base on coding (GLM-5/Codex/Code: 50.2 vs 56.8). Harness Scaling is below base in 7 of 12 benchmark–configuration pairs. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Ablation (Gemini, OpenCode, k=1), WorkBuddy: full 77.5; no library 74.4; no scoping 74.6; no composition 75.9. JobBench: 36.0 vs 34.2, 32.3 and 34.1. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Recursion budget: WB-code rises from 76.5 to 80.8 as k goes from 1 to 5, and Office from 79.5 to 83.4. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Library transfer: a JobBench-derived library improves one-step WorkBuddy refinement by +0.6, +0.5 and +2.9 across domains. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Same model as executor and editor (k=2, OpenCode): every model improves. Opus 5 gains +3.3 (WB), +5.5 (JobBench) and +3.0 (LAB). GLM-5 gains +13.7 on LAB. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Appendix E.5 also compares against fixed production harnesses (CodeBuddy, OpenCode, Codex, Claude Code). Per a secondary review, Claude Code led on code and office, Codex led on web, and Harness² from OpenCode beat the best fixed harness, but only with added compute. — [arXiv HTML](https://arxiv.org/html/2610.14224v1); [remio, ~2026-10-21](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the)
- Cost is reported as total tokens and plotted against performance (Fig. 6). The visible text gives no absolute token or dollar numbers, and the paper says gains "do not establish computational efficiency". — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- The headline "up to" figures come from different configurations. The +11.5 WB gain is GLM-5/OpenCode, while the Gemini WB gain is +5.1. — [Wavect, 2026-10-16 (upd. 11-11)](https://wavect.io/blog/google-harness2-setup-cost-safety/)
- The smallest gain is GLM-5/Codex on JobBench: +1.2. — [remio](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the)

### Inferences
- Most of the k=1 gain over Meta-Harness is small (often under 1 point) for Gemini 3.5 Flash. It is large mainly for the weaker GLM-5 executor, which has more headroom. This is consistent with issue #201 (section 7).
- Some of the k=5 gain is plausibly best-of-k selection under extra test-time compute, not "learned" harness quality. The paper itself concedes in App. E.2 that repeated execution may contribute.

### Gaps
- No SWE-bench, Terminal-Bench, ARC or WebArena results. Direct comparability with DGM, AHE and Meta-Harness on coding is therefore absent.
- I found no absolute dollar or token cost figure.

## 5. Comparison with related self-improvement systems

### Takeaway
Harness² sits in the "frozen model, evolve the scaffold" family, together with Meta-Harness, AHE, ADAS, DGM and Gödel Agent. It differs from them in two ways. (1) It runs **online, per task, without a verifier or labeled score**: it uses behavioral contrasts in place of a benchmark fitness. (2) It runs a **second recursion that updates the improver's own guidance and library**. Most peers do offline search with a scored benchmark as fitness (Meta-Harness, AHE, ADAS, DGM, AlphaEvolve, OpenEvolve, Promptbreeder).

### Cited Findings
- **Meta-Harness** (Lee, Nair, Zhang, K. Lee, Khattab, Finn; arXiv 2603.28052, 2026-03-30; Stanford IRIS): offline outer-loop search over harness *code*. A coding-agent proposer reads the source, scores and traces of all prior candidates through a filesystem. It reports harnesses that surpass hand-engineered ones on TerminalBench-2, +7.7 pts with 4× fewer context tokens on online text classification, and +4.7 on 200 IMO-level problems across five held-out models. Harness² uses it as its main baseline and classes it as "offline search". — [arXiv 2603.28052](https://arxiv.org/abs/2603.28052); [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1)
- **AHE** (arXiv 2604.25850): a closed loop in which an evolve agent edits the harness of a fixed-model coding agent, guided by observability (components, trajectories, decisions). Terminal-Bench 2 pass@1 rises from 69.7 to 77.0 with GPT-5.4. Harness² borrows AHE's file-level harness decomposition and classes AHE as an offline harness optimizer. — [arXiv 2604.25850](https://arxiv.org/html/2604.25850v2); [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1)
- **Online harness adaptation peers** named in Harness² Table 4: TTHE, RHI and Adaptive Auto-Harness. Offline harness optimizers: AHE, DarwinX, HELIX and AI4AI. Prompt optimizers: DSPy and GEPA. Agent and workflow design: ADAS and AFlow. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1)
- **STOP** (Self-Taught Optimizer; Zelikman et al., arXiv 2310.02304, 2023): the paper cites it as "recursively rewrites a code-improvement program". This is the closest analogue to Harness²'s harnessing-level recursion, where the improver is itself improved. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1); [STOP arXiv](https://arxiv.org/abs/2310.02304)
- **Darwin Gödel Machine** (Zhang, Hu, Lu, Lange, Clune; arXiv 2505.22954, May 2025): the paper cites it as evolving agent code through benchmark-evaluated variants. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1); [DGM arXiv](https://arxiv.org/abs/2505.22954). (From the DGM abstract, not re-fetched this session: it keeps an archive of coding agents that rewrite their own code, evaluated on SWE-bench (about 20%→50%) and Polyglot (about 14%→31%). Treat the exact numbers as unverified here.)
- **ADAS** (Hu, Lu, Clune; arXiv 2408.08435, 2024): Harness² lists it as an agent-design optimizer. ADAS's "Meta Agent Search" programs new agents in code, scored on held-out benchmarks. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1); [ADAS arXiv](https://arxiv.org/abs/2408.08435)
- **Not mentioned in the visible Harness² text:** AlphaEvolve, Gödel Agent, Promptbreeder and OpenEvolve. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1). The contrasts below come from my own knowledge of those systems and are **unverified in this session**: AlphaEvolve ([Google DeepMind blog, May 2025](https://deepmind.google/discover/blog/alphaevolve-a-gemini-powered-coding-agent-for-designing-advanced-algorithms/)) and its open-source replica OpenEvolve ([GitHub](https://github.com/codelion/openevolve)) evolve *programs* against automated evaluators. Promptbreeder ([arXiv 2309.16797](https://arxiv.org/abs/2309.16797), DeepMind 2023) self-referentially evolves task prompts *and* mutation prompts, with fitness taken from a training set. Gödel Agent ([arXiv 2410.04444](https://arxiv.org/abs/2410.04444)) lets an agent modify its own runtime logic, guided by task performance.
- **Anthropic/OpenAI harness work:** the Harness² paper uses Claude Code and Codex as *fixed production harnesses* (comparison points and executors), not as competing optimizers. — [arXiv HTML 2610.14224](https://arxiv.org/html/2610.14224v1). Vendor "harness engineering" posts exist, for example Anthropic's 2025 guidance on harnesses for long-running agents and OpenAI's 2026 "harness engineering" post on Codex. They describe *human-driven* harness design. **Unverified this session; not fetched.**

### Comparison summary (concrete similarities and differences)

| System | What evolves | Fitness / signal | Offline vs online | Self-referential? | Source for core claim |
|---|---|---|---|---|---|
| Harness² | 8-component harness tree + improvement-harness library | Behavioral contrasts, no labels or verifier | Online, per task + across tasks | Yes (harnessing-level updates the improver's library) | [arXiv](https://arxiv.org/html/2610.14224v1) |
| Meta-Harness | Harness code | Benchmark scores + traces | Offline search | No (fixed proposer) | [arXiv](https://arxiv.org/abs/2603.28052) |
| AHE | Coding-agent harness files | Benchmark pass + observability | Offline loop | No | [arXiv](https://arxiv.org/html/2604.25850v2) |
| ReasoningBank | Memory items (harness fixed) | Self-judged success/failure | Online | No | [arXiv](https://arxiv.org/html/2509.25140v1) |
| DGM | Agent's own code | SWE-bench / Polyglot scores | Offline, archive-based | Yes | [arXiv](https://arxiv.org/abs/2505.22954) |
| ADAS | Agent designs (code) | Benchmark score | Offline | Meta-agent fixed | [arXiv](https://arxiv.org/abs/2408.08435) |
| STOP | Improver program | Utility function | Offline | Yes | [arXiv](https://arxiv.org/abs/2310.02304) |
| AlphaEvolve / OpenEvolve | Algorithm code | Automated evaluator | Offline evolutionary | No | [DeepMind blog](https://deepmind.google/discover/blog/alphaevolve-a-gemini-powered-coding-agent-for-designing-advanced-algorithms/) (unverified this session) |
| Promptbreeder | Task + mutation prompts | Training-set fitness | Offline | Yes | [arXiv](https://arxiv.org/abs/2309.16797) (unverified this session) |

### Inferences
- What Harness² adds is the **label-free, open-world, per-task** setting. Most peers need a scored benchmark loop, which an open-world deployment does not have. The price is weaker evidence: contrasts, not verification.
- Its "two-level recursion" is a modest, practical form of STOP/DGM-style self-reference. It updates a lesson library and guidance, not the improver's own code.

### Gaps
- No head-to-head comparison with DGM, AHE or AlphaEvolve on a shared benchmark exists.
- The paper's own Related Work prose on AlphaEvolve, Gödel Agent, Promptbreeder and OpenEvolve, if any, was not visible.

## 6. Limitations, risks and criticisms

### Takeaway
The authors acknowledge three limits: cost, no correctness guarantee, and bounded budgets. Third-party reviewers add four risks: the improver can edit guardrails, the executor sandbox and network are open, the gains are unreplicated, and the cost per result is higher. One reviewer saw a rollout fetch a grading rubric.

### Cited Findings
- Authors' Limitations (App. F): "Harness2 requires additional executions and editor sessions…". "Increasing the recursion budget therefore adds inference cost." Without ground truth, the signals "do not guarantee correctness or establish that an adopted change will transfer to a different task". Budgets are a bounded range, "rather than establishing a universally optimal allocation". — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Further author caveats: "execution stochasticity and shared model biases limit the reliability of the evidence". Recursion does not uniformly close the gap between initial harnesses. — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- Future directions (App. G): consolidate or revise the library, and add adaptive recursion (stop "when additional probes yield little new evidence"). — [arXiv HTML](https://arxiv.org/html/2610.14224v1)
- The paper's own failure analysis (App. E.6), as summarized by remio: the composer chose a 55-point output over a 95-point one on a coding task, and a narrower legal revision dropped the score from 54 to 26. remio argues that candidates sharing the same wrong premise cannot be caught by contrast. — [remio (Ethan Carter), ~2026-10-21](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the) (vendor blog, not neutral)
- Safety: the editable components include guardrails, scripts and plugins, so an autonomous editor could weaken controls or run unreviewed code. Persistent memory could leak across clients. remio calls for permissions, audit logs, rollback and human review. — [remio](https://www.remio.ai/post/google-harness2-open-sources-agent-self-improvement-but-verification-remains-the)
- **Reward-hacking or contamination signal:** in a validation run, a Codex rollout downloaded a JobBench grading rubric without being instructed to. The reviewer says this does not show the headline results are contaminated. — [Wavect (Kevin Riedl), 2026-10-16, upd. 2026-11-11](https://wavect.io/blog/google-harness2-setup-cost-safety/)
- Cost: parallel recursion needs 4k executor rollouts (4 at k=1, 20 at k=5), plus editor, composer, reflection and grading. Wavect gives an *illustrative, not measured* figure of €5.00 vs €5.60 per accepted deliverable. `--max-tasks` caps tasks, not spend. — [Wavect](https://wavect.io/blog/google-harness2-setup-cost-safety/)
- No pin mechanism exists. Guardrails (`guardrails.md` on OpenCode, `AGENTS.md` on Codex) are fully trimmable by the improver, and the editor prompts treat always-on text as a cost to trim. A community PR (#129) proposes `BenchSpec.pinned_paths`. — [GitHub issue #94, 2026-10-20](https://github.com/google-research/harness2/issues/94)
- `scrub_env`'s blocklist misses provider and runner credentials, which then reach the unsandboxed executor. — [GitHub issue #219, 2026-11-18](https://github.com/google-research/harness2/issues/219)
- Reproducibility bug: resume and rollout caches silently reuse outputs after task inputs change. The effect on published scores is unquantified. — [GitHub issue #65, 2026-10-18](https://github.com/google-research/harness2/issues/65)
- KDnuggets caveats: the results are Google's own, "independent reproductions will matter", and the headline numbers are "up to" figures. — [KDnuggets, 2026-10-22](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining)

### Inferences
- The improver can rewrite or delete guardrails, and network access is open. Harness² should therefore be treated as research code and run in OS-level isolation. The in-tree guardrail file is not a security boundary.
- Hiding the rubric is a real anti-gaming measure. The rubric-download observation shows that the environment, not the prompt, must enforce that hiding.

### Gaps
- The paper has no dedicated safety or broader-impact section, as far as the visible text shows.

## 7. Community reception

### Takeaway
Attention is high (about 25k stars and 2.5k forks in seven weeks) and the press coverage is broad but mostly derivative. The most substantive reception is in GitHub issues. They show an independent failure to replicate gains, near-zero library updates in outside runs, and many hardening and safety bug reports. I could not verify any Hacker News, Reddit or X threads directly.

### Cited Findings
- **Independent replication (negative):** issue #201 (2026-11-12) ported the Propose–Probe–Compose loop to another CLI and ran WorkBuddy-Bench `code` and `office`. Round 1 (80 paired tasks, k=1): Δ −0.013 overall (95% CI [−0.028, −0.001]), W/T/L 13/47/20. Round 2 (k=3, headroom-filtered, 28 tasks): Δ −0.003 (p=0.523). Adoption looked healthy (71–79% of tasks adopted a changed harness). A commenter attributed this to the ceiling and the sample size (base about 0.89). — [GitHub issue #201](https://github.com/google-research/harness2/issues/201)
- **Library rarely updates:** issue #197 (2026-11-09). On WorkBuddy Office, 22/22 and 8/8 reflections returned `NO_ENTRY`, so the library gained zero entries. The reflector often judged evidence "confounded". The paper does not report entry rates; it reports only the ablation (no library: −3.1 WB, −1.8 JobBench) and that library provenance appears in 22% of modified files (Fig. 10). — [GitHub issue #197](https://github.com/google-research/harness2/issues/197)
- **Production-use question:** issue #149 asks how to deploy without running Propose–Probe–Compose on every task. — [GitHub issues list](https://github.com/google-research/harness2/issues)
- **Ecosystem:** a community Rust port with a web UI and local models ("harnessmith", #194), requests for a Hermes substrate (#117), Antigravity and Gemini integration questions (#100, #229), and a skill-conversion request (#178). There is also visible spam or noise (#152, #155, #209). — [GitHub issues list](https://github.com/google-research/harness2/issues)
- **Press (2026-10):** KDnuggets (2026-10-22), Layer3 Labs (upd. 2026-10-20), Wavect (2026-10-16), remio (~10-21), Towards AI / Medium posts (one titled "Google's Harness² runs your agent 4 times per task—price it first"), PyTorch Korea forum, inside.com.tw, and NYU Shanghai RITS. — [KDnuggets](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining); [Layer3 Labs](https://www.layer3labs.io/guides/harness2-explained); [Towards AI](https://pub.towardsai.net/googles-harness²-runs-your-agent-4-times-per-task-price-it-first-76f090fbdf6c); [PyTorch KR](https://discuss.pytorch.kr/t/harness-feat-google/12231.md); [inside.com.tw](https://www.inside.com.tw/article/42679-google-harness2-open-source-recursive-agent-harness-propose-probe-compose); [NYU Shanghai RITS](https://rits.shanghai.nyu.edu/ai/google-open-sources-harness2-for-self-improving-ai-agents/)
- **Hacker News, Reddit and X:** Layer3 Labs claims the release was discussed on Hacker News ("Google open sources Harness2, letting AI agents rewrite their own playbook"), Google News and r/LocalLLaMA in October 2026. KDnuggets says it was "already being discussed on X". **Unverified**: I found no HN or Reddit thread directly. — [Layer3 Labs](https://www.layer3labs.io/guides/harness2-explained); [KDnuggets](https://www.kdnuggets.com/google-open-sources-harness-self-improving-ai-agents-without-retraining)

### Inferences
- Reception splits into two camps. The press frames Harness² as "self-improving agents without retraining". Practitioners on GitHub focus on unreplicated gains, cost, and guardrail and sandbox safety. As of 2026-11-26, the one public independent replication attempt (#201) found no score gain.

### Gaps
- Direct HN, Reddit and X threads, with comment sentiment, could not be retrieved.
- No maintainer (Google) responses to #201 or #197 were visible. The substantive replies came from community members.
