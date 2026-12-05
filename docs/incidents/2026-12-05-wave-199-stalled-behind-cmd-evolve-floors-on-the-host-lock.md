---
schema: incident-record/2
id: 2026-12-05-wave-199-stalled-behind-cmd-evolve-floors-on-the-host-lock
title: "Wave 199 shipped nothing in 2 hours: cmd/evolve floors held the host lock for a mean of 477 s, and light claims waited behind them for a mean of 1,055 s"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: [HOST_VERIFY_LOCK_WAIT, HOST_VERIFY_LOCK_HELD, HOST_VERIFY_LOCK_LONG_WAIT, BUILD_FLOOR_STEP_TIMED]
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "HOST_VERIFY_LOCK_WAIT", filters: [{field: "outcome", op: "eq", value: "abandoned"}], unit: "wave", since: ""}
  baseline: {value: 9, units: 1}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# Wave 199 shipped nothing in 2 hours: cmd/evolve floors held the host lock for a mean of 477 s, and light claims waited behind them for a mean of 1,055 s

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

## Trigger and level

- **Trigger:** the watcher fired the brake A2 at 2026-12-05T06:52:14Z: age 2 hours, 0 of 11 cycles shipped, 10 lanes live. Plan: [host-verification-lock-at-10-lanes-2026-12.md](../plans/host-verification-lock-at-10-lanes-2026-12.md), section 2.10.
- **Impact:** 10 lanes ran for 2 hours and shipped 0 cycles.
  - The console counted a lock wait of 31,615 s in the first 2 hours. Wave 198 had 24,457 s in 15.4 hours.
  - The rebuilt tables give 38,645.8 s of host-lock wait and 859.7 s of tier-lock wait. The window is 05:11:41Z to 07:05:58Z (ev:src-12, ev:src-14).
  - The status total, 39,505.5 s, is the sum of the two.
  - The first ship, cycle 2794, landed at 07:00:50Z. X was about 0.48 ships/h at 07:05:58Z (wave 198: 0.911).
- **Level:** record. The wave stopped (loop-stop, drain), and the lever of wave 200 changed.
- **Duration:** about 2 hours of stall, from the launch at about 04:52Z to the first ship at 07:00:50Z.

## Timeline

All times are 2026-12-05 UTC.

| Time | Event | Evidence |
|---|---|---|
| 04:51:36 | Wave 199 starts at 10 lanes (run `20261205T045136Z`, cycles 2793 to 2802). | ev:src-06 |
| 05:06 | Reading 01: 10 of 10 lanes live, all in scout, 0 shipped. | ev:src-06 |
| 05:27 | Reading 02: load 25.99, 30.24, 26.69. Three lanes run `cmd/evolve` test processes. One uses 315% CPU. | ev:src-07 |
| 05:46:29 | DEGRADED `w199-lockwaits-on`: 4 LONG_WAIT events. The queue holds 8 to 10 claims. | ev:src-06 |
| 06:07 | Reading 04: the load falls to 4.80 and the queue grows to 11. Waits of 13.3 to 20.1 min continue. The hypothesis of a start burst is refuted. | ev:src-07 |
| 06:35:06 | Cycle 2794 passes the audit and its ship starts. The ship scan (`cmd/evolve` tests) runs for about 25.6 min before the window. | ev:src-07 |
| 06:52:14 | Watcher BRAKE `w199-checkin-A2-BRAKE`: 0 of 11 shipped at age 2 h. | ev:src-09 ev:src-06 |
| 06:53:17 | The console engages loop-stop (rc 0, nothing killed) and the wave drains. A blocker is filed at 06:54:09Z. | ev:src-08 |
| 07:00:50 | Cycle 2794 lands `85926b317c`. The window hold is about 6 s. | ev:src-07 |
| 07:05:32 | The console writes the root cause: floor scope. | ev:src-08 |
| 07:05:58 | Reading 07 corrects the hold count of readings 05 and 06. | ev:src-07 |
| 07:11:25 | The operator package is auto-approved: P0, no C at wave 200, P1, P2. | ev:src-08 |
| 07:26:47 | The console answers Q10: the ship scan of cycle 2794 took no host lock (99 packages, about 25.6 min, window hold 5.7 s). | ev:src-16 ev:src-17 |
| 07:27:51 | Reading 08 measures the first composed re-check after slice H: 838.1 s at a load of 17 to 18. | ev:src-15 |

## Key logs

Source: the lock signals of the first ACS suites, trimmed to one line each (ev:src-05 and ev:src-04).

