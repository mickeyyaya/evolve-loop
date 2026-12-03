# Pipeline monitor agent: how a per-wave monitor observes a wave and ranks the work for 10x (research, 2026-12)

- **Status:** research, 2026-12-03. It does not decide. No plan and no ADR uses it yet (G1).
- **The rule that it serves:** the operator rule of 2026-12-03: "for every wave, there must be a monitor agent to observe the behavior and the goal is to improve 10x latency and performance and stability and robustness and efficiency."
- **Companion:** [the wave-spend research](wave-spend-10x-gap-2026-12.md) measures waves 195 and 196. This dossier cites its ids with the prefix "spend", for example spend F3.2.
- **Related sets:** the [layered-latency research](layered-latency-2026-12.md) and [spec](../architecture/layered-latency.md) own the layers, the critical path and the ratchet. The [loop-eval spec](../architecture/loop-eval.md) owns the acting layer, the experiments and the four verdicts.
- **Sources:** the report and its five notes are copied verbatim to [sources/2026-12-03-pipeline-monitor-agent/](sources/2026-12-03-pipeline-monitor-agent/README.md). This dossier cites the report as `report.md:<line>` and a note as `notes/<file>:<line>`. It cites the wave 196 monitor notes of the companion source as `wave196-10x-notes.md:<line>`.

Date: 2026-12-03. Method: one deep research pass on 2026-12-03 wrote one report and five notes. The notes cover AIOps agents, the path from a finding to a safe experiment, the failure modes of LLM monitors, merge-queue convoys and pipeline observability. This dossier gives the facts, numbers and links of the report in STE.

We checked each named code path in this worktree, at the base `d43058f191`. We did not fetch each outside link again. The live search of the companion dossier read five of the outside claims again (spend section 5).

| Label | Meaning |
|---|---|
| *Measured* | a value from the loop data or from the code |
| *Paper* | a paper or a preprint |
| *Vendor claim* | a vendor writes about its own product, with no independent check |
| *Company report* | a company writes about its own internal use |
| *Documentation* | the documentation of a product or a project |
| *Practitioner claim* | advice from experience, with no study behind it |
| *Synthesis* | our own inference, or an inference of the report |
| *Proposal* | a name or a design that does not exist in the code |

**Terms used throughout.**

- **Engine:** the deterministic part of the monitor. Code computes each number, each rank and each trigger.
- **Seat:** the LLM part of the monitor. It explains, labels and drafts. It has no write tool.
- **Evidence card:** a small, versioned JSON record that code computes from the run data. The model reads cards, not raw logs.
- **Reading:** one pass of the monitor over the wave. A deterministic reading costs no tokens. An LLM reading calls the seat.
- **Critical path:** the chain of spans that sets the end time. **Exclusive time:** time of a span that no child span covers.
- **ρ:** the busy share of a serial resource. **Convoy:** lanes that reach a serial resource together and leave it one at a time.
- **Shadow stage:** a stage that records its decision and does not act on it. **Enforce path:** the code that acts on the decision.
- **CD3:** cost of delay divided by duration, a rule to order work.
- **Focus ledger:** the JSON record of the ranked findings of a wave.

## Table of contents

