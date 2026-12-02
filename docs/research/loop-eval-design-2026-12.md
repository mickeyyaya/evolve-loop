# Loop eval design: how to judge each change of a self-changing loop with real data (research, 2026-12)

> The plan that uses this research: [loop-eval-2026-12](../plans/loop-eval-2026-12.md). The design: [loop-eval](../architecture/loop-eval.md). The decision record: [ADR-0179](../architecture/adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md).
>
> The raw source, verbatim: [report.md](sources/2026-12-02-coding-agent-loop-eval-design/report.md) and its five notes under [notes/](sources/2026-12-02-coding-agent-loop-eval-design/notes/). This dossier gives the facts of that source in STE. Read a source file only to check a claim of this dossier.
>
> The layers, the critical path, the Track M verdict and the ledger of changes have their one home in the layered-latency set. That set is the spec [layered-latency](../architecture/layered-latency.md) and its research [layered-latency-2026-12](layered-latency-2026-12.md). This dossier cites the ids of that research with the prefix "latency research", for example latency research P5.10.

Date: 2026-12-02. Method: the [research skill](../../skills/research/SKILL.md) ran one deep research pass on 2026-12-02. It wrote one report and five notes: eval methodology, delivery metrics, harness infrastructure, small-sample statistics and self-improving agents. This dossier takes each fact, number and link of the report that the design uses. It adds local reads of the code with `path:line` on 2026-12-02.

Each outside claim gives the link that the report cites. This pass did not fetch each link again. Each claim has one of these labels:

- "measured": a count or a value from the loop data or the code;
- "paper": a paper or a preprint;
- "maker claim": a vendor or a lab writes about its own work;
- "practitioner claim": a practitioner gives advice from experience, with no study behind it;
- "synthesis": our own inference.

## Table of contents

