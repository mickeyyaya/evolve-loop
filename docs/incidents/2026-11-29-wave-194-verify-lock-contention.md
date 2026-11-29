---
schema: incident-record/1
id: 2026-11-29-wave-194-verify-lock-contention
title: "Wave 194 floors missed the 15-minute host verification lock bound 53 times in 14 cycles, and the console engaged the brake"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: [HOST_VERIFY_LOCK_WAIT, BUILD_FLOOR_RETAKE_RED, BUILD_FLOOR_FLAKY_NEW_TEST]
prs: []
items: [verify-lock-wait-bound-under-load]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# Wave 194 floors missed the 15-minute host verification lock bound 53 times in 14 cycles, and the console engaged the brake

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-11-29 the check-in of wave 194 counted 53 events `verify-single-flight-unavailable` in 14 cycles (`src-01`). In each event, a build floor or an ACS suite did not get the host lock in time, and then ran without it. The console engaged the brake with `evolve loop-stop` at 16:51:48 (`src-04`). Cycle 2707 ran its build floor 14 times from 01:35 to 18:34 (`src-03`).

No cause is confirmed. Three hypotheses stay open: C1, the retakes of the host-cache tests; C2, the retry policy of the floors and the audits; C3, the console load. No fix has landed. The item `verify-lock-wait-bound-under-load` holds the design task (`src-07`).

The count of A4 includes 10 events in 4 cycles from before the wave started. The wave resumed these cycles from earlier waves (`src-20` to `src-24`). The events of wave 194 itself are 43 in 10 cycles, and that count is also over the threshold of A4.

## Trigger and level

