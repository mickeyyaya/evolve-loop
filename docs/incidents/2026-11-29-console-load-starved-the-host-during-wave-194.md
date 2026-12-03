---
schema: incident-record/1
id: 2026-11-29-console-load-starved-the-host-during-wave-194
title: "The console ran review lanes, gate queues and a fix swarm with test runs during wave 194, past its limit of one suite"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: [console-full-suite-guard-during-a-wave]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The console ran review lanes, gate queues and a fix swarm with test runs during wave 194, past its limit of one suite

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-11-29, while wave 194 ran, the console ran three review lanes, two gate queues and fix swarms on the host. Two review lanes ran test floors at the same time. Each of these floors ran the `cmd/evolve` package for more than 1000 s (`src-01`, `src-02`). The check-in procedure allows 1 console suite at any time ([console-checkin-sop.md](../operations/console-checkin-sop.md), section A8). The host load was 56.68 at 16:44 (`src-02`).

The cause "the console load starved the host verification lock" is a hypothesis. No controlled run without the console load exists. The [verify-lock record](2026-11-29-wave-194-verify-lock-contention.md) gives the lock events of the wave.

## Trigger and level

- **Trigger:** the wave 194 retrospective. Step A8-seats of the check-in read GAP: "no record of console seats and suites" (`src-08`). The text of the item `verify-lock-wait-bound-under-load` names the console lanes as a candidate cause (`src-12`).
- **Impact:** not measured. The console load is one candidate cause (C3) of 53 lock events in 14 cycles. No run isolates its part.
- **Level:** record. The console broke one of its own limits during a wave, and no control counted it.

## Timeline

