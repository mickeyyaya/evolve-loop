# Plan: raise pipeline throughput from 0.60 to 6.0 ships per hour, with efficiency first and width last

- **Status:** accepted by the operator, 2026-11-30, with the decisions of section 10.
- **Research:** [pipeline throughput 10x (research, 2026-11)](../research/pipeline-throughput-10x-2026-11.md). Its finding ids (F, P) and its requirements R1 to R14 are the research ids of this plan.
- **Decision record and design spec:** none yet. T2b needs an ADR before it enforces, because it ends the boundary-only landing rule (Q1).
- **Earlier work:** [the concurrency architecture research](../research/concurrency-architecture-2026-06-18.md) and [the wave operations guide](../operations/wave-operations.md).

**Terms used throughout:**

- **X, S, U, W:** ships per wall-clock hour, slots, utilization and lane-hours per shipped change. X = S·U / W. The one home of this identity and of U is [loop-eval section 3.3](../architecture/loop-eval.md#33-the-throughput-identity). This plan takes U as the share of slot-hours used (0.803 in wave 194), so its baseline is 0.60 (F1.1). With U as lane-hours over the slot capacity, wave 194 gives 0.513, the 16 ships over the window of 31.19 h.
- **Shadow:** a mode in which a new rule runs, records its result and changes nothing. A rule moves to **enforce** only after shadow evidence.
- **Ship window:** the serialized lease that a lane holds to rebase, re-check and push.
- **Batch-and-promote:** one verify of a batch of changes, then one move of main to the verified prefix.
- **p_int:** the probability that a change that is green on its own base fails on the composed tree.
- **T:** the duration of one composed verify.
- **CPU token:** one unit of the CPU budget of the host. A floor holds k tokens and runs with `GOMAXPROCS=k` and `-p k`.
- **Floor, audit tier, scan:** the host test runs after build, after audit and at ship.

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

The operator asked on 2026-11-30 for a path to a tenfold gain in the throughput of the pipeline. The brief for this plan states the task as research first and a plan second. It names two operator decisions (Q1 and Q2). The operator decided both on 2026-11-30 (section 10).

The measure is X, the ships per wall-clock hour. Wave 194 landed 0.60 ships per hour in steady state (F1.1), as S·U/W with U in slot-hours. The measured rate of the same window is 0.513 ships per hour ([loop-eval section 3.3](../architecture/loop-eval.md)). The target is 6.0.

## 2. Facts

| Fact | Research id |
|---|---|
| In scope, 34 cycles used 107.76 lane-hours and 16 shipped. W is 6.7 lane-hours per ship. The pool averaged 4.02 live lanes, so X is 0.60. | F1.1 |
| The observed 0.67 ships per hour counts five resumed cycles that shipped. It is not the baseline. | F1.2 |
| 72.9% of lane time is rounds after the first. Only 18.3% is the first pass of a change that shipped. The ceiling of efficiency alone is 5.5x. | F1.3 |
| Host time is at least 2.5 times inference. Real inference is at most about 26%. | F1.8 |
| 28 of 36 failed ship attempts came from a main move. They took 22.38 h, or 20.8% of lane time. | F2.1 |
| The ship window has a 60-minute hard cap. The final try that lands takes 11.8 minutes. The window lands at most about 5.1 ships per hour. | F2.2 |
| A byte-identical rebase still costs a re-check of 19.3 to 37 minutes and a second scan. | F2.3 |
| The integration stage runs in shadow with a batch cap from 1 to 4. | F2.5 |
| Test runs took 59.1 h (55%). 97.8% of ship-scan results and 98.4% of floor results were uncacheable. | F3.1, F3.2 |
| The pack in the build floor missed its 2-minute deadline 86 times. Ship runs the pack again. | F3.3 |
| The orchestrator waited 8.57 h at the host lock, plus at least 7.25 h inside build panes. The bound of 15 minutes lets a run go unserialized. | F5.1 |
| The host has 14 cores. Its 15-minute load average reached 37.73. | F1.7 |
| The pool left 30.67 slot-hours (19.7%) idle. | F5.2 |
| Calls to Claude took 29.21 h of 35.9 h. The weekly window stood at 61% in one reading. The burn per ship is not measured. | F5.3 |

## 3. Goals and non-goals

The goal is X = S·U / W from 0.60 to 6.0 ships per hour (10x), measured per wave with main-red parks excluded (R13).

The model is multiplicative. Each factor comes from the synthesized report `.evolve/evidence/throughput/report.md` and rests on the findings that the third column names.

| Lever | Term | Central | Range | Findings |
|---|---|---|---|---|
| F1 Merge path: batch-and-promote, composed tree verified once | W 6.7 to 4.9 | 1.37x | 1.23-1.44x | F2.1, F2.5, P2.2, P2.10 |
| F2 Host economy: semaphore, verify once, selection, hub split | W 4.9 to 3.3 | 1.51x | 1.21-1.89x | F3.1, F3.2, F5.1, P3.5 |
| F3 Convergence: spec and size gates, in-pane checks, repair with diff | W 3.3 to 2.1 | 1.57x | 1.20-2.07x | F4.1, F4.2, P4.1 |
| Efficiency subtotal | W 6.7 to 2.1 | 3.2x | 1.8-5.7x | |
| F4a Continuous admission | U 0.80 to 0.90 | 1.12x | 1.06-1.18x | F5.2 |
| F4b Width: 5 to 10 slots | S 5 to 10 | 2.0x | 1.4-2.4x | P5.1, P5.2 |
| **Total** | X 0.60 to 4.3 | **7.2x** | **2.6-16x** | |

The central case reaches 4.3 ships per hour. It does not reach 6.0. The range runs from 1.6 to 9.6 ships per hour (0.60 times 2.6 and 16). This is a synthesis of the report, and the factors are not independent: if verify-once fails, the host has no headroom for width.

**10x needs the upper half of the ranges, or about 12 to 13 live lanes.** Two paths reach 6.0 from the central case.

- W of about 1.5 lane-hours per ship at 9 live lanes. This needs the host economy factor (F2) and the convergence factor (F3) both near the top of their ranges.
- About 12 to 13 live lanes at the central W of 2.1 lane-hours. This takes about 14 slots, more Linux runners and more quota.

Efficiency alone stops near 8x, but only with perfect convergence. After host economy, the first pass costs about 0.8 lane-hours per ship. So W cannot fall much below 0.8 at today's task size, and 6.7 / 0.8 is about 8x. The 5.5x of F1.3 rests on a different assumption. It removes the repeats and the cycles that did not ship, and it keeps the first pass as it is today.

Before Q2 returns, width stays at 5 slots (section 10). The reachable target is then the efficiency subtotal times F4a: 3.2 × 1.12, about 3.6x, or about 2.2 ships per hour. The 10x target needs the Q2 follow-up.

**Non-goals.**

- This plan does not make the model faster. F1.8 shows that host time dominates.
- This plan does not shrink tasks to raise the count of ships. R13 tracks size-weighted throughput beside ships per hour.
- This plan records Q1 and Q2 as the operator decided them (section 10). It does not change them.
- This plan adds no feature flag. Each mode (shadow or enforce) is a value in `.evolve/policy.json`, as the integration stage does today.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. Efficiency first, in place | In the order of the research: the CPU-token semaphore, the merge path, verify once, convergence, then width. Linux runners come at the width step. |
| B. Offload first | Move the floors, audit tiers and scans to remote Linux runners first. Then do the efficiency work. |
| C. A content-addressed build system | Migrate to Bazel with `rules_go` and remote execution. Hermetic inputs make results cacheable by content. |
| D. Width only | Raise the slot count from 5 on the same host and change nothing else. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reason of each score is below the table.

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Reach of 6.0 ships per hour (R4, R11) | 4 | 3 | 3 | 1 |
| Removes the landing ceiling of about 5.1 ships per hour (R2, R14) | 5 | 2 | 2 | 1 |
| Time to the first measured gain | 5 | 2 | 1 | 3 |
| Safety against a stale cached pass (R5, R6) | 4 | 3 | 5 | 5 |
| Reuse of built parts: integration stage, `testrusage`, scoped shadow | 5 | 3 | 1 | 5 |
| Spend, quota and external dependence | 5 | 2 | 1 | 2 |
| Reversibility and shadow first | 5 | 4 | 1 | 4 |
| **Total** | **33** | **19** | **14** | **21** |

**Why each score.**

- **Reach.** A applies all four measured levers (central 7.2x). B moves host time to a cheaper place and leaves the rework structure (F1.3). C gives hermetic reuse, which is F2 only. D has a host ceiling: the load average was 37.73 on 14 cores at 5 slots (F1.7). It needs 40 lanes at W of 6.7 (P5.1).
- **Landing ceiling.** Only A and its merge path change the serialized window (F2.2). B and C shorten the re-check, but the lane still holds the window for it. D adds lanes into a window that is already the bottleneck: 36 failed attempts in 5 slots (F2.1).
- **Time to gain.** A starts with a semaphore and a rule that skips the re-check on a byte-identical rebase. Both are small and deterministic. C rewrites the build for 211 packages (P3.8). B needs the runner spend of Q2 first.
- **Stale pass.** C is the safest, because Bazel forces hermetic inputs. A depends on a content-hash environment variable and a `-count=1` full run at each boundary (P3.1, P3.2). B cannot share the Go cache across machines (P3.3). D changes no cache rule.
- **Reuse.** A builds on `go/internal/integration/` (F2.5), `go/cmd/testrusage/` (F3.7) and the scoped-recheck shadow (F3.5). C reuses none of them.
- **Spend.** A needs no new spend before the width step. B needs a runner budget at the first step. D meets the quota ceiling: at 6 ships per hour, model concurrency is about 6 times today's burn (F5.3).

**Why A wins.** A scores highest on the two criteria that decide the target: it lifts the landing ceiling and it reaches the central 7.2x. The first 3x of A comes from deleting rework that the pipeline imposes on itself. That part needs no new hardware and no new quota. B, C and D each lack one of these two properties. B and D are not rejected for ever: A includes Linux runners and more slots as its last step.

**What changes our mind.**

- We revisit B first if T1 does not lower p90 floor time. The shadow of T0 must also show that CPU-seconds per floor bind.
- We revisit C if T3a to T3c reach under 40% cache hits after the content-hash fix. That result shows that the Go key cannot carry this repository.
- We revisit D only after T5a shows that X(N) still rises at N = 8.

## 5. Decisions

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D1 | The baseline is 16 ships, 107.76 lane-hours and 0.60 ships per hour. | F1.1, F1.2 | 0.67 ships per hour: it counts five ships whose first pass ran in wave 193. |
| D2 | The order is the semaphore, the merge path, verify once, convergence, then width. | F5.1, F2.2, F3.1, F4.1 | Width first: it multiplies a W of 6.7 and breaks the host (P5.1). |
| D3 | Design A is the plan. | Section 4 | B, C and D: their scores are 19, 14 and 21 against 33. |
| D4 | The landing queue is deterministic code. No LLM acts as integrator. | P2.11 | An integrator agent: it "created more bottlenecks than it solved". |
| D5 | The first enforced merge mode is batch-and-promote through the shadow integration stage. | F2.5, P2.5, P2.10 | A speculative train first: at p_int of 0.3 it keeps about 5.7 verify slots busy, and the host cannot run them beside the lanes. |
| D6 | The composed verify runs the full required set. It takes a cached result only when the Go key proves that the inputs are unchanged. A `-count=1` full run stays at each boundary. | F3.2, P3.1, P3.2 | Verify less: a stale pass costs hours of LLM work. |
| D7 | Test selection runs only at the build and audit tiers. | P3.6, P3.7 | Selection in the composed verify: Meta misses about 0.1% of faulty changes. |
| D8 | The semaphore is FIFO and never bypasses itself on a timeout. | F5.1, P3.9 | The 15-minute bound with a bypass: 13 bypasses let runs go unserialized. |
| D9 | The spend limit enforces only after shadow evidence. A stopped cycle defers and re-plans with a summary. A repair round carries the prior diff. | F4.3, P4.4, P4.6 | Enforce now: the shadow stopped 2707 and 2709, and both shipped. |
| D10 | Width grows one slot at a time while the USL curve rises. Linux runners and a seat plan come before slot 6. | F5.2, F5.3, P5.2 | Jump to 10 slots: α of 0.1 can never give 10x. |
| D11 | Throughput reports exclude main-red parks and show size-weighted throughput beside ships per hour. | F1.5, P4.2 | Raw lane time: wave 193 looks 1.7x worse than its work. |
| D12 | Each mode is a value in `.evolve/policy.json`. The plan adds no feature flag and no environment control value. The content hash of T3a is a test input, not a control value. The gate computes it from the files that the tests read. A test helper reads it only so that the Go key covers those files, and it selects no behavior. | The rule of the project | A flag per component. |

### The measurement before each decision

Each decision waits on a measurement that the pipeline does not take today. T0 builds the instruments.

| Decision | Measure first | Instrument | Decision rule |
|---|---|---|---|
| Size the semaphore (T1) | CPU-seconds and peak RSS per floor, audit tier and scan; a load-average series | `testrusage` through `TEST_RUSAGE=1` (`go/Makefile:131-134`) | Tokens equal cores minus agent headroom. Enforce when p90 floor time does not rise in shadow. |
| Choose the merge mode (T2) | p_int; T; the share of lane pairs with disjoint reverse-dependency footprints; the flake rate of each package; the acquisition of the ship window | The shadow integration stage, batch cap 1 to 4 | p_int ≤ 0.1: batch-and-promote. 0.1 to 0.3: batch with BatchStop now, speculative train after offload. ≥ 0.35: a prefix for each lane and smaller diffs. |
| Enable reuse and selection (T3) | The miss reason of each package (`GODEBUG=gocachetest=1`); `go test -json` timings of each package; package overlap across floor, audit and scan; stale passes against a `-count=1` run | The scoped-recheck shadow (package lists, no durations) | Enforce each tier after several waves with zero disagreement against the full run. |
| Set the convergence gates (T4) | The finding class of each audit FAIL; the first-round pass rate by files and lines; the repeat-solve rate; the cycles that the spend shadow stopped | `CYCLE_SPEND_LIMIT` shadow; the audit verdicts | Cap size where the first-round pass rate falls below the target. Use best-of-2 only where repeats solve. |
| Widen the pool (T5) | X(N) at N = 1 to 8 in six points; LLM burn per ship per family; admissible items per hour; idle slot-hours by cause; Linux-portable share | `LOOP_ORCH` live samples | Add one slot while X(N) rises and p90 floor time holds. |

## 6. Components

The winning design A has 15 components. Each one names the gap it closes, the files it touches on `origin/main`, its acceptance, its measurement before enforce and its rollback. A red test comes first. This plan describes each red test by its behavior. The builder names the test when it writes it.

### 6.1 The index

| Id | Component | Red test first (behavior) | Closes | Needs |
|---|---|---|---|---|
| T0 | The measurement base | A ship-window acquisition writes a signal with a start and an end time. | R1, R4 | none |
| T1 | The CPU-token semaphore | Two floors that ask for more tokens than the pool holds run in FIFO order, and none runs unserialized. | R3 | T0 |
| T2a | Skip the re-check on a byte-identical rebase | A lane that rebases to the same tree lands with no composed re-check and one scan. | R2 | T0 |
| T2b | Batch-and-promote | A batch of four verified changes moves main once. A failed batch halves and re-verifies. | R14 | T0, T1; Q1 met, with a gate on shadow evidence |
| T3a | Content-hash input and miss reasons | A change in a docs file outside the module root changes the test key. | R5 | T0 |
| T3b | Same-tree reuse across tiers | The audit tier takes the floor result for an unchanged tree. | R6 | T1, T3a |
| T3c | Test selection | The selected set of a change includes each package that imports a changed one and each package that reads a changed non-Go file. | R7 | T3b |
| T3d | Split of the hub package | A shard of `cmd/evolve` tests runs and caches apart from the other shards. | R6 | T3b |
| T4a | The pack inside the floor | A RED of the repo-contract pack shows in the build floor. | R8 | T1 |
| T4b | The spec gate and the size gate | A task with no interface text or with more than the file cap is split or sent back at triage. | R9 | T3c |
| T4c | The in-pane fast check | The builder runs the scoped, cached tests in seconds before the floor. | R9 | T3c |
| T4d | Repair with the prior diff and the spend gate | A repair round starts from the prior diff. The spend limit defers and re-plans. | R10 | T4b |
| T5a | Continuous admission | A lane that enqueues releases its slot. The pool does not drain at a boundary. | R11 | T2b |
| T5b | Linux runners for the portable packages | A package outside `go/.darwin-set` runs on a Linux runner with the same verdict. | R12 | T3b, Q2 |
| T5c | The slot ramp | A new slot opens only when the fitted curve of X(N) still rises. | R11, R12 | T5a, T5b, Q2 |

Each component maps to an inbox item that links this plan and names its red test. T2b and T5b follow the operator decisions of section 10.

### 6.2 The components

**T0. The measurement base.**

- *Gap:* F2.4, F3.6, F5.2. The pipeline has no signal for the ship window, no composed-verify time, no p_int, no per-package timing and no idle cause.
- *Files:* `go/internal/shipwindow/shipwindow.go`, `go/internal/phases/ship/shipwindow_lease.go`, `go/internal/integration/record.go`, `go/internal/lanetime/slots.go`, `go/internal/lanetime/idle.go`, `go/internal/orchestrator/idle_cause.go`, `go/cmd/testrusage/main.go`, `go/Makefile`.
- *Acceptance:* a wave record holds the acquisition time of each ship window and T of each composed verify. It holds the outcome of each composed tree (for p_int) and the CPU-seconds of each floor. The `GODEBUG=gocachetest=1` output is stored with each floor.
- *Measurement before enforce:* none. T0 is shadow by nature. It runs for at least two waves.
- *Rollback:* remove the new signals. No behavior depends on them.

**T1. The CPU-token semaphore.**

- *Gap:* F5.1. The 15-minute lock gives latency, and then a bypass that causes the overload.
- *Files:* `go/internal/verifylock/verifylock.go`, `go/internal/lanebudget/suiteslot.go`, `go/internal/hostpressure/decide.go`, `go/internal/orchestrator/host_pressure.go`, `go/internal/core/repo_contract_floor.go`, `go/Makefile`.
- *Acceptance:* a FIFO counting semaphore of about 12 of the 14 cores. Each floor runs with `GOMAXPROCS=k` and `-p k`. No run bypasses the semaphore on a timeout. Exclusive resources keep a per-resource lock.
- *Measurement before enforce:* shadow records the grant order and the wait of the semaphore. Enforce when p90 floor time does not rise.
- *Rollback:* set the mode in `.evolve/policy.json` back to the lock.

**T2a. Skip the re-check on a byte-identical rebase.**

- *Gap:* F2.2, F2.3. A byte-identical rebase triggers a 19 to 37 minute re-check and a second scan in a 60-minute lease.
- *Files:* `go/internal/core/identity_carry_forward.go`, `go/internal/core/composition_carryforward.go`, `go/internal/core/ship_recovery.go`, `go/internal/phases/ship/shipwindow_lease.go`, `go/internal/shipwindow/heartbeat.go`.
- *Acceptance:* a proven byte-identical carry routes to one scan and a push. Each of the 28 main-move failures of wave 194 then takes one scan, not a re-check and a scan.
- *Measurement before enforce:* shadow replays the 13 composed re-checks of wave 194 (ledger kind `composition-verdict`) and counts the cases where the tree is byte-identical. Enforce when the shadow agrees with the re-check on all of them.
- *Rollback:* the policy value returns to the full re-check.

**T2b. Batch-and-promote through the integration stage.**

- *Gap:* F2.1, F2.2. Rebase-and-retest costs N(N+1)/2 verifies for N lanes, and the window lands at most 5.1 ships per hour.
- *Files:* `go/internal/integration/cap.go`, `go/internal/integration/train.go`, `go/internal/integration/batchtest.go`, `go/internal/integration/lanebatcher.go`, `go/internal/integration/driver.go`, `go/internal/integration/enforce_actor.go`, `go/internal/integration/shadow_actor.go`, `go/internal/integration/rollout.go`, `go/internal/mergewindow/mergewindow.go`.
- *Acceptance:* three additions to the stage. BatchStop tests sub-batches of 4 or fewer one change at a time. A separate bisection budget is twice the main testing concurrency (P2.8). Flake tolerance is three consecutive failures (P2.9). A lane releases its slot when it enqueues. Main moves only by promoting a verified prefix.
- *Measurement before enforce:* shadow for several waves, with p_int, T and the flake rate from T0. The decision rule is in section 5. This component waits on Q1.
- *Rollback:* the rollout mode returns to shadow. The boundary-only landing rule stays in force until T2b enforces on a verified green shadow record (Q1).

**T3a. The content-hash input and the miss reasons.**

- *Gap:* F3.2, F3.7. Files outside the module root are not in the test key.
- *Files:* `go/Makefile`, `go/internal/phases/ship/scanshadow.go`, `go/internal/phases/ship/scanshadow_tree.go`, `go/internal/ciparity/composedgates.go`.
- *Acceptance:* the gate computes a content hash of the docs tree and passes it as an environment value that a test helper reads. The value is a test input, not a control value (D12). The miss reason of each package is stored (T0).
- *Measurement before enforce:* the hit rate of the shadow cache, with the reasons of the misses. Today 31 of 4,052 results are hits, 0.77%, and 2.2% of the results are cacheable at all. The target is a hit rate well above both.
- *Rollback:* remove the helper read. Tests return to `-count=1`.

**T3b. Same-tree reuse across tiers.**

- *Gap:* F3.1, F3.4. Each landed change is verified at least four times on nearly the same tree.
- *Files:* `go/internal/ciparity/gatesteps.go`, `go/internal/ciparity/composedgates.go`, `go/internal/phases/ship/scanshadow_enforce.go`, `go/internal/core/repo_contract_floor.go`, `go/Makefile`.
- *Acceptance:* the tiers use the same flags, because `-race`, `-tags` and `-cover` change the binary. They share one host GOCACHE with `-trimpath`. A tier that re-tests an unchanged tree has no `-count=1`. A `-count=1` full run stays at each boundary.
- *Measurement before enforce:* stale passes against a `-count=1` run, for several waves, with zero disagreement.
- *Rollback:* restore `-count=1` in the tier.

**T3c. Test selection.**

- *Gap:* F3.5. The scoped-recheck shadow listed 26 packages against 83 in the scan and has no durations.
- *Files:* `go/internal/changedpkgs/gatescope.go`, `go/internal/changedpkgs/importerclosure.go`, `go/internal/scopedset/scopedset.go`, `go/internal/scopedelta/scopedelta.go`.
- *Acceptance:* a declared map from packages to the non-Go files they read, so that no package stays "affected" by default. Selection runs at the build and audit tiers only (D7).
- *Measurement before enforce:* per-package `go test -json` timings and the disagreement count against the full run, for several waves.
- *Rollback:* the tier runs the full set.

**T3d. The split of the hub package.**

- *Gap:* F3.6. `cmd/evolve` ran 961.282 s on one CI job. No `-p` value brings a run below its slowest package.
- *Files:* `go/cmd/evolve/`, `go/.cover-split`, `go/internal/coversplit/coversplit.go`, `go/Makefile`.
- *Acceptance:* compile once with `go test -c`, then run `-run` shards that stay cacheable. The host-side duration of `cmd/evolve` is measured first (T0).
- *Measurement before enforce:* the measured host duration. If `cmd/evolve` is not the slowest package, drop this component.
- *Rollback:* restore the single package run.

**T4a. The pack inside the floor.**

- *Gap:* F3.3. The pack missed its deadline 86 times and ship ran it again. Cycles 2710 and 2721 failed at ship on a RED that build did not show.
- *Files:* `go/internal/core/repo_contract_floor.go`, `go/internal/phases/ship/repocontract.go`, `go/internal/phases/ship/scanshadow.go`.
- *Acceptance:* the pack finishes inside the floor through the semaphore (T1) and the reuse (T3b). A RED shows at build.
- *Measurement before enforce:* the count of deadline misses per wave falls from 77. That is the count in cycles 2687 to 2721, and the whole log has 86 (F3.3).
- *Rollback:* restore the 2-minute deadline and the second run at ship.

**T4b. The spec gate and the size gate.**

- *Gap:* F4.1, F4.2, F4.4. 70% of build model time is repeat calls.
- *Files:* `go/internal/phases/triage/`, `go/internal/phases/buildplanner/`, `go/internal/cyclespend/limits.go`.
- *Acceptance:* triage checks that the item has its requirements and its interface (P4.1). It splits work that touches more than about three files (P4.2). The cap is re-measured against the own pass rates of the pipeline (P4.9).
- *Measurement before enforce:* the finding class of each audit FAIL and the first-round pass rate by size (T0). Cap the size where the rate falls below the target.
- *Rollback:* the gate returns to shadow.

**T4c. The in-pane fast check.**

- *Gap:* F4.1. The builder converges only after the floor, which takes 18.8 minutes at the median.
- *Files:* `go/internal/phases/build/`, `go/internal/changedpkgs/gatescope.go`, `go/internal/verifylock/verifylock.go`.
- *Acceptance:* a command in the pane runs the scoped, cached tests in seconds (P4.3) and holds no host lock for long.
- *Measurement before enforce:* the count of in-pane lock timeouts (29 today) and the repeat build calls.
- *Rollback:* remove the command from the pane brief.

**T4d. Repair with the prior diff and the spend gate.**

- *Gap:* F4.3. A cold restart loses work. The shadow spend limit stopped two cycles that then shipped.
- *Files:* `go/internal/continuation/`, `go/internal/attemptpostmortem/`, `go/internal/cyclespend/limits.go`, `go/internal/cyclespend/verdict.go`.
- *Acceptance:* a repair round starts from the prior diff as an overlay (P4.6). The spend limit defers and re-plans with a summary, and never cold-restarts.
- *Measurement before enforce:* the shadow shows that the cycles that the limit stops do not ship.
- *Rollback:* the limit returns to shadow.

**T5a. Continuous admission.**

- *Gap:* F5.2. The pool drains around a boundary and runs its last five hours at one or two lanes.
- *Files:* `go/internal/loopwave/admission.go`, `go/internal/orchestrator/pool.go`, `go/internal/admission/admission.go`, `go/internal/mergewindow/earlyboundary.go`.
- *Acceptance:* new items start while others land. The pool has no global quiet point. U rises from 0.80 toward 0.90.
- *Measurement before enforce:* idle slot-hours by cause (T0).
- *Rollback:* restore the boundary drain. This component waits on T2b.

**T5b. Linux runners for the portable packages.**

- *Gap:* F1.7, F5.3. The Mac cannot carry the test load at 6 ships per hour: about 29 cores are needed against 14.
- *Files:* `go/.darwin-set`, `go/internal/ciparity/darwin_set.go`, `.github/workflows/ci.yml`, `.github/workflows/required.yml`, `go/internal/fleetbudget/`.
- *Acceptance:* each package outside the darwin set runs on a Linux runner with the same verdict. A remote cache restores through `GOCACHEPROG` (P3.4). Darwin-specific packages stay on the Mac (P5.4).
- *Measurement before enforce:* the share of Linux-portable packages, and the verdict agreement with the Mac run. This component waits on Q2.
- *Rollback:* route the packages back to the Mac.

**T5c. The slot ramp.**

- *Gap:* F5.3, P5.2. A blind slot count meets the USL ceiling and the quota ceiling.
- *Files:* `go/internal/lanetime/slots.go`, `go/internal/orchestrator/pool.go`, `go/internal/quotastate/`, `go/internal/budgethistory/`, `.evolve/policy.json`.
- *Acceptance:* a slot opens only when a fitted X(N) curve still rises and p90 floor time holds. The burn of each family per ship is known.
- *Measurement before enforce:* X(N) at N = 1 to 8 with at least six points. The decision rule is in section 5.
- *Rollback:* lower the slot count in `.evolve/policy.json`.

## 7. Order

1. **T0.** Each later rule needs a number from T0. It carries no risk.
2. **T1.** It is cheap and deterministic. It ends the in-pane stalls and makes run times stable enough to measure T, p_int and CPU per floor.
3. **T2a.** It removes the 37-minute re-check with no operator decision. It needs only T0.
4. **T3a.** The content hash is small and unlocks T3b. It can run beside T2a.
5. **T2b.** It is the largest certain bucket with zero model time. It is the only component that lifts the landing ceiling. It waits on Q1.
6. **T3b, T3c, T3d.** The queue of T2b needs a cheap verify. At 6 ships per hour, 0.8 verifies per ship and a 13-minute composed verify keep about one verify slot busy. A train at p_int of 0.3 with 25-minute verifies keeps about 5.7 busy.
7. **T4a to T4d.** A repeat round costs less once floors are cached and scoped. The in-pane check is a product of T3c.
8. **T5a, T5b, T5c.** Width multiplies the W that the first steps leave. It needs T2b (no quadratic rebase cost), T3 (less host demand) and Q2 (runners and quota before slot 6).

## 8. Verification

| Measure | Before (wave 194) | Target | Source of the after value |
|---|---|---|---|
| X, ships per hour in steady state | 0.60 | 6.0 (central 4.3); about 2.2 at 5 slots until Q2 returns | `evolve wave latency`, with parks excluded (D11) |
| W, lane-hours per ship | 6.7 | 2.1 central, 1.5 for 10x at 9 lanes | `evolve wave latency` |
| Share of lane time in rounds after the first | 72.9% | under 30% | the span rebuild of F1.3 |
| Ship failures from a main move | 28 in 34 cycles | near 0 after T2b | the ship signals |
| Ship-window queue wait | 11.90 h | near 0 | the signal of T0 |
| Test hours | 59.1 h | about 30 h central | `evolve wave latency` |
| Uncacheable share of scan results | 97.8% | well below 50% (to be set by T3a data) | the scan shadow |
| Host lock wait | at least 15.8 h | 0 bypasses | `HOST_VERIFY_LOCK_WAIT` and the abnormal events |
| Utilization U | 0.80 | 0.90 | `LOOP_ORCH` samples |
| Idle slot-hours | 30.67 | under 15 (an assumption, not a source value) | `LOOP_ORCH` samples |
| First-round pass rate | not measured | set by T4b | the audit verdicts |
| Size-weighted throughput | not measured | not below the baseline in size-weighted terms | T0 |

Each component states its own proof in section 6. The proof of the goal is X over several waves. One wave is not enough, because wave 194 and wave 193 differ by 45.95 h of parks.

**What a test cannot prove.** A shadow run of a few waves shows no stale pass in that sample. It does not prove that the Go key sees subprocess reads, the clock or the network (P3.2). The `-count=1` run at each boundary is the backstop.

## 9. Risks

| Risk | Evidence | Control |
|---|---|---|
| A stale cached pass | The Go key ignores files outside the root, subprocess reads, the clock and the network (P3.1, P3.2). | The content-hash variable; the `GODEBUG` audit; a `-count=1` full run at each boundary; `testing/synctest` for time. |
| Selection misses a failure | Meta misses about 5% of single failures and about 0.1% of faulty changes (P3.7). `gta` misses `testdata` (P3.6). | Select at the build and audit tiers only. The composed verify runs the full set (D6, D7). |
| Batches stall at a high p_int | The break-even is near 0.38 (P2.5). Co-active conflict rates are 19.8 to 41.7% (P2.7). | A cap of 4, BatchStop, footprint partitions and a separate bisection budget. |
| A flaky RED ejects a good lane | 14 RED floor retakes and 2 flaky new tests in wave 194 (F3.1 source). 40% of Google culprit items had no culprit (P2.11). | Consecutive-failure tolerance, a rerun without the change, a quarantine. |
| Width raises contention | The USL ceiling is 1/α (P5.2). 20 locked agents ran like 2 to 3 (P2.11). | One slot at a time with a fitted curve. Queue at admission and do not refuse. |
| LLM quota exhaustion | About 6 times today's model concurrency at 10x. The weekly window was at 61% (F5.3). | The burn per ship for each family, cached repair rounds and a seat plan before slot 6 (Q2). |
| The spend cap kills a shippable cycle | 2707 and 2709 shipped after 1,149 and 1,063 lane-minutes (F4.3). Continuation beat restart in 216 of 224 settings (P4.4). | Enforce only on shadow evidence. Defer and re-plan. Never restart cold. |
| Ships shrink to hit the target | A size cap raises ships per hour by making ships smaller (P4.2). | Track size-weighted throughput beside ships per hour (D11). |
| The disk fills with a shared cache | Go trims after 5 days and has no size limit (P3.3). | A size-based prune that runs only when no floor is active. |
| The factors move together | If verify-once fails, the host has no headroom for width. The 2.6x low case is the realistic outcome if the cache fixes fail and quota binds (section 3). | Each step ends with a measurement. A step that misses its range stops the order and returns to the research. |
| A semaphore with a wrong token count idles or overloads the host | The load average reached 37.73 on 14 cores (F1.7). | Shadow first. The token count comes from the `testrusage` data of T0. |

## 10. Open questions

The operator decided both questions on 2026-11-30. Each decision blocks or gates a named component only. Everything else in section 6 can proceed.

**Q1. Retire the boundary-only landing rule?**

- *Question:* does the operator retire the rule that main moves only at a wave boundary? The replacement is continuous batch-and-promote through the shadow integration stage.
- *Why it is open:* the rule is an operator decision. The serialized window caps landing near 5 ships per hour (F2.2). A main that moves only to verified trees avoids main-red parks (F1.5).
- *Blocks:* T2b, T5a, and through them the width step.
- *Not blocked:* T0, T1, T2a, T3 and T4.
- *Recommendation:* run T2b in shadow for several waves first, and move it to enforce with the p_int and T data of T0 in hand.
- *Status:* decided on 2026-11-30. The operator approves continuous batch-and-promote, with a gate on shadow evidence. T2b runs in shadow first. It moves to enforce at a boundary only on a verified green shadow record. That record has p_int and T measured, and it meets the decision rule of section 5. The boundary-only landing rule holds for lane landings until T2b enforces, and then it ends.

**Q2. A spend and quota plan for Linux runners and more seats before slot 6?**

- *Question:* what spend does the operator approve for Linux runners, and how many more LLM seats before the sixth slot?
- *Why it is open:* the plan needs money and quota that the repository does not hold. At 0.84 runner-hours per ship, the list price gives about $0.70 per ship (P5.3, synthesis). The burn per ship for each family is not yet measured (F5.3).
- *Blocks:* T5b, T5c and any slot above 5.
- *Not blocked:* T0 to T5a.
- *Recommendation:* T0 measures the burn first. Ask Q2 again with that figure.
- *Status:* decided on 2026-11-30. The operator approves no new spend now. T0 to T4 come first. The spend question returns with the burn per ship of T0, the curve X(N) of T5a and the Linux-portable share. Until then, T5b, T5c and each slot above 5 stay blocked.

**Open assumptions that the plan does not hide.**

- p_int, T, the USL parameters α and β, and the burn of the quota per ship are unmeasured. T0 and T5c measure them.
- The ranges of the four factors come from the synthesized report, and the report marks them as estimates.
- The 211-package count and the 206 `exec.Command` test files come from the report and are not re-run here.
