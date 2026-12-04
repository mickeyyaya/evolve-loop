# Plan: take verification out of the ship window, so that the window holds only the landing

- **Status:** proposed, 2026-12-04.
- **Research:** [wave-spend-10x-gap-2026-12](../research/wave-spend-10x-gap-2026-12.md), cited as "spend". [pipeline-monitor-agent-2026-12](../research/pipeline-monitor-agent-2026-12.md), cited as "monitor". Its note [merge-queue-convoys](../research/sources/2026-12-03-pipeline-monitor-agent/notes/merge-queue-convoys.md), cited as "convoys" with a line number.
- **Design:** none yet. **Decision:** none yet. The answer to Q1 decides if this plan gets an ADR and a spec of record.
- **Related:** [the 10x plan](pipeline-throughput-10x-2026-11.md) (T2a, T2b). [The T2a spec](../architecture/throughput-t2a.md). [The local-first integration plan](local-first-integration-2026-12.md) and [ADR-0177](../architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md). [The layered-latency plan](layered-latency-2026-12.md) (S13). [The loop-eval spec](../architecture/loop-eval.md). [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) (shadow before enforce).
- **Sources:** `notes:<line>` is a line of [the wave 196 monitor notes](../research/sources/2026-12-03-wave-spend-10x-gap/notes/wave196-10x-notes.md). Each code line is in this worktree at the base `a3848d1710`. "Synthesis" marks our own inference or arithmetic.

**Terms used throughout.**