The `uptime` lines print the local time of the host, UTC+8. `src-07` shows the offset: its UTC stamp is 19:30:15Z and its `uptime` time is 3:30. A time of hours and minutes only is the precision of its source.

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 15:33:16 | The review lane of `src-02` starts its first seat, for the branch `cl-swr-05` (seat label `20261129T153316Z`). | `src-02` |
| 15:53:03 | The review lane of `src-01` starts its first seat, for `cl-swb-2`. Two review lanes now run at once. | `src-01` |
| 16:18:36 | The lane of `src-02` starts the seats of `cl-swr-09`. The floor before them ran `cmd/evolve` for 1047.785 s, and the package failed. | `src-02` |
| 16:18:44 | The lane of `src-01` starts the seats of `cl-swb-5`. The floor before them ran `cmd/evolve` for 1028.808 s, and the package failed. | `src-01` |
| 16:44 | The lane of `src-02` ends. Its last line gives the load averages 56.68 63.30 68.76 (file time 16:44:37). | `src-02` |
| 16:49:27 | A fix round of 8 agents writes its last output (file time). Its summary gives "each with an independent verifier". | `src-10` |
| 16:51:50 | The check-in reads A8-seats GAP. It reads A8-load OK: the lowest of 60 samples in 15 minutes is 2.60 per core. | `src-08` |
| 16:53:56 | The gate queue of `src-03` ends (file time). Three gate tries for `cl-swq-07` timed out on the load, at 36.11, 39.52 and 35.86. The gate of `cl-swq-04` started at 36.56 and opened PR #1927. | `src-03` |
| 16:58:21 | A third review lane starts a docs review seat. | `src-05` |
| 17:09 | The lane of `src-01` ends with the load averages 41.23 44.57 50.14 (file time 17:09:20). | `src-01` |
| 18:09 | The gate queue of `src-04` starts the gate of `cl-gc-hermetic` at a load of 27.55. | `src-04` |
| 18:26:46 | The third review lane starts the seats of `cl-swb-4`. | `src-05` |
| 18:36:43 | The fix swarm writes its last output (file time). Its summary names 52 agents, and a mutant verifier after each fix. | `src-09` |
| not captured | The console stops its review lanes and its fix queue. The note in `src-07` gives "about 19:15Z". No file time or signal gives the stop. | `src-07` |
| 19:18 | The third review lane ends with exit code 0 and the load averages 39.02 54.73 55.01 (file time 19:18:03). | `src-05` |
| 19:23 | The gate queue starts `cl-sw-x5` at a load of 23.66. That try times out on the load. | `src-04`, `src-06` |
| 19:30:15 | The load averages are 15.20 23.35 37.73, and the pool of wave 194 has 2 live lanes. The top process is an `evolve.test` at 48.5% CPU. | `src-07` |
| 19:33 | The gate queue starts `cl-sw-x5` again at a load of 13.58. | `src-06` |
| 19:58 | The gate queue starts `cl-bb5-darwin-margin` at a load of 8.67. | `src-06` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`. The ids `src-01` to `src-04` are the ids of the manifest of the bundle `bundles-wave194/2026-11-29-console-load-starved-the-host-during-wave-194/`, where each copy is `src-NN-<file>`. The row of each other source names its place. A "file time" is the modification time of the source at its source address, read with `stat` on 2026-11-30.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `bitcdvhz4.output`, review lane | `52abf8db7529a22385d3d3375ca82d64a3aec88ce0a53ce69f873b8f01515c04` |
| `src-02` | `byf3oqan0.output`, review lane | `8e84cf03c92677dbecf1a689895e9ada0ba20fe5442ba828f60d47ad29f06072` |
| `src-03` | `boojr7xgx.output`, gate queue | `13a465f80041cf0a8db40cb74eda5a424fc54d34cda2ea7a0d3da032fab0fc5f` |
| `src-04` | `bb09wxymq.output`, gate queue, as captured at 550 bytes | `38ea105acecfae0f223a005b48a5163385dc7bbfcc581449dd57602eafb00037` |
| `src-05` | `bfh5ghxj8.output`, review lane, as `<sha256>.bfh5ghxj8.output` | `d4cc3320c820c6d4fc53962e1b85616937ee683d2d314671f8442fb5cc0449e4` |
| `src-06` | the later content of `bb09wxymq.output`, 2609 bytes, as `<sha256>.pr1936-gate-queue-1.txt` | `5f298e11360d81c27bc925b101d2bdff91f1b2c3dc7212caead466c4652d931a` |
| `src-07` | `load-after-console-stop.txt` | `c266dff84d8e6e3e01fd0be961056f32dc6e35d71708cba3665232f378d98ddd` |
| `src-08` | `checkin.json`, copy `src-01` of the bundle `2026-11-29-wave-194-verify-lock-contention` | `38b3a14d1da8bee413effc723197d7d1cbc951281f07fd632f15b663fc551ae9` |
| `src-09` | `wivw964f5.output`, fix swarm, as `<sha256>.wivw964f5.output` | `4a1ea347a131ccddc22c44eb8d7595deb9c3fc1daaf3a563dd32e2a9c18ea512` |
| `src-10` | `win5hbv4p.output`, fix round, as `<sha256>.win5hbv4p.output` | `bdc430a13c243b519bae7fefa2e65ef2f204ac033259c8177d78748c46a6b918` |
| `src-11` | `status.json`, copy `src-02` of the bundle `2026-11-29-wave-194-verify-lock-contention` | `cf2b751b48d4032ff1552142c1d2a948efd1e79a74959712e96971b643211731` |
| `src-12` | `verify-lock-wait-bound-under-load.json`, copy `src-07` of the bundle `2026-11-29-wave-194-verify-lock-contention` | `88723dc20a86b1117ce4b9a682dc0ae63ec9e6ff3cb6cdb1bdca80b1bb48da55` |

The two floors that ran `cmd/evolve` at the same time (`src-01`, `src-02`):

```text
== cl-swb-5 r1 go/evolve: [] non-md=17 msg: feat: retry a held audit that waited, as an advisory boundar
FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	1028.808s
simp agent-code-simplifier-20261129T161844Z-5dbc PASS
== cl-swr-09 r1 go/evolve: [] non-md=10 msg: refactor: host sentinel functions take parameter objects, no
FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	1047.785s
simp agent-code-simplifier-20261129T161836Z-e6c1 PASS
```

The load lines (`src-02`, `src-01`, `src-05`, `src-07`):

```text
 0:44  up 23 days,  1:15, 4 users, load averages: 56.68 63.30 68.76
 1:09  up 23 days,  1:40, 4 users, load averages: 41.23 44.57 50.14
 3:18  up 23 days,  3:49, 4 users, load averages: 39.02 54.73 55.01
2026-11-29T19:30:15Z
 3:30  up 23 days,  4:01, 4 users, load averages: 15.20 23.35 37.73
