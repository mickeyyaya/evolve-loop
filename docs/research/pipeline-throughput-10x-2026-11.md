# Pipeline throughput 10x: where the lane-hours of wave 194 went and what published practice says (research, 2026-11)

- **Status:** research, 2026-11-30. It does not decide. The plan decides.
- **Plan:** [pipeline-throughput-10x-2026-11.md](../plans/pipeline-throughput-10x-2026-11.md).
- **Earlier work:** [the concurrency architecture research](concurrency-architecture-2026-06-18.md). It ranked train landing fourth and called rebase-and-retest "the cheap step". Wave 194 contradicts that claim (F2.3).
- **Code that this research reads:** `go/internal/shipwindow`, `go/internal/verifylock`, `go/internal/integration`, `go/internal/phases/ship`, `go/internal/core` and `go/Makefile`.
- **Sources:** the synthesized report, the wave 194 time budget and the four web research notes are copied verbatim to [sources/2026-11-30-tenfold-pipeline-throughput/](sources/2026-11-30-tenfold-pipeline-throughput/).

Date: 2026-11-30. Method: we read one synthesized report, the measured wave 194 time budget and four web research notes, all of 2026-11-30. We then checked each cited code path on `origin/main`. Each local claim names its file and line, or its command. Each outside claim has its link and its evidence label. "Synthesis" marks our own inference.

The request of the operator for this work: reach "10x throughput" of the pipeline, with research first and a plan second. The plan fixes the target as 6.0 ships per hour, against 0.60 in wave 194.

| Evidence label | Meaning |
|---|---|
| *Measured* | a number from a stated evaluation or from our own logs |
| *Vendor claim* | a statement of a vendor about its own product, with no independent check |
| *Company report* | a number that a company published about its own internal use |
| *Relay* | a number read in a secondary source whose original we did not open |
| *Synthesis* | our own inference |

**Terms used throughout.**