```text
2026-12-05T05:13:02.072451Z [host] loop.warning INFO HOST_VERIFY_LOCK_HELD cycle=2793 seq=2 origin=verifylock.Observer — acs-suite held the host verification lock for 1m20.317s caller=seat cpu_ms=108267 held_ms=80317 load_per_core=1.85 source=acs-suite tokens=5
2026-12-05T05:13:02.193888Z [host] loop.warning INFO HOST_VERIFY_LOCK_WAIT cycle=2801 seq=1 origin=verifylock.Observer — acs-suite waited 12.327s at the host verification lock: acquired caller=seat outcome=acquired position=1 queue_len=1 source=acs-suite tokens=5 wait_ms=12327
```

Source: the floor steps (time, cycle, step, packages, milliseconds), 4 rows of 24 (ev:src-03). The last row is the run of the retake claim of cycle 2803, which started at 06:22:19Z. It is a cover step, not a hold of the host lock.

```text
05:46:51	2801	cover	./internal/citelemetry	855
05:47:40	2800	cover	./internal/bridge	42894
05:56:56	2793	cover	./cmd/evolve	555780
06:50:44	2803	cover	./cmd/evolve,./internal/ciparity,./internal/core,./internal/policy,./internal/scopedset	1704676
```

Source: the WAIT row of that retake (time, cycle, source, caller, outcome, wait in milliseconds; ev:src-12). The retake takes the tier lock, but its signal carries the host-lock code (follow-up RT1).

```text
06:22:19	2803	build-floor-retake	-	acquired	259701
```

## Root cause and contributing factors

- **Root cause.** One lock serves every verification claim in first-in first-out order (`go/internal/verifylock/queue.go`).
  - The 10 heavy holds held it for a mean of 477.5 s (4,774.5 s in all). 6 of them are joined to a `./cmd/evolve` cover step.
  - The 6 light floors held it for a mean of 15.2 s (91.3 s). The 9 ACS suites held it for a mean of 65.0 s (584.7 s).
  - A light claim waits behind the heavy claims that arrived before it. The 15 light claims held the lock for 676.1 s in all. They waited 15,823.0 s, a mean of 1,054.9 s. The heavy claims waited a mean of 1,128.5 s (ev:src-11, ev:src-12, ev:src-14).
  - The cover step is a different figure. The 6 cover steps with `./cmd/evolve` have a mean of 464.8 s, 22 times the 21.0 s of a light step. A step is not a hold. The 1,704.7 s step of cycle 2803 is a retake run.
- **Trigger.** The data change S2 of the boundary of wave 199 moved items from the directory `cmd/evolve` to files, with `fleet.orchestrator.file_cells` set to `["cmd/evolve"]` (ev:src-08).
  - The `decisions` row counts 15 items. The S2 file lists 18 items, and 14 name the directory. The count is not reconciled. The trigger does not depend on it.
  - 5 cycles ran a floor with `./cmd/evolve`: 2793, 2796, 2797, 2798 and 2803. 3 of them ran `cmd/evolve` test processes at the same time at reading 02 (ev:src-03, ev:src-15).
  - Wave 198 admitted one, behind the whole-package cell. The queue moved from admission to the lock.
- **Contributing factor 1.** The holds are not CPU-bound. `cpu_ms ÷ held_ms` has a median of 1.535 against a holder share of 5, so more CPU does not shorten a hold. This refuted the premise of the planned lever C.
- **Contributing factor 2.** 9 before-close claims gave up in the queue (7,645.9 s of wait). They cost lane time and appear in no hold count.
- **Contributing factor 3.** The 3 retake claims take the tier lock `integration-tier.lock`. They wait up to 5 minutes for it (859.7 s: 1 acquired, 2 unserialized). They are not host-lock claims.
  - The retake emits `HOST_VERIFY_LOCK_WAIT` with the text "at the host verification lock" (`go/internal/core/build_floor_retake.go:146-160`).
  - So the 3 rows sit inside the status total of the host lock. This is a mislabelled signal (follow-up RT1).
- **Contributing factor 4.** The monitor counted abandoned and unserialized WAIT events as holds with no HELD event (42% and 38% in readings 05 and 06).
  - The true count is 29 acquired host-lock claims, 25 HELD events and 4 claims with no HELD. It includes cycle 2794 and leaves out the retake rows.
  - A build of G2 started on the wrong count, and the console stopped it.
- **Contributing factor 5.** The first tables of the readings missed cycle 2794 (2 holds, 2 waits). The 2 waits are 3,598.7 s, and the status total differs from the table total by exactly that sum. Round 3 of the design built its numbers on the incomplete tables. The design review found it.

## Analysis