console lanes stopped at about 19:15Z (TaskStop of review lanes L, M, N and fix queue C); wave 194 pool live 2
```

## Root cause and contributing factors

- **Fact:** two review lanes ran floors at the same time. The floor of `cl-swr-09` lies between the seats at 15:54:30 and at 16:18:36, and the floor of `cl-swb-5` lies between 15:53:36 and 16:18:44 (`src-01`, `src-02`). So their `cmd/evolve` runs of 1047.785 s and 1028.808 s overlapped by at least 9 min 36 s. This is a synthesis, and it assumes that each lane runs the floor of a branch after the seats of the branch before it.
- **Fact:** the limit is 1 console suite at any time, and no verb counts the console suites ([console-checkin-sop.md](../operations/console-checkin-sop.md), section A8). The check-in reads this step as GAP (`src-08`).
- **Hypothesis:** the console load made the floors of the wave lanes slower. These floors then held the host verification lock longer, and more floors missed the 15-minute bound. Not confirmed: no wave ran with the console load as the only changed factor.
- **For the hypothesis:** 9 of the 41 captured lock events fall between 15:33:16 and 19:18:03, in cycles 2707, 2709 and 2717. 6 of them fall between 15:53:03 and 16:44:37, while two review lanes ran at once ([verify-lock record](2026-11-29-wave-194-verify-lock-contention.md), its `src-12` to `src-14`).
- **Against the hypothesis:** 26 of the 41 captured lock events came before 05:13, and no evidence shows console activity at that time. The check-in load step read OK at 16:51:50 (`src-08`).
- **Confound:** the load fell to 15.20 by 19:30:15 (`src-07`). The brake had also cut the wave pool to 2 live lanes by then (`src-07`), so the fall does not isolate the console.
- **Not captured:** if the floors of the console lanes take the host verification lock. If they do not, they add load but no queue at the lock.

## Analysis

- **Symptom:** the host load stayed between 39 and 57 (1-minute average) at each captured `uptime` line from 16:44 to 19:18 (`src-01`, `src-02`, `src-05`).
- **Chain (hypothesis):** 1. lane floors miss the lock bound ← 2. lane floors run slowly ← 3. the host load is high ← 4. the console runs two or more suites beside the wave ← 5. no guard limits the console suites.
- **Escape:** the limit is a rule in a guide, not a guard. The check-in has no reading of the console suites (`src-08`). The item `console-full-suite-guard-during-a-wave` adds the guard. In wave 194, cycle 2707 built that item and did not ship it (`src-11`). Cycle 2707 also had the most lock events of the captured cycles: 11.
- **Partial control:** the gate queues wait for a load tier before each gate (`tier <28`, `tier <40`) and time out on the load (`src-03`, `src-06`). The review lanes and the fix swarms have no such wait in the captured output.
- **Instance fix:** the console stopped its lanes. The stop time is not captured.
- **Class fix (open):** the guard of the item `console-full-suite-guard-during-a-wave`.
- **Regression test:** none yet.

## Approaches taken

1. **Gate queues with a load tier** (`src-03`, `src-06`). Kept. It limits only the gates. Three tries of one gate timed out before 16:53:56. The queue delayed the gates, and it did not lower the load.
2. **Stop the console lanes** (`src-07`). Kept. The load fell. The brake had also cut the wave pool at that time, so the result does not isolate the console.
3. **Keep one line for each started seat in the check-in note**, as the guide asks. No such note is captured for wave 194.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Build the item `console-full-suite-guard-during-a-wave`: a second console suite during a wave is refused, and the refusal gives its reason.
- Emit one signal at the start and at the end of each console suite, so that step A8-seats reads a count, not a GAP.
- Test the hypothesis with a controlled run: one wave at width 5 with no console suite. Compare the A4 count with wave 194.
- Find out if the floors of the console lanes take the host verification lock. Record the answer in the guide.
- Done: the console copied `src-07` into the backup store as `<sha256>.load-after-console-stop.txt`, with the same sha256.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the count of console suites that run at the same time during a wave. The target is 1 or fewer, read from the signals of the guard.

## Lessons

- A limit that only a guide states, and that no verb counts, does not hold while a swarm runs. The item `console-full-suite-guard-during-a-wave` makes it a guard.
- A time in a console note is not evidence. The stop time of the lanes is "about 19:15", because no command printed it.