- **Lane:** one cycle that runs in its own worktree. The pool has slots, and each slot runs one lane.
- **Lane-hour:** the time from the first span start to the last span end of one cycle, summed over cycles.
- **W:** lane-hours per shipped change. **S:** the number of slots. **U:** utilization of the slots. **X:** ships per wall-clock hour. The identity is X = S·U / W.
- **The form of U:** this research takes U as the share of slot-hours used (80.3% in wave 194). The one home of the identity and of U is [loop-eval section 3.3](../architecture/loop-eval.md#33-the-throughput-identity). There U counts lane-hours, and wave 194 gives X = 0.513.
- **Floor:** the host test run after each build call. **Audit tier:** the host test run after each audit call. **Scan:** the repo-contract test scan at ship.
- **Ship window:** the serialized lease that one lane holds while it rebases, re-checks and pushes.
- **p_int:** the probability that a change that is green on its own base fails on the composed tree.
- **Composed re-check:** the compile, test, acs and apicover gate set that runs on a rebased tree.
- **Batch-and-promote:** one verify of a batch of changes, then one move of main to the verified prefix.

## Table of contents

1. [Local evidence](#1-local-evidence)
2. [Merge path and landing](#2-merge-path-and-landing)
3. [Test economy](#3-test-economy)
4. [First-round convergence](#4-first-round-convergence)
5. [Capacity and width](#5-capacity-and-width)
6. [Adopt or reject](#6-adopt-or-reject)
7. [Requirements](#7-requirements)
8. [Gaps](#8-gaps)

## 1. Local evidence

**Baseline.** The scope is wave 194 as `evolve wave latency --wave 194 --json` scopes it: cycles 2687 to 2721, 34 run folders, cycle 2701 absent. The six cycles that resumed from wave 193 (2668, 2674, 2675, 2676, 2677, 2683) are not in the 107.76 lane-hours. Their wave 194 work (+16.63 h) is counted apart. Source: `.evolve/evidence/throughput/internal_time_budget.md` Q1 and Q6; the span rules are in `go/internal/lanetime/phases.go:78-119`, `go/internal/lanetime/read.go:77-103` and `go/internal/lanetime/cycle.go`.

**F1.1** In scope, 34 cycles used 107.76 lane-hours and 16 shipped (12 FAIL, 6 SKIPPED_UNKNOWN). W is 107.76 / 16 = 6.7 lane-hours per ship. The wave ran 31.2 wall-clock hours, from 2026-11-28T15:06:48Z to 2026-11-29T22:18:25Z. The pool averaged 4.02 live lanes of 5 (80.3% utilization), so X = 4.02 / 6.7 = 0.60 ships per hour.

Source: `evolve wave latency --wave 194 --json`; `.evolve/signals.ndjson` (LOOP_ORCH samples).

*Implication:* a 10x goal is 6.0 ships per hour, or W of 0.67 lane-hours at today's width.

**F1.2** The wave record says "21 of 40 cycles shipped". It counts five resumed cycles that shipped in wave 194. Their first pass ran in wave 193. The observed rate of 0.67 ships per hour (21 in 31.2 h) is therefore not the baseline.

Source: `.evolve/waves/wave-194.json`; `.evolve/signals.ndjson` line 16302.

*Implication:* use 16 ships and 0.60 per hour as the baseline. With resumed cycles, W is 124.4 / 21 = 5.9; this is a different scope.

**F1.3** Rounds after the first took 78.55 lane-hours, or 72.9% of lane time. Only 19.76 h (18.3%) was the first pass of a change that shipped. Repeat rounds inside shipped cycles took 56.40 h (52.3%). Cycles that never shipped took 30.92 h (28.7%); three audit-fail-defer cycles took 17.62 h of that.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q3.

*Implication:* assume that every change converges in round one and that no admitted work is dropped. Then 16 ships cost 19.8 lane-hours. That is a 5.5x gain, and it is the ceiling of efficiency alone.

**F1.4** The lane-hours split into these mutually exclusive buckets.

Source: the latency tool and jq rebuilds of the spans, `.evolve/evidence/throughput/internal_time_budget.md` Q6.

| Bucket | Lane-h | Share | First / later |
|---|---|---|---|
| Build floor host time (77 runs, 5.98 h lock wait inside) | 26.62 | 24.7% | 6.58 / 20.04 |
| Build LLM calls (at least 7.25 h of in-pane lock timeouts inside) | 26.39 | 24.5% | 8.02 / 18.37 |
| Audit tier host time (60 runs, 2.59 h lock wait inside) | 16.15 | 15.0% | 4.73 / 11.43 |
| Ship-window queue wait | 11.90 | 11.0% | 0 / 11.90 |
| Ship repo-contract scans (33) | 8.25 | 7.7% | 4.26 / 4.00 |
| Ship rebase and composed re-check (13) | 8.03 | 7.5% | 0 / 8.03 |
| Audit LLM calls | 3.97 | 3.7% | 1.24 / 2.73 |
| TDD, scout, triage, router gaps, optional phases, push | 6.44 | 6.0% | mostly first |
| **Total** | **107.76** | **100%** | |

*Implication:* host work dominates. A faster model cannot give 10x (F1.8).

**F1.5** Wave 193 holds 45.95 of its 108.23 lane-hours as main-red parks, after `LOOP_HALT main_ci_red_halt` at 2026-11-28T12:22:13Z. Six cycles waited between 2.75 h and 10.40 h.

Source: `evolve wave latency --wave 193 --json`; `.evolve/signals.ndjson` lines 15079 and 15122-15280.

*Implication:* a per-wave throughput target must exclude parks, or wave 193 looks 1.7x worse than its work.

**F1.6** The briefed figures differ from the measured ones in several places. The plan uses the measured value in each row.

| Figure as briefed | Measured in wave 194 | Source |
|---|---|---|
| 13 of 34 cycles failed | 16 of 34 shipped (47%); 18 did not ship and took 28.7% of lane time | `internal_time_budget.md` Q3 |
| 75 GIT_FLEET_REBASE_NEEDED signals | 28 distinct ship failures from main moves (21 rebase-needed, 7 audit-binding-moved); 75 counts every line that repeats the code | `internal_time_budget.md` Q1, grep over `runs/cycle-N/signals.ndjson` |
| Repeated rounds about 52% | 52.3% is repeats inside shipped cycles only; 72.9% of all lane time is rounds after the first | F1.3 |
| Host lock wait 8 h | 8.57 h on the orchestrator side plus at least 7.25 h inside build panes: at least 15.8 h | `internal_time_budget.md` Q5 |
| 6.0 lane-hours per merged change | 6.7 in scope; 5.9 only if resumed ships count | F1.2 |
| Floors run 3 times per cycle | each landed change is verified at least 4 times (floor, audit tier, composed re-check, scan) | `internal_time_budget.md` Q2 |
| Family pass times (Claude 8.45 h, agy 5.03 h) | not wave-scoped: the `families` block prints the same numbers for waves 193 and 194; treat as unverified | `internal_time_budget.md` Q4 gaps |

**F1.7** The host is an Apple M4 Pro with 14 cores (10 performance, 4 efficiency) and 64 GB. The 15-minute load average reached 37.73 at 19:30:15 UTC on 2026-11-29, during wave 194.

Source: `sysctl` on 2026-11-30; incident record `2026-11-29-console-load-starved-the-host-during-wave-194`, `src-07`.

*Implication:* the host was already saturated at 5 slots.

**F1.8** LLM calls took 35.5 h (33% of lane time). At least 7.25 h of the build "model" time is an agent that waits at the host lock inside its pane. Real inference is at most about 26%. The ship window, which is the cross-lane bottleneck, has zero model time. Host time is at least 2.5 times the inference time.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q4, `abnormal-events.jsonl` events `verify-single-flight-unavailable`.

*Implication:* model speed is a small lever here.

**F2.1** The ship phase took 29.12 lane-hours (27%) in 52 spans. The 16 final attempts that landed took 3.15 h, about 11.8 minutes per ship. The 36 failed attempts in 18 cycles took 25.98 h. 28 of the 36 failures came from a main move (21 `SHIP_GIT_FLEET_REBASE_NEEDED`, 7 `SHIP_AUDIT_BINDING_HEAD_MOVED`) and took 22.38 h, or 20.8% of all lane time. 7 were repo-contract RED and 1 was capacity.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q1; `go/internal/core/ship_recovery.go:38-45`.

*Implication:* 78% of ship failures are integration artifacts, not defects.

**F2.2** Recovery from a main move is serialized. The lane waits for the ship-window lease, unwinds, rebases, re-runs the composed gate set, then runs the scan and pushes. The lease breaks only at its hard cap, `DefaultMaxHold = 60 * time.Minute` (`go/internal/shipwindow/heartbeat.go:13`). Across all ship time, the queue took 11.90 h, rebase plus re-check took 8.03 h (37 minutes per re-check) and scans took 8.25 h.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q1; `go/internal/core/identity_carry_forward.go:41-64`; `go/internal/core/composition_carryforward.go:34-38`.

*Implication:* the window lands at most about 5.1 ships per hour with zero failures (60 / 11.8). Synthesis.

**F2.3** Three traces show the spiral. Cycle 2708 waited 59.6 minutes, until the lease of cycle 2707 hit its cap. Cycle 2714 spent 108 of its 115 ship minutes in the queue.

Cycle 2707 lost the lease three times. Its 261-package scans took 24 to 28 minutes, after a 50-minute re-check. It spent 410 of its 427 ship minutes in failed attempts. A byte-identical rebase in cycle 2702 still cost a 19.3-minute re-check and a second scan of 12.7 minutes.

Source: `.evolve/logs/20261128T145433Z/loop.log` lines 5701-5797, 6793-6794, 7234, 7266-7267, 7388, 7605-7611; `.evolve/runs/cycle-2707/signals.ndjson`; `.evolve/runs/cycle-2702/signals.ndjson` seq 145-164.

*Implication:* a byte-identical rebase must not trigger a full re-check. The earlier "cheap step" claim does not hold.

**F2.4** The window has no signal for its own acquisition. The queue wait is read from log lines without a timestamp. The error is up to 17 minutes per event (median 28 s, p90 9.4 min, n = 38). The wave 193 ship split was not captured.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q1 gaps.

*Implication:* the merge path needs an acquisition signal before any enforce step.

**F2.5** The integration stage runs in shadow. Its batch cap runs from 1 to 4: `MinCap = 1`, `MaxCap = 4`, `DefaultCap = 4` (`go/internal/integration/cap.go:3-8`). `HalveCap` and `GrowCap` are in the same file. The stage has `train.go`, `batchtest.go` and `lanebatcher.go` in `go/internal/integration/`.

Source: `git ls-tree origin/main go/internal/integration/`.

*Implication:* batch-and-promote has a base to build on. It needs BatchStop, a bisection budget and flake tolerance (P2.8 to P2.10).

**F3.1** The orchestrator ran 183 Go test runs plus 15 serialized retakes in the 34 cycles. They took 59.1 h, or 55% of lane time.

| Run type | Runs | Hours | Median |
|---|---|---|---|
| Build floors | 77 | 26.62 | 18.8 min |
| Audit tiers | 60 | 16.15 | 16.3 min |
| Ship repo-contract scans | 33 | 8.25 | not recorded |
| Composed re-checks | 13 | 8.02 | not recorded |

Source: `evolve wave latency --wave 194`; `.evolve/ledger.jsonl` records of kind `composition-verdict`; `.evolve/evidence/throughput/internal_time_budget.md` Q2.

*Implication:* about 43 h of the 59.1 h is rounds after the first of the same change.

**F3.2** The result cache skipped nothing. Of 4,052 ship-scan package results, 3,961 (97.8%) were uncacheable, 31 hit and 0 were skipped. In the build floor, 98.4% of results were uncacheable: 88 green packages and 5,444 uncacheable results in 115 verdict-store records. A package is cacheable only if it has no build tags, is not hand-listed in the repo-contract selections and is "pure".

Source: `go/internal/phases/ship/scanshadow.go:220-239`; `.evolve/logs/20261128T145433Z/loop.log` lines "verdict store: recorded … under gate build-floor".

*Implication:* the shadow cache is not the Go cache. A different fix is needed (P3.1 to P3.3).

**F3.3** The repo-contract scanner pack in the build floor missed its 2-minute deadline 86 times in the wave 194 log. 77 of them map to cycles 2687 to 2721. The 86 packs ran 155.3 minutes in total. Each returned no test result, so ship ran the pack again before each push.

Source: `go/internal/core/repo_contract_floor.go:113`; `.evolve/logs/20261128T145433Z/loop.log`.

*Implication:* the first RED of the pack shows at ship, not at build. Cycles 2710 and 2721 sank this way.

**F3.4** The audit tier ACS predicates are small. Cycle 2702 ran 318 predicates in 45.1 s in total, with a maximum of 6.0 s. Most of the 16-minute audit host time is the CI-parity tier and the lock wait.

Source: `.evolve/runs/cycle-2702/acs-verdict.json`.

*Implication:* the audit tier is the first target for same-tree reuse of the floor result.

**F3.5** The scoped-recheck shadow listed 26 packages for cycle 2702, against 83 in its ship scan. It records package lists and no durations.

Source: `.evolve/scoped-recheck-shadow.ndjson`; the eval `.evolve/evals/gate-ship-s8-scoped-recheck-shadow.md`.

*Implication:* selection has a shadow to measure. It lacks the timing needed to size the gain.

**F3.6** Per-package overlap among floor, audit tier and scan is not captured. The duration of a floor retake is not captured. Go `test -json` elapsed times exist only for the five failed ships that kept `ship-repocontract-scan.log` (2675, 2700, 2710, 2716, 2721), and nobody parsed them. The duration of `cmd/evolve` is 961.282 s on the macOS job of batch PR #1948 (CI log, sha256 `b4dc8e26…`, line 289609). No host-side per-package timing exists.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q2 gaps; `.evolve/evidence/throughput/report.md`.

*Implication:* the measurement of R6 and R7 comes before any enforce step.

**F3.7** The Makefile forces `-count=1` in its test targets (`go/Makefile:114`, `:119`, `:122`). `TEST_RUSAGE=1` runs each test binary through `bin/testrusage` (`go/Makefile:131-134`; the command is `go/cmd/testrusage/main.go`). The module root is `go/` (`go/go.mod:1`), so a test that reads docs through `../..` reads files outside the module root.

*Implication:* the CPU-seconds instrument exists. Nobody has run it on a wave.

**F5.1** The orchestrator waited at the host verification lock 168 times for 8.57 h. In build-floor, 96 waits were acquired (2.98 h) and 12 hit the 15-minute bound and ran unserialized (3.00 h). In acs-suite, 59 were acquired (2.34 h) and 1 ran unserialized (0.25 h). The bound is `MaxWait = 15 * time.Minute` (`go/internal/verifylock/verifylock.go:26`). Inside build panes, 29 distinct 15-minute timeouts stalled the agent, in 10 cycles (5 in first build calls, 24 in repeat calls). The loop log has 928 "single-flight: waiting" lines.

Source: `.evolve/runs/cycle-N/signals.ndjson` code `HOST_VERIFY_LOCK_WAIT`; `.evolve/runs/cycle-N/abnormal-events.jsonl`; `.evolve/logs/20261128T145433Z/loop.log`.

*Implication:* the lock gives latency and then, after the bound, the overload that it exists to prevent. The wait is at least 15.8 h.

**F5.2** The pool left 30.67 slot-hours idle (19.7%): capacity 155.97, used 125.29. Five lanes were live for 19.64 h, four for 2.01 h, three for 2.00 h, two for 3.33 h and one for 3.60 h. The pool drained from 4 of 5 at 2026-11-28T22:03 to 0 of 5 at 2026-11-29T00:54:39 around a boundary (`LOOP_ESCALATION_BOUNDARY` at 00:54:42). It then ran its last five hours at one or two lanes (cycles 2707 and 2709). Admission logged 18 `LANE_STALLED` and 10 `POOL_IDLE` events with no durations.

Source: `evolve wave latency --wave 194` (slots); `.evolve/signals.ndjson` line 15606 and the `LOOP_ORCH_*` lines.

*Implication:* utilization can rise before a slot is added. The idle slot-hours are not split by cause.

**F5.3** Model calls: 447 calls in 35.9 h. The family `claude-tmux` had 414 calls (29.21 h), `agy-tmux` 30 (6.67 h) and `agy-claude-tmux` 3 (0.02 h). There were 0 `ORCHESTRATOR_QUOTA_PAUSED` signals in cycles 2664 to 2728 and 9 `BRIDGE_EXIT_QUOTA_WALL` relaunches. One usage query during wave 194 showed the Claude weekly window at 61%.

Source: `.evolve/runs/cycle-N/llm-calls.ndjson`; `.evolve/runs/cycle-2709/signals.ndjson`; `.evolve/runs/cycle-2702/signals.ndjson` seq 73.

*Implication:* burn per ship for each family is not measured, so the quota ceiling is unknown.

**F4.1** In the 16 shipped cycles, rounds after the first took 56.40 h. Failed ship attempts took 19.55 h (22 spans). Extra build spans took 18.91 h (14). Extra audit spans took 10.65 h (20). Build retries inside a span took 7.15 h.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q3.

*Implication:* convergence cuts both host time and model time.

**F4.2** 70% of build model time (18.37 of 26.39 h) was in calls after the first. 18 build calls ran longer than 30 minutes, 12.38 h in total. Of 60 audits, 26 passed (7.97 h), 17 failed (9.24 h) and 17 warned (2.98 h). Repair was granted 14 times and declined 3 times.

Source: `.evolve/runs/cycle-N/llm-calls.ndjson`; `phase.outcome` codes in `.evolve/runs/cycle-N/signals.ndjson`.

*Implication:* the tail of repeat calls sets the critical path of the wave.

**F4.3** The shadow spend limit (`CYCLE_SPEND_LIMIT`) stopped cycles 11 times in shadow, at up to 188.9 LLM minutes against a cap of 90. It stopped 2707 (1,149 lane-minutes) and 2709 (1,063 lane-minutes) in shadow, and both shipped. Cycle 2717 was deferred with a malformed intent after 538 lane-minutes.

Source: `.evolve/runs/cycle-N/signals.ndjson`; the limits are in `go/internal/cyclespend/limits.go`.

*Implication:* enforce the spend limit only on shadow evidence.

**F4.4** The finding class of each audit FAIL was not tallied. Only the cycle-level defer category was read. The first-round pass rate by size of change is not captured.

Source: `.evolve/evidence/throughput/internal_time_budget.md` Q3 gaps.

*Implication:* the convergence gates (R9) need a measurement step first.

**F6.1** A standing latency alarm already exists: "host gate share 46.5% (lock wait 4.5%), above the ceiling of 25.0%" for waves 173 to 192.

Source: `.evolve/signals.ndjson` line 15112.

*Implication:* the host-economy problem is old. The alarm did not cause a fix.

## 2. Merge path and landing

**P2.1** The replay used real iOS changes at 500 changes per hour. A single serial queue ran 80 times slower than an oracle at P50. It ran 132 times slower at P99. Zuul-style optimistic speculation hit a throughput ceiling that more workers did not raise. Probability-ranked speculation with a conflict analyzer came within about 1.2 times of the oracle. *Measured*, 2019.

Source: [Ananthanarayanan et al., EuroSys 2019](https://lethain.com/static/blog/2019/eurosys19uber.pdf).

*Implication:* a serial landing path does not scale with width.

**P2.2** Uber cut builds per change in its Go monorepo from 3.39 to 1.85, and its Go P95 wait from 33.69 to 18.64 minutes. *Company report*, 2025.

Source: [arXiv 2501.03440](https://arxiv.org/html/2501.03440v1).

*Implication:* the order of 1.8x fewer verifies per change is a published result for a queue rewrite.

**P2.3** GitHub's own merge queue cut the average wait to ship by 33%. *Company report*, 2024.

Source: [GitHub Blog](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day).

**P2.4** On 276 million test outcomes of Chrome, batches of 4 used up to 72% fewer machines at the same feedback time. *Measured*, 2023.

Source: [Fallahzadeh et al., arXiv 2308.13129](https://arxiv.org/abs/2308.13129).

**P2.5** Batching with bisection pays only while fewer than 40% of builds fail. This matches the group-testing break-even of p ≈ 0.382. *Measured*, 2022.

Source: [Beheshtian et al., ICSE 2022](https://conf.researchr.org/details/icse-2022/icse-2022-journal-first-papers/61/Software-Batch-Testing-to-Save-Build-Test-Resources-and-to-Reduce-Feedback-Time).

*Implication:* the merge mode depends on p_int, which nobody has measured for agent lanes.

**P2.6** Of 107,026 replayed agent PRs, 27.67% conflict textually with their base. The rate is about 10% at 2 lines of churn and about 30% at 25 lines. *Measured (preprint)*, 2026.

Source: [AgenticFlict, arXiv 2604.03551](https://arxiv.org/html/2604.03551v2).

**P2.7** Co-active pairs from the same agent conflict at 19.8%, and cross-agent pairs at 41.7%. *Measured (preprint)*, 2026.

Source: [Xu et al., arXiv 2607.04697](https://arxiv.org/abs/2607.04697). In contrast, AI-assisted PRs broke main in only 1.9% of merge-queue runs. *Vendor claim*, 2026.

Source: [Mergify, State of Merge Queues 2026](https://mergify.com/reports/state-of-merge-queues-2026).

*Implication:* a range of 0.1 to 0.3 for p_int of five lanes is an inference from these numbers. Synthesis.

**P2.8** Trunk sets a separate bisection budget at twice the main testing concurrency. *Vendor claim*, current docs.

Source: [Trunk docs](https://docs.trunk.io/merge-queue/optimizations/batching).

**P2.9** Shopify's tolerance of three consecutive failures cut false ejection from 25% to 0.39% at an assumed 25% flake rate. *Company report*, 2019.

Source: [Shopify Engineering](https://shopify.engineering/successfully-merging-work-1000-developers).

**P2.10** The merge notes hold a computed model, not a published source. It runs 200,000 Monte Carlo trials of 5 ready lanes with independent failure probability p_int. Synthesis, 2026-11-30.

Source: `.evolve/evidence/throughput/merge_throughput.md`.

| p_int | Rebase and retest: verifies / critical path | Speculative train | Batch and bisect |
|---|---|---|---|
| 0.0 | 15.0 / 5.0T | 5.0 / 1.0T | 1.0 / 1.0T |
| 0.1 | 13.1 / 4.5T | 6.0 / 1.4T | 3.5 / 2.4T |
| 0.2 | 11.4 / 4.0T | 7.0 / 1.8T | 5.4 / 3.4T |
| 0.3 | 9.9 / 3.5T | 8.0 / 2.2T | 6.9 / 4.0T |
| 0.4 | 8.6 / 3.0T | 9.0 / 2.6T | 7.9 / 4.4T |

*Implication:* rebase-and-retest grows as N(N+1)/2 verifies per wave of N lanes. The wave 194 count (13 re-checks plus 13 repeat scans, 26 extra verifies for 16 ships, 1.6 per ship) fits that shape. The source note gives about 1.9 extra verifies per landed change for 5 lanes under full contention, with no p_int (merge_throughput.md, line 76).

**P2.11** Cursor found that an integrator role "created more bottlenecks than it solved". Lock-based coordination slowed 20 agents to the throughput of 2 to 3. *Company report*.

Source: [Cursor blog](https://cursor.com/blog/scaling-agents). Google's flake-aware culprit finder is 99.54% accurate per test and 77.37% per change. It needed an ML gate to keep bad auto-reverts at 0.5%. *Measured*, 2024.

Source: [SafeRevert, ICST 2024](https://hackthology.com/saferevert-when-can-breaking-changes-be-automatically-reverted.html). In 40% of Google culprit-finding items, no culprit existed. *Measured*, 2023.

Source: [FACF, ICST 2023](https://hackthology.com/flake-aware-culprit-finding.html).

*Implication:* the queue must be deterministic code, not an LLM integrator. Post-merge-only verification has too high an error rate when each change carries hours of LLM work.

## 3. Test economy

**P3.1** The Go test cache hashes the test binary and a replayed log of what the test read through package `os`. It hashes files by size, mode and mtime, not by content. It drops paths outside the module root. *Measured (code read)*.

Source: [cmd/go test.go](https://go.googlesource.com/go/+/refs/heads/master/src/cmd/go/internal/test/test.go).

*Implication:* a test that reads docs through `../..` can return a stale `ok (cached)`. The content hash of an environment variable makes those inputs part of the key (R5).

**P3.2** Reads by subprocesses are invisible to the key. The Go team closed the request to track them as "not planned". *Measured (issue)*.

Source: [golang/go#53053](https://github.com/golang/go/issues/53053). 206 test files of this repository use `exec.Command`.

Source: the report `.evolve/evidence/throughput/report.md`; the count is not re-run here.

*Implication:* a `-count=1` full run at each boundary backs up the cases that the key cannot see.

**P3.3** `GODEBUG=gocachetest=1` prints why each package missed. Nobody has run it on this repository. The Go build cache is not safe to share across machines, and Go trims it after 5 days with no size limit. *Measured (code read)*.

Source: [Go cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go).

**P3.4** `GOCACHEPROG` (Go 1.24) restores a remote cache without a build-system migration. Tailscale's build was 22% faster with it, and test and lint builds got a slight speed-up. *Vendor claim*, 2025.

Source: [Depot](https://depot.dev/blog/go-remote-cache).

**P3.5** Caching alone gave 1.2 to 2x in every primary Go source found. Uber's push time fell 65% (*Company report*, 2022, [Uber](https://www.uber.com/blog/how-we-halved-go-monorepo-ci-build-time)). Plaid's CI time fell 50% (*Vendor claim*, case study, [EngFlow](https://www.engflow.com/caseStudies/plaid)). Only selection reached 7 to 10x.

*Implication:* the cache fix is necessary and is not enough alone.

**P3.6** DigitalOcean's package-graph tool `gta` cut average build time from 20 minutes to 2 to 3 minutes. Changes inside `testdata` are not reported. *Company report*, 2021.

Source: [DigitalOcean](https://www.digitalocean.com/blog/gta-detecting-affected-dependent-go-packages).

**P3.7** Meta's predictive selection runs fewer than a third of the dependency-selected tests and catches more than 99.9% of faulty changes. *Measured*, 2018.

Source: [arXiv 1810.05286](https://arxiv.org/abs/1810.05286). Microsoft saves 15 to 30% of compute while it reports about 99% of buggy PRs. *Measured*, 2021.

Source: [MSR, FSE 2021](https://www.microsoft.com/en-us/research/publication/data-driven-test-selection-at-scale/). Launchable claims 40 to 80% as typical. *Vendor claim*.

Source: [Launchable](https://launchableinc.com/predictive-test-selection).

*Implication:* select tests only at the build and audit tiers. The composed verify runs the full required set.

**P3.8** A Bazel migration forces hermetic inputs. It needs a rewrite of the build for 211 packages here. Plaid took the move with a co-managed remote cache. *Vendor claim*.

Source: [EngFlow case studies](https://www.engflow.com/caseStudies). The package count of 211 is from the report; the count is not re-run here.

*Implication:* a migration is not a first step (plan approach C).

**P3.9** Each `go test` defaults `-p` and `-parallel` to GOMAXPROCS, which is 14 here. Two or three uncoordinated floors oversubscribe the machine several times over. *Measured*, undated.

Source: [Three Dots Labs](https://threedots.tech/post/go-test-parallelism/). `cmd/go` cannot share a jobserver budget. *Measured (issue)*.

Source: [golang/go#36868](https://golang.org/issue/36868). Make limits admission by load with `-l`.

Source: [GNU make manual](https://www.gnu.org/software/make/manual/html_node/Parallel.html). Netflix's adaptive concurrency limits use an AIMD limit. *Company report*, 2018.

Source: [Netflix](https://netflixtechblog.medium.com/performance-under-load-3e6fa9a60581).

*Implication:* a fair counting semaphore of CPU tokens replaces the lock (R3). It never bypasses itself on timeout.

## 4. First-round convergence

**P4.1** Giving requirements and the interface along with the problem statement raised the GPT-5 resolve rate on SWE-Bench Pro from 8.4% to 25.9%. Performance falls sharply past three files. *Measured (preprint)*, 2025.

Source: [Deng et al., arXiv 2509.16941](https://arxiv.org/abs/2509.16941).

**P4.2** Single-file fixes succeed 55 to 58% of the time, against 11 to 25% for multi-file fixes. *Measured (preprint)*, 2025.

Source: [Liu et al., arXiv 2509.13941](https://arxiv.org/pdf/2509.13941). Resolve rates approach zero for fix patches over 1,000 tokens. *Measured*, 2025.

Source: [Multi-SWE-bench](https://proceedings.neurips.cc/paper_files/paper/2025/file/5afa9cb1e917b898ad418216dc726fbd-Paper-Datasets_and_Benchmarks_Track.pdf). Failed attempts use more rounds than successful ones. *Measured (preprint)*, 2026.

Source: [SWE-Bench ProMax, arXiv 2608.09802](https://arxiv.org/html/2608.09802).

*Implication:* the evidence that size predicts success is correlational (R9).

**P4.3** Stripe merges more than 1,300 agent-only PRs a week from one-shot runs. The runs check against deterministic lints in under five seconds on every push. *Company report*, 2026.

Source: [Stripe](https://stripe.dev/blog/minions-stripes-one-shot-end-to-end-coding-agents); *Relay*: [InfoQ](https://www.infoq.com/news/2026/03/stripe-autonomous-coding-agents/).

*Implication:* a fast deterministic check inside the agent loop is how a production fleet gets its volume.

**P4.4** Within-task AUC of mid-run monitors is about 0.50 to 0.62. Uninterrupted continuation beat learned restart policies in 216 of 224 budget settings across 147,002 traces. *Measured (preprint)*, 2026.

Sources: [arXiv 2610.35971](https://arxiv.org/abs/2610.35971); [StopLoss, arXiv 2610.25525](https://arxiv.org/abs/2610.25525). Difficulty is predictable before the run (AUROC 0.92), but per-issue model switching gains nothing on held-out runs. *Measured (preprint)*, 2026.

Source: [arXiv 2611.08285](https://arxiv.org/abs/2611.08285).

*Implication:* route by predicted difficulty at triage. Do not use a mid-run monitor to restart.

**P4.5** A small-model-first cascade cut GPU-hours 16% but raised mean task time from 41.6 to 65.5-84.5 minutes. In the AMD timeout-cascade study of 500 SWE-bench Verified tasks, tool execution was under 5% of task time. *Measured (preprint)*, 2026.

Source: [arXiv 2611.24324](https://arxiv.org/abs/2611.24324).

*Implication:* the agent literature assumes that inference dominates. Here host time is at least 2.5 times inference (F1.8).

**P4.6** A restart that offered the interrupted diff as an optional overlay raised resolution from 66.6% to 71.8%. A cold restart reached 66.8%. *Measured (preprint)*, 2026.

Source: [arXiv 2608.03222](https://arxiv.org/abs/2608.03222).

*Implication:* a repair round carries the prior diff.

**P4.7** Sixteen summarized rollouts lifted Claude Sonnet 4.5 from 67.41% to 75.60% on SWE-bench Verified. *Measured (preprint)*, 2026.

Source: [arXiv 2604.16529](https://arxiv.org/abs/2604.16529). The CodeMonkeys run cost about $2,300 for 10 candidates per issue. *Relay*, 2025.

Source: [RockB blog](https://baeseokjae.github.io/posts/best-of-n-coding-agents-with-llm-as-verifier/).

*Implication:* best-of-N costs N times the model time and meets the quota ceiling (F5.3). It belongs late, on tasks that triage predicts as hard.

**P4.8** Prompt caching cuts cost by 41 to 80% but time-to-first-token by only 6 to 31%. *Measured (preprint)*, 2026.

Source: [arXiv 2601.06007](https://arxiv.org/html/2601.06007v2). In Claude Code, a separate process in a separate worktree starts its own cache. *Vendor claim*.

Source: [Claude Code docs](https://code.claude.com/docs/en/prompt-caching).

*Implication:* caching helps quota for repair rounds that continue one conversation. It does little for lane time.

**P4.9** METR measures time horizons that double about every 110 days (95% CI 2.08 to 4.94 months). *Measured*, Nov 2026.

Source: [METR Q4 2026 capability update](https://metr.org/blog/2026-11-20-q4-2026-capability-update/). METR cautions that a 50% horizon of X hours does not mean delegation of tasks under X hours.

Source: [METR notes](https://metr.org/notes/2026-01-22-time-horizon-limitations/).

*Implication:* re-measure any size cap against the pipeline's own pass rates. Do not set it once.

## 5. Capacity and width

**P5.1** Little's law fixes the arithmetic of width: lanes in flight L = λ·W.

Source: [Little's law](https://en.wikipedia.org/wiki/Little%27s_law). Kingman's formula gives the mean queue wait of a single server: at 70% utilization above twice the service time, and at 80% about 4 times.

Source: [Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula). Both are *measured* mathematical results, not our logs.

*Implication:* at W = 6.7, 6 ships per hour needs about 40 live lanes. At W = 2.1 it needs 12.5, and at 1.5 it needs 9. Synthesis.

**P5.2** The Universal Scalability Law is C(N) = N / (1 + α(N-1) + βN(N-1)). Contention α caps throughput at 1/α. A tenfold gain at N = 20 needs α ≤ 0.053. A value of α = 0.1 can never reach 10x.

Source: [Gunther](https://www.perfdynamics.com/Manifesto/USLscalability.html). With limited resources, blocking beats optimistic restarts.

Source: [Agrawal, Carey and Livny, summary at Morning Paper, 2016](https://blog.acolyer.org/2016/01/07/concurrency-control-performance/). Claim Plane's static scope admission doubled pair pass but serialized 93.3% of clean pairs. *Measured (preprint)*, 2026.

Source: [arXiv 2608.00947](https://arxiv.org/abs/2608.00947).

*Implication:* add one slot at a time, only while a measured USL curve still rises (R11).

**P5.3** GitHub list prices: an 8-core Linux arm64 runner costs $0.014 a minute, which is $0.105 per core-hour. Hosted macOS costs $0.93 to $1.24 per core-hour. *Vendor claim*, current.

Source: [GitHub Docs, runner pricing](https://docs.github.com/en/enterprise-cloud@latest/billing/reference/actions-runner-pricing). Prices of other runner vendors ("from $1000/month", "$150/month per runner") are unverified secondary claims.

Source: `.evolve/evidence/throughput/capacity_queueing.md`.

*Implication:* at 0.84 runner-hours per ship, the cost is about $0.70 per ship. Synthesis from the list price and the report.

**P5.4** Apple caps macOS guests at two VMs per machine and sets no fixed cap for Linux guests. *Relay* of a forum thread, 2026.

Source: [Apple Developer Forums](https://developer.apple.com/forums/thread/845455?answerId=906368022).

*Implication:* Darwin-specific packages stay on the Mac. The rest can move to Linux (R12).

**P5.5** Go 1.25 (2025-08-12) sets GOMAXPROCS from the cgroup CPU limit on Linux. *Vendor claim (release notes)*.

Source: [Go 1.25 release notes](https://tip.golang.org/doc/go1.25).

*Implication:* a Linux runner with a CPU limit needs no manual GOMAXPROCS setting.

## 6. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Fair CPU-token semaphore in place of the 15-minute lock | Adopt | F5.1, P3.9 |
| Batch-and-promote through the shadow integration stage | Adopt first | F2.1, F2.5, P2.5, P2.10 |
| Speculative train | Adopt later, after offload | P2.10: it needs about 5 verify slots at p_int of 0.3 |
| Content-hash environment variable for out-of-root inputs | Adopt | F3.2, P3.1 |
| Package-graph test selection at build and audit tiers | Adopt in shadow first | F3.5, P3.6, P3.7 |
| Spec and size gates at triage | Adopt after measurement | F4.4, P4.1, P4.2 |
| In-pane fast check and a pack that finishes inside the floor | Adopt | F3.3, P4.3 |
| Repair round that carries the prior diff | Adopt | P4.6 |
| Mid-run failure monitors and restart policies | Reject | P4.4 |
| Small-model-first cascade | Reject | P4.5 |
| Per-issue model switching | Reject | P4.4 |
| LLM integrator role at the queue | Reject | P2.11 |
| Post-merge-only verification | Reject | P2.11 |
| Best-of-N at all tasks | Defer | P4.7, F5.3 |
| Bazel migration as a first step | Reject for now | P3.5, P3.8 |
| Remote Linux runners for portable packages | Adopt after the host work | F1.7, P5.3, P5.4 |

## 7. Requirements

Each requirement follows from the findings that it cites.

| Id | Requirement | From |
|---|---|---|
| R1 | A signal for the ship-window acquisition, so that queue wait is measured, not read from untimestamped log lines. | F2.4 |
| R2 | A byte-identical rebase must not trigger a full composed re-check and a second scan. | F2.2, F2.3 |
| R3 | A fair counting semaphore of CPU tokens must replace the global verify lock. It must not bypass itself on a timeout. | F5.1, P3.9 |
| R4 | The pipeline must measure p_int, the composed-verify duration T, CPU-seconds per floor, and the cache-miss reason of each package, before it enforces a merge mode. | F2.5, F3.6, P2.5 |
| R5 | Inputs outside the module root must enter the test key through a content hash of the docs tree in an environment variable. | F3.2, F3.7, P3.1 |
| R6 | The audit tier and the scan must reuse the result of the floor on an unchanged tree. A `-count=1` full run must stay at each boundary. | F3.1, F3.4, P3.2 |
| R7 | Change-based test selection must run first in shadow, with per-package timing, and enforce only after several waves with zero disagreement against the full run. | F3.5, F3.6, P3.7 |
| R8 | The repo-contract pack must finish inside the floor, so that a RED shows in build and not at ship. | F3.3, P4.3 |
| R9 | A spec gate, a size gate and an in-pane fast check must follow a measurement. The measurement covers the finding class of each audit FAIL and the first-round pass rate by size. | F4.1, F4.4, P4.1, P4.2 |
| R10 | The spend limit must enforce only after the shadow shows that the cycles it stops do not ship. A repair round must carry the prior diff. | F4.3, P4.6 |
| R11 | Width must grow one slot at a time, while a fitted USL curve rises and the p90 floor time holds. | F5.2, P5.2 |
| R12 | Linux-portable packages must run on Linux runners before slot 6. A seat and quota plan must exist before slot 6. | F1.7, F5.3, P5.3, P5.4 |
| R13 | A throughput report must exclude main-red parks, and it must track size-weighted throughput beside ships per hour. | F1.5, P4.2 |
| R14 | The landing queue must be deterministic code, with flake tolerance, a bisection budget and BatchStop. | P2.8, P2.9, P2.11 |

## 8. Gaps

- The duration of `cmd/evolve` on the host is not measured (F3.6). One CI figure exists.
- The per-package overlap among floor, audit tier and scan is not captured (F3.6).
- The finding class of each audit FAIL is not tallied (F4.4).
- The admission queue time per item and the split of idle slot-hours by cause are not captured (F5.2).
- The burn rate of the LLM quota per ship and per family is not measured (F5.3).
- The wave 193 ship split into queue and re-check is not captured (F2.4).
- The values of p_int, T and the USL parameters α and β are open. No published source reports them for an agent fleet.
- The 206 `exec.Command` test files, the 211 packages and the load average figure come from the report and the incident record. We did not re-run them here.