- **Ship window:** the serial lease of `go/internal/shipwindow`. One lane holds it at a time.
- **Grant, hold, wait:** a grant gives the window to one lane. The hold is the time from the grant to the release. The wait is the time from the request to the grant.
- **Recovery hold:** a hold that a lane takes after a peer moved main (`go/internal/core/ship_recovery.go:45`).
- **Verify:** the composed gates (`compile`, `test`, `acs`, `apicover`) and the scan of the ship, on one composed tree.
- **Scan:** the repo-contract test run of the ship before the landing ([T2a spec](../architecture/throughput-t2a.md), line 16).
- **Tested base:** the commit of main that a verify composed the change on.
- **Land step:** the compare of main with the tested base, the fast-forward of main to the tested commit, and the records of the landing.
- **Compare-and-swap (CAS):** the land step moves main only when main still equals the tested base.
- **Tier-1 rule:** the skip rule of tree identity (monitor P4.7). The composed tree equals the new main plus the audited blobs.
- **Moved closure:** the packages that main moved since the tested base, and each package that imports one of them.
- **Retry:** the check after a moved main when the tier-1 rule holds. It runs the moved closure with `-race`, then the scan, outside the window (D6).
- **Land reservation:** a ticket at the head of the window queue that a lane keeps after two failed compares (D8). While it is live, no other lane lands, so main does not move.
- **Serial time:** the window hold plus the reservation time, for each ship. The bar of F4 applies to it, because main moves for no other lane in either part.
- **X, V, V_r, b̄:** ships per hour. The minutes of one verify. The minutes of one retry. The mean count of changes in one batch.

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Goals and non-goals](#3-goals-and-non-goals)
- [4. Candidate designs](#4-candidate-designs)
- [5. Decisions](#5-decisions)
- [6. Components](#6-components)
- [7. Order](#7-order)
- [8. Verification](#8-verification)
- [9. Risks](#9-risks)
- [10. Open questions](#10-open-questions)

## 1. Request

The console brief of 2026-12-04 names the problem: "take verification out of the ship window (the #1 10x bottleneck)". It asks for at least three designs that are different in mechanism, scored on the same criteria. It also asks for "a slice list (each slice staged shadow then enforce, each with its red tests and its measured wave), the open questions for the operator, and the risks."

The operator rule of 2026-12-03 gives the aim (spend, line 11): "for every wave, there must be a monitor agent to observe the behavior and the goal is to improve 10x latency and performance and stability and robustness and efficiency."

The wave 196 monitor ranked this constraint first. Its fix reads: "verify before taking the window, hold it only to land" (`notes:344`). The research names the lever L1, and its slice column says "T2b, and a window design that no slice holds yet" (spend section 6). This plan is that window design.

## 2. Facts

| Id | Fact | Source | Implication |
|---|---|---|---|
| F1 | The window held 35.6 minutes for each ship in wave 196. By the utilization law, it lands at most `60 ÷ 35.6 = 1.69` ships per hour. | spend F3.2 | No change before the window lifts the wave above 1.69 ships per hour. |
| F2 | Lanes waited 14.39 lane-hours for the window, 25.0% of lane time. The holds took 10.09 lane-hours. | spend F3.1 | The wait costs more lane time than the hold. |
| F3 | The window had 31 grants: 21 to the recovery holder and 10 to the ship holder. The 10 ship grants held 21.1 s in total (`36,313.2 − 36,292.1`). | spend F3.1; synthesis | Recovery holds are 99.9% of the hold. |
| F4 | For 5.13 ships per hour, the hold must be 11.7 minutes or less at a busy share of 1.0. At 0.9, it must be 10.5 minutes or less. | spend F3.2, R2 | This is the bar of criterion 1 in section 4. |
| F5 | At 09:24:55Z the landing of 2744 moved main. Within 3 s, 2754, 2755 and 2757 got the window, and each got `SHIP_GIT_FLEET_REBASE_NEEDED`. The wave had 21 such events. | spend F3.7 | Each landing makes each lane that waits stale. |
| F6 | In nine recovery holds, the rebase and the composed gates took 0.9 to 37.1 minutes, 167.3 in total. The ship try in the same hold took 3 to 21 minutes more. | spend F3.8 | The verify fills the hold. The land step is a small part of it. |
| F7 | `holdShipWindow` (`go/internal/core/ship_recovery.go:45`) takes the window before the rebase (`:47`) and before the composed re-check (`:57`, `:59`). `keepShipWindowOnlyForShip` keeps it into Ship (`go/internal/core/shipwindow_hold.go:105-110`). `runPhase` releases it when the ship run ends (`:112-118`). | code read; spend F3.9 | The order of these calls causes F6. |
| F8 | The ship enters the held lease again (`go/internal/phases/ship/shipwindow_lease.go:20`). Inside it, `verifyAndLand` runs `verifyClass` and `atomicShip` (`go/internal/phases/ship/native.go:320-354`). `atomicShip` takes `.evolve/ship.lock`, commits and lands (`go/internal/phases/ship/worktree_ship.go:46-72`). | code read | The ship try also runs inside the window. |
| F9 | At `local`, the land step is a fast-forward of the plane main under the plane lock (`go/internal/phases/ship/landing/target.go:46-71`, `:94-104`). The landing intent records the main before the landing as `PreMain` (`go/internal/phases/ship/landing_intent.go:158-167`). | code read | A compare-and-swap needs no new landing primitive. |
| F10 | The hard cap `DefaultMaxHold` is 60 minutes (`go/internal/shipwindow/heartbeat.go:13`). Each beat checks it (`:73-78`). One hold of 64.7 minutes broke at the cap. | code read; spend F3.8 | A hold that only lands can take a much lower cap. |
| F11 | The T2a key `gates.identical_rebase.stage` (`go/internal/policy/stage_keys.go:218`) has the default `shadow` (`go/internal/config/config.go:106`). The decision accepts `shadow` and `enforce` alike (`go/internal/core/identical_rebase_decision.go:39-44`). `recheckAndDecide` always runs the gates (`:26-36`). | code read; spend L2 | The tier-1 rule has a shadow and no enforce path. |
| F12 | In wave 196, 15 of 17 T2a decisions had `would_skip=true`: 14 green and 1 red (2750). Two had a scope gap. | `notes:338` | The tier-1 rule applies to most recoveries. |
| F13 | The red of 2750 names no package. The T2a skip as specified runs no gate (T2a spec D10, line 265). The scan has no `-race`, and it does not select a package that only main moved. | `notes:367-369`, `notes:384-388` | A safe skip needs a run of the moved closure. |
| F14 | L3 is on main. Each composed gate writes a log (`go/cmd/evolve/cmd_composition_wiring.go:164-168`). The decline signal carries `red_package` and the log path (`go/internal/core/composition_carryforward.go:50-56`). | code read | A red of a composed gate now names its package. |
| F15 | The composed gate passes no `-p` (`cmd_composition_wiring.go:156-159`) and sets only `GOMAXPROCS` (`:162`). One composed `make test` ran at about 730% CPU, with a load of 46.75 on 14 cores. | code read; spend F3.11, one sample | A verify outside the window needs a CPU bound. |
| F16 | The host verification lock has one holder: one lock file with a queue (`go/internal/verifylock/verifylock.go:1`, `:18`, `:151-193`). The composed gate takes no host lock (`cmd_composition_wiring.go:154-185`). | code read | Today only the window keeps two composed verifies apart. |
| F17 | `ship_recovery.go`, `native.go`, `landing/` and `landing_intent.go` are protected (`go/internal/guards/integrity_surface.go:144`, `:174`, `:177`, `:179`). The rule of `:144` is "rebase recovery must invalidate stale explanation and route through Build". | code read | The move of the window needs an operator approval. |
| F18 | T2b runs in shadow: 17 composed and 18 delivered in wave 196. Its batch cap is 1 to 4, and its maximum age is 45 minutes (`go/internal/integration/cap.go:4-7`). The 10x plan made batch-and-promote the first enforced merge mode (D5, line 138). | `notes:341`; code read | A batch design exists in shadow, and it is the plan of record. |
| F19 | Scaled merge queues verify outside the lock. The serial step checks that the tested base is still main, and then moves the ref. Label: documentation; the Graphite claim is a vendor claim. | monitor P4.5, P4.6 | Designs A, C and E have this shape. |
| F20 | The skip rules have three tiers: tree identity, speculation coverage and disjoint targets. Tier 3 is weak here, because tests read files outside the module root. | monitor P4.7; convoys:150-154 | A retry rule uses tier 1, not tier 3. |
| F21 | No source measures the time of the serial step. The value "seconds" comes from the mechanism, not from a measurement. | convoys:186 | The time of the land step is an estimate until W0 measures it. |
| F22 | Trunk advises against optimistic merges above a flake rate of 5%. Label: vendor documentation. | monitor P4.8 | The flake rate of the composed gates decides design C. |
| F23 | A 2x change of the lane time of a shipped cycle needs 26 cycles in each arm, and wave 196 had 17. The window metrics act at a lower layer, and their noise is not measured. | spend F8.1, F8.2, F8.3, G7 | Judge each slice at the window, not at ships per hour. |
| F24 | A change to a shared resource takes switchback blocks of 2 to 4 hours (`docs/architecture/loop-eval.md:299`). One timed-path change runs in each measured wave (layered-latency plan, S13, line 162). | loop-eval spec; S13 | Each enforce slice takes its own wave. |
| F25 | The console brief lists three operator decisions in force. One timed-path change runs in each measured wave. Shadow comes before enforce, on a verified record. GitHub gets changes only at a release, and main is local. | the brief; S13; ADR-0167; ADR-0177 | Each slice has a shadow, and each landing goes to the local main. |

## 3. Goals and non-goals

The goals are in order. A gain in time never pays for a red main.

| Goal | Measure | Target |
|---|---|---|
| G1. No red main from this design | the reds on main that attribution gives to a landing of this design; the escapes of the retry rule | 0 |
| G2. The serial time stays short: the land step, and for some lanes one retry | the hold for each ship, from `base.ship_window` of `evolve wave latency`, plus the reservation time for each ship (W4 record) | 10.5 minutes or less (F4); the estimate is 1.3 to 2.0 at the X of today and 2.6 to 6.3 at the target (section 4.3) |
| G3. A lane does not wait for the full verify of another lane | the window wait for each grant, and the window wait in lane-hours | the estimate is under 1 lane-hour for each wave at the X of today, from 14.39 (section 4.3) |
| G4. A moved main costs a short retry, not a full verify | the verify minutes for each landing (W0) | not more than 35.6 minutes at the X of today |
| G5. Each slice is judged in one wave at its acting layer | the ledger row of the slice | IMPROVED or NON_INFERIOR, as the loop-eval spec defines them |

Non-goals:

- The plan does not make one verify cheaper. T3 of the 10x plan owns reuse and selection.
- The plan does not batch changes. T2b owns batch-and-promote (Q1).
- The plan does not add slots or runners. T5 owns them.
- The plan does not change Build, Audit or the content of the scan.
- The plan does not change the release path or GitHub (ADR-0177).
- The plan does not change the T2a decisions, except the refinement of Q3.

## 4. Candidate designs

### 4.1 The five designs

| Design | Mechanism | What leaves the window | What a moved main costs |
|---|---|---|---|
| A. Verify outside, then a full re-verify | The lane composes on a snapshot of main and verifies it. It takes the window only to compare and to fast-forward. | each verify | a full verify again |
| B. Skip rules inside the window | The window stays as today. The composed gates do not run when the tier-1 rule holds (T2a). | the gates of a byte-identical rebase | a scan inside the window |
| C. Speculative stack (Zuul) | Lane k verifies on main plus lanes 1 to k−1, in parallel. The lanes land in order, each by compare-and-swap. | each verify | a reset of each run behind a red |
| D. Batch-and-promote (T2b) | Lanes enqueue. The driver verifies a batch of up to 4 changes and moves main once. | the verify of each lane; the batch verify becomes the serial step | the batch composes again on the new main |
| E. A, with the tier-1 rule on each retry | As A. After a moved main, the tier-1 rule decides. An identical rebase runs the moved closure and the scan. After two failed compares, the lane reserves the next land step. | each verify | a retry of 5 to 10 minutes (estimate), outside the window |

### 4.2 The inputs of the arithmetic

| Input | Value | Source |
|---|---|---|
| H, the hold for each ship today | 35.6 min | F1 |
| V, one verify | 29 min (estimate) | the mean recovery hold, 28.8 min (spend F3.4) |
| G, rebase and gates for each ship | 23.0 min (estimate) | `167.3 ÷ 9 = 18.6` minutes for each hold, times `21 ÷ 17` holds for each ship (F3, F6) |
| S, the ship try for each ship | 12.6 min (estimate) | `35.6 − 23.0`; the measured range is 3 to 21 minutes for each hold (F6) |
| p_skip | 0.88 | `15 ÷ 17` (F12) |
| h_c, one land step | 1 min or less (estimate) | no measured value (F21) |
| V_r, base case: the moved closure and the scan | 10 min (estimate) | one scan: `12.6 ÷ 1.24` minutes of ship try for each hold. Nobody measured the run of the moved closure, so W0 measures it. |
| V_r, lower bound | 5 min (estimate) | the hold of 2755: 0.9 minutes of rebase and gates, then 3.3 minutes of ship try (`notes:184`). Its `test` and `apicover` gates did not run, because no package of its change needed them. |
| X | 1.36 now; 5.13 target | spend F1.4 |

The model of a moved main is a synthesis. Landings arrive at random at the rate X. A verify of length t then sees no landing with the chance `e^(−X·t)`.

### 4.3 The arithmetic of each design

**A.** The window holds h_c, so its ceiling is 60 ships per hour or more. Each landing during the verify of a lane sends that lane back to a full verify. The mean count of full verifies for each landing is `e^(X·V)`. At X = 1.36 it is 1.93, which is 56.0 verify minutes for each landing. At X = 5.13 it is 11.9, which is 346 verify minutes for each landing.

**B.** T2a as specified removes `p_skip × G = 0.88 × 23.0 = 20.2` minutes. The hold falls to 15.4 minutes, a ceiling of 3.9 ships per hour. A moved-closure run of 3 minutes (estimate) in each skipped hold adds `0.88 × 1.24 × 3 = 3.3` minutes. The hold is then 18.7 minutes, or 3.2 ships per hour. The ship try stays inside the window, so the hold cannot fall below S = 12.6 minutes, or 4.8 ships per hour.

**C.** The window holds h_c. With a depth of k = 4 (five lanes), the stack lands at most `4 × 60 ÷ 29 = 8.3` ships per hour when each run is green. One red resets about `(k − 1) ÷ 2 = 1.5` runs behind it. At the red share of 1 in 17 (F12), a landing costs `29 × (1 + 0.06 × 1.5) = 31.6` verify minutes.

**D.** The batch verify is the new serial step. It holds `V ÷ b̄` for each ship: 29 minutes at b̄ = 1, 14.5 at 2 and 7.3 at 4. The ceilings are 2.1, 4.1 and 8.3 ships per hour. To reach 5.13, b̄ must be `5.13 × 29 ÷ 60 = 2.48` or more. The verify work for each landing is also `V ÷ b̄`, so 11.7 minutes at b̄ = 2.48.

These values of D are estimates, because they take V = 29 minutes for a batch of any size. A batch of 4 composes more changes, so its verify can take longer. Each hold and each ceiling of D is then a best case.

**E.** The window holds h_c for each landing, plus a few seconds for each failed compare. A landing during the verify sends the lane to a retry with the chance `f1 = 1 − e^(−X·V)`. A retry fails its compare with the chance `f2 = 1 − e^(−X·V_r)`. After two failed compares, the lane takes the land reservation of D8, so its next retry lands. Main then stops for one retry, not for a full verify.

For each landing, this gives:

- the mean count of retries, `f1 × (1 + f2)`, with two retries or fewer for each lane;
- the share of the landings with a reservation, `f1 × f2`;
- the verify minutes, `V + V_r × f1 × (1 + f2)`;
- the serial time, `h_c + V_r × f1 × f2`, with h_c = 1 minute;
- the busy share of the serial step, `X × serial time ÷ 60`.

| X | V_r | f1 | f2 | Retries | Reservations | Verify minutes | Serial time | Busy share |
|---|---|---|---|---|---|---|---|---|
| 1.36 | 10 min, base case | 0.48 | 0.20 | 0.58 | 0.098 | `29 + 5.8 = 34.8` | `1 + 0.98 = 2.0` min | 0.045 |
| 1.36 | 5 min, lower bound | 0.48 | 0.11 | 0.53 | 0.052 | `29 + 2.7 = 31.7` | `1 + 0.26 = 1.3` min | 0.029 |
| 5.13 | 10 min, base case | 0.92 | 0.57 | 1.44 | 0.53 | `29 + 14.4 = 43.4` | `1 + 5.3 = 6.3` min | 0.54 |
| 5.13 | 5 min, lower bound | 0.92 | 0.35 | 1.23 | 0.32 | `29 + 6.2 = 35.2` | `1 + 1.6 = 2.6` min | 0.22 |

The window hold alone stays at 1 to 2 minutes for each ship. The serial time adds the reservations, and it grows with X and with V_r:

- At the target, the base case gives 6.3 minutes, under the bar of 10.5 (F4).
- At the target, the serial time passes 10.5 minutes when V_r is above about 14.5 minutes.
- In the base case, the serial time fills each hour at about 7.6 ships per hour. This is the X where `X × serial time = 60` (synthesis).

A fallback that verifies under the window after two failed compares holds the window for a full verify in the share `f1 × f2` of the landings. At the target, its mean hold is `1 + 0.32 × 29 = 10.2` minutes (lower bound) to `1 + 0.53 × 29 = 16.3` minutes (base case). The busy share is then 0.88 to 1.39, with holds of 29 minutes that block each other landing. With no bound at all, the retries are `f1 ÷ (1 − f2)`: 2.15 retries and 50.5 verify minutes for each landing at the target (base case). D8 rejects both.

**The wait.** At the X of today, a reservation stops main for 0.98 minutes for each ship (base case). A land request finds a live reservation with the chance `1.36 × 0.98 ÷ 60 = 0.022`, and it then waits about `V_r ÷ 2 = 5` minutes. That is about 0.1 minutes for each request, and about 0.05 lane-hours for the 27 requests of a wave of 17 ships (`17 × 1.58`). At the target, the chance is `5.13 × 5.3 ÷ 60 = 0.45`, so a request waits about 2.3 minutes, for a retry and not for a full verify.

Today the verify work for each landing is the hold, 35.6 minutes. At the X of today, E keeps it at 31.7 to 34.8 minutes (G4). It stays under 35.6 minutes while V_r is under about 11 minutes. That is the reason for D6: a retry runs the moved closure and the scan, not a full verify.

**The host after the window.** At 5.13 ships per hour, E keeps `35.2 × 5.13 ÷ 60 = 3.0` to `43.4 × 5.13 ÷ 60 = 3.7` verifies in progress at all times. D keeps `11.7 × 5.13 ÷ 60 = 1.0`. One sample shows a composed `make test` at about 730% CPU (F15). If a whole verify used 7.3 cores, 3.0 to 3.7 verifies need about 22 to 27 cores, against 14.

This is an upper estimate, and W0 measures the real value. The constraint then moves to the host, as monitor P3.4 says: "a new critical path may emerge".

### 4.4 The scored comparison

The criteria, named before the scores:

1. **The hold against the bar.** The serial time for each ship, against 11.7 minutes (F4). A design that cannot reach the bar does not solve the problem.
2. **The verify work at 5.13 ships per hour.** It sets the load on the host, the next constraint (section 4.3).
3. **The risk to the correctness of main.**
4. **The size of the change.**
5. **The measure in one wave.**
6. **The rollback.**

Criterion 2 is an addition to the five criteria of the brief. The arithmetic shows that the host carries the verify work when the window is short, so the comparison needs it.

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reasons are below the table.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| 1. The hold against the bar | 5 | 2 | 5 | 3 | 4 |
| 2. The verify work at 5.13 ships per hour | 1 | 4 | 3 | 5 | 2 |
| 3. The risk to main | 5 | 3 | 4 | 4 | 4 |
| 4. The size of the change | 3 | 5 | 1 | 3 | 2 |
| 5. The measure in one wave | 4 | 3 | 2 | 2 | 4 |
| 6. The rollback | 4 | 5 | 2 | 4 | 4 |
| **Total** | **22** | **22** | **17** | **21** | **20** |

**Why each score.**

- **The hold.** A and C hold the window only for the land step. E adds the reservations of D8: a serial time of 2.6 to 6.3 minutes at the target, under the bar but growing with X. B keeps the ship try inside the window, so its floor of 12.6 minutes is above the bar. D reaches the bar only when 2.48 changes or more wait for each batch.
- **The verify work.** D does `V ÷ b̄` for each landing. B does less than today, because it skips gates. C does 31.6 minutes. E does 35.2 to 43.4 minutes, above today's 35.6 in the base case. A does 11.9 full verifies for each landing at the target.
- **The risk.** A verifies the exact tree that lands, each time. C and E land the tested tree too, but C resets on flakes and E trusts the tier-1 rule on each retry. D can hide a red inside a green batch (Mergify and Graphite documentation, convoys:213). B as specified runs no gate on a skip, and the red of 2750 has no package (F13).
- **The size.** B is the T2a spec, with slices already written. A and D each change protected files. E changes the same files as A, and it adds the enforce path of T2a and the land reservation. C needs a planner, predicted bases and reset logic, and none of it exists for lanes.
- **The measure.** The holds of A and E fall from 35.6 minutes to about 2 minutes at the X of today (estimate). One wave of grants shows a change of that size (section 8). B needs 70 clean decisions before its flip (T2a spec §7.4). C needs several waves to tune its depth. D needs "shadow for several waves" (10x plan, line 216).
- **The rollback.** B rolls back with `gates.identical_rebase.stage` and keeps today's route, so its rollback changes the least. D rolls back with the integration stage of T2b. A has one switch, the land-only window, but this plan gives A no key, because it does not build A alone. E rolls back each of its two parts with its own key (W1, W4). C has the most code to switch off.

**The sensitivity of the totals.** With all six criteria, the order is A 22, B 22, D 21, E 20, C 17. Without criterion 2, which this plan added to the brief, the order is A 21, B 18, E 18, D 16, C 14. A leads both orders. The judged scores do not show that A fails a goal of this plan (section 4.5). So the totals do not decide the pick.

### 4.5 Why E wins, and what changes our mind

The pick rests on two bars from the goals and on the arithmetic of section 4.3, not on a total. Each bar is a pass or a fail:

| Bar | A | B | C | D | E |
|---|---|---|---|---|---|
| G2: the serial time at the target, 10.5 minutes or less | pass: h_c | fail: 12.6 or more | pass: h_c | pass only at b̄ of `29 ÷ 10.5 = 2.8` or more | pass: 2.6 to 6.3 |
| G4: the verify minutes for each landing at the X of today, 35.6 or less | fail: `29 × 1.93 = 56.0` | pass | pass: 31.6 | pass: `29 ÷ b̄` | pass: 31.7 to 34.8 |

- B fails G2. The ship try alone, 12.6 minutes, is above the bar. So B becomes a part of E, not a design of its own.
- A fails G4. Its full verifies grow as `e^(X·V)`: 1.93 for each landing at the X of today, and 11.9 (346 minutes) at the target.
- D passes G2 only with a deep queue, and nobody has measured its b̄. Its enforce also needs several waves of shadow (Q1).
- C and E pass both bars. C is the largest build, and it needs several waves to tune its depth. Its resets depend on a flake rate that nobody has measured (F22). The 10x plan already rejected a speculative train first (D5), because the host cannot run its verify slots.
- E keeps the short hold of A and puts the tier-1 rule of B on each retry. The reservation of D8 limits each lane to two retries. So the verify work of E for each landing is at most `V + 2 × V_r = 49` minutes at any X (base case).

We revisit the choice in these cases:

- If W0 shows that the verifies of E do not fit on the host at the measured X, D moves first. D does `1 ÷ b̄` of the verify work.
- If the T2b shadow record meets the rule of the 10x plan, with p_int of 0.1 or less, D moves first. The mean ready queue at a flush must also be 3 or more.
- If W0 measures a V_r above about 11 minutes, E fails G4 at the X of today. Above about 14.5 minutes, the serial time at the target passes the bar. The retry then needs a smaller selection (Q3), or D moves first.
- If W2 shows a compare hit rate below the model at the measured X, the counts of retries and reservations rise. The model gives `e^(−X·V)`, 0.52 at X = 1.36. We then compute the serial time and the verify work again from the measured rate, before W4 enforces.
- If W0 shows a land step with a p90 above 5 minutes, we revisit D2. The land step then needs its own split.

### 4.6 Worked example: the tail of wave 196

Take the three lanes that got the window at 09:24:56 and 09:24:57 and lost it to the landing of 2744 (F5).

| Cycle | Recovery hold today | Landed today at | Inside the hold |
|---|---|---|---|
| 2754 | 09:24:58 to 09:48:28, 23.5 min | 09:48:28 | 11.0 min of rebase and gates, then 12.5 min of ship try (`notes:183`) |
| 2755 | 09:48:29 to 09:52:43, 4.2 min | 09:52:43 | 0.9 min, then 3.3 min; the gates did not run (`notes:184`) |
| 2757 | 09:52:43 to 10:40:09, 47.4 min | 10:40:09 | 31.4 min of rebase and gates (`notes:185`) |

The hold times are from spend F3.3. Today the three holds run in series: 75.1 minutes of window for three landings. The same lanes under E, as a synthesis:

1. At about 09:25, each lane rebases onto the main of 2744 and starts its verify. No lane holds the window.
2. 2755 ends first, at about 09:29. Main is still its tested base, so it lands in about 1 minute.
3. 2754 ends at about 09:48. Main moved with 2755, so its compare fails at once.
4. The tier-1 rule holds for 2754. Its retry takes about 10 minutes (base case), and it lands at about 09:59.
5. 2757 ends at about 10:12. Main moved twice, but its compare fails only once. Its retry takes about 10 minutes, and it lands at about 10:23.

No lane fails two compares, so no lane takes the reservation of D8.

The window holds about 3 minutes plus two compares, against 75.1 minutes. The last of the three lands about 17 minutes earlier. 2754 lands about 11 minutes later than today, because of its retry. With the retry of the lower bound, 5 minutes, these values are 22 minutes and 6 minutes. The times take three verifies at once as fast as one verify alone, and that is not true (F15). So these times are lower bounds.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Design E is the plan: verify outside the window, land by compare-and-swap, and retry with the tier-1 rule. After two failed compares, a lane reserves the land step. | the bars of G2 and G4 (section 4.5); section 4.3 | A: 56.0 verify minutes for each landing at the X of today, above G4, and 11.9 full verifies at the target. B alone: its floor of 12.6 minutes is above the bar. C: the largest build, and 10x plan D5. D first: its hold needs a deep queue, and its shadow needs several waves (Q1). |
| D2 | The window holds only these steps: the main-red read, the compare, the fast-forward, the binding, the journal. | F6, F7, F8; spend R1; monitor P4.6 | The scan inside the window: 12.6 minutes for each ship is above the bar alone. |
| D3 | The lane commits before its verify. The land step moves main to that exact commit. | F9; monitor P4.7 tier 1; bors (documentation) | A merge or a rebase in the land step: the landed tree is then not the tested tree. The Graphite claim "no need for CI to run again" is a vendor claim from a snippet (convoys:145). If the GitHub queue lands the exact tested SHA is not verified (convoys:160). |
| D4 | The land step compares main with the tested base, then fast-forwards. The fast-forward alone is not the check. | F9 | The fast-forward only: it also accepts a main that moved back to an ancestor (`landing/target.go:94-104`). |
| D5 | A moved main releases the window at once. The rebase and the retry run outside the window. | F5, F7 | The rebase inside the window, as `ship_recovery.go:45-47` does today. |
| D6 | The retry after a moved main uses the tier-1 rule. It runs the moved closure with `-race`, then the scan of the ship, both outside the window (D2, Q3). | F12, F13, F20; section 4.3; non-goals (section 3) | A full verify on each retry: 11.9 full verifies for each landing at the target, as in A. The scan alone (T2a as specified): no `-race`, and no package that only main moved (F13). The moved closure with no scan: 5 minutes or less (lower bound). But it drops the check of the ship, and this plan does not change that check. Tier 3 disjoint folders: weak here (F20). |
| D7 | A rebase that is not identical keeps the route of today, through Build or Audit. | F17; T2a spec D14, line 269 | A retry rule for a change that shares paths with the move of main: it weakens the protected rule of `integrity_surface.go:144`. |
| D8 | After two failed compares, the lane takes the land reservation. Its next retry runs outside the window, while no other lane lands, so its next compare holds. The reservation ends at the landing, at a red retry, at a rebase that is not identical, or at its cap (W5). | convoys:208: "small changes can queue behind large ones"; section 4.3; the FIFO ticket queue of the window (`go/internal/shipwindow/shipwindow.go:188-191`, `:211-218`, `:268-285`) | A full verify under the window after two failed compares: a mean hold of 10.2 to 16.3 minutes at the target. The busy share is then 0.88 to 1.39. No bound: 2.15 retries and 50.5 verify minutes for each landing at the target. A lane with a long verify can also lose each compare (synthesis). One failed compare or three: a serial time of 10.2 minutes, or 46.5 verify minutes for each landing, at the target (base case). The value 2 is a start value in the policy (Q6). |
| D9 | The verify outside the window runs under the lane CPU share, with explicit `-p` and `-parallel` (L4). | F15, F16 | The host verification lock: at the target, the gates need `5.13 × 18.6 = 95` lock minutes each hour, over 60. No bound: F15. |
| D10 | Each slice has a stage key with `shadow` first. No shadow of this plan runs an extra verify. | F25; monitor R7 | A shadow that runs the outside verify too: it doubles the verify load and changes the times that it measures. |
| D11 | The enforce wave of W4 uses switchback blocks of 2 to 4 hours, judged at the window. | F23, F24 | Ships per hour from one wave: 26 cycles in each arm for a 2x change (F23). |
| D12 | W3, the enforce of W1 and the enforce of W4 each take a measured wave of their own. | F24, F25; spend R6 | Two timed changes in one wave: the effects then cannot be told apart. |
| D13 | `DefaultMaxHold` stays at 60 minutes until W4 enforces. Then a land-only grant takes a policy cap from the W2 data. | F10; monitor P4.8 | A lower cap now: today's holds need up to 60 minutes. |
| D14 | The land step at `local` keeps `HubTarget.Publish`, the plane lock and the fast-forward. | F9; ADR-0177 | A second ref update with `git update-ref <new> <old>`: a second home for the landing. |

**Consequences.**

- Good: the window hold falls from 35.6 minutes for each ship to about 1 to 2 (estimate). With the reservations of D8, the serial time is 1.3 to 2.0 minutes at the X of today. At the target, it is 2.6 to 6.3 minutes (section 4.3). The wait of 14.39 lane-hours mostly goes away.
- Good: a moved main costs a retry of 5 to 10 minutes (estimate) outside the window, not a full verify inside it.
- Cost: up to five verifies can run at once. The host carries them, so W3 must come first (D9).
- Cost: the verify work for each landing is 31.7 to 34.8 minutes at the X of today, and 35.2 to 43.4 at the target. Only D reduces it.
- Cost: a reservation stops the landings of the other lanes for one retry, about 5.3 minutes for each ship at the target (base case).
- Risk: the retry rule removes checks. The controls are in section 9.
- Risk: the order of the landings changes. A short verify lands before a long one. D8 bounds the wait of a long one: after two failed compares, its next retry lands.

## 6. Components

### 6.1 The index

| Id | Component | Stage key | Red test first (behavior) | Code homes | Measured wave | Owner |
|---|---|---|---|---|---|---|
| W0 | The split of each hold and the cost of each verify | none: records only | The parts of a hold add up to the hold. | `shipwindow_hold.go:53-54`; `landing_intent.go:31-54`; `cmd_composition_wiring.go:171-173` | none: evidence | console, because `landing_intent.go` is protected |
| W1 | The tier-1 retry rule: T2a plus the moved closure | `gates.identical_rebase.stage` | An enforced skip runs the moved closure with `-race`. | `identical_rebase_decision.go:26-44`; `go/internal/core/identity_carry_forward.go:43-92`, `:121-133`; `cmd_composition_wiring.go:92-105`, `:115-130` | after the T2a bar, one wave at enforce | console, as the T2a spec says |
| W2 | The land-only window in shadow | `gates.land_only_window.stage` (proposed) | Each cycle records its first window request and the main at that time. | `ship_recovery.go:45`; `shipwindow_hold.go:31-56`; `landing_intent.go:158-167` | one shadow wave | console |
| W3 | The CPU bound of a verify outside the window (L4) | its own unit | The composed gate passes `-p` and `-parallel` from the lane share. | `cmd_composition_wiring.go:156-162`; `go/internal/lanebudget/lanebudget.go:93-106`, `:118-128` | its own wave (spend section 7, step 3) | the unit of the branch `cl/composed-gate-explicit-p` |
| W4 | The land-only window at enforce, with the land reservation | `gates.land_only_window.stage` | A moved main releases the window before any rebase. | `ship_recovery.go:40-60`; `shipwindow_hold.go:105-118`; `native.go:320-354`; `go/internal/phases/ship/gitops_landing.go:51-54`; `shipwindow_lease.go:19-33`, `:45-53`; `landing/target.go:46-71`; `landing_intent.go:351`; `shipwindow.go:188-191`, `:211-218`, `:268-285` | one wave, in switchback blocks | console, because each file except `shipwindow.go` is protected (Q2) |
| W5 | The caps of a land-only hold and of a reservation | the policy caps of D13 and D8 | A hung land step loses the lease at the policy cap. | `go/internal/shipwindow/shipwindow.go:44`; `heartbeat.go:13`, `:73-78` | none: a guard | console |

### 6.2 The components

**W0. The split of each hold and the cost of each verify.**

- *Gap:* F6 measured the split in nine of 21 holds, by hand. Nobody measures the land step (F21) or the CPU of one verify (F15). Monitor P4.9 asks for the split of each hold into rebase, verify, scan and push.
- *What it adds:* `evolve wave latency` computes the split of each recovery hold from signals that exist. The grant and the release come from `shipwindow_hold.go:53-54`. The T2a decision marks the end of the rebase and the gates, as the monitor did by hand in wave 196 (`notes:179`).
- *What it adds in code:* one stamp at the start of the land step (`landing_intent.go:31-54`). It also records the CPU-seconds of each composed gate run beside its elapsed time (`cmd_composition_wiring.go:171-173`).
- *Red tests:* `TestHoldSplit_TheRebaseGatesShipTryAndLandPartsAddUpToTheHold`, `TestHoldSplit_AHoldWithNoDecisionReportsItsSplitAsUnknown`, `TestComposedGate_RecordsTheCPUSecondsOfEachRun`.
- *Measured wave:* none. It records only, so it runs in the next wave beside the timed change of that wave. The `timed_paths` list of S13 decides if the stamp counts (spend G9).
- *Rollback:* remove the records. No behavior reads them.

**W1. The tier-1 retry rule: T2a plus the moved closure.**

- *Gap:* F11, F12, F13. The tier-1 rule has no enforce path, and its skip as specified does not run the packages that main moved.
- *What it is:* slices 1 to 3 of [the T2a spec](../architecture/throughput-t2a.md) (§10), with its bar (§7.4) and its rollback (§8). This plan does not change them, except the refinement of Q3.
- *What it adds (Q3, proposal):* the decision lists the packages that main moved and their importers. An enforced skip then runs `compile` and the `test` gate with `-race` on that closure. The scope hook exists: `gateOverride` and `composedGatesWith` (`cmd_composition_wiring.go:92-105`, `:115-130`). The design is the one of the T2a analysis (`notes:384-388`).
- *The scan:* the scan of the ship then runs on the retry, as on each first verify, outside the window (D6). It holds the fixed pack and the importer closure of the change (`notes:373`). W1 does not change it.
- *Shadow:* the full gates run as today (`identical_rebase_decision.go:26-36`). The record adds the moved closure and a count of escapes. An escape is a red package of the full run that neither the moved closure nor the scan selects. This adds no gate run.
- *Red tests:* `TestIdenticalRebase_TheDecisionListsTheMovedClosure`, `TestIdenticalRebase_ShadowCountsARedOutsideTheSelectionAsAnEscape`, `TestIdenticalRebase_EnforceRunsTheMovedClosureWithRace`, `TestIdenticalRebase_AnEmptyMovedClosureRunsNoGateBeforeTheScan`, `TestIdenticalRebase_AScopeGapRunsTheFullGates`.
- *Measured wave:* first the T2a bar of 70 clean decisions. Then one wave at enforce. The primary metric is the gate minutes in each recovery hold. The guardrails are zero escapes and zero reds on main.
- *Rollback:* set `gates.identical_rebase.stage` to `shadow` (T2a spec §8).

**W2. The land-only window in shadow.**

- *Gap:* nobody knows how often main moves during a verify. The compare hit rate decides the retry count (section 4.3).
- *Stage key:* `gates.land_only_window.stage`, with the values `off`, `shadow` and `enforce` and the default `shadow`. The name is a proposal (Q7).
- *What it records:* for each cycle, the time of its first window request and the main at that time. Under E, the lane rebases at that time and starts its verify. For each recovery hold, `land_ms`, from the land-step stamp of W0 to the release.
- *What it computes:* `evolve wave latency` reads the landing times, and it builds for each lane the interval of an outside verify. The interval starts at the first window request plus the rebase time of the W0 split. Its length is the time of the gates and the scan in the W0 split of that lane. A lane gets `would_cas_hit=true` when no landing of another lane falls inside that interval. The landing intent already holds `PreMain` (`landing_intent.go:158-167`).
- *The bias:* today the window lets one lane verify at a time, so the landings come further apart than under E. Under E, verifies also share the CPU, so each verify takes longer (F15). Both effects put fewer landings in each interval of the shadow. So the shadow contention is a lower bound of the real contention. The rate of `would_cas_hit` is an upper bound of the real hit rate, and the W4 wave measures the real rate.
- *Red tests:* `TestLandOnlyWindowShadow_RecordsTheFirstWindowRequestAndItsMain`, `TestLandOnlyWindowShadow_TheIntervalStartsAtTheRebaseEndAndTakesTheGateAndScanTime`, `TestLandOnlyWindowShadow_ComputesWouldCasHitFromTheLandingsOfOtherLanes`, `TestLandOnlyWindowShadow_LandMsCoversOnlyTheLandStep`, `TestLandOnlyWindowShadow_RunsNoGateThatTheOffValueDoesNotRun`.
- *Measured wave:* one shadow wave. It gives an upper bound of the compare hit rate and the time of the land step over about 21 grants (F3).
- *Rollback:* set the key to `off`.

**W3. The CPU bound of a verify outside the window (L4).**

- *Gap:* F15, F16. Today only the window keeps two composed verifies apart. W4 lets up to five run at once.
- *What it is:* the unit of the branch `cl/composed-gate-explicit-p` (spend section 7). It passes `-p` and `-parallel` from the lane share (`lanebudget.go:93-106`) to the composed gate (`cmd_composition_wiring.go:156-162`). This plan did not check the state of that branch.
- *Measured wave:* its own wave, step 3 of the research order. The metrics are the load for each granted CPU and the gate minutes in a hold.
- *The link to this plan:* W4 does not enforce before W3 is on main.

**W4. The land-only window at enforce, with the land reservation.**

The flow of a lane at `enforce`:

1. After Audit or a carry, the lane rebases onto the current main, outside the window.
2. The lane commits. Its verify runs on that commit, outside the window, under the bound of W3.
3. The lane takes the window.
4. The ship reads the main-red stop and compares main with the tested base.
5. If they are equal, the ship fast-forwards main to the tested commit and writes its records.
6. The ship releases the window, and it ends the reservation of the lane, if any.
7. If main moved, the ship releases the window at once, before any rebase.
8. After the second failed compare, the lane takes the land reservation (D8). No other lane lands until it ends. If another reservation is live, the lane waits for its end first.
9. The lane rebases. If the tier-1 rule holds, it runs the retry of W1 outside the window and goes back to step 3.
10. If the tier-1 rule does not hold, or the retry is red, the lane ends its reservation. It then takes the route of today, through Build or Audit.
11. If a reservation passes its cap (W5), it ends with a signal, and the lane goes back to step 1.

The window never holds a verify. A reserved lane stops main for one retry, outside the window.

```mermaid
flowchart TD
  A[Audit or carry done] --> R[rebase onto main, outside the window]
  R --> V[commit, then verify the commit, outside the window]
  V --> W[take the window]
  W --> C{main equals the tested base?}
  C -->|yes| L[fast-forward main to the tested commit, write the records, release, end the reservation]
  C -->|no| X[release the window at once]
  X --> N{second failed compare?}
  N -->|yes| P[take the land reservation: no other lane lands]
  N -->|no| T{tier-1 rule holds?}
  P --> T
  T -->|yes| Q[rebase, run the moved closure and the scan, outside the window]
  Q -->|green| W
  Q -->|red| B[end the reservation; route of today: Build or Audit]
  T -->|no| B
```

- *Code homes:*
  - `ship_recovery.go:45`: no grant before the rebase. The rebase (`:47`) and the carry (`:57`, `:59`) run outside the window.
  - `shipwindow_hold.go:105-118`: the lease no longer spans the boundary from recovery to Ship.
  - `native.go:320-329`: the window wraps the land step, not `verifyAndLand`.
  - `gitops_landing.go:51-54` and `shipwindow_lease.go:19-33`, `:45-53`: the land step takes the window and compares.
  - `landing/target.go:46-71`: the fast-forward under the plane lock stays.
  - `landing_intent.go:351`: the resume of a landing takes the window at the same step.
  - `shipwindow.go:188-191`, `:211-218`, `:268-285`: the queue grants the lease only to its head ticket. The reservation is a ticket that sorts before each time ticket. It stays at the head while its lane runs the retry, with no lease held.
- *What it records:* the start and the end of each reservation, and the reason of the end. G2 adds the reservation time to the hold.
- *Red tests:* `TestLandOnlyWindow_TheWindowHoldsOnlyTheCompareAndTheFastForward`, `TestLandOnlyWindow_AMovedMainReleasesTheWindowBeforeAnyRebase`, `TestLandOnlyWindow_TheLandedTreeIsTheTestedTree`, `TestLandOnlyWindow_AMainThatMovedBackIsRefused`, `TestLandOnlyWindow_ANonIdenticalRebaseStillRoutesThroughBuild`, `TestLandOnlyWindow_AfterTwoFailedComparesTheLaneTakesTheLandReservation`, `TestLandOnlyWindow_AReservationRefusesTheLandStepOfEachOtherLane`, `TestLandOnlyWindow_AReservedLaneRunsItsRetryOutsideTheWindow`, `TestLandOnlyWindow_ARedRetryOrANonIdenticalRebaseEndsTheReservation`, `TestLandOnlyWindow_AResumedLandingTakesTheWindowOnlyToLand`, `TestLandOnlyWindow_TheShadowValueRestoresTheRouteOfToday`.
- *The enforce bar:*
  - one W2 shadow wave has been read;
  - W3 is on main;
  - W1 is at enforce with the moved-closure retry of Q3, and it held for its own measured wave (D12);
  - the operator answered Q1 and Q2;
  - the boundary profile of the local floor runs on main at each boundary, the late check of T2a spec §7.4 condition 6.
- *Why W1 is in the bar:* without W1, each retry is a full verify, and E is design A (D6). Each reservation then stops main for a full verify. At the target, the serial time is then `1 + 0.92 × 0.92 × 29`, about 25 minutes, above the bar.
- *Measured wave:* one wave in switchback blocks of 2 to 4 hours (D11). The primary metrics are the window wait for each grant and the serial time for each landing. The guardrails are zero reds on main, zero escapes and zero `ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN`. The other guardrails are zero reservations that end at the cap, and no rise of the load for each granted CPU against the W3 wave.
- *Rollback:* set `gates.land_only_window.stage` to `shadow`. The next load of the policy restores the route of today.

**W5. The caps of a land-only hold and of a reservation.**

- *Gap:* F10. A hung land step can hold the window for 60 minutes. A hung retry can keep a reservation, and main then stops for each lane.
- *What it adds for a hold:* a land-only grant sets `MaxHold` in its window options (`shipwindow.go:44`) from a policy value. The W2 record of `land_ms` sets the value, for example its p99 times 3.
- *What it adds for a reservation:* a reservation takes its own policy cap. In W4, its start value is the 60 minutes of `heartbeat.go:13`. W5 lowers it from the W0 record of V_r, for example its p99 times 2. Today a ticket has no cap of its own. Another lane removes it only when its owner is dead (`shipwindow.go:278-280`).
- *Red tests:* `TestLandOnlyWindow_AHungLandStepLosesTheLeaseAtThePolicyCap`, `TestLandReservation_AReservationEndsAtItsPolicyCapWithASignal`.
- *Measured wave:* none. It changes no green path.
- *Rollback:* each policy value returns to 60 minutes.

## 7. Order

1. **W0** at the next boundary. Each later number needs its split and its CPU record.
2. **W2** in shadow in the same wave. It adds records only, so it does not count as a timed change.
3. **W3** in its own measured wave. W4 lets up to five verifies run at once, so the CPU bound comes first (D9).
4. **W1** in the order of the T2a spec. Its moved-closure part waits for Q3.
5. **W4** at enforce in its own measured wave, after its bar. The bar includes W1 at enforce. W4 is the only slice that lifts the cap of F1.
6. **W5** after W4 holds for one wave.

The research gives L1 the same place, after L5, L3, L6 and L4 (spend section 7). W1 and W4 can stay in shadow together, because a shadow adds no timed change (D10). Each enforce takes its own wave (D12).

## 8. Verification

| Measure | Before (wave 196) | Target | Estimate for E | Source of the after value |
|---|---|---|---|---|
| Window hold for each ship | 35.6 min | no target of its own | 1 to 2 min | `base.ship_window` of `evolve wave latency` |
| Serial time for each ship: the hold plus the reservation time | 35.6 min | 10.5 min or less | 1.3 to 2.0 min at X = 1.36; 2.6 to 6.3 min at X = 5.13 | `base.ship_window` and the W4 record |
| Busy share of the serial step at X = 5.13 | `5.13 × 35.6 ÷ 60 = 3.0` | 0.9 or less | 0.22 to 0.54 | arithmetic on the row above |
| Window ceiling: the X where the serial time fills each hour | 1.69 ships per hour | above 5.13 | about 7.6 in the base case | arithmetic, section 4.3 |
| Window wait | 14.39 lane-hours, 25.0% of lane time | lower | under 1 lane-hour; about 0.05 from the reservations | `base.ship_window` |
| Grants for each ship | `31 ÷ 17 = 1.82` | no target | 1.53 to 1.58 at X = 1.36 | `base.ship_window` |
| Reservations for each ship | no reservation today | no target | 0.052 to 0.098 at X = 1.36 | the W4 record |
| Verify minutes for each landing | 35.6 (the hold) | not above today at the X of today | 31.7 to 34.8 at X = 1.36 | W0 |
| Escapes of the retry rule | no rule today | 0 | — | the W1 record; the boundary verdict |
| Ships per hour | 1.36 | not judged from one wave (F23) | — | `evolve wave latency` |

**How each goal is measured.**

- G1: the attribution of each red on main, the escape count of W1, and the boundary verdict.
- G2 and G3: the hold, the reservation time and the wait of each grant, in the switchback blocks of W4.
- G4: the verify minutes for each landing, from the split of W0.
- G5: the ledger row of each slice, with the verdicts of the loop-eval spec.

**The sample.** The noise of the window metrics is not measured (spend G7). If the s_log of a hold is 1.0, the noise rule of spend F8.1 gives `ceil(16 × 1.0² ÷ ln(10)²) = 4` grants in each arm for a 10x change. One wave has about 21 grants, so the blocks of one wave are enough for G2. This is a synthesis with an assumed s_log, and the first blocks of W4 also measure it.

**Limits.**

- The arithmetic takes landings at random and a fixed V. Real landings come in bursts (spend F3.3), so the real retry count can be higher.
- The arithmetic takes each compare as independent. A lane that waits for a reservation then sees the reserved landing, so its compare fails. The model does not count this wait as a part of the verify.
- The values of h_c, V_r and the CPU of a verify are estimates until W0 measures them. The serial time and G4 both depend on V_r (section 4.5).
- E does not make a verify cheaper. The host is the next constraint (section 4.3). T3 and T5b of the 10x plan own it.
- The retry rule trusts the import graph and the fixed pack of the scan. A test that reads a non-Go file outside the pack can escape it (F20). The boundary verdict is the late check.
- A flake on a retry sends the lane to the route of today and a full verify, not to a false green. A flake that gives a false green on the first verify is the same risk as today.
- The plan does not change T2b. If T2b enforces, the lane window of E serves only as the fallback (Q1).

## 9. Risks

| Risk | Control |
|---|---|
| A tree that nobody tested lands. | The land step compares main with the tested base and fast-forwards to the tested commit (D3, D4). `TestLandOnlyWindow_TheLandedTreeIsTheTestedTree` pins it. |
| The retry rule misses a red. | The shadow of W1 counts escapes before any enforce. The T2a bar needs zero escapes. The boundary verdict is the late check. The rollback events of T2a spec §8 apply. |
| Concurrent verifies overload the host. | W3 comes before W4 (D9). The load for each granted CPU is a guardrail of the W4 wave. |
| A lane with a long verify never lands. | After two failed compares, the lane takes the land reservation, and its next retry lands (D8). The window holds no verify. |
| Retries grow with X. | The short retry of W1 (D6). The reservation of D8 limits each lane to two retries. W1 is in the bar of W4, and the hit rate of W2 is an input to it. |
| A reservation stops main for a long time, and the serial time passes the bar. | The cap of each reservation (W5). The serial time is the primary metric of the W4 wave, and a reservation that ends at its cap is a guardrail. A V_r above about 14.5 minutes reopens the choice (section 4.5). |
| A protected rule gets weaker. | A rebase that is not identical keeps the route through Build (D7), with its test. The operator approves each protected edit (Q2). |
| A land step hangs with the window held. | The heartbeat of the lease stays. W5 lowers the cap of a land-only hold. |
| The measure mixes two changes. | One timed change in each wave (D12), and switchback blocks (D11). |
| Two plans change the same lane path (E and T2b). | Q1. E stays the fallback when T2b is at `shadow`. |
| A shadow changes the times that it measures. | No shadow of this plan runs an extra verify (D10). |
| The single writers of the ledger and the journal | Both stay inside the land step (D2). |

## 10. Open questions

- **Q1. Which path lands the lanes after this plan: E now and T2b later, or T2b only?**
  - *Facts:* both take the verify out of the lane window (F18, section 4). For lane landings, they exclude each other. The 10x plan made T2b the first enforced merge mode (D5).
  - *Recommendation:* build E now, because each of its slices is measured in one wave. Move T2b to enforce when its record meets its rule. E then stays the fallback path when the integration stage is at `shadow`.
  - *When answered:* the same change adds an "Amended by" note to D5 of the 10x plan (`docs/plans/pipeline-throughput-10x-2026-11.md:138`).
- **Q2. Do you approve the protected edits?** W0 adds one stamp in `landing_intent.go`. W4 changes `ship_recovery.go`, `native.go`, `landing/` and `landing_intent.go` (F17). The rule of `integrity_surface.go:144` stays true (D7). *Recommendation:* an approval scoped to each item, as for earlier protected edits.
- **Q3. Does the T2a skip run the moved closure with `-race` (W1)?**
  - *Facts:* this changes T2a spec D10, under which a skip runs no gate. The scan then runs as today.
  - *Recommendation:* yes. It covers the class of 2750 (F13). With the scan, the retry of E is 5 to 10 minutes (estimate, section 4.3).
  - *When answered:* the same change adds an "Amended by" note to D10 of the T2a spec (`docs/architecture/throughput-t2a.md:265`).
- **Q4. Does a verify outside the window run under the lane share, with no single-holder lock (D9)?** *Recommendation:* yes. The host lock cannot carry 95 lock minutes each hour.
- **Q5. Who switches the blocks of the W4 wave?** The switchback design comes from the `experiments` table of the loop eval (loop-eval plan, slice P0b). This plan did not check if that slice is on main. If it is not, each switch is a policy edit at a block edge, and a policy edit needs the operator. *Recommendation:* wait for P0b, or approve the policy edits at the block edges for the W4 wave only.
- **Q6. Do the start values come from the records of W0 and W2?** The values are the two failed compares before a reservation (D8), the cap of a reservation and the cap of a land-only hold (W5). *Recommendation:* yes. Each value goes into `policy.json`, not into the environment.
- **Q7. Is the stage key name `gates.land_only_window.stage`, with the default `shadow`?** *Recommendation:* yes, with its row in the stage registry and the ratchet file, as the T2a key has.
