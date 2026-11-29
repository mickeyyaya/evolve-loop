# Plan: every module has a performance budget on a deterministic counter, and a silent module fails

- **Status:** proposed, 2026-11-29.
- **Design:** [module-performance-budgets](../architecture/module-performance-budgets.md). **Decision:** [ADR-0173](../architecture/adr/0173-module-performance-budgets-gate-on-deterministic-counters-and-an-absent-reading-is-a-breach.md). **Research:** [architecture-quality-review-2026-11](../research/architecture-quality-review-2026-11.md).
- This plan builds on [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md) for latency gates and on [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) for shadow stages. It extends [latency-gates-2026-10](latency-gates-2026-10.md). It does not replace it.
- **Inbox items:** this plan files none, by an operator rule. A component that is already an open item names it.

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)

## 1. Request

The operator asked on 2026-11-29:

1. "I would like you to deep dive into all the design docs and plan and adrs and architectures. I want to learn if the architecture has resilient to scale, debug, modulize, pluggable, logging, concurrently execution, latency, and performance monitor, robustness"
2. "To find the gaps, detect potential lower level building blocks measurement indexes, to learn how to strictly secure the performance for every modules"
3. "Use research skill for external references to add diversity of thinkings"
4. "All the result is required to be written in detailed reports in docs followong the doc written policy"

The research dossier answers requests 1 and 3. This plan answers request 2, "to learn how to strictly secure the performance for every modules", with decision D-A of the research. It takes from D-B, D-C and D-D only the parts that D-A depends on (section 5).