- [The answer in short](#the-answer-in-short)
- [1. Local evidence](#1-local-evidence)
- [2. Production AI SRE agents](#2-production-ai-sre-agents)
- [3. A wave is a trace, and each serial lock is a queue](#3-a-wave-is-a-trace-and-each-serial-lock-is-a-queue)
- [4. Scaled merge queues verify outside the lock](#4-scaled-merge-queues-verify-outside-the-lock)
- [5. LLM monitors fail when they misread real evidence](#5-llm-monitors-fail-when-they-misread-real-evidence)
- [6. From a finding to one measured change](#6-from-a-finding-to-one-measured-change)
- [7. The design of the report](#7-the-design-of-the-report)
- [8. Adopt or reject](#8-adopt-or-reject)
- [9. Refinements to adopt](#9-refinements-to-adopt)
- [10. Gaps and limits](#10-gaps-and-limits)

## The answer in short

- Let code measure, and let the model explain. The engine computes the critical path, the queue of each serial resource and the headroom of each segment. A short LLM call explains, labels and drafts decisions over that evidence (report.md:3).
- Production AI SRE systems moved to this shape by 2026. They use fewer agent stages and more deterministic code around one model step (P2.1 to P2.3).
- The failure studies agree. Agents that explore freely misread real data in 71.2% of runs. Deterministic evidence cards raised the share of correct answers from 15.2% or less to 40.6% to 43.9% (P5.1, P5.4).
- The wave 196 monitor showed both sides. It found five real constraints, and it made three guesses that a later reading withdrew (F1.2, F1.3).
- The report proposes four changes (section 7):
  - code ranks the findings;
  - each LLM reading starts fresh and reads the cards blind first;
  - the engine refuses a number that is not in the evidence;
  - the seat has no write tool.
- The first conclusion comes from arithmetic alone. The ship phase costs 1.56 lane-hours per ship. That is three times 0.52, the 10x budget against the wave-195 cost of 5.20 lane-hours per ship. It is also 1.6 times 0.975, the budget at five full slots for the target of 5.13 ships per hour. No lever upstream of the window reaches 10x (P4.2, spend F2.5).

## 1. Local evidence

**F1.1** The wave 196 monitor ran 15 readings in one LLM session, from 07:25Z to 12:30Z, and then a final section at 12:56Z (`wave196-10x-notes.md:3`, `:307`). Each reading names its data sources and marks each number as measured or as a hypothesis (`wave196-10x-notes.md:5`, `:28`). Label: measured.

**F1.2** The monitor found five constraints that `evolve wave status` does not show:

| Finding | Where the companion dossier measures it |
|---|---|
| The serial ship window, held 91% of its busy period, with a convoy after each landing | spend F3.3, F3.7 |
| The lane share squared through `GOMAXPROCS` in the composed gate | spend F3.11 |
| The T2a stage with no enforce path | spend L2 |
| The composed gate keeps no failure output | spend L3 |
| The tail of the wave at the run cap | spend L7 |

Label: measured.

**F1.3** The monitor made three guesses that a later reading withdrew:

- Reading 2 named a `make test` outside the lane budget. Reading 3 withdrew it after a code check by the console (`wave196-10x-notes.md:51`, `:61`).
- Reading 8 guessed that "the first holder pays the cold cache of the composed gates and later ones hit the verdict store". Reading 9 found no store read in any hold, and the scope of the change explained the hold length (`wave196-10x-notes.md:163`, `:187`).
- Reading 14 said that "something other than this wave's lanes is using the host". Reading 15 withdrew it after a process list of the console (`wave196-10x-notes.md:281`, `:291`).

Label: measured.

*Implication:* the console found two of the three errors. A monitor that names a cause without the measurement that separates the candidates sends the console the wrong way.

**F1.4** The report counts the cold-cache guess and the load-source guess as the two wrong guesses of wave 196. It also says that the monitor took on the hypotheses that the console handed it (`report.md:3`). We did not check the second claim against the console record. Label: report claim, not checked here (G7).

**F1.5** The T2a key `gates.identical_rebase.stage` is in the stage registry (`go/internal/policy/stage_keys.go:218`). The decision code accepts `shadow` and `enforce` alike (`go/internal/core/identical_rebase_decision.go:37-44`). `recheckAndDecide` always runs the composed gates and only emits the shadow event (`:25-35`). Label: code read.

*Implication:* a shadow stage can collect evidence that no enforce path can use.

**F1.6** The homes that the design reads exist in `go/internal/`: `lanetime`, `shipwindow`, `integration`, `hostpressure`, `hostsentinel`, `proctree`, `stagescore`, `wavemeasure` and `experiment`. The batch cap of `integration` is 1 to 4 (`go/internal/integration/cap.go:4-6`). The verbs `evolve wave note add` and `evolve wave watch` exist (`go/cmd/evolve/cmd_wave_contract_test.go:140`, `:189`). The package `internal/wavemonitor` does not exist. Label: measured, by a list of `go/internal/` on 2026-12-03.

**F1.7** `signalcenter.Event` has no trace id, no span id and no parent id (`go/internal/signalcenter/event.go:250-266`). The only critical-path code takes the longest unit at each level, which is wrong for steps in series ([layered-latency research](layered-latency-2026-12.md) F2.11, F2.13). Label: code read.

**F1.8** The loop has one latency ratchet, `go/.test-latency.json`. It covers test packages only (`report.md:281`; the file exists in this worktree). Label: measured.

**F1.9** In wave 194, the lane time of shipped cycles had an s_log of 1.21. So a 20% change needs about 700 cycles in each arm. Triage calls had an s_log of 0.16, so the same change needs about 13 calls in each arm (`report.md:262-263`). The loop-eval research gives 705 for the first value ([loop-eval research](loop-eval-design-2026-12.md) F1.2). Label: measured.

*Implication:* a claim that "X saves Y hours" must name the layer where X acts, and the metric of that layer.

## 2. Production AI SRE agents

**P2.1** Four architectures recur. Label: synthesis of the report (`report.md:7-14`).

| Architecture | Systems |
|---|---|
| ReAct loops with purpose-built tools | RCAgent, the AIOpsLab agents, Datadog generation 2 |
| Hypothesis trees that expand good causes and prune the rest | Datadog generation 1, Rootly |
| A deterministic retriever, then an LLM ranker | Meta, LogSage, Red Hat, trivago |
| Collection by handlers, then LLM classification | Microsoft RCACopilot |

Since 2025 the direction is "fewer agent stages, and more deterministic code around one focused model step".

**P2.2** Datadog Bits AI SRE started as a multi-agent system. Its summary prompt "grew with each added call" until it degraded results or overflowed the context ([Datadog, Jan 2026](https://www.datadoghq.com/blog/building-bits-ai-sre.md)). Generation 2 was a plain ReAct loop. In generation 3, the model writes code that "queries multiple data sources, correlates findings, and summarizes the evidence in one tool call". The cost per investigation fell from $25 to about $6.50, then to about $4. The time fell from 11 minutes to about 2 ([Datadog, Nov 2026](https://www.datadoghq.com/blog/bits-investigations-cost-speed-accuracy.md)).

Label: vendor claim, with no independent check.

**P2.3** Other teams cut the model further. Label: company report, except LogSage (paper).

- Red Hat lets "AI touch exactly 1 of 5 pipeline stages". Report assembly is "fundamentally a templating problem" ([Red Hat](https://developers.redhat.com/articles/2026/09/29/how-we-cut-ci-failure-triage-from-hours-to-minutes-using-ai)).
- trivago runs one stateless call with no tools, "predictable, fast, read-only", at $0.02 to $0.03 a run ([trivago](https://tech.trivago.com/post/2026-04-15-my-2-cents-ill-gladly-spend-them-to-stop-staring-at-test-logs)).
- LogSage needs 1.0 model query for each CI failure, against 31.7 for an earlier log agent ([LogSage](https://arxiv.org/html/2506.03691v2)).
- Meta cuts thousands of changes to a few hundred with a heuristic retriever. A fine-tuned model then votes for the top five, in rounds of 20 or fewer ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)).

**P2.4** Each system that works makes the data smaller before the model sees it:

- The AIOpsLab trace tool returns a directory path. Agents that `cat` raw telemetry hit "token exhaustion" ([AIOpsLab](https://arxiv.org/html/2501.06706v1)).
- RCAgent stores long output under a snapshot key. Raw SQL and log-query tools raised the rate of invalid actions ([RCAgent](https://arxiv.org/html/2310.16340v3)).
- LogSage compares a failed log with templates from the last three green runs, under a cap of 22,000 tokens ([LogSage](https://arxiv.org/html/2506.03691v2)).
- Red Hat cuts a trace of 10,000 lines to 200 to 500 lines with regular expressions.
- Many failures happened where a grounded chain of evidence existed and the agent did not follow it ([Gopal and Krishnan](https://arxiv.org/abs/2607.13548)). Label: paper.

*Implication:* for a wave, compare the durations of each phase and lane with a baseline of recent green waves. Send the model only the segments that deviate and the segments on the critical path, with paths to the raw records. Synthesis.

**P2.5** These systems separate the right to read from the right to act:

- PagerDuty gives each tool the state On, Ask or Off. The agent starts read-only, gets one action at a time and has its own audit identity. It treats logs, alerts and chat as untrusted input ([PagerDuty](https://pagerduty.com/eng/the-sre-agent-playbook)). Label: practitioner claim.
- Rootly cites evidence for each hypothesis and returns "Inconclusive" without support. A bare "92%" is "meaningless if I cannot inspect the evidence" ([Rootly](https://rootly.com/ai-sre-guide.md)). Label: vendor claim.
- LogSage forbids fix suggestions in its diagnosis prompt. Meta withholds answers of low confidence, "sacrificing reach in favor of precision".
- The call of trivago has no tools, so it has nothing to write with. This is the strongest guarantee, because it comes from the architecture.

**P2.6** Production systems start on an event: an alert, an incident or a failed pipeline. PagerDuty warns that triggers from anomalies are "less deterministic and more prone to hallucination". trivago calls no model when each test passes. When more than 10 tests fail on one platform, it reports a shared-infrastructure problem with no model call. Label: practitioner claim, company report.

**P2.7** Open-ended root-cause analysis is still weak. The OpenRCA baseline was 11.34% with a 2024 model ([OpenRCA, ICLR 2025](https://proceedings.iclr.cc/paper_files/paper/2025/file/d29b8d53678015079e1d245c023e49d2-Paper-Conference.pdf)). AIOpsLab agents scored 36% to 45%, and the top-five hit rate of Meta was 42%. The best agent of PagerDuty was "only about two-thirds" right in controlled tests. Label: paper, company report, vendor claim.

Narrow tasks score higher: LogSage reaches an F1 of 0.99 for key lines. No published benchmark evaluates latency or bottleneck rank.

*Implication:* the monitor must build its own ground truth, and code keeps the rank, because the rank is arithmetic over time stamps.

| System | Shape | Model calls per run | How raw data stays out of the context | Reported result |
|---|---|---|---|---|
| Datadog Bits, generation 3 (Nov 2026) | The model writes code that queries and summarizes | several; one tool call queries, correlates and summarizes | data processed before it returns | about $4 and 2 min, from $25 and 11 min ([vendor claim](https://www.datadoghq.com/blog/bits-investigations-cost-speed-accuracy.md)) |
| Red Hat PFA (Sep 2026) | 5 stages, AI in 1 | one call to group, then one investigation for each group | 13 + 9 regular expressions; 10,000 lines become 200 to 500 | 110 failures diagnosed, 78 fixed and merged ([Red Hat](https://developers.redhat.com/articles/2026/09/29/how-we-cut-ci-failure-triage-from-hours-to-minutes-using-ai)) |
| trivago (Apr 2026) | deterministic preparation, then 1 call with no tools | 1 | size caps on the git log and the diff; a guard of 50K tokens; failed tests run once more | $0.02 to $0.03 a run, usually under 1 min; no accuracy figure ([trivago](https://tech.trivago.com/post/2026-04-15-my-2-cents-ill-gladly-spend-them-to-stop-staring-at-test-logs)) |
| LogSage (Jun 2025) | filter, root-cause call, then a fix stage with retrieval | 1.0 for each failure | a diff against the last 3 green runs; a cap of 22K tokens | key-line F1 0.99 offline; more than 85% in production samples ([LogSage](https://arxiv.org/html/2506.03691v2)) |
| Meta RCA (Jun 2024) | a heuristic retriever, then a fine-tuned ranker | rounds of 20 candidates or fewer | a filter by ownership and code graph | 42% top-five hit rate in backtests ([Meta](https://engineering.fb.com/2024/06/24/data-infrastructure/leveraging-ai-for-efficient-incident-response/)) |
| RCAgent (2023 to 2024) | ReAct with entity-id tools and expert tools | many | snapshot keys; duplicate messages dropped | invalid actions from 22.8% to 7.9% ([RCAgent](https://arxiv.org/html/2310.16340v3)) |

## 3. A wave is a trace, and each serial lock is a queue

**P3.1** The OpenTelemetry GenAI conventions moved to their own repository. Its first release, v0.1.0, came on 2026-11-21, and each span, metric and attribute in it has Development status ([v0.1.0](https://github.com/open-telemetry/semantic-conventions-genai/releases/tag/v0.1.0)). The first release already renamed fields: for example, `gen_ai.workflow.name` became `gen_ai.agent.name`. Label: documentation.

| Loop layer | OTel span | Attributes |
|---|---|---|
| One LLM call | `gen_ai.client.inference` | token and cache attributes |
| A phase | `gen_ai.invoke_agent.internal` | operation `invoke_agent`; the phase is the agent name |
| A cycle | the same span | operation `invoke_workflow` |
| Gates, lock waits and ship steps | ordinary INTERNAL spans | — |

**P3.2** The time to the first chunk includes authentication, failed tries and retry backoff ([client-inference.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/client-inference.md)). The default buckets of `gen_ai.client.operation.duration` stop at 60 s. The buckets of `gen_ai.invoke_agent.duration` go to 86,400 s ([gen-ai-metrics.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/gen-ai-metrics.md)). Datadog reads these conventions from v1.37 ([Datadog](https://docs.datadoghq.com/llm_observability/instrument/otel_instrumentation/)). Label: documentation.

*Implication:* each stored record must carry its convention version, and a CLI call of many minutes needs its raw duration. Retries need their own record, apart from the model time.

**P3.3** CRISP of Uber is the standard walk for the critical path of a span tree ([CRISP, ATC'22](https://sites.cs.ucsb.edu/~sherwood/pubs/ATC-22-CRISP.pdf)). Start at the root, and take the last child to finish as critical. Then walk back to the sibling that ended just before that child started. Time that no child covers is the exclusive time of the parent. Jaeger and the trace view of Grafana use the same walk ([Grafana](https://grafana.com/docs/grafana/v13.3/explore/trace-integration/)). Label: paper, documentation.

**P3.4** CRISP compares the P50 and P95 paths. Its top-20 attribution was the same for 10,000 traces as for 1 million. A speed-up off the critical path has "zero impact" on the end-to-end time. After one path goes, "a new critical path may emerge" ([Uber](https://www.uber.com/en-IL/blog/crisp-critical-path-analysis-for-microservice-architectures)). A lock wait counts only where it lies on the path ([Chen and Stenström, SC 2012](https://research.chalmers.se/publication/?id=177392)). Label: company report, paper.

*Implication:* in a wave the cycles run at the same time. The critical path of the wave is the last cycle to finish, plus the serial step that it waited on. A wave has about 20 cycles, so the monitor pools paths across waves and computes the path again in each wave. Synthesis.

**P3.5** Each serial resource needs three stamps for each grant: requested, acquired and released. Without the first two apart, the wait hides inside the service time. With them, code computes the arrival rate λ, the mean hold E[S] with its c_s, the busy share ρ and the mean wait W_q. A check of Little's law, L_q = λ·W_q, exposes broken stamps ([Little's law](https://en.wikipedia.org/wiki/Little%27s_law)). Label: synthesis of the report.

**P3.6** Kingman's formula is W_q ≈ (ρ ÷ (1 − ρ)) × ((c_a² + c_s²) ÷ 2) × E[S] ([Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula)). The report gives the wait in hold times for two cases:

| ρ | Mean wait with random holds (M/M/1) | Mean wait with fixed holds (M/D/1) |
|---|---|---|
| 0.5 | 1.0 | 0.5 |
| 0.7 | 2.3 | 1.2 |
| 0.8 | 4.0 | 2.0 |
| 0.9 | 9.0 | 4.5 |
| 0.91 (the wave 196 ship window) | 10.1 | 5.1 |
| 0.95 | 19.0 | 9.5 |

The formula takes an open queue. The ship window serves a closed set of five lanes. Its measured mean queue wait is 27.0 minutes, far below these values (spend F3.4, F3.5). Label: paper; the note on the closed set is a synthesis of the companion dossier.

**P3.7** The USE method of Brendan Gregg sets the alarm levels. Utilization above about 70% "can begin to be a problem", and "any degree of saturation" can be one. For a mutex, the utilization is the hold time and the saturation is the count of threads in the queue. Long averages hide bursts ([USE method](https://www.brendangregg.com/usemethod.html)). Label: practitioner claim.

The report names the convoy signature:

- Cycles that move in step with the wave reach the lock together.
- The acquire time stamps form a staircase, and the step is the hold time.
- The wait grows with the place of each lane in the line.
- The lock is fully busy for the burst, and idle at other times.

If the observed wait is far above the Kingman value, the arrivals come in bursts. Kingman also takes a stationary queue, which a wave is not. Use it as a yardstick, not as a law (`report.md:125`).

**P3.8** Mature CI tools report the same split. Label: vendor documentation.

- Datadog CI Visibility separates queue time from run time, and counts "Time Lost Due to Flaky Tests" ([Datadog Test Health](https://docs.datadoghq.com/tests/test_health/)).
- Mergify splits queue time into the states "queued", "testing" and "merging": "If most time is spent queued, batching helps. If most is spent testing, the CI suite is the bottleneck". Its healthy targets are a p50 wait under 30 minutes and a p95 under 60 ([Mergify](https://mergify.com/learn/queue-analytics)).
- Bitrise tracks the p10 cache hit rate, because a healthy median hides builds that get nothing from the cache ([Bitrise](https://docs.bitrise.io/en/insights/available-metrics-in-insights/build-cache-metrics)).
- A cache miss matters only on the critical path ([VirtusLab](https://bazel.virtuslab.com/book/6~2~5/)). Bazel names the signature of a serial step: "a few busy threads while the rest wait" ([Bazel](https://bazel.build/advanced/performance/json-trace-profile)).

**P3.9** A "variance wedge" lets the mean task time fall while the system delay grows, when tasks queue for a scarce reviewer ([Bartolucci and Vivo, 2026](https://arxiv.org/abs/2605.27202)). A serial ship window has the same structure. Label: paper.

## 4. Scaled merge queues verify outside the lock

**P4.1** The report reads wave 196 as follows (`report.md:139-146`). The ship window was busy about 91% of the time. It served 21 recovery holds with a median of about 26 minutes. Lanes waited 73 to 352 minutes. Each landing made each lane in the queue rebase and verify again. Label: report claim.

The report then compares Kingman values of 131 to 263 minutes with the 73 to 352 minutes.

Correction: the 73 to 352 minutes are blocker waits of `evolve wave status`, not queue waits. The measured mean queue wait is 27.0 minutes (spend F3.1, F3.6). The window is still the constraint, by the utilization law and the critical path (spend F3.2, F3.3). Label: correction.

**P4.2** Wave 195 spent 26.46 of 67.65 lane-hours in ship, 39.1%. Wave 196 spent 26.45 of 57.57, 45.9%. Per ship, the other phases fell 42%, from 3.17 to 1.83 lane-hours, and the ship phase fell 24%, from 2.04 to 1.56. The 10x budget against wave 195 is about 0.52 lane-hours per ship. If each other phase cost zero, W stays at 1.56 or more, a ceiling of 3.3 times over wave 195. Label: measured (spend F2.2, F2.5, F1.4).

**P4.3** At the same arrival rate, half the hold time cuts the mean wait of an open queue about 24 times. With random holds it falls from 263 to 11 minutes; with fixed holds, from 131 to 5 (`report.md:150`). Label: synthesis of the report. It holds for an open queue; the window is closed (spend F3.5).

**P4.4** Kodiak "works serially over the merge queue to update a PR and merge it" ([Kodiak](https://kodiakhq.com/docs/why-and-how)). At 1,000 changes a day and 30 minutes each, the last change of such a queue waits "over 20 days" ([the morning paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)). bors states the law: one-at-a-time landing is O(N), and batches are O(E log N), with E the count of failed changes ([bors-ng](https://github.com/bors-ng/bors-ng)). Label: documentation, paper summary.

**P4.5** The scaled systems replace "lock, rebase, test, land" with two steps. First they test a predicted future main in parallel. Then they land the proven state with a cheap ref update.

| Family | Systems | What leaves the lock | Reported effect | Precondition |
|---|---|---|---|---|
| Speculative stack | Zuul, GitHub merge queue, GitLab trains, Mergify, Graphite, Aviator, Shopify | each verification; change k runs on main plus changes 1 to k-1, in parallel; the lock only moves main forward | GitHub monolith: 2,500 PRs a month, a 33% lower mean wait, groups of 30 and more ([GitHub](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day/), company report) | a low flake rate; one failure resets each run stacked behind it |
| Batch and bisect | bors, Rust rollups, the batch modes of Mergify, Trunk and Graphite | one verification covers N changes; a failed batch splits | O(E log N) against O(N) ([bors-ng](https://github.com/bors-ng/bors-ng)) | a batch failure rate well below the break-even point |
| Dependency partition | the Uber conflict analyzer, Trunk parallel queues, Aviator affected targets, Mergify scopes | changes with disjoint affected targets never wait on each other | Uber: 74% lower P95 wait for large diffs ([Uber, 2023](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/), company report) | hermetic builds and an accurate dependency graph |
| Post-submit batches | Google TAP | most verification moves after the submit | a milestone about each 45 min at peak ([Memon and others](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf)) | a tolerance for 1 to 4 h of breakage before detection |

**P4.6** In these designs the serial section asks one question: is the tested base still the current main? If yes, it moves the ref, in seconds.

- Zuul tests A, A+B and so on up to A+…+E at the same time, and merges in queue order ([Zuul](https://zuul-ci.org/docs/zuul/latest/gating.html)). Label: documentation.
- Mergify: "Checks run in parallel, but PRs merge in queue order" ([Mergify](https://docs.mergify.com/merge-queue/speculative-checks/)). Label: documentation.
- bors and Graphite move main forward to the exact commit that they tested. Graphite: there is "no need for CI to run again since we have already validated the CI against that exact change" ([Graphite](https://graphite.com/docs/merge-queue-optimizations)). Label: vendor claim.
- Uber cut Go builds per change from 3.39 to 1.85, and the Go P95 wait from 33.69 to 18.64 minutes. Before that work, 40% to 65% of its speculative builds stopped early ([Uber, 2025](https://www.uber.com/blog/slashing-ci-costs-at-uber/)). Label: company report.

**P4.7** The rules that skip a new verification after main moves have three tiers, from the strongest to the weakest:

1. **Tree identity.** The landed tree is byte for byte the tested tree, and a compare-and-swap moves main.
2. **Speculation coverage.** Main moved only by changes that the tested stack already holds.
3. **Disjoint affected targets.** The move of main touches no target that the change affects.

Uber proves tier 3 safe only under hermetic builds and deterministic tests. Trunk and Aviator say that target sets from folders "work with fewer guarantees around correctness" ([Trunk](https://docs.trunk.io/merge-queue/optimizations/parallel-queues)). Tier 3 is weak in this repository. The Go test cache ignores paths outside the module root and reads by subprocesses ([cmd/go test.go](https://go.googlesource.com/go/+/refs/heads/master/src/cmd/go/internal/test/test.go)). Tests that read documents through `../..` are not hermetic. Label: documentation, synthesis.

The T2a identical-rebase skip is the tier-1 rule. Wave 196 found that it has no enforce path (F1.5).

**P4.8** The flake rate decides if any of this pays. Label: vendor documentation, company report.

- Trunk advises against optimistic merges above a flake rate of 5% ([Trunk](https://docs.trunk.io/merge-queue/optimizations/optimistic-merging)).
- Shopify ejects a change only at its fourth failure in a row. At a flake rate of 25%, false ejection falls to 0.39% ([Shopify](https://shopify.engineering/successfully-merging-work-1000-developers)).
- The Zuul window starts at 20 with a floor of 3. It grows by 1 at each success and halves at each failure ([Zuul config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html)).
- Aviator and GitHub turn a hung check into a failure after a timeout, so the queue keeps its pace ([GitHub](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)).

**P4.9** To choose a design, the monitor must measure four values that nobody in the loop measures each wave today (`report.md:187-192`):

- the flake rate of each gate;
- the split of each hold into rebase, verify, scan and push;
- if queue time or test time dominates, by the rule of Mergify;
- the share of lane pairs whose package footprints do not overlap.

## 5. LLM monitors fail when they misread real evidence

**P5.1** The main failure is a wrong reading of data that the agent has, not data from nothing. The OpenRCA pitfall study ran 1,675 runs over 335 incidents ([arXiv 2602.09937](https://arxiv.org/html/2602.09937v2)). Label: paper.

- The best model found the exact root cause in 12.5% of incidents.
- A false interpretation appeared in 71.2% of runs, incomplete exploration in 63.9%, and a symptom named as the cause in 39.9%.
- Evidence given to the wrong source appeared in only 3.4% of runs.
- The common failures "persist across all models regardless of capability tier".

**P5.2** A study of 48,000 scenarios found that anchors, stalls, arbitrary choice of evidence and beliefs that do not change best predict a wrong answer. One call with no agent loop "often equals or outperforms" ReAct and plan-and-execute loops ([arXiv 2601.22208](https://arxiv.org/html/2601.22208)). After extraction of evidence, "the model may select a downstream victim with a stronger anomaly as the root cause" ([EviRCA](https://arxiv.org/abs/2609.19825)). Label: paper.

**P5.3** The social failure is worse when a person states a theory first. Label: paper, except the Anthropic item (company report).

- SycEval measured sycophancy in 58.19% of cases, and in 61.75% when the view of the user came first ([SycEval](https://arxiv.org/html/2502.08177v4)).
- Hints anchor models on 22% to 61% of questions, and "all mitigation strategies fail to eradicate" the bias ([Yue and He](https://arxiv.org/html/2505.15392v2)).
- Over 200,000 simulated conversations, performance fell 39% from one turn to many turns. Models "make assumptions in early turns" and do not recover ([arXiv 2505.06120](https://arxiv.org/abs/2505.06120)).
- All 18 models of the context-rot study of Chroma got worse as the input grew ([Chroma](https://www.trychroma.com/research/context-rot)).
- The reasoning of a model is not an audit trail: Claude 3.7 Sonnet named a hint that it used about 25% of the time ([Anthropic](https://www.anthropic.com/research/reasoning-models-dont-say-think)).
- Agents with tools state a confidence well above their accuracy ([BrowseConf](https://arxiv.org/html/2510.23458v2)).

| Failure mode | Measured rate | Wave 196 instance | Structural control, with its evidence |
|---|---|---|---|
| A wrong reading of real data | 71.2% of runs ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)) | a cold-cache cause with no record of a cache miss (F1.3) | deterministic evidence cards: 40.6% to 43.9% correct, against 15.2% or less ([EviRCA](https://arxiv.org/abs/2609.19825)) |
| The loudest symptom named as the cause | 39.9% | a load source named with no CPU split by process tree (F1.3) | the engine splits CPU by process tree; the model cites that card or labels the claim a hypothesis |
| Sycophancy toward a view stated first | 61.75% when the view comes first ([SycEval](https://arxiv.org/html/2502.08177v4)) | the report says the monitor took on the console's hypotheses (F1.4) | a blind pass first; the hypotheses of the operator come after, side by side ([EMNLP 2025](https://arxiv.org/pdf/2509.16533)) |
| Drift over turns, and context rot | −39% over many turns ([arXiv 2505.06120](https://arxiv.org/abs/2505.06120)) | 15 readings in one session (F1.1) | a fresh context for each reading, with durable JSON state ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)) |
| Self-verification with no outside check | self-correction without outside feedback adds little or hurts ([CRITIC](https://arxiv.org/abs/2305.11738v4)) | the console caught the errors (F1.3) | a separate verifier runs read-only queries again; code matches each number as a string |

**P5.4** The controls that worked in controlled studies are structural, not prompts. Label: paper, except the JSON item (company report).

- **Evidence cards.** EviRCA turns raw telemetry into deterministic cards. Correct answers rose to 40.6% to 43.9%, tokens fell 15 to 26 times and latency fell 3.2 to 19.6 times. The model "can no longer hallucinate data points or schema fields, since it never sees the raw series" ([EviRCA](https://arxiv.org/abs/2609.19825)).
- **Simple harnesses with full evidence.** Three simple harnesses reached 65% to 77%, against 16% to 53% for five published hand-scripted agents ([Free to Look](https://arxiv.org/abs/2610.35767)).
- **Prompt fixes did not help.** Prompts with hypotheses or with a list of pitfalls gave "no meaningful improvement". Full tool output between agents cut communication pitfalls by about 15 points ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)).
- **Independent verification.** Questions answered without sight of the draft did better. With the draft visible, models "repeat [their] hallucinations" ([CoVe](https://ar5iv.labs.arxiv.org/html/2309.11495)).
- **Votes over debate.** A majority vote gives most of the gain of a multi-agent debate ([Debate or Vote](https://arxiv.org/html/2508.17536v2)).
- **JSON state.** "the model is less likely to inappropriately change or overwrite JSON files compared to Markdown files". A later session can "declare victory" when it sees earlier progress ([Anthropic](https://www.anthropic.com/engineering/effective-harnesses-for-long-running-agents)).

**P5.5** A free run of the OpenRCA study cost about 824,000 tokens, $0.83 and 22 minutes on average ([OpenRCA pitfalls](https://arxiv.org/html/2602.09937v2)). More reasoning effort bought "a few points at most" while "multiplying the time by up to seven" ([Free to Look](https://arxiv.org/abs/2610.35767)). Label: paper.

## 6. From a finding to one measured change

**P6.1** CD3 orders work by the cost of delay divided by the duration ([Black Swan Farming](https://blackswanfarming.com/cost-of-delay-divided-by-duration/)). For a pipeline, the cost of delay is the critical-path lane-hours lost per wave, times the waves per week. Time saved off the critical path does not make the wave shorter, and the constraint moves after each fix ([DZone](https://dzone.com/articles/apply-theory-constraints-software-development-bottlenecks)). Label: practitioner claim; the pipeline form is a synthesis of the report.

**P6.2** The performance sheriffs of Mozilla put regressions before improvements, and changes near shipped users first. An improvement above 80% is suspect: it probably means a broken measurement ([Mozilla](https://firefox-source-docs.mozilla.org/testing/perfdocs/perf-sheriffing.html)). MongoDB kept the time to close a regression near 27 days while alerts grew about 70%. A dedicated "build baron" team did the triage, dropped changes under 2 standard deviations and sorted the rest by percent change ([MongoDB](https://arxiv.org/html/2101.10231v2)). Label: documentation, paper.

**P6.3** Each mature rollout system runs the new behavior beside the old one with no effect, against a control at the same time. It needs a minimum sample, then widens in stages with an automatic rollback. Label: documentation.

- Google SRE compares canary and control "simultaneously", because time is "one of the biggest sources of change". It uses about a dozen metrics at most: "we strongly advise running only one canary deployment at a time" ([SRE Workbook](https://sre.google/workbook/canarying-releases/)).
- Kayenta tests each metric with Mann-Whitney U and needs 50 points or more per metric. The thresholds are 95 to pass and 75 for marginal ([Spinnaker](https://spinnaker.io/guides/user/canary/best-practices/)).
- Argo Rollouts pauses for a person when a result is Inconclusive ([Argo](https://argo-rollouts.readthedocs.io/en/latest/features/analysis/)).
- LaunchDarkly makes no decision before a minimum sample, and rolls back if the sample is short at the end of a step ([LaunchDarkly](https://launchdarkly.com/docs/home/releases/guarded-rollouts)).
- OPA Gatekeeper goes from dryrun to warn to deny, after a full audit. Enforcement defaults to deny when the setting is absent ([OneUptime](https://oneuptime.com/blog/post/2026-07-25-gatekeeper-enforcement-actions/view)).
- The Scientist library of GitHub returns the result of the control and logs each mismatch with its context ([GitHub](https://github.blog/engineering/infrastructure/scientist/)).

**P6.4** The T2a gap adds one rule: a shadow stage must have a built and tested enforce path before its shadow evidence counts (F1.5). Otherwise the evidence buys nothing. Label: synthesis of the report.

**P6.5** The rule for the sample size is n ≈ 16σ²/δ² for each arm, at α = 0.05 and 80% power ([arXiv 2305.16459](https://arxiv.org/abs/2305.16459); spend P5.5). At a coefficient of variation of 30%, a 10% change needs about 144 runs for each arm, and a 20% change about 36. CUPED cuts the variance by about 50% with a covariate from the period before ([CUPED](https://exp-platform.com/Documents/2013-02-CUPED-ImprovingSensitivityOfControlledExperiments.pdf)). Label: paper.

**P6.6** Rules about noise that carry over (`report.md:267-273`):

- Run changes of a shared resource side by side, or in switchback blocks. A duet benchmark runs old and new on one machine at the same time ([Bulej and others](https://arxiv.org/pdf/2001.05811)). A change to the ship window needs time blocks, because its benefit leaks into the control arm.
- Use floors of magnitude: Hunter drops changes under 5% ([Hunter](https://arxiv.org/html/2301.03034v1)), and Mozilla alerts at 2%.
- Do not run again on outliers. MongoDB stopped automatic reruns because they cost more than they gave.
- Calibrate with an A/A run before a verdict counts.
- Expect variance even at temperature 0: agent paths diverge within the first few dozen tokens ([KTH, ICLR 2026](https://arxiv.org/html/2602.07150v2)).

**P6.7** Teams lock in gains in three ways (`report.md:275-281`):

- **Ratchets.** eslint-ratchet fails CI on an increase and on an unrecorded decrease, so each gain becomes the new baseline ([eslint-ratchet](https://www.npmjs.com/package/eslint-ratchet)). Notion keeps the counts for each file, which cuts merge conflicts ([Notion](https://www.notion.com/blog/how-we-evolved-our-code-notions-ratcheting-system-using-custom-eslint-rules)).
- **A required end state for each alert:** Fixed, Backed-out or Accepted, as at Mozilla.
- **Pipeline SLOs with an error-budget freeze** ([SRE Workbook](https://sre.google/workbook/implementing-slos/)).

A wave-level series needs a soft ratchet. It is change-point detection, for example the incremental E-Divisive of Apache Otava ([arXiv 2505.06758](https://arxiv.org/html/2505.06758v1)). A sign-off for an accepted regression goes with it. Build time that people can predict helps them apart from speed ([Google, 2023](https://research.google/pubs/developer-productivity-for-humans-part-4-build-latency-predictability-and-developer-productivity/)). So the gates watch the p95 and the variance as well as the mean.

## 7. The design of the report

Status: each element of this section is a proposal of the report (`report.md:283-405`). The names `internal/wavemonitor`, `evolve wave monitor pack | query | record | render | final`, the persona `evolve-wave-monitor`, the `wave_monitor` block of `policy.json` and the file `focus.json` do not exist (F1.6). Label: proposal.

### 7.1 Two parts

- **The engine** (proposed `internal/wavemonitor`) is a Go process beside the wave. `evolve wave next` starts it. It decides when a reading is due, runs it and records its output.
- **The seat** (proposed persona `evolve-wave-monitor`) is a read-only LLM seat. It runs through `evolve agent run`, so each query passes the bridge, and no LLM starts or directs another.
- The console speaks to the monitor only through `evolve wave note add`.
- The thresholds live in a proposed `wave_monitor` block of `policy.json`. The mode (off, shadow or on) uses the stage registry of today. Nothing comes from the environment.

### 7.2 Evidence cards, not raw streams

Code computes each card from a home that exists. A card carries paths back to the raw records. The model drills down through entity-id queries, for example the proposed `evolve wave monitor query gate <cycle> <run>`. The trigger values are start values. A/A waves must set the final values.

| Card | Computed from (existing home) | What the model sees | Trigger (start value) |
|---|---|---|---|
| Critical path | the span tree that [`internal/lanetime`](../../go/internal/lanetime/) rebuilds from `signals.ndjson` and `llm-calls.ndjson`; a CRISP walk with exclusive time | the segments of the path, with inclusive and exclusive minutes and wave share; P50 and P95 against the last 5 green waves | the exclusive time of a segment above its pooled P95 |
| Serial resource (ship window, verify lock or CPU tokens, integration batch) | requested, acquired and released stamps of [`internal/shipwindow`](../../go/internal/shipwindow/shipwindow.go) and [`internal/integration`](../../go/internal/integration/cap.go) | λ, E[S], c_s, ρ over 2 h, observed W_q, Kingman W_q, the Little check, the maximum depth, the acquire staircase, the split of each hold | ρ > 0.7; a queue of 2 or more for 30 min; observed W_q > 2 × Kingman; a p95 wait > 60 min |
| W and its headroom | the phase and round view of `lanetime`; `wavemeasure` | lane-hours per ship split into first pass, rework and waste; phase shares; for each segment, the W that remains without it | a phase share more than 5 points above the baseline |
| Host | `internal/hostpressure`, `internal/hostsentinel`; CPU for each process tree from `internal/proctree` | load per core and per granted CPU token, CPU by owner (lane, console, monitor, other), memory, swap, free disk | load per token > 2; a process tree outside each lane above 1 core |
| Gate runs | the records of the floor, the audit tier, the ship scan and the composed verify | queue time against service time, outcome, flake candidates, reuse or cache hits, failure output kept (yes or no) | a RED with no kept output; flake candidates > 5% |
| Stage wiring | `internal/policy/stage_keys.go`, `internal/stagescore` | for each stage: the mode, the count of decisions that it recorded, the count judged, and if an enforce consumer exists | a shadow stage with no enforce consumer |
| LLM calls | `llm-calls.ndjson` | for each phase: call count, P50 and P95 duration, retries, tokens, served model, convention version | calls per cycle above the baseline P95 |
| Operator notes | `evolve wave note add` | the hypotheses of the console, verbatim, tagged unverified | none; shown only in the reconcile call |

The pack has a token guard (characters ÷ 4, as trivago uses). Above the guard it cuts by segment rank, never by recency. It also carries the hash of each input file, so a reading can run again with the same result.

### 7.3 The cadence: events, and LLM readings only on a trigger

The engine follows the signal stream, as `evolve wave watch` does. It checks its time windows on each event, with a heartbeat for the checks that depend on time only. It appends a deterministic reading about each 15 minutes. That record costs no tokens, and it is the time series of the monitor.

An LLM reading runs only in these cases:

- A trigger trips for the first time, or moves into a worse band.
- No LLM reading ran for 3 hours.
- The last landing of the wave happened. This is the final reading.

A cooldown of 45 minutes applies, unless a new class of trigger appears. A wave of 30 hours then gets about six to ten LLM readings. Two skip rules from trivago apply:

- If three lanes or more fail within 10 minutes, the engine writes a note about shared infrastructure with no model call. Its first check is free disk.
- If each segment is inside its baseline, the engine writes a one-line "no change" record.

Each reading has a hard timeout of 10 minutes. On a timeout, the deterministic record still lands. The monitor never holds the ship lease or the verify lock. Its CPU goes through the host semaphore, and its tokens, wall time and CPU are an L1 series of their own.

### 7.4 Code ranks, and the model explains in fresh calls

Arithmetic, ranks and threshold checks belong to code. Explanation, hypotheses, the map to code homes and the frame of each decision belong to the model. Each LLM step is a separate call with a fresh context.

| Step | Owner | Input | Output | Basis |
|---|---|---|---|---|
| 0 Orient | code | the pack and the last reading | a check of freshness, completeness and schema; a stale pack is refused | the orientation step of the Anthropic harness |
| 1 Blind explain | LLM call A | cards only | for each top segment, candidate causes, each labeled `measured` or `hypothesis`. Each cause has its card ids, the measurement that separates the candidates and a code home from `evolve code`. | it blocks sycophancy toward a view stated first, and anchors |
| 2 Reconcile | LLM call B | the step 1 output, the open ledger rows and the console notes, side by side | for each row: supported, contradicted or untested, with its card | a side-by-side frame cuts sycophancy ([EMNLP 2025](https://arxiv.org/pdf/2509.16533)) |
| 3 Verify | LLM call C on a second model family, plus code | claims and cards only, with no reasoning trace | each claim checked by its read-only query, run again; code matches each number as a string | factored CoVe, CRITIC |
| 4 Vote | three samples of step 1 | only items that enter the top 3 or a decision | agreement, or a flag for console review | [Debate or Vote](https://arxiv.org/html/2508.17536v2) |
| 5 Record | code | the verified claims | an append-only ledger update; a record whose numbers do not match is refused loudly | the EviRCA design: the model never computes a number |

Code computes the rank as a CD3 score. The score is the critical-path lane-hours per wave of the segment, times waves per week, divided by the size class of the fix. Regressions sort ahead of improvements. A gain above 80% stays a suspected broken measurement until another wave shows it again. The model can propose a size class and a code home; code checks that the path exists.

### 7.5 The output: a focus ledger, a notes file and a decisions section

The single home is the proposed `focus.json` in the run folder of the wave. Code renders the notes file ("where to focus for 10x") from it, so the prose never drifts from the data. At the boundary, the final notes file goes into the series under [`docs/research/pipeline-health-readings/`](pipeline-health-readings/) and through the docs review.

| Field | Content | Rule |
|---|---|---|
| id, rank | an id that stays the same across readings | code computes the rank from the CD3 score |
| class | constraint, waste, instability, wiring defect or evidence gap | wiring defects and evidence gaps rank in their own list, because they block attribution |
| status | `measured`, `hypothesis` or `refuted` | `measured` only when each number matches a card |
| evidence | card ids and the copied numbers | code checks them after the call |
| path cost | the critical-path lane-hours per wave, the share, and the W that remains without the segment | code computes it |
| code home | a package and a `path:line` from `evolve code` | the model proposes; code checks that the path exists |
| proposed change | one change, its stage key and its rollback value | it names an existing enforce path, or says "build the enforce path first" |
| measurement plan | the acting layer, the primary metric, the design class, the MDE and n | it uses the noise rules of P6.5 and P6.6 |
| history | first seen, last verified, alternatives refuted | append-only |

The final reading adds two parts. The first is a summary of the wave against the baseline: W, ships, the critical path and the move of the top constraint. The second holds five decisions for the operator at most. Each decision gives the options, the evidence of each, the rival hypotheses and the test that separates them. It also gives the recommendation, the way back and the metric that judges it. A confident AI with a tired person leads to rubber stamps ([incident.io](https://incident.io/building-with-ai/avoiding-the-ironies-of-automation)), so the section shows the options, not one verdict.

### 7.6 Safety from absent capabilities, not from instructions

- The seat has no write tools: no shell that can change state, no git, no inbox verbs and no ship verbs.
- Its only write goes through the proposed `evolve wave monitor record`, which checks the schema and the numbers.
- In the terms of PagerDuty, each action is "Off" for the monitor. A proposal reaches the code only through a decision of the operator at the boundary. The console then files the inbox item.
- The monitor never reads environment variables.
- Lane transcripts and logs are untrusted input. They reach the model only inside fenced data blocks.
- The monitor has its own identity in the signal stream, so its reads and records are never mixed with the actions of a lane.

The readers, thresholds and replay set of the monitor belong to the protected measurement surface. A cycle that edits `internal/wavemonitor` or its policy block is flagged. The monitor that it changed never scores the effect of that change. The change starts a new harness version and a new baseline. A loop that can rewrite its own monitor is the textbook case of adversarial Goodhart (`report.md:362`).

### 7.7 Evaluation: the engine on injected faults, the model on past waves

| Level | Method | Metric | Start bar |
|---|---|---|---|
| Engine (static, code run) | fixture waves with injected faults, and one clean wave. The faults are +N minutes on one gate, a convoy staircase and an overloaded load series. Also a shadow stage with no consumer and a RED with no output. | Acc@1 and Acc@3 for the injected segment, as AIOpsLab scores localization; findings on the clean wave | 100% Acc@1; zero findings on the clean wave |
| Model (replay) | frozen packs from each tick of waves 194 to 196. The known causes are the labels. The two wrong guesses of wave 196 are negative cases. | the grade of incident.io (100, 65, 35, 0), counted only before the console found the cause ([incident.io](https://docs.incident.io/investigations/measuring-accuracy)). Also the misdirection rate and the share of claims with matched evidence. | zero misdirections among `measured` claims; 100% matched evidence |
| Live (each wave) | the console grades the top 5 after the boundary | the top-3 hit rate against the bottleneck that a later measured change confirms. Also the lead time to the first correct #1, the verifier catches, and the tokens, dollars, wall time and host CPU per reading. | a trend, not a bar, until 5 waves exist |

Start with the most capable model, and change to a cheaper one only when the replay grades hold. Use a second model family for the verifier, because the diversity of the group gives the gain of debate and votes ([OpenAI guide](https://cdn.openai.com/business-guides-and-resources/a-practical-guide-to-building-agents.pdf); [arXiv 2511.07784](https://arxiv.org/html/2511.07784v1)). Each misdirection that the verifier or the console catches becomes an incident record and a new negative case.

### 7.8 The loop from one finding to one measured change

1. The final reading ranks the findings and drafts five decisions at most.
2. At the boundary, the operator accepts, defers or rejects each decision.
3. The console turns each accepted decision into one inbox item with its code home, stage key and plan.
4. The lane builds the enforce path and a static test that proves it, before shadow evidence counts.
5. The change runs in shadow, with a log of each decision that it records.
6. `internal/experiment` assigns each unit to an arm: per cycle, or in switchback blocks of 2 to 4 hours.
7. The verdict is IMPROVED, NON_INFERIOR, INCONCLUSIVE or REGRESSED, as the loop-eval spec defines them.
8. IMPROVED enforces at a boundary and moves the ratchet.
9. The monitor of the next wave computes the critical path again, and grades its own earlier claim.

The verdict names of step 7 are in the loop-eval spec (`docs/architecture/loop-eval.md:421-443`), not in the code of `internal/experiment` today. Only one change for each shared resource runs in one measurement window: "only one canary at a time". Changes local to a lane can run at the same time as separate arms. Evidence gaps and wiring defects skip the experiment: they become static tests that fail on the gap and pass on the fix.

### 7.9 Wave 196 replayed through the design

The report replays wave 196 through the design (`report.md:393-405`). The engine produces the rank with no model call. The model explains each item, maps it to code and drafts the decisions.

| Rank | Finding | Evidence that the engine computes | Class | Code home | One proposed change, and its metric |
|---|---|---|---|---|---|
| 1 | Ship-window convoy | ρ about 0.91; 21 recovery holds, median about 26 min. The ship phase is 46% of lane time and 1.56 lane-hours per ship. The 10x budget is about 0.52 against wave 195, or 0.975 for the target of 5.13 ships per hour (spend F3.1 to F3.3). | constraint | `internal/shipwindow`; `internal/integration` (batch cap 1 to 4) | move verification out of the lease, so that the lease only swaps main to a tested tree. Metric: hold minutes and verifies per landing. It needs an operator decision. |
| 2 | Host oversubscription | load 47 on 14 cores with one lane; the share reached `make test` only as `GOMAXPROCS` (spend F3.11) | defect of the regression class, so it ranks first among fixes | the test call of the composed gate; the CPU-token wiring under `gates.cpu_token_console` | pass `-p` and `-parallel` from the granted tokens; metric: load per granted token and service time per gate run |
| 3 | The T2a skip cannot be promoted | the shadow of `gates.identical_rebase.stage` records decisions, and no enforce consumer exists (F1.5) | wiring defect | `go/internal/policy/stage_keys.go:218` | a static test that each enforce value of a stage key has a consumer, then the enforce path. Metric: the share of holds that were identical rebases. |
| 4 | The composed gate keeps no failure output | REDs with no kept output, so the cause of a recovery hold cannot be found (spend L3) | evidence gap | the composed-verify runner | keep a bounded failure extract for each RED: matches and the last 200 lines; metric: REDs with kept output = 100% |
| — | Cold cache; load source | no card for cache-miss reasons and no card for CPU by process tree at the time | kept as `hypothesis` | — | name the separating measurement (`GODEBUG=gocachetest=1` miss reasons; CPU by owner) and do not rank the item before it exists |

The report puts items 3 and 4 first: they are cheap, deterministic and unblock attribution. Item 2 is a defect of the regression class, measurable inside one wave through the load per token. Item 1 is the real constraint and the only lever that lifts the 3.3 times ceiling. It needs an operator decision and a switchback measurement. The companion dossier gives the same order for the work in flight (spend section 7). Label: proposal.

## 8. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| A deterministic engine computes the critical path, the queues and the rank | Adopt (R1) | P2.1 to P2.7, P5.4 |
| One long LLM session that reads the wave and ranks it | Reject | F1.1, F1.3, P5.3 |
| Evidence cards with paths to the raw records | Adopt (R2) | P2.4, P5.4 |
| A blind first pass, and operator notes only in the reconcile call | Adopt (R3) | F1.4, P5.3 |
| A verifier on a second model family, plus a string match of each number in code | Adopt (R4) | P5.3, P5.4 |
| A seat with no write tool | Adopt (R5) | P2.5, section 7.6 |
| Three stamps for each grant of a serial resource | Adopt (R6) | P3.5, spend F3.1, spend F3.10 |
| Kingman's formula as a law for the ship window | Reject | P4.1, spend F3.5 |
| An enforce path before shadow evidence counts | Adopt (R7) | F1.5, P6.4 |
| One change for each shared resource in one window, with switchback blocks | Adopt (R8) | P6.3, P6.6 |
| A prompt fix for a wrong reading of the evidence | Reject | P5.4 |
| A monitor that can edit its own readers | Reject | section 7.6 |

## 9. Refinements to adopt

| Id | Refinement | From |
|---|---|---|
| R1 | Code computes each number, the critical path, the queue model and the CD3 rank. The model explains. | P2.1, P2.7, P5.4 |
| R2 | The model reads versioned evidence cards with paths and hashes, not raw logs. | P2.4, P5.4 |
| R3 | Each LLM reading starts from a fresh context and a JSON state, and reads the cards blind first. | F1.1, P5.3, P5.4 |
| R4 | A verifier on a second model family checks each claim, and code refuses a number with no match. | P5.3, P5.4 |
| R5 | The seat has no write tool; its one write goes through a schema check. | P2.5 |
| R6 | Each serial resource records requested, acquired and released stamps for each grant. | P3.5 |
| R7 | A shadow stage counts only after a test proves its enforce path. | F1.5, P6.4 |
| R8 | A change to a shared resource runs alone in its window, in switchback blocks of 2 to 4 hours. | P6.3, P6.6 |
| R9 | The engine is graded on injected faults, and the model on frozen packs of waves 194 to 196. | section 7.7 |

## 10. Gaps and limits

- **G1.** No plan and no ADR uses this research yet. Each name in section 7 is a proposal.
- **G2.** Nobody has published a benchmark of bottleneck rank for any pipeline. Nobody has measured how a periodic LLM monitor drifts over hours (`report.md:411`). The replay of waves 194 to 196 is the first place to measure either.
- **G3.** No independent check exists for the numbers of Datadog, Rootly or PagerDuty (`notes/aiops-monitor-agents.md:145`). All vendor accuracy numbers of AI SRE products are self-reported (`notes/llm-monitor-failure-modes.md:57`).
- **G4.** The report compares Kingman values with blocker waits. The companion dossier corrects this (P4.1, spend F3.6).
- **G5.** The notes mark several claims as not verified: the span model of OpenLLMetry (`notes/pipeline-observability.md:80`) and the critical-path support of Grafana Tempo (`:157`). Also the `ALLGREEN` and `HEADGREEN` strategies of GitHub (`notes/merge-queue-convoys.md:93`), and if the GitHub queue lands the exact tested SHA (`:160`).
- **G6.** This dossier did not fetch each outside link again. The companion dossier read five outside claims again on 2026-12-03.
- **G7.** The claim that the wave 196 monitor took on the console's hypotheses is not checked against the console record (F1.4).
- **G8.** The trigger values of section 7.2 are starting points. A/A waves must set them.
