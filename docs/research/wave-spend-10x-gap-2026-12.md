# Wave spend and the 10x gap: where the lane time of waves 195 and 196 went (research, 2026-12)

- **Status:** research, 2026-12-03. It does not decide. The plans decide.
- **Plans:** [the 10x plan](../plans/pipeline-throughput-10x-2026-11.md) holds the slices T0 to T5c. [The layered-latency plan](../plans/layered-latency-2026-12.md) holds the slices S1 to S13. [The ship-window plan](../plans/ship-window-verify-outside-2026-12.md) holds the window design of lever L1.
- **Earlier research:** [the 10x research](pipeline-throughput-10x-2026-11.md) reads wave 194. [The loop-eval research](loop-eval-design-2026-12.md) gives the noise rule. The one home of the identity X = S·U/W is [loop-eval section 3.3](../architecture/loop-eval.md#33-the-throughput-identity).
- **Companion:** [the pipeline monitor agent research](pipeline-monitor-agent-2026-12.md) designs the per-wave monitor. The wave 196 monitor wrote the readings that this dossier uses.
- **Sources:** the two latency readings, the notes of the wave 196 monitor and the noise reading are copied verbatim to [sources/2026-12-03-wave-spend-10x-gap/](sources/2026-12-03-wave-spend-10x-gap/README.md). This dossier cites a file of that folder as `notes/<file>`, and a line as `notes/<file>:<line>`.

Date: 2026-12-03. Method: we read the latency readings of waves 195 and 196 and the wave 194 reference snapshot with `jq`. We read the 15 readings of the wave 196 monitor, its final section and its T2a analysis. We opened each cited code line in this worktree, at the base `d43058f191`. We ran a live web search on 2026-12-03 for the outside claims of section 5. "Synthesis" marks our own inference.

The question of this dossier, from the console brief of 2026-12-03: "where did the lane time of waves 195 and 196 go, how far is each segment from the 10x target, and which changes close the gap, in what order?" The operator rule of the same day gives the aim: "for every wave, there must be a monitor agent to observe the behavior and the goal is to improve 10x latency and performance and stability and robustness and efficiency."

| Label | Meaning |
|---|---|
| *Measured* | a number from a reading file or a command, with its source |
| *Code read* | a `path:line` that we opened in this worktree |
| *One sample* | one read of the process list or one event, not a rate |
| *Outside* | a link that the live search of 2026-12-03 returned |
| *Synthesis* | our own inference or arithmetic |
| *Correction* | a fact that replaces a claim of the brief or of the monitor report |

**Terms used throughout.**

- **Lane-hour:** one hour of one lane. The lane time of a cycle runs from its first span start to its last span end.
- **W:** lane-hours per ship. **X:** ships per wall-clock hour. **S:** slots. **U:** lane-hours over the slot capacity. The identity is X = S·U/W.
- **Ship window:** the serial lease that one lane holds while it lands. A **recovery hold** is a hold that a lane takes after a peer moved main.
- **Composed gates:** the compile, test, acs and apicover gates that run again on the rebased tree.
- **Host verification lock:** the single-flight lock that the build floor and the audit tier take before a host test run.
- **ρ, E[S], W_q:** the busy share of a server, the mean hold and the mean queue wait.
- **c_s, c_a:** the coefficient of variation of the hold, and of the time between two arrivals.
- **10x share of a segment:** the lane-hours per ship of the segment in wave 194, divided by 10.
- **s_log:** the standard deviation of the natural log of a duration.

## Table of contents

- [The answer in short](#the-answer-in-short)
- [1. The 10x target and its units](#1-the-10x-target-and-its-units)
- [2. Where the lane time went](#2-where-the-lane-time-went)
- [3. The critical path and the serial resources](#3-the-critical-path-and-the-serial-resources)
- [4. The gap of each segment to its 10x share](#4-the-gap-of-each-segment-to-its-10x-share)
- [5. Outside practice](#5-outside-practice)
- [6. The measured levers and their code homes](#6-the-measured-levers-and-their-code-homes)
- [7. Work in flight and the order](#7-work-in-flight-and-the-order)
- [8. The noise](#8-the-noise)
- [9. Adopt or reject](#9-adopt-or-reject)
- [10. Refinements to adopt](#10-refinements-to-adopt)
- [11. Gaps and limits](#11-gaps-and-limits)

## The answer in short

- Wave 196 used 3.39 lane-hours per ship. Wave 195 used 5.20, and the wave 194 baseline used 6.735 (F2.1).
- Most of that fall came from fewer cycles that did not ship: their lane time fell from 1.98 to 0.38 lane-hours per ship (F2.4). The mean of a shipped cycle did not move outside the noise (F8.2).
- Wave 196 landed 1.36 ships per hour. That is 2.65 times the baseline of 0.513, and 3.77 times below the target of 5.13 (F1.4).
- The ship phase did not shrink. It took 26.46 lane-hours in wave 195 and 26.45 in wave 196. At five slots, 10x needs a W of 0.975 or less, and the ship phase alone costs 1.56 per ship (F1.4, F2.5).
- One serial ship window sets the pace. It was held 35.6 minutes per ship, so the utilization law caps the wave at 1.69 ships per hour (F3.2).
- Lanes waited 14.39 lane-hours for the window, 25% of all lane time (F3.1). For the last 208 minutes of the wave, the window ran eight holds back to back (F3.3).
- The order: first the evidence and the cheap fixes that are in flight, one timed change in each measured wave. Then verification leaves the window, which is the only lever that lifts the cap (section 7).

## 1. The 10x target and its units

**F1.1** The baseline is wave 194. Its X is 0.513 ships per hour: 16 ships in a window of 31.19 h. Its W is 6.735 lane-hours per ship (`docs/architecture/loop-eval.md:137-143`). Label: measured.

**F1.2** The operator restated the target of the 10x plan on 2026-12-02: 0.513 ships per hour as the baseline and 5.13 as the target. The repository holds only the proposal, as question Q6 of the eval plan (`docs/plans/loop-eval-2026-12.md:248`). The 10x plan still states the target 6.0 (`docs/plans/pipeline-throughput-10x-2026-11.md:36`). Label: operator decision; its record in a repository file is open (G1).

*Implication:* the target is a rate, 5.13 ships per hour. A budget in lane-hours per ship follows from X = S·U/W.

**F1.3** The brief of this dossier gives the baseline as "W = 5.13 lane-hours per ship" and the target as 0.513. These two values are the ships per hour of F1.1 and F1.2. No wave has a W of 5.13: wave 194 has 6.735 and wave 195 has 5.204 (F2.1). This dossier uses the units of the repository. Label: correction.

**F1.4** The W budget for 10x depends on S and U. The table gives four forms of it.

| Form | S | U | W for 10x (lane-hours per ship) | Arithmetic |
|---|---|---|---|---|
| W of wave 194 over 10 | 5 | 0.691 | 0.674 | 6.735 ÷ 10 |
| W of wave 195 over 10 (the form of the monitor report) | 5 | 0.902 | 0.520 | 5.204 ÷ 10 |
| X = 5.13 at the S·U of wave 196 | 5 | 0.922 | 0.899 | 4.612 ÷ 5.13 |
| X = 5.13 at full use of five slots | 5 | 1.0 | 0.975 | 5 ÷ 5.13 |

Wave 196 has X = 17 ÷ 12.48 h = 1.362. That is 2.65 times 0.513, and 5.13 is 3.77 times above it. Source: the `slots` fields and the samples of `notes/latency-wave196-final-2026-12-03.json`. Label: synthesis, arithmetic on measured values.

*Implication:* at five slots, a W above 0.975 cannot give 5.13 ships per hour. More slots raise that budget, but the 10x plan puts width last, and more lanes join the same window queue (F3.2).

## 2. Where the lane time went

**F2.1** The totals of the three waves, all from `evolve wave latency --json --samples`:

| Measure | Wave 194 | Wave 195 | Wave 196 |
|---|---|---|---|
| Cycles with samples | 34 | 19 | 20 |
| Ships | 16 | 13 | 17 |
| Lane time (lane-hours) | 107.76 | 67.65 | 57.57 |
| W (lane-hours per ship) | 6.735 | 5.204 | 3.387 |
| Window (h) | 31.19 | 15.00 | 12.48 |
| X (ships per hour) | 0.513 | 0.867 | 1.362 |
| U (lane-hours over slot capacity) | 0.691 | 0.902 | 0.922 |
| Lane time of cycles that did not ship | 30.93 | 25.73 | 6.42 |

Sources: `docs/research/pipeline-health-readings/2026-12-02/latency-reference-194.json`, `notes/latency-wave195-2026-12-03.json` and `notes/latency-wave196-final-2026-12-03.json`. A ship is a cycle with a `ship` span of verdict PASS, the rule of `go/internal/lanetime/noise.go:68-72`. The monitor gives 1.33 ships per hour for wave 196, over 00:08Z to 12:56Z (`notes/wave196-10x-notes.md:334`). The readings window is 12.48 h, so it gives 1.36. Label: measured.

**F2.2** The phases of waves 195 and 196:

| Phase | 195 lane-hours | 195 share | 195 per ship | 196 lane-hours | 196 share | 196 per ship |
|---|---|---|---|---|---|---|
| ship | 26.46 | 39.1% | 2.035 | 26.45 | 45.9% | 1.556 |
| build | 30.30 | 44.8% | 2.331 | 22.81 | 39.6% | 1.342 |
| audit | 7.21 | 10.7% | 0.555 | 4.95 | 8.6% | 0.291 |
| tdd | 2.62 | 3.9% | 0.202 | 2.31 | 4.0% | 0.136 |
| scout, triage and other phases | 0.48 | 0.7% | 0.037 | 0.51 | 0.9% | 0.030 |
| gap between phases | 0.58 | 0.9% | 0.045 | 0.55 | 1.0% | 0.032 |
| **total** | **67.65** | **100%** | **5.204** | **57.57** | **100%** | **3.387** |

Source: the `phases` block of each reading, in nanoseconds, converted to hours. Label: measured.

**F2.3** Inside the phases, the ship spans grew from 33 to 40. The failed ship spans took 21.80 h in 20 spans in wave 195, and 22.86 h in 23 spans in wave 196. Build model time fell from 17.12 h to 14.47 h. The build gate median fell from 18.8 to 8.6 minutes, and the audit gate median from 13.2 to 3.9 minutes. Source: the samples and the `gate_median` fields of the readings. Label: measured.

The gate medians come from a mix of changes that shifts between waves, so they make no claim (`notes/wave196-10x-notes.md:69`).

**F2.4** The cycles that did not ship took 25.73 h in wave 195. They were 2729 (8.17 h), 2730 (7.58 h), 2732 (9.13 h) and three cycles under 1 h. In wave 196 they took 6.42 h: 2748 (2.85 h), 2753 (3.54 h) and 2760 (0.03 h). Per ship, that is 1.98 against 0.38.

The mean lane time of a shipped cycle was 3.22 h (n 13) against 3.01 h (n 17). Source: the samples of the two readings. Label: measured.

*Implication:* W fell because fewer cycles failed, not because a shipped cycle got faster. Three cycles move this number, so it is not a slice effect (F8.2).

**F2.5** The ship phase is now the largest phase. Per ship, it fell 24%, from 2.04 to 1.56 lane-hours. The other phases fell 42%, from 3.17 to 1.83 lane-hours. The 1.56 of the ship phase alone is above the 0.975 cap of F1.4. Label: synthesis, arithmetic on F2.2.

*Implication:* no change outside the ship phase can reach 10x at five slots.

## 3. The critical path and the serial resources

### The ship window

**F3.1** Wave 196 is the first wave with a window record (slice T0). The `base.ship_window` block of the reading is citable, and its two checks pass. It has 31 grants: 21 to the recovery holder and 10 to the ship holder.

| Field | Value |
|---|---|
| Wait total | 51,800.6 s = 14.39 lane-hours (25.0% of lane time) |
| Hold total | 36,313.2 s = 10.09 lane-hours (17.5% of lane time) |
| Recovery wait, p50 and p90 | 1,524.9 s (25.4 min) and 3,171.5 s (52.9 min) |
| Recovery hold, total and p90 | 36,292.1 s and 3,210.3 s (53.5 min) |
| Ship-holder wait, p50 and p90 | 0.002 s and 5,070.1 s (84.5 min) |

Wave 195 has no window record: its block has n 0 and is not citable. Source: `notes/latency-wave196-final-2026-12-03.json` and `notes/latency-wave195-2026-12-03.json`, key `base.ship_window`. Label: measured.

The wait and the hold together are 24.48 lane-hours, 92.5% of the 26.45 lane-hours of the ship phase. The record does not say that each wait lies inside a ship span. Label: synthesis.

*Implication:* most of the ship phase is the window: a wait for it, or a hold of it.

**F3.2** The utilization law is U = X·S (P5.2). The window held 605.2 minutes for 17 ships, which is 35.6 minutes per ship. With X = 1.362 per hour, the busy share over the wave window is 1.362 × 35.6 ÷ 60 = 0.808. At a busy share of 1.0, the window lands at most 60 ÷ 35.6 = 1.69 ships per hour.

| Busy share ρ | Hold per ship for X = 5.13 | Cut from 35.6 minutes |
|---|---|---|
| 0.7 | 8.2 min | 4.3 times |
| 0.9 | 10.5 min | 3.4 times |
| 1.0 | 11.7 min | 3.0 times |

Label: synthesis. The law is exact; the inputs are measured (F3.1, F2.1).

*Implication:* the window caps the wave below 5.13 ships per hour, whatever the lanes do before it.

**F3.3** The first recovery hold started at 01:48Z. From 01:48Z to 12:53Z the window was held 604.9 of 665 minutes, 91% (`notes/wave196-10x-notes.md:333`). From 09:24:58Z to 12:52:55Z, eight recovery holds ran back to back, with a gap of 1 s or less between them:

| Cycle | Hold | Minutes |
|---|---|---|
| 2754 | 09:24:58 to 09:48:28 | 23.5 |
| 2755 | 09:48:29 to 09:52:43 | 4.2 |
| 2757 | 09:52:43 to 10:40:09 | 47.4 |
| 2756 | 10:40:10 to 11:03:08 | 23.0 |
| 2759 | 11:03:08 to 11:36:08 | 33.0 |
| 2758 | 11:36:09 to 12:02:33 | 26.4 |
| 2762 | 12:02:33 to 12:25:52 | 23.3 |
| 2761 | 12:25:52 to 12:52:55 | 27.3 |

The sum is 208.1 minutes. The landing of 2761 at 12:52:55Z is the last landing of the wave. Source: `notes/wave196-10x-notes.md:140`, `:161-162`, `:203`, `:224`, `:260`, `:276`, `:296` and `:309`. Label: measured.

*Implication:* the end of the wave is the end of a serial chain on the window. For the last 3.5 hours, 28% of the wave window, the critical path is the window alone. Synthesis.

**F3.4** Kingman's formula gives the mean queue wait of one server (P5.1):

W_q ≈ (ρ ÷ (1 − ρ)) × ((c_a² + c_s²) ÷ 2) × E[S]

| Input | Value | Source |
|---|---|---|
| ρ | 0.91 over the busy period (01:48Z to 12:53Z), or 0.808 over the wave window | F3.3, F3.2 |
| E[S] | 28.8 min, the mean of the 21 recovery holds | 36,292.1 s ÷ 21 (F3.1) |
| c_s | 0.733: a standard deviation of 21.1 min | the 17 holds over 1 min (`notes/wave196-10x-notes.md:12`, `:203`, `:224`, `:260`, `:276`, `:296`, `:309`) and 4 holds at 0 |
| c_a | 1, an assumption (random arrivals) | not measured (G2) |

| ρ | Fixed holds (c_s = 0) | Measured c_s | Random holds (c_s = 1) |
|---|---|---|---|
| 0.91 | 145.6 min | 223.9 min | 291.2 min |
| 0.808 | 60.6 min | 93.2 min | 121.2 min |

The observed mean wait of a recovery grant is 27.0 minutes (p50 25.4, p90 52.9). Over all 31 grants it is 27.8 minutes (F3.1). Label: synthesis, with measured inputs.

*Implication:* the observed wait is 2.2 to 10.8 times below each prediction. The formula does not fit this queue as it stands.

**F3.5** Kingman's formula takes an open queue with an infinite source of arrivals. The window serves at most five lanes, so at most four lanes wait. A wait then has a bound near (N − 1) × E[S] = 4 × 28.8 = 115 minutes. The observed p90 of 52.9 minutes is about 1.8 holds. Label: synthesis.

In a closed system, a high ρ does not grow the queue without limit. It takes throughput: lanes stay idle in the queue and start no new work. The response time law for a closed system is the right yardstick (P5.2). Label: synthesis.

**F3.6** The monitor report compares its Kingman values of 131 to 263 minutes with "waits 73 to 352 minutes" (`sources/2026-12-03-pipeline-monitor-agent/report.md:139-146`). Those values are the blocker waits that `evolve wave status` prints for a cycle after a peer moved main (`notes/wave196-10x-notes.md:12`, `:126`, `:296`). The 352.3 minutes of cycle 2744 hold three recovery holds of its own, and one of them broke at the 60-minute cap (`notes/wave196-10x-notes.md:119`). A blocker wait is not a queue wait. The queue wait is 27.0 minutes on average (F3.1). Label: correction, synthesis.

*Implication:* the claim of the report that "the queue is behaving as theory says" does not follow from these numbers. The conclusion that the window is the constraint stands on F3.2 and F3.3 instead.

**F3.7** Each landing makes the lanes that wait stale. At 09:24:55Z the landing of 2744 moved main. Within 3 s, 2754, 2755 and 2757 each took the window as ship holder, released it in under 1 s and got `SHIP_GIT_FLEET_REBASE_NEEDED` (`notes/wave196-10x-notes.md:123`). The wave counted 21 of these events (`notes/wave196-10x-notes.md:299`). Label: measured.

*Implication:* the queue makes its own work. Each lane that waits must rebase and verify again after each landing ahead of it. Merge queues at scale remove this convoy (P5.3, P5.4).

**F3.8** In nine recovery holds, the rebase and the composed gates took 167.3 minutes in total. The nine values are 37.1, 11.0, 0.9, 31.4, 11.8, 23.5, 17.5, 15.7 and 18.4 minutes. The next ship try in the same hold took 3 to 21 minutes more (`notes/wave196-10x-notes.md:346`, `:188`). The hold of 2755 was short because the composed gates skipped: "no package of the change needs it" (`notes/wave196-10x-notes.md:184`). The hard cap `DefaultMaxHold = 60 * time.Minute` (`go/internal/shipwindow/heartbeat.go:13`) broke one hold of 64.7 minutes (2744). Label: measured, code read.

**F3.9** The window covers the gates and the next ship try. `holdShipWindow` at `go/internal/core/ship_recovery.go:45` takes the window before the rebase at `:47` and before the composed re-check in `scopedMergeCarryForward` at `:59`. `keepShipWindowOnlyForShip` keeps the lease when the next phase is Ship (`go/internal/core/shipwindow_hold.go:105-110`). `runPhase` releases it only when that ship run ends, through the defer at `:116` (`:112-118`). Label: code read.

### The host verification lock

**F3.10** Build and audit lanes waited 3.22 h at the host verification lock in wave 196, 5.6% of lane time. In wave 195 they waited 4.47 h, 6.6%. Source: the `lock_wait` fields of the readings. The monitor counted 96 wait pairs and 149.5 minutes held (`notes/wave196-10x-notes.md:300`). Label: measured.

With 149.5 minutes held over a 749-minute window, ρ is 0.20. The mean wait is 2.0 minutes and the mean hold is 1.56 minutes, a ratio of 1.29. At ρ = 0.20 with c_a = c_s = 1, Kingman gives a wait of 0.25 holds, about 5 times less. Either the floors arrive in bursts, or the hold count is shorter than the real hold. The data do not separate the two (G4). Label: synthesis.

*Implication:* the lock is not on the critical path of the tail. In the tail the lanes waited on the window, and the host load fell to 3.6 on 14 cores at 11:30Z (`notes/wave196-10x-notes.md:250`).

### The host CPU

**F3.11** One composed `make test` ran four test binaries at about 730% CPU. The load was 46.75/29.25/19.11 on 14 cores at 12:30Z (`notes/wave196-10x-notes.md:293`). Label: one sample.

The composed gate sets only `GOMAXPROCS`, through `lanebudget.Env` (`go/cmd/evolve/cmd_composition_wiring.go:155`; `go/internal/lanebudget/lanebudget.go:118-128`). It passes no `-p` and no `-parallel` (`ArgsFor`, `go/internal/lanebudget/lanebudget.go:93-107`). The build floor passes both (`go/internal/core/build_floor_reviewer.go:331`). The share is the host CPUs over the live width (`go/internal/lanebudget/lanebudget.go:54-58`, `:72`). The default `-p` of `go test` is GOMAXPROCS, so a lane runs up to the share squared in threads (`notes/wave196-10x-notes.md:311`). Label: code read.

*Implication:* when the tail drains to one lane, the composed gates inside a hold run 14 × 14 threads under `-race`. The effect on the hold time is a hypothesis; no run with a capped `-p` exists for comparison.

## 4. The gap of each segment to its 10x share

The table splits W into segments that do not overlap. "Host work" is the host time of a phase minus its lock wait. The 10x share is the wave 194 value divided by 10, so the shares add up to 0.674.

| Segment | 194 per ship | 10x share | 195 per ship | 196 per ship | 196 ÷ 10x share | W of 196 without the segment |
|---|---|---|---|---|---|---|
| Ship, failed spans | 1.623 | 0.162 | 1.677 | 1.345 | 8.3 | 2.042 |
| Ship, landing spans | 0.196 | 0.020 | 0.358 | 0.211 | 10.8 | 3.176 |
| Build, model | 1.649 | 0.165 | 1.317 | 0.851 | 5.2 | 2.536 |
| Build, host work | 1.291 | 0.129 | 0.764 | 0.350 | 2.7 | 3.037 |
| Host-lock wait, build and audit | 0.536 | 0.054 | 0.344 | 0.190 | 3.5 | 3.197 |
| Audit, host work | 0.851 | 0.085 | 0.361 | 0.176 | 2.1 | 3.211 |
| Audit, model | 0.248 | 0.025 | 0.099 | 0.066 | 2.7 | 3.321 |
| TDD | 0.187 | 0.019 | 0.202 | 0.136 | 7.3 | 3.251 |
| Scout, triage and other phases | 0.078 | 0.008 | 0.037 | 0.030 | 3.8 | 3.357 |
| Gap between phases | 0.076 | 0.008 | 0.045 | 0.032 | 4.2 | 3.355 |
| **W** | **6.735** | **0.674** | **5.204** | **3.387** | **5.0** | — |

Source: `jq` over the three readings of F2.1; each column adds up to the W of its wave. Label: measured for the per-ship values, synthesis for the shares and the ratios.

The lane time of cycles that did not ship cuts across these rows. Per ship, it was 1.93 in wave 194, 1.98 in wave 195 and 0.38 in wave 196 (F2.4).

*Implication:* the two ship rows hold 1.556 of the 3.387 lane-hours per ship. They are 1.37 lane-hours per ship above their 10x share, the largest absolute gap. Build model time is next, 0.69 above its share. Each segment is at least two times above its share. With the X form of F1.4 (0.899), each share is 1.33 times larger, and the order of the gaps does not change. Synthesis.

## 5. Outside practice

The live web search ran on 2026-12-03. Section 3 uses P5.1 and P5.2, section 6 uses P5.3 and P5.4, and section 8 uses P5.5.

**P5.1** Kingman's formula, also the "VUT equation", gives the mean wait of a G/G/1 queue. It is the product of a utilization term, a variability term and the mean service time. It is exact as ρ goes to 1 ([Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula)). The form with c_a² and c_s² is in [Bartolucci and Vivo, arXiv 2605.27202](https://arxiv.org/pdf/2605.27202). That paper also shows that the mean task time can fall while the system delay grows, when tasks queue for a scarce server. Label: outside.

**P5.2** The utilization law is U = X·S. Utilization cannot pass 1, so the output rate cannot pass 1/S ([Denning, 2008](https://cs.unibg.it/arrigoni/impianti/articoli/Denning_2008.pdf)). For a closed system of N users with a think time Z, the interactive response time law is R = N/X − Z ([Jain, operational laws](https://classes.engineering.wustl.edu/~jain/cse567-08/ftp/k_33ol.pdf)). Label: outside.

**P5.3** The GitHub merge queue makes a temporary branch, for example `main/pr-2`, with the target branch, pull request 1 and pull request 2. CI runs on that branch, and the queue merges it when the checks pass. If an earlier pull request fails, the queue removes it and makes the branch again ([GitHub docs, managing a merge queue](https://docs.github.com/en/enterprise-server@3.19/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)). Label: outside, vendor documentation.

**P5.4** The Zuul dependent pipeline tests queued changes in parallel. It takes as given that the changes ahead of each change will merge. The result is the same as a test of one change at a time. Its window starts at 20 changes, grows by 1 at each merge and halves at each failure ([Zuul project gating, 9.4.0](https://zuul-ci.org/docs/zuul/9.4.0/gating.html)). Label: outside, project documentation.

*Implication:* in both designs, the verification runs outside the serial step. The serial step only confirms that the tested base is still main, then moves the ref. The [monitor research](pipeline-monitor-agent-2026-12.md#4-scaled-merge-queues-verify-outside-the-lock) has more systems of this shape.

**P5.5** Lehr's rule gives n ≈ 16σ²/δ² for each group of a two-group comparison. It holds at a two-sided α of 0.05 and 80% power ([Hanley, McGill](https://jhanley.biostat.mcgill.ca/c607/ch07/16_s_sq_over_d_sq.pdf); [Penn State STAT 509](https://online.stat.psu.edu/stat509/book/export/html/660)). Label: outside.

## 6. The measured levers and their code homes

Each lever cites the findings that measure it. Each code home is a line that we opened in this worktree.

| Id | Lever | Evidence | Code home | Slice | State on 2026-12-03 |
|---|---|---|---|---|---|
| L1 | Verify before the window; hold it only to land | F3.1 to F3.9 | `go/internal/core/ship_recovery.go:45-59`; `go/internal/core/shipwindow_hold.go:105-118`; `go/internal/shipwindow/heartbeat.go:13` | T2b, and a window design that no slice holds yet | T2b in shadow: 17 composed, 18 delivered (`notes/wave196-10x-notes.md:341`) |
| L2 | No composed re-check on a byte-identical rebase | 15 of 17 shadow events say `would_skip=true`: 14 green, 1 red (2750) (`notes/wave196-10x-notes.md:338`) | `go/internal/core/identical_rebase_decision.go:37-44` accepts `shadow` and `enforce` alike; `recheckAndDecide` always runs the gates (`:25-35`) | T2a | shadow; the enforce path is not built |
| L3 | Keep the full output of the composed gate | the red package of 2750 is recorded nowhere (`notes/wave196-10x-notes.md:367`, `:379`) | `go/cmd/evolve/cmd_composition_wiring.go:147-168`, with a 64 KiB tail in memory at `:148`; the event carries a bounded tail (`go/internal/core/composition_carryforward.go:48`) | evidence for T2a | branch `cl/composed-gate-evidence` |
| L4 | An explicit `-p` for the composed gate | load 46.75 on 14 cores (F3.11) | `go/cmd/evolve/cmd_composition_wiring.go:155`; `go/internal/lanebudget/lanebudget.go:93-107`, `:118-128` | none; T1 is the nearest | branch `cl/composed-gate-explicit-p`; lands after wave 197 |
| L5 | Single-run cover in the build floor | 52 of 52 shadow events agree; 13 plain runs took 105.3 min, 1.8% of lane time (`notes/wave196-10x-notes.md:339`) | default `shadow` at `go/internal/policy/budgets_recovery.go:241`; signal at `go/internal/core/cover_single_run.go:22` | none | enforce shipped as `3c286b1b86` on `cl/policy-single-run-enforce`; wave 197 measures it |
| L6 | Clear a stale, unheld `index.lock` before the stage | 2748 failed twice on the same lock, 2.85 lane-hours (`notes/wave196-10x-notes.md:13`) | `stageTrackedEdits`, `go/internal/phases/ship/worktree_ship.go:104-111` | none | branch `cl/ship-stale-index-lock` |
| L7 | Rotate a closed pool at the run cap | utilization 0.93, with 4.4 of 62.4 slot-hours idle; 21 ready items refused (`notes/wave196-10x-notes.md:309`, `:350`) | `go/internal/policy/fleet_orchestrator.go:69`, `:137`; `go/internal/fleet/pool.go:263-265`; `go/internal/poolrotation/poolrotation.go:85-98`, which needs integration enforce at `:92-93` | T5a | rotation records only; it needs T2b at enforce |
| L8 | Spend limit and retry ladder at the first red round | build model 0.851 lane-hours per ship; 3 spend-limit events, and all three cycles shipped (`notes/wave196-10x-notes.md:340`, `:357`) | stage key `workflow.cycle_spend.stage`, `go/internal/core/cycle_spend_limit.go:14-22` | T4d | shadow; the evidence is mixed |
| L9 | Composed gate reads the verdict store | 98% of the package results of the floor are uncacheable: 59 green against 3,626 (`notes/wave196-10x-notes.md:207`) | `Lookup` at `go/internal/testverdict/store.go:37`; no store read in `cmd_composition_wiring.go:147-168` | T3a, then T3b | second order until T3a names the reasons |

## 7. Work in flight and the order

| Unit (branch) | Lever | State on 2026-12-03 | When it lands |
|---|---|---|---|
| `cl/policy-single-run-enforce` | L5 | commit `3c286b1b86` | before wave 197, as the one timed-path change of that wave |
| `cl/composed-gate-explicit-p` | L4 | branch at `d43058f191`; the console reports the build | after wave 197 |
| `cl/ship-stale-index-lock` | L6 | branch at `d43058f191`; the console reports the build | at a boundary |
| `cl/composed-gate-evidence` | L3 | branch at `d43058f191`; the console reports the build | at a boundary |

Source: `git branch --list` in this repository on 2026-12-03. The build state comes from the console record, not from a repository file (G8). The rule "one timed-path change for each measured wave" is slice S13 (`docs/plans/layered-latency-2026-12.md:162`).

The order, with the reason for each step:

1. **Wave 197 measures L5 alone.** It has the lowest risk: 0 disagreements in 52 events. S13 allows one timed-path change in each measured wave.
2. **L3 and L6 land at a boundary.** L3 adds evidence and L6 removes a failure. Neither changes the time of a green path. Synthesis: the `timed_paths` list of S13 decides this (G9).
3. **Wave 198 measures L4.** Its acting-layer metrics are the load for each granted CPU and the time of the composed gates in a hold.
4. **L2 waits for one shadow wave with L3 in place.** The red of 2750 then names its package. The T2a analysis asks for the enforce path first, then a scoped run on the packages that main moved (`notes/wave196-10x-notes.md:384-390`).
5. **L1 needs an operator decision and a switchback measurement.** It removes the cap of F3.2 and is the largest lever. The monitor research gives the shape (R1).
6. **L7 follows T2b at enforce.** `Decide` refuses a rotation while the integration stage is not at enforce (`go/internal/poolrotation/poolrotation.go:92-93`).
7. **L8 stays in shadow** until T4b, T4d and a larger sample (`notes/wave196-10x-notes.md:357`).

Steps 1 to 4 are small and clean the evidence. Step 5 is the constraint. The constraint moves after each fix, so each wave measures the path again.

## 8. The noise

**F8.1** The noise reading of waves 185 to 194 gives an s_log of 0.879 for the lane time of shipped cycles, with n 82. Its source is the row "lane time, shipped cycles" of `notes/noise-2026-12-02-waves185-194.json`. The rule is `nPerArm` in `go/internal/lanetime/noise.go:133-137`, with `noiseRuleSigmas = 4.0` (`:10`) and the ratios 1.2 and 2.0 (`:12-13`). It computes n = ceil(4² × s_log² ÷ ln(r)²). Label: measured, code read.

For a 2x change, n = ceil(16 × 0.773 ÷ 0.480) = 26 for each side. For a 20% change, n = 373. This is Lehr's rule on log durations (P5.5). Label: synthesis, arithmetic.

**F8.2** Wave 196 has 17 shipped cycles, and wave 195 has 13. Both are below 26, so this pair cannot show a 2x change. The mean of a shipped cycle went from 3.22 h to 3.01 h, inside the noise (`notes/wave196-10x-notes.md:335`). Label: synthesis.

*Implication:* this wave does not show that any slice worked. The fall of W comes from three cycles that did not ship (F2.4).

**F8.3** The window metrics act at a lower layer: the hold for each landing and the wait for each grant. One wave gives 21 recovery holds. Their s_log is not measured (G7). The loop eval judges a change at the layer where it acts ([loop-eval section 2](../architecture/loop-eval.md#2-why-the-eval-measures-at-the-acting-layer)). Label: synthesis.

## 9. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Verify outside the serial window; the window only moves main to a tested tree | Adopt (R1) | F3.2, F3.3, F3.9, P5.3, P5.4 |
| The utilization law to size the hold for each ship | Adopt (R2) | F3.2, P5.2 |
| Kingman's formula as a yardstick for the window | Adopt, with the closed-system note | F3.4, F3.5 |
| Kingman's formula as a law for the wait of a lane | Reject | F3.5: the source is five lanes, not an open stream |
| A blocker wait compared with a queue wait | Reject | F3.6 |
| T2a at enforce now | Reject for now | F3.8; L2: no enforce path, and the red of 2750 has no package |
| A slice claim from wave 196 | Reject | F8.2 |
| More slots before the window fix | Reject | F1.4, F3.2: more lanes join the same queue |

## 10. Refinements to adopt

| Id | Refinement | From |
|---|---|---|
| R1 | The window holds only the landing: a check that the tested base is main, then the ref move. Each verify runs before the grant. | F3.2, F3.9, P5.3, P5.4 |
| R2 | The hold for each ship must fall to 10.5 minutes or less at ρ 0.9, from 35.6 minutes. | F3.2 |
| R3 | Each wave reports the window as a queue: grants, E[S], c_s, ρ, the mean wait and the ceiling 60 ÷ hold per ship. | F3.1, F3.2, F3.4 |
| R4 | A queue wait is compared only with a queue wait. | F3.6 |
| R5 | The host verification lock records a request, a grant and a release stamp for each hold. | F3.10 |
| R6 | One timed-path change in each measured wave; each change is judged at its acting layer. | F8.2, F8.3 |
| R7 | The 10x plan records the restated baseline 0.513 and the target 5.13. | F1.2, F1.3 |

## 11. Gaps and limits

- **G1.** The operator decision of 2026-12-02 on the 10x target has no record in a repository file. The 10x plan still states 6.0 (F1.2).
- **G2.** The arrival variation c_a of the window is not measured. The Kingman rows take c_a = 1 (F3.4).
- **G3.** The record does not show that each window wait and hold lies inside a ship span (F3.1).
- **G4.** The meaning of the 149.5 held minutes of the host lock is not defined in the notes. The Kingman reading of the lock is open (F3.10).
- **G5.** The load of 46.75 is one process sample. No run with a capped `-p` exists for comparison (F3.11).
- **G6.** The loop-eval split of W into first pass, rework, waste and gaps (`docs/architecture/loop-eval.md:133`, `:144`) is not computed here. Our rebuild of wave 194 gave 2.19 + 2.56 for the first two terms, against 1.24 + 3.53, so our rule for a first pass differs.
- **G7.** The s_log of the window metrics is not measured (F8.3).
- **G8.** The build state of the units in flight comes from the console record (section 7).
- **G9.** The S13 list `timed_paths` decides if L3 and L6 count as timed-path changes. This dossier did not read that list.
- **G10.** The 10x share of a segment takes an equal cut of each segment. A real path cuts some segments more than others (section 4).