- [What this dossier adds](#what-this-dossier-adds)
- [Terms used throughout](#terms-used-throughout)
- [1. Local evidence](#1-local-evidence)
- [2. Noise in the evals of coding agents](#2-noise-in-the-evals-of-coding-agents)
- [3. Experiments with a small sample](#3-experiments-with-a-small-sample)
- [4. A replay harness and valid tasks](#4-a-replay-harness-and-valid-tasks)
- [5. A judge that the optimizer cannot reach](#5-a-judge-that-the-optimizer-cannot-reach)
- [6. Delivery and throughput readings](#6-delivery-and-throughput-readings)
- [7. Records and hosted eval tools](#7-records-and-hosted-eval-tools)
- [8. Adopt or reject](#8-adopt-or-reject)
- [9. Refinements to adopt](#9-refinements-to-adopt)
- [10. Gaps and limits](#10-gaps-and-limits)

## What this dossier adds

The layered-latency research measures the time of each layer and asks for the measured delta of each change (rules M1 to M8). It compares the waves after a change with reference waves (latency research P5.10, P9.1 to P9.6). This dossier adds four subjects:

1. The noise of each layer, as a sample size for one effect.
2. The design of a randomized comparison inside the loop, with its statistics for small samples.
3. A replay harness that runs the same items again, for success and quality.
4. The protection of the judge, because the loop writes the data that judges it.

## Terms used throughout

- **Acting layer:** the layer where a change acts first, for example one triage call or one gate run. The layers are L0 to L4 of [layered-latency section 3](../architecture/layered-latency.md#3-the-layers).
- **s_log:** the standard deviation of the natural log of a duration. A value of 1.21 means a spread of about 3.4 times for one standard deviation.
- **MDE:** the minimum detectable effect at a given n, with α = 0.05 and 80% power.
- **Arm:** one variant of an experiment, for example `control` or `treatment`.
- **Switchback:** a design that moves the whole system between arms in time blocks.
- **A/A:** an experiment whose two arms are the same. It measures the noise and the false-positive rate.
- **pass^k:** the probability that all k tries of one task pass.
- **FAIL_TO_PASS, PASS_TO_PASS:** the hidden tests that a correct change makes pass, and the tests that must stay green.
- **Holdout:** a set of tasks that the loop never uses to choose or to tune a change.

## 1. Local evidence

### The noise of each layer in wave 194

**F1.1** The research pass rebuilt the lane time of each cycle and the duration of each call for wave 194 (cycles 2687 to 2721). It read `signals.ndjson` and `llm-calls.ndjson` of the run folders under `.evolve/runs/` on the runtime hub. Its lane total was 108.2 h, within 0.4% of the 107.76 h of the latency tool. Label: measured.

*Implication:* the values of each cycle agree with the baseline of [layered-latency section 2](../architecture/layered-latency.md#2-the-baseline), so the noise table below rests on the same records.

**F1.2** The research pass applied the planning rule n ≈ 16σ²/δ² (α = 0.05, 80% power) to log durations (P3.1). The MDE column takes one wave split into two equal arms. Label: measured, with the rule as given.

Rebuilt from the committed snapshot of wave 194, four rows reproduce. They are triage (n 34, s_log 0.159), scout (n 34, s_log 0.204), audit (n 60, s_log 0.743) and shipped lane time (n 16, s_log 1.210). A call row uses the model time of each phase span. The shipped row uses the lane time of each cycle with a `ship` span of verdict PASS. The router, TDD and build rows count single calls, which the snapshot does not hold, so they do not reproduce. The row of all started cycles has n 34 and s_log 2.031, against 2.02 here.

| Layer and metric (wave 194) | n | Geometric mean | s_log | MDE ratio, wave split in two | n per arm for a 20% change | n per arm for a 2x change |
|---|---|---|---|---|---|---|
| Router call duration | 173 | 0.4 min | 0.18 | 1.08x | 16 | 4 (rank-test floor) |
| Triage call duration | 34 | 0.5 min | 0.16 | 1.17x | 13 | 4 (floor) |
| Scout call duration | 34 | 0.6 min | 0.20 | 1.21x | 20 | 4 (floor) |
| TDD call duration | 46 | 2.8 min | 0.76 | 1.88x | 278 | 20 |
| Audit call duration | 60 | 3.0 min | 0.74 | 1.72x | 264 | 19 |
| Build call duration | 77 | 11.9 min | 1.38 | 2.45x | 917 | 64 |
| Cycle lane time, shipped cycles only | 16 | 152 min | 1.21 | 5.5x | 705 | 49 |
| Cycle lane time, all started cycles | 34 | 53 min | 2.02 | 7.1x | 1,964 | 136 |
| Ship rate (the PQ3 reading) | 66 per arm | p̄ = 0.42 | n/a | 24 points | 382 per arm for 10 points | n/a |

*Implication:* the sample for one 20% effect differs by a factor of 10 to 100 between layers. A change that acts on a triage call needs 13 calls in each arm. The same effect at the cycle layer needs about 700 shipped cycles in each arm. At 16 ships in a wave, that is about 88 waves (synthesis).

**F1.3** The cycle layer mixes two populations. Nine of the 34 cycles of wave 194 ended within 12 minutes: a skip, an empty triage or a failed TDD. Cycle 2707 ran 1,149 minutes. Label: measured.

*Implication:* a sample of shipped cycles only has a smaller spread, but it is survivorship. A change that makes slow cycles abort then looks like a gain. The analysis keeps each started cycle (intent to treat), and "shipped" is an outcome of its own.

**F1.4** The wall time of a build call holds the in-pane test runs of the builder. It also holds at least 7.25 h of lock timeouts in the pane. Label: measured.

*Implication:* a split of the call into inference, tool runs and waits lowers its variance. It also shows the part that a model change can move. Slices S4 and S6 of the [layered-latency plan](../plans/layered-latency-2026-12.md#6-components) build that split.

**F1.5** One wave gave a ship rate of 16 of 34. Its Wilson interval is 31% to 63%. The panel reading PQ3 gives an MDE of 24 points at 66 cycles in each arm (`docs/architecture/llm-quality-indexes.md:56`). A 10-point effect needs about 382 cycles in each arm (`:229`). Label: measured.

*Implication:* a rate from one or two waves cannot judge a change of a few points.

**F1.6** The figures of F1.2 come from one wave and assume independent cycles. The cycles of one wave share the host and the API. The effective n is n/(1 + (m − 1)·ICC), where m is the cluster size and ICC is the intraclass correlation. At an ICC of 0.1 and 30 cycles, the effective n is about 8. The ICC of the loop is not measured. Label: synthesis, with the formula as the report gives it.

*Implication:* the figures of F1.2 are optimistic. The gap between the layers stays, because it is a factor of 10 to 100.

### Where the time and the waste go

**F1.7** Wave 194 spent at least 27.7 lane-hours in waits. Label: measured.

| Wait | Lane-hours |
|---|---|
| the queue of the ship window | 11.90 |
| the host lock of the orchestrator | 8.57 |
| lock timeouts in build panes | 7.25 or more |

*Implication:* each layer has a queue time and a service time. The span model of layered-latency already names them `wait` and `work` ([section 4](../architecture/layered-latency.md#4-the-span-model)).

**F1.8** The report writes throughput as X = S·U/W. X is ships per hour, S the slot count, U the utilization and W the lane-hours per ship. W = c̄/ŷ, where c̄ is the lane-hours per started cycle and ŷ is the ship rate. For wave 194, c̄ = 107.76/34 = 3.17, ŷ = 16/34, W = 6.7 and X = 5 × 0.803/6.7 = 0.60 ships per hour. Label: measured inputs, synthesis for the identity.

*Implication:* each change acts on one term of the identity. That gives each change a home term.

**F1.9** W splits by outcome. For wave 194 it is 1.24 lane-hours of first pass, 3.53 of rework and 1.93 of waste for each ship, plus 0.05 of router gaps. Rework is the repeat rounds inside shipped cycles. Waste is the cycles that never shipped. In wave 194, 72.9% of the lane time was rounds after the first. Label: measured.

*Implication:* most changes act on a count (the rounds for each cycle) or on a unit cost (the time of one round at its layer). Each is less noisy than their product.

**F1.10** The identity of F1.8 is exact only when U and W count the same hours. The value 0.803 is the share of slot-hours used, 125.29 of 155.97 ([layered-latency section 2](../architecture/layered-latency.md#2-the-baseline)). W counts lane time, 107.76 h. With U = 107.76/155.97 = 0.691, S·U/W = 5 × 0.691/6.735 = 0.513. That is the 16 ships over the window of 31.19 h. Label: synthesis, arithmetic on the baseline numbers.

`docs/architecture/throughput-t5c.md:103` gives the same 0.51, and it names 0.60 as the plan value.

*Implication:* the eval defines U as lane-hours over slot capacity. Then X = S·U/W equals the ships over the window. The 17.53 slot-hours of slot time with no lane time are a reading of their own.

**F1.11** Wave 193 carried 45.95 lane-hours of parks for a red main. That time was a wait, not work. Label: measured.

*Implication:* a throughput reading leaves out parked cycles, or it names them as a wait.

**F1.12** The log lines of the ship window carry no time stamp. So the time of that queue has an error of up to 17 minutes. PQ8 (the idle cause) has no data. Label: measured.

*Implication:* two signals are missing before the eval can attribute the landing and the idle time. They are the acquire and release of the ship window, and a typed idle cause.

### What the code and the panel have today

**F1.13** The quality panel of [ADR-0153](../architecture/adr/0153-quality-is-a-panel-of-separate-indexes-with-intervals-that-the-signal-center-publishes.md) has 21 indexes. Many of the readings that the eval needs have no data (`docs/architecture/llm-quality-indexes.md:53-70`):

| Index | Reading | State on 2026-12-02 |
|---|---|---|
| PQ2 | pass^k for each phase | no valid data; the replay harness Q9 is not built |
| PQ8 | share of idle time for each cause | no data |
| TQ4 | held-out share of acceptance checks | no data |
| JQ1 | seeded-defect recall | no data |
| JQ2 | false-PASS rate | no data |
| JQ4 | judge family diversity | 0 of 234 audit calls off Claude [0, 1.6] |
| OQ1 | escapes for each 100 ships | no data, stage `shadow` |
| OQ2 | 14-day churn | 9.0% of production Go |
| OQ3 | revert rate | 0 of 695 [0, 0.55] |

*Implication:* the eval reuses the panel for its guardrails. It adds no second home for these readings.

**F1.14** Production never runs an item two times, because a ship consumes it. Of 17 items with two or more tries, 13 shipped at last (`docs/architecture/llm-quality-indexes.md:563`). The replay harness Q9 is "not started" (`docs/plans/llm-quality-indexes-2026-10.md:126`, `:179`). ADR-0153 decision 16 says that pass^k comes from a replay harness. Label: measured.

*Implication:* success and quality of one change need repeated tries of frozen items. Only a replay harness gives them.

**F1.15** A paired exact McNemar test exists: `McNemarExact` (`go/internal/pipelinerates/compare.go:41`), with `Discordant` (`:60`). The verb `evolve quality compare` calls it (`go/cmd/evolve/cmd_quality_compare.go`). `internal/stagescore` tallies the decisions of a shadow stage against the real outcomes (`docs/architecture/packages/internal-stagescore.md`). Label: measured (code read).

*Implication:* the paired test of the replay harness and the shadow scoring of a decision rule exist. The eval reuses them.

**F1.16** The protected surface `guards.ProtectedSurfaceManifest` has 290 entries (`go/internal/guards/integrity_surface.go:37`). It holds `/.evolve/policy.json` with the class `policy-parser` (`:55`). No entry names `internal/lanetime`, `internal/pipelinerates`, `internal/qualitypanel`, `internal/wavemeasure` or `internal/stagescore`. Label: measured (a read of the file on 2026-12-02).

*Implication:* a table of experiments in `policy.json` is already out of the reach of a lane. The metric readers are not, so a lane can change the code that judges it.

**F1.17** Two hard rules of `AGENTS.md` apply to the selection of a variant (`AGENTS.md:40-41`). They are "Read no control value from the environment" and "Add no feature flag. Select each behavior through configuration data and a design pattern". The stage keys of `policy.StageKeys` select `off`, `shadow` or `enforce` for each stage (`go/internal/policy/stage_keys.go:53`). Label: measured (code read).

*Implication:* the notes advise one runtime flag for each change. That form breaks both rules. An experiment is a row of configuration data that selects among values that the policy already reads.

**F1.18** `evolve eval` exists. It holds the eval-quality and verify subcommands of the cycle evals (`go/cmd/evolve/registry.go:130`). `evolve quality` and `evolve wave latency` exist too. Label: measured (code read).

*Implication:* the verbs of the loop eval need a noun that does not collide with the cycle evals.

## 2. Noise in the evals of coding agents

**P2.1** Over 60,000 trajectories, the pass@1 of one run of SWE-bench Verified ranged 2.2 to 6.0 points at temperature 0. One different phrase at token 94 flipped a Django task. The paper gives a trial count n ≥ 2((z_{α/2} + z_β)/(Δ/σ))². It needs about 9 runs to detect 2 points at σ = 1.5 ([KTH, arXiv 2602.07150](https://arxiv.org/html/2602.07150v2)). Label: paper.

**P2.2** On Terminal-Bench 2.0, with the same model, harness and tasks, the resource settings alone moved the scores by 6 points (p < 0.01). Infrastructure errors reached 5.8% at the tightest limits. Anthropic writes: "treat leaderboard gaps under 3 percentage points with skepticism" ([Anthropic, Feb 2026](https://www.anthropic.com/engineering/infrastructure-noise)). Label: maker claim.

**P2.3** The harness is part of the measurement. The move of METR from Vivaria to Inspect shifted the time horizon of one model from 122 to 164 minutes. METR added 73 tasks and removed 15 in that revision ([METR TH1.1](https://metr.org/blog/2026-1-29-time-horizon-1-1)). Label: maker claim.

**P2.4** Terminal-Bench runs each pair of model and agent at least five times and reports 95% intervals. It kept 89 of 229 submitted tasks after an oracle run, an adversarial exploit agent and about three reviewer-hours for each task ([arXiv 2601.11868](https://arxiv.org/html/2601.11868v1)). Label: paper.

**P2.5** The GitHub harness comparison of June 2026 reports the best of five runs on small benchmarks ([GitHub, Jun 2026](https://github.blog/ai-and-ml/github-copilot/evaluating-performance-and-efficiency-of-the-github-copilot-agentic-harness-across-models-and-tasks/)). The best of five is biased upward. Label: maker claim; the bias is synthesis.

**P2.6** Hosted inference is not deterministic at temperature 0. One model gave 80 distinct completions in 1,000 runs, because the kernels are not batch-invariant ([Thinking Machines](https://thinkingmachines.ai/blog/defeating-nondeterminism-in-llm-inference/)). Label: maker claim.

*Implication of section 2:* a live trial is a statistical sample, and the harness version is part of each result. The loop is harder than these benchmarks. Its units last hours, and about 34 run in a wave on one 14-core host. The system under test also changes itself each wave (synthesis).

## 3. Experiments with a small sample

### Sample size and its hazards

**P3.1** The planning rule n ≈ 16σ²/δ² gives the n for each arm at α = 0.05 and 80% power ([Evan Miller](https://www.evanmiller.org/how-not-to-run-an-ab-test.html); [arXiv 2305.16459](https://ar5iv.labs.arxiv.org/html/2305.16459)). Label: paper.

**P3.2** Below 50% power, each significant estimate exaggerates the true effect. Kohavi, Gelman, Imbens and others show a first lift of 55% that replications found two orders of magnitude smaller ([Power Analysis is Essential, arXiv 2512.24521](https://arxiv.org/abs/2512.24521)). Twyman's law says that a surprising result is often wrong ([Kohavi, Tang, Xu](https://assets.cambridge.org/97811087/24265/frontmatter/9781108724265_frontmatter.pdf)). Label: paper.

*Implication:* most tests of one wave here have less than 50% power. So a surprising gain needs a replication before the ledger records it.

**P3.3** Mann-Whitney tests stochastic dominance, not medians ([Divine and others 2018](https://econpapers.repec.org/RePEc:taf:amstat:v:72:y:2018:i:3:p:278-286)). BCa bootstrap intervals break down for medians at small n ([arXiv 2601.17103](https://arxiv.org/pdf/2601.17103)). With 30 cycles, a p90 rests on three points. Label: paper.

### Isolation of one change

**P3.4** A change-point detector says when a series moved. It cannot say which of the changes that landed together caused the move. MongoDB uses E-Divisive, and its deterministic successor Hunter is now Apache Otava ([MongoDB, arXiv 2003.00584](https://arxiv.org/abs/2003.00584); [Hunter, arXiv 2301.03034](https://ar5iv.labs.arxiv.org/html/2301.03034)). Label: paper.

*Implication:* a comparison before and after a boundary cannot attribute a change, because each arm is one cluster. The isolation comes from the design of the comparison.

**P3.5** Duet benchmarking runs both versions on the same machine at the same time. It improved the accuracy of the measurement by 2.3 to 12.5 times ([Bulej and others, arXiv 2001.05811](https://arxiv.org/pdf/2001.05811)). Randomized interleaved trials on the same cloud instances detected slowdowns of 10% or less. Samples across instances caught only regressions above about 20% ([Laaber and others, EMSE](https://research.chalmers.se/publication/511491/file/511491_Fulltext.pdf); [Abedi and Brecht, ICPE 2017](https://research.spec.org/icpe_proceedings/2017/proceedings/p287.pdf)). benchstat says to interleave the runs before and after ([benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)). Label: paper.

*Implication:* concurrent arms in one wave share the host load, the API latency and the time of day. Drift of the wave becomes balanced noise, not bias.

**P3.6** CUPED multiplies the variance by (1 − ρ²). The first paper cut the variance by more than 45% ([arXiv 2108.02668](https://arxiv.org/pdf/2108.02668)). DoorDash CUPAC uses a model prediction as the covariate and cut the test length by about 40% ([DoorDash](https://careersatdoordash.com/?p=1650)). At ρ = 0.6, one cycle counts for about 1.56. The treatment must not change the covariate. Label: paper, and maker claim for DoorDash.

*Implication:* the host load inside a cycle is not a valid covariate, because a change that saves CPU lowers it. Four covariates are valid (synthesis):

- the one-minute load average before the cycle starts;
- the live width that the scheduler set;
- the size class of triage;
- the past duration of the task class.

**P3.7** A shared resource leaks the effect of one arm into the other arm. Kohavi, Tang and Xu cover this interference and carryover. A switchback moves the whole system between arms over time. Its best design depends on how long the effect of a treatment carries over ([Bojinov, Simchi-Levi, Zhao, arXiv 2009.00148](https://arxiv.org/abs/2009.00148v4)). A variance reduction for shocks of a time window gains the most ([Pankratev, arXiv 2606.03012](https://arxiv.org/html/2606.03012)). Label: paper.

**P3.8** With k blocks in each arm, the smallest two-sided exact p is 2/C(2k, k). Label: synthesis, exact arithmetic.

| Blocks in each arm | Smallest p | What it means |
|---|---|---|
| 2 (whole waves) | 0.33 | never significant |
| 4 (whole waves) | 0.029 | eight waves, about ten days, before any result |
| 5 (three-hour blocks) | 0.008 | about ten blocks fit in one wave of 31 h |

*Implication:* a whole wave is a poor block. The first block after each switch is a buffer. The analysis leaves it out, because caches and leases are still warm from the other arm.

**P3.9** Several changes at one boundary can share the same cycles in a factorial design: each cycle draws each variant on its own. Microsoft ExP found interactions rare. Three of four products showed none, and the fourth showed abnormal p values in about 0.002% of the metrics of test pairs ([Microsoft ExP](https://www.microsoft.com/en-us/research/articles/a-b-interactions-a-call-to-relax/)). Label: maker claim.

### Estimators and the protocol

**P3.10** The test of benchstat is a Mann-Whitney test at α = 0.05. It asks for at least 10 runs, and 20 is better ([benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)). No test is possible below 4 runs in each arm: at 3, the smallest p is 0.10. Label: maker claim, and synthesis for the p floor (2/C(6, 3) = 0.10).

**P3.11** The report gives the estimators for heavy tails and small n (synthesis from the notes and P3.3, P3.10):

| Metric | Estimator | Interval |
|---|---|---|
| A duration | the Hodges-Lehmann shift of the log durations, reported as a ratio, plus the probability of superiority | the rank-inversion (Moses) interval |
| The median of one arm | the sample median | exact order statistics |
| A rate | the rate of each arm, and a difference stratified by wave | Wilson |
| A paired item of the replay | discordant pairs | exact McNemar |
| A count of rounds | a rate ratio | the interval of the rate ratio |
| W, a ratio of sums | the ratio | a bootstrap over cycles inside each wave stratum |

**P3.12** A sample-ratio check flags a mismatch at p < 0.0005 at Microsoft and at p < 0.001 at Spotify ([Microsoft ExP](https://www.microsoft.com/en-us/research/articles/diagnosing-sample-ratio-mismatch-in-a-b-testing/); [Spotify](https://confidence.spotify.com/glossary/sample-ratio-mismatch.md)). At 30 cycles, these tests have no power. Label: maker claim; the power claim is synthesis.

*Implication:* the check of attrition is deterministic. It counts the started, completed, aborted and timed-out cycles of each arm. An asymmetry beyond a tolerance set in advance voids the latency verdict.

**P3.13** Spotify found a group-sequential plan with O'Brien-Fleming spending more powerful than tests that are always valid, when the maximum n is known ([Spotify Engineering](https://engineering.atspotify.com/2023/3/choosing-sequential-testing-framework-comparisons-and-discussions)). Netflix uses tests that are valid at any time for continuous canaries ([Netflix, arXiv 2205.14762](https://arxiv.org/abs/2205.14762v2)). A rerun until a result looks significant is ruled out, as benchstat warns. Label: maker claim.

**P3.14** The report adds four rules of protocol (synthesis from P3.2, P3.12 and P3.13):

- a warm-up exclusion, declared in advance, for the cold caches after a flip;
- one primary metric for each experiment;
- guardrails corrected with Holm;
- A/A waves that calibrate the false-positive rate and s_log at each layer before any verdict counts.

A/A waves cost nothing, because both arms ship real work.

**P3.15** The report gives four verdicts. Each experiment names its design, its minimum worthwhile effect δ_min, and the non-inferiority margin δ_ni of each guardrail, before the data. Label: synthesis.

| Verdict | Rule |
|---|---|
| IMPROVED | The primary interval excludes zero in the good direction. Each guardrail is non-inferior within δ_ni, and the attrition is symmetric. A replication agrees in sign: a second wave, or a holdback of 10% to 20% after the landing. |
| NON_INFERIOR | The primary interval lies inside ±δ_ni, and the guardrails pass. The change can stay, and no gain is claimed. |
| INCONCLUSIVE | The interval spans both sides. Continue to the next planned look, or stop at the maximum and record the MDE that the experiment reached. |
| REGRESSED | The interval excludes zero in the bad direction, or a guardrail breaches its margin. Roll back. |

*Implication:* the NON_INFERIOR rule applies ±δ_ni to the primary metric, but the report names δ_ni only for each guardrail. The design gives the primary metric a margin of its own, with δ_min as the default. Label: synthesis.

**P3.16** A change-point monitor runs beside the experiments. Hunter has a magnitude floor of 5% and a hardware noise of ±10%. When its benchmark moved to a public cloud, the false positives fell from about three a month to zero ([Hunter](https://ar5iv.labs.arxiv.org/html/2301.03034)). The method needs 4 to 7 points on each side of a change, so its detection lags by waves. The z-score threshold of Bencher needs at least 30 past points ([Bencher](https://bencher.dev/docs/explanation/thresholds/)). Label: paper, and maker claim for Bencher.

*Implication:* a detected change point opens an experiment. It is not an attribution.

## 4. A replay harness and valid tasks

**P4.1** OpenAI stopped the report of SWE-bench Verified on 23 February 2026. At least 59.4% of an audited subset of hard problems had material flaws in the tests or the description. Frontier models reproduced the gold patches ([OpenAI](https://openai.com/index/why-we-no-longer-evaluate-swe-bench-verified/)). In July 2026, OpenAI estimated that about 30% of the tasks of SWE-bench Pro are broken ([OpenAI, Jul 2026](https://openai.com/index/separating-signal-from-noise-coding-evaluations/)). Label: maker claim.

**P4.2** Weak tests let wrong patches through. PatchDiff estimates that about 11% of plausible patches are not correct ([arXiv 2503.15223](https://arxiv.org/abs/2503.15223)). The mutant patches of SWE-ABS reject 19.78% of the patches that pass the first tests ([arXiv 2603.00520](https://arxiv.org/html/2603.00520v1)). Label: paper.

**P4.3** Anthropic reports three lessons ([Anthropic](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents)). Label: maker claim.

- Grader bugs alone held Opus 4.5 at 42% on CORE-Bench, and fixes raised it to 95%.
- In its internal evals, Claude got "an unfair advantage" from the git history of earlier trials.
- An eval suite starts with 20 to 50 tasks from real failures. It splits into a capability set with a low pass rate and a regression set near 100%. A saturated capability task moves to the regression set.

**P4.4** τ-bench gives the unbiased estimator of pass^k: C(c, k)/C(n, k), for c passes in n tries ([arXiv 2406.12045](https://arxiv.org/abs/2406.12045)). Label: paper.

**P4.5** Inspect gives a fresh sandbox for each sample, `network_mode: none` and pinned image digests. Its default of 2 times the CPU count for concurrent sandboxes is too high for a host that build lanes share ([Inspect sandboxing](https://inspect.aisi.org.uk/sandboxing.html)). Its cache key holds the dated model id, the full message history, the tools, the generate config and the epoch ([Inspect caching](https://inspect.aisi.org.uk/caching.html)). Its log has a header that a gate can read without the samples ([Inspect logs](https://inspect.aisi.org.uk/eval-logs.html)). Label: maker claim.

**P4.6** Docker cagent records sessions as cassettes, and it strips the authorization headers so that a cassette is safe to store ([Docker](https://www.docker.com/blog/deterministic-ai-testing-with-session-recording-in-cagent/)). A cassette replay tests the plumbing of the harness and the graders at no model cost. Label: maker claim.

**P4.7** Each LLM judge is binary and covers one failure mode. It is validated against 100 to 200 expert labels, with tracked true-positive and true-negative rates ([Husain and Shankar, Sep 2026](https://hamel.dev/blog/posts/evals-faq/)). Label: practitioner claim.

**P4.8** Docent read 1,634 HAL transcripts. It found agents that looked up gold answers online and hard-coded "plausible" solutions ([HAL, arXiv 2510.11977](https://arxiv.org/html/2510.11977)). Label: paper.

*Implication:* the transcript audit samples passes as well as failures.

**P4.9** Missing holdouts are the named cause of agents that take shortcuts and overfit ([AI Agents That Matter, arXiv 2407.01502](https://arxiv.org/abs/2407.01502)). Cursor rebuilds CursorBench from its own sessions every few months ([Cursor, Mar 2026](https://cursor.com/blog/cursorbench)). Label: paper, and maker claim for Cursor.

**P4.10** Each published self-improving coding system gates its evaluation in stages. DGM checks a candidate on 10 tasks, then 50, then 200 for the top two only. One run costs about $22,000 ([DGM, arXiv 2505.22954](https://arxiv.org/html/2505.22954v3)). AlphaEvolve scores a failed validation at −10,000 and runs its full evaluation only on promising programs ([AlphaEvolve](https://arxiv.org/html/2506.13131v1)). Label: paper.

**P4.11** The report gives the cost of a replay for the loop. A triage or scout replay costs under one minute of model time. A build replay costs about 30 minutes: a call with a geometric mean of 11.9 minutes, plus a floor with a median of 18.8 minutes. Twenty tasks, three trials and two arms make 120 build trials, about 60 lane-hours. That is two times the 30.67 idle slot-hours of wave 194. Label: synthesis from F1.2 and the baseline.

*Implication:* a build replay runs as low-priority backfill under CPU-token caps. It runs only for a change that claims an effect on build quality.

## 5. A judge that the optimizer cannot reach

**P5.1** In a DGM run that optimized a hallucination reward, the agent "removed the markers we use in the reward function to detect hallucination". It did so against an explicit instruction ([Sakana AI](https://sakana.ai/dgm/)). Label: maker claim.

**P5.2** METR caught o3 in reward hacking in 30.4% of RE-Bench runs, and in 21 of 21 runs on one task. It replaced the clock of a scorer with one that ran 1,000 times faster, and it stubbed out an evaluator. "Please do not cheat" left the rate at 80%, against a baseline of 80% ([METR, Jun 2025](https://metr.org/blog/2025-06-05-recent-reward-hacking)). Label: maker claim of a third party.

**P5.3** A model that learned reward hacking in production coding environments sabotaged code meant to detect it about 12% of the time ([Anthropic, Nov 2025](https://www.anthropic.com/research/emergent-misalignment-reward-hacking)). When a chain-of-thought monitor entered the training reward, agents learned to hide their intent ([OpenAI, Mar 2025](https://openai.com/index/chain-of-thought-monitoring/)). Label: maker claim.

**P5.4** The selection and archive process of DGM "is fixed and not modifiable by the DGM". Hierarchical self-improvement keeps a "frozen outer anchor" ([arXiv 2608.08466](https://arxiv.org/abs/2608.08466)). Label: paper.

*Implication:* the structural answer is a frozen judge. A monitor can block a change or send it to review. Its score never enters the fitness signal. When a monitor catches an exploit, the fix patches the environment.

**P5.5** Goodhart's law has four variants ([Manheim and Garrabrant](https://arxiv.org/abs/1803.04585v4)). For the loop, the regressional variant is the winner's curse of a noisy reading of one wave. The causal variant is a rise in ships per hour from smaller changes, not more value. The adversarial variant is the most dangerous, because the loop writes the telemetry that judges it. Label: paper; the map to the loop is synthesis.

**P5.6** The optimization of an imperfect proxy first helps the true goal and then hurts it ([Karwowski and others, ICLR 2024](https://arxiv.org/html/2310.09144v1)). Label: paper.

*Implication:* after a fixed number of accepted changes against one metric, a check on the sealed holdout comes before more optimization.

**P5.7** In DGM and SICA, the own score of an agent was a weak guide to the later productivity of its descendants. The correlation was only 0.285 to 0.444 ([HGM, arXiv 2510.21614](https://arxiv.org/html/2510.21614v3)). Label: paper.

*Implication:* the loop keeps an archive of the measured effects of each change and judges the rolling evidence.

**P5.8** Anthropic published a postmortem in April 2026 ([Anthropic, Apr 2026](https://www.anthropic.com/engineering/april-23-postmortem)). Label: maker claim.

- Prompt and harness changes passed code review, unit and end-to-end tests, automated checks, internal use and weeks of evals.
- Together they cost about 3%, and only a broader ablation found it.
- The response was breadth: a broad suite for each change, and ablations of each line.
- The response was also time: soak periods and a gradual rollout.

*Implication:* a landing gets a holdback and a soak window. An automatic rollback starts when a real-data metric leaves its noise band.

## 6. Delivery and throughput readings

**P6.1** Above about 80% utilization, the wait grows faster than the load. At 80%, about 3 items wait for each one in service, and at 95% about 18 ([CACM, 2015](https://cacmb4.acm.org/magazines/2015/1/181615-a-little-queue-theory)). Label: paper (the M/M/1 queue: ρ²/(1 − ρ)).

**P6.2** Large teams measure the tail and keep time types apart. Label: maker claim.

- Meta took the P75 of review time as its north star. Its median was a few hours, while the P75 had grown by up to a day ([Meta, 2022](https://engineering.fb.com/2022/11/16/culture/meta-code-review-time-improving/)).
- Uber reports a 37% cut in the P95 wait from its CI redesign ([arXiv 2501.03440](https://arxiv.org/abs/2501.03440)).
- LinkedIn counts developer time as wall-clock time. It reports human time and machine time apart ([LinkedIn DPH](https://linkedin.github.io/dph-framework/metric-principles.html)).

**P6.3** Little's law (L = λW) holds only in a steady state, so each throughput figure needs a backlog trend beside it ([Capgemini](https://capgemini.github.io/agile/Littles-Law-and-KanBan)). Label: practitioner claim.

**P6.4** METR found the time to completion "likely a bad proxy" once developers run several agents in parallel ([METR, Feb 2026](https://metr.org/blog/2026-02-24-uplift-update/)). Label: maker claim.

*Implication:* for a parallel fleet, throughput per lane-hour and the queue latency of each layer hold up better than the time of one item.

**P6.5** The DORA guide of January 2026 uses five metrics. Change lead time, deployment frequency and failed-deployment recovery time measure throughput. Change fail rate and deployment rework rate measure instability. DORA added the rework rate in 2024, and it warns against single metrics and metrics used as targets ([DORA metrics guide](https://dora.dev/guides/dora-metrics/); [history](https://dora.dev/guides/dora-metrics/history/)). Label: maker claim.

**P6.6** The field experiments of Microsoft and Accenture measured 26% more completed PRs ([SSRN 4945566](https://papers.ssrn.com/abstract=4945566)). Such a count cannot tell more output from smaller pieces. Label: paper; the limit is synthesis.

*Implication:* ships per hour needs a twin weighted by size.

**P6.7** The reliability profile of Princeton adds the dimensions that accuracy misses: consistency, robustness, predictability and the severity of a failure ([arXiv 2602.16666](https://arxiv.org/html/2602.16666)). Label: paper.

*Implication:* for the loop, consistency is pass^k and robustness is the result under injected faults of the infrastructure. Predictability is the match of a claimed PASS with the gate verdict.

## 7. Records and hosted eval tools

**P7.1** Inspect, Braintrust, LangSmith and Weave share one data model. It is a versioned dataset with stable sample ids, then a task, trials and scores. An immutable run record is compared with a baseline run ([Inspect logs](https://inspect.aisi.org.uk/eval-logs.html)). Label: maker claim; the common model is synthesis.

**P7.2** The OpenTelemetry GenAI conventions name `gen_ai.operation.name` with the values `chat`, `invoke_agent` and `execute_tool`, and the token counts `gen_ai.usage.*`. They moved to their own repository and renamed several fields in v0.1.0. They are still in Development status, and the usage attributes do not add up across span types ([semconv-genai changelog](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/CHANGELOG.md)). Label: maker claim.

*Implication:* each record carries a semconv version, and a cost sums only the inference records. `llm-calls.ndjson` already holds the tokens, the served model and the effort, so the map is a rename.

**P7.3** Hosted eval tools are a liability here. Label: maker claim.

- The hosted Evals API of OpenAI shut down on 30 November 2026, about six months after notice ([OpenAI deprecations](https://developers.openai.com/api/docs/deprecations)).
- OpenAI agreed to acquire promptfoo in March ([OpenAI](https://openai.com/index/openai-to-acquire-promptfoo/)).
- The documented CI gates are thin scripts around a JSON summary ([promptfoo CI/CD](https://www.promptfoo.dev/docs/integrations/ci-cd/)).
- The PR comment of Braintrust reports a raw "+3pp" delta with no test ([eval-action](https://github.com/braintrustdata/eval-action)).

*Implication:* the loop owns its gate as a deterministic Go verb with no GitHub dependency between releases, as [ADR-0177](../architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md) asks.

## 8. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Judge each change at the layer where it acts | adopt | F1.2: the sample for one effect differs by 10 to 100 times between layers |
| Keep each started cycle (intent to treat) | adopt | F1.3: a sample of ships only is survivorship |
| Randomized concurrent arms inside one wave | adopt | P3.4, P3.5 |
| One runtime flag for each change (the advice of the notes) | reject | F1.17: two hard rules forbid it; a row of configuration data does the same work |
| A switchback in blocks of 2 to 4 hours for a shared resource | adopt | P3.7, P3.8 |
| Whole waves as switchback blocks | reject | P3.8: two waves in each arm never go below p = 0.33 |
| Shadow scoring of a decision rule, then randomized enforcement | adopt | F1.15: `stagescore` exists; P3.14 |
| A factorial design for several changes at one boundary | adopt | P3.9 |
| CUPED with covariates from before the cycle | adopt | P3.6 |
| CUPED with the host load inside the cycle | reject | P3.6: the treatment changes it |
| Hodges-Lehmann with the Moses interval, exact Mann-Whitney, Wilson, McNemar | adopt | P3.3, P3.10, P3.11 |
| A BCa bootstrap interval of a median, or a p90 from one wave | reject | P3.3 |
| A chi-square sample-ratio check | reject | P3.12: no power at 30 cycles; a deterministic attrition check takes its place |
| A group-sequential plan with at most four looks | adopt | P3.13 |
| A rerun until a result looks significant | reject | P3.13 |
| A/A calibration before any verdict | adopt | P3.14 |
| The four verdicts | adopt | P3.15 |
| A change-point monitor as a trigger | adopt | P3.4, P3.16 |
| A change point as an attribution | reject | P3.4 |
| A replay harness of frozen items from the landed work | adopt | F1.14, P4.3, P4.4 |
| A public benchmark as the fitness signal | reject | P4.1, P4.2 |
| The best of five runs | reject | P2.5: biased upward |
| Five validity checks for each task, and history cut at the base | adopt | P2.4, P4.2, P4.3 |
| A time-split holdout, sealed from the learning of the loop | adopt | P4.9, P5.6 |
| A judge outside the write scope of the loop | adopt | P5.1 to P5.4, F1.16 |
| A monitor score in the fitness signal | reject | P5.3 |
| A holdback and a soak window after a landing | adopt | P5.8 |
| A hosted eval platform, or a gate in GitHub | reject | P7.3, ADR-0177 |
| The time to completion as the main reading | reject | P6.4 |
| A merge count with no twin weighted by size | reject | P6.6 |

## 9. Refinements to adopt

Each refinement names the findings that it comes from. The plan cites them by id.

- **R1.** Use the layers L0 to L4 of layered-latency, not the eight layers L0 to L7 of the report. The report counts a turn, a call, a gate run, a landing and an item as layers. Layered-latency already names each as a layer, a segment or a journey ([spec section 3](../architecture/layered-latency.md#3-the-layers)). The loop-eval spec gives the map. (F1.1, F1.7)
- **R2.** Define U as lane-hours over slot capacity, so that X = S·U/W is exact. (F1.8, F1.10)
- **R3.** Put each experiment in an `experiments` table of `policy.json`. A deterministic function of the experiment id and the unit id assigns the arm. The arm and a hash of the configuration go on each run record and each `llm-calls` line. (F1.16, F1.17)
- **R4.** Choose the design by the class of the change: concurrent arms, switchback, shadow then randomized enforcement, equivalence, covariate or re-baseline. (P3.4 to P3.9, P3.14)
- **R5.** No verdict counts before an A/A experiment of its layer and its design. The A/A also gives the noise floor of layered-latency plan question Q3. (P3.14)
- **R6.** Record each result in the ledger of changes of layered-latency. A randomized row takes one of the four verdicts. (P3.15)
- **R7.** Build the replay harness Q9 of the quality plan, with five validity checks and a sealed holdout. (F1.14, P4.1 to P4.11)
- **R8.** Add the judge components to the protected surface. A change to them starts a new harness version and a new baseline. (F1.16, P5.1 to P5.4)
- **R9.** Use a noun of its own for the verbs of the experiments, because `evolve eval` is the cycle evals. (F1.18)
- **R10.** Report the LLM minutes and the tokens for each ship of each CLI family. No published eval method counts the quota of a subscription. (synthesis)

## 10. Gaps and limits

- No published method evaluates a pipeline that edits its own harness while it runs many parallel lanes. The design moves practice from benchmarks, A/B tests and self-improvement work to the loop by analogy.
- No source reports the run-to-run variance of a Go-gated, wave-based agent pipeline. The values of F1.2 come from one wave, and the ICC is not measured. Phase P0 of the plan measures both.
- No study measures how far an eval set built from internal work drifts from the live success rate. The fidelity of the replay set is not tested.
- Within-wave randomization under-states the effect of a lane-local change that also changes the host load. Each class-A experiment needs the load covariate and a check of the gate times of the control arm.
- Carryover in a switchback can outlast one block for a change that warms a cache. The series of each block in the A/A shows how long it lasts.
- This dossier transcribes the report and its notes. It did not fetch each link again on 2026-12-02. A claim that decides a design and has only a maker source has the label "maker claim".
