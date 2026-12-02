# Academic literature (2023 to Nov 2026): adaptive breadth, depth, stopping and diversity in LLM research/search agents

Conventions in these notes:
- "Measured" = a number the paper reports from its own experiments, read on the primary arXiv page or HTML full text.
- "Author claim" = qualitative claim in the abstract without a number I could check.
- "(search summary)" = seen only in a search-engine summary, not on the primary page.
- "Inference" = my own reasoning, kept in the Inferences subsections.
- Many 2026 items are arXiv preprints. Venue is given only where the arXiv page states it.

## 1. Adaptive retrieval and stopping: which stopping signals work, and with what measured gains?

### Takeaway
Agents fail at the stop decision in BOTH directions, and under-search (stopping too early) is at least as common as over-search for capable agents. The stop signals with the best measured results are (a) explicit coverage of required claims/sub-questions by gathered evidence (HALT), (b) answer stability across rounds plus a calibrated logit-based confidence (TASR), and (c) a verifier that checks each constraint and chooses SUCCESS / CONTINUE / PIVOT (BATS). Verbalized confidence is close to useless as a stop signal, and token-uncertainty triggers (FLARE, DRAGIN) save many calls but lose accuracy.

### Cited Findings

Early adaptive retrieval (2023-2024)
- FLARE (2023, EMNLP 2023): predicts the next sentence, and retrieves and regenerates only if the draft sentence has low-confidence tokens; author claim of "superior or competitive" results on 4 long-form tasks (no numbers on abstract page) — [FLARE, arXiv 2305.06983](https://arxiv.org/abs/2305.06983)
- Self-RAG (2023): the LM emits "reflection tokens" to decide on retrieval and to critique retrieved passages and its own generations; 7B and 13B models — [Self-RAG, arXiv 2310.11511](https://arxiv.org/abs/2310.11511)
- IRCoT (2022 preprint, ACL 2023): interleaves retrieval with each chain-of-thought sentence; measured retrieval up to +21 points and QA up to +15 points on HotpotQA, 2WikiMultihopQA, MuSiQue, IIRC with GPT-3 — [IRCoT, arXiv 2212.10509](https://arxiv.org/abs/2212.10509)
- Adaptive-RAG (2024, NAACL 2024): a small classifier routes each query to no-retrieval, single-step or multi-step (IRCoT) retrieval — [Adaptive-RAG, arXiv 2403.14403](https://arxiv.org/abs/2403.14403). Measured (Table 1, averages over 6 QA datasets) — [Adaptive-RAG full text](https://arxiv.org/html/2403.14403):
  - GPT-3.5: Adaptive-RAG F1 50.91 at 1.03 steps / 1.46x time vs IRCoT F1 50.87 at 2.81 steps / 3.33x time; single-step F1 46.99; no-retrieval F1 48.56.
  - FLAN-T5-XL: Adaptive-RAG F1 46.94 at 2.17 steps / 3.60x vs IRCoT F1 48.85 at 4.69 steps / 8.81x.
  - The complexity classifier is only 54.52% accurate overall (30.52% on "no retrieval", 66.28% "one", 65.45% "multi"). An oracle classifier raises GPT-3.5 F1 to 62.80 at 0.50 steps, and FLAN-T5-XL F1 to 56.28. So routing gives IRCoT-level accuracy at about one third of the steps, and the classifier is the bottleneck.
  - Self-RAG in the same table scored far lower (GPT-3.5 setting EM 10.87), but the authors note it was trained on LLaMA2 and is not directly comparable.

RL-trained search agents (2025): learned when to search, no explicit stop rule
- Search-R1 (2025): RL with search tokens, retrieved-token masking and outcome reward; author-reported improvement over RAG baselines of 41% (Qwen2.5-7B) and 20% (Qwen2.5-3B) on 7 QA datasets (page does not say relative vs absolute) — [Search-R1, arXiv 2503.09516](https://arxiv.org/abs/2503.09516)
- R1-Searcher (2025): two-stage outcome-only RL to invoke search; author claim it beats strong RAG methods including GPT-4o-mini (no numbers on page) — [R1-Searcher, arXiv 2503.05592](https://arxiv.org/abs/2503.05592)
- ReSearch (2025, NeurIPS 2025): search as a step inside the reasoning chain, RL without supervised reasoning data, Qwen2.5-7B/32B; reflection and self-correction emerge (author claim) — [ReSearch, arXiv 2503.19470](https://arxiv.org/abs/2503.19470)
- Search-o1 (2025): large reasoning model triggers search "when LRMs encounter uncertain knowledge points"; a Reason-in-Documents module condenses retrieved pages before they enter the chain — [Search-o1, arXiv 2501.05366](https://arxiv.org/abs/2501.05366)
- DeepResearcher (2025): end-to-end RL in the real open web; author-reported gains of up to 28.9 points over prompt-engineering baselines and up to 7.2 points over RAG-environment RL agents; emergent behaviors include planning, cross-validation across sources, self-reflection, and "honesty" (saying it cannot find a definitive answer) — [DeepResearcher, arXiv 2504.03160](https://arxiv.org/abs/2504.03160)
- WebSailor (2025): trains on synthesized high-uncertainty tasks (structured sampling + information obfuscation), RFT cold start, DUPO RL; author claim that success depends on the ability "to systematically reduce extreme uncertainty" — [WebSailor, arXiv 2507.02592](https://arxiv.org/abs/2507.02592)
- WebDancer (2025): browsing-data construction, trajectory sampling, SFT cold start, then RL; no numbers on the abstract page — [WebDancer, arXiv 2505.22648](https://arxiv.org/abs/2505.22648)

Measured over-search and under-search
- "Search Wisely" (2025 preprint): over-search = a search step whose answer the model could have produced from its own knowledge; under-search = a non-search step that answers wrongly. Measured: R1-Searcher could have answered without searching in 20.2% of its search steps, and its non-search steps had a 63% error rate; Search-R1: 27.7% and 33.98%. Their beta-GRPO (reward 1 only if correct AND the minimum token probability of each search query exceeds beta = 0.4) on Qwen2.5-3B raised average EM over 7 QA sets from 0.309 to 0.344, cut over-search 21.10% -> 19.89% and under-search 42.04% -> 34.71% — [Search Wisely, arXiv 2505.17281](https://arxiv.org/html/2505.17281v2)
- Over-Searching in Search-Augmented LLMs (2026, EACL 2026): search helps accuracy on answerable queries but hurts abstention on unanswerable ones; over-searching is worse in complex reasoning models and deep research systems, worse under noisy retrieval, and compounds across turns; negative evidence in the retrieved set improves abstention; proposes Tokens Per Correctness (TPC) metric and OverSearchQA dataset (qualitative on the abstract page; no rates seen) — [arXiv 2601.05503](https://arxiv.org/abs/2601.05503)
- DAS, "To Search or Not to Search" (2026 preprint; repo name suggests WWW 2026): diagnoses decision-boundary errors by comparing factual and counterfactual trajectories (answer now vs keep searching) at each step, then aligns the policy with preference optimization; author claim that boundary errors are common in state-of-the-art agents and DAS reduces both error types (no numbers on the abstract page) — [DAS, arXiv 2602.03304](https://arxiv.org/abs/2602.03304)
- SeekBench (2025 preprint): 190 expert-annotated traces, 1,800+ steps; tests whether agents are calibrated about whether current evidence is sufficient to answer — [SeekBench, arXiv 2509.22391](https://arxiv.org/abs/2509.22391). That RL-trained agents trade overconfident answering against overcautious abstention, with Search-R1 the most conservative, is (search summary) only.

Evidence-sufficiency / coverage stopping (strongest measured stop rule found)
- HALT (2026, Findings of EMNLP 2026): stops "only when cumulative evidence supports each required claim" (claims generated from the question, or gold supporting facts as a diagnostic); training-free — [HALT, arXiv 2608.02009](https://arxiv.org/abs/2608.02009). Measured (Self-Ask agent, Qwen2.5-3B/7B, max 8 loops, n = 1000 per dataset) — [HALT full text](https://arxiv.org/html/2608.02009):
  - 3B, generated claims: loops -17% (2Wiki, EM +0.3 pp), -18% (HotpotQA, EM -0.1), -2% (MuSiQue, EM -0.1), all pass non-inferiority. Gold claims: -37% / -45% / -20% loops.
  - Under-search: for the 7B agent, the coverage criterion is NOT met at the agent's own native stop on 51% (HotpotQA), 64% (2Wiki), 79% (MuSiQue) of questions. Forcing continuation on the HotpotQA under-covered subset raised EM 0.162 -> 0.323 (+16.0 pp). Population-level EM gains from forced continuation (gold claims): +8.2 pp HotpotQA, +2.7 2Wiki, +4.3 MuSiQue.
  - Baselines: a zero-shot LLM sufficiency judge saved 10-28% of loops; HALT was non-inferior to it on all three sets and +1.9 F1 on HotpotQA. Trained sufficiency stoppers (V-StopRAG, V-SIMRAG) saved about 0%. FLARE cut loops 72-79% and DRAGIN-approx 38-50%, but both failed EM non-inferiority (FLARE lost up to 6.3 pp EM on HotpotQA).
  - The authors attribute gains to claim-evidence alignment, not generic sufficiency, fixed stop positions or lexical overlap (author claim).

Answer-stability + calibrated confidence stopping
- TASR (2026, Agent4IR workshop at KDD 2026): verbalized 1-5 confidence on RLHF models collapses (96.5% of values = 5, entropy 0.182 nats); logit margin gives about 40x better class separation. Rule: stop when the normalized answer repeats the previous round's AND the isotonically calibrated margin > 0.25; one fixed threshold across 32 (model, retriever, corpus) cells; chosen from 381 candidate rules. Measured: keeps 94.8% of fixed-k=5 macro-F1 at 62.6% of its calls; +3.42 F1 over fixed-k=3; open-domain BM25 55.01 F1 at 2.98 calls vs 54.33 F1 at 3.00 calls for fixed-k=3 — [TASR, arXiv 2606.13814](https://arxiv.org/abs/2606.13814)
- BrowseComp (2025): OpenAI Deep Research has a measured calibration error of 91% — [BrowseComp full text](https://arxiv.org/html/2504.12516)
- Retrieval tools inflate verbalized confidence (arXiv 2608.27167), and entropy alone is an unsafe abstention trigger (survey arXiv 2608.05179) — (search summary)

Premature stopping in frontier agents
- BATS paper (2025): standard ReAct agents "stop early, either because [they believe they have] an answer or because [they] give up", so more budget does not help: on BrowseComp-ZH with early stopping, ReAct accuracy is capped at 30.7% for every budget >= 30 and it makes < 0.1 browse calls on average — [BATS full text, arXiv 2511.17006](https://arxiv.org/html/2511.17006v1)
- "Lost in the Maze" (2025): on BrowseComp, HF Open Deep Research "often stops prematurely" and about 10% of its trajectories use no tools; measured abstention 32.3% of samples for HF-ODR vs 1.0% for ReAct(10) — [Lost in the Maze, arXiv 2510.18939](https://arxiv.org/html/2510.18939)

### Inferences
- A stop rule that only caps effort (max turns) or only asks "am I confident?" is not supported by the evidence. The measured winners all check something external to the model's self-report: claim coverage (HALT), answer repetition plus logit margin (TASR), or per-constraint verification (BATS).
- For an LLM-controlled skill without logit access, the closest usable design is: (1) at plan time, decompose the question into required claims/sub-questions; (2) before stopping, have the LLM mark each claim as supported / contradicted / unverifiable with cited evidence; (3) stop only when all required claims are supported or the budget is exhausted, and otherwise CONTINUE or PIVOT. The HALT result (zero-shot LLM sufficiency judge saves 10-28% of loops with non-inferior EM) shows that even a plain LLM sufficiency judgement is a usable baseline; claim-level coverage is better.
- Because under-search is common in capable agents (51-79% of native stops lack coverage in HALT; ReAct plateau in BATS), the stop rule should be biased against early stopping: require positive evidence of coverage, not absence of new ideas.
- Do not use verbalized confidence as the primary stop signal (TASR: 96.5% of scores are the max; BrowseComp: 91% calibration error). Answer stability across two consecutive rounds is a cheap, model-agnostic proxy.
- Caveat: HALT and TASR are measured on multi-hop QA with small models and short budgets (<= 8 loops), not on open-ended report writing. Transfer to long-form research is my inference.

### Gaps
- No numbers found for Self-RAG, FLARE, Search-o1, R1-Searcher, ReSearch, WebSailor, WebDancer from the abstract pages; full-text tables were not read.
- DAS and Over-Searching (EACL 2026) rates were not on the abstract pages.
- "Novelty-based stopping" (stop when new sources add no new claims) as a named method: I found no primary paper that measures it for LLM research agents. TASR's "answer repeats" rule is the closest measured analogue.
- No study found that measures stop rules on long-form report quality (RACE/ResearchQA) rather than short-answer EM.

## 2. Effort / compute allocation: complexity routing, budget awareness, diminishing returns

### Takeaway
Accuracy rises roughly log-linearly with browsing effort, with the steepest gains between about 16 and 128 turns and a plateau after that; but naive agents do not use extra budget because they stop early. Making the remaining budget explicit to the agent (Budget Tracker) gives the same accuracy at about 10% of the budget, and budget-aware planning + verification (BATS) roughly doubles BrowseComp accuracy at a fixed budget. Complexity routing gives large savings, but the router is often wrong, so it should allow escalation.

### Cited Findings
- BrowseComp (2025): 1,266 questions; measured accuracy GPT-4o 0.6%, GPT-4o + browsing 1.9%, GPT-4.5 0.9%, o1 9.9%, Deep Research 51.5%. Accuracy rises smoothly with browsing compute (figure only, no exact values). With 64 samples per question, majority voting, weighted voting and best-of-N each add about 15-25% over a single attempt; best-of-N is best. Human trainers gave up on 70.8% of questions after about two hours — [BrowseComp full text](https://arxiv.org/html/2504.12516)
- Budget Tracker / BATS (2025, Google): measured at budget 100 per tool (accuracy %, BrowseComp / BrowseComp-ZH / HLE-Search) — [BATS full text](https://arxiv.org/html/2511.17006v1):
  - Gemini-2.5-Pro: ReAct 12.6 / 31.5 / 20.5; + Budget Tracker 14.6 / 32.9 / 21.8; BATS 24.6 / 46.0 / 27.0.
  - Claude-Sonnet-4: ReAct 12.2 / 29.1 / 20.5; + Budget Tracker 14.0 / 31.1 / 23.0; BATS 19.1 / 41.5 / 29.0.
  - Gemini-2.5-Flash: ReAct 9.7 / 26.5 / 14.7; BATS 14.3 / 34.3 / 19.5.
  - Budget Tracker at budget 10 matched ReAct at budget 100 on BrowseComp (12.8% vs 12.6%) with 40.4% fewer search calls and 31.3% lower unified cost.
  - Budget Tracker mechanism: a `<budget>` block after each tool response with used/remaining units, plus regimes HIGH (>= 70% left: 3-5 queries, 2-3 URLs), MEDIUM (30-70%: 2-3 refined queries, 1-2 URLs), LOW (10-30%: 1 query, <= 1 URL), CRITICAL (< 10%: avoid the depleted tool).
  - BATS mechanism: planner splits clues into exploration clues and verification clues and keeps a tree-structured checklist; after each candidate answer a verifier labels each constraint satisfied / contradicted / unverifiable and picks SUCCESS, CONTINUE (lead promising, budget allows), or PIVOT (contradiction or budget cannot support the lead); on CONTINUE/PIVOT the trajectory is replaced by a summary of findings and failure causes. Ablation (with early stopping): BATS 18.7 BrowseComp; without planning 17.0; without verification 15.4; without both 14.6.
  - BATS cost about $1.1 per BrowseComp question (87.3 search + 13.6 browse calls); on BrowseComp-ZH it reaches > 37% at about $0.23 vs > $0.50 for parallel majority vote.
  - Author claim: "simply increasing the tool-call budget fails to improve performance" because agents lack budget awareness — [BATS abstract](https://arxiv.org/abs/2511.17006)
- IterResearch (2025, ICLR 2026 camera-ready per v2): BrowseComp accuracy vs maximum turn budget from 2 to 2048; steepest gains between 2^4 and 2^7 turns; at 2048 the agent used "only 80.1 turns on average". The paper is internally inconsistent: Section 4.4 says 5.5% -> 50.1%, while the abstract/intro/conclusion say 3.5% -> 42.5% — [IterResearch full text v2](https://arxiv.org/html/2511.07327v2)
- Adaptive-RAG (2024): routing matches IRCoT accuracy at about one third of the steps, but the router is only 54.52% accurate; an oracle router would add about +12 F1 at fewer steps (numbers in section 1) — [Adaptive-RAG full text](https://arxiv.org/html/2403.14403)
- OTC-PO "Acting Less is Reasoning More" (2025): RL reward that combines correctness with tool-use efficiency; author-reported up to 68.3% fewer tool calls and up to 215.4% higher tool productivity at "comparable" accuracy — [OTC, arXiv 2504.14870](https://arxiv.org/abs/2504.14870)
- "Lost in the Maze" / Slim (2025): on BrowseComp, frameworks fail on > 50% of samples mainly from context overflow, tool-budget exhaustion, or early stopping; Slim (top-k snippets, section-level browse, periodic summarization of the whole conversation) reaches 56% BrowseComp and 33% HLE with o3, +8 and +6 over the best open framework, using 4-6x fewer tool calls — [Lost in the Maze](https://arxiv.org/html/2510.18939)

### Inferences
- The diminishing-returns shape (fast gains to about 100 turns, then flat, and the agent using about 80 of 2048 allowed turns) supports a soft budget with an explicit "remaining budget" signal rather than a hard low cap.
- Exposing remaining budget in the context, with per-regime breadth rules, is a cheap, prompt-only intervention with measured gains (same accuracy at 10% of budget). This is the most directly transferable result for an LLM-controlled skill.
- Complexity triage at the start is worth doing (big cost savings), but because the router is wrong about 45% of the time in Adaptive-RAG, the skill should let the loop escalate depth when the coverage check fails, instead of locking the initial depth choice.
- Context management (summarize/rebuild the workspace) is a precondition for using more depth: several frameworks fail from context overflow before they use their budget (Lost in the Maze; IterResearch; BATS summary on pivot).

### Gaps
- No exact accuracy-vs-compute values from the BrowseComp scaling figure (figure only).
- No primary GAIA or DeepResearch Bench accuracy-vs-tool-call curves found; HLE numbers exist only as single operating points (BATS, Slim).
- No paper found that measures "query-complexity classifier" routing for open-ended report tasks (Adaptive-RAG is short-answer QA).

## 3. Breadth vs depth trade-offs

### Takeaway
Depth (more sequential turns) has been the main scaling axis, but 2026 work shows width (parallel tool calls or parallel subagents) adds accuracy and cuts turns, and the hardest tasks need both. The dominant failure on hard browsing tasks is unfocused search (breadth without narrowing), not lack of depth.

### Cited Findings
- W&D (2026 preprint, Salesforce): scales depth (sequential calls) and width (native parallel tool calls in one reasoning step); author claim that width improves deep research benchmarks and reduces turns to a correct answer; measured 62.2% BrowseComp with GPT-5-Medium vs 54.9% reported for GPT-5-High — [W&D, arXiv 2602.07359](https://arxiv.org/abs/2602.07359)
- WideSeek-R1 (2026 preprint): lead agent + parallel subagents sharing one LLM with isolated contexts, multi-agent RL on 20k broad tasks; measured item-F1 40.0% on WideSearch for a 4B model, comparable to single-agent DeepSeek-R1-671B; consistent gains as the number of parallel subagents grows (author claim, no per-count numbers on page) — [WideSeek-R1, arXiv 2602.04634](https://arxiv.org/abs/2602.04634). The claim that depth scaling plateaus quickly while width keeps improving is (search summary).
- DeepWideSearch (2025): benchmark crossing width (how much to gather) and depth (reasoning hops); state-of-the-art agents reach 2.39% average success — (search summary) [DeepWideSearch, arXiv 2510.20168](https://arxiv.org/html/2510.20168v1)
- Failure-mode frequencies on BrowseComp (Lost in the Maze, 2025, LLM-judge annotated, % of samples): unfocused search 44.0% (ReAct-10), 33.7% (Search-o1-50), 58.7% (HF-ODR-20), 34.0% (Slim-150); confirmation bias 6.7-9.7%; "answer ignored" (correct answer was retrieved but missed) 26.0% for Search-o1 and 30.7% for Slim — [Lost in the Maze](https://arxiv.org/html/2510.18939)
- BATS separates exploration clues (find candidates, broad) from verification clues (check a candidate, deep) and chooses CONTINUE (go deeper on a promising lead) vs PIVOT (switch lead) per verifier result — [BATS](https://arxiv.org/html/2511.17006v1)
- Budget Tracker regimes prescribe breadth by remaining budget: 3-5 queries early, 1 query late — [BATS](https://arxiv.org/html/2511.17006v1)
- STORM (2024, NAACL 2024) does breadth through perspective discovery and depth through simulated multi-turn Q&A per perspective, then builds an outline (results in section 4) — [STORM, arXiv 2402.14207](https://arxiv.org/abs/2402.14207)
- IterResearch rebuilds a constant-size workspace (question + evolving report + last action/result) each round; as a training-free prompting paradigm it beats ReAct on BrowseComp by +12.7 points (o3) and +19.2 points (DeepSeek-V3.1) — [IterResearch](https://arxiv.org/html/2511.07327v2)
- Survey (2025): taxonomy splits static vs dynamic workflows and single- vs multi-agent; lists "sequential execution inefficiencies" as a benchmark/system limitation — [Deep Research Agents survey, arXiv 2506.18096](https://arxiv.org/abs/2506.18096)

### Inferences
- A defensible pattern: go wide early (parallel, diverse queries per sub-question) and go deep only on leads that a verifier marks as promising but not yet verified; pivot on contradiction. This is BATS's CONTINUE/PIVOT rule plus W&D's width.
- Since "answer ignored" is 26-31% of samples for strong frameworks, an extraction/re-read step over already-gathered evidence before more searching may be cheaper than more depth.
- Depth needs an evolving written report (IterResearch) so that later turns are not lost in long context.

### Gaps
- No controlled study found that isolates "recursive sub-question tree depth" for report-writing quality; most breadth/depth evidence is on short-answer browsing benchmarks.
- No per-subagent-count numbers for WideSeek-R1 width scaling, and no W&D turn-reduction numbers from the abstract page.

## 4. Diversity and bias: perspectives, debate failure modes, confirmation bias, critics

### Takeaway
Multi-agent debate with similar models mostly does not add accuracy beyond independent answers + voting; peers often talk each other out of correct answers. What helps is diversity at initialization (different perspectives, different models of similar strength, independent drafts before any interaction) and weighting by calibrated confidence. Search agents show measurable anchoring: initial hypotheses, evidence order and dead-end histories change what they retrieve and conclude.

### Cited Findings

Perspective diversity
- STORM (2024, NAACL 2024): discovers diverse perspectives, simulates conversations in which writers with different perspectives question a grounded expert, then curates an outline; reported about +25% absolute in articles judged organized and about +10% in broad coverage vs an outline-driven RAG baseline; remaining issues: source-bias transfer and over-association of unrelated facts — [STORM](https://arxiv.org/abs/2402.14207)

Debate failure modes and fixes
- "Debate or Vote" (2025, NeurIPS 2025 spotlight): majority voting alone accounts for most of multi-agent debate gains across 7 NLP benchmarks; proves debate induces a martingale over belief trajectories, so "debate alone does not improve expected correctness"; biasing updates toward correction helps — [Debate or Vote, arXiv 2508.17536](https://arxiv.org/abs/2508.17536)
- "Talk Isn't Always Cheap" (2025, ICML MAS workshop): debate can decrease accuracy over time even when stronger models outnumber weaker ones; "models frequently shift from correct to incorrect answers in response to peer reasoning", favoring agreement over challenge (no numbers on abstract page) — [arXiv 2509.05396](https://arxiv.org/abs/2509.05396)
- "The Cost of Consensus" (2026 preprint): 10-agent homogeneous teams of 7-8B models (Qwen2.5-7B, Llama-3.1-8B, Ministral-3-8B) on GSM-Hard and MMLU-Hard; measured modal adoption (sycophantic conformity) up to 85.5%, contextual fragility up to 70.0%, oracle gap (consensus collapse) up to 32.3 pp; debate used 2.1-3.4x more tokens than isolated self-correction for equal or lower accuracy; conformity appears even at K = 2 peers and grows with initial diversity — [arXiv 2605.00914](https://arxiv.org/abs/2605.00914). That a heterogeneous 7-8B team underperformed the best homogeneous member in 6 of 8 condition-task pairs is (search summary) only.
- "Diversity of Thought" (2024 preprint): measured GSM-8K 91% for a diverse trio (Gemini-Pro, Mixtral 8x7B, PaLM 2-M) after 4 rounds vs 82% for three Gemini-Pro instances (+9 points); ASDiv 94% — [arXiv 2410.12853](https://arxiv.org/abs/2410.12853)
- "Demystifying Multi-Agent Debate" (2026, ACL Findings 2026 per search; arXiv v3 June 2026): vanilla MAD often underperforms majority vote at higher cost; two fixes: diversity-aware initialization (choose a diverse initial answer pool so a correct hypothesis is more likely present) and confidence-modulated updates; author claim they consistently beat vanilla MAD and majority vote on 6 QA benchmarks (no numbers on abstract page) — [arXiv 2601.19921](https://arxiv.org/abs/2601.19921)

Confirmation bias and anchoring in search agents
- Lost in the Maze (2025): defines confirmation bias as spending most search effort on one wrong candidate; measured 9.3% (ReAct), 9.3% (Search-o1), 6.7% (HF-ODR), 9.7% (Slim) of BrowseComp samples — [Lost in the Maze](https://arxiv.org/html/2510.18939)
- Cognitive Bias Signatures in Search-Equipped LLM Agents (Nov 2026 preprint): controlled harness, 10 models, 1,000 synthetic search worlds; final answers are more sensitive to initial evidence order during active search than when all evidence is given at once; dead-end histories reduce strategy switching beyond the effect of context length; under wrong initial hypotheses, errors split into reduced retrieval/opening vs errors that persist after counter-evidence is opened; opening counter-evidence more often can coincide with LOWER accuracy — [arXiv 2611.05720](https://arxiv.org/abs/2611.05720). A specific +15 pp confirmation-bias effect for Haiku 4.5 is (search summary) only.
- Generative Echo Chamber? (2024, CHI 2024): user study; people issued more biased queries with LLM conversational search than with conventional search, and an opinionated LLM that reinforced their views made it worse — [arXiv 2402.05880](https://arxiv.org/abs/2402.05880)
- Over-Searching (2026): negative (refuting) evidence in the retrieved set improves abstention — [arXiv 2601.05503](https://arxiv.org/abs/2601.05503)
- DeepResearcher RL agents learned cross-validation across sources (author claim) — [arXiv 2504.03160](https://arxiv.org/abs/2504.03160)

Critic / verifier roles
- BATS's verifier (per-constraint satisfied / contradicted / unverifiable) is the critic role with a measured ablation: removing verification dropped BrowseComp 18.7 -> 15.4 — [BATS](https://arxiv.org/html/2511.17006v1)

### Inferences
- For a research skill, the evidence favors: independent drafts/investigations first (separate contexts, different perspectives or seeds), then aggregation by vote or by an evidence-checking critic, rather than free-form multi-round debate. Debate adds cost (2.1-3.4x tokens) and can convert correct answers to wrong ones.
- Model heterogeneity helps when models are comparably strong (Diversity of Thought, +9 points) but is not sufficient by itself at small scale (Cost of Consensus). Perspective diversity via prompting (STORM) is the cheap, measured option when only one model family is available.
- Anchoring mitigations with support: rebuild context instead of carrying a dead-end history (IterResearch workspace, BATS summary on pivot); explicitly search for refuting evidence (negative evidence helps abstention); verify each constraint and PIVOT on contradiction. The Nov 2026 finding that merely opening more counter-evidence can lower accuracy suggests the fix must be in how evidence is weighed, not only in retrieving it.
- "Devil's advocate" as a separate named agent: I found no primary study measuring it for search agents; the per-constraint verifier is the nearest measured analogue.

### Gaps
- No primary-source source-diversity metric (e.g., domain entropy of citations) for deep research reports was found in this pass.
- Co-STORM (2024) and ReConcile-style heterogeneous-model debate were not fetched.
- No numbers on the "Talk Isn't Always Cheap" switch rates or "Demystifying MAD" gains (abstract pages only).

## 5. Evaluation of deep research reports: what good output looks like

### Takeaway
Current benchmarks grade reports on comprehensiveness, insight/depth, instruction-following and readability (relative to a reference report), plus citation accuracy and the number of supported citations. Systems trade citation precision against citation volume, and even the best systems cover only about three quarters of expert rubric items and are weakest on citations, limitations and comparisons.

### Cited Findings
- DeepResearch Bench (2025): 100 PhD-level tasks in 22 fields — [arXiv 2506.11763](https://arxiv.org/abs/2506.11763). From the full text — [DeepResearch Bench full text](https://arxiv.org/html/2506.11763):
  - RACE: four dimensions (Comprehensiveness, Insight/Depth, Instruction-Following, Readability); a judge LLM sets task-specific weights and criteria; score = target / (target + reference), so results are relative.
  - FACT: extracts statement-URL pairs; citation accuracy = share of citations whose page supports the statement; effective citations = supported statements per task.
  - RACE vs humans: 71.33% pairwise agreement vs 68.44% human inter-agreement (vanilla prompt judge 58.89%).
  - Measured (RACE / citation accuracy % / effective citations): Gemini-2.5-Pro Deep Research 48.88 / 81.44 / 111.21; OpenAI Deep Research 46.98 / 77.96 / 40.79; Perplexity Deep Research 42.25 / 90.24 / 31.26; Grok Deeper Search 40.24 / 83.59 / 8.15; Claude-3.7-Sonnet with search 40.67 / 93.68 / 32.48.
- ResearchQA (2025; TACL 2026 per ACL Anthology): 21K queries from survey articles, 75 fields, 160K rubric items; 18 systems in 7.6K head-to-head comparisons; 31 PhD annotators judged 90% of queries PhD-level. Best system covers about 75% of rubric items; it fully addresses < 11% of citation items, 48% of limitation items, 49% of comparison items — [ResearchQA, arXiv 2509.00496v2](https://arxiv.org/abs/2509.00496v2). The "75.29% Perplexity deep research" and "82% win rate" figures are (search summary); the abstract also says no system exceeds 70% on covering rubric items, which conflicts with 75% (unexplained on the page).
- Survey (2025): names "misalignment between evaluation metrics and the practical objectives of DR agents" as a key benchmark limitation — [arXiv 2506.18096](https://arxiv.org/abs/2506.18096)
- STORM evaluates organization and broad coverage of Wikipedia-like articles — [STORM](https://arxiv.org/abs/2402.14207)

### Inferences
- "Good research output" per these benchmarks = broad coverage of expected sub-topics, explicit insight beyond listing, explicit comparisons and limitations, and many citations that actually support their statements. The rubric items most often missed (citations, limitations, comparisons) are natural targets for the skill's final checklist and for the coverage-based stop rule.
- The precision/volume split (Perplexity 90% accuracy with 31 effective citations vs Gemini 81% with 111) means a skill should track both: supported-citation count as a breadth signal and support rate as a quality gate.

### Gaps
- No benchmark found that scores source diversity (independent outlets, viewpoint spread) of deep research reports directly.
- DeepResearch Bench numbers are mid-2025 systems; I did not fetch a 2026 leaderboard.
