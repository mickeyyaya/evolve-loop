# Architecture quality of the evolve loop: nine attributes and a measurement index for each building block (research, 2026-11)

> The plan that uses this research: [module-performance-budgets-2026-11](../plans/module-performance-budgets-2026-11.md). The design: [module-performance-budgets](../architecture/module-performance-budgets.md). The decision record: [ADR-0173](../architecture/adr/0173-module-performance-budgets-gate-on-deterministic-counters-and-an-absent-reading-is-a-breach.md).
>
> This dossier builds on [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md), [latency-gates-2026-10](latency-gates-2026-10.md) and the [health readings of 2026-11-16](pipeline-health-readings/2026-11-16/readings.md). It does not repeat them. It does not decide. The plan decides.

Date: 2026-11-29. Method: five internal reviews read the design documents, the code and the incident records, one review for each group of attributes. A sixth review built the measurement index of the building blocks (section 8). The writer re-checked each load-bearing `path:line` at commit `305f92c4e` (`origin/main`). Paths are relative to the repository root.

The outside survey ran the research skill at tier T1 in two blocks. Block 1 had a builder, a skeptic and a measurer seat. Block 2 had a contrarian seat and a widen seat on C5, C8 and C9. The band was MEDIUM at both barriers. The run ended with STOP-INCOMPLETE at the T1 cap of two blocks. The open claims C5, C7, C9 and C11 are written as gaps (section 16).

**Evidence labels.** *Measured* is a number from the own experiments of a paper, or a count from a command in this repository. *Maker claim* is a statement of a vendor, a project or a third-party writer with no independent number. *Search summary* is a fact seen only in a search summary, not on the primary page. *Synthesis* is our own inference. *Runtime state* is a value that an internal review read in the runtime checkout on 2026-11-29: git does not hold it.

**Ids from another dossier.** An id with the prefix "merge-train", for example merge-train F4.6, is a finding of [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md).

**Stages.** *doc-only*: a document describes the mechanism, and no code for it is on `main`. *shadow*: the code runs and records its decision, and it does not act. *enforce*: the code acts. *partial*: one part of the mechanism acts.

**Terms used throughout:**

- **Building block (`BB<n>`):** one unit of work on the hot path of a wave, for example the verify lock (`BB7`). Section 8 lists 16 blocks.
- **SLI:** the measure of one block, for example the CPU seconds of a test package.
- **Budget:** the limit on an SLI. A *counter budget* limits a count of work. A *ceiling* limits a wall time.
- **Baseline:** the recorded value that a budget compares against.
- **Speed index:** the median ratio of run CPU to baseline CPU over the other packages of one CI run (`go/cmd/testlatency/cpujudge.go:91-100`).
- **Breach:** a reading above its budget, or a reading that is absent.
- **Lane, wave and cycle:** a lane runs one cycle in its own worktree, and a wave runs 5 to 8 lanes ([wave-orchestrator](../architecture/wave-orchestrator.md)).
- **Seat, claim and band:** the terms of the research loop ([research-loop](../architecture/research-loop.md)).

## Table of contents

