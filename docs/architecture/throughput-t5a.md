# Throughput T5a: the next pool admits while the last pool ends, so the pool does not drain

> Plan: `docs/plans/pipeline-throughput-10x-2026-11.md`, component T5a, sections 5 to 8 (PR #1967, not yet on `main`) · research: `docs/research/pipeline-throughput-10x-2026-11.md`, finding F5.2 (PR #1967) · inbox item: `throughput-t5a-continuous-admission`. The item is in the console queue, and §8 quotes its rows.
> ADR: none for phase A, because it changes no landing rule. Phase B changes the wave boundary of [ADR-0148](adr/0148-docs-inbox-and-ci-changes-merge-in-a-window-and-code-merges-at-a-boundary-that-the-console-can-call-early.md), so it needs an ADR first (slice S6).
>
> Local substrate: ADR-0177 `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md` and its spec `docs/architecture/local-first-integration.md` (worktree `cl-local-first-integration`, not yet on `main`). Below, "LF spec" names that spec. The loop stays stopped until slice S3 of the local-first plan lets lanes land locally (ADR-0177 decision 19). GitHub receives only official releases (ADR-0177), so no slice of T5a opens a pull request on GitHub.
>
> Parent design: [wave-orchestrator](wave-orchestrator.md) §7 (the rolling pool and `run_max_lanes`), [wave-operations](../operations/wave-operations.md) §3 and §4, and [ADR-0147](adr/0147-the-wave-orchestrator-owns-integration-and-decides-when-the-wave-reaches-main.md). Evidence rules: [ADR-0167](adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) and [shadow-stage-contract](shadow-stage-contract.md). Sibling specs, not yet on `main`: `docs/architecture/throughput-t0.md` (worktree `cl-10x-t0-measurement`) and `docs/architecture/throughput-t2b.md` (worktree `cl-10x-t2b-batch-promote`).
>
> **Status:** proposed, revision 3 (2026-12-01). Revision 2 answers the critic review of revision 1. Revision 3 answers the HIGH finding of the second review (§14). This file has no code. Each new type, field, signal code, constant and policy key below is a design name.
>
> **Terms used throughout:**
>
> - **Slot, target:** the pool runs at most `fleet.count` lanes at a time. The target is 5, and operator decision Q2 keeps it at 5.
> - **Pool:** one call of `orchestrator.Pool.Run`, with one pool id and one integration wave record. [wave-orchestrator](wave-orchestrator.md) §7 calls it a run.
> - **Close:** the moment when a pool stops admission. The four causes are the run cap (`run_cap`), the operator brake (`operator_stop`), a system halt (`system_halt`) and the disk floor hold (`disk_floor`). These are the names of the idle causes (`go/internal/orchestrator/idle_cause.go:14-22`). CA5 defines when a close starts.
> - **Closed pool:** a pool after its close, while some of its lanes still run.
> - **Drain:** the time from the close of a pool to the next launch. Its idle slot-hours are the waste that T5a removes.
> - **Rotation:** the end of one pool and the start of the next pool in one loop process.
> - **Wave boundary:** the work of `evolve wave next` between two loop processes.
> - **Continuous admission:** the next pool takes each slot that a closed pool frees, while the closed pool still runs.
> - **Live sum:** the live lanes of all pools of one loop process.
> - **U:** used slot-hours over capacity slot-hours.
> - **Off, shadow, enforce:** the values of the new key `fleet.orchestrator.continuous.stage`. At `shadow`, the loop records each decision and drains as today. Slice S1 accepts `off` and `shadow`. Slice S4 adds `enforce`.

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

The inbox item gives the gap: "The pool drains around a boundary and runs its last five hours at one or two lanes. In wave 194 the pool left 30.67 slot-hours (19.7%) idle."

It gives the fix: "Admit new items continuously. A lane that enqueues its change in the landing queue of T2b releases its slot, and the pool starts a new item in that slot. The pool does not drain at a boundary. The slot count stays at 5."

Two operator decisions of 2026-11-30 bound the design (plan, section 10):

- **Q1.** The boundary-only rule holds for lane landings until T2b enforces. So T5a enforces only after T2b enforces.
- **Q2.** No slot above 5 opens until the operator decides the spend question again. The spend question returns with "the curve X(N) of T5a" (plan §10, Q2 status). So T5a also measures X(N) (§6).

ADR-0177 keeps the loop stopped until lanes land locally (its decision 19). So the first slice must be testable with no live wave.

## 2. Goals

| Goal | Measure | Before (wave 194) | Target |
|---|---|---|---|
| G1 | Idle slot-hours in drains that a run-cap close starts | 13.74 (M3) | 0 after phase A enforces |
| G2 | Idle slot-hours in drains of a wave boundary | 16.93 in the window, plus the gap between two loop processes (M3, M12) | near 0 after phase B, a later design |
| G3 | U | 0.80 (M1) | toward 0.90 (plan, section 8) |
| G4 | The live sum | at most `fleet.count` | at most `fleet.count`, with no exception (Q2) |
| G5 | Rotations while T2b does not enforce in the closed pool | not applicable | 0 (Q1) |
| G6 | Rotations while the brake, a system halt or the disk hold is on | not applicable | 0 |
| G7 | Steps of a rollback of T5a or of T2b | not applicable | one policy value, with no loop stop, and the policy still loads |

G4 to G7 are safety goals. They hold from the first slice that wires them. G1 to G3 are the gains. They show only after the flip.

## 3. The problem, with measured evidence

Each finding has a source. "Synthesis" marks our inference. The ids M1 to M25 do not clash with the research ids F and P or with the T2b ids B.

**M1** On 2026-12-01, `evolve wave latency --wave 194` in the runtime printed: "slots: avg live 4.02 of 5.00, 125.29 of 155.97 slot-hours used (80.3%) over 31h11m38s".
*Implication:* the idle time is 30.67 slot-hours, and U is 0.803.

**M2** `evolve quality show --scope wave --json --project-root <runtime>` (PQ8, 2026-12-01) splits the idle time of wave 194 by the `cause` of each idle signal: `operator_stop` 16.94 and `run_cap` 13.74 slot-hours. The T0 spec prints the same split (T0 spec, §5.5).

**M3** A replay of the field `live` of the `LOOP_ORCH_LANE_*` signals in `.evolve/signals.ndjson` (2026-12-01) gives 30.67 idle slot-hours for wave 194. All of them fall in two drains:

| Drain | From | To | Idle slot-hours | Labels |
|---|---|---|---|---|
| 1 | 2026-11-28T22:03:07Z, the first `run_cap` idle | 2026-11-29T00:57:29Z, the launch of the next pool | 9.04 | `run_cap` |
| 2 | 2026-11-29T14:12:38Z, the first `run_cap` idle | 2026-11-29T22:18:13Z, the end of the wave window | 21.63 | `run_cap` 4.70, then `operator_stop` 16.93 from 17:22:27Z |
| Other time | | | 0.00 | |

*Implication:* in wave 194, each idle slot-hour came after a close. No idle slot-hour came from an empty supply or a refused admission.

**M4** The supply was not empty in either drain.

- Drain 1: the live count fell to 4, 3, 2, 1 and 0 at 22:03:07, 22:26:33, 22:54:14, 23:26:46 and 00:54:39. The last lane ran alone for 1 h 27 min 53 s. At 00:57:26 the next pool printed "supply: 19 admissible of 286 item(s), window 5", and it launched five lanes at 00:57:29.
- Drain 2: the last lane ran alone from 20:09:59 to 22:18:15, for 2 h 8 min 16 s. At 23:37:51 wave 195 printed "supply: 21 admissible of 317 item(s), window 5".

*Implication:* work was ready while slots were idle. The tail of a drain is the run time of its slowest lane.

**M5** Three predicates close a pool in `fleet.RunPool`:

- `capped()` holds after `MaxLaunches` launches (`go/internal/fleet/pool.go:262-264`).
- `stopped()` reads the port `Halted` (`:266-268`).
- `open()` needs both false and no disk hold (`:270-272`).

`fill` admits only while `open()` holds (`:238`). `resupply` returns at once when the pool is closed (`:168`). `RunPool` returns only when no lane runs (`:89`).
*Implication:* after a close, a free slot stays free until the pool ends.

**M6** The loop starts the next pool only after `Run` returns. Each iteration of `run` makes one pool: `prepareIteration`, then `dispatchFleetIteration` (`go/cmd/evolve/cmd_loop_batch.go:107-129`). `runFork` mints the pool id, starts the integration driver, defers its end and runs the pool (`go/cmd/evolve/cmd_loop_driver.go:272-284`).

**M7** The default run cap is `orchestratorRunLanesPerSlot` × `count`, so 4 × 5 = 20 launches (`go/internal/policy/fleet_orchestrator.go:66`, `:131`). The live policy sets no `run_max_lanes` (a read of `.evolve/policy.json` in the runtime, 2026-12-01). The parent spec gives the reason of the cap: "It keeps boundaries regular, so merges and binary refreshes still happen" ([wave-orchestrator](wave-orchestrator.md) §7, line 319).

**M8** The steps between two pools are in `settlePool` (`go/cmd/evolve/cmd_loop_driver.go:317-326`), in `prepareIteration` (`go/cmd/evolve/cmd_loop_window.go:38-79`), in `dispatchFleetIteration` (`cmd_loop_driver.go:205-217`), in `runFork` (`:272-284`) and in `dispatchPool` (`cmd_loop_window.go:185-189`). §5.4 lists the 21 steps. Today no lane of the loop runs during these steps, because the last pool drained.
*Implication:* each step can assume a quiet loop. A rotation beside live lanes must check each step (§5.4).

**M9** Two steps already see live lanes:

- The chain refresh refuses to rebuild "mid-batch" when a sibling fleet lane is active (`go/internal/loopchain/refresh.go:74-78`). It asks the port `LaneActive` (`go/cmd/evolve/cmd_loop_chain.go:77`).
- The state check acts only when the owner of the cycle is dead (`go/cmd/evolve/cmd_loop_control.go:156-161`).

*Implication:* at each rotation, the chain refresh skips with `lane_active`. So at enforce it is a `quiet_only` step, and the run cap no longer keeps the binary refreshes regular (M7).

**M10** The idle cause checks the brake before the cap (`go/internal/orchestrator/idle_cause.go:59-62`). Drain 2 began at the cap at 14:12:38. Its label became `operator_stop` at 17:22:27, inside the drain.
*Implication:* the label does not show the close that began a drain. In wave 194 the run cap began both drains.

**M11** Over waves 186 to 195, PQ8 gives 175.79 idle slot-hours (the command of M2). The causes of a close make 63.57 of them (36.2%):

| Waves | `run_cap` | `operator_stop` | Other causes |
|---|---|---|---|
| 186 | 2.44 | 4.74 | 0 |
| 187 | 0 | 0 | 14.25 |
| 188 | 4.25 | 0 | 0 |
| 189 | 7.24 | 0 | 0 |
| 190 | 0 | 0 | 33.76 |
| 191 | 0 | 0 | 26.16 |
| 192 | 0 | 0.04 | 38.05 |
| 193 | 8.73 | 0 | 0 |
| 194 | 13.74 | 16.94 | 0 |
| 195 | 0.83 | 4.62 | 0 |
| **Sum** | **37.23** | **26.34** | **112.22** |

The other causes are `supply_empty`, `admission_refused`, `family_held` and `bench`. T5a does not change them.

**M12** Each wave boundary drains too. The first step of `evolve wave next` is `loop-stop --wait` (`go/cmd/evolve/cmd_boundary.go:229`). Then the console lands its units, builds the plane binary, curates the inbox, runs gc and starts a new loop (`:227-242`, `:248-267`). No lane ran from 22:18:15 to 23:37:54 between wave 194 and wave 195. That gap is outside the window of M1.

**M13** At T2b enforce, a lane writes its write-once record and ends its cycle at delivery. So its slot is free at once (T2b spec BP4, `go/internal/phases/ship/deliverable.go:79-85`). T2b runs its first enforce pool alone: `waitFirstEnforcePool` holds a pool start until that pool ends (`cmd_loop_driver.go:226-251`, `go/internal/integration/rollout.go:117-123`).
*Implication:* "a lane that enqueues releases its slot" is a T2b behavior. T5a adds the rotation with no drain.

**M14** Some state belongs to one pool today:

- Each pool gets new reach holders and new family holds (`go/cmd/evolve/cmd_loop_orchestrator.go:85`).
- Admission sees only the lanes of its own pool. `AdmitByCell` builds the holdings from the in-flight list that `fleet.RunPool` gives (`go/internal/orchestrator/pool.go:256-268`).
- The live-width file holds one process id and one width (`go/internal/lanebudget/lanebudget.go:28-35`). Each pool writes its own count (`go/internal/fleet/pool.go:223-227`).
- The system-halt flag belongs to one pool (`go/internal/orchestrator/pool.go:86`, `:118`).
- The integration epoch is claimed once for each loop process (`go/internal/integration/epoch.go:40-43`).

*Implication:* two live pools need one ledger of live lanes for admission, for the width file and for the halts.

**M15** The early boundary verb advises a drain: "run evolve loop-stop --wait, then evolve wave next --merge" (`go/internal/mergewindow/earlyboundary.go:44`). It fires only while the pool runs below its width (`:32`).
*Implication:* with continuous admission the pool is seldom below width, so the verb fires less. Its advice changes only with phase B.

**M16** The word "handoff" already names the phase handoff stages (`go/internal/policy/stage_keys.go:60-62`, `:214-218`).
*Implication:* this spec uses the words "rotation" and "continuous", so one word keeps one meaning.

**M17** A policy check that refuses gives each reader the compiled defaults.

- `Parse` runs `Policy.validate` (`go/internal/policy/patch.go:20-28`). When a check refuses, `policy.Load` returns an error.
- `LoadOrDefaults` then returns `failClosed()`, the compiled defaults (`go/internal/policy/core.go:126-141`). `ReloadFleetConfig` keeps the last fleet block (`go/internal/loopwave/loopwave.go:161-166`).
- ADR-0167 decision 13 keeps the flip-record check (C2) out of the loader, and decision 19 says that "the loop never refuses its own policy". Decision 13 does not cover a check between two keys, so the argument against such a check rests on the fail-closed evidence above.
- The adaptive window refuses its `enforce` unless the orchestrator block is at `enforce` (`fleet_orchestrator.go:105-107`). That check reads one block.

*Implication:* a check that reads two blocks turns a one-value rollback of the other block into a policy that does not load.

**M18** The transition of a pool does not carry its real width.

- The real width of a pool is `max(1, min(min(Target, Concurrency), Window()))` (`go/internal/fleet/pool.go:146-151`, `:229-234`).
- `PoolTransition` carries `Live`, `Target`, `Pending` and three flags, but no width (`:45-54`).
- An idle transition comes only while the pool is below its width (`:211-220`).
- `fill` launches a todo when the pool runs no lane, even when `Next` refuses (`:239-244`).

*Implication:* the decider needs the real width on the transition. Rule 2 of §5.2 cannot fire at an idle transition of one pool. A gate for two pools must be able to give 0 slots, because `width` and `fill` never give less than 1.

**M19** `runFork` mints the pool id (`cmd_loop_driver.go:276`), and `cycleLaunch.Pool` carries it (`go/cmd/evolve/cmd_fleet.go:160`). `dispatchPool` gives `poolRunner` only `launch.LaunchFn()` (`cmd_loop_window.go:189`). `orchestratorPool` gets only the loop iteration (`cmd_loop_orchestrator.go:84`). `integration.HeldBy(store, pool)` returns `held=false` when `pool` is itself the first enforce pool (`rollout.go:117-123`, the test `first != pool` at `:122`).
*Implication:* the record needs a new path for the minted id. The first-enforce test is `HeldBy(store, 0)`, then `held && by == id`.

**M20** A close does not always end a pool. A disk hold keeps the pool alive, and the pool admits again when the hold lifts (`waitingOnHold`, `go/internal/fleet/pool.go:125-127`). The brake is a file that the operator can release (`poolHalted`, `cmd_loop_orchestrator.go:71-73`). The idle cause checks the system halt, the disk hold, the brake and the cap, in this order (`idle_cause.go:53-62`).
*Implication:* a pool can close more than once. The record must re-arm when the pool opens again.

**M21** The wave record of a pool holds the policy stage, not the stage that the driver admitted. `admitStage` refuses `enforce` with a `RolloutError` or a `PoolHeldError` (`go/internal/integration/rollout.go:125-141`). `startDriver` then returns no run (`cmd_loop_driver.go:89-92`). The record takes its stage from `stageLabel`, which reads the policy (`go/internal/integration/driver.go:163-172`, `:258`).
*Implication:* the policy can say `enforce` while the driver of the pool does not enforce. Rule 3 must read the stage that the driver admitted.

**M22** The shadow evidence has a pool scope with a writer, but no scorer for T5a.

- `ledgerChain.Seal` opens the pool scope, writes one record, closes the scope and seals it (`go/cmd/evolve/cmd_integration_chain.go:26-45`). Each write of a wave record calls it (`go/internal/integration/chain.go:57-69`).
- `ScorerFor` gives the default scorer for each key (`go/internal/stageevidence/score.go:191-193`). That scorer reads only `would_hold`, `would_stop` and `would_skip` (`score.go:165-176`).
- `Outcome` has no halt field (`score.go:97-105`).

*Implication:* under the default scorer, a T5a record with `would_rotate` always scores 0 escapes and 0 false stops. T5a needs its own scorer and a pool outcome.

**M23** The decision version hashes the closure of the row and the policy subtree `subtreeOf(key)` (`go/internal/stageevidence/version.go:31-54`, `go/internal/gateregistry/seed_stages.go:149`, `:157-163`). For `fleet.orchestrator.continuous.stage` the subtree is `fleet.orchestrator.continuous`, which holds only the leaf `stage`.
*Implication:* a change of the stage value changes the version. The evidence count restarts at each change of the value.

**M24** Some steps end with the pool:

- `runFork` defers the driver end (`cmd_loop_driver.go:278`).
- `dispatchPool` defers the stop of the disk sentinel (`cmd_loop_window.go:186-188`).
- `orchestratedRun` defers the stops of oversight and host pressure (`cmd_loop_orchestrator.go:133-135`).
- `settlePool` reads all results of the pool for its halt decision (`cmd_loop_driver.go:321`).
- Each `batchReturn` in `run` returns from the loop at once (`cmd_loop_batch.go:113`, `:119`, `:127`).

*Implication:* at a rotation these steps must move to the goroutine of the closed pool. Each return must wait for the closed pools.

**M25** Three readers take the field `live` from the signals of more than one code.

- `lanetime.ReadStream` takes each `LOOP_ORCH_*` signal with the fields `live` and `target` as a slot sample (`go/internal/lanetime/read.go:197-206`). `SlotUse` and `IdleUse` give each sample the time up to the next sample (`go/internal/lanetime/slots.go:30-47`, `:73-79`). `IdleUse` counts that time as idle only for the codes `LOOP_ORCH_POOL_IDLE` and `LOOP_ORCH_POOL_UNDERFILLED` (`go/internal/lanetime/idle.go:9-25`). PQ8 (`go/internal/pipelinerates/waveflow.go:83`), `evolve wave latency` (`go/cmd/evolve/cmd_wave_latency.go:171`) and the T0 reading `base.idle` (T0 spec, D12) read these samples.
- `wave.PoolLive` takes the last `live` of each event of the loop run (`go/internal/wave/pool.go:64-73`).
- The soak meter takes the `live` of each event of its pool (`go/cmd/evolve/cmd_fleet_soak_pool.go:54-61`, `:84`).

*Implication:* a rotation record with `live` and `target` is a slot sample. When `transition` writes it after the idle signal, the record takes the time of the idle sample, and `IdleUse` does not count that time. In drain 1 of wave 194, the close at 22:03:07 had 1 free slot until the exit at 22:26:33 (M4). So about 0.39 `run_cap` slot-hours go out of the reading at that close alone. Synthesis.

## 4. Options, scored

| Option | What it does |
|---|---|
| O1. Remove the run cap | Set `run_max_lanes` high in `.evolve/policy.json`. No code. One pool runs for each loop process. |
| O2. Rotation with no drain | At a run-cap close, the loop starts the next pool at once. The next pool takes each slot that the closed pool frees. One ledger of live lanes serves both pools. The brake still drains. |
| O3. Tail fill | Keep the drain. During the drain, admit only the todos whose predicted lane time ends before the slowest live lane. |
| O4. A loop that outlives the wave | The loop never stops for a wave boundary. The boundary steps run beside live lanes, and a new loop process adopts the live lanes. |

Each score is from 1 (bad) to 5 (good). The scores are our judgment. The reasons are below the table.

| Criterion | O1 | O2 | O3 | O4 |
|---|---|---|---|---|
| C1 Removes the run-cap drain (G1) | 5 | 5 | 2 | 5 |
| C2 Removes the wave-boundary drain (G2) | 1 | 2 | 2 | 5 |
| C3 Keeps the halts between pools regular | 1 | 4 | 5 | 3 |
| C4 Shadow runs the decision of enforce (rule S2 of the shadow contract) | 1 | 5 | 3 | 3 |
| C5 Size of change and time to the first evidence | 5 | 3 | 3 | 1 |
| C6 Risk to live lanes and to the kill guards | 4 | 4 | 3 | 1 |
| C7 Reversibility | 5 | 5 | 5 | 2 |
| **Total** | **22** | **28** | **23** | **20** |

**Why each score.**

- **O1.** It is one value. But the halts of M8 then run once for each loop process, not once for each 20 launches. A zero-ship halt or a blocker halt then waits for the wave end. It has no stage key, so it has no shadow (C4).
- **O2.** Each halt of M8 still runs at each rotation, before the next pool admits. The cost is a ledger that two pools share and a class for each step (§5.4). The chain refresh and the CLI update wait for a drain (M9). It does not remove the wave-boundary drain, but its ledger is the base of phase B.
- **O3.** A lane needs about 5 h for each pass: `evolve wave latency --wave 194` prints 5h1m49s for agy and 5h40m54s for claude. The tails of M4 are 1 h 28 min and 2 h 8 min. So few todos fit, and a wrong prediction makes the drain longer.
- **O4.** It removes both drains. But a lane then outlives the loop that started it. That changes the lane lease, the reap path and the kill guards, and the new epoch fences the old driver (M14).

**Why O2 wins.** It removes the largest cause of M11 and keeps each halt at each rotation. Its shadow runs the exact decision of enforce. Phase B can extend the same ledger across two loop processes. Phase B is a later slice with its own ADR, because it changes the wave boundary of ADR-0148.

**What changes our mind.** If the two shadow waves of §6 show no reclaimable slot-hour, we keep the drain and stop T5a. If the halts cannot run at admission (slice S5), we choose O1 with the halts in the pool port `Halted`.

## 5. The design

### 5.1 Overview

At each close, at the stages `shadow` and `enforce`, the pool asks the decider for `rotate` or `drain`, and records the answer. Only a run-cap close can rotate. From slice S4, at enforce, a `rotate` makes `runFork` return at once. The closed pool runs on in its own goroutine, and that goroutine owns the steps that end with the pool. The loop runs the steps between pools. Then the next pool admits into each slot that the ledger frees.

```mermaid
flowchart TD
  X["lane exit, or a delivery at T2b enforce (BP4)"] --> O{"is the pool open?"}
  O -->|yes| A["admit by cell; the in-flight list comes from the ledger (S4)"]
  O -->|"first free slot after a close (CA5)"| D{"poolrotation.Decide"}
  D --> R[("LOOP_ORCH_ROTATION record")]
  D -->|"rotate, at enforce (S4)"| S["steps between pools, class live_safe"]
  D -->|"drain, or stage shadow"| W["drain, as today"]
  S --> N["the next pool admits while the ledger gate gives a free slot"]
  N --> A
  S -.-> E["closed pool goroutine: class pool_end steps after its last lane"]
  W --> Q["the next pool starts after the last exit"]
```

### 5.2 The decider

The decider is a set of pure functions in the new leaf package `go/internal/poolrotation`. The package imports no package of this module (AT8). The seed row of the key names `internal/poolrotation` as its closure (CA3). So each change of a rule below changes the decision version and restarts the evidence count (shadow contract §10.2, E4). The shapes are design names.

```go
package poolrotation

type Close string // "", run_cap, operator_stop, system_halt, disk_floor

type State struct {
    SystemHalt bool
    Held       bool
    Stopped    bool
    Capped     bool
}

func CloseOf(s State) Close

const (
    KindLaunched   = "launched"
    KindBackfilled = "backfilled"
    KindIdle       = "idle"
    KindHeld       = "held"
    KindExited     = "exited"
    KindResupplied = "resupplied"
    KindFloorHold  = "floor_hold"
)

type Tracker struct{ closed bool }

func (t Tracker) Observe(kind string, c Close) (Tracker, bool)

type Input struct {
    Close            Close
    Live             int    // the live sum of the loop
    Width            int    // the real width of the pool (M18)
    Integration      string // the integration stage of the closed pool
    FirstEnforcePool bool   // the closed pool is the first enforce pool of T2b
}

type Decision struct {
    Rotate bool   // the next pool starts now
    Free   int    // the slots that the next pool can take now
    Rule   string // the rule that decided
}

func Decide(in Input) Decision
```

**The cause of a close.** `CloseOf` checks the flags in this order: `system_halt`, `disk_floor`, `operator_stop`, `run_cap`. It gives `""` when no flag holds. This is the order of `idleCause` today (`idle_cause.go:53-62`). Slice S1 makes the first four cases of `idleCause` call `CloseOf`, so the order has one home, inside the closure.

**When a close starts.** `Tracker.Observe` takes the word of the `fleet.PoolTransitionKind`. It gives `true` for the first free transition with a close after the pool opens:

| Transition word | Close | Result |
|---|---|---|
| `launched`, `backfilled` | any | The pool is open. No record. |
| `idle`, `held` | `""` | The pool is open. No record. |
| `idle`, `held` | a cause | A record if the pool was open. The pool is then closed. |
| each other word | any | No change. |

The words are constants of `poolrotation`. So the map from a transition to its role sits inside the closure of the key. A change of the map then changes the decision version. `orchestrator` pins that each word equals its `fleet` kind (`TestRotation_TheKindWordsAreTheTransitionKinds`). A free transition is the first free slot after the close. A launch at the cap is an `admit`, so the record comes at the next free slot, not at the full pool.

**Where the tracker lives.** `orchestrator.Pool` is passed by value, and `transition` has a value receiver. So `Run` allocates the tracker as a pointer field, as it allocates `sysHalt`. `transition` runs only on the goroutine of `fleet.RunPool`, so the tracker needs no lock.

**The decision.** The rules apply in this order. The first rule that matches decides.

| Order | Rule | Condition | Decision |
|---|---|---|---|
| 1 | `stop` | the close is not `run_cap` | drain |
| 2 | `no_free_slot` | `Width` − `Live` is 0 or less | drain |
| 3 | `integration_not_enforce` | the integration stage of the closed pool is not `enforce` (Q1) | drain |
| 4 | `first_enforce_pool` | the closed pool is the first enforce pool (M13) | drain |
| 5 | `run_cap` | each other case | rotate, with `Free` = `Width` − `Live` |

A drain gives `Free` 0. `Decide` does not read the stage. Shadow and enforce run the same decision (shadow contract, rule S2). The stage only chooses what the loop does with the answer.

Rules 3 and 4 come after rules 1 and 2. So at shadow, a record with rule 3 or rule 4 marks a drain that only Q1 holds. The reader of slice S2 counts those drains as "reclaimable after T2b".

Rule 2 cannot fire for one pool, because an idle transition comes only below the width (M18). It is a defensive rule until slice S4, where `Live` counts both pools.

### 5.3 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| CA1 | The mode is the stage key `fleet.orchestrator.continuous.stage`. Slice S1 accepts `off` and `shadow`, and refuses `enforce` with the message "built in slice S4". Slice S4 adds `enforce`. The default is `off`. The field has its own type `policy.ContinuousStage`, as the conformance rule needs (`go/internal/gateregistry/stage_conformance_test.go:234-237`). | Plan D12; M16. ADR-0167 decision 3: the enforce branch must exist as a function value before the value `enforce` can mean something. | A key under `handoff`: one word then has two meanings (M16). A new value of `fleet.orchestrator.admission`: that key selects the optimistic admission (`go/internal/policy/fleet_orchestrator.go:12`, `:210-212`). `enforce` in S1: a value that does nothing. |
| CA2 | The loader reads only the orchestrator block for this key. The value `shadow` loads at each orchestrator stage, as the adaptive window `shadow` does (`fleet_orchestrator.go:105-107` checks only the adaptive `enforce`). From slice S4, the value `enforce` needs `fleet.orchestrator.stage: enforce`, checked in `FleetOrchestratorPolicy.validate` beside the adaptive-window check. In slice S1 the value `enforce` is refused with no condition (CA1). The loader never reads `fleet.integration.stage` for this key. Q1 holds at run time through rule 3 (CA12) and at flip time through the scorer (CA15). | The pool records only inside the orchestrated pool, which runs only at orchestrator `enforce` (`cmd_loop_window.go:178-183`). So `shadow` at an orchestrator `shadow` is inert and harmless. A check over two blocks breaks the one-value rollback of T2b and of the orchestrator (M17, review 3 finding 15). | A loader check on `fleet.integration.stage`: the T2b rollback (one value, T2b spec §7 step 2) then makes the policy fail to load. Each reader then gets the compiled defaults, and rule 3 never sees the rollback (M17, ADR-0167 decisions 13 and 19). |
| CA3 | The decider is the package `go/internal/poolrotation`: `CloseOf`, `Tracker` and `Decide`. It imports no package of this module. The seed row names `internal/poolrotation` as its closure. `idleCause` calls `CloseOf`. | Shadow contract §4.3: a decider in its own package has a small closure, so its version digest changes only when the decider changes. ADR-0167 rule S5: a rule that two features share has one predicate. | The rules in `orchestrator`: each change of that package then resets the evidence count. The close order in two places: they can drift. |
| CA4 | Only a run-cap close can rotate. The brake, a system halt and the disk hold drain as today. | The brake means "stop new launches" ([wave-operations](../operations/wave-operations.md) §4), and the operator uses it to stop on a fault. | A rotation at each close: the brake then no longer stops the loop. |
| CA5 | The pool writes one `LOOP_ORCH_ROTATION` record each time `Tracker.Observe` gives `true` (§5.2). The pool re-arms when it opens again: at a launch, at a backfill, or at a free transition with no close. So a pool that a disk hold closes, and that the run cap closes later, writes two records. The tracker observes each transition at each stage, so a change of the stage loses no close. | M20. Rule S2 of the shadow contract: shadow and enforce run one decision. The reader of S2 counts closes with the same rule, so the coverage of §6 compares like with like. | One record at the first close only: a later run-cap close then has no record, and the coverage falls below 1.0. A record at each idle transition: the decision changes only at a close, so more records add no fact. |
| CA6 | From slice S4, at enforce, `runFork` returns at the close when `Decide` gives `Rotate`. The closed pool runs on in its own goroutine. That goroutine owns each `pool_end` step of §5.4: the driver end, the sentinel stop, the oversight and host-pressure stops, and the halt decision of `settlePool`. The loop ends only after each closed pool ends. Each `batchReturn` of `run` first waits for the closed pools, and `loop-stop --wait` waits for all of them. | M5, M6, M24 | A new pool inside `fleet.RunPool`: the pool id, the driver and the steps of M8 belong to the loop, not to the scheduler. The `defer` of today at the rotation: it ends the driver, the sentinel and the oversight of a pool whose lanes still run (M24). |
| CA7 | From slice S4, one ledger of live lanes serves each pool of the loop. It gives admission the in-flight list and the holds of each live lane, so `AdmitByCell` sees the cells of a closed pool. It gives the live sum to the width file and to the field `live` of the idle signals. A new hook of `fleet.PoolConfig` (design name `Free`) gives the free slots of the loop, and `fill` admits only while it is above 0. The hook `Kick` wakes the next pool at each exit of a lane of the closed pool (`fleet/pool.go:26`). The ledger holds one system-halt flag for all pools. | M14, M18 | A width file for each pool: each lane then reads a wrong CPU share. The own lanes as the in-flight list: the next pool then admits a todo that edits the cells of a live lane. The hook `Window` alone: `width` never gives less than 1, and `fill` launches when the pool runs no lane (M18). The live sum can then reach 6. |
| CA8 | The steps between pools keep their order. Each step has one of three classes. A `live_safe` step runs at a rotation beside live lanes. A `quiet_only` step waits for the next drain or for the wave boundary. A `pool_end` step runs in the goroutine of the closed pool after its last lane ends. §5.4 gives the class of each step, and a guard test fails when a step has no class (AT29). | M8, M9, M24 | Skip all steps at a rotation: the halts then wait for the wave end, as in O1. |
| CA9 | From slice S5, the halts between pools also run as a predicate at each admission of the next pool. So a halt that a lane of a closed pool causes stops the next admission, not only the next rotation. Each halt splits into a predicate and its action. The action still runs at the next rotation. | The halts read the results of a drained pool today (M8). After a rotation, the next pool admits before the lanes of the closed pool end. | A halt check at rotations only: up to five new lanes can start before the halt sees the result. |
| CA10 | A rotation never raises the live sum above the target. `Free` is `Width` − `Live`. `Width` is the real width of the pool, which the new field `fleet.PoolTransition.Width` carries from `p.width()` (M18). From S4, `Live` counts the lanes of each pool, and the gate of CA7 enforces it. T5a adds no slot. | Q2, G4 | `Width` as `min(fleet.count, window)`: when `fleet.concurrency` is below `count`, `Free` then exceeds the real width. A width for each pool: two pools then hold up to two targets of lanes. |
| CA11 | The loop reads the stage at each close, through a port of the form `func() (string, error)`. `cmd/evolve` builds it over `policy.Load`, not `LoadOrDefaults`. When the load fails, the pool writes one WARN, does not call `Decide` and drains. An error from the other two ports has the same result (see "Port failures" below). A pool with no ports writes no record, so the pool tests of today keep their events. A change of the stage takes effect at the next close. | G7. The port returns a string, because `orchestrator` imports no `policy` in its non-test files and keeps its own stage words (`go/internal/orchestrator/orchestrator.go:13-14`). | The stage of the FleetConfig at the pool start (`cmd_loop_orchestrator.go:84-106`): a change then waits for the next pool, and the record shows a stale stage. `LoadOrDefaults`: a broken policy then reads as the compiled defaults. |
| CA12 | Rule 3 reads the integration stage of the closed pool. In slice S1 the port reads the policy, as `integrationStage` does (`cmd_loop_driver.go:170-172`). From slice S3, the port reads the stage that the driver of the closed pool admitted. The driver keeps the stage that passed `admitStage`. A pool with no driver run gives `none`. When T2b pins the stage for each pool (T2b BP16), the admitted stage is that pin. | Q1 holds for each pool. M21. | The policy value only: a pool whose driver refused `enforce` with a `RolloutError` then rotates while T2b does not enforce. The wave record: it holds the policy stage too (M21). |
| CA13 | Phase A does not change `go/internal/mergewindow/earlyboundary.go`, `go/internal/admission/admission.go` or `go/internal/loopwave/admission.go`. The early boundary is a verb of the wave boundary (M15, phase B). Admission keeps its rule and takes the longer in-flight list through its parameter `inFlight` (`admission.go:77`). `shadowAdmission` serves the barrier wave of orchestrator stage `shadow` (`loopwave/admission.go:33-48`), and the live stage is `enforce`. | The plan lists these files for T5a. We found no change that phase A needs in them. | A change of the admission rule: T5a changes when a slot opens, not which todo takes it. |
| CA14 | The record carries the minted pool id. `launch.Pool` goes through `dispatchPool` into the run context (`withPoolID`), and `orchestratedRun` reads it (`poolIDOf`) into a new field `orchestrator.Pool.ID`. This keeps the signatures of `poolRunner`, `orchestratedRun` and `orchestratorPool`, which about 35 tests call. A pool with no id in its context has id 0. The first-enforce port is `by, held, err := integration.HeldBy(store, 0)`, then `held && by == ID`. | M19 | The loop iteration as the id: it is not the pool id of the wave record. `HeldBy(store, ID)`: it gives `held=false` for the first enforce pool itself, so rule 4 never fires. |
| CA15 | From slice S3, the record is also evidence in the chain of its pool scope, with the decision version of its row. The writer works as `ledgerChain.Seal` does: it opens the scope, writes the one record and closes the scope (M22). The last wave-record seal of the driver comes after the record, so it covers the record. A T5a scorer replaces the default scorer for this key, with the escape and false-stop rules of §6. It counts a record toward `MinDecisions` only when its field `integration` is `enforce`. So `evolve stage verify` cannot give `ready` before T2b enforces, and the flip refuses (shadow contract §6.1, condition 2). | ADR-0167 E1, E4 and S4. M22. | Signals only: they are not tamper-evident, and no verdict reads them. The default scorer: it scores 0 escapes and 0 false stops for each record (M22). A flip check that reads the T2b flip record: the flip verb has no rule that reads another key. The scorer rule gives the same guard through the existing verb. |
| CA16 | The rotation record carries no field that a reader of today takes. It has no field `live` and no field `target`. The live sum, an input of `Decide`, goes in the new field `live_sum`. So `lanetime.ReadStream` skips the record, because its `live` is empty (`read.go:197`), and `wave.PoolLive` does not see it. The soak pool sets no stage port, so it writes no record (CA11). AT30 pins that the samples do not change. | M25. Slice S1 only records, so it must not change a reading of today. The idle reading by cause is the baseline of row A4 and the measure of G1. | (a) Write the record before the idle signal: the reading then depends on the order of two writes in `transition`. A later change of that order moves idle time with no error. (b) `lanetime.ReadStream` skips the code `LOOP_ORCH_ROTATION`: S1 then changes a reader of today, and `wave.PoolLive` and the T0 reader each need the same skip. |

**Port failures (CA11).** The record reads three ports: the stage, the integration stage and the first enforce pool. They are the fields of `orchestrator.RotationPorts`. `HeldBy` returns an error when it cannot read a pool record (`rollout.go:96-120`). An error from any port publishes one `LOOP_ORCH_ROTATION_PORT_FAILED` (WARN).

The fields are `pool`, `port` and `error`. The port is `stage`, `integration` or `first_enforce`. The pool then writes no record, does not call `Decide` and drains.

`TestRotation_AFailedPortWritesOneWarnAndNoRecord` covers the three ports with fake ports. The tests of `cmd/evolve` cover the stage port and the first-enforce port. No policy file can make the integration port fail.

### 5.4 The steps between pools

The table gives the class of each step of M8, in the order of the code. "To verify in S4" marks a class that a test of slice S4 must prove before enforce.

| Step | Where | Class | Reason |
|---|---|---|---|
| Pool tally and halt decision | `settlePool`, `cmd_loop_driver.go:318-323` | `pool_end` | It reads each result of the closed pool (M24). At a rotation, the shared halt flag of CA7 stops the next admission first. |
| Escalation boundary | `cmd_loop_driver.go:324` | `live_safe`, to verify in S4 | It stages escalation items. |
| State check | `cmd_loop_window.go:42` | `live_safe` | It acts only on a dead owner (M9). |
| Blocker breaker halt | `:43-47` | `live_safe`; an admission predicate from S5 | CA9 |
| Zero-ship halt | `:48-52` | `live_safe`; an admission predicate from S5 | CA9 |
| Brake | `:53-55` | `live_safe` | The brake closes the next pool too (CA4). |
| Probes: CLI health canaries, the usage probe and the lane times | `go/cmd/evolve/cli_usage_probe.go:20-27`, called at `cmd_loop_window.go:89` | `live_safe`, to verify in S4 | A canary adds one model call beside the live lanes. |
| Main sync | `cmd_loop_window.go:92` | `live_safe`, to verify in S4 | The LF spec lists the main sync among the readers that change at `local` (LF spec, reader table, row 8). T5a enforces only at `local`, through T2b. |
| CLI update | `:101`, `go/cmd/evolve/cmd_loop_cliupdate.go:124-139` | `quiet_only` | It changes the CLI binaries that live panes run. |
| Dossier publish | `cmd_loop_window.go:104` | `live_safe`, to verify in S4 | It writes the dossiers of ended cycles. |
| Usage hold | `:60-62` | `live_safe`; an admission predicate from S5 | CA9 |
| Config reload | `:64` | `live_safe` | The next pool reads the new config. The closed pool keeps its own. |
| Chain refresh | `:65-72` | `quiet_only` | It skips with `lane_active` at each rotation (M9). So it waits for a drain, and the record names it in `deferred`. |
| Disk halt | `cmd_loop_driver.go:211` | `live_safe` | The disk hold also acts in the pool, through `Hold`. |
| Supply census | `takeSupply`, `cmd_loop_driver.go:214` | `live_safe`, to verify in S4 | It reads the inbox while the lanes of the closed pool hold claims. |
| First-enforce hold | `waitFirstEnforcePool`, `cmd_loop_driver.go:226-251`, called at `:273` | `live_safe` | It waits only while the first enforce pool runs, and rule 4 drains the close of that pool. |
| Pool id | `mintPoolID`, `cmd_loop_driver.go:276`, `go/cmd/evolve/cmd_loop_pool_id.go:12-26` | `live_safe`, to verify in S4 | It allocates a cycle number while lanes allocate theirs. |
| Driver start | `startDriver`, `cmd_loop_driver.go:277`, `:76-94` | `live_safe` only after R-T2b.2 | A second driver claims the epoch beside the driver of the closed pool (M14). |
| Driver end | the `defer` at `cmd_loop_driver.go:278` | `pool_end` | M24 |
| Disk sentinel | `dispatchPool`, `cmd_loop_window.go:186-188` | `pool_end` | Each pool keeps its own sentinel and its own hold value until its last lane ends. The next pool does not replace the hold that a closed pool reads. |
| Oversight and host pressure | `orchestratedRun`, `cmd_loop_orchestrator.go:133-135` | `pool_end` | The closed pool keeps its oversight until its last lane ends. The gate of CA7 bounds the live sum, so two host-pressure windows cannot add a lane. |

A `quiet_only` step that waits adds its name to the field `deferred` of the rotation record. It runs at the next drain or at the wave boundary.

### 5.5 Signals

| Code | Home | When | Fields |
|---|---|---|---|
| `LOOP_ORCH_ROTATION` (new) | `orchestrator`, beside `LOOP_ORCH_POOL_IDLE` (`go/internal/orchestrator/orchestrator.go:29`, `:65`) | At each close of CA5, at the stages `shadow` and `enforce` | `pool`, `stage`, `applied`, `would_rotate`, `would_free`, `rule`, `cause`, `live_sum`, `width`, `integration`, `first_enforce_pool`, `deferred` |
| `LOOP_ORCH_POOL_IDLE`, `LOOP_ORCH_POOL_UNDERFILLED` | exist (`orchestrator.go:29`, `:42`) | No change of trigger | From S4, `live` is the live sum (CA7). |

The rotation record has no field `live` and no field `target`, so no reader of today takes it as a slot sample (CA16, M25). The field `applied` is `false` in slices S1 to S3, because no stage acts. From slice S4, `applied` is `true` only at `enforce` when the loop rotates. The fields follow the precedent of `LOOP_ORCH_HOST_PRESSURE`, which has `stage` and `applied` (`orchestrator.go:85`). They also follow the rule of `would_*` fields of the conformance test (`stage_conformance_test.go:244-247`). Slice S1 regenerates `docs/architecture/signal-codes.md` with `evolve signals codes generate`, so `evolve signals codes check` passes.

### 5.6 Policy keys

| Key | Values | State |
|---|---|---|
| `fleet.orchestrator.continuous.stage` | `off`, `shadow`; `enforce` from S4 | New. The default is `off`. The `orchestrator` block decodes strictly (`fleet_orchestrator.go:69-81`). The value `shadow` loads at each orchestrator stage. From S4, `enforce` needs `fleet.orchestrator.stage: enforce` (CA2). The key gets a seed row in `gateregistry`, with the signal, the emit site and the closure `internal/poolrotation`, as the adaptive window has (`go/internal/gateregistry/seed_stages.go:92-98`). |
| `fleet.orchestrator.run_max_lanes` | integer | Exists. No change. At enforce it sets the rotation point, not a drain. |
| `fleet.count` | integer | Exists. The live value is 5 (M7). T5a never opens more slots than this value. |

The plan adds no feature flag and no environment control value (plan D12).

### 5.7 Failure modes

| Failure | What the loop does | Record |
|---|---|---|
| The brake goes on while a closed pool runs | Both pools stop admission. Their lanes finish. | Idle `operator_stop` |
| A lane of a closed pool exits with the system-halt code | The shared flag stops the admission of the next pool. Both pools drain. | `CodeHaltDraining` (exists, `orchestrator/pool.go:118-123`) |
| The policy does not load at a close | The pool writes one WARN, does not call `Decide`, and drains (CA11). | No rotation record, so the coverage of §6 falls. |
| T2b rolls back to `shadow` (one value) | The policy still loads, because the loader does not read `fleet.integration.stage` for this key (CA2). Rule 3 drains each next close, with no step of the operator. | Rule `integration_not_enforce` |
| The driver of a pool refuses `enforce` (`RolloutError`, `PoolHeldError`) | From S3, rule 3 drains the close of that pool (CA12). | Rule `integration_not_enforce` |
| The operator rolls `fleet.orchestrator.stage` back to `shadow` | The policy still loads, because `continuous.stage: shadow` needs no orchestrator stage. The pool of the loop is then the barrier wave, which writes no rotation record. | None. From S4, a `continuous.stage` of `enforce` must go to `shadow` or `off` in the same edit, as the adaptive window needs for its `enforce` (`fleet_orchestrator.go:105-107`). |
| A `quiet_only` step waits for many rotations | It runs at the next drain or at the wave boundary. | The field `deferred`, counted by the reader |
| The loop gets an interrupt while a closed pool runs | The interrupt return waits for each closed pool, as each `batchReturn` does (CA6). The loop ends after the last pool. | The stop path of today |

### 5.8 Files

The column "Protected" names the fragment of `ProtectedSurfaceManifest` (`go/internal/guards/integrity_surface.go`) that matches the file. A slice that changes a protected file is a console build.

| File | Change | Slice | Protected |
|---|---|---|---|
| `go/internal/poolrotation/` (new package) | `CloseOf`, `Tracker`, `Decide`, their tests, the import guard (AT8) and the decision guard (AT21) | S1 | no |
| `docs/architecture/packages/internal-poolrotation.md` (new) | The package note | S1 | no |
| `go/internal/policy/fleet_continuous.go` (new) | `ContinuousStage` and its values | S1, S4 | no |
| `go/internal/policy/fleet_orchestrator.go` | The field `Continuous` and the call of its `validate` (S1). The check of CA2 for `enforce` (S4). | S1, S4 | no |
| `go/internal/policy/stage_keys.go` | The reader of the key in `stageReaders` (`:163-219`) | S1 | yes: `/go/internal/policy/stage_keys` (`integrity_surface.go:274`) |
| `go/internal/policy/stage_keys_test.go` | A row in `effectiveStageDefaults` (`:19`) and in `effectiveStageProbes` (`:83`) | S1 | yes: the same fragment |
| `go/internal/gateregistry/seed_stages.go` | The seed row (S1). The enforce function value (S4). | S1, S4 | yes: `/go/internal/gateregistry/` (`integrity_surface.go:270`) |
| `go/internal/gateregistry/stage_conformance_test.go` | The pin row, as the adaptive window has (`:487`) | S1 | yes: the same fragment |
| `go/internal/gateregistry/stage_contract_ratchet.json` | One new entry (S1). The promotion numbers (S3). | S1, S3 | yes: the same fragment |
| `go/internal/orchestrator/rotation.go` (new) | `CodeRotation`, its registration and the emit site | S1 | no |
| `go/internal/orchestrator/pool.go` | The fields `ID`, the stage port, the integration port and the first-enforce port; the call in `transition` (`:155-193`) | S1 | no |
| `go/internal/orchestrator/idle_cause.go` | The first four cases call `poolrotation.CloseOf` (`:53-62`) | S1 | no |
| `go/internal/fleet/pool.go` | The field `Width` of `PoolTransition` (`:45-54`), set in `emit` (`:197-201`) (S1). The gate hook of CA7 (S4). | S1, S4 | no |
| `go/internal/fleet/pool_hooks_test.go`, `go/internal/fleet/pool_resupply_test.go` | `TestRunPool_EachTransitionNamesItsKindAndItsTodo` and `TestRunPool_EachResuppliedTodoIsNamedByOneTransition` compare whole transitions with `reflect.DeepEqual`. Their `want` values gain `Width: 1`. | S1 | no |
| `go/internal/repocontract/repocontract.go` | One selection: the whole-tree test `TestNoDecisionBuiltOutsideTheDecider` of AT21 must be in `TreeReadingTests()`. This only adds a test to the ship gate. | S1 | yes: `/go/internal/repocontract/repocontract.go` (`integrity_surface.go:287`) |
| `go/.apicover-enforce` | One line for `./internal/poolrotation`, which `TestApicoverEnforce_CoversEveryInternalPackage` requires. This only adds a package to the gate. | S1 | no |
| `go/cmd/evolve/cmd_loop_rotation.go` (new), `go/cmd/evolve/cmd_loop_batch.go` | The ports, the pool id in the context, and the seam `poolPlan` for a test of `dispatchPool` | S1 | no |
| `go/cmd/evolve/cmd_loop_window.go` | `launch.Pool` through `dispatchPool` and `poolRunner` (`:178-189`) (S1). The step classes (S4). | S1, S4 | no |
| `go/cmd/evolve/cmd_loop_orchestrator.go` | The pool id and the three ports in `orchestratedRun` and `orchestratorPool` (`:84-137`) (S1). The goroutine of the closed pool (S4). | S1, S4 | no |
| `docs/architecture/signal-codes.md` | Regenerated for the new code | S1 | no |
| `docs/architecture/wave-orchestrator.md` | §13: one key row and one signal row (S1). §7: the amendment of the cap reason (S4). | S1, S4 | no |
| The package notes `internal-orchestrator.md`, `internal-policy.md`, `internal-fleet.md`, `internal-gateregistry.md` and `cmd-evolve.md` under `docs/architecture/packages/` | The new fields, the new code and the new seed row | S1 | no |
| `go/internal/lanetime/`, `go/cmd/evolve/cmd_wave_latency.go` | The rotation block of the report and X(N) | S2 | no |
| `go/internal/stageevidence/score.go` | The T5a scorer, its entry in `ScorerFor` (`:191-193`) and the pool outcome | S3 | yes: `/go/internal/stageevidence/` (`integrity_surface.go:271`) |
| A new `go/cmd/evolve/cmd_loop_rotation_evidence.go` | The evidence writer over the pool scope | S3 | no |
| `go/internal/integration/driver.go`, `go/cmd/evolve/cmd_loop_driver.go` | The admitted stage (S3). The return at the close (S4). | S3, S4 | no |
| `go/cmd/evolve/cmd_loop_batch.go` | Each `batchReturn` waits for the closed pools | S4 | no |
| `cmd_loop_window.go` and the files of each halt | The halt predicates at admission | S5 | to check in the design of S5 |
| `go/internal/mergewindow/earlyboundary.go` | The advice of phase B | S6 | no |
| `go/internal/admission/admission.go`, `go/internal/loopwave/admission.go` | No change (CA13) | none | no |

`go/internal/policy/patch.go` does not change. The check of CA2 sits in the orchestrator block, which `UnmarshalJSON` validates (`fleet_orchestrator.go:69-81`). `rotation.go` starts no goroutine and no process, so the protected process guard of the package (`go/internal/orchestrator/guard_test.go`, `integrity_surface.go:95`) holds unchanged. The protected test `go/internal/orchestrator/family_holds_test.go` (`integrity_surface.go:322`) does not change either. It builds each `fleet.PoolTransition` with keyed fields and sets no stage port, so the new field and the new record do not reach it.

`go/internal/lanetime` does not change in S1 (CA16). The test AT30 imports it in a test file of `orchestrator`. `lanetime` imports only the standard library, so the import makes no cycle.

## 6. Shadow measurement and the enforce bar

**What shadow records.** From slice S1, the pool writes one `LOOP_ORCH_ROTATION` at each close of CA5, with `applied=false`. The pool drains as today. From slice S2, `evolve wave latency` prints a rotation block for each wave. From slice S3, each record is also chained evidence (CA15). Only the records from S3 count toward the bar.

| Measure | Definition |
|---|---|
| Closes | The closes of the wave, by cause. A close is the first idle or held signal with a close cause after the pool opens. The pool opens at a `LOOP_ORCH_LANE_LAUNCHED` signal, at a `LOOP_ORCH_LANE_BACKFILLED` signal, or at an idle or held signal whose cause is not a close cause. This is the rule of `Tracker.Observe` (§5.2), so the emitter and the reader count the same closes. |
| Coverage | The closes with a rotation record of the same pool, over the closes. From S3, only records of the current decision version count. |
| Reclaimable slot-hours | For each close whose record has `would_rotate=true`: the idle slot-hours from the close to the end of the drain. The end is the earlier of two events: the first idle signal with the cause `operator_stop`, `system_halt` or `disk_floor`, and the next pool start. At each moment, the free slots count only up to the admissible supply at the next pool start (M4). |
| Reclaimable after T2b | The same sum for the records with the rule `integration_not_enforce` or `first_enforce_pool` |
| Deferred steps | The count of `quiet_only` steps that waited, by step |
| Halt lag | The records with `would_rotate=true` where a loop halt followed at the same rotation (`emitLoopHalt`, `cmd_loop_window.go:97`, `:115`, `:130`) |
| X(N) | For N = 1 to 5: the ships of the wave that landed while the live sum was N, over the hours at live sum N. The live sum comes from the field `live` of the `LOOP_ORCH_*` signals (M3). A ship counts at the live sum just before it lands. Parks do not count, as for X in plan §8 (D11). |

X(N) is the input that plan §10 (Q2 status) names for the spend question. The plan component T5c fits the curve. Q2 keeps N at 5 or less, so T5a gives at most five points.

**A worked example: wave 194 in the shape of the report.** Wave 194 ran with T2b at shadow, so rule 3 decides each run-cap close. By the rule of the closes, wave 194 has two closes: 22:03:07 and 14:12:38. At 17:22:27 the cause changes to `operator_stop`, but the pool did not open in between, so that is not a new close.

- Drain 1 runs from its close to the next pool start at 00:57:29. Its 9.04 slot-hours count as reclaimable after T2b.
- Drain 2 runs from its close to the first `operator_stop` idle at 17:22:27. Its 4.70 slot-hours count. The 16.93 slot-hours after the brake do not count.

The reader thus prints 13.74 slot-hours reclaimable after T2b, 0 reclaimable now and coverage 1.0. Synthesis, from M3 and the rules of §5.2.

If phase A removes those 13.74 slot-hours, the idle time of wave 194 falls to 16.93, and U rises from 0.803 to 0.891. This is an upper bound. At enforce the next pool keeps five lanes live, so the brake of drain 2 then drains five lanes, not two. Synthesis.

**The enforce bar.** The plan sets two full waves of verified green shadow, and this design keeps it. A wave has about two run-cap closes (M3 has two), so two waves give about four decisions and real halts to score. The flip of `fleet.orchestrator.continuous.stage` to `enforce` needs each of these:

1. **Q1.** `fleet.integration.stage` is `enforce` on the verified record of T2b (T2b spec §6). The first enforce pool of T2b ended (M13).
2. **The build.** Slices S1 to S5 are built, and their tests pass.
3. **The sample.** Two full waves ran with T5a at `shadow`, and the driver of each pool admitted `enforce` (CA12). The scorer counts only those records (CA15).
4. **The coverage.** Each close of the two waves has one chained record of the current decider version. The coverage is 1.0, the bar that T0 sets for its measures (T0 spec D17).
5. **The scores.** The T5a scorer of slice S3 scores each decision against its outcome (rule S4 of the shadow contract):
   - an **escape** is a record with `would_rotate=true` whose rotation then halts, where the predicate of S5 did not hold the admission first;
   - a **false stop** is a record with `would_rotate=false` at a run-cap close where each input of §5.2 allows a rotation. `Decide` is pure, so a false stop marks a wire fault.
   Escapes are 0, and false stops are 0.
6. **The slots.** Each `live` of a `LOOP_ORCH_*` signal and each `live_sum` of a rotation record is at most `fleet.count` (G4).
7. **The gain.** Each wave has more than 0 reclaimable slot-hours. The report prints the value beside the plan target of under 15 idle slot-hours. Plan §8 marks that target as an assumption.
8. **The chain.** `evolve stage verify fleet.orchestrator.continuous.stage` returns `ready` on an intact chain (shadow contract §6.1). Slice S3 gives the chain and the scorer.

**The flip.** It follows §6.1 of the shadow contract, at a wave boundary. The operator runs `evolve stage flip`. After the flip, the T0 idle reading (`base.idle`) of each enforce wave gives the `run_cap` idle slot-hours, and the target is 0. The `LOOP_ORCH` samples give U, and the plan target is a rise from 0.80 toward 0.90 (plan §8).

The flip changes the value of the subtree `fleet.orchestrator.continuous`, so the decision version changes (M23). The flip reads the verdict before it writes the value (shadow contract §6.1), and no rule of T5a reads the verdict after the flip. So the new version does not block the flip.

## 7. Rollback

1. Set `fleet.orchestrator.continuous.stage` to `shadow` in `.evolve/policy.json`. No loop stop is needed. The policy loads, because `shadow` is valid at each orchestrator stage (CA2).
2. The loop reads the stage at the next close (CA11). That close drains as today.
3. A closed pool keeps its lanes and its record. Its lanes finish, and no lane stops.
4. To stop the records too, set `off`.

A rollback moves no main, stops no lane and changes no record. A rollback of T2b is also one value, and the policy still loads (CA2, AT5). Rule 3 then rolls T5a back, with no step of the operator (§5.7). A rollback of `fleet.orchestrator.stage` to `shadow` leaves the policy loadable and needs no second edit (§5.7).

**Triggers.** Roll back when one of these shows in an enforce wave:

- a live sum above `fleet.count` (G4);
- an escape: a halt at a rotation that the predicate of S5 did not hold first;
- a `quiet_only` step that waits for more than one wave.

## 8. Red-first acceptance tests

The inbox item `throughput-t5a-continuous-admission` (created 2026-11-30T15:48:20Z) is in the console queue, not in the repository. Its acceptance rows A1 to A7, quoted in short:

| Row | Quote |
|---|---|
| A1 | "proves that a lane that enqueues releases its slot, and that the pool does not drain at a boundary" |
| A2 | "the pool admits a new item into a released slot while other lanes land, so the pool has no global quiet point" |
| A3 | "the slot count stays at 5: no slot above 5 opens before operator decision Q2 returns" |
| A4 | "Before enforce, a T0 wave reading gives the idle slot-hours by cause. The wave 194 baseline is 30.67 idle slot-hours (19.7% of slot time)." |
| A5 | "After enforce, LOOP_ORCH samples show that U rises from 0.80 toward 0.90" |
| A6 | "This item enforces only after T2b enforces (operator decision Q1, 2026-11-30)" |
| A7 | "A test proves that the rollback value restores the boundary drain. Changed functions at 100% coverage." |

The plan gives the red test of T5a in its section 6.1: "A lane that enqueues releases its slot. The pool does not drain at a boundary." The first half is the T2b pin AT8 (T2b BP4). The second half is AT12 below.

Each test below is red before its slice, for the reason in the fifth column. The kind column has three values:

- `behavior`: the test is red because of a change of behavior;
- `pin`: the test passes today and guards a behavior that exists;
- `guard`: the test checks a structure.

| Id | Test (behavior) | Package | Kind | Red today because | Rows | Slice |
|---|---|---|---|---|---|---|
| AT1 | A run-cap close, integration `enforce`, not the first enforce pool, live 3, width 5: `Rotate`, `Free` 2, rule `run_cap`. | `poolrotation` | behavior | No decider exists. | A2 | S1 |
| AT2 | The closes `operator_stop`, `system_halt` and `disk_floor` each give a drain with rule `stop`, for each value of the other inputs. `CloseOf` gives `system_halt` when all four flags hold, and `run_cap` when only `Capped` holds. | `poolrotation` | behavior | No decider exists. | A2 | S1 |
| AT3 | Integration `shadow` gives a drain with rule `integration_not_enforce`. The first enforce pool gives a drain with rule `first_enforce_pool`. A close with both inputs gives `integration_not_enforce`. | `poolrotation` | behavior | No decider exists. | A6 | S1 |
| AT4 | The other inputs are those of AT1. For each live count from 0 to the width, `Free` is the width minus the live count, and never less than 0. At width 5 it is never above 5 minus the live count. Live equal to width gives rule `no_free_slot`. | `poolrotation` | behavior | No decider exists. | A3 | S1 |
| AT5 | The policy accepts `continuous.stage: shadow` with `fleet.orchestrator.stage: enforce` and `fleet.integration.stage: shadow`. A one-value T2b rollback from `enforce` to `shadow` leaves `policy.Load` with no error. The policy refuses `enforce` with the message "built in slice S4". It accepts `shadow` with `fleet.orchestrator.stage: shadow` too (review 3, finding 15), and it refuses the value `maybe`. With no key, the stage is `off`. | `policy` | behavior | The strict decode refuses the unknown key `continuous` (`fleet_orchestrator.go:69-81`). | A6, A7 | S1 |
| AT6 | A pool at stage `shadow`, target 2 and run cap 3 runs with fake launches. It gives one `LOOP_ORCH_ROTATION` at the close, with `applied=false`, the decision of `Decide` and the width of the transition. The pool still drains: `Run` returns after the last exit. | `orchestrator` | behavior | No rotation signal exists. | A4, A7 | S1 |
| AT7 | At stage `off`, the same pool gives no rotation record and drains. | `orchestrator` | pin | The drain of today exists (M5). | A7 | S1 |
| AT8 | `poolrotation` imports no package of this module. | `poolrotation` | guard | The package does not exist. | A6 | S1 |
| AT9 | The seed row of the key names the signal, the emit site, the fields and the closure `internal/poolrotation`. `TestRegistryRatchet` passes with one added ratchet entry, and the violation baseline does not grow. | `gateregistry` | guard | The row does not exist. | A6 | S1 |
| AT10 | `orchestratorPool` gets the minted pool id and the three ports. (a) A fake `WaveStore` holds the closed pool as the first enforce pool. The record has rule `first_enforce_pool` and `pool` equal to the minted id. (b) The stage port gives `off` at the pool start and `shadow` at the close: the record has `stage=shadow`. (c) to (e): a failure of each port gives a port failure and no record (see "Port failures"). | `cmd/evolve`, `orchestrator` | behavior | No wiring exists. | A4 | S1 |
| AT11 | A fixture has the shape of wave 194: the idle series of M3, and one record at each close with rule `integration_not_enforce`. The records have the fields of §5.5. The reader prints 13.74 slot-hours reclaimable after T2b, 0 reclaimable now and coverage 1.0. `IdleUse` over the fixture gives the same `run_cap` slot-hours as over the fixture with no records. | `lanetime` | behavior | No reader exists. | A4 | S2 |
| AT12 | A journey at enforce: target 5, run cap 6, fake T2b deliveries end the lanes. At the close, the next pool starts with the free slots. At each exit of a lane of the closed pool, the next pool fills that slot. The live sum is never above 5. It never reaches 0 while the supply holds an admissible todo. | `cmd/evolve` | behavior | `runFork` waits for the last lane (M6). | A1, A2, A3 | S4 |
| AT13 | A todo whose cell a lane of the closed pool holds waits. It launches after that lane exits. | `orchestrator` | behavior | Admission sees the lanes of its own pool only (M14). | A2 | S4 |
| AT14 | The width file holds the live sum of both pools. | `orchestrator`, `fleet` | behavior | Each pool writes its own count (M14). | A3 | S4 |
| AT15 | A lane of the closed pool exits with the system-halt code. The next pool admits no more todos. | `orchestrator` | behavior | The halt flag belongs to one pool (M14). | A2 | S4 |
| AT16 | At a rotation with live lanes, the CLI update and the chain refresh wait, and the record names both in `deferred`. | `cmd/evolve` | behavior | No step has a class. | A2 | S4 |
| AT17 | The stage changes to `shadow` while a closed pool runs. The next close drains, the lanes of the closed pool finish and no lane stops. | `cmd/evolve` | behavior | No rotation exists. | A7 | S4 |
| AT18 | A zero-ship streak that a lane of the closed pool completes holds the next admission of the next pool. | `cmd/evolve` | behavior | The halt runs only between pools (M8). | A2 | S5 |
| AT19 | A loop with two live pools ends only after both pools end. `loop-stop --wait` waits for both. A halt `batchReturn` also waits for both, and the driver of the closed pool ends after its last lane. | `cmd/evolve` | behavior | The loop runs one pool at a time (M6, M24). | A1 | S4 |
| AT20 | A disk hold closes the pool, the hold lifts, the pool launches again, and then the run cap closes it. The pool writes two records. The last one has cause `run_cap` and, with integration `enforce`, rule `run_cap`. | `orchestrator` | behavior | No record exists, and nothing re-arms (M20). | A2, A4 | S1 |
| AT21 | No non-test file outside `internal/poolrotation` builds a `poolrotation.Decision` by a literal, a `var` or `new`. The guard resolves an import alias and walks the module root, as the ladder guard does (`go/internal/core/retry_ladder_decider_test.go:196-201`, `:212`, `:247`). | `poolrotation` | guard | The package does not exist. | A6 | S1 |
| AT22 | A pool with `fleet.count` 5 and `fleet.concurrency` 2: the transition carries width 2, and the record has `width=2` and `would_free` at most 2. | `fleet`, `orchestrator` | behavior | `PoolTransition` has no width (M18). | A3 | S1 |
| AT23 | A fixture holds a series of live sums and ship times. The reader prints X(N) for N = 1 to 5, and a park does not count as a ship. | `lanetime` | behavior | No reader exists. | A4 | S2 |
| AT24 | A rotation record joins the chain of its pool scope with the decision version of the row. The last wave-record seal of the driver covers it, and `evolve stage verify` counts it. A pool with no driver run gives an `incomplete` scope that does not count. | `cmd/evolve` | behavior | The record is a signal only (M22). | A4, A6 | S3 |
| AT25 | The T5a scorer: a `would_rotate=true` record followed by a halt that no predicate held is an escape. A `would_rotate=false` record at a run-cap close whose inputs allow a rotation is a false stop. A record with `integration` other than `enforce` does not count toward `MinDecisions`. | `stageevidence` | behavior | `ScorerFor` gives the default scorer (M22). | A6 | S3 |
| AT26 | The policy says `enforce`, and the driver returns a `RolloutError`. The record has `integration=none` and rule `integration_not_enforce`. | `cmd/evolve` | behavior | The port reads the policy (M21). | A6 | S3 |
| AT27 | At stage `enforce`, the production entry point drives a close, and a spy actor sees the rotation. The record has `applied=true`. A policy with `continuous.stage: enforce`, `fleet.orchestrator.stage: enforce` and `fleet.integration.stage: shadow` loads, and the pool records rule `integration_not_enforce`. | `cmd/evolve` | behavior | No enforce branch exists. | A6, A7 | S4 |
| AT28 | A closed pool holds 5 live lanes, and the next pool starts. The gate of CA7 gives 0 free slots, and the next pool launches no lane until a lane exits. | `fleet`, `cmd/evolve` | behavior | `fill` launches when its own pool runs no lane (M18). | A3 | S4 |
| AT29 | A table test over the steps of §5.4 gives each step one class. Each step of `prepareIteration`, `settlePool`, `dispatchFleetIteration`, `runFork` and `dispatchPool` has a row. | `cmd/evolve` | guard | No step has a class. | A2 | S4 |
| AT30 | The test writes each signal of the pool of AT6 as one line of a stream file. The stream holds at least one `LOOP_ORCH_ROTATION` record, and that record has no field `live` and no field `target`. `lanetime.ReadStream` gives the same samples for the stream and for the stream with no rotation lines. So `IdleUse` and `SlotUse` give the same results for the two streams. | `orchestrator` | behavior | The pool writes no rotation record. | A4 | S1 |

Each test must kill its mutation:

| Mutation | Test |
|---|---|
| Rule 5 before rule 3 | AT3 |
| `Free` from the target, not from the width | AT4, AT22 |
| A rotation at a brake close | AT2 |
| `disk_floor` before `system_halt` in `CloseOf` | AT2 |
| One record for each pool, with no re-arm | AT20 |
| A loader check on `fleet.integration.stage` | AT5, AT27 |
| `HeldBy(store, ID)` in place of `HeldBy(store, 0)` | AT10 |
| The iteration in place of the minted pool id | AT10 |
| The stage from the pool start, not from the close | AT10 |
| A decision literal outside the decider | AT21 |
| The integration stage from the policy, not from the driver | AT26 |
| The default scorer for the key | AT25 |
| The in-flight list of admission from the own pool only | AT13 |
| The width file from one pool | AT14 |
| The halt flag of one pool | AT15 |
| A gate that never gives less than 1 | AT28 |
| A rotation with no halt predicate | AT18 |
| The loop exits with a closed pool still live | AT19 |
| The record carries `live` and `target`, and `transition` writes it after the idle signal | AT30 |

Each changed function is at 100% coverage under the step `cover-changed`. That is row A7. Row A5 is a wave reading after the flip, not a test.

## 9. Build slices

| Slice | Content | Tests | Needs | Stage effect | Route |
|---|---|---|---|---|---|
| **S1** | The decider, the key at `off` and `shadow`, the seed row, the record at each close and the wiring | AT1 to AT10, AT20 to AT22, AT30 | none | Records from the next live wave. The pool drains as today. The records do not count toward the bar. | console build |
| S2 | The rotation block of `evolve wave latency`, with X(N) | AT11, AT23 | S1; T0 slice S5 (R-T0.1) | The gain and X(N) show for each wave. | a lane can build it: it touches no protected file |
| S3 | The evidence: the chained record, the T5a scorer, the promotion numbers and the admitted integration stage | AT24 to AT26 | S1 | The records count toward the bar. | console build (`stageevidence`, `gateregistry`) |
| S4 | The enforce path. It adds the value `enforce`, the enforce function value of the row and the return at the close. It runs the closed pool in its goroutine. It adds the ledger with its gate, the step classes and the loop end. It amends [wave-orchestrator](wave-orchestrator.md) §7. | AT12 to AT17, AT19, AT27 to AT29 | S1, S3; T2b slice S5 for live data; R-T2b.2 | Built. The scorer refuses `ready` until T2b enforces (CA15). | console build (`gateregistry`) |
| S5 | The halt predicates at admission, in shadow first | AT18 | S4 | Escapes can be scored. | set in its design |
| S6 | Phase B: the ADR and the design of a wave boundary with no drain, with the advice of the early boundary | Set in its design | Phase A at enforce for two waves | None until its own bar | set in its design |

No ADR decides the run cap. `run_max_lanes` is only in the spec ([wave-orchestrator](wave-orchestrator.md) §7 and §13). ADR-0139 and ADR-0147 do not name it. So slice S4 amends the spec, with no ADR. The amendment says that at enforce the cap sets how often the halts run. The binary refreshes then wait for a drain or the wave boundary (M9).

**The first slice (S1).** It records the decision of T5a at each close. It changes no admission and no reading of today, because the record carries no field that a reader of today takes (CA16). AT30 is the guard. It needs no part of the local substrate and no live wave.

- **Files** (each one, with its protection; §5.8 has the lines):
  - the new package `go/internal/poolrotation`, with `CloseOf`, `Tracker`, `Decide`, the import guard and the decision guard;
  - the new package note `docs/architecture/packages/internal-poolrotation.md`;
  - `go/internal/policy/fleet_continuous.go` (new) and `fleet_orchestrator.go`: the type `ContinuousStage` with `off` and `shadow`, the field `Continuous`, and the call of its `validate` in `FleetOrchestratorPolicy.validate`;
  - `go/internal/policy/stage_keys.go`: the reader of `fleet.orchestrator.continuous.stage` in `stageReaders` (`:163-219`), with the default `off`. **Protected.**
  - `go/internal/policy/stage_keys_test.go`: the default `off` in `effectiveStageDefaults` (`:19`), and a probe in `effectiveStageProbes` (`:83`) that sets `shadow` with `fleet.orchestrator.stage: enforce`, as the adaptive probe does (`:92`). **Protected.**
  - `go/internal/gateregistry/seed_stages.go`: the seed row. **Protected.**
  - `go/internal/gateregistry/stage_conformance_test.go`: the pin row. **Protected.**
  - `go/internal/gateregistry/stage_contract_ratchet.json`: one new entry that lists each rule as met. **Protected.**
  - `go/internal/orchestrator/rotation.go` (new), `pool.go` and `idle_cause.go`: the code, its registration, the emit site, the fields `ID` and the three ports, and the call of `CloseOf`;
  - `go/internal/fleet/pool.go`: the field `Width` of `PoolTransition`;
  - `go/cmd/evolve/cmd_loop_window.go` and `cmd_loop_orchestrator.go`: `launch.Pool` to `orchestrator.Pool.ID`, the stage port over `policy.Load`, the integration port over `integrationStage`, and the first-enforce port over `integration.HeldBy(store, 0)`;
  - `docs/architecture/signal-codes.md` (regenerated), `docs/architecture/wave-orchestrator.md` §13, and the package notes of the changed packages.
- **Red tests first:** AT1, AT5 and AT6. Today no decider exists, the policy refuses the key, and the pool writes no rotation record.
- **Other tests:** AT2 to AT4, AT7 to AT10, AT20 to AT22 and AT30.
- **What S1 does not do:** it changes no admission, no width, no lane and no step. It changes no reader of `lanetime`, `pipelinerates` or `wave`, and no slot sample (CA16, AT30). The pool drains at each stage, as today. It sets no policy value. The operator sets `shadow` at a boundary when the loop runs again.
- **Protected surface:** S1 changes five protected files, under the fragments `/go/internal/policy/stage_keys` and `/go/internal/gateregistry/` (`integrity_surface.go:270`, `:274`). The build adds a sixth protected file, `go/internal/repocontract/repocontract.go`, with one added test name (§5.8). So S1 is a console build, and the operator approves it ([ADR-0165](adr/0165-every-gate-is-a-typed-unit-with-a-conformance-contract.md), ADR-0167 decision 12). The ratchet gains one entry and no violation. The shadow contract allows that ("A tighter number or an added entry passes", §10.3, C1), so the baseline-growth review must keep the entry. `baseline_ceiling` does not change.
- **Testable with no live wave:** each test uses fake launches, fake ports, a fake `WaveStore` and policy fixtures. No test starts a loop, a lane or a GitHub call.

## 10. Requirements on the sibling components

| Id | Component | Requirement | State |
|---|---|---|---|
| R-T2b.1 | T2b | A reader gives the pinned integration stage of a pool by its id (T2b BP16). The admitted stage of CA12 then reads the pin. | Open: T2b slice S6 builds the pin. Until then, the driver keeps the stage that passed `admitStage` (slice S3). |
| R-T2b.2 | T2b | A lane of a closed pool delivers into the record of its own pool while the next pool has its own driver. Two drivers then live in one loop process with one epoch (M14). | Open: T2b BP15 designs the carry at a pool end, not beside a live next pool. Slice S4 needs it. |
| R-T2b.3 | T2b | The first enforce pool runs alone (M13). Rule 4 reads the same fact (CA14). | Exists |
| R-T0.1 | T0 | `base.idle` gives the idle slot-hours by cause for each wave (T0 slice S5). It is the reading of row A4 before the flip. | Planned in the T0 spec |
| R-T0.2 | T0 | From S4, the idle signals of both pools carry the live sum (CA7). The coverage of `base.idle` counts each idle signal once. | Open |
| R-T1.1 | T1 | Continuous admission keeps more lanes live on average (M1: 4.02 of 5), so the host load rises. The host-pressure window and the CPU tokens of T1 bound that load. T5a adds no lane above the target. | Information |
| R-LF.1 | Local-first plan, slice S3 | Lanes land at `local`, so a live wave runs and S1 can record. | Planned in the local-first plan |
| R-SC.1 | Shadow contract | The rotation records join the evidence chain of the pool scope (shadow contract §10, rule E1). | Answered: the pool scope has a writer (M22). Slice S3 uses it (CA15). |
| R-P.1 | Plan | Plan §4 revisits option D "only after T5a shows that X(N) still rises at N = 8". Q2 keeps N at 5 or less, so T5a cannot show N = 8. | Open: T5c owns the points above 5. The plan names T5c at its next revision. |

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| No rotation at a brake, a halt or the disk hold | AT2, AT17 | New, S1 and S4 |
| No rotation while T2b does not enforce in the closed pool (Q1) | AT3, AT26, AT25 | New, S1 and S3 |
| A rollback of T2b leaves the policy loadable | AT5, AT27 | New, S1 and S4 |
| The live sum is at most `fleet.count` (Q2) | AT4, AT22, AT12, AT14, AT28 | New, S1 and S4 |
| Shadow changes no admission | AT6, AT7 | New, S1 |
| The rotation record changes no slot sample and no idle reading | AT30 | New, S1 |
| Each close has one record | AT20, and the coverage of §6 | New, S1 |
| The decision has one home | AT8, AT21 | New, S1 |
| Each step between pools has a class | AT29 | New, S4 |
| Changed functions are at 100% | `cover-changed` | Exists |

## 12. Limits

- Phase A does not remove the drain of a wave boundary (M12). The 16.93 `operator_stop` slot-hours of wave 194 stay until phase B.
- The gain of §6 is an upper bound. A pool that rotates keeps five lanes live, so a later brake drains five lanes, not two. Synthesis.
- The reclaimable measure counts the supply of the next pool start for the whole drain. A todo that became ready late in the drain counts as ready for all of it. Synthesis.
- The reader takes the time of a brake from the first idle signal with its cause. The brake can come earlier, so the measure can count the time from the brake to the next lane exit. Synthesis.
- The CLI update and the chain refresh run less often at enforce. They wait for a drain or for the wave boundary (§5.4).
- The decision version changes with each change of the stage value (M23). A switch between `off` and `shadow` restarts the evidence count.
- X(N) has at most five points, because Q2 keeps N at 5 or less. The plan asks for six points up to N = 8 for T5c (plan §6.2, T5c).
- A shadow wave cannot show two live pools. AT12 to AT19 and AT27 to AT29 test them with fakes, and the first enforce wave is the first live proof.
- T5a does not make a lane shorter. The tail of a brake drain is still the time of the slowest lane (M4).

## 13. Open questions

**Q-a. Phase B: the wave boundary with no drain.**

- *Options:*
  - (a) a new loop process starts beside the old one, and both share the ledger through a file;
  - (b) the loop outlives the wave and runs the boundary steps itself (O4);
  - (c) the wave boundary keeps its drain.
- *Constraints:* `evolve wave next` refuses with `loop_live` while a loop runs ([wave-operations](../operations/wave-operations.md) §3). A new loop claims a new epoch (M14). R-T2b.2 applies across two processes.
- *Recommendation:* decide after phase A runs two waves at enforce. Measure the gap between two loop processes first (M12).

**Q-b. The classes marked "to verify in S4".** The escalation boundary, the probes, the main sync, the dossier publish, the supply census and the pool id need one test each in S4 (§5.4). A step that fails its test moves to `quiet_only`.

**Q-c. The run cap at enforce.** At enforce, `run_max_lanes` sets only how often the `live_safe` steps run. The chain refresh and the CLI update no longer run at a rotation (M9). *Recommendation:* keep the default of 4 × `fleet.count`, because it keeps the halts regular. Slice S4 amends [wave-orchestrator](wave-orchestrator.md) §7, because the stated reason of the cap ("binary refreshes still happen") then holds only at a drain.

## 14. Review record

The critic review of revision 1 returned FAIL with 1 HIGH and 12 MEDIUM findings. Revision 2 fixes each of them.

| # | Severity | Finding | Fix |
|---|---|---|---|
| 1 | HIGH | The loader check on `fleet.integration.stage` makes the one-value T2b rollback fail to load the policy (M17). | CA2: the loader reads only the orchestrator block. Q1 holds through rule 3 (CA12) and the scorer (CA15). AT5 and AT27 test that the policy loads. §5.7 names the orchestrator rollback. |
| 2 | MEDIUM | S1 accepted `enforce` with no enforce branch. | CA1: S1 refuses `enforce`. S4 adds it with the function value, the spy test AT27 and `applied=true` (§5.5). |
| 3 | MEDIUM | The S1 file list and the protected list were incomplete. | §5.8 and §9 list each file with its protection. The ratchet gains one entry (§9). `patch.go` does not change (§5.8). |
| 4 | MEDIUM | No correct pool id, and the first-enforce port can never fire. | CA14, M19, AT10. |
| 5 | MEDIUM | One record for the first close only; no order of the causes. | CA5, `CloseOf` and `Tracker` (§5.2), M20, AT2, AT20. |
| 6 | MEDIUM | The stage was read at the pool start, not at the close. | CA11: a port over `policy.Load`; AT10. |
| 7 | MEDIUM | `Width` was not the real width, and rule 2 cannot fire. | CA10, M18, the field `PoolTransition.Width`, AT22. §5.2 marks rule 2 as defensive. |
| 8 | MEDIUM | The cited decision guard covers only `retryladder`. | AT21, a guard for `poolrotation`; §11. |
| 9 | MEDIUM | The records were not evidence, and the default scorer scores nothing. | CA15, M22, slice S3, AT24, AT25. R-SC.1 is answered. |
| 10 | MEDIUM | Rule 3 read the policy, not the stage that the driver admitted. | CA12, M21, AT26. |
| 11 | MEDIUM | The claims about the S4 enforce path did not match the code. | CA6, CA7, CA8 and M24. §5.4 adds the class `pool_end` and eight steps, and the chain refresh is `quiet_only`. AT28 tests the gate that gives 0. §9 amends wave-orchestrator §7. |
| 12 | MEDIUM | The reclaimable measure and the closes were not precise. | §6: the closes follow `Tracker.Observe`, and the measure ends at the first brake, halt or next pool start. |
| 13 | MEDIUM | The spec did not measure X(N), which plan Q2 names. | §6 and slice S2: X(N) for N = 1 to 5, AT23; R-P.1. |

The second review, of revision 2, returned FAIL with 1 HIGH, 4 MEDIUM and 2 LOW findings. Revision 3 fixes the HIGH finding only. The other findings stay open, and the table gives each one.

| # | Severity | Finding | State |
|---|---|---|---|
| 14 | HIGH | S1 said that it changes no behavior, but its record carried `live` and `target`. `lanetime.ReadStream` then takes the record as a slot sample, and `IdleUse` loses `run_cap` idle time after each close (M25). | Fixed. CA16: the record has no `live` and no `target`, and the live sum goes in `live_sum` (§5.5). AT30 pins the samples, and its mutation is in §8. §9 names the guard. |
| 15 | MEDIUM | The loader check of CA2 makes a rollback of `fleet.orchestrator.stage` change two keys. | Fixed in S1 (build, 2026-12-01). CA2: `shadow` loads at each orchestrator stage. The check applies to `enforce` from S4. The second part of the advice, to show the key as inert in `evolve stage status`, is rejected. The adaptive window has no such mark, and the stage verb has no concept of an inert key. |
| 16 | MEDIUM | The map from `fleet.PoolTransitionKind` to the words of `Tracker` is outside the closure of the row. | Fixed in S1. `Tracker.Observe` takes the kind word as a string, and `poolrotation` declares the words (§5.2). `TestRotation_TheKindWordsAreTheTransitionKinds` pins them against `fleet`. |
| 17 | MEDIUM | The spec gives no error path for the integration port or the first-enforce port. | Fixed in S1. CA11 and AT10 name the code `LOOP_ORCH_ROTATION_PORT_FAILED` and the three cases. |
| 18 | MEDIUM | The reader of S2 can write the rule of `Tracker.Observe` a second time, and held signals carry no `cause`. | Open, for S2. It does not touch S1. |
| 19 | LOW | The spec does not say where the tracker lives, or what a pool that never ran does. | Fixed in S1. §5.2 says that `Run` allocates the tracker as a pointer. A pool that never ran has no transition, so it writes no record. |
| 20 | LOW | The refusal text of CA1 names a slice, not the missing enforce branch. | Fixed in S1. The text is "stage \"enforce\" has no enforce branch yet: built in slice S4". |

The third review, of revision 3, returned PASS with 3 MEDIUM and 4 LOW findings. The build of slice S1 answers them. The numbers follow the review file.

| # | Severity | Finding | State |
|---|---|---|---|
| 21 | MEDIUM | CA2 refuses `shadow` below orchestrator `enforce`, which the other inner stages do not (finding 15 with new evidence). | Fixed. See finding 15. AT5 now accepts `shadow` with orchestrator `shadow`. |
| 22 | MEDIUM | The kind map sits outside the closure (finding 16). | Fixed. See finding 16. |
| 23 | MEDIUM | CA11 gives no error path or channel for the three ports (finding 17). | Fixed. See finding 17. The `cmd/evolve` port for the integration stage reads through `LoadOrDefaults`, so no policy file can make it fail. The `orchestrator` test covers that branch with a fake port. |
| 24 | LOW | The S1 file list leaves out two fleet tests that the field `Width` breaks. | Fixed. §5.8 lists both files, and their `want` values carry `Width: 1`. |
| 25 | LOW | The spec does not say where the tracker lives (finding 19). | Fixed. See finding 19. |
| 26 | LOW | M17 cites ADR-0167 decision 13 for more than it says. | Fixed. M17 now narrows the citation to the flip-record check. |
| 27 | LOW | The inbox item `throughput-t5a-continuous-admission` is not in the local inbox, so the quotes of §8 cannot be checked from local evidence. | Rejected for S1. S1 is a code slice and changes no row of the item. The item stays in the console queue (§8), and the console files it before the S2 lane builds. Open for the console. |

Slice S1 also changes the route of the pool id. CA14 now carries it in the run context, not through three parameters, because about 35 tests call those functions.