- **Why it was not caught.** The prediction for wave 199 named two tests: X above 0.911 and an idle slot-hours share below 59.7%. It named no test of the lock demand. S2 raised the load on the lock, which was already saturated in wave 198. No pass test can see this before the wave.
- **Why a first-in first-out queue hides the cause.** In such a queue each class gets nearly the same mean wait.
  - The measured means are 1,128.5 s for the 10 heavy claims and 1,054.9 s for the 15 light claims (ev:src-14).
  - A 15 s claim and a 477 s claim wait about the same time. So the all-class wait share shows no class. The readings 03 to 06 blamed a start burst.
- **Why the plan did not predict it.** The switch rule of the plan chose between C and F-a1 only, and it assumed that the holds were CPU-bound. The scope of the floor was not an input.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| P0: remove `cmd/evolve` from `fleet.orchestrator.file_cells`, keep 10 lanes | Restores the admission regime of wave 198. It is the clean measurement of the trigger. | Yes, wave 200 |
| Land C (holder share 8) at wave 200 | The premise is false (1.5 of 5 CPUs per hold). | No |
| P1: lock by scope, design B1 (two queues by floor weight) | Four designs scored in the plan, section 4.5. B1 scores 25, B4 scores 24 after the rescore of round 4. B1 lands only if the light claims of wave 200 waited more than 60 s at the median. | Yes, wave 201, after a design review |
| Continue G2 (a HELD event for each claim) | Its premise was a wrong count. | No, re-scoped |
| Raise the number of holders with no class (a token lock) | A new lock protocol, and it needs the answer of C. | No |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- **P0.** At the boundary of wave 200 the operator removes `cmd/evolve` from `fleet.orchestrator.file_cells`. Wave 200 runs at 10 lanes with this one change. C does not land. Decision of 2026-12-05T07:11:25Z.
- **P1.** The plan [host-verification-lock-at-10-lanes-2026-12.md](../plans/host-verification-lock-at-10-lanes-2026-12.md) designs the lock by scope for wave 201 (D10, components LS1 to LS7). A design review comes before any build.
- **P2.** G2 is re-scoped to the real gaps, and this record is written. The gaps are in the follow-ups below.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `HOST_VERIFY_LOCK_WAIT` (unit: `wave`, since: `-`, filters: `outcome eq abandoned`)
- **Baseline:** 9 over 1 wave(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- Open. The metric is the count of host-lock claims that gave up in the queue (`outcome=abandoned`).
  - The baseline is 9 in wave 199 at 07:05:58Z (ev:src-12). The target is 0. The count in wave 198 was not measured.
  - The metric starts at the first wave after the fix, so `since` stays empty until a wave runs.
  - Wave 200 checks P0: at most 1 cycle with a heavy claim in flight, and an all-class lock wait share of 15% or less.
  - Wave 201 checks B1 (plan, section 8.4). The median light wait is 60 s or less, and at most half of the wave 200 median. The load does not rise.

## Open follow-up

- **Retake signal (RT1).** The retake claim (`build-floor-retake`) takes the tier lock, but it emits the host-lock code. RT1 gives the tier lock its own code. This replaces the round 3 follow-up "G2, re-scoped", which treated the retake as a claim with a missing caller class. G2 must not add a HELD event for a claim that never held.
- **Monitor hold accounting.** The monitor and each reader count holds from `outcome=acquired` only (plan D11). They count the retake rows apart. They check each table against the status total before a design uses it (plan lesson L5).
- **HELD has no package field.** The class of a hold comes from `held_ms` today. LS2 adds `class` and `packages`. The proxy of 300 s puts one idle hold (cycle 2793, 457.9 s, 3.2 s of CPU) in the heavy class.
- **Admission change with no lock test.** A change of admission or of a cell has no pass test for the demand on the lock. Plan lesson L1 names the rule. No guard enforces it yet.

## Lessons

- A change that removes a throttle in front of a saturated resource moves the queue to the most expensive place. Name the resource and its utilization before the change (plan lesson L1).
- A lever needs its premise measured before it lands. C assumed a CPU-bound hold, and `cpu_ms ÷ held_ms` showed 1.5 CPUs of 5 (plan lesson L2).
- Count holds from `acquired` claims only (plan lesson L3, decision D11).
- Report the wait for each class of claim. A mean over all classes hides head-of-line blocking (plan lesson L4).
- Check a derived table against a second total before a design rests on it. The tables missed cycle 2794, and the status total showed it (plan lesson L5).
- A signal names the resource that it measures. The retake emitted the host-lock code for the tier lock (plan lesson L6).
- Name the instrument in each figure: a cover step is not a hold (plan lesson L7).