1. [Request and answer](#1-request-and-answer)
2. [Method, rubric and depth log](#2-method-rubric-and-depth-log)
3. [Scale and concurrent execution](#3-scale-and-concurrent-execution)
4. [Latency and performance monitoring](#4-latency-and-performance-monitoring)
5. [Debuggability and logging](#5-debuggability-and-logging)
6. [Modularity and pluggability](#6-modularity-and-pluggability)
7. [Robustness](#7-robustness)
8. [The building-block measurement index](#8-the-building-block-measurement-index)
9. [Outside survey: performance measurement and gates](#9-outside-survey-performance-measurement-and-gates)
10. [Outside survey: concurrency, scale and merge queues](#10-outside-survey-concurrency-scale-and-merge-queues)
11. [Outside survey: observability](#11-outside-survey-observability)
12. [Outside survey: robustness and automated repair](#12-outside-survey-robustness-and-automated-repair)
13. [Outside survey: modules and plug-ins](#13-outside-survey-modules-and-plug-ins)
14. [Adopt or reject](#14-adopt-or-reject)
15. [Refinements to adopt](#15-refinements-to-adopt)
16. [Gaps that nobody covered](#16-gaps-that-nobody-covered)
17. [Decisions that the dossier supports](#17-decisions-that-the-dossier-supports)

## 1. Request and answer

The operator made four requests on 2026-11-29.

1. "I would like you to deep dive into all the design docs and plan and adrs and architectures. I want to learn if the architecture has resilient to scale, debug, modulize, pluggable, logging, concurrently execution, latency, and performance monitor, robustness"
2. "To find the gaps, detect potential lower level building blocks measurement indexes, to learn how to strictly secure the performance for every modules"
3. "Use research skill for external references to add diversity of thinkings"
4. "All the result is required to be written in detailed reports in docs followong the doc written policy"

**Answer.** The architecture has a design and built code for each of the nine attributes. Each attribute scores 3 of 5 on the rubric of section 2: built and used, with known gaps. The common pattern: the system measures well, but most controls that act on a measure stay at shadow. A person closes each loop. Wave 185 ran 5.7 hours at 8 lanes and shipped nothing, while a shadow control voted to halve the width (F3.1, F3.3).

For performance, 10 of 16 building blocks have a measurement, and 5 have a budget on time, CPU or cost. Only 2 blocks have a time budget that acts (F8.11). The CPU ratchet is the intended hard gate, and it judges nothing, because no package has a CPU baseline (F8.2, F8.3). The outside survey agrees with the local lesson. Wall time on a shared host is too noisy for a hard gate, so a strict budget counts work (P9.1, P9.2).

| Attribute | Score | Reason for the score | Findings |
|---|---|---|---|
| Scale | 3 | Width 5 is built and used. Width 8 failed in wave 185. The controls that make a wider wave safe are at shadow. | F3.1 to F3.8 |
| Concurrent execution | 3 | Worktree isolation and admission by cell act. A host lock, a ship lock, one ledger and one train serialize the lanes. | F3.2, F3.4, F3.9, F7.5 |
| Latency | 3 | Lane time is measured by phase. Host gates and ship hold most of it, and no latency budget acts on a production phase. | F4.1, F4.2, F4.4 |
| Performance monitoring | 3 | The measurement alone scores 4. The spend limit is at shadow with 0.74 false stops, and the CPU judge has no baseline. | F4.3, F8.2, F8.3 |
| Debuggability | 3 | A typed signal set and a hash-chained ledger exist. No wave or lane id joins the stores, and the debug verbs are not built. | F5.1, F5.3, F5.6 |
| Logging | 3 | Retention and bounded readers act. The selection keys are partial, and `log_access` is at shadow. | F5.7, F5.8 |
| Modularity | 3 | 412 packages, most with a note. `cmd/evolve` is one `package main` of 281 files, and it is a admission cell. | F6.1, F6.7 |
| Pluggability | 3 | Optional phases and routing are data. A new CLI or a new gate needs Go edits in several homes. | F6.3, F6.4, F6.5 |
| Robustness | 3 | Breakers, leases and the incident discipline act. Self-heal, the in-wave brake and the main-red refusal are at shadow or doc-only. | F7.1 to F7.8 |

## 2. Method, rubric and depth log

### The maturity rubric

| Score | Meaning |
|---|---|
| 1 | Absent, or doc-only. |
| 2 | Partial, or at shadow only. |
| 3 | Built and used, with known gaps. |
| 4 | Built, enforced and measured. |
| 5 | Proven at scale, with a feedback loop that improves it. |

### The internal reviews

Five read-only reviews covered one group each: scale and concurrency, latency and performance monitoring, debuggability and logging, modularity and pluggability, and robustness. A sixth review built the index of section 8. Each review read the runtime checkout, which is a little older than `origin/main` at `305f92c4e`. The writer re-checked each load-bearing claim at `305f92c4e` and moved each line number that the code moved. Section 16 lists each claim that the writer dropped or marked.

### The research loop

The lead (the console) set tier T1, because the subject is a plan and a reversible design ([loop rules](../../skills/research/references/loop.md)). T1 allows 3 seats, 2 blocks and 15 calls for each seat in a block. The lead computes the band by the written rules until the `evolve research` verbs exist ([ADR-0171](../architecture/adr/0171-research-is-an-llm-steered-loop-inside-a-code-envelope-gated-in-depth-blocks-by-evidence-coverage.md), D14).

| Seat | Lens | Block | Calls used | Claims |
|---|---|---|---|---|
| `ext-builder` | builder: primary sources, specs and docs | 1 | 15 of 15 | C1 to C11 |
| `ext-skeptic` | skeptic: failures, issues and postmortems | 1 | 14 of 15 | C1 to C11 |
| `ext-measurer` | measurer: papers and benchmarks | 1 | 15 of 15 | C1 to C11 |
| `ext-contrarian` | contrarian: the strongest case against the leading option of D-A to D-D | 2 | 3 web calls of 10 | D-A to D-D |
| `ext-widen` | widen: the driving claims with fewer than two independent sources | 2 | 12 | C5, C8, C9 |

The claim ledger below gives the final state of each claim. A driving claim can change the leading option of its decision. A driving claim is covered when it is supported by two independent sources, and one of them is not the vendor.

| Id | Claim | Decision | Driving | Final state | Sources | Label |
|---|---|---|---|---|---|---|
| C1 | Statistical gates catch performance regressions in CI with an acceptable false-positive rate. | D-A | yes | Supported with a correction: only with counters, quiet runners and a triage path. | P9.1, P9.2, P9.4, P9.5 | maker claim, search summary |
| C2 | SLOs with error budgets for each component are the standard, and they adapt to pipeline steps. | D-A | yes | Supported for services. The adaptation to CI steps has no source. | P9.7, P9.8, P9.9 | maker claim |
| C3 | Test-time budgets and test-impact selection bound the CI wall time. | D-A | no | Supported with a caveat: selection needs a full run as a safety net. | P9.10, P9.11 | maker claim |
| C4 | LLM latency, tokens and cost can have a budget for each step, and practice enforces it. | D-A | yes | Supported: enforcement works outside the agent, and observe-only budgets overran. | P9.12, P9.13, P9.14 | measured, maker claim |
| C5 | Adaptive concurrency limits beat a fixed width on a shared host. | D-B | yes | Open: adoption is documented, but no independent measurement compares adaptive and fixed limits. | P10.1 to P10.6 | maker claim |
| C6 | Merge queues batch and bisect. | D-B | no | Supported: remove-and-rebuild and the cost of a bisect are documented. Batch sizes are not. | P10.7, P10.8, P10.9 | maker claim, search summary |
| C7 | A shared lock fails closed, with a timeout and an owner. | D-B | no | One seat supports it from one search summary, with a correction. No second seat checked it. | P10.11 | search summary |
| C8 | The OTel GenAI conventions, with one trace for each run, are current practice. | D-C | yes | Supported with a correction: the conventions are experimental, v1.40 of February 2026, and opt-in. | P11.1, P11.2, P11.3 | maker claim, search summary |
| C9 | A hierarchy of correlation ids is necessary to debug multi-agent failures. | D-C | no | Unverifiable: vendor anecdotes only. | P11.7 | search summary |
| C10 | Automated repair works in production only with guardrails. | D-D | yes | Supported. | P12.1, P12.3, P12.4 | maker claim |
| C11 | A circuit breaker on a shared fault is a standard pattern. | D-D | no | One seat supports the general pattern from one maker page. The use for a fleet has no source. | P12.5 | maker claim |

The depth log below counts a claim as supported when a seat gave a source span for it, with or without a correction. The progress is the count of new supported claims for each call.

| Block | Tier | Coverage | Driving claims covered | Progress | Band | Choice | Cited ids | Stop reason |
|---|---|---|---|---|---|---|---|---|
| 1 | T1 | 8 of 11 (73%) | 4 of 6: C1, C2, C4, C10 | n/a: 8 new supported claims in 44 calls | MEDIUM | WIDEN | C5, C8 | not stopped |
| 2 | T1 | 9 of 11 (82%) | 5 of 6: C5 is not covered | 1 new supported claim (C8) in 15 calls, 0.37 of the rate of block 1: falling | MEDIUM | STOP-INCOMPLETE | C5, C7, C9, C11 | cap reached |

The lead chose WIDEN at barrier 1, because two independent sources did not cover the driving claims C5 and C8. At barrier 2, a STOP at T1 needs the band MEDIUM with every driving claim covered, and C5 is not covered. The block cap of T1 is two, so the only verb was STOP-INCOMPLETE. The lead did not record the stability and the verification share as numbers. The widen seat checked C5 and C8, which block-1 seats wrote.

**Limits of the method.**

- The seats read many sources only as search summaries. Each P row gives its label.
- No seat read the full text of the Mozilla, Uber or MongoDB papers.
- The robustness review ran no web search. Its outside view comes from the stall plan and from section 12.
- A runtime-state value can differ from the state of the day that a reader checks it.

## 3. Scale and concurrent execution

**Scores:** scale 3, concurrent execution 3. Width 5 is built and used every day. Width 8 failed in wave 185, and the controls that make a width above 5 safe are at shadow. The owner plans:

- [wave-orchestrator-2026-10](../plans/wave-orchestrator-2026-10.md): 11 of 12 components on `main`.
- [fleet-host-adaptive-window-2026-11](../plans/fleet-host-adaptive-window-2026-11.md): built at shadow. Its rollout steps 4 and 5 are not done.
- [wave-stall-detection-and-verification-capacity-2026-11](../plans/wave-stall-detection-and-verification-capacity-2026-11.md): proposed.
- [verify-lock-holder-budget-2026-11](../plans/verify-lock-holder-budget-2026-11.md): proposed, and its fix is built (F3.5).
- [wave-integration-2026-10](../plans/wave-integration-2026-10.md): 13 of 16 components on `main`.

### Mechanisms and their stage

| Mechanism | Evidence | Stage |
|---|---|---|
| The wave width is `fleet.count` 5, with `min_lanes` 5. | `.evolve/policy.json` (`fleet`) | enforce |
| Admission by cell: packages, files, a hub cell and an id family. | `go/internal/admission/admission.go:190-191`, `:205`, `:334-340`; `fleet.orchestrator.admission` is `enforce` | enforce |
| The relaxed admission rules (optimistic, file grain) only record. | `go/internal/admission/admission.go:55-57` (`OnShadow`, `OnOptimistic`, `OnFileGrain`), `:119-155` | shadow |
| `cmd/evolve` is one file cell: lanes that touch it run one at a time. | `fleet.orchestrator.file_cells` is `["cmd/evolve"]` in `.evolve/policy.json` | enforce |
| The host verification lock is one `flock` in the git common dir, polled every 250 ms, with a wait bound of 15 minutes. | `go/internal/verifylock/verifylock.go:18-26`, `:46-53`, `:55-84` | enforce |
| After the wait bound, the run goes on without the lock. | `verifylock.go:36-44`; `go/internal/verifylock/observer.go:27-38` emits `HOST_VERIFY_LOCK_WAIT` with the outcome `unserialized` | enforce (fails open) |
| If the hub lock cannot be resolved, the lock falls back to one lock for each worktree. | `verifylock.go:28-33` | enforce (fails open) |
| The CPU share of a lane is `max(1, hostCPUs/width)`. The holder of the lock gets the host minus the shares of the others. | `go/internal/lanebudget/lanebudget.go:49-54`, `:69-75`; callers `go/internal/core/build_floor_reviewer.go:335`, `go/internal/acssuite/acssuite.go:167` | enforce |
| The host window is AIMD on a pressure score of load, memory and swap: halve on high pressure, add 1 after a cooldown. A lock wait above 600 seconds holds it from growth. | `go/internal/hostpressure/decide.go:65-71`; defaults `go/internal/policy/fleet_adaptive.go:49-59`; stage `.evolve/policy.json:147-149` | shadow |
| One `ship.lock` serializes each ship. A lock failure is a transient ship error. | `go/internal/phases/ship/worktree_ship.go:49-50` | enforce |
| The merge train batch: cap 4, `MaxCap` 4 and a maximum age of 45 minutes, with no policy key. | `go/internal/integration/cap.go:4-7`; merge-train F4.11 | built; the train is at shadow |

### Findings

**F3.1** Wave 185 (2026-11-21) ran 8 lanes for 5.7 hours and shipped 0 of 9 cycles. Wave 184 shipped 5 of 8 cycles with 4 to 5 live lanes (`docs/incidents/2026-11-21-wave-185-verification-lock-stall.md:9`).
*Implication:* the width cliff lies between 5 and 8 lanes, and no measurement shows where.

**F3.2** The verify lock timed out 75 times at 15 minutes each, about 18.75 lane-hours. The record estimates this as 41% of the lane time, an upper bound (`2026-11-21-wave-185-verification-lock-stall.md:12`, `:109-117`). At width 8 on 14 CPUs, each lane got 1 CPU (`lanebudget.go:49-54`; the record at `:60`).
*Implication:* the lane count and the speed of each lane trade one for one on this host.

**F3.3** The host window voted "cap 8 to 4: pressure_high" at 08:28:51Z, and `applied` was false, because its stage is shadow (`2026-11-21-wave-185-verification-lock-stall.md:31`; `.evolve/policy.json:147-149`). The operator cut the width to 5 with PR #1645 (the record at `:13`).
*Implication:* a control that votes right and does not act leaves the stall to a person.

**F3.4** At the wait bound, the run goes on unserialized (`verifylock.go:41`). When the hub lock is unresolvable, the lanes are not serialized at all (`verifylock.go:31`).
*Implication:* the lock is a bound, not a back-pressure signal. Under load it swaps a timeout for a stampede.

**F3.5** The fix of the CPU share of the lock holder is built and wired. `HolderProcs` gives the holder the host minus the shares of the other lanes (`lanebudget.go:69-75`). The callers reach it through `ShareFor(true)` (`build_floor_reviewer.go:335`, `acssuite.go:167`).
*Implication:* one of the wave-185 fixes is live, but its plan still says "proposed" (drift, below).

**F3.6** The id-family rule holds in every admission mode: `sharedEdit` includes `sameFamily` (`go/internal/admission/admission.go:190-191`), and `idFamily` cuts an id at its first hyphen (`go/internal/admission/admission.go:334-340`). Wave 191 ran at width 1 of 5 with utilization 0.20, and the top idle cause was `admission_refused` (merge-train F4.1 to F4.3). From 2026-11-14 to 2026-11-26 the pool wrote 176 underfill events: `bench` 77, `family_held` 75, `run_cap` 16, `admission_refused` 4 and `supply_empty` 4 (merge-train F4.5).
*Implication:* the family rule and the quota benches are the two largest causes of empty lanes.

**F3.7** Of 301 inbox items, 30 are admissible, and the console owns 209 (merge-train F4.6).
*Implication:* supply, not width, limits the throughput. More lanes add idle slots.

**F3.8** `main` took 314 first-parent commits in 8 days, 35 a day. Cycles 2600 to 2657 wrote 46 ship recoveries in 29 of 53 cycles. 11 of the latest 100 required-CI runs on `main` failed (merge-train F4.7 to F4.9). At shadow, the train composed 33 deliveries and ejected 1 (merge-train F4.10). Its cap and age are constants (`cap.go:4-7`).
*Implication:* each lane self-lands under `ship.lock`, so the merge rate is a serial section, and the train cannot yet take that load.

**F3.9** In wave 174, the gates took 34% of the lane time, and host work took about 62% ([readings](pipeline-health-readings/2026-11-16/readings.md), lines 163-164). The composed gates loaded the host to a load of 75 at four lanes ([incident 2026-11-14](../incidents/2026-11-14-composed-gates-loaded-the-host-to-75-at-four-lanes.md)).
*Implication:* the verification capacity of the host breaks first as the load grows.

### Strengths

1. Each lane has its own worktree, and admission works by cell. The pool hooks are pure and tested (13 files `go/internal/fleet/pool_*_test.go`).
2. The wave-185 incident ended in a root cause, four scored designs and built fixes with a staged rollout (F3.5).
3. Each relaxation records its decision at shadow (`OnOptimistic`, `OnFileGrain`, host votes with `applied=false`), so it is measurable before a flip.

### Gaps

| Id | Severity | Gap | Evidence | Consequence |
|---|---|---|---|---|
| G3.1 | high | The verify lock fails open after 15 minutes and when the hub lock is unresolvable. | F3.4 | Under load, the audit tiers time out with false REDs (wave 185). |
| G3.2 | high | The controllers that act are at shadow: the host window, the train and the relaxed admission. | F3.3, F3.8 | A person is the control loop. Wave 185 ran 5.7 hours at width 8. |
| G3.3 | high | Supply limits the throughput: 30 of 301 items are admissible. | F3.7 | A wider wave adds idle slots. |
| G3.4 | medium | The id-family rule and the package cells idle lanes. | F3.6 | A hyphen in an id is a coarse proxy for a semantic conflict. |
| G3.5 | medium | The train parameters are constants, and the train runs one batch at a time. | F3.8 | The throughput bound is about 4 members in each 45 minutes, or less when CI takes 25 to 34 minutes. |
| G3.6 | low | The host window does not read the availability of seats or the CI queue. | `fleet_adaptive.go:49-59` | The window can grow while the seats are benched. |

### Drift between the documents and the code

- [verify-lock-holder-budget-2026-11](../plans/verify-lock-holder-budget-2026-11.md) line 3 says "proposed", but its fix is built and wired (F3.5).
- `docs/architecture/packages/internal-fleet.md` has the heading "pool hooks" twice. Its status of 2026-10-09 says that `PrefixQueue` has no production caller (`docs/architecture/packages/internal-fleet.md:9`). The writer did not re-check this against the code.
- The wave-orchestrator spec has 838 lines, and many "Proposed" notes carry October dates. Only the plan tables and the package notes give the stage of each mechanism.
- The internal review gave the host window "a floor of 4 and a ceiling of 12". The value 12 comes from a test fixture. The ceiling is the sized width, the smaller of `fleet.count` and `fleet.concurrency` ([fleet-host-adaptive-window-2026-11](../plans/fleet-host-adaptive-window-2026-11.md), line 9).

## 4. Latency and performance monitoring

**Scores:** latency 3, performance monitoring 3. The measurement alone scores 4: it is rich, deterministic and replay-tested. Nearly every control of speed and cost is at shadow or advisory, and no measured improvement loop has closed. The owner plans:

- [pipeline-health-indexes-2026-11](../plans/pipeline-health-indexes-2026-11.md): built.
- [latency-gates-2026-10](../plans/latency-gates-2026-10.md): 6 of 7 components. T5 is not started.
- [ci-wall-time-2026-10](../plans/ci-wall-time-2026-10.md): 18 of 20 components.
- [cost-aware-repair-2026-10](../plans/cost-aware-repair-2026-10.md): 8 of 11 items. It owns the spend limit.
- [token-telemetry-2026-10](../plans/token-telemetry-2026-10.md): 5 of 9 components.
- [slow-cycle-blocker-attribution-2026-11](../plans/slow-cycle-blocker-attribution-2026-11.md): built.

### Mechanisms and their stage

| Mechanism | Evidence | Stage |
|---|---|---|
| The wave panel PQ1 to PQ9, with no composite score. | [pipeline-health-indexes-2026-11](../plans/pipeline-health-indexes-2026-11.md), lines 3 and 154 | built (readings) |
| Latency gates: a hard gate never reads the clock. A soft gate needs a relative threshold, a floor and two breaches in a row. | [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md), rules 1 and 3; the T5 trend gate is not started ([latency-gates-2026-10](../plans/latency-gates-2026-10.md), lines 3 and 127) | built, T5 doc-only |
| The wave latency check: live share, gate share and lock-wait share. It alarms after two breached waves and files one item. | `go/internal/lanetime/check.go:15-18`, `:133-141`; `go/cmd/evolve/cmd_wave_latency_check.go:100-117`; code `LATENCY_BUDGET_EXCEEDED` at `go/internal/signalcenter/event.go:223` | built; it acts by a filed item |
| The defaults of the wave latency check: a live-share floor of 0.8 and a gate-share ceiling of 0.25. | `go/internal/policy/wave_latency.go:8-20` | built |
| The cycle spend limit: 90 LLM minutes, 2.5M fresh tokens, 40M cache-read tokens and 2 audit rounds. | `go/internal/policy/workflow_cycle_spend.go:10`; default stage shadow at `:57`; no `cycle_spend` key in `.evolve/policy.json` | shadow |
| The enforce path of the spend limit is narrow: it stops a cycle only after a FAIL verdict, when a retro transition exists. | `go/internal/core/cycle_spend_limit.go:33-45` | built, enforce partial |
| A lane stall emits one WARN for each lane and takes no action. | `go/internal/orchestrator/lease.go:179-187`; its readers are `go/cmd/evolve/cmd_wave_status.go:505` and `go/cmd/evolve/cmd_wave_checkin_stalls.go:15` | shadow (a signal) |
| A lane deadline stops the lane only at stage `enforce`. The default floor is 60 minutes. | `lease.go:164-177`; `go/internal/policy/fleet_orchestrator.go:59` | staged |
| The wave check-in maps the rules A2, A4 and A5 to stall triggers. BRAKE only advises: exit 3 is brake, exit 4 is fix local. | `go/internal/wavehealth/stalls.go:19-37`; `go/cmd/evolve/cmd_wave_checkin.go:28-29` | built, advisory |
| The phase timing records the duration, boot, cost, tokens and tries of each phase. Nothing compares them to a limit. | `go/internal/phasetiming/phasetiming.go:19-36` | a reading, no budget |
| The bash observer rules `cost_anomaly`, `error_spike`, `infinite_loop` and `rate_limit` were never ported. | `docs/architecture/packages/internal-phaseobserver.md:18` | doc-only |

### Findings

**F4.1** Wave 174 ran cycles 2401 to 2420. Its PQ7 utilization was 0.388, and its PQ8 top idle cause was `bench` at 0.861. Its PQ9 gate share was 0.343, against a baseline of 8% to 15% ([readings](pipeline-health-readings/2026-11-16/readings.md), lines 51 and 163).
*Implication:* the slots are mostly idle, and the gates set the lane time.

**F4.2** The lane time of wave 174 was 48.7 hours. Build held 0.492, ship 0.273 and audit 0.172. Ship had 13.3 host hours and no model time. Host time was about 62% and model time about 37% (readings, lines 150-157 and 164).
*Implication:* the lane is bound by the host, not by the model. Ship is the largest block that has no budget.

**F4.3** At shadow, the spend limit made 95 projected stops in waves 145 to 174 and 0 real stops. 61 of the 95 were false, because the cycle shipped. In waves 165 to 174, 25 of 34 were false, a share of 0.74 (readings, lines 98-107).
*Implication:* a flip to enforce at the current limits stops cycles that ship. The limit needs a retune before any flip.

**F4.4** In waves 171 and 172, 37 ship tries gave 12 landings. The 25 failed tries used 575 of the 653 ship lane minutes (88%). A failed try took about 31 minutes, and a landed try about 6.5 minutes ([incident 2026-11-14](../incidents/2026-11-14-ship-spent-88-percent-of-its-lane-time-on-failed-attempts.md), lines 7-8).
*Implication:* the cost of a failed try was invisible until an incident record counted it.

**F4.5** `LOOP_ORCH_LANE_STALLED` fired 9 times in wave 185, and no reader acts on it ([stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md), F7 at line 30). Its two readers are operator verbs (`cmd_wave_status.go:505`, `cmd_wave_checkin_stalls.go:15`). The wave latency budget was exceeded in 22 waves from 159 to 183 (F9 at line 32). The detection took 3.8 hours at the console (line 46).
*Implication:* the detection exists, and the reaction is the attention of a person.

**F4.6** The readings series has two snapshots: 2026-11-15 and 2026-11-16 (`docs/research/pipeline-health-readings/`). The runtime reached wave 194 on 2026-11-28 (runtime state).
*Implication:* the trend of the last 20 waves is not in the repository.

**F4.7** Calendar throughput fell from 14 to 22 ships a day (2026-11-09 to 11-11) to 4 or 5 a day (11-12 and 11-13). PQ1 stayed `ok` in that time ([pipeline-health-indexes-2026-11](../plans/pipeline-health-indexes-2026-11.md), line 51). The reader of wave 174 skipped 71 phase outcomes that had no dispatch signal (readings, line 166).
*Implication:* a quality index can stay green while the throughput falls, and a reader can skip data without a failure.

**F4.8** The wave check-in package never engages the brake (`docs/architecture/packages/internal-wavehealth.md:40`). The rows A7, A8-seats, A9 and A10 are GAP rows that name a command to run by hand (`:29`).
*Implication:* the check-in is a good detector, and a person is still the actuator.

### Strengths

1. A pure, replayable wave-health evaluation and the PQ indexes, with a rule against one composite score.
2. The lane time splits by phase into model time, host time and gate time (readings §5.3).
3. Each shadow stage has an evidence table of projected stops against false stops (readings §4).

### Gaps

| Id | Severity | Gap | Evidence | Consequence |
|---|---|---|---|---|
| G4.1 | high | Almost no speed or cost control acts. The spend limit is at shadow, the stall signal has no actor, and the in-wave brake is not built. | F4.3, F4.5, F7.3 | Operator attention bounds a stall. Wave 185 burned 5.7 hours. |
| G4.2 | high | Capacity, not speed, bounds the throughput. Utilization was 0.288 in wave 173 and 0.388 in wave 174. PQ8 breached four waves in a row with a different cause each time. | F4.1; readings, lines 144 and 215-217 | No automatic remedy exists for any idle cause. |
| G4.3 | medium | The readings series stopped at wave 174. | F4.6 | The last 20 waves have no trend data in git. |
| G4.4 | medium | Five measures have no trend. They are the ship time before the ancestry check, the lock wait, the time to merge, the T5 gate and the skipped outcomes. | F4.4, F4.7; latency-gates plan, line 127 | A regression in these blocks has no trend. |
| G4.5 | medium | Spend is in LLM minutes and tokens, not in money or weekly quota. 3 of 9 token telemetry components are not built. | [token-telemetry-2026-10](../plans/token-telemetry-2026-10.md), line 3 | A cost budget has no unit that the operator pays in. |

A separate note measures the host time of the build floor in waves 187 to 194: [build-floor-host-time-2026-11](build-floor-host-time-2026-11.md). It adds evidence to F4.2, and it adds no gap row to this table. Its main cut is M4: one test run for each changed package in a floor pass. The [M4 addendum](../plans/cover-changed-gate-2026-10.md#10-m4-re-opened-2026-11-29-with-measured-evidence) of the cover-changed plan re-opens it. The cut does not bring the gate share below 25%, and the lock wait stays an open gap.

### Drift between the documents and the code

- The phase observer note lists four bash-era rules that the Go port never implemented. Their config fields stay, and nothing reads them (`docs/architecture/packages/internal-phaseobserver.md:18`).
- The latency-gates plan says that each fix gets a gate, but T5 is not started (lines 3 and 127).
- The stall plan says that `LOOP_ORCH_LANE_STALLED` has "no reader that acts", and the code still only emits (`lease.go:179-187`).

## 5. Debuggability and logging

**Scores:** debuggability 3, logging 3. The signal vocabulary, the ledger, the bounded readers and the incident discipline are built and used every day. The correlation keys are incomplete, the wave timeline and the `debug cycle` verbs are not built, and the log access rule is at shadow. The owner plans: [debug-cli-2026-11](../plans/debug-cli-2026-11.md) (4 of 13), [logging-and-process-hygiene-2026-10](../plans/logging-and-process-hygiene-2026-10.md) (H1 and H2 done, H3 to H5 open) and [incident-knowledge-base-2026-11](../plans/incident-knowledge-base-2026-11.md) (5 of 13).

### Mechanisms and their stage

| Mechanism | Evidence | Stage |
|---|---|---|
| A typed event with cycle, run id, phase, try, module, origin, kind, code, severity, reason and fields. | `go/internal/signalcenter/event.go:245-261` | enforce |
| The event has no wave id, lane id or dispatch id. | `go/internal/signalcenter/event.go:245-261` | gap |
| A code that is not registered is stamped `SIGNALCENTER_UNREGISTERED_CODE` and kept, never dropped. | `docs/architecture/signal-codes.md:11-13`; 433 code rows (`grep -c` on 2026-11-29) | enforce |
| A hash-chained ledger. | `go/internal/adapters/ledger/ledger.go:99` | enforce |
| Bounded log readers: `evolve logs digest`, `events`, `failures`, `index` and `show`. | `go/cmd/evolve/cmd_logs.go:14-26` | built |
| The `log_access` rule of each phase lets a read go on at shadow. | `go/internal/logread/access.go:18` | shadow |
| Selection keys on log records: run, cycle, phase, dispatch, category, component and code. | `go/internal/log/selection.go:11-19`; 19 non-test files import `internal/log` | built, partly adopted |
| A retention catalog for logs, with a TTL and a size cap for each category. | `go/internal/gcpolicy/logs.go`; plan row H1 (PR #817) | enforce |
| The debug verbs `debug cycles` and `debug cycle`. | [debug-cli-2026-11](../plans/debug-cli-2026-11.md), lines 225-233; no `go/internal/debugview` package | doc-only; `cyclefacts` is built |
| `evolve ci classify` sorts a red CI run into real, pre-existing, flake or unknown. | `go/cmd/evolve/registry.go:76` | built |
| Incident records through `evolve issue`. | `go/cmd/evolve/cmd_issue.go`; [incident-knowledge-base-2026-11](../plans/incident-knowledge-base-2026-11.md), line 3 | partial |

### Findings

**F5.1** The event carries `Cycle`, `RunID`, `Phase` and `Attempt`, and no wave, lane or dispatch id (`go/internal/signalcenter/event.go:245-261`). A lane joins to a cycle only through the orchestrator locator.
*Implication:* no single key joins the stores of one wave.

**F5.2** The code vocabulary is closed and generated: a code that is not registered is stamped and kept (`signal-codes.md:11-13`).
*Implication:* a new code shows up as drift in the same file, so the vocabulary stays honest.

**F5.3** The wave 155 incident (2026-11-04 to 11-05) took about nine hours, and about six hours had no loop work. `evolve wave status` printed "0 of 11 cycles shipped" while the ledger held two ships ([incident 2026-11-05](../incidents/2026-11-05-wave-155-false-signals-and-the-logout.md), lines 7-8). The internal review found that the timeline joined five stores by hand. The stores are the ledger, the wave file, the failure digest, the loop log and the brief.
*Implication:* the root cause took a manual join, because no verb gives one timeline for a wave.

**F5.4** On 2026-11-17 the train ran a batch of 13 PRs for 3 h 16 min and landed one. The train printed nothing for each bisect step, so the console watched for a line that never came ([incident 2026-11-17](../incidents/2026-11-17-the-integration-train-bisected-for-three-hours-on-a-red-main.md), lines 7 and 10).
*Implication:* a long verb with no step lines looks like a hang.

**F5.5** On 2026-11-20, five signal roots published nothing to the event bus. The publisher printed one WARN and dropped each event, and the guard checked a hand-written list of roles ([incident 2026-11-20](../incidents/2026-11-20-five-signal-roots-publish-nothing-to-the-event-bus.md), lines 7-10).
*Implication:* "a guard that checks a hand-written list does not check the call sites" (the lesson of that record). A silent block needs a guard on the emitters in code.

**F5.6** The debug CLI has 4 of 13 components on `main`. The components C5 to C13 are not started, and no `debugview` package exists ([debug-cli-2026-11](../plans/debug-cli-2026-11.md), lines 3 and 225-233).
*Implication:* the console still reads raw files, the failure mode that [ADR-0162](../architecture/adr/0162-the-console-reads-through-a-tested-read-only-debug-family-and-writes-no-scratch-scripts.md) removes.

**F5.7** The selection keys exist (`go/internal/log/selection.go:11-19`), but the logging plan marks H3 and H4 "Not started" ([logging-and-process-hygiene-2026-10](../plans/logging-and-process-hygiene-2026-10.md), lines 140-141). The `log_access` rule is at shadow (`go/internal/logread/access.go:18`).
*Implication:* the narrative logs stay text, and a phase can read any log.

**F5.8** The ledger chains each entry to the hash of the one before it (`go/internal/adapters/ledger/ledger.go:99`). The log readers have line budgets (`cmd_logs.go:14-26`), and a retention catalog removes old logs (`gcpolicy/logs.go`).
*Implication:* the evidence of a cycle is tamper-evident and bounded, which is a base for a wave timeline.

### Strengths

1. A closed, registered and generated code vocabulary, with a CI drift check and a no-drop rule (F5.2).
2. The incident discipline: 136 files in `docs/incidents`, and the regression index maps 86 incidents (F7.6).
3. A tamper-evident ledger, and bounded readers that prevent whole-file reads (F5.8).

### Gaps

| Id | Severity | Gap | Evidence | Consequence |
|---|---|---|---|---|
| G5.1 | high | No timeline for a wave, and no wave or lane id on an event. | F5.1, F5.3 | Hours to a root cause. |
| G5.2 | high | Signals have no reader that acts, and a failed publisher is one WARN line. | F4.5, F5.5 | Detection that nobody consumes. |
| G5.3 | medium | The debug CLI is mostly not built. | F5.6 | The console reads raw files. |
| G5.4 | medium | The log rollout stalled, and long verbs print no step lines. | F5.4, F5.7 | A silent verb looks like a hang. |
| G5.5 | medium | Derived facts come from partial views and text matches. | F5.3 | False counts and false failure classes. |

### Drift between the documents and the code

- The logging plan says that H3 is "Not started" (line 140), but `go/internal/log/selection.go` exists and 19 non-test files import `internal/log`.
- `docs/architecture/debug-cli.md` line 3 says "proposed", but `cyclefacts` and the components C1 to C4 are on `main`.
- The 2026-11-20 record shows that a guard over a list can drift from the call sites (F5.5).

## 6. Modularity and pluggability

**Scores:** modularity 3, pluggability 3. The packages are small and most have a note. Phases and routing are data. `cmd/evolve` is still one large package, and a new CLI family or gate needs Go edits in several homes. The owner plans: [split-cmd-evolve-2026-11](../plans/split-cmd-evolve-2026-11.md) (2 of 6 steps on `main`) and its parent [concurrent-edit-layout-2026-11](../plans/concurrent-edit-layout-2026-11.md).

### Mechanisms and their stage

| Mechanism | Evidence | Stage |
|---|---|---|
| An optional phase is data: one `phase.json` and one persona, one merged catalog and `evolve phases create`. | `.evolve/phases/`; `docs/architecture/packages/internal-phasespec.md`; `go/internal/cli/phasecmd/phases_create.go` | enforce |
| A built-in phase needs Go: `registry.Register` in 9 packages. | `go/internal/phases/registry/registry.go:19`; for example `go/internal/phases/scout/scout.go:128` | built |
| A new LLM CLI needs a manifest and a Go driver that registers in `init()`. | `go/internal/bridge/driver.go:45`; `go/internal/bridge/driver_codextmux.go:65`; `go/internal/bridge/driver_ollamatmux.go:67` | built |
| Two family-to-driver tables, kept equal by a test. | `go/internal/bridge/driver.go:68-73` (`bareDriverMap`); `go/internal/llmroute/llmroute.go:137-143` (`interactiveDriverFor`) | built (a duplicated belief) |
| Flow code names no family. | `go/internal/guards/flow_family_names_test.go:15`, `:23` | enforce |
| One routing table in the policy. | `.evolve/policy.json` `cli_routing`; `clis` is `agy`, `agy-claude` and `claude` | enforce |
| The gate registry is a hand-written list. `Unregistered()` lists 15 packs with no typed entry. | `go/internal/gateregistry/gateregistry.go:10-32`; seed files `seed_*.go` | partial |
| `cmd/evolve` is one `package main` with a table of verbs. | 1022 files, 281 of them not tests (`ls go/cmd/evolve`, 2026-11-29); 128 `Name:` rows in `go/cmd/evolve/registry.go`; 9 packages under `go/internal/cli` | built; 2 of 6 split steps are on `main` |
| The size ratchet: 121 offenders, 27 of them in `cmd/evolve`. | `go/internal/sizeratchet/offenders.json` | enforce |
| Import direction: 32 test files call `parser.ImportsOnly`, and no guard covers the whole repository. | `grep -rl parser.ImportsOnly` over `go/` test files (2026-11-29) | partial |

### Findings

**F6.1** `cmd/evolve` has 1022 files, and 281 of them are not tests, in one `package main`. Only 2 of the 6 split steps are on `main` ([split-cmd-evolve-2026-11](../plans/split-cmd-evolve-2026-11.md), line 3). The policy makes the package one file cell, so lanes that touch it run one at a time (`.evolve/policy.json`, `fleet.orchestrator.file_cells`).
*Implication:* the modularity gap shows up as lost parallelism.

**F6.2** 27 of the 121 offenders of the size ratchet are functions in `cmd/evolve` (`offenders.json`).
*Implication:* the large functions sit in the package that serializes the lanes.

**F6.3** A new LLM family touches about five places: the Go driver, `bareDriverMap`, `interactiveDriverFor`, the guard lists of `flow_family_names_test.go`, and the policy.
*Implication:* the fourth family carries a risk of drift between the two tables.

**F6.4** `gateregistry.Entries()` is a hand-written list, and `Unregistered()` lists 15 packs that have no typed entry (`gateregistry.go:10-32`). The registry already holds seed files for floors, ratchets and stages (`go/internal/gateregistry/seed_*.go`).
*Implication:* an untyped gate can run with no stage or contract. A new budget can follow the seed pattern.

**F6.5** Optional phases are true plug-ins, and built-in phases still need a `registry.Register` call in Go in 9 packages. The legality graph of the phases is in code (`docs/architecture/packages/internal-phasespec.md`).
*Implication:* the extension point is data for new phases and code for the core phases.

**F6.6** 32 test files call `parser.ImportsOnly` for local import rules, and no guard covers the import direction of the whole repository.
*Implication:* a new upward import passes until a reviewer finds it.

**F6.7** `go list ./...` lists 412 packages, and `docs/architecture/packages/` holds 382 notes (2026-11-29).
*Implication:* the package grain is fine, and most packages have a written note.

**F6.8** The bridge spec states: "Three copies of one fact give three chances to differ, and one copy already differs" (`docs/architecture/agent-bridge-factory.md:65`).
*Implication:* the duplicated tables of F6.3 are a known defect class, not a style point.

**F6.9** The isolation spec marks the guard of invariant I-9, proven substitution, as `TestE2ECycleCLIMatrix`, "exists, skipped today" (`docs/architecture/llm-isolation.md:2113`). The live routing lists three CLIs and no `codex`.
*Implication:* "any family fills any seat" is a design property. A live wave does not exercise it.

### Strengths

1. Optional phases are plug-ins: an overlay, an advisor card and one merged catalog.
2. Routing is policy data with floors and tiers, and a guard keeps family names out of flow code.
3. A ratchet culture: size, raw git, the stage contract and API coverage, with a note for most packages.

### Gaps

| Id | Severity | Gap | Evidence | Consequence |
|---|---|---|---|---|
| G6.1 | high | `cmd/evolve` is one large `package main` and a admission cell. | F6.1, F6.2 | Lanes serialize, and 27 large functions stay coupled. |
| G6.2 | medium | A new CLI needs five touch points and two tables that a test keeps equal. | F6.3, F6.8 | Drift at the fourth family. |
| G6.3 | medium | The gate registry is hand-seeded, and 15 packs have no typed entry. | F6.4 | A gate with no stage or contract can run. |
| G6.4 | medium | No guard covers the import direction of the whole repository. | F6.6 | An upward import passes until a review. |
| G6.5 | low | Global registries fill in `init()`, a service locator that the factory spec criticizes. | `go/internal/bridge/driver.go:45`; `go/internal/phases/registry/registry.go:19` | The order of `init()` is a hidden dependency. |

### Drift between the documents and the code

- [ADR-0154](../architecture/adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md) makes each agent a replaceable worker, but the substitution guard is skipped and the live routing has no `codex` (F6.9).
- The bridge spec targets zero hand-built `-tmux` names, and the two tables stay (F6.3, F6.8).
- The internal brief counted about 200 package notes, and the tree holds 382 notes for 412 packages (F6.7).

## 7. Robustness

**Score:** 3. The breakers, the leases, the containment and the incident discipline are built and used. The layers that remove the person from a recovery are at shadow or doc-only, and the same failure classes come back. The owner plans and specs: the [stall plan](../plans/wave-stall-detection-and-verification-capacity-2026-11.md) (the in-wave brake), [shadow-stage-evidence-2026-11](../plans/shadow-stage-evidence-2026-11.md) (7 of 13), [shadow-contract-k5-stage-flip-2026-11](../plans/shadow-contract-k5-stage-flip-2026-11.md) (proposed) and [self-healing-gaps](../architecture/self-healing-gaps.md).

### Mechanisms and their stage

| Mechanism | Evidence | Stage |
|---|---|---|
| The main-red stop parks the ships of the lanes and releases them on a green CI. | `go/internal/mainstop/mainstop.go`; enforce checks at `go/internal/phases/ship/main_red_stop.go:47` and `go/cmd/evolve/cmd_integration_stop.go:76` | built (it parks) |
| The refusal of the main-red stop has the default stage shadow, and the policy has no `gates` key. | `go/internal/policy/routing_gates.go:128`, `:182-184` | shadow |
| The zero-ship breaker runs at the wave boundary. | `go/internal/core/zero_ship.go:7-22`; caller `go/cmd/evolve/cmd_loop_window.go:48` | enforce |
| The pipeline-blocker breaker counts a streak of failures with varied fingerprints. | `go/internal/core/blocker_breaker.go` | enforce |
| The in-wave brake on a shared fault. | No symbol on `main`; the stall plan is "proposed" (line 3) | doc-only |
| The self-heal detector turns signals into incident records. | `go/internal/selfheal/doc.go:1` ("never acts"); `docs/architecture/packages/internal-selfheal.md:72` (`enforce` is refused until X14) | shadow |
| The retry ladder and the audit fix. | `.evolve/policy.json:226-230`: `retry_ladder` is `shadow`, `audit_fix` is `enforce` | split |
| Isolation rule I2. | `isolation.i2.stage` is `enforce` | enforce |
| A run lease with a pid probe. | `go/internal/runlease/runlease.go:104` (`OwnerLive`) | enforce |
| The shadow-stage contract: rules S1 to S5, E1 to E4 and C1 to C3, and a flip on a verified record. | `docs/architecture/shadow-stage-contract.md:124-151`, `:374-397`; `evolve stage` has `verify`, `report` and `migrate` (2026-11-29) | partial |

### Findings

**F7.1** The refusal of the main-red stop reads the stage `shadow`. The code default is `shadow` (`routing_gates.go:128`). `MainRedStopEnforced()` is true only at the fail-closed stage (`:182-184`). The live policy has no `gates` key.
*Implication:* lanes park on a red `main`, but no ship is refused. A human batch fixes `main`.

**F7.2** Lane ships turned `main` red three times in two days: on 2026-11-19, and twice on 2026-11-20. The third record is titled "cycle 2558 turned main red a third time" (`docs/incidents/2026-11-20-cycle-2558-turned-main-red-a-third-time.md`).
*Implication:* the same class returned before its fix landed. The fix path is an inbox item and a console PR.

**F7.3** The zero-ship breaker is pure and runs only at the wave boundary (`go/internal/core/zero_ship.go:7-22`, `cmd_loop_window.go:48`). The in-wave brake has no code on `main` (F4.5).
*Implication:* the brakes see failures across waves, not a stall inside a wave.

**F7.4** The self-heal package "never acts" (`selfheal/doc.go:1`), and its stage `enforce` is refused until component X14 (`internal-selfheal.md:72`).
*Implication:* the loop detects incidents and proposes. It does not repair.

**F7.5** The system has three single points of failure. They are one ledger file with its lock, one `ship.lock` (`worktree_ship.go:49-50`), and one host verify lock (`verifylock.go:26`).
*Implication:* a stuck holder of a lock stops every lane that waits on it, until the bound or a person ends the wait.

**F7.6** The regression index maps 86 incidents and 141 failure modes: 92 covered, 11 partial and 38 with no test. Its header says "Generated: 2026-05-29", and later counts are in prose (`docs/incidents/REGRESSION-COVERAGE-INDEX.md:5`, `:20-24`, `:36-46`).
*Implication:* most known failures have a test that fails if they return, and 38 do not.

**F7.7** The recovery paths run all the time: the signals hold 377 `ORCHESTRATOR_PHASE_ABORTED`, 281 `SHIP_RECOVERY_PATH` and 232 `GIT_FLEET_REBASE_NEEDED` events (runtime state). The main-red stop of 2026-11-28 held about 10.5 hours from open to release, with 6 lanes parked (runtime state, `.evolve/main-red-stop.json`).
*Implication:* the recovery code works, and its volume shows how often the first path fails.

**F7.8** A stage flips to `enforce` only when `evolve stage verify <key>` returns `ready` and the key has an enforce function (`shadow-stage-contract.md:374-386`). Decision D4 of that spec rejects an auto-flip (`:392-394`), but the K5 plan proposes a flip on a green verified record ([shadow-contract-k5-stage-flip-2026-11](../plans/shadow-contract-k5-stage-flip-2026-11.md), lines 1-3). The verbs `stage flip` and `stage status` do not exist yet.
*Implication:* the evidence rule for a flip is built in part, and the flip itself is a person's act today.

### Strengths

1. The incident-to-regression discipline: each record adds rows, and 92 of 141 rows have a test (F7.6).
2. The stage contract: shadow decisions carry forecast fields and hash-chained evidence, and a flip needs a verified record ([ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md)).
3. Layered containment: worktrees, the tree fence, sandbox cells and the ship-window lease. Run leases have a pid probe, and a parked ship survives a restart.

### Gaps

| Id | Severity | Gap | Evidence | Consequence |
|---|---|---|---|---|
| G7.1 | high | `main` stays red for hours, and the refusal is at shadow. | F7.1, F7.7 | Lanes park or ship onto a red `main`. |
| G7.2 | high | The same class returns before its class fix lands. | F7.2, F7.4 | Each repeat costs a wave of lane time. |
| G7.3 | high | The brakes see failures, not stalls. | F7.3, F4.5 | Wave 185 burned 5.7 hours. |
| G7.4 | medium | The locks and the ledger are single points of failure. | F7.5 | A stuck lock holds every lane. |
| G7.5 | medium | 38 of 141 failure modes have no regression test. | F7.6 | A known failure can return. |

### Drift between the documents and the code

- [ADR-0155](../architecture/adr/0155-the-loop-heals-itself-inside-its-boundaries-an-agent-proposes-and-the-pipeline-disposes.md) has the title "the loop heals itself", but the healer is at shadow and "never acts" (F7.4). Its status is "Proposed" (line 5), and the package runs at shadow in production.
- The regression index says "Generated: 2026-05-29", and its totals moved in prose until 2026-11-27 (F7.6).
- The stage contract rejects an auto-flip, and the K5 plan proposes one (F7.8).

## 8. The building-block measurement index

The index lists the 16 building blocks on the hot path of a wave (18 rows with `BB2a` to `BB2c`). Each row gives the owner packages, the measurement of today, the budget, the enforcement, the stage and the gap. All owner packages exist under `go/internal/` (checked on 2026-11-29). The `testlatency` and `hostsampler` commands are under `go/cmd/`.

### What the repository already guards

**F8.1** The CI wall budget of 180 seconds for each package is a report. Its step ends with `|| echo "::warning::..."`, so it never fails (`.github/workflows/go.yml:69`, `:202`).
*Implication:* the repository already chose that wall time on a CI runner does not block a merge ([latency-gates research](latency-gates-2026-10.md), lines 71-74).

**F8.2** The CPU judge divides the CPU of a package by the speed index. It fails the package when that value is more than 1.35 times the baseline and more than 15 seconds above it (`go/cmd/testlatency/cpujudge.go:13-16`, `:63-65`). It skips a package that has no baseline, with no line in the report (`cpujudge.go:80-83`). It judges only with 3 or more reference packages (`cpujudge.go:98-100`).
*Implication:* an absent baseline is a silent pass.

**F8.3** `go/.test-latency.json` holds 0 `cpu` keys (`grep -c cpu`, 2026-11-29), so the CPU judge judges nothing. The inbox item `ratchet-cpu-baseline-seed` (P1, routed `console-manual`, created 2026-11-14) is open (`.evolve/inbox/2026-11-14T09-00-00Z-ratchet-cpu-baseline-seed.json`). Its first criterion: "Red test first: the committed go/.test-latency.json holds a cpu value for linux and darwin on every package with 2 s or more of CPU."
*Implication:* the intended hard gate of the performance of every Go package is dormant.

**F8.4** The `tighten` verb lowers a wall p90, and it seeds or lowers a CPU baseline. It never raises a baseline (`go/cmd/testlatency/ratchet.go:86-114`). No CI workflow runs it.
*Implication:* a baseline falls to its lowest run, so the ratio of 1.35 and the floor of 15 seconds are the only noise margin.

**F8.5** `gitstarts.Verify` fails when the count of git starts in Go tests passes the recorded count. It also fails when the recorded field is absent (`go/internal/gitstarts/gitstarts.go:212-237`).
*Implication:* one guard of the repository already treats an absent record as a failure. The CPU judge does not.

**F8.6** The CI jobs have a timeout of 60 minutes (`go.yml:20`, `:154`), and the darwin test step has 45 minutes (`go.yml:180`). The `go test` timeout is 20 minutes, and 30 minutes for the darwin set (`go/Makefile:124`, `:128`).
*Implication:* the "30 minute darwin limit" of the incident of 2026-11-26 is the `go test` timeout, not a drift of the workflow.

### The index

| Block | Owner packages | Measurement today | Budget | Enforcement | Stage | Gap |
|---|---|---|---|---|---|---|
| `BB1` Seat launch, REPL boot and model check | `bridge`, `modelquery`, `panewatch` | `boot_ms` in the phase timing (`phasetiming.go:22`). The spec estimates 3 to 5 seconds for each phase (`docs/architecture/pipeline-latency.md:34`). | none | none | reading | No budget, and no reading in a wave record. |
| `BB2a` LLM phase: scout | `phasetiming`, `lanetime` | 0.9 hours in wave 174 (readings, line 156) | none | `phasewatchdog` stops a stalled phase | enforce (liveness only) | No latency budget. |
| `BB2b` LLM phases: triage, tdd, build, audit and retro | `phasetiming`, `lanetime`, `cyclespend` | Build 24.0 hours (0.492) and audit 8.4 hours (0.172) in wave 174 | The cycle spend limit (F4.3) | The spend limit | shadow | 0.74 false stops. |
| `BB2c` Dispatch walk and family failover | `router`, `retryladder`, `cliroute`, `clihealth` | `attempt_count` in the phase timing (`phasetiming.go:28`) | none | The retry ladder | shadow (`.evolve/policy.json:227`) | No budget on tries. Values not checked. |
| `BB3` Worktree provision and teardown | `gc`, `wtcheckpoint`, `proctree` | Leak findings only | 0 leaks | The gc check | enforce for leaks | No timing. |
| `BB4` Git operations: fetch, rebase, compose, patch-id and fast-forward | `gitexec`, `mainsync`, `integration`, `mergegate` | None in production | none | none | none | No measurement of production time or spawns. |
| `BB5` Test floors and ratchets | `testlatency` (command), `gitstarts`, `covchanged` | Package wall and CPU in CI; git starts in tests | Wall 180 s; CPU 1.35 times plus 15 s; recorded git starts | Wall: a warning (F8.1). CPU: hard, with no baseline (F8.3). Git starts: hard (F8.5). | wall report; CPU dormant; git starts enforce | 0 CPU baselines. |
| `BB6` Commit gate and ship gates | `commitgate`, `guards`, `shiperr`, `shipwindow` | Ship span: 13.3 hours over 30 spans in wave 174 (readings, lines 153 and 165) | none | none | reading | 27% of the lane time with no budget (F4.2). |
| `BB7` Verify lock | `verifylock` | `HOST_VERIFY_LOCK_WAIT` with `wait_ms` (`go/internal/verifylock/observer.go:27-38`); the lock-wait share of the wave check | Gate share 0.25 (`wave_latency.go:16-20`). Its breach line names the lock-wait share (`go/internal/lanetime/check.go:138-141`). | Soft: one item after two breached waves | built (an item) | Fails open after 15 minutes (F3.4). |
| `BB8` Ledger append, verify and seal | `ledgerverify`, `ledgertip`, `auditledger` | none | none | none | none | No measurement. |
| `BB9` Signal emit and flush | `signalcenter` | Counts of events, not time | none | none | none | No measurement of cost. |
| `BB10` Inbox mover | `inboxmover`, `inboxbatch` | none | none | none | none | No measurement. |
| `BB11` Merge train | `integration`, `mergewindow`, `landed` | On 2026-10-20 the macOS queue median fell from 60 to 0.2 minutes. The run wall median fell from 80 to 22.4 minutes ([latency-gates research](latency-gates-2026-10.md), line 34). The [pr-merge-latency plan](../plans/pr-merge-latency-2026-10.md) owns the merge windows. | Cap 4 and age 45 minutes, as constants (`cap.go:4-7`) | The constants | shadow | No budget on the time to merge. |
| `BB12` Wave tick: admission, backfill and host pressure | `orchestrator`, `admission`, `backfill`, `hostpressure` | Utilization 0.388 in wave 174 (F4.1) | Live share 0.8 (`wave_latency.go:8-13`) | Soft: one item after two breached waves | built (an item); the window is at shadow | Utilization of 0.29 to 0.39. |
| `BB13` Advisor, judge and observer calls | `observerengine`, `phaseobserver`, `llmcalls` | Records of each call in `llmcalls` | none | none | reading | No budget. Values not checked. |
| `BB14` gc and recycle | `gc`, `gcpolicy`, `diskfloor`, `hostsentinel` | Sentinel findings and disk floors | Disk floors | The disk floor | enforce for disk | No time budget. |
| `BB15` Code index | `codeindex` | The bench checks correctness, not time (`go/internal/codeindex/benchcheck.go:16`) | none | none | none | No measurement of time or spawns. |
| `BB16` CI jobs | `citelemetry`, `ciwatch`, `ciparity` | Job wall and runner samples (`go/cmd/hostsampler`) | Job and step timeouts (F8.6) | GitHub stops the job | enforce (timeout) | No trend gate (T5 is not started). |

### Counts and gaps of the index

**F8.7** Six blocks on the hot path of each cycle have no measurement: `BB3`, `BB4`, `BB8`, `BB9`, `BB10` and `BB15`.
*Implication:* a regression in these blocks reaches `main` with no signal.

**F8.8** Five blocks have a measurement and no budget: `BB1`, `BB6`, `BB11` (the time to merge), `BB13`, and the phase wall of `BB2`.
*Implication:* the data for a budget exists, and nothing compares it to a limit.

**F8.9** Ship (`BB6`) holds 27% of the lane time, all of it host time, and it has no budget (readings, line 153).
*Implication:* the largest block with no budget is a host block. A deterministic counter suits it, for example the count of git starts in each try.

**F8.10** The ci-wall-time plan says that component C13 is "not started" because `go/cmd/hostsampler` "has only `linux.go`" (`docs/plans/ci-wall-time-2026-10.md:520`). The files `macos.go` and `source_darwin.go` exist in that folder. The writer did not check the spawn-counter half of C13.
*Implication:* the status of the plan lags the code.

**F8.11** Of the 16 blocks, 10 have a measurement at least in part: `BB1`, `BB2`, `BB5`, `BB6`, `BB7`, `BB11`, `BB12`, `BB13`, `BB14` and `BB16`. Five have a budget on time, CPU or cost: `BB2`, `BB5`, `BB7`, `BB12` and `BB16`. Two have a time budget that acts at the live stage: `BB2` (liveness, through the watchdog) and `BB16` (the job timeouts). `BB14` acts on disk space, and `BB5` acts on CPU once its baselines exist.
*Implication:* "strictly secure the performance of every module" holds today for two blocks of sixteen.

## 9. Outside survey: performance measurement and gates

All sources of sections 9 to 13 were read or searched on 2026-11-29. The date of the source is given when the seat recorded it.

| Id | Finding | Label | Source |
|---|---|---|---|
| P9.1 | benchstat compares two sets with a Mann-Whitney U test at an alpha of 0.05. It asks for at least 10 runs, ideally 20, on an idle machine, with the runs of the two sets interleaved. A rerun until a result is significant is multiple testing. About 5% of the comparisons show a difference when none exists. | maker claim | [benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) |
| P9.2 | CodSpeed measured a coefficient of variation of 2.66% on GitHub-hosted runners. A 2% gate then has a 45% chance of a false positive, and a 1% false-positive rate needs a 7% gate. A gate of 1.5% reaches under 1% only on its dedicated runners. | maker claim | [CodSpeed blog](https://codspeed.io/blog/benchmarks-in-ci-without-noise) |
| P9.3 | Bencher has a static threshold for a hard limit and statistical thresholds for drift: a z-score needs at least 30 points. When the minimum sample is not met, the test does not run. `--error-on-alert` fails the CI run. | maker claim | [Bencher thresholds](https://bencher.dev/docs/explanation/thresholds/) |
| P9.4 | Of the alerts of Mozilla Perfherder, 56.3% were true, 12.5% false and 31.2% uncertain. An older sheriff window had 93 invalid alerts of 1,371, about 7%. | search summary | [arXiv 2606.18377](https://arxiv.org/abs/2606.18377) (not read in full) |
| P9.5 | At MongoDB, a flat 10% gate "missed small regressions" and "flagged a lot of false positives on noisier tests". The fix: thresholds for each test, a baseline reset after a real change, then change-point detection. A team triages each flagged change. The blog gives no false-positive rate. | maker claim | [MongoDB blog](https://www.mongodb.com/blog/post/using-change-point-detection-find-performance-regressions); [arXiv 2003.00584](https://arxiv.org/abs/2003.00584) (ICPE 2020) |
| P9.6 | Chromium alerts need a human sheriff. Noisy tests are the first listed cause of false alerts. No false-positive rate is published. | search summary | Chromium sheriff docs (no link recorded by the seat) |
| P9.7 | The example error budget policy of the SRE workbook halts all changes except P0 and security fixes while the four-week budget is spent. It names exceptions and an escalation path. | maker claim | [SRE workbook: error budget policy](https://sre.google/workbook/error-budget-policy/) |
| P9.8 | The workbook pages at a 14.4 times burn over 1 hour with a 5-minute short window. It pages at 6 times over 6 hours, and files a ticket at 1 time over 3 days. The short window is 1/12 of the long one. Its section on low traffic advises synthetic traffic or the merge of small services. | maker claim | [SRE workbook: alerting on SLOs](https://sre.google/workbook/alerting-on-slos/) |
| P9.9 | A practitioner survey reports that a 1-day burn window caused alert fatigue, and teams turned the alerts off. The top complaint was no owner who decides when to spend the budget. | search summary | a practitioner survey on Substack (no link recorded by the seat) |
| P9.10 | Meta predictive test selection halves the infrastructure cost and still reports over 95% of test failures and over 99.9% of faulty changes. It is learned from a large history and keeps periodic full runs. | maker claim (search summary) | Meta engineering (no link recorded by the seat) |
| P9.11 | Google reports that about 1.5% of all test runs are flaky, and about 16% of 4.2M tests had some flakiness. | maker claim (search summary) | Google Testing Blog (no link recorded by the seat) |
| P9.12 | A catalog of 63 production budget overruns across 21 orchestration frameworks (2023 to 2026). Under asyncio, multi-agent delegation passed the cap in 30 of 30 runs. A 4-line single counter passed it in 0 of 30. Static over-reservation costs 4 to 6 times. | measured (a single-author preprint, abstract read) | [arXiv 2606.04056](https://arxiv.org/abs/2606.04056) |
| P9.13 | LiteLLM checks the spend of a session before each call and returns HTTP 429 `budget_exceeded` at the limit. A search summary says that one team-key enforcement was reverted in v1.94.1. | maker claim; search summary for the revert | [LiteLLM iteration budgets](https://docs.litellm.ai/docs/a2a_iteration_budgets) |
| P9.14 | A count for each agent is not a run budget: set the budget at the scope of the run. | maker claim (search summary) | [Microsoft TokenOps](https://commandline.microsoft.com/tokenops-real-time-run-scoped-cost-control-ai-agents/) |
| P9.15 | In ChatDev with GPT-5 over 30 tasks, code review used 59.4% of the tokens, testing 10.3%, coding 8.6% and design 2.4%. | measured | [arXiv 2601.14470](https://arxiv.org/abs/2601.14470) |
| P9.16 | Monitoring guides for coding agents center on four measures. They are the cost of each merged PR, the time to merge, the p90 latency of a turn and a daily spend alert. | maker claim | [LangSmith](https://docs.langchain.com/langsmith/coding-agents); [AWS guide](https://aws-observability.github.io/observability-best-practices/solutions/coding-agents-observability/) |

*Implication (synthesis):* a statistical gate on wall time is noisy even on quiet runners (P9.2, P9.4, P9.5). A shared host with 5 to 8 lanes is the worst case. Deterministic counters are the strict keys, and wall time is a reading. An SLO acts only when its breach changes behavior (P9.7), and its alerts need volume (P9.8, P9.9). A cost cap acts outside the agent, before the next call (P9.12, P9.13, P9.14).

## 10. Outside survey: concurrency, scale and merge queues

| Id | Finding | Label | Source |
|---|---|---|---|
| P10.1 | Netflix concurrency-limits borrows from TCP congestion control: AIMD, Vegas and Gradient2. Latency is the queue signal, and a timeout or a reject backs off hard. A partition can reserve a share, for example 90% live and 10% batch. | maker claim | [Netflix concurrency-limits](https://github.com/Netflix/concurrency-limits) |
| P10.2 | The Envoy adaptive filter uses a gradient against a measured minimum RTT. The recalculation of the minimum pins the concurrency low and "can cause a noticeable increase in 503s". Traffic that bypasses the filter "breaks the control loop". | maker claim (it lists its own failure modes) | [Envoy adaptive concurrency](https://www.envoyproxy.io/docs/envoy/latest/configuration/http/http_filters/adaptive_concurrency_filter) |
| P10.3 | The Gitaly limiter adds 1 for each 30-second calibration without a backoff, and halves on a backoff. A backoff starts at cgroup memory over 90% or CPU throttled for 50% of the window. The limits are 15 at the start, 5 at the minimum and 100 at the maximum. No before-and-after numbers were found. | maker claim | [GitLab design doc](https://handbook.gitlab.com/handbook/engineering/architecture/design-documents/gitaly_adaptive_concurrency_limit); [Gitaly docs](https://docs.gitlab.com/administration/gitaly/concurrency_limiting/); [runbook](https://runbooks.gitlab.com/gitaly/alerts/GitalyAdaptiveLimiterBackoff/) |
| P10.4 | CI runner autoscalers damp a flap with a window. SeatGeek scales down at most 30% of the slots in 60 seconds, with a 5-minute stabilization window. A runner controller does not scale down within 10 minutes of a scale-up. | search summary | [SeatGeek](https://chairnerd.seatgeek.com/ci-runner-optimizations); [runner controller docs (a fork)](https://github.com/cameronraysmith/actions-runner-controller/blob/master/docs/automatically-scaling-runners.md) |
| P10.5 | An adopter found that no single limit worked and the limit needed frequent retunes. A limiter counted calls without a terminal signal as failures and tightened the limit for no reason. | search summary | [DZone](https://dzone.com/articles/grpc-traffic-bursts-adaptive-concurrency) |
| P10.6 | An AIMD port reacts only to errors and timeouts. | maker claim (search summary) | [tower-acc](https://docs.rs/tower-acc/0.1.1/tower_acc/struct.Aimd.html) |
| P10.7 | The GitHub merge queue groups each PR with the latest base and the PRs ahead of it. A PR that fails or conflicts is removed, and the branches of the rest are rebuilt: remove and rebuild, not bisect. A timeout of a status check counts as a failure. | maker claim | [GitHub merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue) |
| P10.8 | Uber SubmitQueue builds changes in parallel by speculation. A conflict analyzer finds conflicts by a shared build target. The 2025 work reports 53% less CI resource use and 37% less wait. | maker claim (search summary) | [EuroSys 2019](https://doi.org/10.1145/3302424.3303970); [arXiv 2501.03440](https://arxiv.org/abs/2501.03440); [Uber blog](https://www.uber.com/blog/slashing-ci-costs-at-uber) (June 2025) |
| P10.9 | Batching pays at low failure rates. A larger batch makes a flaky failure more likely, and each one costs a bisect. Trunk shares the queue concurrency with the bisect by default, so a bisect slows the PRs in the queue. | search summary; maker claim | Armin and others, FSE 2019; Trunk docs (no links recorded by the seat) |
| P10.10 | Agent-operated merge queues use a shared gate on the rate limit of the provider. The gate lowers the concurrency on HTTP 429 and slow answers, and raises it on success. They test the composed state in a fresh worktree and add "behavior claims" beside file claims. | maker claim | [Nib docs](https://nib.gg/docs/work/parallel-agents); [Fck Git](https://fckgit.com/posts/parallelization-strategies-inside-agent-operated-merge-queues) (2026-11-25) |
| P10.11 | A client that pauses past its lease can write after the lock moved, so a lease alone allows two holders. The fix is a monotonic fencing token that the resource checks. | search summary | Kleppmann, 2016 (no link recorded by the seat) |

*Implication (synthesis):* adaptive limits are widely adopted, and their makers document real failure modes (P10.2, P10.5). No source measures adaptive against fixed limits, so C5 stays open. The best fit for one host is the Gitaly shape. It has resource pressure, a floor and a ceiling, a slow calibration and a kill switch (P10.3, P10.4). The host window of the repository already has this shape at shadow (F3.3).

## 11. Outside survey: observability

| Id | Finding | Label | Source |
|---|---|---|---|
| P11.1 | The OpenTelemetry page of the GenAI agent spans says that the conventions "moved" to a dedicated repository. The landing page of that repository shows no stability level, and its schema URL is "TODO". | maker claim (the primary page) | [OTel agent spans](https://opentelemetry.io/docs/specs/semconv/gen-ai/gen-ai-agent-spans/); [semantic-conventions-genai](https://github.com/open-telemetry/semantic-conventions-genai) |
| P11.2 | The `gen_ai.*` namespace is experimental in semconv v1.40.0 of February 2026. The core attributes are stable in shape since v1.37.0. A user opts in with `OTEL_SEMCONV_STABILITY_OPT_IN=gen_ai_latest_experimental`, and content capture is off by default. | maker claim (a secondary article, read) | [dev.to article](https://dev.to/gabrielanhaia/opentelemetry-genai-semantic-conventions-your-llm-traces-should-look-like-this-in-2026-3ff6) |
| P11.3 | An `invoke_agent` span is the parent, and its children alternate `chat` spans and `execute_tool` spans. `gen_ai.conversation.id` groups runs that split across traces. A third-party post says that the move to the new repository came with v1.42.0 on 2026-06-12. | search summary | the spec page above; Dash0 (2026-09-14) and Honeycomb docs (no links recorded by the seat) |
| P11.4 | Three conventions compete: OTel GenAI, OpenInference and OpenLLMetry. The sources disagree about which convention Langfuse expects. | search summary | vendor comparisons (no links recorded by the seat) |
| P11.5 | The OTel CI/CD conventions define spans for a pipeline run and a task run, with `cicd.pipeline.run.id` and `task.run.id`. The context passes to child processes through environment variables. | maker claim | [OTel CI/CD spans](https://opentelemetry.io/docs/specs/semconv/cicd/cicd-spans/) |
| P11.6 | An AWS agent sample joins its logs, an event table and its traces through one envelope of ids: `task_id`, `trace_id` and `session_id`. | maker claim | [aws-samples OBSERVABILITY.md](https://github.com/aws-samples/sample-autonomous-cloud-coding-agents/blob/main/docs/design/OBSERVABILITY.md) |
| P11.7 | No controlled study shows that correlation ids reduce the time to a diagnosis. The numbers found are vendor anecdotes, for example 47 minutes to 8 minutes with traces and synthetic checks. | search summary | [Checkly](https://www.checklyhq.com/learn/incidents/root-cause-with-traces) |
| P11.8 | One guide says that tracing "provides little value" for a single service, and another view says that it helps inside one process. No source gives the overhead on one machine. | search summary | [OneUptime](https://oneuptime.com/blog/post/2026-02-06-opentelemetry-monolith-before-microservices/view) |

*Implication (synthesis):* the span hierarchy of P11.3 matches one trace for each wave, with child spans for lanes, phases and calls. The convention still moves (P11.1, P11.2). The repository can take the ids now and keep its own schema, with one adapter that maps to `gen_ai.*` at the edge.

## 12. Outside survey: robustness and automated repair

| Id | Finding | Label | Source |
|---|---|---|---|
| P12.1 | In the DynamoDB outage of us-east-1 in October 2025, a delayed DNS Enactor applied an old plan over a newer one. Its freshness check ran once at the start. A clean-up then deleted the plan and left an empty record, and no automation recovered until people acted. AWS disabled that automation worldwide and added velocity limits. | maker claim (the primary record, read in full) | [AWS postmortem](https://aws.amazon.com/message/101925/) |
| P12.2 | In the S3 outage of 2017, an automated command removed more capacity than intended. | search summary | AWS (no link recorded by the seat) |
| P12.3 | In Argo Rollouts, a failed analysis aborts the rollout and sets the canary weight to zero. `failureLimit` caps the failed measurements, and an inconclusive run pauses for a person. | maker claim | [Argo Rollouts analysis](https://argo-rollouts.readthedocs.io/en/stable/features/analysis/) |
| P12.4 | Meta FBAR removes failing servers and files repair tickets. Later posts add handlers for multi-host work. A phased rollout halts when more than 5% of the devices of a phase fail health checks (an example threshold). | maker claim | [Meta, 2011](https://engineering.fb.com/2011/09/15/data-center-engineering/making-facebook-self-healing/) |
| P12.5 | A circuit breaker opens when failures pass a threshold in a period. Half-open admits a few trials: one failure reopens it, and a run of successes closes it. The pattern advises a manual override and a breaker for each resource. | maker claim | [Microsoft Learn](https://learn.microsoft.com/en-us/azure/architecture/patterns/circuit-breaker) (2025-02-05) |
| P12.6 | Remediation systems are binary, manual or automatic, with no graduated trust. | search summary | [arXiv 2606.09122](https://arxiv.org/abs/2606.09122) |

*Implication (synthesis):* the risky step is the move from shadow to enforce, because the automation itself fails (P12.1, P12.2). A safe actuator checks the state at the point of write. It has a velocity limit and a kill switch outside the loop, and it pauses on an inconclusive result (P12.1, P12.3). It acts on a narrow, well-labeled signal (P12.4).

## 13. Outside survey: modules and plug-ins

| Id | Finding | Label | Source |
|---|---|---|---|
| P13.1 | Plug-in agent frameworks converge on declarations of capability and permission as the extension contract, with the model provider as a replaceable part. A new provider needs no code. | maker claim (secondary vendor articles, indicative only) | [Baidu article 10988284](https://intl.cloud.baidu.com/en/article/10988284); [Baidu article 9159299](https://intl.cloud.baidu.com/en/article/9159299) |

*Implication (synthesis):* the repository matches this on providers (a manifest, capabilities and routing floors), and it misses "no code for a new provider", because each driver is Go code (F6.3). No seat of the research loop covered this angle (section 16).

## 14. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Deterministic counters as hard gates, and wall time as a warning (P9.1, P9.2, P9.5) | Adopt | A shared host is the worst case of noise. The repository reached the same rule ([ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md), F8.1). |
| A noise floor for each budget, not one global percent (P9.5) | Adopt | The CPU judge already has a ratio and a floor (F8.2). |
| Statistical change-point detection with a triage team (P9.4, P9.5, P9.6) | Reject for now | It needs volume and a person who triages. 31.2% of the Mozilla alerts stayed uncertain. |
| An outside benchmark service (P9.2, P9.3) | Reject | Its thresholds live outside `policy.json`, it sees CI benchmarks only, and its low false-positive rate needs its own runners. |
| SLO burn-rate alerts for each block (P9.8, P9.9) | Reject for now | A wave has 5 to 8 lanes, so a 1% budget over 20 waves holds one or two events (synthesis). Teams mute noisy SLO alerts. |
| An error budget that changes behavior when spent (P9.7) | Adopt the principle | A budget that only observes is a dashboard (P9.9). The repository already brakes on consistent failure. |
| Cost caps at the scope of a run, before the next call, outside the agent (P9.12, P9.13, P9.14) | Adopt | Observe-only budgets overran in 63 incidents, and a single counter stopped each overshoot in the test. |
| Test-impact selection with a full run as a safety net (P9.10) | Keep as is | [ADR-0166](../architecture/adr/0166-composed-gates-test-only-the-affected-packages.md) already tests only the affected packages. |
| AIMD on the latency of a lane (P10.1, P10.5, P10.6) | Reject | Lanes run minutes to hours, and lanes fail for quota or logout reasons, not load (synthesis). C5 has no measured comparison. |
| Admission on host pressure with hysteresis, a floor, a ceiling and a kill switch (P10.2, P10.3, P10.4) | Adopt | The host window has this shape at shadow (F3.3). Flip it on its record. |
| A merge queue that retries a failed batch once before a bisect, caps the bisect and finds conflicts by build target (P10.7, P10.8, P10.9) | Adopt in the train plans | The train is at shadow with constant parameters (F3.8). |
| A fencing token against a stale holder of a lock (P10.11) | Defer | C7 is open, with one search summary. |
| An OTel trace backend (P11.1, P11.2, P11.8) | Reject for now | The convention is experimental, the system runs on one host, and a backend adds a second store on a starved host. |
| A hierarchy of correlation ids on the signals, with an OTel-shaped file export (P11.3, P11.5, P11.6) | Adopt | It closes F5.1 and F5.3. C9 is unverifiable, so measure the time to a cause before and after. |
| Guardrails for automated repair: a staged blast radius, velocity limits, a check at the point of write and a kill switch (P12.1 to P12.4) | Adopt | The AWS outage came from automation with a stale check. |
| A circuit breaker for each failure class, with a half-open probe (P12.5) | Adopt at shadow | C11 is open for the use in a fleet. |
| A plug-in contract by declaration, with no code for a new provider (P13.1) | Adopt as a direction | The sources are secondary, so the split plans own the work. |

## 15. Refinements to adopt

| Id | Refinement | From |
|---|---|---|
| R1 | Seed the CPU baselines. Make a package with no baseline visible in the report, then a breach. | F8.2, F8.3, F8.4, P9.1 |
| R2 | A hard budget counts work: CPU after the speed index, process starts or allocations. Wall time stays a reading and a soft gate. | F8.1, P9.1, P9.2, P9.5 |
| R3 | Give each of the six blocks with no measurement a counter test against a recorded file, in the pattern of `gitstarts`. | F8.5, F8.7 |
| R4 | Write one readings file for each wave, with the wave, lane, cycle, phase and try ids on each row. | F4.6, F5.1, P11.5, P11.6 |
| R5 | An absent reading is a breach. The guard reads the emitters in code, not a hand-written list. | F5.5, F8.2, F8.5 |
| R6 | A budget flips to enforce only on a verified shadow record and a passed sensitivity check: an injected regression must breach. | F4.3, F7.8 |
| R7 | Each breach code has a declared reader that acts. | F4.5, F5.5 |
| R8 | No burn-rate SLO alert until a block has enough events in its window. | P9.8, P9.9 |
| R9 | Cost caps at the scope of a run act outside the agent, after a retune on the recorded false stops. The cost-aware-repair plan owns this. | F4.3, P9.12, P9.13, P9.14 |
| R10 | Keep a fixed width under an admission gate on host pressure, with hysteresis. Flip it on its shadow record. Do not drive the width from lane latency. | F3.3, P10.2 to P10.6 |
| R11 | Turn the wait at the verify lock into back-pressure, not a bound that fails open. The stall plan owns this. | F3.2, F3.4, P10.11 |
| R12 | Add wave and lane ids to the events. Export OTel-shaped records to a file behind one adapter, with a pinned version. | F5.1, F5.3, P11.1 to P11.4, P11.8 |
| R13 | An automated action is limited to one in each wave. It checks the state at the point of write and has a kill switch outside the loop. | P12.1, P12.3, P12.4 |
| R14 | A breaker for each failure class with one half-open probe lane, at shadow first. | F7.3, P12.5 |
| R15 | Restart the readings snapshot at each boundary, from the readings file. | F4.6 |

## 16. Gaps that nobody covered

The open claims of the research loop:

- **C5 is open.** Adaptive limits are adopted and documented (P10.1 to P10.3). No independent source measures them against a fixed limit, for CI, for agent lanes or for services.
- **C7 is open.** One seat supported "fail closed" from one search summary, with a correction: a lease and a timeout are not enough, and a fencing token is (P10.11). No second source and no second seat checked it.
- **C9 is unverifiable.** The only numbers are vendor anecdotes (P11.7). The gain of correlation ids must be measured here: the time from a failure to a named cause, before and after.
- **C11 is open.** One maker page gives the general breaker pattern (P12.5). No source covers a breaker on a fault that many lanes share.

The other gaps:

- No source applies SLOs or error budgets to CI or pipeline steps. The adaptation is synthesis.
- No source measures the noise of burn-rate alerts at 100 to 200 events in a window. The number of section 14 is synthesis from the low-traffic section of P9.8.
- No source measures a registry of budgets for each module in a CI or agent pipeline.
- No false-positive rate was found for benchstat, Bencher or the Go performance dashboard. Chromium publishes none (P9.6).
- No survey shows which agent frameworks enforce a budget inside the framework. Only a gateway was checked (P9.13).
- Typical batch sizes and bisect defaults of merge queues were not found (P10.7, P10.9).
- No seat covered modularity or pluggability. The only outside view is two secondary vendor articles (P13.1).
- No measurement exists of the width cliff between 5 and 8 lanes on this host (F3.1).

The claims that the writer dropped or marked:

- The internal index cited `LATENCY_BUDGET_EXCEEDED` at `signalcenter/registry.go:59`. The code is at `go/internal/signalcenter/event.go:223`.
- The internal review gave the host window a ceiling of 12. That value is a test fixture (section 3, drift).
- The internal index marked the "30 minute darwin" figure as a possible drift. It is the darwin `go test` timeout (F8.6).
- The internal notes counted 82 incidents and 135 rows in the regression index. `origin/main` holds 86 incidents and 141 rows (F7.6).
- The internal notes counted 26 `parser.ImportsOnly` tests and 278 non-test files in `cmd/evolve`. `origin/main` has 32 and 281.
- The internal index cited two REPL boot sleeps at lines 165 and 167 of `go/internal/bridge/driver_tmux_repl.go`. That file has 162 lines and no `time.Sleep` call, so the writer dropped the citation.
- The internal index cited `docs/research/pr-merge-latency-2026-10.md`. That file does not exist. The document is the plan [pr-merge-latency-2026-10](../plans/pr-merge-latency-2026-10.md), and the numbers of `BB11` come from the latency-gates research.
- The values of `BB2c` and `BB13`, the thresholds of the phase watchdog, and any consumer of `LATENCY_BUDGET_EXCEEDED` beyond the filed item stay unchecked.
- The values with the label runtime state (F4.6, F7.7) are not in git.

## 17. Decisions that the dossier supports

Each entry has the form Decision, Rationale, Alternatives. The plan owns the decision. The entry here only shows the evidence.

- **D-A. Decision.** Each building block gets a performance budget on a deterministic counter, and an absent reading is a breach. The wall-time and SLO layers wait for evidence.
- **Rationale.** Wall time on a shared host is noisy (P9.1, P9.2, P9.4, P9.5), and the repository learned the same (F8.1). The intended hard gate judges nothing (F8.2, F8.3), and six hot-path blocks have no measurement (F8.7). A silent block is a repeated local failure (F5.5). Burn-rate alerts need a volume that a wave does not have (P9.8, P9.9).
- **Alternatives.** CI ratchets only: 13 of 16 blocks keep no budget that acts (F8.11). A full registry with SLO burn alerts: noise and operator attention (P9.8, P9.9). An outside service: its thresholds live outside the policy (P9.2, P9.3). Counters with no registry: no check finds a silent block (F5.5). The plan scores these options.

- **D-B. Decision.** The lane width stays fixed under an admission gate on host pressure, with hysteresis. The gate flips on its shadow record. No controller drives the width from lane latency.
- **Rationale.** No source measures adaptive against fixed limits (C5; P10.1 to P10.3). The makers list the failure modes (P10.2). Gitaly keys on resource pressure, not latency (P10.3), and the host window has that shape at shadow (F3.3). Wave 185 broke on verification capacity, not on width alone (F3.2, F3.4).
- **Alternatives.** AIMD or a gradient on lane latency: the wrong signal and time scale (P10.5, P10.6). A wider fixed width: wave 185 (F3.1).

- **D-C. Decision.** Each signal and each reading carries the wave, lane, cycle, phase and try ids. An OTel-shaped file export sits behind one adapter, with a pinned version of the convention. No trace backend.
- **Rationale.** The event has no wave or lane id (F5.1), and root causes took joins of five stores by hand (F5.3). The GenAI conventions are experimental and opt-in (P11.1, P11.2). One host gains little from a backend (P11.8). C9 is unverifiable, so the gain is measured here.
- **Alternatives.** A full OTel backend: a convention that moves, and a second store (P11.2, P11.8). No ids: hours to a root cause stay (F5.3, F5.4).

- **D-D. Decision.** Enforce only two narrow actuators. One is a cost cap at the scope of a run, after a retune. The other is a breaker for each failure class, with one probe lane. The wave brake pauses and pages, with at most one automatic action in each wave.
- **Rationale.** Observe-only budgets overran, and a single counter stopped the overshoot (P9.12). Automated repair needs guardrails (P12.1, P12.3, P12.4). The spend limit has 0.74 false stops at shadow (F4.3), and the stall signal has no actor (F4.5).
- **Alternatives.** Flip the spend limit now: 61 false stops (F4.3). Full self-heal at enforce: the AWS failure mode (P12.1). Keep every control at shadow: wave 185 (F3.1).
