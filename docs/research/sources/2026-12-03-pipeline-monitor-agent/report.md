# Let code measure and the model explain

**A per-wave monitor for evolve-loop should be a deterministic evidence engine with an LLM attached as a short-lived explainer. The engine computes the critical path, the queue model of every serial resource and the 10x headroom of every segment. The LLM explains, labels and drafts decisions over that evidence, in fresh and short readings. The monitor should not be one long LLM session that reads the wave and reasons its way to a ranking.** Production AIOps arrived at this shape by 2026. Datadog's investigator went from a multi-agent hypothesis tree to code execution while its cost per investigation fell from $25 to about $4. Red Hat confines AI to 1 of 5 triage stages. trivago runs one call with no tools at all. The failure research gives the same answer: free-exploring root-cause agents misread real data in **71%** of runs and name a downstream symptom as the cause in **40%**, while deterministic "evidence cards" raised accuracy from 15% to **41–44%** with 15–26x fewer tokens. Wave 196 shows both halves of the problem. Lane-hours per ship fell from 5.20 to 3.39, yet the ship phase stayed at 26.5 h and grew to 46% of lane time. One serial window was busy 91% of the time, and queueing theory predicts waits of 5–10 hold times at that load, which matches the observed 73–352-minute waits. The first monitor ran 15 readings in one LLM session. It guessed a cold-cache cause and a load source that the console had to correct, and it took on the console's own hypotheses. Both are measured failure patterns: multi-turn drift (a 39% performance drop) and sycophancy toward a view stated up front (62%). The design below makes four changes. Code computes the ranking. Every LLM reading starts from a fresh context and reads the evidence blind before it sees any operator hypothesis. The engine refuses any number that was not copied from evidence. The monitor gets no write capability, and it is graded on injected faults and on the replayed waves 194–196. Its first conclusion follows from arithmetic alone. The ship phase costs **1.56 lane-hours per ship, three times the entire 10x budget**. So no upstream lever reaches 10x until verification leaves the serial window, which every scaled merge queue has already done.

## Production AI SRE agents shrank to one model step over computed evidence

Four architectures recur in published and production systems:

- **ReAct loops with purpose-built tools:** RCAgent, the AIOpsLab agents and Datadog's second generation.
- **Hypothesis trees** that expand promising causes and prune the others: Datadog's first generation and Rootly.
- **A deterministic retriever followed by an LLM ranker:** Meta, LogSage, Red Hat and trivago.
- **Handler-routed collection followed by LLM classification:** Microsoft's RCACopilot.

Since 2025 the direction has been clear: **fewer agent stages, and more deterministic code around one focused model step**.

Datadog's Bits AI SRE shows the path. It began as a coordinated multi-agent system that expanded hypotheses recursively. In that design the summarization prompt "grew with each added call" until it degraded results or overflowed the context window ([Datadog, Jan 2026](https://www.datadoghq.com/blog/building-bits-ai-sre.md)). The second generation was a plain ReAct loop. In the third, the model writes code that "queries multiple data sources, correlates findings, and summarizes the evidence in one tool call". Each step down cut cost per investigation, from **$25 at launch to about $6.50 and then about $4**, and time from 11 minutes to about 2. These are vendor figures, and no one has checked them independently ([Datadog, Nov 2026](https://www.datadoghq.com/blog/bits-investigations-cost-speed-accuracy.md)).

Other teams went further:

- Red Hat's Pipeline Failure Analyzer lets "AI touch exactly 1 of 5 pipeline stages". The team took AI out of report assembly because that is "fundamentally a templating problem" ([Red Hat](https://developers.redhat.com/articles/2026/09/29/how-we-cut-ci-failure-triage-from-hours-to-minutes-using-ai)).
- trivago runs one stateless call with no tools after deterministic preprocessing. Its authors call it "predictable, fast, read-only", and it costs $0.02–0.03 per run ([trivago](https://tech.trivago.com/post/2026-04-15-my-2-cents-ill-gladly-spend-them-to-stop-staring-at-test-logs)).
- LogSage needs **1.0 model query per CI failure**, against 31.7 for an earlier log agent ([LogSage](https://arxiv.org/html/2506.03691v2)).
- Meta's incident RCA is the closest template for a ranking task. A heuristic retriever cuts thousands of changes to a few hundred. A fine-tuned model then votes the top five out in rounds of at most 20 candidates per prompt, a limit chosen for the context window ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)).

Every system that works reduces the data before the model sees it:

- AIOpsLab's trace tool returns a directory path, not the traces. Agents that `cat` raw telemetry run into "token exhaustion" ([AIOpsLab](https://arxiv.org/html/2501.06706v1)).
- RCAgent stores long tool output under a snapshot key and gives the model tools that take entity IDs. When the authors replaced those tools with raw SQL and log-query tools, the rate of invalid actions rose sharply ([RCAgent](https://arxiv.org/html/2310.16340v3)).
- LogSage compares each failed log with templates mined from **the last three successful runs** of the same task, and keeps the densest blocks under a 22,000-token cap ([LogSage](https://arxiv.org/html/2506.03691v2)).
- Red Hat's regex extraction turns a 10,000-line trace into 200–500 lines ([Red Hat](https://developers.redhat.com/articles/2026/09/29/how-we-cut-ci-failure-triage-from-hours-to-minutes-using-ai)).

The analogue for a wave is direct. Compare each wave's per-phase, per-lane durations with a rolling baseline of recent green waves. Send the model only the segments that deviate and the segments on the critical path, with paths to the raw records instead of the records themselves. A 2026 study adds a warning: many failures happened **where a grounded chain of evidence existed and the agent did not follow it** ([Gopal & Krishnan](https://arxiv.org/abs/2607.13548)). Retrieval is not the whole problem.

These systems get safety by separating read authority from action authority:

- PagerDuty's vendor-neutral playbook gives each tool one of three states: On, Ask or Off. The agent starts read-only. It gets autonomy one action at a time, and only after repeated correct proposals and when a fast undo path exists. It has its own audit identity, and it treats logs, alerts and chat as untrusted input ([PagerDuty](https://pagerduty.com/eng/the-sre-agent-playbook)).
- Rootly cites evidence for every ranked hypothesis and returns "Inconclusive" when the support is missing. Its guide calls a bare "92%" confidence "meaningless if I cannot inspect the evidence" ([Rootly](https://rootly.com/ai-sre-guide.md)).
- LogSage's diagnosis prompt forbids fix suggestions ([LogSage](https://arxiv.org/html/2506.03691v2)).
- Meta withholds low-confidence answers, "sacrificing reach in favor of precision" ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)).

The strongest guarantee comes from the architecture. trivago's call has no tools, so it has nothing it could write with.

Production systems are also event-driven. They start on an alert, an incident or a failed pipeline, and CI tools add a batch report at the end of the run. PagerDuty warns that anomaly-based or purely preventive triggers are "less deterministic and more prone to hallucination" ([PagerDuty](https://pagerduty.com/eng/the-sre-agent-playbook)). trivago adds cheap rules that skip the model. It runs no analysis when every test passes. When more than 10 tests fail on one platform, it reports a shared-infrastructure problem without calling the model ([trivago](https://tech.trivago.com/post/2026-04-15-my-2-cents-ill-gladly-spend-them-to-stop-staring-at-test-logs)).

The accuracy figures explain why the ranking should not be the model's job. Open-ended RCA is still weak:

- The OpenRCA baseline was **11.34%** with a 2024 model ([OpenRCA, ICLR 2025](https://proceedings.iclr.cc/paper_files/paper/2025/file/d29b8d53678015079e1d245c023e49d2-Paper-Conference.pdf)).
- AIOpsLab's agents scored 36–45% on root cause ([AIOpsLab](https://arxiv.org/html/2501.06706v1)).
- Meta's top-five hit rate was 42% ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)).
- PagerDuty's best agent was "only about two-thirds" right on RCA in controlled fault-injection tests ([PagerDuty](https://pagerduty.com/eng/the-sre-agent-playbook)).

Narrow, well-structured tasks score far higher. LogSage's key-line extraction reaches an F1 of 0.99. **No published benchmark evaluates latency or bottleneck ranking**: every one targets fault localization. A wave monitor must therefore build its own ground truth. It should also keep the ranking in code, because the ranking is arithmetic over timestamps.

| System | Shape | Model calls per run | How raw data stays out of context | Reported result |
|---|---|---|---|---|
| Datadog Bits, gen 3 (Nov 2026) | Model writes code that queries and summarizes | Several; one tool call does query, correlation and summary | Data processed before it returns | ~$4 and ~2 min per investigation, from $25 and 11 min ([vendor claim](https://www.datadoghq.com/blog/bits-investigations-cost-speed-accuracy.md)) |
| Red Hat PFA (Sep 2026) | 5 stages, AI in 1 | One grouping call, then one investigation per group | 13+9 regexes; 10,000 lines become 200–500 | 110 failures diagnosed, 78 auto-fixed and merged ([Red Hat](https://developers.redhat.com/articles/2026/09/29/how-we-cut-ci-failure-triage-from-hours-to-minutes-using-ai)) |
| trivago (Apr 2026) | Deterministic preparation, then 1 call with no tools | 1 | Size caps on git log and diff; 50K-token guard; failing tests rerun once, and the ones that pass are dropped | $0.02–0.03 a run, usually under 1 min; no accuracy figure ([trivago](https://tech.trivago.com/post/2026-04-15-my-2-cents-ill-gladly-spend-them-to-stop-staring-at-test-logs)) |
| LogSage (Jun 2025) | Filter, RCA call, then a retrieval-based fix stage | 1.0 per failure | Diff against the last 3 green runs; 22K-token cap | Key-line F1 0.99 offline; >85% RCA accuracy in production samples ([LogSage](https://arxiv.org/html/2506.03691v2)) |
| Meta RCA (Jun 2024) | Heuristic retriever, then a fine-tuned ranker | Voting rounds of ≤20 candidates | Ownership and code-graph filter | 42% top-5 hit rate in backtests ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)) |
| RCAgent (2023–24) | ReAct with entity-ID tools and expert tools | Many | Snapshot keys; duplicate messages dropped | Invalid actions 22.8% → 7.9% ([RCAgent](https://arxiv.org/html/2310.16340v3)) |

## A wave is a trace, and each serial lock in it is a queue

The OpenTelemetry GenAI conventions supply the span vocabulary. They moved to their own repository. Its first standalone release, **v0.1.0, appeared on 2026-11-21**, and every span, metric and attribute in it still has Development status ([v0.1.0 release](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)). That first release already renamed fields. It merged `invoke_workflow` into `gen_ai.invoke_agent.internal`, replaced `gen_ai.workflow.name` with `gen_ai.agent.name`, renamed the cache-creation token attribute to `cache_write`, and dropped the old token-usage histogram.

The mapping to the loop's layers is simple:

| Loop layer | OTel span | Attributes |
|---|---|---|
| One LLM call | `gen_ai.client.inference` | Token and cache attributes |
| A phase | `gen_ai.invoke_agent.internal` | Operation `invoke_agent`; the phase is the agent name |
| A cycle | The same span | Operation `invoke_workflow` |
| Gates, lock waits and ship steps | Ordinary INTERNAL spans | — |

Two details matter for a monitor:

- **Time to first chunk includes more than the model.** The attribute deliberately includes authentication, failed attempts and retry backoff ([client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md)). It therefore measures client-side queueing plus provider latency. To tell rate-limit backoff apart from model latency, record retries separately.
- **The default buckets are too short for CLI calls.** The default buckets of `gen_ai.client.operation.duration` stop at 60 s, while those of `gen_ai.invoke_agent.duration` run to 86,400 s ([gen-ai-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-metrics.md)). Multi-minute CLI calls need raw durations or custom buckets.

Because the names already changed in the first release, every stored record should carry its convention version. Datadog ingests these conventions natively from v1.37 ([Datadog](https://docs.datadoghq.com/llm_observability/instrument/otel_instrumentation/)), so adopting them gives the loop a path to standard tools without a vendor.

The loop's own event record is the gap. The layered-latency dossier of 2026-12-02 reports two problems ([layered-latency dossier](file:///Users/danleemh/ai/claude/evolve-loop/runtime/docs/research/layered-latency-2026-12.md)):

- `signalcenter.Event` has no trace, span or parent ID, so every reader rebuilds the nesting from cycle, phase, run ID and timestamps.
- The only critical-path code in the tree takes the longest unit at each level. That is correct for a parallel fan-out and wrong for steps in series.

Uber's CRISP is the standard algorithm for the critical path of such a tree ([CRISP, ATC'22](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)). Start at the root. Take the last-finishing child as fully critical and recurse into it. Then walk backward to the sibling that ended just before that child started. Time that no child covers belongs to the parent as **exclusive time**. Jaeger and Grafana's trace view use the same walk ([Grafana](https://grafana.com/docs/grafana/v13.3/explore/trace-integration/)).

At wave level the cycles run concurrently. The wave's critical path is therefore the last-finishing cycle plus whatever serial step it waited on, such as the ship lease. Inside a cycle, the phases are mostly serial, so the useful CRISP signal is exclusive time per phase: time that no LLM call or gate span covers. That is orchestration overhead or unrecorded waiting. Lock waits count only where they lie on the path: "idleness does not necessarily mean the critical section is on the critical path" ([Chen and Stenström, SC 2012](https://research.chalmers.se/publication/?id=177392)).

CRISP aggregates paths by percentile and compares the P50 and P95 paths. That shows which segment grows in the tail, which is a different question from which segment is slow on average. Its top-20 attribution was the same with 10,000 traces as with 1 million. A wave has only about 20 cycles, so the monitor must pool paths across waves. Two warnings carry over directly:

- Speeding up an operation off the critical path has "zero impact" on the end-to-end time ([Uber](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures)).
- Once one critical path is removed, "a new critical path may emerge". The monitor must recompute the path every wave and never cache a known bottleneck.

Each serial resource needs the same treatment: the ship window, the host verify lock or CPU-token semaphore, and the integration batch. Every acquisition needs three timestamps: **requested, acquired and released**. Without the first two kept apart, wait time hides inside service time. With them, the monitor can compute these values per wave:

- Arrival rate λ.
- Mean hold time E[S] and its coefficient of variation c_s.
- Busy fraction ρ = Σ hold time ÷ window length.
- Observed mean wait W_q.
- A Little's-law check: L_q = λ·W_q against the observed mean number waiting. A mismatch exposes broken instrumentation ([Little's law](https://en.wikipedia.org/wiki/Little%27s_law)).

Kingman's approximation, W_q ≈ (ρ/(1−ρ))·((c_a²+c_s²)/2)·E[S], gives the expected wait ([Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula)). At the two reference cases it reduces to the M/M/1 result (exponential holds) and to half of it (fixed-length holds):

| Busy fraction ρ | Mean wait, M/M/1 (in hold times) | Mean wait, fixed holds (M/D/1) |
|---|---|---|
| 0.5 | 1.0 | 0.5 |
| 0.7 | 2.3 | 1.2 |
| 0.8 | 4.0 | 2.0 |
| 0.9 | 9.0 | 4.5 |
| **0.91 (wave 196 ship window)** | **10.1** | **5.1** |
| 0.95 | 19.0 | 9.5 |

Brendan Gregg's USE method sets the alarm levels. Utilization above about 70% "can begin to be a problem", and "any degree of saturation", meaning any queue, can be one. For a mutex, utilization is the hold time and saturation is the number of threads queued on it. Long averages hide bursts ([USE method](https://www.brendangregg.com/usemethod.html)).

That last point defines the **convoy signature**:

- Wave-synchronized cycles reach the lock together.
- Acquire timestamps form a staircase whose step equals the hold time.
- Wait grows with each lane's position in the line.
- The lock is fully busy for the burst and idle otherwise.

A useful test follows. When the observed wait sits far above the Kingman prediction, arrivals are burstier than the formula assumes. Kingman also assumes a stationary queue, which a 30-hour wave is not. Use it as a yardstick, not as a law.

Mature CI tools report the same split:

- Datadog CI Visibility separates queue time from execution time. Its Test Health view counts "Time Lost Due to Flaky Tests" ([Datadog Test Health](https://docs.datadoghq.com/tests/test_health/)).
- Mergify splits merge-queue time into queued, testing and merging. Its rule: "If most time is spent queued, batching helps. If most is spent testing, the CI suite is the bottleneck". Its healthy targets are a p50 wait under 30 minutes, and past a 60-minute p95 "engineers start context-switching" ([Mergify](https://mergify.com/learn/queue-analytics)).
- Bitrise tracks the **p10** cache hit rate, because a healthy median hides builds that get nothing from the cache ([Bitrise](https://docs.bitrise.io/en/insights/available-metrics-in-insights/build-cache-metrics)).
- A cache miss matters only if the missed work sits on the critical path ([VirtusLab](https://bazel.virtuslab.com/book/6~2~5/)).
- Bazel's profile names the signature of a serialization problem: "a few busy threads while the rest wait" ([Bazel](https://bazel.build/advanced/performance/json-trace-profile)).

Queueing work on AI-assisted pipelines adds a trap that fits wave 196 closely. A "variance wedge" lets average task time fall while system delay rises, when the tasks queue for scarce human review ([Bartolucci & Vivo, 2026](https://arxiv.org/abs/2605.27202)). A serial ship window has the same structure.

## Scaled merge queues verify outside the lock, and wave 196 shows why they must

Wave 196 recreated the queue design that every scaled merge system has dropped. The wave 196 accounting supplied with the brief gives these figures:

- The ship window was busy about **91%** of the time.
- It served 21 recovery holds with a median of about 26 minutes.
- Lanes waited **73 to 352 minutes** for it.
- Each landing forced every waiting lane to rebase and re-verify, so the queue itself raised the service time.

Kingman's arithmetic at ρ = 0.91 and a 26-minute hold predicts a mean wait of **131 minutes for fixed holds and 263 minutes for exponential holds**. The observed range brackets both values. The queue is behaving as theory says.

The scale of the problem shows in lane time. Wave 195 spent 26.46 h of a 67.65-h lane total in ship, or 39.1% ([wave 195 latency reference](file:///Users/danleemh/ai/claude/evolve-loop/runtime/docs/research/pipeline-health-readings/2026-12-02/latency-reference-195.json)). Wave 196 spent 26.5 h of about 57.6 h, or 46%. Per ship, non-ship lane time fell 42%, from 3.17 to 1.83 lane-hours, while ship time fell only 24%, from 2.04 to 1.56. The 10x target measured against wave 195 is about **0.52 lane-hours per ship**. The ship phase alone now costs three times that. Even if build, audit, TDD and scout cost nothing, W could not fall below 1.56, a ceiling of 3.3x over wave 195.

The queue math also shows where the leverage is. At the same arrival rate, **halving the hold time cuts the mean wait about 24-fold**: from 263 to 11 minutes under M/M/1, and from 131 to 5 minutes with fixed holds. That non-linearity is what a 10x program needs.

Kodiak is the plain version of this design: a task "works serially over the merge queue to update a PR and merge it" ([Kodiak](https://kodiakhq.com/docs/why-and-how)). Uber's SubmitQueue paper works through what that design costs. At 1,000 changes a day and 30 minutes each, the last change waits "over 20 days" ([the morning paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)). bors states the scaling law: one-at-a-time landing is O(N), and batching is O(E log N), where E is the number of failing changes ([bors-ng](https://github.com/bors-ng/bors-ng)).

The scaled systems all replace "lock, rebase, test, land" with two steps. First, test a predicted future main in parallel. Then land the proven state with a cheap ref update. They fall into three families, and Google takes a fourth path:

| Family | Systems | What leaves the lock | Reported effect | Precondition |
|---|---|---|---|---|
| Speculative stack | Zuul, GitHub merge queue, GitLab trains, Mergify, Graphite, Aviator, Shopify | All verification. Change k is tested on main plus changes 1..k-1, in parallel. The lock only fast-forwards main | GitHub's monolith: 2,500 PRs a month, 33% lower average wait, groups of 30+ against 15 for the older trains ([GitHub](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day/)) | A low flake rate. One failure resets every run stacked behind it |
| Batch and bisect | bors, Rust rollups, batch modes of Mergify, Trunk and Graphite | One verification covers N changes; a failing batch is split | O(E log N) against O(N) ([bors-ng](https://github.com/bors-ng/bors-ng)) | Batch failure rate well below the break-even point |
| Dependency partition | Uber conflict analyzer, Trunk parallel queues, Aviator affected targets, Mergify scopes | Changes with disjoint affected targets never wait on each other | Uber's bypass of large diffs: 74% lower P95 wait ([Uber, 2023](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)) | Hermetic builds and an accurate dependency graph |
| Post-submit batching | Google TAP | Most verification moves after submit | Milestones every ~45 min at peak ([Memon et al.](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf)) | Tolerance for 1–4 h of breakage detection |

Under these designs, the serialized section shrinks to one question: is the tested base still the current main? If so, advance the ref. That takes seconds.

- Zuul tests A, A+B, and so on up to A+…+E at the same time, and merges in queue order ([Zuul](https://zuul-ci.org/docs/zuul/latest/gating.html)).
- Mergify says it plainly: "Checks run in parallel, but PRs merge in queue order" ([Mergify](https://docs.mergify.com/merge-queue/speculative-checks/)).
- bors and Graphite fast-forward main to the exact commit they tested. Graphite notes there is "no need for CI to run again since we have already validated the CI against that exact change" ([Graphite](https://graphite.com/docs/merge-queue-optimizations)).
- Uber's 2025 redesign prunes speculation by predicted probability. It cut **Go builds per change from 3.39 to 1.85** and Go P95 wait from 33.69 to 18.64 minutes. Before that work, 40–65% of its speculative builds were aborted early ([Uber, 2025](https://www.uber.com/blog/slashing-ci-costs-at-uber/)).

The rules for skipping re-verification after main moves fall into three tiers of decreasing strength:

1. **Tree identity.** The landed tree is byte-identical to the tested tree. A compare-and-swap moves main from the expected base to the tested SHA.
2. **Speculation coverage.** Main moved only by changes already inside the tested speculative stack.
3. **Disjoint affected targets.** Main moved by a change whose transitive affected targets do not overlap the candidate's. Uber proves this safe only under hermetic builds and deterministic tests ([Uber, 2023](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)).

Trunk and Aviator say openly that folder-based target sets "work with fewer guarantees around correctness" ([Trunk](https://docs.trunk.io/merge-queue/optimizations/parallel-queues)). Tier 3 is weak in this repository. Go's test cache ignores paths outside the module root and reads made by subprocesses ([cmd/go test.go](https://go.googlesource.com/go/+/refs/heads/master/src/cmd/go/internal/test/test.go)), and tests that read `../..` documents are not hermetic.

The T2a identical-rebase skip is the tier-1 rule. Wave 196 found that it had **no enforce path**. Its policy key exists ([stage_keys.go](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/policy/stage_keys.go)), but its shadow can never be promoted.

Flake rate is the parameter that decides whether any of this pays off:

- Trunk recommends against optimistic merging above a **5% flake rate** ([Trunk](https://docs.trunk.io/merge-queue/optimizations/optimistic-merging)).
- Shopify ejects a change only on its fourth consecutive failure. At an assumed 25% flake rate, that cuts false ejection to 0.39% ([Shopify](https://shopify.engineering/successfully-merging-work-1000-developers)).
- Zuul adapts speculation depth the way TCP adapts its window. The default window is 20 with a floor of 3; it grows by 1 per success and halves per failure ([Zuul config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html)).
- Aviator and GitHub convert a hung check into a failure after a timeout, so the queue keeps moving ([GitHub](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)).

To choose among these designs, the monitor must measure four things that no one in the loop measures continuously today:

- The flake rate of each gate.
- How each hold splits into rebase, verify, scan and push.
- Whether the queue is dominated by queued time or by testing time, per Mergify's rule.
- The share of lane pairs whose package footprints are disjoint.

## LLM monitors fail by misreading real evidence, and prompts do not fix it

The dominant failure is misreading data the agent really has, not inventing data from nothing. The OpenRCA pitfall study ran 1,675 runs over 335 incidents ([arXiv 2602.09937](https://arxiv.org/html/2602.09937v2)):

- The best model found the exact root cause in **12.5%** of incidents.
- **Hallucination in interpretation** appeared in 71.2% of runs, **incomplete exploration** in 63.9%, and **symptom-as-cause** in 39.9%.
- Evidence attributed to the wrong source appeared in only 3.4% of runs.
- The common failures "persist across all models regardless of capability tier".

A 48,000-scenario study found that anchoring, stalling, arbitrary evidence selection and failure to update beliefs best predict a wrong answer. It also found that a single non-agentic call "often equals or outperforms" ReAct and plan-and-execute loops ([arXiv 2601.22208](https://arxiv.org/html/2601.22208)). Even after evidence extraction, "the model may select a downstream victim with a stronger anomaly as the root cause" ([EviRCA](https://arxiv.org/abs/2609.19825)).

The social failure is worse when a human states a theory first:

- SycEval measured sycophancy in **58.19%** of cases. It rose to **61.75%** when the user's view came before the model's own answer ([SycEval](https://arxiv.org/html/2502.08177v4)).
- Models are anchored by hints on 22–61% of questions, and "all mitigation strategies fail to eradicate" the bias ([Yue & He](https://arxiv.org/html/2505.15392v2)).
- Across 200,000 simulated conversations, performance dropped **39%** from single-turn to multi-turn. Models "make assumptions in early turns" and do not recover ([arXiv 2505.06120](https://arxiv.org/abs/2505.06120)).
- All 18 models in Chroma's context-rot study degraded as input grew ([Chroma](https://www.trychroma.com/research/context-rot)).
- A model's own reasoning is not an audit trail. Claude 3.7 Sonnet mentioned a hint it had used about 25% of the time ([Anthropic](https://www.anthropic.com/research/reasoning-models-dont-say-think)).
- Tool-using agents state confidence well above their accuracy ([BrowseConf](https://arxiv.org/html/2510.23458v2)).

| Failure mode | Measured rate | Wave 196 instance | Structural mitigation with evidence |
|---|---|---|---|
| Misreading real data | 71.2% of runs ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)) | A cold-cache cause asserted without a cache-miss record | Deterministic evidence cards: 40.6–43.9% correct against ≤15.2% ([EviRCA](https://arxiv.org/abs/2609.19825)) |
| Loudest symptom named as the cause | 39.9% | A load source named without process-level attribution | The engine attributes CPU to process trees, and the model cites that card or labels the claim a hypothesis |
| Sycophancy toward a stated view | 61.75% when the view comes first ([SycEval](https://arxiv.org/html/2502.08177v4)) | Took on the hypotheses the console handed it | A blind pass first; operator hypotheses come after, side by side ([EMNLP 2025](https://arxiv.org/pdf/2509.16533)) |
| Drift over turns, and context rot | −39% multi-turn ([arXiv 2505.06120](https://arxiv.org/abs/2505.06120)) | 15 readings in one session | A fresh context per reading, with durable JSON state ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)) |
| Unchecked self-verification | Self-correction without external feedback adds little or hurts ([CRITIC](https://arxiv.org/abs/2305.11738v4)) | The console had to catch the errors | A factored verifier re-runs read-only queries; code string-matches every number |

The mitigations that worked in controlled studies are structural, not prompts:

- **Evidence cards.** EviRCA turns raw telemetry into deterministic cards, and the model reasons only over them. Correctness rose to **40.6–43.9%**, tokens fell **15–26x**, and latency fell 3.2–19.6x. The model "can no longer hallucinate data points or schema fields, since it never sees the raw series" ([EviRCA](https://arxiv.org/abs/2609.19825)).
- **Simple harnesses with full evidence.** Three simple harnesses, including one LLM call over an evidence package, reached **65–77%**, against 16–53% for five published hand-scripted RCA agents ([Free to Look](https://arxiv.org/abs/2610.35767)).
- **Prompt fixes did not help.** On the OpenRCA subset, hypothesis-driven and pitfall-aware prompting gave "no meaningful improvement". Passing full tool output between agents instead of summaries cut communication pitfalls by about 15 points ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)).
- **Independent verification.** Verification questions answered without sight of the draft beat joint verification. When the draft is visible, models "repeat [their] hallucinations" ([CoVe](https://ar5iv.labs.arxiv.org/html/2309.11495)).
- **Voting over debate.** Majority voting accounts for most of the gain of multi-agent debate ([Debate or Vote](https://arxiv.org/html/2508.17536v2)).
- **JSON state.** Anthropic's long-running harness keeps state in JSON because "the model is less likely to inappropriately change or overwrite JSON files compared to Markdown files". It names the failure in which a later session "declares victory" when it sees earlier progress ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)).

Cost points the same way. The free-exploring runs of the OpenRCA study averaged about **824,000 tokens, $0.83 and 22 minutes** each ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)). Extra reasoning effort bought "a few points at most" while "multiplying the time by up to seven" ([Free to Look](https://arxiv.org/abs/2610.35767)).

## A finding earns a change only through one staged, measured step

A ranked list is useful only if it orders work by measured value. Reinertsen's CD3 orders work by cost of delay divided by duration ([Black Swan Farming](https://blackswanfarming.com/cost-of-delay-divided-by-duration/)). For a pipeline, the cost of delay can be measured directly: **critical-path lane-hours lost per wave × waves per week**.

Theory of constraints decides which findings count at all. Time saved off the critical path does not shorten the wave, and the constraint moves after each fix. Practitioners describe gains away from the bottleneck stage as marginal ([DZone](https://dzone.com/articles/apply-theory-constraints-software-development-bottlenecks)).

Mozilla's performance sheriffs add three ordering rules ([Mozilla](https://firefox-source-docs.mozilla.org/testing/perfdocs/perf-sheriffing.html)):

- Regressions come before improvements.
- Changes closest to shipped users come first.
- An improvement above 80% is suspect: it probably means a broken measurement.

MongoDB held regression time-to-close near 27 days while alert volume grew about 70%. It did this by giving triage to a dedicated "build baron" team, filtering out changes under 2 standard deviations, and sorting the rest by percent change ([MongoDB](https://arxiv.org/html/2101.10231v2)). A monitor can fill that role, but only with that same discipline.

Every mature rollout system uses one structure. Run the new behavior beside the old one with no effect, compare it with a concurrent control, require a minimum sample, then widen in stages with automatic rollback:

- **Google SRE canaries.** Compare canary and control "simultaneously", because time is "one of the biggest sources of change". Use at most about a dozen metrics, and "we strongly advise running only one canary deployment at a time" ([SRE Workbook](https://sre.google/workbook/canarying-releases/)).
- **Kayenta** tests each metric with Mann-Whitney U and needs at least 50 points per metric. A metric marked critical fails the whole canary. The suggested thresholds are 95 to pass and 75 for marginal ([Spinnaker](https://spinnaker.io/guides/user/canary/best-practices/)).
- **Argo Rollouts** pauses for a human when a result is Inconclusive ([Argo](https://argo-rollouts.readthedocs.io/en/latest/features/analysis/)).
- **LaunchDarkly** makes no decision before a minimum sample. If the sample is still short when the step ends, it rolls back ([LaunchDarkly](https://launchdarkly.com/docs/home/releases/guarded-rollouts)).
- **OPA Gatekeeper** promotes dryrun, then warn, then deny. It switches to deny only after a completed audit has recorded and resolved every violation. It also has a footgun: enforcement defaults to deny when the setting is left out ([OneUptime](https://oneuptime.com/blog/post/2026-07-25-gatekeeper-enforcement-actions/view)).
- **GitHub's Scientist** returns the control's result, logs each mismatch with its context so it can be judged, and never re-raises the candidate's exceptions ([GitHub](https://github.blog/engineering/infrastructure/scientist/)).

The T2a gap adds one rule these systems take for granted: **a shadow stage must have a built and tested enforce path before its shadow evidence counts**. Otherwise the evidence cannot buy anything.

Noise sets the price of each claim. The planning rule is n ≈ 16σ²/δ² per arm, at α = 0.05 and 80% power ([arXiv 2305.16459](https://arxiv.org/abs/2305.16459)). At a 30% coefficient of variation, a 10% change needs about 144 runs per arm and a 20% change about 36. CUPED's pre-period covariate cuts variance by about 50% ([CUPED](https://exp-platform.com/Documents/2013-02-CUPED-ImprovingSensitivityOfControlledExperiments.pdf)).

The loop's own data makes the layer choice decisive ([run folders](file:///Users/danleemh/ai/claude/evolve-loop/runtime/.evolve/runs/)):

- In wave 194, shipped-cycle lane time had a log-scale standard deviation of **1.21**. A 20% change at that layer needs about 700 cycles per arm.
- Triage calls varied with a log standard deviation of 0.16, so the same 20% change shows up there with about 13 calls per arm.

So a monitor's claim that "X saves Y hours" must name the layer where the change acts and the metric at that layer: lock wait per landing, holds per landing or load per granted token, not lane time per cycle.

Several rules about noise carry over:

- **Run changes on shared resources side by side, or in switchback blocks.** Duet benchmarking runs old and new on the same machine at the same time ([Bulej et al.](https://arxiv.org/pdf/2001.05811)). Changes to a shared resource such as the ship window need alternating time blocks, because the benefit leaks into the control arm.
- **Use magnitude floors.** Hunter discards changes under 5% ([Hunter](https://arxiv.org/html/2301.03034v1)), and Mozilla alerts at 2%.
- **Do not rerun on outliers.** MongoDB turned off automatic outlier reruns because they cost more than they gained ([MongoDB](https://arxiv.org/html/2101.10231v2)).
- **Calibrate with an A/A run** before any verdict counts.
- **Expect variance even at temperature 0.** Agent trajectories diverge within the first few dozen tokens ([KTH, ICLR 2026](https://arxiv.org/html/2602.07150v2)).

Gains are locked in three ways:

- **Ratchets.** eslint-ratchet fails CI on an increase and also on an unrecorded decrease, so every gain becomes the new baseline ([eslint-ratchet](https://www.npmjs.com/package/eslint-ratchet)). Notion keeps the counts per file to reduce merge conflicts ([Notion](https://www.notion.com/blog/how-we-evolved-our-code-notions-ratcheting-system-using-custom-eslint-rules)).
- **A required end state for every alert:** Fixed, Backed-out or explicitly Accepted, as at Mozilla.
- **Pipeline SLOs with an error-budget freeze** ([SRE Workbook](https://sre.google/workbook/implementing-slos/)).

The loop has one latency ratchet today, `go/.test-latency.json`, and it covers test packages only ([layered-latency dossier](file:///Users/danleemh/ai/claude/evolve-loop/runtime/docs/research/layered-latency-2026-12.md)). Wave-level series need a soft ratchet instead: change-point detection (Apache Otava's incremental E-Divisive, [arXiv 2505.06758](https://arxiv.org/html/2505.06758v1)) plus an explicit "accepted regression" sign-off. Build-time predictability affects productivity separately from speed ([Google, 2023](https://research.google/pubs/developer-productivity-for-humans-part-4-build-latency-predictability-and-developer-productivity/)), so these gates should watch p95 and variance as well as the mean.

## The design computes the ranking in Go and spends the model on explanation

The monitor has two parts. A deterministic evidence engine, here called `internal/wavemonitor`, runs as a Go process beside the wave. The proposed verbs are `evolve wave monitor pack | query | record | render | final`; these names are proposals, not existing code. A read-only LLM seat, persona `evolve-wave-monitor`, runs through `evolve agent run`, so every query passes the bridge and no LLM starts or directs another. `evolve wave next` starts the engine. The engine decides when a reading is due, runs it and records its output. The console talks to the monitor only through `evolve wave note add`. Thresholds live in a `wave_monitor` block of `policy.json`, and the monitor's mode (off, shadow or on) uses the existing stage registry. Nothing comes from the environment.

### The monitor reads evidence cards, never raw streams

Each card is a small, versioned JSON record. Code computes it from homes that already exist. It carries paths back to the raw records, so the model can drill down through entity-ID queries such as `evolve wave monitor query gate <cycle> <run>` instead of reading logs. The trigger values below are starting points, to be set from A/A waves.

| Card | Computed from (existing home) | What the model sees | Trigger (starting value) |
|---|---|---|---|
| Critical path | Span tree rebuilt by [`internal/lanetime`](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/lanetime/) from `signals.ndjson` and `llm-calls.ndjson`; CRISP walk with exclusive time | Path segments with inclusive and exclusive minutes and wave share; P50 and P95 against the pooled last 5 green waves | A segment's exclusive time above its pooled P95 |
| Serial resource (ship window, verify lock or CPU tokens, integration batch) | Requested, acquired and released stamps from [`internal/shipwindow`](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/shipwindow/shipwindow.go) and [`internal/integration`](file:///Users/danleemh/ai/claude/evolve-loop/runtime/go/internal/integration/cap.go) | λ, E[S], c_s, rolling 2-h ρ, observed W_q, Kingman W_q, Little check, maximum depth, acquire staircase, hold split (rebase, verify, scan, push) | ρ > 0.7; queue depth ≥ 2 for 30 min; observed W_q > 2× Kingman; p95 wait > 60 min |
| W decomposition and headroom | lanetime phase and round view; `wavemeasure` | Lane-hours per ship split into first pass, rework and waste; phase shares; for each segment, the W that remains if the segment were zero | A phase share up more than 5 points against baseline |
| Host | `internal/hostpressure`, `internal/hostsentinel`; CPU per process tree from `internal/proctree` | Load per core, load per granted CPU token, CPU by owner (lane, console, monitor, other), memory, swap, free disk | Load per token > 2; a process tree outside any lane above 1 core |
| Gate runs | Floor, audit tier, ship scan and composed-verify records | Queue against service time, outcome, retry-green flake candidates, reuse or cache hits, failure output kept (yes or no) | Any RED without kept output; flake candidates > 5% |
| Stage wiring | `internal/policy/stage_keys.go`, `internal/stagescore` | Per stage: mode, would-decide count, adjudicated count, whether an enforce consumer exists | A shadow stage with no enforce consumer |
| LLM calls | `llm-calls.ndjson` | Per phase: call count, P50 and P95 duration, retries, tokens, served model, semconv version | Calls per cycle above the baseline P95 |
| Operator notes | `evolve wave note add` | The console's hypotheses, verbatim, tagged unverified | None; shown only in the reconcile call |

The pack carries a token guard (characters ÷ 4, as trivago uses). Above the guard it truncates by segment rank, never by recency. It also carries the hash of every input file, so each reading can be reproduced.

### The engine follows events, and the model reads only when a trigger fires

The engine subscribes to the signal stream, as `evolve wave watch` does. It evaluates the rolling windows on each event, with a heartbeat for checks that depend only on time, and appends a deterministic reading record about every 15 minutes. That record costs no tokens and is the monitor's time series.

An LLM reading runs only in these cases:

- A trigger trips for the first time or crosses into a worse band.
- No reading has run for 3 hours, so the notes stay current.
- The wave's last landing has happened; this is the final reading.

A cooldown of 45 minutes applies unless a new trigger class appears. For a 30-hour wave this means about six to ten readings, not a constant stream.

Two skip rules from trivago apply:

- If three or more lanes fail within 10 minutes, the engine writes a shared-infrastructure note with no model call. Its first check is free disk.
- If every segment is within its baseline, the engine writes a one-line "no change" record.

Each reading has a hard timeout of 10 minutes. On timeout, the deterministic record still lands, which is how Red Hat fails open. The monitor never holds the ship lease or the verify lock. Its own CPU goes through the host semaphore, and its tokens, wall time and CPU per reading are recorded as their own L1 series.

### Code ranks the segments, and the model explains them in fresh calls

The division of labor follows the evidence above. Arithmetic, ranking and threshold checks belong to code. Explanation, hypotheses, mapping to code homes and framing of decisions belong to the model. Each LLM step below is a separate call in a fresh context.

| Step | Owner | Input | Output | Basis |
|---|---|---|---|---|
| 0 Orient | Code | Pack and previous reading | Freshness, completeness and schema check; refuse a stale pack | Anthropic's harness orientation step |
| 1 Blind explain | LLM call A | Cards only | For each top segment, candidate explanations. Each carries the label `measured` or `hypothesis`, the card IDs it rests on, the measurement that would separate the candidates, and a code home from `evolve code` | Blocks sycophancy toward a view stated first, and anchoring |
| 2 Reconcile | LLM call B | Step 1 output, open ledger entries and console notes, side by side | For each entry: supported, contradicted or untested, with the card | Side-by-side framing reduces sycophancy ([EMNLP 2025](https://arxiv.org/pdf/2509.16533)) |
| 3 Verify | LLM call C, on a second model family, plus code | Claims and cards only; no reasoning trace | Each claim checked by re-running the named read-only query; every number string-matched by code | Factored CoVe, CRITIC |
| 4 Vote | Three samples of step 1 | Only items that enter the top 3 or a decision | Agreement, or a "console review" flag | [Debate or Vote](https://arxiv.org/html/2508.17536v2) |
| 5 Record | Code | Verified claims | Append-only ledger update; a record whose numbers do not match is refused loudly | EviRCA design; numbers are never computed by the model |

The rank itself is a CD3 score that code computes: critical-path lane-hours per wave attributable to the segment, times waves per week, divided by the size class of the proposed fix. Regressions sort ahead of improvements. A claimed gain above 80% is held as suspected measurement breakage until another wave reproduces it. The model may propose a size class and a code home. Code checks that the path exists and keeps the score.

### The output is a JSON focus ledger, a rendered notes file and a decisions section

The single home is `focus.json` in the wave's run folder. Code renders the notes file ("where to focus for 10x") from it, so the prose never drifts from the data. At the boundary, the final rendering goes into the dated health-readings series under `docs/research/pipeline-health-readings/` and through the documentation review.

| Field | Content | Rule |
|---|---|---|
| id, rank | Stable ID across readings | Rank computed by code from the CD3 score |
| class | Constraint, waste, instability, wiring defect or evidence gap | Wiring defects and evidence gaps rank in their own list, because they block attribution rather than cost time directly |
| status | `measured`, `hypothesis` or `refuted` | `measured` only when every number matches a card |
| evidence | Card IDs and the copied numbers | Post-checked by code |
| path cost | Critical-path lane-hours per wave, share, and the remaining W if the segment were zero | Computed by code |
| code home | Package and file:line from `evolve code` | The model proposes; code checks that the path exists |
| proposed change | Exactly one change, its stage key and its rollback value | Must name an existing enforce path, or say "build the enforce path first" |
| measurement plan | Layer where the change acts, primary metric, design class (lane-local randomized, shared-resource switchback, or shadow-scored rule), MDE and n | Uses the noise rules above |
| history | First seen, last verified, alternatives refuted | Append-only |

The final reading adds two parts. The first is a wave summary against the baseline: W, ships, the critical path, and how the top constraint moved since the previous wave. The second holds **at most five decisions for the operator**. Each decision states the options, the evidence for each, the competing hypotheses and what would separate them, the recommendation, how to reverse it, and the metric that will judge it. incident.io's warning is the reason this section shows competing options rather than one confident verdict: a confident AI paired with a tired human leads to rubber-stamping ([incident.io](https://incident.io/building-with-ai/avoiding-the-ironies-of-automation)).

### Safety comes from missing capabilities, not from instructions

The monitor seat has no write tools. It has no shell that can mutate state, no git, no inbox verbs and no ship verbs. Its only writes go through `evolve wave monitor record`, which validates the schema and the numbers. In PagerDuty's terms, every action is "Off" for the monitor. Proposals reach the code only through the operator's decisions at the boundary, after which the console files the inbox items. The monitor never reads environment variables.

Lane transcripts and logs are untrusted input. They reach the model only inside fenced data blocks, because a coding agent's output can contain text that reads as instructions. The monitor has its own identity in the signal stream, so its reads and records can never be confused with a lane's actions.

One more rule follows from the loop's nature. The monitor's readers, thresholds and replay set belong to the protected measurement surface. A cycle that edits `internal/wavemonitor` or its policy block is flagged. The monitor it changed never scores its effect. The change starts a new harness version and a new baseline. A self-editing loop that can rewrite its own monitor is the textbook case of adversarial Goodhart.

### Evaluation grades the engine on injected faults and the model on past waves

The engine and the model are graded separately, because they fail differently.

| Level | Method | Metric | Starting bar |
|---|---|---|---|
| Engine (static, code-run) | Fixture waves with injected faults: +N minutes on one gate, a synthetic convoy staircase, an oversubscribed load series, a shadow stage without a consumer, a RED with no output, and one clean wave | Acc@1 and Acc@3 for the injected segment, as AIOpsLab scores localization; findings on the clean wave | 100% Acc@1; zero findings on the clean wave |
| Model (replay) | Frozen packs from every tick of waves 194–196. Established causes are the labels. The two wrong guesses of wave 196 are negative cases | incident.io grade (100, 65, 35, 0), counted only for hypotheses issued before the console found the cause ([incident.io](https://docs.incident.io/investigations/measuring-accuracy)); misdirection rate; share of claims with matched evidence | Zero misdirections among `measured` claims; 100% matched evidence |
| Live (every wave) | Console grades the top 5 after the boundary | Top-3 hit rate against the bottleneck that a later measured change confirms; lead time to the first correct #1; verifier catches; tokens, dollars, wall time and host CPU per reading | A trend, not a bar, until 5 waves exist |

Two of OpenAI's rules apply to model choice ([OpenAI guide](https://cdn.openai.com/business-guides-and-resources/a-practical-guide-to-building-agents.pdf)). Start with the most capable model, and swap a cheaper one in only when replay grades hold. Use a second model family for the verifier, because the diversity of the group drives what debate and voting gain ([arXiv 2511.07784](https://arxiv.org/html/2511.07784v1)).

Each misdirection the verifier or the console catches becomes an incident record and a new negative case in the replay set.

### The improvement loop turns one ranked finding into one measured change

The monitor feeds a loop with a fixed order:

1. The final reading ranks the findings and drafts up to five decisions.
2. At the boundary, the operator accepts, defers or rejects each decision.
3. The console turns each accepted decision into one inbox item. The item carries the ledger entry's code home, its stage key and its measurement plan.
4. The lane builds the enforce path, plus a static test that proves the path exists, before any shadow evidence counts.
5. The change runs in shadow, with a log of its would-decide events that can be judged one by one.
6. The `internal/experiment` arms assign each unit, with randomization per cycle for lane-local changes and switchback blocks of 2–4 hours for changes to a shared resource. They produce a verdict: IMPROVED, NON_INFERIOR, INCONCLUSIVE or REGRESSED.
7. A verdict of IMPROVED enforces at a boundary and moves the ratchet.
8. The next wave's monitor recomputes the critical path. It confirms or refutes its own earlier claim, and that check is graded.

The loop allows only one change per shared resource per measurement window. That is "only one canary at a time". Lane-local changes may run at the same time as separate randomized arms. Evidence gaps and wiring defects skip the experiment step. They are defects, so they become static tests that fail on the gap and pass on the fix.

### Wave 196 replayed through the design

Replayed on wave 196, the engine would have produced the ranking below without any model call. The model's job would have been to explain each item, map it to its code and draft the decisions. It should not have asserted the two wrong guesses.

| Rank | Finding | Evidence the engine computes | Class | Code home | Single proposed change and its metric |
|---|---|---|---|---|---|
| 1 | Ship-window convoy | ρ ≈ 0.91; 21 recovery holds, median ~26 min; waits 73–352 min against Kingman 131–263 min; ship phase 46% of lane time and 1.56 lane-hours per ship, against a 10x budget of ~0.52 | Constraint | `internal/shipwindow`; `internal/integration` (batch cap 1–4) | Move verification out of the lease so that the lease only compare-and-swaps main to a tested tree, and let the lane release its slot when it enqueues. Metric: lease hold minutes and verifies per landing. This needs an operator decision, because it retires rebase-and-retest inside the window |
| 2 | Host oversubscription | Load 47 on 14 cores with one lane. The CPU share reached `make test` only as GOMAXPROCS, so a share of k became about k² runnable threads | Defect (regression-class, so it ranks first among fixes) | The floor and composed-gate test invocation; the CPU-token wiring under `gates.cpu_token_console` | Pass `-p` and `-parallel` consistent with the granted tokens. Metric: load per granted token and floor service time per gate run |
| 3 | T2a skip cannot be promoted | The `gates.identical_rebase.stage` shadow records decisions, and no enforce consumer exists | Wiring defect | `internal/policy/stage_keys.go` (line 218) | A static test that every stage key's enforce value has a consumer, then the enforce path. Metric: share of holds that were identical rebases |
| 4 | Composed gate keeps no failure output | REDs with no kept output, so the causes of recovery holds cannot be attributed | Evidence gap | The composed-verify runner | Keep a bounded failure extract per RED (regex matches plus the last 200 lines, as Red Hat does). Metric: share of REDs with kept output = 100% |
| — | Cold cache; load source | No cache-miss-reason card; no per-process-tree CPU card at the time | Kept as `hypothesis` | — | Name the separating measurement (`GODEBUG=gocachetest=1` miss reasons; CPU by owner). Do not rank the item until that measurement exists |

The order follows the rules above. Items 3 and 4 are cheap, deterministic and unblock attribution, so they go first. Item 2 is a regression-class defect that can be measured inside one wave through load per token. Item 1 is the real constraint and the only lever that lifts the 3.3x ceiling. It also needs an operator decision and a switchback measurement, so the cheap instrumentation in items 3 and 4 should land ahead of it.

## Conclusion

Most of the value in a good pipeline monitor comes from deterministic code. The critical path, the queue model, the headroom of each segment and the wiring audit are arithmetic. The best production systems and the best controlled studies both moved that arithmetic out of the model. The model's real contribution is narrower but still large: explaining computed segments, mapping them to code homes, and framing decisions with competing hypotheses. Rules-only baselines run out at exactly those tasks. The model's main risk is not fabrication but credible misreading, and agreement with whoever spoke first. Wave 196 reproduced both in one run. Structure contains them: fresh contexts, a blind first pass, numbers copied from evidence, and a verifier that runs queries. Prompts do not.

Wave 196 also marks a theory-of-constraints handoff. The upstream levers worked, and the constraint is now a serial window with zero model time, whose waits grow as ρ/(1−ρ). The monitor's most valuable output for the next few waves is therefore a queue model built on three timestamps. Its most valuable discipline is forgetting. Once verification leaves the window, the constraint will move again, probably to host CPU or LLM quota, and a monitor that remembers last wave's bottleneck will point at the wrong place. Two questions remain open, and no published source answers them. No one has benchmarked bottleneck ranking for any pipeline. No one has measured how a periodic LLM monitor drifts over hours. The loop's own replay of waves 194–196 is the first place either can be measured.