A **module** here has two grains. The first grain is a Go package: its tests run in CI, and the CPU judge can measure them. The second grain is a building block (`BB1` to `BB16`). A block is a unit of work on the hot path of a wave, such as the verify lock ([the index](../research/architecture-quality-review-2026-11.md#8-the-building-block-measurement-index)). A strict budget covers both grains.

## 2. Facts

| Fact | Research id |
|---|---|
| The CPU judge is the intended hard gate. No package has a CPU baseline, so it judges nothing. | F8.2, F8.3 |
| The judge skips a package with no baseline and prints no line for it. | F8.2 |
| The `tighten` verb only lowers a baseline, and no CI workflow runs it. | F8.4 |
| `gitstarts` fails on a count above its record and on an absent record. | F8.5 |
| Wall time on a CI runner is a report, by an earlier decision. | F8.1, ADR-0144 |
| Six blocks on the hot path have no measurement. | F8.7 |
| Five blocks have a measurement and no budget. Ship holds 27% of the lane time. | F8.8, F8.9 |
| Two of 16 blocks have a time budget that acts. | F8.11 |
| A publisher lost the events of five roles, with one WARN line. | F5.5 |
| The event has no wave or lane id. | F5.1 |
| At shadow, 61 of the 95 projected stops of the spend limit were false. | F4.3 |
| On shared runners, a 2% gate on wall time has a 45% chance of a false positive. | P9.2 |
| A count of work does not move with the load of the host. | P9.1, synthesis |
| Burn-rate alerts need volume, and teams mute noisy SLO alerts. | P9.8, P9.9 |
| A cost cap works outside the agent, before the next call. | P9.12, P9.13 |
| The registry of gates is a protected surface with a seed pattern. | F6.4; `go/internal/guards/integrity_surface.go:270` |

This plan changes none of the controls below. Each row of the registry names the owner of its control.

| Control | Owner | Research id |
|---|---|---|
| The spend limit and its retune | [cost-aware-repair-2026-10](cost-aware-repair-2026-10.md) | F4.3, R9 |
| The capacity of the verify lock, and the in-wave brake | [wave-stall-detection-and-verification-capacity-2026-11](wave-stall-detection-and-verification-capacity-2026-11.md) | F3.4, F4.5, R11 |
| The host window | [fleet-host-adaptive-window-2026-11](fleet-host-adaptive-window-2026-11.md) | F3.3, R10 |
| The parameters of the merge train | [wave-integration-2026-10](wave-integration-2026-10.md) and the [merge-train research](../research/merge-train-lane-concurrency-2026-11.md) | F3.8 |
| The wave and lane ids on each event | [debug-cli-2026-11](debug-cli-2026-11.md) and [logging-and-process-hygiene-2026-10](logging-and-process-hygiene-2026-10.md) | F5.1, R12 |
| The CI trend gate T5 | [latency-gates-2026-10](latency-gates-2026-10.md) | G4.4 |
| The host time of the build floor: one test run for each changed package (M4, re-opened 2026-11-29) | [cover-changed-gate-2026-10, section 10](cover-changed-gate-2026-10.md#10-m4-re-opened-2026-11-29-with-measured-evidence); the evidence is [build-floor-host-time-2026-11](../research/build-floor-host-time-2026-11.md) | F4.2 |
| The split of `cmd/evolve` | [split-cmd-evolve-2026-11](split-cmd-evolve-2026-11.md) | F6.1 |

## 3. Goals and non-goals

| Id | Goal | Measure | Before (2026-11-29) | Target |
|---|---|---|---|---|
| G1 | Each Go package with 2 s or more of CPU has a CPU baseline on linux and darwin, and the judge fails a regression. | Packages with a baseline. Reference packages that the judge uses on darwin. | 0 (F8.3) | Each such package. At least 3 reference packages on darwin. |
| G2 | Each block of the index has a reading in each wave. | Blocks with a row in the readings file. | 10 of 16, some in part (F8.11) | 16 of 16 |
| G3 | Each block has a budget, or it names the control that owns it. | Blocks with a budget or an owner. | 5 of 16 (F8.11) | 16 of 16 |
| G4 | A silent block or package is a breach. | A fixture that removes an emitter fails the meta-guard. A package with no baseline shows in the report. | not detected (F8.2, F5.5) | detected in CI and at the wave stop |
| G5 | No hard gate reads wall time on a shared host. | Hard gates whose SLI is wall time. | 0 ([ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md)) | 0 |
| G6 | Each flipped budget has a low share of false stops. | False stops over projected stops in the shadow window. | 0.74 for the spend limit (F4.3) | 0.10 or less |
| G7 | A breach reaches an actor within one wave. | The time from a breach code to a failed step or a filed item. | none for production blocks | one wave or less |

The order of the goals: G1 first, because the main hard gate is dormant. G4 and G2 come next, because a budget on a silent block protects nothing. G3, G6 and G7 follow. G5 is a constraint on each step.

**Non-goals:**

- SLO burn-rate alerts. They wait for volume (section 7, deferred).
- An adaptive lane width. D-B keeps the fixed width (R10).
- A trace backend. D-C takes the ids and a file export only (R12).
- An outside benchmark service.
- A stop of a wave on a wall-time ceiling.
- The controls in the table of owners above.

## 4. Candidate designs

- **A. CI ratchets only.** Seed the CPU baselines and keep the CPU judge as the hard gate. Add nothing else.
- **B. A full registry with SLO burn alerts.** It is the proposal of the internal index. It has a registry for the 16 blocks, ratchets against the merge base with waivers, and SLOs with error budgets for the phases. Multiwindow burn-rate alerts act, and a fast burn ends in `loop-stop`.
- **C. An outside benchmark service.** Bencher or CodSpeed runs the Go benchmarks in CI. The thresholds and the history live in the store of the vendor.
- **D. Counters and one readings file: the simpler alternative of the contrarian seat.** A, plus counter budgets for the six blocks with no measurement, plus one readings file for each wave. Wall time stays a printed trend. No registry and no SLO layer. The contrarian: "Three similar rows beat a premature registry."
- **E. Counters first, then a registry with a meta-guard, and no burn alerts.** D in phases 0 and 1. Phase 2 adds the registry rows and a meta-guard that fails on a silent block. It also adds ceilings for the production blocks, at shadow first. A flip needs a verified record and a sensitivity check.

For D, the contrarian asked for "spawn-count budgets". A block that starts no process, such as the ledger append, gets a count of allocations for each operation instead (synthesis).

**The criteria, named before the scores.** Each criterion has a score from 1 (poor) to 5 (best).

1. **Strict:** a breach fails a check or stops work, and a check finds a silent block. Request 2 says "strictly".
2. **Coverage:** the share of the 16 blocks with a reading and a budget. Request 2 says "every modules".
3. **Noise:** a low risk of a false stop on a shared host with 5 to 8 lanes (P9.2, P9.4, P9.5).
4. **Attention:** few new items for the one operator at each boundary (the contrarian seat).
5. **Cost:** a small build to the first hard gate, with reuse of the code that exists.
6. **Fit:** settings in `policy.json` or a committed data file, one home for each rule, and the shadow-stage contract.

The coverage scores follow the count of blocks: 1 for 5 or fewer, 2 for 6 to 8 and 3 for 9 to 11. A score of 4 is for 12 to 14 blocks, and 5 is for 15 or 16.

**The tie rule, set before the scores.** When two totals tie, the design with the higher sum on criteria 1 and 2 wins. They are the two words of the request.

| Criterion | A. CI ratchets only | B. Registry and SLO burn | C. Outside service | D. Counters and readings | E. Counters, then registry |
|---|---|---|---|---|---|
| 1. Strict | 3: the CPU judge fails CI. No check finds a silent block. | 4: hard counters. Burn alerts at low volume get muted (P9.9). | 2: below the minimum sample, the test does not run (P9.3). | 4: hard checks act on 9 blocks. The production blocks print a trend. | 5: D, plus a meta-guard on silent blocks and staged ceilings. |
| 2. Coverage | 1: 5 of 16, as today | 5: 16 of 16 | 1: CI benchmarks only, and none of the six blocks has one | 3: 11 of 16 with a budget, 16 with a reading | 5: 15 of 16 with a budget, and `BB11` names its owner |
| 3. Noise | 4: CPU after the speed index | 2: a burn rate on 100 to 160 events (synthesis) | 3: low noise needs its own runners (P9.2) | 5: exact counts. Wall time never alerts. | 4: exact counts. A ceiling flips only on a record. |
| 4. Attention | 5: one CI gate | 1: 16 SLOs and their alerts | 3: a vendor dashboard | 4: CI gates and one file | 3: D, plus shadow verdicts at each boundary |
| 5. Cost | 5: days | 1: the registry, the SLO math and 16 flips | 3: an account, a runner and an adapter | 4: six counter tests and one writer | 3: D, plus registry rows and a meta-guard |
| 6. Fit | 5 | 4: a new alert path beside the brake rule | 1: thresholds outside `policy.json` | 5 | 5: the seed pattern of `gateregistry` (F6.4) |
| **Total (of 30)** | **23** | **17** | **13** | **25** | **25** |

**Why E wins.** D and E tie at 25. By the tie rule, E has 10 on strict and coverage, and D has 7. D leaves 5 blocks with a trend and no budget, and no static check finds a block that sends no reading. E closes both gaps, and it pays with attention and cost. E builds D first, so its extra cost starts only in phase 2, when the readings exist.

**The sensitivity of the result.** The totals are close, so a different weight changes the winner. Double the weight of attention, the view of the contrarian: D scores 29 and E 28, and D wins. Double the weight of strict and coverage, the view of the request: D scores 32 and E 35. The decision therefore rests on the request, and section 7 makes phase 2 conditional.

**What E takes from each design:**

| Design | What E takes | What E leaves |
|---|---|---|
| A | The CPU judge as the first hard gate (MB0). | Nothing. A is phase 0 of E. |
| B | One row for each block, and the path from shadow to enforce. | The SLO burn layer and the waiver items. |
| C | The split of a static threshold for a hard limit from a statistical threshold for drift (P9.3). | The vendor store and the vendor runners. |
| D | The order, the counters and the readings file (MB0 to MB4). | Nothing. D is phases 0 and 1 of E. |

**What changes the decision.**

- Stop at D, with no phase 2: after 10 waves of phase 1, no block went silent and no production block passed twice its median. The registry then has no defect to catch.
- Move toward B, with burn alerts, when a block reaches 1,000 or more events in 4 weeks. Its readings must also be stable for 10 waves.
- The contrarian named two triggers for the registry. The first: 3 or more CPU or spawn regressions reached `main` in 20 waves, and a flat ratchet missed them. The second: the registry removes code that the gates duplicate.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D-A1 | Build design E in the order of D: counters and readings first, the registry second. | Section 4; F8.3, F8.7, F5.5 | B: noise and attention (P9.8, P9.9). C: thresholds outside the policy (P9.2, P9.3). |
| D-A2 | A hard budget counts work: CPU after the speed index, process starts, or allocations for each operation. | F8.1, P9.1, P9.2, P9.5 | A gate on wall time: a 45% chance of a false positive at a 2% gate on shared runners (P9.2). |
| D-A3 | Seed the CPU baselines first, through the open item `ratchet-cpu-baseline-seed`. | F8.3 | The registry first: the main hard gate stays dormant (F8.3). |
| D-A4 | The report lists a package with 2 s or more of CPU and no baseline, and a baseline with no run in a full-set step. At enforce, both are a breach. A step that runs only the affected packages judges only those packages. | F8.2, R1 | A silent skip: the state of today (F8.2). |
| D-A5 | Each of the six blocks with no measurement gets a counter test against a recorded file. An absent record fails, as in `gitstarts`. The record is the count of today, so the test blocks only a new rise from the start. | F8.5, F8.7, R3; [ADR-0172](../architecture/adr/0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md) rule 17 | Go benchmarks on `ns/op`: wall time on a shared host (P9.1). |
| D-A6 | One readings file for each wave, with a row for each block and lane. A block with no source writes a `missing` row. | F4.6, F5.1, R4, R5 | A snapshot by hand at each boundary: the series stopped at wave 174 (F4.6). |
| D-A7 | One breach code with block, SLI, value, budget, wave and lane fields. Each emitter names a declared reader. | F4.5, F5.5, R7 | A reuse of `LATENCY_BUDGET_EXCEEDED`: that code names a rule of the wave check, not a block. |
| D-A8 | A counter baseline falls through `tighten`. A rise needs a recorded reason in the same change. | F8.4; the contrarian seat (the waiver treadmill) | A waiver item for each rise: a stream of items for the one operator. |
| D-A9 | The registry phase starts when the readings file holds 10 waves with a row for each block. | Section 4; R6 | A registry now: no ceiling has a baseline yet. |
| D-A10 | Each registry row is a seed in `gateregistry`, in the pattern of the seeds that exist. | F6.4 | A new registry package: a second home for the rows of gates. |
| D-A11 | A meta-guard fails when a block has no row, an emitter names no row, or a row has no reader. It reads the call sites. | F5.5, R5 | A test over a hand-written list: the lesson of 2026-11-20 (F5.5). |
| D-A12 | A production ceiling starts at shadow with a `would_breach` field. At enforce it files one item after two breached waves, and it never stops a wave. | ADR-0144 rules 3 and 5; P9.2, P12.1 | A wave stop on wall time: noise (P9.2) and the risk of the automation itself (P12.1). |
| D-A13 | A flip to enforce needs `evolve stage verify` to return `ready`, and a passed sensitivity check. | F7.8, F4.3, R6 | A flip after N quiet waves: a budget that never breaches proves nothing (the contrarian seat). |
| D-A14 | No SLO burn-rate alert until a block has 1,000 or more events in a window of 4 weeks. | P9.8, P9.9, R8 | Burn alerts now: a budget of 1% holds one or two events (synthesis). |
| D-B1 | The rows of `BB7` and `BB12` name their owner controls. This plan adds no control of the width or the lock. | F3.3, F3.4, R10, R11 | A new width controller here: C5 is open, and the stall plan owns the lock. |
| D-C1 | The rows of the readings file and the breach fields carry the wave and lane ids. The change of the event struct stays with the debug and logging plans. | F5.1, R12 | A wait for the change of the event: the readings need the ids now. |
| D-D1 | The budgets file at most one item for each block in each wave, and they take no other automatic action. The stage key of each budget is its kill switch. | P12.1, P12.3, R13 | An actuator that pauses or stops work: the risk of the automation itself (P12.1). |
| D-D2 | The row of `BB2b` names the spend limit and its owner plan. This plan does not change the limit. | F4.3, R9 | A retune here: the cost-aware-repair plan owns it. |

## 6. Components

The component ids start with MB (module budget), so that they differ from the claim ids C1 to C11 of the research. Each new name is proposed: the code has none of them yet.

| Id | Component | Red test first | Acceptance | Owner |
|---|---|---|---|---|
| MB0 | Seed `cpu` for linux and darwin in `go/.test-latency.json`, from the `test-rusage.ndjson` artifact of one clean main run. This is the open item `ratchet-cpu-baseline-seed` (P1, `console-manual`). | The item names it first. The committed file holds a `cpu` value for both systems on each package with 2 s or more of CPU. | The gate judges at least 3 reference packages on the darwin set. A fixture package at 1.5 times its baseline and 20 s above it fails. | console (the item) |
| MB1 | The judge lists two absent states by name. One is a package with 2 s or more of CPU and no baseline. The other is a baseline with no run, in a step that runs the full package set. A step that runs only the affected packages ([ADR-0166](../architecture/adr/0166-composed-gates-test-only-the-affected-packages.md)) judges only the packages that it ran. A stage key (proposed `perf_budgets.cpu_absent.stage`) sets `shadow` or `enforce`. | A fixture with a run and no baseline prints the package by name. A partial-run fixture with a baseline outside the run reports no breach. At `enforce`, the step exits nonzero. | The report shows 0 unjudged packages after MB0. A new heavy package shows up in the report of its PR. | lane |
| MB2 | Six counter tests, one for each block with no measurement: `BB3`, `BB4`, `BB8`, `BB9`, `BB10` and `BB15`. Each counts process starts, or allocations for each operation, against a recorded file. | For each block, a mutant that adds one process start or one allocation path fails its test. An absent record fails. | Six recorded files on `main`. Each test fails on its mutant. | lanes, one for each block |
| MB3 | The readings file: one NDJSON file for each wave (proposed name `perf-readings.ndjson`), written at the wave stop. Each row has the wave, lane, cycle, phase, try, block, SLI, value, unit and count. | A fixture wave with two lanes writes one row for each block and lane. A block with no source writes a `missing` row. | 10 waves in a row have a file. | lane |
| MB4 | The breach code (proposed `PERF_BUDGET_BREACHED`) with its fields. A table of declared readers names the CI step, the boundary line, or one item after two breached waves. | At enforce, a breach of a block that has no reader fails a test. | The boundary report prints one line for each breached block. | lane |
| MB5 | The registry: one seed row in `gateregistry` for each block, with the owner, SLI, unit, budget kind, baseline path, stage key, reader and owner plan. A generator writes the table of the spec from the rows. Phase 2. | Delete a row: the meta-guard fails. Add an emitter with an unknown block: the meta-guard fails. | 16 rows. The generated table equals the table in the spec. | console (a protected surface) |
| MB6 | The meta-guard. It fails when a block has no row, a row has no owner package, an emitter names no row, or a row has no reader. It also fails when a stage key is not in the stage registry, or a counter row has a wall-time unit. It reads the call sites. Phase 2. | Six fixtures, one for each rule, each fail. | Green on `main`, with no baseline of exceptions. | console (a protected surface) |
| MB7 | Ceilings for the production blocks with no owner control. They cover the p95 of `BB1` boot, `BB3` provision, `BB4` git operations, `BB6` ship tries and `BB14` gc. They also cover the calls of `BB13` for each cycle. Each starts at shadow with `would_breach`. Phase 2. | A replay of the recorded readings with the values of one block doubled breaches the ceiling of that block. | `evolve stage verify <key>` returns `ready`, and the share of false stops is 0.10 or less over 10 waves. | lane; the operator for each flip |
| MB8 | The boundary snapshot reads the readings file into `docs/research/pipeline-health-readings/<date>/`. The series restarts. | A fixture boundary with a readings file writes one snapshot. A fixture boundary with no file reports a breach of each block. | One snapshot at each boundary for 10 boundaries. | console |

## 7. Order

| Phase | Components | Entry condition | Reason |
|---|---|---|---|
| 0 (days) | MB0, then MB1 at `shadow` | none | The main hard gate is dormant, and the seed wakes it (F8.3). |
| 1 | MB2, MB3 and MB4 | MB0 is on `main` | Counters are the strict keys, and the readings feed phase 2. The six lanes of MB2 touch six separate packages, so they run in parallel. |
| 2 | MB5, MB6, MB7 at `shadow`, and MB8 | MB3 holds 10 waves with a row for each block (D-A9) | A ceiling needs a baseline. |
| 3 | The flips: MB1 to `enforce`, then each MB7 ceiling | MB1: one week of PR reports with no false entry. MB7: a verified record and a passed replay. | One flip at each boundary keeps a regression traceable to one flip. |
| Deferred | SLO burn-rate alerts | A block with 1,000 or more events in 4 weeks (D-A14) | Volume first (P9.8). |

MB3 and MB4 change `go/cmd/evolve`, which is a file cell, so their lanes run one at a time. The split plan owns that limit ([split-cmd-evolve-2026-11](split-cmd-evolve-2026-11.md)). MB5 and MB6 touch the protected registry, so the console builds them.

## 8. Verification

| Measure | Before (2026-11-29) | After | Method |
|---|---|---|---|
| Packages with a CPU baseline | 0 | each package with 2 s or more of CPU, on both systems | a `jq` count over `go/.test-latency.json` |
| Reference packages that the judge uses on darwin | 0 | 3 or more | the CPU section of the CI summary |
| Blocks with a reading in each wave | 10 of 16, some in part | 16 of 16 | the rows of the readings file |
| Blocks with a budget or an owner | 5 of 16 | 16 of 16 | the registry rows |
| Blocks whose budget acts at the live stage | 2 for time | 9 after phase 1: `BB2`, `BB3`, `BB4`, `BB5`, `BB8`, `BB9`, `BB10`, `BB15` and `BB16` | the registry and the CI steps |
| Detection of a silent block | none | a `missing` row and a failure of the meta-guard | the tests of MB3 and MB6 |
| Share of false stops of a flipped budget | 0.74 for the spend limit at shadow | 0.10 or less | `evolve stage verify` |
| Time from a breach to an actor | none for production blocks | one wave or less | from the breach code to the item or the failed step |

The rows measure the goals: rows 1 and 2 measure G1, row 3 measures G2, and row 4 measures G3. Row 6 measures G4, row 7 measures G6, and row 8 measures G7. The rule of MB6 on wall-time units measures G5.

**Limits.** A counter catches more work, not slower work of the same count, for example a slower system call. A replay proves that a ceiling can fire on a known regression. It does not prove that the ceiling catches each regression. A row in the readings file proves that a block reported, not that its value is right.

## 9. Risks

| Risk | Control |
|---|---|
| A waiver treadmill on the counters | The CPU ratio and floor give headroom. A counter rise carries a recorded reason in the same change, and the diff shows it. No item is filed. |
| A circular flip: a budget with no breach proves nothing | The sensitivity check must breach before a flip (D-A13). |
| The noise of the shared host | No hard gate on wall time (G5). Ceilings start at shadow, and a flip needs 0.10 or less false stops. |
| The attention of the operator | One breach code, one boundary line, generated rows and no SLO layer. |
| A counter that is true by construction | A mutant test for each counter (MB2). |
| A meta-guard that drifts from the code | It reads the call sites, not a hand-written list (F5.5). |
| A baseline from a lucky low run | `tighten` only lowers, so the ratio and the floor are the margin. Re-seed from a clean run when the speed index drifts. |
| An overlap with the owner plans | Each row names its owner, and this plan changes no owned control. |
| The writer adds time to the wave stop | The writer reads files that exist. A test bounds its count of file reads. |
| The seed needs CI artifacts that a lane cannot reach | The item is routed to the console, which runs it from the artifact (F8.3). |
| A package leaves the darwin set, so its darwin baseline has no run | The change that edits `go/.darwin-set` also removes that baseline. MB1 reads the set file as its scope on darwin. |
| The readings writer fails, so a wave has no file | An absent file is a breach of each block. The boundary snapshot (MB8) reports it. |

## 10. Open questions

| Question | Default | What decides it |
|---|---|---|
| Q1. Which clean main run seeds the darwin baselines? | The latest green run of `go.yml` on `main`. | The console, at the seed (MB0). |
| Q2. Where does the stage of the absent rule live? | A key in `policy.json` (proposed `perf_budgets.cpu_absent.stage`). | The review of MB1. |
| Q3. Is 1,000 events in 4 weeks the right entry for burn alerts? | Yes, as a first value. | The readings of phase 2. |
| Q4. Does the in-wave brake read the breach code? | Yes, when the stall plan builds the brake. | The stall plan. |
| Q5. Are 10 waves enough to set a ceiling? | Yes, as a first value. | The variance of the readings. |