- **Trigger:** step A4 of `evolve wave checkin` read "verify-single-flight-unavailable: 53 event(s) in 14 cycle(s); SHARED FAULT" (`src-01`). The threshold of A4 is 15 events of one kind in 3 cycles.
- **Not captured:** the check-in output that read BRAKE. The captured check-in ran 2 seconds after the brake, so it reads HELD with the same count (`src-01`, `src-04`). The text of the inbox item states that A4 gave BRAKE (`src-07`).
- **Impact:** the brake held wave 194 at 19 of 40 cycles shipped, with 3 live lanes (`src-02`). The brake lets the running cycles finish, and it starts no new wave (`src-01`, step A1). The wave status gives a lock wait of 28718327 ms, 7 h 58 min, for the wave (`src-02`, `lock_wait_ms`).
- **Level:** record. The fault stopped a wave. It is a repeat of the class of the [wave 185 record](2026-11-21-wave-185-verification-lock-stall.md).

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 01:33:41 | Cycle 2702 logs the first two events of the bundle. The text names the 15m0s wait bound. | `src-08` |
| 01:35:14 | The first build floor of cycle 2707 waits 6m30.624s, and it gets the lock. | `src-03` |
| 01:40:48 | Cycle 2703 logs an event with the short text `verifylock: context deadline exceeded`. | `src-09` |
| 01:53:35 | A floor of cycle 2707 is red, and its serialized retake is red too (`BUILD_FLOOR_RETAKE_RED`). | `src-17` |
| 03:11:56 | The 7 captured cycles reach their 15th event, in 5 cycles. The A4 threshold is met from this time. No check-in of this time is captured. | `src-08`, `src-12` |
| 05:12:00 | The last event of the morning: an ACS suite of cycle 2703. | `src-09` |
| 12:03:54 | A build floor of cycle 2709 waits 15m0.003s, then runs unserialized (`HOST_VERIFY_LOCK_WAIT`, WARN). | `src-03`, `src-13` |
| 13:24:16 | Cycle 2717 logs its first event. Its second build round runs from 10:41:40 to 16:30:58. | `src-14`, `src-18` |
| 16:41:39 | A build floor of cycle 2707 waits 15m0.002s, then runs unserialized. It is the 10th event of the cycle. | `src-03`, `src-12` |
| 16:51:48 | The console engages the brake. `evolve loop-stop` prints `"action":"engaged"` (file time). | `src-04` |
| 16:51:50 | The check-in reads A4 HELD with 53 events in 14 cycles. It reads A8-load OK, with a lowest load of 2.60 per core in 60 samples of 15 minutes (file time). | `src-01` |
| 16:51:51 | The wave status reads 19 of 40 cycles shipped and 3 live lanes (file time). | `src-02` |
| 17:01:08 | The console files the item `verify-lock-wait-bound-under-load` with the route `console-manual`. | `src-15` |
| 17:09:50 | The floor of cycle 2707 is red on two `TestDiskFloorOneHome_*` tests, and its serialized retake is green (`BUILD_FLOOR_FLAKY_NEW_TEST`). | `src-16` |
| 17:17:24 | The floor of cycle 2709 is red on three `TestDiskFloorOneHome_*` tests, and its serialized retake is green. | `src-16` |
| 18:12:51 | A build floor of cycle 2707 runs unserialized again, after the brake. It is the 11th event of the cycle. | `src-03`, `src-12` |
| 18:34:07 | The 14th build floor of cycle 2707 gets the lock after 0 s. | `src-03` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`. The ids `src-01` to `src-14` are the ids of the manifest of the bundle `bundles-wave194/2026-11-29-wave-194-verify-lock-contention/`, where each copy is `src-NN-<file>`. This record does not cite `src-05` and `src-06` of that bundle. The row of each other source names its place in the store. A "file time" is the modification time of the source at its source address, read with `stat` on 2026-11-30. In the log lines, `<hub>` replaces the hub path, because that path holds the account name.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `checkin.json` | `38b3a14d1da8bee413effc723197d7d1cbc951281f07fd632f15b663fc551ae9` |
| `src-02` | `status.json` | `cf2b751b48d4032ff1552142c1d2a948efd1e79a74959712e96971b643211731` |
| `src-03` | `lockwait.jsonl` | `92bd49f022cd51a9c3fe835dc02224a4462fd8359250319fe912a80073a63ff6` |
| `src-04` | `loop-stop.json` | `18fd5f1417dff699263e0ea4dada0c8218607e61f96cdc50764b68006542228f` |
| `src-07` | `verify-lock-wait-bound-under-load.json` | `88723dc20a86b1117ce4b9a682dc0ae63ec9e6ff3cb6cdb1bdca80b1bb48da55` |
| `src-08` | `abnormal-events.jsonl` of cycle 2702 | `ca2708fffa575fe6738fde8daec125037f0b647da2c01d66391a2ffe3b7ce1aa` |
| `src-09` | `abnormal-events.jsonl` of cycle 2703 | `f59bedded435d8159b8a9ad095cf8110ba9b12e28b2780802c279c7f251f1c51` |
| `src-10` | `abnormal-events.jsonl` of cycle 2705 | `a87829b25f8585f4da74b3d27a837d466cef2260a441df83dd7c515ba65a3ffd` |
| `src-11` | `abnormal-events.jsonl` of cycle 2706 | `9a50f30e97b8a12c83d96b51bae15b5a0eb110a7ab297f11ee2fb9a4805294a5` |
| `src-12` | `abnormal-events.jsonl` of cycle 2707 | `54c1862594f8c58c9827093e959fdbc1232a61ad82ba64ac20f126b4e29f86ca` |
| `src-13` | `abnormal-events.jsonl` of cycle 2709 | `443e885edd7f61ef3dcfb5ed5e97f0e49dbf1ef1f1ee69b603ee3e71a5c36211` |
| `src-14` | `abnormal-events.jsonl` of cycle 2717 | `9b4d2dd3e89a42587acc954ec3e0a09acba7b5a1e47b5123364bd5e99b11c335` |
| `src-15` | `inbox-add.txt`, copy `src-14` of the bundle `2026-11-29-wave-194-retrospective` | `5345255dec0cb059174be59c545550e4d86211330aa789cdd7abd00efce707a5` |
| `src-16` | `console-tasks-194l.txt`, copy `src-05` of the bundle `2026-11-29-cycle-2717-triage-narrowed-scope-in-prose` | `34d66b9ead5d703235b39dcde3c12e4bf940693f9da6f337d922430181c8b7c1` |
| `src-17` | `signals.ndjson` of cycle 2707, as `<sha256>.signals.ndjson` | `3250935c033c8c2aa0a528e75249af2e81cfa70bd45fb0a82e015a4229578715` |
| `src-18` | `signals.ndjson` of cycle 2717, as `<sha256>.signals.ndjson` | `2a25f721055bfee5de876f60d0cd11117ce6c257fa388c36f4e675fa1ec6d7cf` |
| `src-19` | `bb09wxymq.output`, the console gate queue, as `<sha256>.bb09wxymq.output` | `38ea105acecfae0f223a005b48a5163385dc7bbfcc581449dd57602eafb00037` |
| `src-20` | `loop.log` of the run `20261128T145433Z`, as `<sha256>.loop.log` | `91ec5e7ed416eb89d13aebd8b76f33c286b1157978095dfd27d848720957abcf` |
| `src-21` | `abnormal-events.jsonl` of cycle 2668, as `<sha256>.cycle-2668-abnormal-events.jsonl` | `4631273d0dcdba3cbdb338f7b9959b09f49d0aa6cb1ec72ba1616a4500d02590` |
| `src-22` | `abnormal-events.jsonl` of cycle 2676, the same form | `7883331c6704ab2ca91ce3ebef48ac5fa85bc4f1556fbf67ce89b29765235f99` |
| `src-23` | `abnormal-events.jsonl` of cycle 2677, the same form | `5abd397ed83e2f7145bd9c3a3bdbcd976852be2a27793e01aba73c0a86b176ce` |
| `src-24` | `abnormal-events.jsonl` of cycle 2683, the same form | `92136cd450747de3efe68f9b676eb22e47130e950106402c901f1a83f0c63f45` |
| `src-25` | `abnormal-events.jsonl` of cycle 2708, the same form | `8fa9aec4fc61cd60df472e74ed3481ec08888cbb8cca7c130f45656d80f9ac29` |
| `src-26` | `abnormal-events.jsonl` of cycle 2718, the same form | `874879c0ecd27e5bf8e1439be569baee30da09585d3b7d53a97fd7b0d7092683` |
| `src-27` | `abnormal-events.jsonl` of cycle 2721, the same form | `d837d029d54ac74d33f4e36f4b4681ad09916b57c0a83d3a7b1f6718a7a9bb27` |
| `src-28` | `status.json` at the end of the wave, as `<sha256>.w194-status-final.json` | `39df4a8a9e39eb3f535a5e6bb84b25c4d5ed5450d726b03595752b7a39e75b28` |

`src-01` starts with the stderr line `evolve wave: WARN:`, so it does not parse as JSON. The session log of 2026-11-29 in PR #1946 records this capture mistake. The A4 step of `src-01`:

```text
"id": "A4",
"reading": "verify-single-flight-unavailable: 53 event(s) in 14 cycle(s); SHARED FAULT",
"threshold": "15 event(s) of one kind in 3 cycle(s) is a SHARED FAULT",
"result": "HELD",
"action": "the brake is held: do not run the BRAKE procedure again"
```

The two texts of the event (`src-08`, `src-09`):

```text
2702 01:33:41Z build-floor: the host verification lock <hub>/.repo.git/evolve-verify.lock was not taken (verifylock: no turn at the host verification lock within the 15m0s wait bound, so this run goes unserialized: verifylock: context deadline exceeded), so this run went unserialized
2703 01:40:48Z build-floor: the host verification lock <hub>/.repo.git/evolve-verify.lock was not taken (verifylock: context deadline exceeded), so this run went unserialized
```

The signal of an unserialized floor (`src-03`):

```text
"ts":"2026-11-29T16:41:39...Z","cycle":2707,"code":"HOST_VERIFY_LOCK_WAIT","severity":"WARN","reason":"build-floor waited 15m0.002s at the host verification lock: unserialized"
```

## Root cause and contributing factors

No cause is confirmed. No intervention proof ran: no test and no controlled rerun of one factor.

- **Mechanism (code at `0dfd8180b`):** `acquireWithin` waits for the lock until the bound `MaxWait`, 15 minutes, and then returns an error (`go/internal/verifylock/verifylock.go:26`, `:36-44`). `firstCoverPass` records the abnormal event and runs the floor anyway (`go/internal/core/build_floor_reviewer.go:329-338`). The late floor keeps `lanebudget.Current()`, which is `ShareFor(false)`, not the share of the lock holder (`go/internal/lanebudget/lanebudget.go:79-84`). So a floor that misses the bound runs beside the floor that holds the lock.
- **Design, not defect:** the test `TestScopedCoverFunc_BehindAHeldLockWaitsOnlyItsBoundThenRunsUnserialized` pins this fallback.
- **The short text:** `acquireWithin` names the wait bound only when the context of the caller is still live (`verifylock.go:40-41`). The short text `verifylock: context deadline exceeded` thus means that the deadline of the caller ended first. 11 of the 41 captured events have the short text (`src-08` to `src-14`). Which deadline ended these waits is not captured.
- **Hypothesis C1, host-cache test retakes:** cycles 2707 and 2709 retook their floors on the `TestDiskFloorOneHome_*` tests (`src-16`). The fix of that test is in PR #1929, which the console opened from the branch `cl-gc-hermetic` at 18:23 (`src-19`). C1 explains retakes in 3 cycles only. The item states that cycles 2702, 2703, 2705 and 2706 had no such failure (`src-07`). The bundle holds no floor log of these 4 cycles, so that statement is not captured.
- **Hypothesis C2, retry policy:** each audit repair round, each move of main and each serialized retake runs one more floor. Cycle 2707 had 4 audit rounds, 2 main carries and 1 re-audit (`src-02`), and 14 build floors (`src-03`). Its signals show two serialized retakes that stayed red, at 01:53:35 and 02:17:07 (`src-17`).
- **Contributing factor, the count of A4:** `readCycleEvents` reads each event of each cycle of the wave read (`go/cmd/evolve/cmd_wave_checkin.go:154-166`). `countsAsAbnormal` has an upper time bound only (`go/internal/wavehealth/step_abnormal.go:63-69`). So A4 also counts the old events of a resumed cycle. The wave read of wave 194 holds 40 cycles, with 20 of them not shown (`src-28`). The item `wave-checkin-abnormal-step-counts-only-events-of-the-wave` holds the fix.
- **Hypothesis C3, console load:** the console ran review lanes, gate queues and a fix swarm in the afternoon. The record [console load](2026-11-29-console-load-starved-the-host-during-wave-194.md) gives its evidence. Against C3: 26 of the 41 captured events came before 05:13, and the bundle holds no console activity of that time.

## Analysis

- **Symptom:** 53 events in 14 cycles at 16:51:50 (`src-01`). The bundle holds 7 of the 14 cycles, with 41 events: 37 of build floors and 4 of ACS suites (`src-08` to `src-14`). 40 of the 41 came before the check-in. On 2026-11-29 the console rebuilt the count from the event files of the run folders (`src-20` to `src-27`). The rebuild gives the same 53 events in 14 cycles:
  - 40 events in the 7 cycles of the bundle;
  - 3 events in cycles 2708, 2718 and 2721, one in each;
  - 10 events in cycles 2668, 2676, 2677 and 2683. The loop of wave 194 resumed these cycles at phase ship (`src-20`, lines 227, 231, 1074 and 1220). Each of the 10 events has a time from 2026-11-28T01:52:20Z to 09:06:20Z, before the loop started at 14:54:33Z.
- **Share:** in wave 194 itself, 10 of the 34 cycles from 2687 to 2721 have the event, 29%. PR #1946 gave 14 of 34, 41%, in its plan and in the skill `issue-retro`, and that count includes the 4 resumed cycles. The change that adds this record corrects both texts.
- **Chain:** 1. 53 events ← 2. each event is a wait that ended at the 15-minute bound or at the deadline of the caller (`verifylock.go:36-44`) ← 3. the queue at the lock was longer than the bound ← 4. C1, C2 and C3 are the candidate causes of the long queue.
- **Queue:** the longest wait that got the lock was 13m11.049s, at 14:57:38 in cycle 2709 (`src-03`). The time that each floor held the lock is not captured.
- **Feedback (synthesis):** a late floor runs beside the holder, so it adds load while the queue is long. More load makes each floor slower, and a slower floor makes the queue longer.
- **Escape:** step A4 runs only when the console runs a check-in. The captured cycles met the A4 threshold at 03:11:56, 13 h 39 min before the brake. The focus item `in-wave-brake-trips-on-a-shared-fault` of the wave adds the brake in the wave (`src-02`). Cycle 2704 took it and ended in triage as `triage-empty-commitment` (`src-02`). So no code read the events while the wave ran.
- **Repeat:** the [wave 185 record](2026-11-21-wave-185-verification-lock-stall.md) has the same lock and the same bound at 8 lanes. Wave 194 ran at a width of 5 (`src-02`, `width_realized`).
- **Instance fix:** none. The brake held the wave.
- **Class fix (open):** the item `verify-lock-wait-bound-under-load` asks for a design with a measurement and three candidates (`src-07`).
- **Regression test:** none yet. The acceptance of the item names a unit test, and one full wave at width 5 with A4 OK (`src-07`).

## Approaches taken

1. **Brake the wave** with `evolve loop-stop` (`src-04`). Kept. The running cycles went on. Cycle 2707 ran 3 more build floors after the brake, and one of them ran unserialized (`src-03`).
2. **File one design item** that measures first and then scores three candidates (`src-07`). Open.
3. **Remove C1 at its source:** the host-cache test fix of PR #1929. In a PR. It removes one source of retakes, and it does not change the fallback.

No try failed in this record. No other try is captured.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Build the design of `verify-lock-wait-bound-under-load`. First measure the queue wait and the floor time of each event of waves 193 and 194. Then score three candidates. (a) A late floor stays in the queue. (b) Admission holds the backfill over a load threshold. (c) Console suites take the same lock.
- Test C3 with one controlled rerun: run one wave at width 5 with no console suite, and compare the A4 count.
- Test C2: count the floors of each cycle by cause (first run, retake, repair round, main move) from the signals of wave 194.
- Build the in-wave brake of the focus item `in-wave-brake-trips-on-a-shared-fault`, so that a shared fault brakes the wave without a check-in.
- Done: the console captured the abnormal events of the other 7 cycles (`src-21` to `src-27`).
- Build the item `wave-checkin-abnormal-step-counts-only-events-of-the-wave`, so that A4 and the stall trigger count only the events of the wave.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is step A4 of `evolve wave checkin` over one full wave at width 5. The target is OK, as the acceptance of the item states (`src-07`).

## Lessons

- A fallback that runs without the lock adds load when the load is already high. The item `verify-lock-wait-bound-under-load` makes the fallback a design question with a measurement.
- A shared-fault count that only a console check-in reads comes late. Here the threshold was met 13 h 39 min before the brake. The focus item `in-wave-brake-trips-on-a-shared-fault` moves the count into the wave.
- Each capture keeps stdout and stderr in two files. The session log of 2026-11-29 (PR #1946) records the rule.
