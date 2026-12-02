# Throughput T2b: lanes land by batch-and-promote through the integration queue

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T2b, sections 5 to 8 (PR #1967, not yet on `main`) · research: `docs/research/pipeline-throughput-10x-2026-11.md` (PR #1967) · inbox item: `throughput-t2b-batch-and-promote`. The item is in the console queue, and §8 quotes its rows.
> ADR: none yet. The plan needs one before T2b enforces (slice S6).
>
> Local substrate: ADR-0177 `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, its spec `docs/architecture/local-first-integration.md` and its plan `docs/plans/local-first-integration-2026-12.md` (all three in the worktree `cl-local-first-integration`, not yet on `main`). Below, "LF spec" and "LF plan" name the last two.
>
> Parent design: [ADR-0147](adr/0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md), [integration-driver](integration-driver.md) and [integration-driver-enforce](integration-driver-enforce.md). Evidence rules: [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) and [shadow-stage-contract](shadow-stage-contract.md). Sibling spec: `docs/architecture/throughput-t0.md` in the T0 worktree (not yet on `main`).
>
> **Status:** proposed, revision 4 (2026-12-01). Revision 2 moves the verify onto the local floor of ADR-0177 and answers the 25 findings of the critic review (§14). Revision 3 answers the three HIGH findings of the second review (§14.2) and narrows the scores to a later slice, S4b. Revision 4 answers the two HIGH findings of the third review (§14.3) and moves the registry change of the first slice into slice S1b. This file has no code. Each new type, field, signal code, constant and policy key below is a design name.
>
> **Terms used throughout:**
>
> - **Member:** the write-once delivery record of one fleet lane in a pool wave record (`DeliverableRecord`).
> - **Queue:** the landing queue of one pool. It is the `Driver`, its stage actor and the decider of this spec.
> - **Integration main:** `refs/heads/main` of the hub store `.repo.git` (ADR-0177 decision 1). GitHub main moves only at an official release.
> - **Verify:** one run of the `batch` profile of the local floor on one composed tree (ADR-0177 decisions 4 and 8). The run uses a detached checkout of the tip.
> - **Run record:** the result of one local floor run, with its run id, its times and its red tiers. It is part of the verdict record of its commit (`.evolve/local-ci/<sha>.json`, LF spec §6).
> - **Strong record:** a verdict record of the profile `batch`, `boundary` or `release`. The `boundary` profile is the `batch` profile plus more tiers, and `release` is `boundary` on the release commit (LF spec §5). A record of another profile, for example the record of a lane ship floor, counts as no record (BP9).
> - **Prefix P_k:** the base plus the first k members of a batch, composed in order. P_0 is the base.
> - **Main slot, bisection slot:** the budget of open verifies. The main slot verifies a new batch. A bisection slot verifies a probe or a rerun of a red batch.
> - **Red streak:** the count of consecutive red verifies of sets that hold a member, since the last green verify of a set that holds it.
> - **Merge mode:** `batch_bisect`, `batch_stop` or `per_lane`. The mode selects the split rule.
> - **p_int:** the share of decided members that the queue ejects on a red verify. A decided member is promoted or ejected on a green base.
> - **T:** the run time of one verify, from the start of its floor run to its run record. **Wait:** the time from the open of a verify to the start of its run.
> - **Shadow, enforce:** the values of `fleet.integration.stage`. At shadow, the queue decides and records, and each lane lands itself.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Options, scored](#4-options-scored)
5. [The design](#5-the-design)
6. [Shadow measurement and the enforce bar](#6-shadow-measurement-and-the-enforce-bar)
7. [Rollback](#7-rollback)
8. [Red-first acceptance tests](#8-red-first-acceptance-tests)
9. [Build slices](#9-build-slices)
10. [Requirements on the sibling components](#10-requirements-on-the-sibling-components)
11. [Guards](#11-guards)
12. [Limits](#12-limits)
13. [Open questions](#13-open-questions)
14. [Review record](#14-review-record)

## 1. Request

The inbox item gives the gap: "Rebase-and-retest costs N(N+1)/2 verifies for N lanes, and the ship window lands at most about 5.1 ships per hour."

The operator decided Q1 on 2026-11-30 (plan, section 10): "The operator approves continuous batch-and-promote, with a gate on shadow evidence. T2b runs in shadow first. It moves to enforce at a boundary only on a verified green shadow record." The brief of this component adds: "the train exists; design the continuous, lane-fed version and its shadow that measures p_int and the composed-verify time T."

The operator then ruled on 2026-11-30 that GitHub receives only official releases: "Only when official release" (ADR-0177, Context). So no PR, no branch push, no remote CI and no GitHub merge happens between releases. Revision 1 of this spec verified each batch with a GitHub PR. Revision 2 verifies each batch on the local floor, and promotes the integration main.

**Scope.** Q1 retires the boundary-only rule for lane landings only. Console units keep the boundary rule, and they land through the local landing of ADR-0177. The integration plan decided the same split for its Q4 (`docs/plans/wave-integration-2026-10.md:167`). We chose this reading because Q1 names lane landings, and no record moves console units.

## 2. Goals

| Goal | Measure | Before | Target |
|---|---|---|---|
| G1 | Moves of the integration main for lanes that are not a promotion of a verified prefix | not measured | 0 |
| G2 | Lane minutes after its delivery at enforce | each lane holds its slot through the ship window | 0 |
| G3 | Verify runs for each landed change | 1.6 extra verifies for each ship (research P2.10, wave 194) | about 1 + 2·p_int + f for batches of one (f is the flake share), measured in shadow. Synthesis: a culprit alone needs two more red runs to reach a streak of 3, and a flake needs one rerun. |
| G4 | Ship failures from a move of `main` | 28 of 36 (research F2.1) | near 0 after enforce (plan, section 8) |
| G5 | p_int and T in shadow, from local run records | none (B4) | n ≥ 20 decided members over the counted pools (§6) |
| G6 | Moves of the integration main by the shadow queue | not applicable | 0 |
| G7 | Steps of a rollback | not applicable | one policy value at a boundary |
| G8 | `gh` calls, PRs and pushes to GitHub by the queue | each batch opens a PR (`go/internal/integration/ghci.go:133`) | 0 (ADR-0177 decision 2) |

G1, G6 and G8 are safety goals. They hold from the first slice that wires them. G3 and G4 are the gains. They show only after the flip.

## 3. The problem, with measured evidence

Each finding has a source. "Synthesis" marks our inference. The ids B1 to B14 do not clash with the research ids F and P. B6 and B7 measure GitHub CI, the verify of revision 1. They stay as the evidence of the cost that ADR-0177 removes.

**B1** 28 of 36 failed ship attempts came from a move of `main`. They took 22.38 h, or 20.8% of lane time (research F2.1).
*Implication:* most ship failures are integration artifacts, not defects.

**B2** The ship window has a 60-minute hard cap, and the final try that lands takes 11.8 minutes. The window lands at most about 5.1 ships per hour (research F2.2).
*Implication:* a lane-held landing path has a ceiling below the target of 6.0 ships per hour.

**B3** Rebase-and-retest grows as N(N+1)/2 verifies for N lanes. Wave 194 had 26 extra verifies for 16 ships (research P2.10).

**B4** The enforce gate of the stage counts textual composes only. On 2026-12-01, `evolve integration status --project-root <runtime>` printed `enforce ready: 3/2 clean shadow waves (pools 2686, 2701, 2722)`.

`ShadowActor.Flush` composes and runs no test (`go/internal/integration/shadow_actor.go:72-94`). The gate counts a pool as clean by `PoolVerdict` (`go/internal/integration/verdict.go:47-83`) and needs 2 (`go/internal/integration/rollout.go:13`).
*Implication:* the gate admits `enforce` today with no p_int and no T. That breaks the condition of Q1. The first slice closes this hole.

**B5** The three clean shadow pools hold 35 members: 29 `composed` and 6 `conflicted_base_ahead`. They flushed 26 batches, with a mean of 1.35 members. 23 of the 26 flushes had the trigger `max_age` (a read of `.evolve/waves/integration-<pool>.json` in the runtime, 2026-12-01).

| Pool | Wave | Members | Composed | Conflicted, base ahead | Batches | Sizes | Flush triggers |
|---|---|---|---|---|---|---|---|
| 2686 | 194 | 14 | 12 | 2 | 9 | 1, 2, 1, 1, 1, 4, 1, 2, 1 | 7 `max_age`, 1 `cap_reached`, 1 `wave_end` |
| 2701 | 194 | 7 | 7 | 0 | 6 | 1, 1, 2, 1, 1, 1 | 6 `max_age`, 1 `wave_end` |
| 2722 | 195 | 14 | 10 | 4 | 11 | 1, 2, 1, 1, 1, 1, 2, 1, 1, 2, 1 | 10 `max_age`, 1 `wave_end` |

*Implication:* at the delivery rate of today, the 45-minute `max_age` (`go/internal/integration/cap.go:7`) adds wait and does not grow a batch. A continuous queue flushes when its main slot is free.

**B6** `gh run list --workflow required.yml --limit 100` on 2026-12-01 covers 2026-11-29T08:10Z to 2026-11-30T16:51Z. 72 runs took 10 minutes or more, so they ran the Go suites. Their median wall time is 28.9 minutes, the p90 is 37.7, and the range is 21.1 to 70.9.
*Implication:* this is the time of GitHub CI with its runner queue, not the T of `local`, which nobody has measured yet (LF spec §13). One main slot lands at most cap × 60 / T changes per hour (synthesis).

**B7** `main` is often red. In the same window, 12 of 18 push runs of `main` failed. The enforce merger has no base hold: `enforceMerger` sets only `CI` and `Main` (`go/cmd/evolve/cmd_integration_batch.go:55-59`). The console train sets one (`go/internal/integration/train.go:305`).
*Implication:* on a red base each batch is red, so with no base check the queue ejects innocent lanes. At `local`, the state of a base comes from its verdict record (ADR-0177 decisions 11 and 12).

**B8** `Merger.Land` reruns each red at once (`go/internal/integration/batchpr.go:209-216`), then halves and lands each half in turn (`batchpr.go:238-249`). When the first half is green, the second half composes onto it and verifies the whole red tree again. For a batch of 4 with one culprit last, this costs 8 runs in sequence. Synthesis, from a trace of the code. The local landing keeps this split and rerun (LF plan D8).
*Implication:* the rerun of each red and the sequential split are the cost to remove.

**B9** `Merger.Land` blocks on `CI.Watch`. The loop gives the driver 60 seconds to end a wave (`go/cmd/evolve/cmd_loop_driver.go:20`). `LocalCI.Watch` blocks too: it runs the `batch` profile in a detached checkout (LF spec §4).

A step that fails writes a `DriverFailure` (`go/internal/integration/driver.go:563-578`). A failure makes the pool `not clean` (`verdict.go:73-75`). `EnforceActor.WaveEnd` writes a failure for each `pending` member (`go/internal/integration/enforce_actor.go:232-238`).
*Implication:* a blocked verify at the wave end breaks the evidence. A continuous queue needs verifies that do not block, with their state in the record.

**B10** The driver reads the stage at each step (`driver.go:132-150`). `load` writes `rec.Stage` from the live policy at each load, also when the record exists (`driver.go:257-258`). So a driver restart in the middle of a pool writes the stage again. Each lane reads the live stage from the policy when it starts (`go/cmd/evolve/cmd_cycle_integration.go:15-31`).
*Implication:* a stage change in the middle of a pool makes the queue and the lanes disagree. The stage is pinned for each pool, for the queue and for the lanes.

**B11** The stage has no BatchStop, no bisection budget and no count of consecutive failures. `cap.go` holds the batch cap only (`cap.go:3-8`). `HalveCap` and `GrowCap` have no production caller (`grep` of `go/`, 2026-12-01).

**B12** The T0 spec estimates the red share of composed verifies in wave 194 as 4 / 17, about 0.235 (T0 spec, F6). T0 defines its value for each verify, red over green plus red (T0 spec, D7). The plan defines p_int for each change: "the probability that a change that is green on its own base fails on the composed tree" (plan, terms).
*Implication:* the two values differ in unit, so this spec gives them two names (§6, R-T0.2). The early estimate falls in the band of `batch_stop`. Its n is small, and it has no attribution and no flake check.

**B13** ADR-0177 makes `refs/heads/main` of `.repo.git` the integration main (decision 1). A landing verifies on the local floor and fast-forwards the integration main (decision 4). The train gets the local adapters `LocalMain` and `LocalCI` (decision 6). Lane landings follow the shadow rule of T2b (decision 18), and the LF spec maps T2b onto the local landing (LF spec §11).
*Implication:* T2b verifies with `LocalCI` and promotes with `LocalMain`. The queue makes no `gh` call and no push.

**B14** A local verify runs on the shared host. The host has 14 cores (LF plan F2.14). The verdict record is one file for each commit, `.evolve/local-ci/<sha>.json` (LF spec §6). The batch profile runs no Go test on Linux (ADR-0177 decisions 9 and 10).
*Implication:* each verify takes CPU from the lanes and needs host tokens, and a rerun of one tree needs its own run id. A Linux-only red shows first at the release PR.

## 4. Options, scored

| Option | What it does |
|---|---|
| O1. Extend `Merger.Land` in place | Add the red streak, the split rules and concurrent probes inside the blocking `Land`. Shadow runs `Merger` with fake ports. |
| O2. A persisted queue with one decider | A pure decider in its own package. Verifies start on the local floor and do not block. The queue state lives in the chained wave record. Shadow and enforce call the same decider. |
| O3. The merge queue of GitHub | Each lane opens a PR. The `merge_group` event of GitHub batches and builds the PRs. |
| O4. A speculative train | Verify each next prefix in parallel before the earlier one is green. |

Each score is from 1 (bad) to 5 (good). The scores are our judgment. The reasons are below the table. Revision 2 scores C4 again, because a local verify takes host CPU.

| Criterion | O1 | O2 | O3 | O4 |
|---|---|---|---|---|
| C1 Meets the acceptance rows (BatchStop, budget, tolerance, prefix, slot) | 4 | 5 | 2 | 3 |
| C2 Survives the wave end and a restart (B9) | 1 | 5 | 4 | 3 |
| C3 Shadow runs the decision of enforce (S2 of ADR-0167) | 3 | 5 | 1 | 3 |
| C4 Host CPU on the Mac | 3 | 3 | 5 | 1 |
| C5 Size of change and time to the first evidence | 4 | 3 | 2 | 2 |
| C6 Reuse of built parts | 5 | 4 | 1 | 3 |
| C7 Reversibility | 5 | 5 | 3 | 4 |
| **Total** | **25** | **30** | **18** | **19** |

**Why each score.**

- **O1.** It reuses the most code. But a blocking `Land` cannot end inside the 60 seconds of the wave end, so each open verify becomes a failure (B9).
- **O2.** The record holds each open verify, so a wave end or a restart reads it back. One decider serves both stages. The cost is a new package and a reactor in the driver.
- **O3.** ADR-0177 now rules it out: it needs a PR for each lane, a GitHub write between releases. It also has no shadow, and no streak or BatchStop that we control. ADR-0147 rejected it before.
- **O4.** Plan decision D5 puts it after offload. At p_int 0.3 it keeps about 5.7 verify slots busy (plan, section 7), and the host cannot run them beside the lanes.

**Why O2 wins.** It is the only option that keeps the evidence intact across a 60-second wave end with a verify that lasts T. It is also the only one where shadow runs the exact decision of enforce, which the shadow contract requires (rule S2).

**What changes our mind.** Shadow can show the main slot busy over 80% of the wave time at p_int ≤ 0.1. Then we add a second main slot (a bounded step of O4). That needs a review of plan D5 and of the host tokens of T1.

## 5. The design

### 5.1 Overview

A lane at enforce writes its write-once record and stops before the integration main (`go/internal/phases/ship/deliverable.go:79-85`). Its cycle ends, so its slot is free. The driver admits the member into the pool record. On each tick, the decider reads the record and returns actions. Ports carry out the actions: start a verify, promote a prefix, eject a member or hold.

```mermaid
flowchart TD
  L["lane ship at enforce: write-once record, stop before main"] --> R[("pool wave record: members, verifies, streaks")]
  R --> D{"decider: landqueue.Decide"}
  D -->|"main slot free"| MV["start a main verify of P_n"]
  D -->|"red verify on a green base H"| BV["start a probe or a rerun, cut from H, two bisection slots"]
  D -->|"green verify and head equals its base"| P["LocalMain.FastForward: merge --ff-only in the plane"]
  D -->|"red streak 3 and sole suspect"| E["eject: brief and requeue"]
  D -->|"base not green, or the stop holds"| H["hold: SHIP_INTEGRATION_BATCH_HELD"]
  MV --> TK["T1 semaphore: CPU tokens"]
  BV --> TK
  TK --> F[("local floor, batch profile, detached checkout of the tip")]
  F -->|"run record, read on a later tick"| R
```

### 5.2 Data

The queue state lives in the pool wave record, which the chain seals (H6.0 of [integration-driver-enforce](integration-driver-enforce.md) §12). The state types live in the leaf package `landqueue`, and `WaveRecord` embeds them (BP2). The shapes below are design names.

```go
package landqueue

type Verify struct {
    ID             string    // "b3" for a main verify, "b3-v2" for the second probe or rerun of batch 3
    Role           string    // main, probe, rerun, base (BP9)
    Base           string    // the base H that the bisection is anchored to (BP14)
    Members        []int     // cycles, in delivery order
    Tip            string
    Tree           string    // the tree id of Tip; the flake count keys on it
    Ref            string    // the local ref under refs/evolve/batch/ that keeps Tip reachable
    RunID          string    // the one local floor run that this verify reads (BP10)
    DeciderVersion string    // stageevidence.DecisionVersion of the decider (§6, item 2)
    OpenedAt       time.Time
    StartedAt      time.Time // the run got its CPU tokens
    EndedAt        time.Time
    Outcome        string    // open, green, red, main_red, host_failure, unfinished, carried
    Promoted       bool
    WindowBusyAt   time.Time // the first tick where the ship window was busy at the promotion (BP23)
    Gates          []string  // the red tiers and packages of the run
}

type State struct {
    Verifies   []Verify
    Streaks    map[int]int // the red streak of each member
    ShadowHead string
}

// integration.WaveRecord gains: Queue landqueue.State; MergeMode string
// integration.MemberState gains: Score string (correct, false_ejection, escape, unscored; BP21)
// the member status list gains: unverified (BP15)
```

The fields extend `MemberState` and `WaveRecord` (`go/internal/integration/waverecord.go:35-40`, `waverecord.go:64-76`) and the status list (`waverecord.go:31-33`). `Validate` refuses an unknown role, outcome or score, and a verify member that is not in `Members`.

### 5.3 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| BP1 | The queue is the `Driver`, its stage actor and a pure decider. No LLM reads or writes the queue state (plan D4). | P2.11 | An integrator agent: it "created more bottlenecks than it solved". |
| BP2 | The decider is `Decide(state, now) []Action` in a new package `go/internal/integration/landqueue`. The package imports no package of this module. Slice S1 creates it with the state types of §5.2, and `WaveRecord` embeds them. | Shadow contract E4: a decider in its own package keeps a small closure, so its version resets only when it changes ([shadow-stage-contract](shadow-stage-contract.md) §4.3) | The decider in `integration`: each change to the package resets the evidence count. The state types in `waverecord.go`: `landqueue` cannot import them, so the state gets a second type and a mapping. |
| BP3 | The queue state lives in the chained wave record (§5.2). The signals are a projection of the same values. | B9, ADR-0167 E1 | State in memory: a wave end or a restart loses it. State in the signals only: they are not chained, so the gate cannot trust them. |
| BP4 | A lane at enforce enqueues by its delivery and ends its cycle. The slot is free at delivery. The release of the slot needs no new code: a pin test (AT8) guards it. The ship window needs new code (BP23). | `deliverable.go:79-85` | A lane that waits for its landing: it holds a slot for T or more. |
| BP5 | The flush is continuous. `DecideFlush` gets the trigger `slot_free`: when the main slot is free, it flushes the first `cap` members in order and holds the rest. A risky member still flushes alone. | B5, `go/internal/integration/flush.go:49-97` | `max_age` of 45 minutes: it adds wait at today's rate. `cap_reached` today flushes the whole pending list (`flush.go:76-80`), so a batch can pass the cap. |
| BP6 | A verify runs the `batch` profile of the local floor through `LocalCI` (LF plan D6). The run uses a detached checkout of the tip, as `l2Checkout` does (`go/cmd/evolve/cmd_integration_l2.go:91-110`). The checkout holds exactly P_k, so the verify tests the composed tree and nothing else. It runs the full profile, with no test selection (plan D6, D7). | B13, ADR-0177 decisions 2, 4 and 8 | A GitHub PR verify (revision 1): ADR-0177 forbids it between releases. It also tests the merge of the PR with GitHub main, not P_k. The PR base is `main` (`ghci.go:133`), and the checkout step sets no ref (`.github/workflows/go.yml:25-27`). So a `pull_request` run checks out `refs/pull/N/merge` ([GitHub: events that trigger workflows](https://docs.github.com/en/actions/writing-workflows/choosing-when-your-workflow-runs/events-that-trigger-workflows#pull_request)). The host batch test: it selects packages through `AffectedSet` (`go/internal/integration/batchtest.go:67-73`). |
| BP7 | A verify does not block. The queue starts its run (`LocalCI.Start`, R-LF.1) and reads its run record on a later tick (`LocalCI.Peek`). The read is a local file read and makes no network call. T is `EndedAt` − `StartedAt`, and the wait is `StartedAt` − `OpenedAt`. Both come from the times of the run, so the tick of 5 s (`cmd_loop_driver.go:21`) adds no error. | B9, B14 | A blocking `Watch`: it holds the driver for T. A poll with a rate limit: the read costs no API call at `local`, so a limit adds delay for no gain. |
| BP8 | Each verify has its own local ref under `refs/evolve/batch/` (LF spec §4) and its own run id. Probe and rerun refs carry the suffix `-v<k>`. | B14 | One ref for each batch, as today: a probe or a rerun moves the ref of a verify while its run reads it. |
| BP9 | A red verify counts against members only when the base has a green strong record, direct or inherited (LF plan D16). The main-red stop must not hold either. The reactor asks the stop through a `Hold` port that calls `StopHold.Red` (`go/internal/selfheal/main_red_hold.go:35-42`), the call that `StopGate.CI` makes today (`go/internal/integration/stopgate.go:18-29`). A base with no strong record or with a live run holds the count. With no live run, the queue opens one `base` verify in the main slot, as `MainCI` does for the console landing (LF spec §4). A red base, or a stop that holds, gives the outcome `main_red`, which counts for no member and holds new main verifies. | B7, ADR-0177 decision 11, T0 spec D7. The lane ship floor tests the importer closure of the changed packages, not the full `batch` profile (`go/internal/phases/ship/repocontract_importers.go:34-43`). `VerdictRecord.sound` does not check the profile (LF `go/internal/integration/localci.go:116-121`). So a base that is green under a lane floor can be red under `batch`. | No check: on a red base, each batch is red and innocent lanes go back. A record of any profile: the same hazard, from a base that only a lane floor saw. A check of the GitHub run of the base: GitHub main is the release mirror at `local` (LF spec §6). The stop check inside the pure decider: the decider then reads a file and stops being pure. |
| BP10 | `FlakeTolerance = 3` (plan P2.9), and each verify reads only its own run, by `RunID`. A rerun is a new verify with its own run of the red tiers of the same tree (`LocalCI.Rerun`, LF plan D8). A green verify of a set resets the streak of each member. A red verify on a green base adds 1. The queue ejects a member only when it is the sole suspect and its streak is 3 or more. The flake count keys on `Tree`: a tree with a red run and a later green run. | P2.9, B8, B14 | A read of every run of one commit, as `GhCI.tipVerdict` does (`ghci.go:185-212`): one red run makes each later read red. A green rerun then never resets a streak. One rerun for each red, as today: it gives no count for each member. |
| BP11 | Budgets: `MainVerifySlots = 1` and `BisectVerifySlots = 2 × MainVerifySlots` for each pool (plan P2.8). Probes and reruns take only bisection slots. A main verify takes only the main slot, so new batches flush while a bisection runs. Each open verify waits for its CPU tokens from the T1 semaphore before its run starts (R-T1.1). The slots limit the open verifies, and the semaphore limits the runs on the host. | P2.8, B14 | A key for each budget: two homes for one rule. One shared budget: a bisection starves the main queue. A second cap for shadow only: shadow then decides differently from enforce (S2), and the T1 semaphore is already the one home of host capacity. |
| BP12 | The split rule follows `integration.merge_mode`: a Strategy with three values (§5.4). `StopSize = 4`. The key sits beside `integration.main_source` of ADR-0177 decision 3, outside the version subtree `fleet.integration.queue` (BP22). Pools of each mode count toward the bar: the mode changes the probes, not the members that turn a green prefix red. Synthesis. | Plan section 5 rule, P2.5. The decider version hashes one policy subtree (`go/internal/stageevidence/version.go:31-54`), and BP22 names it. | `fleet.integration.queue.merge_mode`: a move to the mode of the rule then changes the decider version and resets the evidence. The bar then needs two more pools, and that can loop between bands. A mode that the queue computes from the running p_int: the plan puts each mode in `.evolve/policy.json` (plan D12). |
| BP13 | The integration main moves only by `LocalMain.FastForward` to the tip of a green verify whose base equals the head. The compare of `Merger.fastForward` checks the head (`batchpr.go:227-236`), and the stop gate admits each move (`stopgate.go:36-50`). The move runs inside the ship window, so a lane and the queue never move the integration main together (LF spec §4). The promotion takes the window with a try that does not wait (BP23). One tick makes at most one promotion: the green with the earliest member in delivery order. A green verify on an old base is stale: its members go back to the head of the queue, in order, with no streak change. | Plan D6, G1; `merge --ff-only` in the plane (LF plan D5) | A promotion on an old base: it moves the integration main to a tree that no verify saw. Two promotions in one tick: the second base is no longer the head. |
| BP14 | A bisection is anchored to the base H of its red main verify. Each probe and rerun is cut from H. Greens and reds on H set lo and hi and the streaks, also after the head moves. A bisection promotes only at its end, only its longest green prefix, and only when H is still the head. Else the members of that prefix go back to the head of the queue, in order, with no streak change. | B8, BP11: a main verify can promote while a bisection runs, so the head moves under it | A new bisection on each move of the head: the head can move each T, so the bisection never ends. Probes cut from the new head: one attribution then mixes two bases. A dependency hold on `Deps` (revision 1): no producer sets `Deps`, because `shipIntegrationOf` sets only `Stage`, `Wave` and `Scope` (`cmd_cycle_integration.go:24`), so it guards nothing. |
| BP15 | The wave end does not drain the queue. At shadow, the driver makes one decide pass, then stops each open run (`LocalCI.Stop`, R-LF.1), marks each open verify `unfinished`, and writes no `DriverFailure`. Its members get the status `unverified`, as do the members behind a busy main slot and the members under a recorded hold (BP9). `PoolVerdict` accepts `unverified` at a shadow wave end in these three cases only, and n excludes them. At enforce, the next pool copies each open verify and the streaks into its own record at admit. The old pool marks them `carried`, and the run goes on. | B9, `verdict.go:37-45`, `verdict.go:70-72` | `drain` until the hold is empty (`driver.go:430-445`): with a busy slot it fails after `maxFlushPass`. A carry of pending members only, as `heldElsewhere` does (`driver.go:357-365`): the verify and the streaks stay in a sealed record that no later verdict reaches. A shadow run that goes on after the seal: its verdict cannot enter the sealed record, and it holds host tokens into the next wave. |
| BP16 | The driver pins the stage and the merge mode at the first load of the pool. It writes them into the pool record before the pool starts its first lane. A lane with `--pool` takes the stage from its pool record, not from the live policy. A change in the middle of a pool takes effect at the next pool, and the driver prints one WARN. | B10 | A read at each step, as today: the queue and the lanes disagree. A pin of the driver only: a lane that starts after the change reads the live policy (`cmd_cycle_integration.go:19`). Under a shadow pin, a lane that reads `enforce` stops before main, and nothing lands it. Under an enforce pin, a lane that reads `shadow` lands itself beside the queue. |
| BP17 | Shadow ports: `ShadowMain` reads and moves `rec.ShadowHead` and never moves the integration main. `LocalCI` runs the same `batch` profile as at enforce. Eject and promote emit signals only: no brief, no requeue, no inbox move. Each lane lands itself (`deliverable.go:76-78`), at `local` by `merge --ff-only` in the plane (LF plan S3). | Q1, G6 | Shadow by textual compose only, as today: it measures no p_int and no T (B4). |
| BP18 | The shadow base of a pool is the newest first-parent commit of the integration main with a green strong record (LF plan D16). The record can be direct or inherited, and the search goes at most `ShadowBaseDepth = 20` commits back. With none, the pool records `main_red` and measures nothing. At a boundary, a head with no record gets a `boundary` run of `evolve integration verify` (LF spec §6). So a pool that starts after a boundary normally has a base. | B7: 18 push runs of `main` in 32 hours, 12 red | The head of `main`, as today (`cmd_loop_driver.go:191-203`): on a red head, each sample of the pool is `main_red`. |
| BP19 | The console landing keeps `Merger.Land` with its local adapters (ADR-0177 decision 6) until slice S7. S7 makes `Merger.Land` a loop over the same decider and deletes the split and the rerun of `batchpr.go`. Until then the old split serves console units only, and the code is tagged for cleanup. | One home for each rule (hard rule) | Change the console landing in the first slices: it grows each change, and console units keep the boundary rule. |
| BP20 | Before a promotion, the reactor compares the patch ids of each member in the pool record with its record on disk. It uses `MemberKey`, as `noteRedelivered` does (`driver.go:322-333`). A member that differs is ejected with a brief that names the new patch ids, and the prefix does not promote. Slice S5. | No lane path checks this today. `enforceMerger` sets no `Heads` (`cmd_integration_batch.go:55-59`), and `EnforceActor` and `LaneBatcher` set none (`enforce_actor.go:68-113`, `lanebatcher.go:29-49`). Only `Train` wires it (`train.go:305`). | No check: a lane delivered again under new patches lands a tree that no verify saw. |
| BP21 | At the shadow wave end and before the seal, the driver writes a `Score` for each decided member against the landing of its lane. A **false ejection** is a shadow ejection of a member whose lane landed itself on a commit with a green strong record. That commit must hold each member of the green prefix P_lo. An **escape** is a shadow promotion whose lanes all landed, where the first commit that holds them all has a red strong record. The red must be on a key that the strong record of its parent does not hold. Other members are `correct`, or `unscored` when a lane has not landed or a strong record is absent (slice S4b, Q-f). | Shadow contract S4: a shadow decision is scored against the outcome. Plan acceptance A7. A lane floor does not run the full `batch` profile (BP9). So a correct ejection whose red test the lane floor skipped can score as false. | A score after the flip only: the bar then cannot see a false ejection before it costs a lane. No prefix condition: the real main can hold other predecessors than the shadow prefix. A correct ejection then counts as false. A record of any profile: see the reason column. |
| BP22 | The decider version hashes the closure `internal/integration/landqueue` and the policy subtree `fleet.integration.queue`. The seed row of `fleet.integration.stage` names this subtree in place of `subtreeOf(key)`. No key is in `fleet.integration.queue` today, so the version hashes `go.mod` and the closure. At enforce, `admitStage` counts only when the driver pins the stage of a new pool (BP16). A driver start inside a pool whose record pins `enforce` reads the pin and does not count again. Slice S1b names the subtree before slice S4, and slice S6 moves the count to the pin. | `subtreeOf` removes the last segment of the key (`go/internal/gateregistry/seed_stages.go:157-163`), so the row hashes `fleet.integration` (`seed_stages.go:149`). That object holds the leaf `stage` and the leaf `pull_ref_wait_s` (`go/internal/policy/fleet_integration.go:17-20`), and `DecisionVersion` hashes the whole object (`version.go:31-54`). The flip writes `stage: enforce`, so the version changes and each shadow verify reads as another version. `admitStage` runs in each step (`driver.go:198-200`, `rollout.go:125-141`), and the count is cached once for each driver (`rollout.go:143-152`). So the next driver start at enforce counts `0/2`, and `RolloutError` stops the driver. The shadow contract checks the version at the flip only (§6.1). | A special case for the leaf `stage` in `stageevidence`: a second rule for one key. A check of the digest of the flip record at enforce (C2): the flip verb does not exist yet (R-K5.1). A count at each driver start: a change of the closure in the middle of an enforce pool then stops the driver. The lanes that delivered then stay with no queue. |
| BP23 | At enforce, a lane does not take the ship window. `enterShipWindow` returns with no lease when `opts.deliverEnforced()` holds (`go/internal/phases/ship/deliverable.go:53-55`), because a delivery does not move the integration main. The promotion takes the window through a new `shipwindow.TryAcquire`. It makes one pass of `tryAcquire` with its own ticket and does not wait. If the window is busy, the promotion holds, the verify records `WindowBusyAt`, and the next tick tries again. Slice S5. | B2, B9. Today a lane verifies and delivers inside the window. `verifyAndLandInShipWindow` calls `enterShipWindow`, then `verifyAndLand`, then `land`, then `deliver` (`go/internal/phases/ship/native.go:279-284`, `shipwindow_lease.go:19-33`, `worktree_ship.go:72`, `landing_intent.go:36`). So each enforce lane holds the window for its verify, and the ceiling of B2 stays. `shipwindow.Acquire` waits in a FIFO queue until the lease is free (`go/internal/shipwindow/shipwindow.go:114-140`), so a promotion in a tick can wait for a whole lane verify. | The lane writes its record and then enters the window: no later step needs the window, so the lane waits for nothing. A blocking `Acquire` for the promotion: it can hold the driver past the 60 s of the wave end (B9). Leave the window to T5a: T5a is continuous admission of the pool (plan, T5a), and it does not change the window. |

### 5.4 The split rules

After a red main verify on a green base H, the suspect range is (lo, hi], with P_lo green and P_hi red, both on H. At first lo = 0 and hi = n. On each tick, the decider fills each free bisection slot with the first rule that applies. It never opens a verify of a tree that already has an open verify.

1. **Sole suspect.** If hi = lo + 1 and the streak of that member is below 3, rerun P_hi.
2. **First round.** If P_hi has one run only, rerun P_hi. This catches a flake in one round, as today's rerun does.
3. **Probe.**
   - `batch_bisect`: probe P_mid, with mid = ⌈(lo + hi) / 2⌉. A spare slot probes the midpoint of (mid, hi].
   - `batch_stop`: for n ≤ `StopSize`, probe P_lo+1, then P_lo+2, one member more each time. Above `StopSize`, halve as `batch_bisect` does. After an ejection of member k, the next probe is P_k−1 plus member k+1, not a new batch.
   - `per_lane`: the cap is 1, so each verify holds one member. Only rule 1 applies.

The decider applies the greens of a tick before the reds, so the outcome does not depend on the order of the verdicts. A bisection ends when a green P_hi clears a flake, or when the sole suspect reaches a streak of 3 and the queue ejects it. Then BP14 decides the promotion of its longest green prefix. Under `batch_bisect`, the members above an ejected member go back to the head of the queue.

**A worked example.** Pool 2686 flushed a batch of four: cycles 2694, 2696, 2697 and 2698 (B5). A round is one T. T at `local` is not measured (B6), so the table gives runs and rounds. The counts are synthesis, from the rules above and from a trace of `batchpr.go`.

| Case | Today's `Merger.Land` | `batch_bisect` | `batch_stop` |
|---|---|---|---|
| All four green | 1 run, 1 round | 1 run, 1 round | 1 run, 1 round |
| A flake in the first run | 2 runs, 2 rounds | 3 runs, 2 rounds | 3 runs, 2 rounds |
| 2698 is a culprit | 8 runs, 8 rounds | 5 runs, 3 rounds | 6 runs, 4 rounds |

For the culprit under `batch_bisect`: the main verify of P4 on H is red (each streak is 1). Round 1 reruns P4 (red, each streak 2) and probes P2 (green: 2694 and 2696 reset). Round 2 probes P3 (green: 2697 resets) and reruns P4 (red: 2698 reaches 3). 2698 is now the sole suspect with a streak of 3, so the queue ejects it. If H is still the head, the queue promotes P3. If the main slot moved the head meanwhile, 2694, 2696 and 2697 go back to the head of the queue, in order (BP14).

A rerun runs the red tier of its tree and each later tier, not the green tiers before it (LF `go/internal/integration/localci.go:83-96`, `:123-139`). So it costs less than a full run. `batch_stop` costs one run more here. It gains when a batch has two culprits: it finds both in one linear pass, with no new main verify. That is why the plan gives it the band of higher p_int.

### 5.5 Signals

| Code | Home | When | Fields |
|---|---|---|---|
| `HOST_COMPOSED_VERIFY` | `signalcenter` (T0 spec, D5) | Each verify with a known outcome | `site=integration`, `ms` (the run time T), `outcome` (`green`, `red`, `main_red`), `gates`; T2b adds `pool`, `batch`, `role`, `members`, `tip`, `base`, `run`, `wait_ms`, `shadow` |
| `SHIP_INTEGRATION_MERGED` | `integration` (exists, `go/internal/integration/brief.go:19`) | Each promotion. At shadow, with `shadow=true` and `would_tip` | `cycle`, `tip`, `verify`. The field `pr` is 0, because a verify at `local` has no PR. |
| `SHIP_INTEGRATION_EJECTED` | `integration` (exists, `brief.go:18`) | Each ejection. At shadow, no brief and no requeue | `cause=ci`, `red_streak`, `verifies` |
| `SHIP_INTEGRATION_FLUSHED` | `integration` (exists, `brief.go:21`) | Each main verify that opens | `trigger=slot_free`, `verify` |
| `SHIP_INTEGRATION_BATCH_HELD` | exists in `cmd/evolve` (`cmd_integration_batch.go:35`). Slice S3 moves the constant into `integration`, beside the codes of `brief.go`, so the console landing and the queue name one constant. | Once for each hold on a base that is not green, or on a stop that holds | `base`, `base_run`, `batch`, `prs` (exist, `cmd_integration_batch.go:181-187`); T2b adds `pool`, `reason`, `held_since` |

Each signal comes from the same write as its record entry, so the record stays the one home (BP3). Revision 1 proposed a new code `SHIP_INTEGRATION_HELD`. The existing code has the same meaning, "the batch is held: main is not green", so a second code adds a second name for one event.

### 5.6 Policy keys

| Key | Values | State |
|---|---|---|
| `fleet.integration.stage` | `shadow`, `enforce` | Exists (`go/internal/policy/fleet_integration.go:17-32`). The default is `shadow`. Pinned for each pool, for the queue and the lanes (BP16). |
| `integration.merge_mode` | `batch_bisect`, `batch_stop`, `per_lane` | New. The default is `batch_stop`, the band of B12. Pinned for each pool. It sits outside the version subtree `fleet.integration.queue` (BP12, BP22). The enforce bar checks it against the rule (§6). |
| `integration.main_source` | `github`, `local` | A design name of ADR-0177 decision 3. T2b verifies only at `local`. At `github`, the shadow actor composes as today, and its pools are not measured, so the bar cannot pass. |

`FlakeTolerance`, `StopSize`, `MainVerifySlots` and `BisectVerifySlots` are constants of `landqueue`. `ShadowBaseDepth` is a constant in `go/internal/integration/cap.go`. Each comes from a cited source, so a key adds a second home with no reason. The plan adds no feature flag and no environment control value (plan D12).

### 5.7 Failure modes

| Failure | What the queue does | Record |
|---|---|---|
| The run cannot start: the checkout fails or a toolchain is absent (a host failure, as `acsrunner.HostFailure` marks it, `cmd_integration_l2.go:78`) | No count for any member. Start the verify again once on the next tick. Then hold and write a `DriverFailure`. | The outcome is `host_failure`. The failure makes the pool `not clean`, because it is a fault of the host. |
| The run process ends with no run record: a kill or a host restart | No count. `Resume` finds no live process for the `RunID` and starts the verify again once. | The verify stays `open`. |
| The verify waits for CPU tokens | No action. | `StartedAt` − `OpenedAt` is the wait. |
| The integration main moves during a verify | A green verify is stale: its members go back to the head (BP13). A red verify still counts on its base H (BP14). | `Promoted` stays false. |
| The base is red, or the stop holds | Count for no member, and hold the new main verifies. Emit `SHIP_INTEGRATION_BATCH_HELD` once. The main-red stop owns the fix (ADR-0177 decision 11). | Outcome `main_red`. |
| The base has no strong record, or its run is live | Hold the count of the red verify until the base has a strong record. With no live run, open one `base` verify (BP9). Emit `SHIP_INTEGRATION_BATCH_HELD` once. | The verify stays `open`. |
| The ship window is busy at a promotion | Hold the promotion, and try again on the next tick (BP23). | `WindowBusyAt` on the green verify. |
| The wave ends with an open verify | Shadow: stop the run, `unfinished`, members `unverified`. Enforce: carry to the next pool (BP15). | No `DriverFailure`. |
| The driver restarts | `Resume` reads each open verify by its `RunID`. A live run stays open, and an ended run gives its verdict. A stale epoch stops the driver, as today (`driver.go:223-233`). | Unchanged. |
| The patch ids of a member differ from its record on disk | Eject the member, and do not promote the prefix (BP20, slice S5). | The member is `ejected`, with a brief. |
| A `boundary` profile run or the release PR is red on a tip that the queue promoted | Emit the rollback trigger of §7. The `batch` profile ran on darwin only, so a Linux-only red shows here first (ADR-0177 decision 10). | A signal, no revert. |

### 5.8 Files

| File | Change | Slice |
|---|---|---|
| `go/internal/integration/landqueue/` (new package) | The state types of §5.2 | S1 |
| | `Decide`, the three split strategies, the anchor, the four constants | S3 |
| `go/internal/integration/waverecord.go` | Embed `landqueue.State`; `MergeMode`; `Score`; the status `unverified`; validation | S1, S2, S4 |
| `go/internal/integration/verdict.go` | `unverified` is allowed at a shadow wave end in the three cases of BP15 | S2 |
| `go/internal/integration/measure.go` (new) | `PoolMeasure`: n, p_int, T, wait, flake share, scores, runs for each landed change | S1 |
| `go/internal/lanetime/` | The share function with the null rule, if T0 has not added it yet (R-T0.5) | S1 |
| `go/internal/integration/rollout.go` | The walk, the two parts of `Readiness` and the version port; then the mode item and the count at the pin (BP22) | S1, S6 |
| `go/cmd/evolve/cmd_integration_chain.go` | `readinessOf` gives the version port | S1 |
| `go/cmd/evolve/cmd_loop_batch.go` | The readiness port `newReadiness` beside `newChain` | S1 |
| `go/internal/gateregistry/seed_stages.go:91`, `go/internal/gateregistry/stage_conformance_test.go` | The closure `internal/integration/landqueue` and the subtree `fleet.integration.queue` for `fleet.integration.stage` (BP22); the field `subtree` of `stageSeed`; the subtree rule of the conformance test | S1b |
| `go/internal/phases/ship/shipwindow_lease.go` | `enterShipWindow` takes no lease at enforce (BP23) | S5 |
| `go/internal/shipwindow/shipwindow.go` | `TryAcquire`: one pass, no wait (BP23) | S5 |
| `go/cmd/evolve/cmd_integration_status.go`, `go/cmd/evolve/cmd_integration.go` | The measure line and the version port of `integrationEnv`; then the mode line | S1, S6 |
| `go/internal/integration/flush.go` | The trigger `slot_free`; the cap limits the size of a flush | S2 |
| `go/internal/integration/shadow_actor.go` | The verify ports, then the decider with the shadow ports, then the rollback ports | S2, S4, S5 |
| `go/internal/integration/driver.go` | The reactor on each tick; the wave end; the carry; the pin before the first lane | S2, S5, S6 |
| `go/internal/integration/compose.go`, `lanebatcher.go` | Refs with `-v<k>`; cut each probe from H | S4, S5 |
| `go/internal/integration/enforce_actor.go` | Lanes land through the decider; `WaveEnd` carries; `Resume` reads open verifies; the patch-id check | S5 |
| `go/cmd/evolve/cmd_loop_driver.go` | Wire the readiness port; then `LocalCI`, `LocalMain`, `Hold`, the host tokens and the shadow base | S1, S2, S5 |
| `go/cmd/evolve/cmd_cycle_integration.go` | The lane takes the pinned stage of its pool record | S6 |
| `go/internal/integration/brief.go`, `go/cmd/evolve/cmd_integration_batch.go` | The held code moves into `integration` | S3 |
| `go/internal/policy/` | `integration.merge_mode` | S6 |
| `go/internal/integration/batchpr.go`, `train.go` | `Merger.Land` loops over the decider; delete `split` and the rerun | S7 |
| `go/internal/integration/ghci.go` | No change. The queue makes no `gh` call. The release PR of ADR-0177 keeps this adapter (LF spec §7). | none |
| `go/internal/integration/batchtest.go` | No change. Its selected check can only eject; it never promotes. The local floor verdict promotes (BP6). | none |
| `go/internal/mergewindow/mergewindow.go` | No change. `Classify` sorts console PRs (`mergewindow.go:351-373`), and T2b does not move console units. | none |

The plan lists `mergewindow.go` and `batchtest.go` for T2b. We found no change that T2b needs in them, for the reasons in the table.

## 6. Shadow measurement and the enforce bar

**What shadow records.** From slice S2, each flushed batch of a pool gets a verify on the local floor. From slice S4, the decider runs with the shadow ports (BP17), so probes, reruns, promotions and ejections run as at enforce. The record holds each verify, so `PoolMeasure` gives these values for each pool:

| Measure | Definition |
|---|---|
| n | Members that the decider promoted or ejected on a green base, with a verify of the current decider version |
| p_int | Members ejected on a red verify, over n. One function computes the share and the null rule: with n = 0 the value is null, never 0 (T0 spec, D16; R-T0.5). |
| p_int interval | The Wilson score interval at 90%, printed beside p_int for the reader |
| T | p50 and p90 of `EndedAt` − `StartedAt` over the `green` and `red` verifies, from the run records |
| Wait | p50 and p90 of `StartedAt` − `OpenedAt`: the time that a verify waits for host tokens |
| Flake share f | Trees with a red run and a later green run, over the trees with a verdict |
| False ejections, escapes | The counts of the scores of BP21, with the count of `unscored` members beside them |
| Runs for each landed change | Verifies over promoted members (G3) |
| Hold time | The time with `main_red` or a base with no green strong record: the time that enforce holds |
| Landing ceiling | cap × 60 / T50 for a batch mode, 60 / T50 for `per_lane` |

Each lane still lands itself during shadow, by the per-lane path (`deliverable.go:76-78`). Console units keep the boundary rule of the local landing.

**The enforce bar.** The plan sets two full waves of verified green shadow, and this design keeps it. Q1 gives no reason to enforce at once, and p_int is unmeasured (B12). `admitStage` (`rollout.go:125-141`) admits `enforce` only when all of these hold. `RolloutCount.Count` (`rollout.go:71-101`) computes items 1 to 6:

1. **The walk.** The count walks the ended shadow pools from the newest back. A pool that is not clean or not chained stops the walk. A clean, chained pool with n = 0 is skipped, and an enforce pool is skipped as today (`rollout.go:83-85`). A pool with the verdict `no evidence` has no composed member (`verdict.go:79-80`), so it is skipped too. This is new behavior: today the count takes every clean, chained shadow pool, in no order (`rollout.go:71-101`).
   - The reasons: each pool that the walk does not count keeps the reason of its verdict. A pool with no such reason behind a stop gets the reason `behind pool N, which stops the walk`.
2. **The decider version.** A verify counts only when its `DeciderVersion` equals the current version (shadow contract E4). From slice S1b, the version is `DecisionVersion` (`go/internal/stageevidence/version.go:31-54`) of the closure `internal/integration/landqueue` and the policy subtree `fleet.integration.queue` (BP22). That subtree does not hold the leaf `stage`, so the flip does not change the version. Until S1b, the row has no closure and the subtree `fleet.integration` (`go/internal/gateregistry/seed_stages.go:91`, `:149`). The decider first runs in slice S4, after S1b, so the count is `0/2` until then.
   - The port: `RolloutCount` gets `Version func() (string, error)`. `Count` calls it once, and only when a pool holds a verify. A version error sets `Fault`, and the count is 0.
   - In production, `readinessOf` gives the version of the seed row of `fleet.integration.stage`, as `stageEvidenceSite.versionOf` does (`go/cmd/evolve/cmd_stage_chain.go:60-72`). Tests inject the version.
3. **The sample.** The walk collects at least two counted pools, and more until the counted pools hold n ≥ 20.
4. **The scores.** False ejections = 0 and escapes = 0 over the scored members of the counted pools. The source is rule S4 and the data `MaxFalseStops` and `MaxEscapes` of [shadow-stage-contract](shadow-stage-contract.md) §4.2. The item refuses when no member is scored. Only a strong record scores (BP21), and a shadow lane landing has none until slice S4b (R-LF.4, Q-f). So the flip needs S4b.
5. **The flakes.** f ≤ 0.2. Synthesis: with `FlakeTolerance = 3`, an innocent sole suspect is ejected only after three red runs of its sets. With independent runs that is f³ = 0.008 at f = 0.2. The rate of each package (R-T0.3) joins this item when T0 gives it.
6. **The mode.** The pinned merge mode equals the mode of the rule for the point value of p_int. The predicate refuses until slice S6 adds the key.

   | p_int | Mode |
   |---|---|
   | ≤ 0.1 | `batch_bisect` |
   | above 0.1 and below 0.35 | `batch_stop` |
   | 0.35 or more | `per_lane` |

   The plan leaves a gap from 0.3 to 0.35. This design gives the gap to `batch_stop`, because batching pays up to a failure rate near 0.38 (research P2.5).
7. **The ceiling.** The landing ceiling of the measure table is higher than the ships per hour of the same waves.
8. **The shadow wrote nothing.** No `SHIP_INTEGRATION_MERGED` with `shadow=true` moved the integration main. AT11 proves this.

Slice S1 builds items 1 to 6 in two parts of `Readiness`. The count is different from the admission:

- `Clean` holds the pools that items 1 to 3 count. `ReadyLine` prints them as `N/2`.
- `Bar` holds items 4, 5 and 6. Each item has its name, a pass flag and a reason: `no scored member`, `flake share unmeasured` or `flake share above 0.2`, and `no pinned merge mode`.
- `admitStage` admits only when `Clean` holds `RolloutNeed` pools or more, `Fault` is nil, and `Bar` holds each of the three items with a pass. So a zero-value `Readiness` refuses.

In S1, item 6 is a fixed refusal with its reason, and slice S6 replaces it. No pool counts before slice S4, and item 4 refuses until slice S4b.

**The flip.** Then the flip follows the shadow contract, with one change for this key:

1. An ADR that ends the boundary-only rule for lane landings is accepted. It records the answer to Q-a.
2. `evolve integration status` prints `enforce ready`. For this key, the bar of `RolloutCount` stands in for `evolve stage verify`. The wave records are chained under the key `integration.wave_record` (`go/cmd/evolve/cmd_integration_chain.go:16`). `evolve stage verify` reads the chain of the stage key (`go/internal/stageevidence/score.go:336-359`), so for this key it returns `ErrEmptyChain`. A second seal of the same records under the stage key gives two homes. The ADR of step 1 records this change to step 2 of [shadow-stage-contract](shadow-stage-contract.md) §6.1.
3. The verb `evolve stage flip` writes a verified flip record (C2) and sets `fleet.integration.stage` to `enforce` at a boundary. The verb does not exist yet: `evolve stage` has `verify`, `report` and `migrate` only (`go/cmd/evolve/cmd_stage.go:24-28`). Two inbox items own it (R-K5.1, R-K5.2).
4. The first enforce pool runs alone (H6.3).

**After the flip.** Each enforce pool reports the same measures. Wave 194 had 28 ship failures from a move of `main`, of 36. The same count after the flip is the proof of plan section 8, through the T0 signals.

## 7. Rollback

1. Run `evolve loop-stop --wait`. The lanes in flight finish, and the loop stops at the boundary.
2. Set `fleet.integration.stage` to `shadow` in `.evolve/policy.json`. The stage is pinned for each pool, so the next pool starts at shadow (BP16).
3. New code of slice S5: the next driver reads the last enforce pool at `Resume`. It stops each open run of that pool through `LocalCI.Stop`, which ends only the processes that the queue started. Then `dropPoolRefs` deletes the refs of that pool (`enforce_actor.go:247-257` deletes the refs of the pool that it gets).
4. New code of slice S5: the shadow actor holds a `Requeuer` (`enforce_actor.go:30-32`) and a `BriefStore` for this step only. Each carried member goes back to the queue with a brief that names the rollback.
5. The next lanes land themselves, at `local` by `merge --ff-only` in the plane (LF plan S3).

A rollback never moves the integration main back, and it never touches GitHub main. Each promoted prefix had a green verify of its own tree. A change of `integration.merge_mode` alone needs steps 1 and 2 only.

**Triggers.** Roll back when one of these shows in an enforce pool:

- a red `boundary` profile run or a red release PR on a tip that the queue promoted (§5.7);
- an ejected member whose change later lands with the same patch ids and keeps the integration main green;
- a p_int in the band of another mode for two pools in a row.

## 8. Red-first acceptance tests

The inbox item `throughput-t2b-batch-and-promote` (created 2026-11-30T15:48:11Z) is in the console queue, not in the repository. Its acceptance rows A1 to A11, quoted in short:

| Row | Quote |
|---|---|
| A1 | "a batch of four verified changes moves main once, and that a failed batch halves and re-verifies each half" |
| A2 | "BatchStop tests a sub-batch of 4 or fewer changes one change at a time" |
| A3 | "the bisection budget is separate from the main testing budget and is twice the main testing concurrency (P2.8)" |
| A4 | "the flake tolerance is three consecutive failures (P2.9)" |
| A5 | "a lane releases its slot when it enqueues its change" |
| A6 | "main moves only by the promotion of a verified prefix" and "the composed verify of a batch runs the full required set, with no test selection (D6, D7)" |
| A7 | "in shadow mode the stage records p_int, T and the flake rate of each package (from T0)" |
| A8 | "The mode moves to enforce at a boundary only on a verified green shadow record of several waves" |
| A9 | "An ADR records the end of the boundary-only landing rule before the mode moves to enforce" |
| A10 | "the wave reading of ship failures from a main move falls from 28 in 34 cycles (wave 194) toward 0" |
| A11 | "the rollout mode value shadow in .evolve/policy.json returns lane landings to the boundary-only rule" and "Changed functions at 100% coverage" |

At `local`, "the full required set" of A6 is the `batch` profile of the local floor (ADR-0177 decision 8). The Go tests on Linux are its gap (ADR-0177 decision 9).

Each test below is red before its slice, for the reason in the fifth column. The kind column has three values:

- `behavior`: the test is red because of a change of behavior;
- `pin`: the test passes today and guards a behavior that exists;
- `guard`: the test checks a structure.

| Id | Test (behavior) | Package | Kind | Red today because | Rows |
|---|---|---|---|---|---|
| AT1 | A green main verify of four members gives one promotion. The fake `Main` records one `FastForward`, to the tip. | `landqueue`, `integration` | pin | Not red in behavior: `Merger.Land` lands a green batch once today (`batchpr.go:133-139`). It guards that the decider keeps this. | A1 |
| AT2 | `batch_bisect`, a red batch of four on a green base, member 4 a culprit. The actions are: rerun P4 and probe P2, then probe P3 and rerun P4. The queue ejects member 4 and promotes P3. Five runs in total. | `landqueue` | behavior | `Merger.Land` uses 8 runs (B8). | A1 |
| AT3 | `batch_stop`, a red batch of three. The probes add one member each time. After an ejection of member 2, the next probe is P1 plus member 3. | `landqueue` | behavior | No BatchStop exists (B11). | A2 |
| AT4 | With two probes open, no third bisection verify opens, and a main verify still opens. `BisectVerifySlots` equals 2 × `MainVerifySlots`. A second verify of a tree with an open verify never opens. | `landqueue` | behavior | No budget exists. | A3 |
| AT5 | One member, red, red: not ejected. A third red: ejected. A green between them resets the count. | `landqueue` | behavior | Today, two reds eject (`batchpr.go:238-242`). | A4 |
| AT6 | A member reaches a streak of 3 in red sets but is not the sole suspect. It is not ejected. | `landqueue` | behavior | No streak exists. | A4 |
| AT7 | A red verify on a red base gives `main_red`, no streak change and one `SHIP_INTEGRATION_BATCH_HELD`. A base with no record gives no count. A base with a green lane-floor record and a red `batch` verify gives no streak change. The count holds, and the queue opens one `base` verify. | `landqueue`, `integration` | behavior | The enforce merger has no base hold (B7), and `VerdictRecord.sound` accepts each profile (LF `localci.go:116-121`). | A4, A6 |
| AT8 | At enforce, a lane delivers. With a fake verify that never ends, the pool admits the next todo. | `cmd/evolve` | pin | Not red: it guards a behavior that exists (`deliverable.go:79-85`, BP4). | A5 |
| AT9 | A green verify with base ≠ head gives no `FastForward`, and its members go back to the head in order, with no streak change. With base = head, `FastForward` runs once. | `landqueue`, `integration` | behavior | Today `Merger.Land` composes the batch again on the new head, and after `MaxMoves + 1` moves it returns an error (`batchpr.go:101-142`). | A6 |
| AT10 | A wiring test of `productionEnforceActor`: the verify port is `LocalCI` with the `batch` profile, and the main port is `LocalMain`. A `gh` fake records 0 calls. A fake selected check that is green with a red floor verdict promotes nothing. | `cmd/evolve` | behavior | The enforce merger uses `GhCI` and `GitMain` (`cmd_integration_batch.go:49-59`). | A6 |
| AT11 | A scripted shadow wave with a fake `LocalCI`. The record holds each verify with T, its wait and its outcome. `HOST_COMPOSED_VERIFY` has `site=integration`. A spy `LocalMain` sees zero `FastForward`, and the `gh` fake sees 0 calls. Each lane lands itself. | `integration` | behavior | Shadow runs no verify (B4). | A7 |
| AT12 | A shadow verify is open at the wave end. Its run stops through the fake runner, it becomes `unfinished`, its members become `unverified`, and `PoolVerdict` stays `clean`. A pending member with a free main slot and no verify makes the pool `not clean`. A member held by a recorded `main_red` hold becomes `unverified`, and the pool stays `clean`. | `integration` | behavior | The wave end writes a failure for each pending member (B9, `verdict.go:70-72`). | A7 |
| AT13 | The version port gives V, and a zero-value `Readiness` refuses. Two clean, chained pools with no verify give `0/2`, and `admitStage(enforce)` refuses with a reason that names "not measured". Verifies with no version or another version give `0/2`, and a version error gives a `Fault` and `0/2`. An older measured pool and a newer clean pool with n = 0, or with the verdict `no evidence`, give `1/2`. An older measured pool and a newer ended pool that is not clean give `0/2`, and the older pool gets the reason `behind pool N, which stops the walk`. Two measured pools with no scored member give `2/2`, and `admitStage(enforce)` refuses with the reasons `no scored member` and `no pinned merge mode`. | `integration` | behavior | Today the first fixture gives `2/2` and admits (`rollout.go:125-141`). | A8 |
| AT14 | Measured pools with p_int = 5/20 = 0.25 and n = 20, mode `batch_bisect`: refused, and the reason names `batch_stop`. The edges 0.1, 0.1 plus one member and 0.35 select the three modes. Pools of two modes count together. | `integration` | behavior | No mode rule exists. | A8 |
| AT15 | The stage changes in the middle of a pool. The actor stays the same until the next pool, and one WARN prints. A lane that starts in the same pool after the change gets the pinned stage. | `integration`, `cmd/evolve` | behavior | The driver reads the stage at each step, and each lane reads the live policy (B10). | A8, A11 |
| AT16 | A rollback at a boundary. The next pool stops the open runs of the last enforce pool, deletes its refs, and requeues each carried member with its brief. The next lane lands itself. | `integration`, `cmd/evolve` | behavior | No rollback path exists. | A11 |
| AT17 | The main slot is free and one member waits: the trigger is `slot_free` at once. Five members wait with cap 4: four flush and one waits. | `integration` | behavior | `DecideFlush` waits for `max_age` and flushes past the cap (`flush.go:76-80`). | A5 |
| AT18 | A red batch of four bisects on H while the main slot promotes two times. The culprit is ejected within 5 runs on H, as in AT2. No probe is cut from a moved head. The three innocent members go back and land in delivery order. | `landqueue` | behavior | No decider exists, and `Merger.Land` blocks one batch at a time (B9). | A1, A6 |
| AT19 | The import graph: `landqueue` imports no package of this module. | `landqueue` | guard | It checks a structure, not a behavior. The package does not exist. | A8 |
| AT20 | One tip, run A red, then a rerun B green. The rerun verify reads green, the streaks reset, and the flake count of the tree is 1. | `landqueue`, `integration` | behavior | A verdict record holds one verdict for each commit (LF spec §6), so no read can tell run A from run B. | A4, A7 |
| AT21 | A member whose record on disk has other patch ids than the pool record is ejected with a brief, and the prefix does not promote. | `integration` | behavior | No lane path checks the patch ids (BP20). | A6 |
| AT22 | At enforce, pool N ends with an open verify. At admit, pool N+1 copies it and the streaks, pool N marks it `carried`, and the later verdict enters the record of N+1. | `integration` | behavior | `heldElsewhere` carries pending members only (`driver.go:357-365`). | A5 |
| AT23 | With a stop file that holds, a red verify gives no streak change, the outcome `main_red` and one hold record. | `integration` | behavior | Today the stop holds only inside `StopGate.CI` around `Watch` (`stopgate.go:23-29`), and the decider has no `Watch`. | A4 |
| AT24 | A shadow ejection scores one false ejection when its lane landed on a commit with each member of P_lo and a green strong record. The bar then refuses. A shadow promotion whose landed lanes give a new red key in a strong record scores one escape. A landing commit with only a lane-floor record, green or red, scores `unscored`. | `integration` | behavior | No score exists. | A7, A8 |
| AT25 | A journey: two measured shadow pools at version V, then the flip writes `stage: enforce`. The next pool pins `enforce`, the count gives `2/2`, and the driver runs the enforce actor. A driver start inside that pool, after a change of the `landqueue` closure, reads the pin, does not count again and keeps the enforce actor. | `integration`, `cmd/evolve` | behavior | Under the subtree `fleet.integration`, the flip changes the version, so the count gives `0/2` and `RolloutError` stops the driver (BP22). | A8 |
| AT26 | Two lanes of an enforce pool deliver at the same time while another owner holds the ship window. Each lane verifies and delivers with no wait for the window. | `phases/ship` | behavior | `verifyAndLandInShipWindow` takes the window before the verify and the delivery (`native.go:279-284`). | A5 |
| AT27 | A green verify with base = head while another owner holds the window: the tick returns at once with no `FastForward` and sets `WindowBusyAt`. On a later tick with the window free, `FastForward` runs once. | `integration`, `shipwindow` | behavior | `shipwindow.Acquire` waits until the lease is free (`shipwindow.go:114-140`), and no try that does not wait exists. | A6 |
| AT28 | The entry of `fleet.integration.stage` gives the same `DecisionVersion` before and after `.evolve/policy.json` changes `stage` from `shadow` to `enforce`, and after a change of `pull_ref_wait_s`. A change of a key under `fleet.integration.queue` changes the version. `stageEntryProblems` refuses a declared subtree that holds the leaf of its key or sits outside the parent of its key. | `gateregistry` | behavior | The row hashes the subtree `fleet.integration` (`seed_stages.go:149`), which holds the leaf `stage`. | A8 |

Each test must kill its mutation:

| Mutation | Test |
|---|---|
| `>` in place of `>=` in the streak check | AT5 |
| No base check | AT7 |
| No head compare before a promotion | AT9 |
| The bisection takes the main slot | AT4 |
| A pool with no verify counts | AT13 |
| `admitStage` reads `Clean` and not `Bar` | AT13 |
| A verify reads every run of its tip, not its own run | AT20 |
| A probe is cut from the moved head | AT18 |
| `unverified` is allowed with a free main slot | AT12 |
| The version hashes the subtree `fleet.integration` | AT28, AT25 |
| The base check accepts a record of each profile | AT7 |
| A score accepts a lane-floor record | AT24 |
| An enforce lane takes the ship window | AT26 |
| The promotion waits for the ship window | AT27 |

Each changed function is at 100% coverage under the `cover-changed` step of the `batch` profile (LF spec §5). That is row A11.

A9 is the ADR of slice S6. A10 is a wave reading after the flip, not a test.

## 9. Build slices

| Slice | Content | Tests | Needs | Stage effect |
|---|---|---|---|---|
| **S1** | The bar of §6, items 1 to 6, in two parts of `Readiness`; the version port and the readiness port; the `landqueue` state types; `PoolMeasure` | AT13, measure tests, the three replaced tests | none | The live count falls from `3/2` to `0/2`. No lane change. |
| S1b | The version subtree of BP22: the seed row, the field `subtree` of `stageSeed` and the subtree rule of the conformance test | AT28 | S1 | None. No verify carries a version yet. |
| S2 | Shadow verifies each flushed batch on the local floor (start, peek, stop), with host tokens. It adds the trigger `slot_free`, the shadow base from strong records, the wave end with `unverified` and the signal. | AT11, AT12, AT17 | T1 semaphore; LF S1, S3 and S4; R-LF.1 to R-LF.3 | Shadow gives T and the p_int of batches of one |
| S3 | The decider: three strategies, streak, run binding, base rule, budgets, one verify for each tree, anchor, promotion rule; the held code moves | AT1 to AT7, AT9, AT18, AT19, AT20 | S1 | None (no wiring) |
| S4 | Shadow runs the decider with the shadow ports, the stop port and the score function; probe refs | AT11 again with red batches, AT23, AT24 | S1b, S2, S3; R-LF.2, R-LF.4 | From here, pools count toward the bar. Item 4 still refuses. |
| S4b | The writer of strong records on the landing commits that the scores read (Q-f). Its design is not in this revision. | A scorer test: a shadow ejection whose lane landed gets a scored member | S4 | Item 4 can pass |
| S5 | Enforce runs the decider for lanes; `WaveEnd` carries; `Resume` reads open verifies; the patch-id check; the rollback; the ship window of BP23 | AT8, AT10, AT16, AT21, AT22, AT26, AT27 | S4 | Built, refused by the bar |
| S6 | The pinned stage, the count at the pin (BP22), the key `integration.merge_mode`, the mode item, the status lines, the ADR | AT14, AT15, AT25 | S4b, S5; R-K5.1, R-K5.2 | The flip is possible after two measured pools |
| S7 | The console landing loops over the decider; delete `Merger.split` and the rerun | Train tests on the decider | S3; LF S1 | Console units keep the boundary rule |

**The first slice (S1).** It is the smallest change that removes a live hazard. Today the gate reads `3/2` and admits `enforce` with no p_int and no T (B4). It needs no part of the local substrate.

- **Files:**
  - the new package `landqueue`, with the state types of §5.2 only;
  - `waverecord.go`: embed `landqueue.State`, with its validation;
  - a new `measure.go`: `PoolMeasure` with n, p_int, T, the flake share and the scores, through the share function of `lanetime` (R-T0.5);
  - `rollout.go`: items 1 to 6 in the two parts of `Readiness` (§6), the port `Version`, and the reason `not measured: n decided members` for a skipped pool;
  - `cmd_integration_chain.go`: `readinessOf` gives the version port (§6, item 2);
  - `cmd_loop_batch.go` and `cmd_loop_driver.go`: the readiness port `newReadiness` beside `newChain` (`cmd_loop_batch.go:38-40`). With no port set, `productionDriver` uses `readinessOf`, as today (`cmd_loop_driver.go:122`);
  - `cmd_integration.go` and `cmd_integration_status.go`: `integrationEnv` carries the version port beside `Chain` (`cmd_integration.go:28-36`), so the status rigs inject it; one measure line for each pool.
- **Red test first:** AT13. Today the fixture of two clean, chained pools gives `2/2`, and `admitStage` admits `enforce`.
- **Other tests:** `PoolMeasure` gives null for no verify and 0.25 for a fixture of 20 decided members with 5 ejected. It gives the p50 and p90 of T. `Validate` refuses an unknown outcome and a member outside `Members`.
- **Three tests change.** Each one expects the old meaning of the count. No fixture can make the S1 bar admit, because items 4 and 6 refuse. Each replacement keeps each assertion or makes it stronger:
  1. `TestProductionDriver_CheckRefusesEnforceOnTheProductionCompositionWithoutTheLedgerPorts` (`go/cmd/evolve/cmd_loop_driver_enforce_test.go:57-64`) expects `Check` to pass after two clean pools. Its second half now expects a `RolloutError` that names `not measured` for pools 1 and 2. So it also pins that `productionDriver` wires `readinessOf`. AT13 holds the case of measured pools with no score and no mode.
  2. `TestProductionDriver_AtEnforceADeliveredLaneRecordReachesMainAndThePlaneEqualsOrigin` (`cmd_loop_driver_enforce_test.go:122-140`) needs `Check` to pass. Its `newReadiness` gives pools 1 and 2 in `Clean` and a pass for items 4 to 6. It keeps each landing assertion.
  3. `TestRolloutCount_CountsOnlyChainedCleanPoolsAndNamesWhyTheOthersFail` (`go/internal/integration/rollout_test.go:201-235`) expects pool 1 to count behind pool 3, which is not chained. Pool 1 now gets measured verifies at the injected version. The walk skips pool 5 (`no evidence`) and pool 4 (enforce), and stops at pool 3. So `Clean` is empty, and pool 1 gets the reason `behind pool 3, which stops the walk`. Pools 2, 3 and 5 keep their reasons, and pool 4 stays unlisted.
- **Fixtures:** these files build clean pools for `enforce`: `go/internal/integration/rollout_test.go`, `go/internal/integration/driver_test.go`, `go/cmd/evolve/cmd_integration_rollout_test.go`, `go/cmd/evolve/cmd_integration_status_test.go`, `go/cmd/evolve/cmd_integration_gate_test.go` and `go/cmd/evolve/cmd_loop_driver_enforce_test.go`. Two fixes serve them. A test on the `Count` path gets measured verifies at the injected version. A test that needs admission injects a `Readiness` with two pools in `Clean` and a pass for each `Bar` item. In `cmd/evolve` it uses `newReadiness`, and in `integration` it uses the `Clean` func of the rig. Do not delete or weaken an assertion.
- **As built (the answers of the fourth review):**
  - the bar has a fourth item, `sample`, for n ≥ 20 (reason `sample n=N below 20`), so the walk collects pools until the sample holds 20 decided members;
  - `landqueue.State` has `Ejections` (member and verify), and `MemberState` has `Score` with its validation. So `PoolMeasure` can count p_int and the scores. `WaveRecord.Queue` is a pointer, so a record with no queue keeps its bytes;
  - a pool that never ended is not clean, so it stops the walk (AT13 has the case);
  - `RolloutError` and the status JSON carry the refused bar items, and a version fault has its own label;
  - the import-graph guard (AT19) and the apicover enrollment of `landqueue` move into S1. `lanetime.Share` is the one share function, in `share.go`;
  - a refused `enforce` holds the pool start in `runFork` until the stage leaves `enforce`, so no lane delivers into a pool with no lander. When the hold ends, `runFork` returns the route `routeHeld`, and `settleFork` ends the iteration. So the batch does not run a sequential cycle in place of the pool;
  - one status command reads the decider version one time for the gate and for each pool, because `integrationEnv.deciderVersion` keeps the first result of the port;
  - `integration.MeasureOf` is the one home of the measure of a pool. The gate and the status verb call it, so the status shows the n that the gate counts. The measure line also shows wait p50 and p90 and the runs per landed change (`RunsPerLanded`);
  - `integration-driver-enforce.md` H6.1 and H6.2 and `packages/cmd-evolve.md` follow the measured walk and the two parts of `Readiness`;
  - open for slice S2: `cloneRecord` copies `Queue` shallowly and `persist` compares with `reflect.DeepEqual`. Slice S2 must add a deep copy before it writes queue state.
- **What S1 does not do:** it starts no verify and changes no lane, flush or actor. It does not change the registry: slice S1b does.

**The registry slice (S1b).** It names the version subtree of BP22. It changes the registry, a protected surface ([ADR-0165](adr/0165-every-gate-is-a-typed-unit-with-a-conformance-contract.md)), so it is a slice of its own. It must land before slice S4, because S4 writes the first verify with a version. The conformance gate becomes no weaker:

- `stageSeed` (`go/internal/gateregistry/seed_stages.go:16-22`) gets the field `subtree`. `entry()` uses it when it is set, and `subtreeOf(key)` when it is not (`seed_stages.go:149`).
- The seed row of `fleet.integration.stage` (`seed_stages.go:91`) gets the closure `internal/integration/landqueue` and the subtree `fleet.integration.queue`.
- Today `stageEntryProblems` refuses each subtree that is not `subtreeOf(key)` (`go/internal/gateregistry/stage_conformance_test.go:329-331`). The new rule also accepts a subtree under `subtreeOf(key)` that does not hold the leaf of the key as a segment. It refuses each other value.
- `TestStageEntryProblems_FlagsEachMalformedShape` (`stage_conformance_test.go:340`) gets a case for each new refusal: a subtree that holds the leaf, and a subtree outside the parent.
- `TestStageSeeds_PinTheDescriptorOfEachPopulatedRow` (`stage_conformance_test.go:478`) gets the row of `fleet.integration.stage` with its closure. It also compares `PolicySubtree`, so each declared subtree needs a pin row.
- The change names the seed row, the rule change and both files for the operator.

## 10. Requirements on the sibling components

| Id | Component | Requirement | State |
|---|---|---|---|
| R-T0.1 | T0 | `HOST_COMPOSED_VERIFY` accepts `site=integration` and the T2b fields of §5.5. The T0 reader reads it from `.evolve/signals.ndjson`, because a batch verify has no cycle run dir. | T0 spec D8 reserves `site=integration`. The reader source is open. |
| R-T0.2 | T0 | For `site=integration`, the T0 reader prints the value for each verify under the name `verify_red_share`, not `p_int`. So no command prints two values with the name p_int for one pool. The enforce bar reads p_int for each member from the chained record (B12). | Open |
| R-T0.3 | T0 | The flake rate of each package (row A7). T2b records only the flake share of trees. | Open: a T0 addition |
| R-T0.4 | T0 | `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED` give the window wait before the flip, for the comparison of plan section 8. | In the T0 spec, D3 |
| R-T0.5 | T0 | One share function with the null rule of T0 D16 lives in `lanetime`. `PoolMeasure` calls it. `lanetime` imports only the standard library (`go/internal/lanetime/importgraph_test.go:11-32`), so `integration` can import it. If T2b S1 comes first, S1 adds the function there. | Open |
| R-T1.1 | T1 | Each local verify of T2b takes its CPU tokens from the semaphore, and the wait is recorded. The compose gate of enforce (`go build ./...` and `go vet ./...`, `go/cmd/evolve/cmd_integration_l2.go:62-89`) takes its tokens there too. | Open. The inbox item of T2b lists T1 as a dependency. |
| R-T2a.1 | T2a | T2a serves the per-lane path until the flip. At enforce, fleet lanes do not rebase at landing, so T2a then has no fleet-lane caller. | No T2a spec yet |
| R-T3.1 | T3a to T3d | T falls only when the local floor gets faster. The landing ceiling is cap × 60 / T (B6). | Information |
| R-LF.1 | Local-first S1 | `LocalCI` gets three methods. `Start` returns a run id and does not block. `Peek` reads the run record of a run id. `Stop` ends the run of a run id, and only a process that it started. `Watch` stays for the console landing. | Open: the LF spec has `Open`, `Watch` and `Rerun` only (LF spec §4) |
| R-LF.2 | Local-first S1 | The verdict record of a commit keeps each run. A run has its run id, the profile, the tree id, the start, the end, the red tiers and the verdict. A read by run id returns that run only. A reader can ask for a strong record only. | Open: the LF spec has one verdict for each commit (LF spec §6), and `VerdictRecord.sound` does not check the profile (LF `go/internal/integration/localci.go:116-121`) |
| R-LF.3 | Local-first S3, S4 | Lanes run at `local`, so `evolve wave next` runs there (LF plan D23). The verdict record of the integration main and the main-red stop at `local` exist (LF plan S4). | Planned in the LF plan |
| R-LF.4 | Local-first S3 | A lane landing at `local` writes the verdict record of the commit that it lands, with the profile of its own floor run. A lane floor is not `batch` (BP9), so its record is not a strong record. The local landing writes a `batch` record for its tip (LF spec §6). BP9, BP18 and BP21 read only strong records. | Open |
| R-K5.1 | Inbox item `shadow-contract-k5-stage-flip` | The verb `evolve stage flip` writes the flip record and the policy change together. | Open (`.evolve/inbox/2026-11-15T14-40-27Z-shadow-contract-k5-stage-flip.json`) |
| R-K5.2 | Inbox item `train-rollout-flip-refusal-and-flip-record` | For this key, the flip verb refuses `enforce` while the bar of `RolloutCount` refuses. | Open (`.evolve/inbox/2026-11-27T05-58-59Z-train-rollout-flip-refusal-and-flip-record.json`). Its text names "2 chained clean shadow waves". T2b asks it to read the full bar of §6. |

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| No LLM in the queue (plan D4) | `landqueue` imports no module package (AT19) | New, S1 and S3 |
| The integration main moves only to a verified prefix | AT9, AT18, AT21; the stop gate | New, S3 and S5 |
| Shadow never moves the integration main | AT11, spy `LocalMain` | New, S2 and S4 |
| The queue makes no GitHub call (G8) | AT10, AT11: a `gh` fake with 0 calls | New, S2 and S5 |
| A verify reads only its own run | AT20 | New, S3 |
| A member record is write-once at enforce | The `WritePolicy` guard table | Exists ([integration-driver-enforce](integration-driver-enforce.md) §10) |
| The gate counts measured, chained pools of the current version only | AT13; H6.0 to H6.4 | New, S1; chain exists |
| The bisection never takes the main slot | AT4 | New, S3 |
| The base check and the scores read strong records only | AT7, AT24 | New, S3 and S4 |
| The flip does not change the decider version | AT28, AT25 | New, S1b and S6 |
| A declared policy subtree sits under the parent of its key and does not hold its leaf | AT28; the conformance test | New, S1b |
| An enforce lane takes no ship window, and a promotion does not wait for it | AT26, AT27 | New, S5 |
| The stage and the mode are pinned for each pool, for the queue and the lanes | AT15 | New, S6 |
| Changed functions are at 100% | `cover-changed` in the `batch` profile | Exists in CI; the local floor holds it (LF spec §5) |

## 12. Limits

- T is the time of the local floor on the shared host. Nobody has measured it yet (LF spec §13). It depends on the load of the host, so the wait for host tokens is recorded apart from T.
- In shadow, the lanes still run their own landing floors beside the shadow verifies. So the shadow wait is longer than the wait at enforce. The landing ceiling uses T, not the wait.
- Shadow adds up to three verifies in flight for each pool: one main and two bisection. Each one runs only with its host tokens (BP11).
- The `batch` profile runs no Go test on Linux (ADR-0177 decision 9). A Linux-only red shows first at the release PR, after the queue promoted the change. That is a rollback trigger (§7).
- Shadow composes on its own head, not on the integration main. The shadow p_int is the p_int of the delivery order on a green base.
- The score of BP21 uses the landing of each lane as its reference. The real main of a landing holds other predecessors than the shadow prefix, so a member with no matching landing stays `unscored`.
- Shadow does not run the compose gate on the host. A build break that the gate finds at enforce shows in shadow as a red verify.
- p_int from about 20 members has a wide interval. For 5 / 20 the Wilson interval at 90% is about 0.13 to 0.43. For 4 / 17 its upper end is about 0.43 (`python3`, z = 1.6449, 2026-12-01). Revision 1 gave 0.39, which is the upper end at 80%.
- T2b does not fix a red integration main. On a red base the queue holds, and the main-red stop owns the fix (ADR-0177 decision 11). With 12 of 18 push runs of GitHub main red (B7), the hold time can be large. Shadow measures it.
- A test cannot prove that the `batch` profile catches each fault of the host or the toolchain. The full run of the `boundary` profile at each boundary stays (plan D6, ADR-0177 decision 8).
- At enforce, a ship with no pool still takes the ship window (BP23). A promotion then holds for the length of that ship, and `WindowBusyAt` records the hold.
- Until slice S4b, no shadow member is scored, so item 4 of the bar refuses and the flip cannot occur (§6).
- `HalveCap` and `GrowCap` stay unused. Their removal is a separate refactor.
- Console units keep the boundary rule and the old split until S7.

## 13. Open questions

| Id | Question | Recommendation |
|---|---|---|
| Q-a | Does an operator action or an automatic step make the flip? Q1 says "at a boundary only on a verified green shadow record". ADR-0167 (2026-11-15) rejects "An automatic flip on a `ready` verdict". The item `train-rollout-flip-refusal-and-flip-record` (console, 2026-11-27) says "The operator flip (plan I9) stays the operator decision". The later operator rule of 2026-11-22 (console memory, not in the repository) says: "Those green features should be enabled after shadow run". | The console runs `evolve stage flip` for the operator at the first boundary after the bar holds, with no separate wait. The flip record (C2) stays. The operator rule is later than ADR-0167. The T2b ADR of step 1 records the choice, so the acceptance of that ADR is the human check. |
| Q-b | The rule of the plan has a gap from 0.3 to 0.35. | Give it to `batch_stop` (§6, item 6), because batching pays up to about 0.38 (P2.5). |
| Q-c | Do console units join the lane queue at enforce? | No. Q1 names lane landings. Console units land through the local landing at a boundary, and the integration plan keeps the boundary rule for them (`docs/plans/wave-integration-2026-10.md:167`). |
| Q-d | At a shadow wave end, does the queue stop its open runs or let them finish? | Stop them (BP15). A verdict after the seal cannot enter the sealed record, and a run that goes on holds host tokens into the next wave. Revision 1 asked about draft PRs on GitHub. ADR-0177 removes that question. |
| Q-e | When does the main slot grow above 1? | Only after shadow shows the main slot busy over 80% of the wave time, with a review of plan D5 and of the host tokens. |
| Q-f | What writes a strong record on the commit where a shadow lane lands (slice S4b)? At `local`, a lane landing writes at most a lane-floor record (R-LF.4). The boundary steps verify only the head at a boundary (LF spec §6). | Decide in the S4b design. Candidate A: for each shadow ejection whose lane landed, the queue runs the `batch` profile one time on the landing commit. That run takes host tokens and no queue slot, so the decisions stay those of enforce (S2). Candidate B: the escapes read the `boundary` record of the next boundary head. The scores of a pool then go into the record of a later pool, because the record of the pool is sealed. |

## 14. Review record

### 14.1 The review of revision 1

The critic review of revision 1 gave the verdict FAIL with 25 findings. The table gives the section of revision 2 that answers each one. Two findings are rejected in part, with the reason in the last column.

| # | Severity | Finding, in short | Answer |
|---|---|---|---|
| 1 | CRITICAL | A PR verify tests the merge with GitHub main, not P_k | Fixed by the move to the local floor: a detached checkout of the tip (BP6). |
| 2 | HIGH | A read of each run of one commit always reads red after a flake | Fixed: each verify reads its own run (BP10, R-LF.2, AT20). |
| 3 | HIGH | No decider version holds off enforce between slices | Fixed: items 2 and 3 of §6 in slice S1, AT13. |
| 4 | HIGH | Flip steps 2 and 3 have no evidence source and no verb | Fixed: §6 "The flip", seed closure in S1, R-K5.1, R-K5.2. |
| 5 | HIGH | Pending members at a shadow wave end fail the pool | Fixed: the status `unverified` (BP15), AT12. |
| 6 | HIGH | No rule for a promotion while a bisection runs | Fixed: the anchor of BP14, the one-promotion rule of BP13, AT18. |
| 7 | HIGH | A poll of GitHub on each tick spends the API budget | Rejected as no longer true: at `local` the read is a local file read, and the queue makes no `gh` call (BP7, G8, AT10, AT11). |
| 8 | MEDIUM | The CI-side hold of the stop gate is lost | Fixed: the `Hold` port of BP9, AT23. |
| 9 | MEDIUM | Lanes read the live policy, not the pinned stage | Fixed: BP16, AT15. |
| 10 | MEDIUM | The bar does not score decisions against outcomes | Fixed: BP21, §6 items 4 and 5, AT24. |
| 11 | MEDIUM | p_int has two definitions and two homes | Fixed: two names (B12, R-T0.2), one share function (R-T0.5), 5/20 in AT14. |
| 12 | MEDIUM | A pin of the merge mode can reset the evidence | Fixed: the key sits outside the version subtree, and pools of each mode count (BP12). |
| 13 | MEDIUM | The patch-id row of the failure table is false | Fixed: BP20, §5.7, AT21. |
| 14 | MEDIUM | "The two latest pools" has no code and no test | Fixed: the walk of §6 item 1, slice S1, AT13. |
| 15 | MEDIUM | The carry of open verifies at enforce has no owner | Fixed: BP15, AT22. |
| 16 | MEDIUM | The load of the shadow on shared CI is not given | Fixed for the host: the wait field, the T1 tokens (BP11, R-T1.1), §12. Rejected in part: a second slot cap for shadow only, because shadow then decides differently from enforce (shadow contract S2). |
| 17 | LOW | AT1, AT9 and AT19 show no change of behavior | Fixed: the kind column of §8. |
| 18 | LOW | G3 cannot hold at tolerance 3 | Fixed: G3 restated (§2). |
| 19 | LOW | The Wilson upper end is wrong | Fixed: §12. |
| 20 | LOW | No producer sets `Deps` | Fixed: the dependency hold is dropped (BP14, rejected column). |
| 21 | LOW | Rollback steps 3 and 4 cite code that does not do them | Fixed: marked as new S5 code, with the owner of the `Requeuer` (§7). |
| 22 | LOW | Two slots can open one tree two times | Fixed: §5.4, AT4. |
| 23 | LOW | The state type gets two homes | Fixed: BP2, §5.2. |
| 24 | LOW | The fixture list of S1 is short | Fixed: §9, S1. |
| 25 | LOW | Q-a, the held code and the inbox rows | Fixed: Q-a, §5.5, §8. |

### 14.2 The review of revision 2

The second review gave the verdict FAIL with 21 findings: 3 HIGH, 10 MEDIUM and 8 LOW. Revision 3 is the last round. It fixes the three HIGH findings. It fixes a MEDIUM or a LOW finding only when one sentence fixes it. The other findings stay open for the build slices and their reviews.

| # | Severity | Finding, in short | Answer |
|---|---|---|---|
| 1 | HIGH | The flip writes the leaf `stage`, so the decider version changes and the count refuses at enforce | Fixed: the subtree `fleet.integration.queue` and the count at the pin (BP22, §6 item 2), AT13, AT25. |
| 2 | HIGH | The base check and the scores accept a verdict record of each profile | Fixed: strong records only (BP9, BP18, BP21, R-LF.2, R-LF.4), AT7, AT24. Narrowed: no source of strong records on the landing commits of shadow lanes exists. So the scores need slice S4b (Q-f), and the flip waits for it. |
| 3 | HIGH | An enforce lane verifies inside the ship window, and a promotion can wait for a lane verify | Fixed: BP23, AT26, AT27, slice S5. |
| 4 | MEDIUM | A main-red hold at the wave end makes the shadow pool not clean | Fixed in one sentence: the third case of BP15, AT12. |
| 5 | LOW | B10 misreads `load` | Fixed in one sentence: B10. |
| 6 | LOW | "A rerun runs only the red tiers" is false | Fixed in one sentence: §5.4. The compare of the first red tier for an escape stays open. |
| 7 | LOW | LF plan D24 is cited for console units | Fixed in part: the citation is removed from §1 and Q-c. The conflict between D24 and the self-landing of shadow lanes (BP17) stays open for the owner of the LF plan. |
| 8 | MEDIUM and LOW | The other 14 findings, in the list below | Open. Each one goes to the review of its slice. |

The 14 open findings:

- MEDIUM: the walk of the bar skips enforce pools, so a rollback can count old shadow pools again.
- MEDIUM: the `HOST_COMPOSED_VERIFY` site of §5.5 is against T0 spec D8.
- MEDIUM: no spec owns the flake rate of each package or the share of disjoint footprints.
- MEDIUM: item 4 has no minimum share of scored members.
- MEDIUM: the mode key outside the version (BP12) is an E4 deviation with no ADR.
- MEDIUM: no brake stops the shadow load when the lane floors get slower.
- MEDIUM: §5.8 and §9 do not name each protected file of each slice.
- MEDIUM: S7 is against ADR-0177 decision 5 and LF plan D8.
- MEDIUM: a stop across driver restarts has no lease for each run.
- LOW: the verify refs do not have a prefix for each pool.
- LOW: the carry writes into a sealed record.
- LOW: the bar items do not each map to one slice.
- LOW: S1 is not split into a part with no protected surface and a part with one.
- LOW: the decider version comes from the source tree, not from the build.

### 14.3 The review of revision 3

The third review gave the verdict FAIL with 10 findings: 2 HIGH, 5 MEDIUM, 2 LOW and 1 INFO. The findings concern the first slice. Revision 4 fixes the two HIGH findings. It fixes a MEDIUM or a LOW finding only where a HIGH fix needs it. The other findings stay open for the review of slice S1.

| # | Severity | Finding, in short | Answer |
|---|---|---|---|
| 1 | HIGH | The seed row of S1 fails `TestStageEntries_AreWellFormed`, and the spec does not name the gate change | Fixed: the registry change moves to slice S1b, before S4, with a conformance rule that is no weaker (§9, AT28). S1 changes no part of the registry. This also answers the LOW finding of §14.2 that S1 is not split at the protected surface. |
| 2 | HIGH | No S1 fixture can make the bar admit, so three tests cannot pass, and the spec mixes the count with the admission | Fixed: `Readiness` has two parts, `Clean` and `Bar`, and a zero value refuses (§6). §9 names the three tests and their replacements. S1 adds the readiness port `newReadiness`. |
| 3 | MEDIUM | No source of the current decider version | Fixed: the port `Version`, a `Fault` on an error, and `readinessOf` (§6, item 2). The fixtures of finding 2 need a version that a test sets. |
| 7 | MEDIUM | The walk does not define `no evidence` or the reason of a pool behind a stop | Fixed, because replacement 3 of finding 2 keeps a reason for each pool (§6, item 1, AT13). |
| 8 | LOW | The slice of each bar item differs between sections | Fixed in part: S1 builds item 6 as a fixed refusal, and S6 replaces it (§6). The slices of items 7 and 8 and the `lanetime` entry stay open. |
| 10 | INFO | The review reproduced B4, B5 and the Wilson intervals, and found each S1 citation correct | No change. |
| 4, 5, 6, 9 | MEDIUM and LOW | The other 4 findings, in the list below | Open. Each one goes to the review of slice S1. |

The 4 open findings:

- MEDIUM: `landqueue.Verify` has no field that records a shadow ejection, and `PoolMeasure` needs one.
- MEDIUM: `cloneRecord` of the driver copies the new queue fields shallowly, so `persist` can skip a write.
- MEDIUM: between S1 and S6, a manual flip to `enforce` leaves the work of each lane with no landing.
- LOW: S1 does not name the updates of the two documents that define `enforce ready: N/2`.
