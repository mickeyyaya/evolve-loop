# Plan: a lane that waits for the ship window is not a stalled lane

- **Status:** built, 2026-12-04. The operator ruled on Q2, Q3, Q7 and Q8. The beat is a constant. The stall limit gives a WARN line and no stage key. The hung-holder blind spot is accepted until W5. This file was step 1 of the blocker procedure: the design, then the architecture review, then the build.
- **Round:** 2, 2026-12-04. Design review round 1 gave WARN from the architecture seat and from the code reviewer. Section 11 maps each finding to its change.
- **Item:** `lane-stall-detector-flags-a-lane-waiting-for-the-ship-window` (kind `fix`, route `console-manual`, priority class `correctness`, weight 0.85).
- **Design:** this file. **Decision:** the operator rulings of the status line; section 10 keeps the questions. **Research:** the wave 197 evidence of section 2.
- **Related:** [wave-checkin-verb-2026-11.md](wave-checkin-verb-2026-11.md) (step A5, its D7 and F2.17). [wave-stall-detection-and-verification-capacity-2026-11.md](wave-stall-detection-and-verification-capacity-2026-11.md) (F12.11 and D12, the ticket queue). The package notes [internal-shipwindow.md](../architecture/packages/internal-shipwindow.md), [internal-orchestrator.md](../architecture/packages/internal-orchestrator.md) and [internal-wavehealth.md](../architecture/packages/internal-wavehealth.md).
- **Ship-window plan:** `docs/plans/ship-window-verify-outside-2026-12.md` (slices W0 to W5) is on the branch `cl/10x-ship-window-design` at commit `6afcc63a9e`. It is not on local `main`, so this file cites it and does not link it. When that plan lands, replace this citation with a link.
- **Sources:** each code line is at the base `7642378b62`. The evidence is the console folder `console-queue/evidence-wave197-a5-brake/`, the monitor notes `readings/wave197-10x-notes.md` and the cycle streams `.evolve/runs/cycle-N/signals.ndjson`, read 2026-12-04. "Synthesis" marks our own inference.

**Terms used throughout.**

- **Ship window:** the serial lease of `go/internal/shipwindow`. One lane holds it at a time.
- **Holder:** the lane that holds the window. Its lease record is `.evolve/ship-window.lock`.
- **Holder heartbeat:** the field `heartbeat_at` of the lease record. A goroutine of the holder rewrites it each 5 minutes.
- **Live holder:** a lease record with a heartbeat younger than the TTL of 15 minutes and a live pid (`runlease.OwnerLive`). (proposed) One function of `shipwindow` owns this test, and W4 extends it.
- **Waiter:** a lane that asked for the window and has no grant yet. Its ticket is a file in `.evolve/ship-window.queue/`.
- **Head:** the first ticket of a live pid in the queue. Only the head can take the window.
- **Stall line:** one `LOOP_ORCH_LANE_STALLED` event of the loop.
- **Live evidence:** the times that the stall rule reads for a lane. They are the events of its cycle stream and the change times of three phase files.
- **Wait beat:** (proposed) the event `SHIP_WINDOW_WAITING`. A waiter emits it each 5 minutes while a live holder holds the window.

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
- [11. Review round 1: findings and changes](#11-review-round-1-findings-and-changes)

## 1. Request

The console filed the item at 2026-12-04T03:35:00Z, after the brake of wave 197. Its title: "LOOP_ORCH_LANE_STALLED fires on lanes that wait for the ship window, so wave checkin A5 brakes a healthy convoy."

The cause, in the words of the item: "A lane that polls the window lock emits no event while it waits, so the 30-minute stall rule reads a queued lane as a hung lane."

The fix that the item proposes: "A lane that waits for the ship window emits a periodic wait heartbeat (for example SHIP_WINDOW_WAITING with the holder and the queue position), and the stall rule counts a lane with a fresh wait heartbeat whose holder heartbeat is also fresh as waiting, not stalled; a stall is a lane with no event and no live wait."

The three acceptance lines:

1. "A test: a lane polling the window lock for 45 min while the holder heartbeats is not reported by LOOP_ORCH_LANE_STALLED (red before the fix)."
2. "A test: a lane with no event and no live wait for 30 min is still reported stalled."
3. "wave checkin A5 lists waiting lanes and gives BRAKE only for stalled ones."

The console added: "Wave 198 runs 10 lanes, so more lanes will queue."

## 2. Facts

### 2.1 The stall rule

| Id | Fact | Source |
|---|---|---|
| F1 | The lease of each lane publishes one stall line when the time since its last beat reaches the stall limit. The line is published once for each lane life. | `go/internal/orchestrator/lease.go:151-162`, `:179-187` |
| F2 | The stall limit is `fleet.orchestrator.stall_minutes`, default 30. | `go/internal/policy/fleet_orchestrator.go:66`; `go/cmd/evolve/cmd_loop_orchestrator.go:37-43` |
| F3 | The beat is the latest time in the cycle stream, or the latest change time of a file that ends in `-pane-watch.json`, `-events.ndjson` or `-stdout.log`. | `go/internal/orchestrator/runs.go:87-134` |
| F4 | The oversight adds beats from phase dispatch, outcome and abort events, and from observer events. | `go/internal/orchestrator/oversight.go:31-33`, `:129-130`, `:168-173` |
| F5 | The only other stall path is `LIVENESS_PHASE_STALLED`. Only the observer of an LLM seat emits it. | `oversight.go:113-114`, `:175-179`; `go/internal/bridge/signal.go:32`, `:53`; `go/internal/adapters/observer/stall_signal.go:41` |
| F29 | The default stall limit reaches the composition root through `policy.Policy.FleetConfig`. `newLaneLeases` reads it and prints the lease line. | `go/internal/policy/fleet.go:177-186`; `cmd_loop_orchestrator.go:24-44` |

*Implication of F3:* any event in the cycle stream is live evidence, whatever its code or its severity. The rule needs no change to see a new event.

*Implication of F5:* a window wait runs no LLM seat. So only the timer of F1 can report a lane that waits.

### 2.2 The ship window

| Id | Fact | Source |
|---|---|---|
| F6 | A waiter writes its ticket once and then tries the lock each 500 ms. It emits nothing until the wait ends. | `go/internal/shipwindow/shipwindow.go:27`, `:183-209` |
| F7 | The only callback of a wait is `OnAcquired`, after the wait ends. It carries the wait time. | `shipwindow.go:159-171` |
| F8 | Two sites wait: the recovery of a moved main, and the ship phase. | `go/internal/core/ship_recovery.go:45` → `go/internal/core/shipwindow_hold.go:31-56`; `go/internal/phases/ship/native.go:321` and `landing_intent.go:351` → `go/internal/phases/ship/shipwindow_lease.go:19-43` |
| F9 | The holder heartbeat runs in its own goroutine each TTL/3, 5 minutes. A hold that reaches 60 minutes loses the lease, and the lock file goes. | `go/internal/shipwindow/heartbeat.go:13`, `:50-54`, `:73-88`; `shipwindow.go:23` |
| F10 | The head breaks a lease whose owner is not live. Not live means a heartbeat older than the TTL or a dead pid. | `shipwindow.go:227-238`; `go/internal/runlease/runlease.go:104-112` |
| F27 | Only the head reads the lease record. A waiter that is not the head returns at `shipwindow.go:216-218`, before the read of the record at `:220`. | `shipwindow.go:211-230` |
| F11 | A ticket holds only a pid. The scan for the head removes the ticket of a dead pid as a side effect. A failed remove of the own ticket is ignored. | `shipwindow.go:188-191`, `:196`, `:204`, `:268-285` |
| F12 | The verify lock already reports a wait. It emits one long-wait event at 15 minutes with the position, the queue length and the holder. | `go/internal/verifylock/verifylock.go:26`, `:37-45`, `:104-116`; `go/internal/verifylock/observer.go:52-60` |
| F28 | The repository names a lock wait `wait_ms`. `signalcenter.LockQueue` holds the position and the queue length, and they go out as `position` and `queue_len`. | `shipwindow.go:71-73`; `go/internal/signalcenter/lockwait.go:23-26`, `:50-57` |
| F13 | `SHIP_WINDOW_ACQUIRED` and `SHIP_WINDOW_RELEASED` are INFO events of kind `ship.warning`. The cycle center writes them to the cycle stream. | `shipwindow_hold.go:65-82`; `go/cmd/evolve/cmd_cycle.go:469-473` |

*Implication of F9:* the holder heartbeat proves that a goroutine runs. It does not prove that the holder makes progress.

*Implication of F27:* in wave 197, most waiters were not the head. A beat that needs the state of the holder must read the lease record itself.

*Implication of F11:* a pid test alone cannot prove that a ticket has a live waiter. The earlier plan rejected the pid test for the verify lock for this reason (D12 of [wave-stall-detection-and-verification-capacity-2026-11.md](wave-stall-detection-and-verification-capacity-2026-11.md)): "a reused pid keeps a dead ticket alive."

### 2.3 The check-in step A5

| Id | Fact | Source |
|---|---|---|
| F14 | A5 counts the stall lines of the wave. A line is still silent when its lane has no event after the line. | `go/internal/wavehealth/step_stalls.go:12-32`, `:46-54`; `go/internal/wavehealth/types.go:65-71` |
| F15 | A5 gives BRAKE when 3 still-silent lines fall inside 60 minutes. | `step_stalls.go:27-30`, `:64-74` |
| F16 | The last event of a lane comes from its lifecycle events and from the live evidence of its cycles. | `go/internal/wave/lane_event.go:10-28`; `go/cmd/evolve/cmd_wave_checkin_stalls.go:11-26`; `go/cmd/evolve/cmd_wave_checkin.go:114` |
| F17 | A4 counts only WARN and ERROR events. | `go/internal/wavehealth/step_abnormal.go:81` |
| F18 | A5 gave a false BRAKE before: wave 186 had 3 lines while each live cycle had a signal in the last 10 minutes. | F2.17 of [wave-checkin-verb-2026-11.md](wave-checkin-verb-2026-11.md) |

*Implication of F16:* a wait beat in the cycle stream also marks the older stall lines of its lane as recovered. A5 then stops the count of a lane that waits.

*Implication of F17:* a wait beat at INFO adds no count to A4.

### 2.4 Wave 197: four waiters and one holder

At check-in, A5 read 5 stall lines, 2 of them recovered, and gave BRAKE (`checkin.json`, step A5). The table gives the role of each lane at the time of its line. The request time of each wait is the grant time minus `wait_ms` of its `SHIP_WINDOW_ACQUIRED` event.

| Lane | Cycle | Stall line | Last event | Role | Proof from the cycle stream |
|---|---|---|---|---|---|
| `claude-usage-probe-readings-disagree` | 2765 | 01:56:53Z | 01:26:53Z | holder (recovery) | Its own grant at 01:26:53.42Z. The release came at 02:14:04.86Z, after a hold of 2831.4 s. |
| `every-build-tag-in-the-tree-compiles-in-ci` | 2768 | 02:31:48Z | 02:01:48Z | waiter (recovery) | Grant at 02:58:31.69Z with `wait_ms=3402344`. The request was at 02:01:49.3Z. |
| `killed-pack-leaves-a-stale-index-lock-that-fails-ship` | 2766 | 02:38:05Z | 02:08:05Z | waiter (recovery) | Grant at 03:51:24.58Z with `wait_ms=6198807`. The request was at 02:08:05.8Z. |
| `local-boundary-stamp-commit-leaves-the-head-without-a-record` | 2769 | 02:52:28Z | 02:22:28Z | waiter (recovery) | Grant at 04:47:31.12Z with `wait_ms=8701581`. The request was at 02:22:29.5Z. |
| `marketplace-poll-claims-a-refresh-that-production-never-runs` | 2770 | 03:10:14Z | 02:40:14Z | waiter (ship) | Grant at 05:26:32.67Z with `wait_ms=9978416`. The request was at 02:40:14.2Z. |

- Cycle 2764 asked at 02:00:19.5Z and got the window at 02:14:05.14Z (`wait_ms=825613`). So at 02:08:05Z, 2766 was third in the queue, behind 2764 and 2768. It was not the head.
- The lease record at 03:23:31Z named pid 96739 with a fresh heartbeat (`ship-window.lock.json`). Pid 96739 is the pid of the events of cycle 2768, the holder at that time.
- The waits were 56.7, 103.3, 145.0 and 166.3 minutes. The holds of the wave reached 56.1 minutes (2766, `hold_ms=3366112`).
- Each line names a last event exactly 30 minutes before the line. So each line came from the timer of F1.

*Implication:* 4 of 5 lines were waiters behind a live holder. No stall limit near 30 minutes can tell them from a hung lane, because the waits pass 2 hours.

### 2.5 The holder line of cycle 2765

| Id | Fact | Source |
|---|---|---|
| F19 | The composed re-checks inside three recovery holds took 1646.9 s, 1906.9 s and 2080.1 s: 27.4, 31.8 and 34.7 minutes. 2765 took 31.8 minutes. | monitor notes, reading 04 (`ORCHESTRATOR_IDENTICAL_REBASE_SHADOW`) |
| F20 | The composed-gate logs of 2765 changed inside the hold: compile 01:26:56Z, test 01:44:57Z, acs 01:45:41Z, apicover 01:58:43Z. | change times of `.evolve/runs/cycle-2765/composed-gate-*.log`, read 2026-12-04 |
| F21 | The log writer sends each write of the gate to the file at once. | `go/cmd/evolve/cmd_composition_gatelog.go:22-33` |
| F22 | The live evidence of F3 does not read the composed-gate logs. | `go/internal/orchestrator/runs.go:107` |

*Implication:* the holder line is a false positive of a different class. A lane in a composed gate of more than 30 minutes has no live evidence, inside the window or outside it. This item does not fix that class (D13). Section 4.5 says why.

### 2.6 The protected surface and the scope

| Id | Fact | Source |
|---|---|---|
| F23 | Three wait sites are protected: `ship_recovery.go`, `native.go` and `landing_intent.go`. | `go/internal/guards/integrity_surface.go:144`, `:174`, `:179` |
| F24 | The process guard of the orchestrator package is protected. It bans `os.FindProcess`, `syscall.Kill`, `time.Sleep`, `time.Tick`, `time.NewTicker`, `time.After` and `time.NewTimer` in production files. | `integrity_surface.go:96`; `go/internal/orchestrator/guard_test.go:13-17`, `:43-45` |
| F25 | These files are not protected: `go/internal/shipwindow/*`, `core/shipwindow_hold.go`, `phases/ship/shipwindow_lease.go`, `orchestrator/lease.go`, `runs.go`, `oversight.go`, `go/internal/wavehealth/*`, `cmd_wave_checkin*.go`, `cmd_loop_orchestrator.go`, `wave/lane_event.go`, `go/internal/signalcenter/*`. | each path checked against the fragment rule of `integrity_surface.go:347-359` |
| F26 | The item names `go/internal/fleet/` as a scope. The stall code is in `go/internal/orchestrator/`. The lease imports only the launch types of `fleet`. | `lease.go:14`, `:83-95` |

*Implication of F23 and F25:* a design that sets a callback in the two option builders changes no protected file.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1. A lane that waits behind a live holder gets no stall line (acceptance 1). | the acceptance 1 test, which reads the real NDJSON sink of the cycle stream; then the stall lines of wave 198 | 0 lines on a lane whose last event is a wait beat |
| G2. A lane with no event and no live wait still gets a stall line at 30 minutes (acceptance 2). | red tests and pins | the line at 30 minutes, as today |
| G3. A5 lists the lanes that wait and gives BRAKE only for silent lanes (acceptance 3). | red tests, then the A5 reading of wave 198 | each lane that waits is in the reading; no BRAKE from a lane that waits |
| G4. A dead waiter and a blocked queue give stall lines at the stall limit. A hung holder gives a line on the holder lane only. | red tests and pins | the lines at 30 minutes; the queue behind a hung holder moves within 60 minutes of the grant |
| G5. No protected file changes. | the diff against F23 and F24 | 0 protected paths |
| G6. The wait is a record that the monitor can read. | events in the cycle stream | one event each 5 minutes of wait |
| G7. The stall limit stays at 2 beats or more. | a test and a check at the composition root | a red test for the default; a WARN line for a lower operator value |

Non-goals:

- Make the waits shorter. The ship-window plan (W0 to W5) owns the wait and the hold.
- Change `stall_minutes`, the A5 threshold or the lane deadline.
- Make the window queue robust against a reused pid. The design only keeps that failure visible.
- Give a composed gate of more than 30 minutes its own live evidence (D13).

## 4. Candidate designs

### 4.1 A: the waiter emits a wait beat

**The idea.** The acquire loop of the window emits `SHIP_WINDOW_WAITING` each 5 minutes while the lane waits. For each due beat, the waiter reads the lease record itself and emits only when a live holder holds the window. The stall rule sees a cycle event (F3), so it needs no change. A5 reads the last wait beat of each lane and lists the lanes that wait.

**The read of the holder.** The read for the head in `tryAcquire` cannot serve the beat, because a waiter that is not the head returns before it (F27). So the beat makes its own read:

- One in-package function, for example `liveHolder(evolveDir, o)`, reads the record with `readRecord` and tests it with `runlease.OwnerLive`.
- `tryAcquire` calls the same function in place of its own test at `shipwindow.go:227-228`, so one function owns the test of a live holder.
- The position and the queue length come from a read-only scan of the queue. The beat must not call `queueHead`, because that scan removes dead tickets (F11).

**The change surface.**

| File | Change | Protected |
|---|---|---|
| `go/internal/shipwindow/shipwindow.go`, a new `waitbeat.go` | `Options.OnWaiting`, `Options.WaitBeat`, the constant `DefaultWaitBeat`, the type `Waiting`, `liveHolder`, the read-only queue scan, the beat in the loop of `acquire` | no |
| `go/internal/signalcenter/event.go`, `registry.go` | the code `SHIP_WINDOW_WAITING` and its registry line | no |
| `go/internal/signalcenter/lockwait.go` | one projection of `LockQueue` to `position` and `queue_len`, used by `LockWait` and by the wait beat | no |
| `go/internal/core/shipwindow_hold.go` | `ShipWindowSignal.Waiting`; `OnWaiting` in `shipWindowOptions` (`:45-56`) | no |
| `go/internal/phases/ship/shipwindow_lease.go` | `OnWaiting` in `shipWindowOptions` (`:35-43`) | no |
| `go/internal/wavehealth/types.go`, `step_stalls.go` | the wait lines of the snapshot and the A5 reading | no |
| `go/cmd/evolve/cmd_wave_checkin.go`, `cmd_wave_checkin_stalls.go` | read the last wait beat and the last grant of each cycle of the wave | no |
| `go/cmd/evolve/cmd_loop_orchestrator.go` | a WARN line when the stall limit is under 2 × `DefaultWaitBeat` (`:37-42`) | no |
| `docs/architecture/packages/internal-shipwindow.md`, `internal-wavehealth.md`, `docs/architecture/signal-codes.md` | the notes, and the generated code list | no |

The protected wait sites (F23) keep their calls. The orchestrator package gets no production change.

**What a beat proves.** A beat proves two things only: the acquire loop of the waiter runs, and the lease record of the holder is live. It proves nothing about the progress of the holder.

**What can still go wrong.**

- *A waiter that died while its ticket is listed.* Its own loop emits the beat, so its beats stop. Its lane gets a stall line 30 minutes after its last beat. A later scan for the head removes its ticket (F11).
- *A dead head ticket with a reused pid, or an orphan ticket of a live process.* After the last release, no live holder exists. Each waiter stays silent, each lane gets a stall line, and A5 gives BRAKE. That BRAKE is true: the convoy cannot move.
- *A hung holder whose heartbeat goroutine still runs.* This is the blind spot of A. The record stays live, so each waiter keeps its beats, and A5 lists each one as a waiter:
  - The holder lane gets its own stall line 30 minutes after its last event, because the holder heartbeat is not live evidence (D8).
  - At 60 minutes after the grant, the holder loses the lease, and the head takes the window (F9). So the queue loses 60 minutes at most for each hung hold.
  - One line is under the A5 threshold of 3, so a hung holder alone gives no BRAKE. Before the fix, its waiters also gave lines, and A5 braked.
  - Who owns a faster detection: W5 of the ship-window plan lowers the hold cap. Under W4, the window holds only the land step, so a long hold is itself the signal.
- *A healthy holder in a long composed re-check.* The latch of F1 no longer spends the one line of a lane on its wait. So a holder with a re-check of more than 30 minutes gets its line. 2 of the 3 measured re-checks passed 30 minutes (F19). Each such line needs a silent hold of more than 30 minutes. In the measured pattern, these lines come at least 30 minutes apart, so they alone do not reach 3 lines in 60 minutes (synthesis).
- *A beat with a wrong clock.* The waiter stamps the event. The lease clamps a time in the future to the present (`lease.go:193-195`).

**The tests, mapped to the acceptance lines and the decisions.**

| Covers | Test | Red before the fix because |
|---|---|---|
| Acceptance 1 | `TestLease_ALaneThatWaits45MinutesBehindALiveHolderIsNotStalled`: a live lease record, a real `shipwindow.Acquire`, the real NDJSON sink of the cycle stream, `RunsHeartbeat` and one fake clock for all three | the waiter emits nothing, so the line comes at 30 minutes |
| Acceptance 1, D1 | `TestShipWindowLease_AWaiterBeatsEachFiveMinutesWhileALiveHolderHoldsTheWindow` | `Options` has no `OnWaiting` |
| Acceptance 1, D3 | `TestShipWindowLease_AWaiterBehindTheHeadBeatsWhileALiveHolderHoldsTheWindow`: the waiter is third, as 2766 was | a waiter that is not the head never reads the record (F27) |
| Acceptance 2, D3 | `TestShipWindowLease_AWaiterStaysSilentWhileNoLiveHolderHoldsTheWindow`: a head ticket of a live pid that never takes the lock, and no lease record | `Options` has no `OnWaiting` |
| Acceptance 2 | `TestLease_ALaneWithNoEventAndNoLiveWaitIsStalledAt30Minutes` | regression pin: it passes before and after |
| Acceptance 2, G4 | `TestLease_AWaiterThatStopsItsBeatsIsStalled30MinutesAfterTheLastBeat` | regression pin |
| G4, D8 | `TestLease_AHolderHeartbeatIsNotLiveEvidenceOfTheHolderLane`: a fresh lease record and a silent holder stream give the holder line at 30 minutes | regression pin |
| D4 | `TestShipWindowLease_ABeatDueDuringAHandOffIsEmittedAtTheFirstPollWithALiveHolder`: the beat falls due while no record exists, and the next holder writes its record 2 polls later | `Options` has no `OnWaiting`; the mutant that restarts the beat clock on a silent due beat also fails it |
| D3 | `TestShipWindowLease_ABeatReadsTheQueueAndRemovesNoTicket`: a dead ticket stays in the queue after a beat | `Options` has no `OnWaiting` |
| D6 | `TestShipWindowSignal_WaitingUsesWaitMsAndTheLockQueueFields` | `ShipWindowSignal` has no `Waiting` |
| D5 | `TestShipWindowSignal_WaitingIsAnInfoEventOfTheCycle` | `ShipWindowSignal` has no `Waiting` |
| Acceptance 3 | `TestEvaluate_A5ListsTheLanesThatWaitForTheShipWindow` and `TestEvaluate_A5GivesBrakeOnlyForSilentLanesWithNoLiveWait` | the snapshot has no wait lines |
| D9, condition 1 | `TestEvaluate_A5DoesNotListALaneGrantedAfterItsLastBeat` | the snapshot has no wait lines |
| D9, condition 2 | `TestEvaluate_A5DoesNotListALaneWhoseLastBeatIsOlderThanTwoBeats` | the snapshot has no wait lines |
| Acceptance 3 | `TestWaveCheckin_Wave197LanesThatWaitAreListedAndDoNotBrake`, with a fixture made from the wave 197 streams | A5 gives BRAKE on the fixture |
| D14 | `TestNewLaneLeases_TheDefaultStallLimitIsAtLeastTwoWaitBeats`: `policy.Policy{}.FleetConfig()` against `shipwindow.DefaultWaitBeat` | `DefaultWaitBeat` does not exist |
| D14 | `TestNewLaneLeases_AStallLimitUnderTwoWaitBeatsPrintsAWarning`: a stall of 9 minutes | `newLaneLeases` prints no such line |

**The fit with W0 to W5.**

- W0 records the hold split from `OnAcquired` and `OnReleased` (`shipwindow_hold.go:53-54`). A adds a third callback beside them, in the same pattern. Both change `shipWindowOptions`, so the second unit to land rebases one function.
- The beat gives the queue length each 5 minutes. W0 and W2 read the wait only at the grant. The W4 wave can read the queue depth from the beats.
- W4 adds a land reservation (D8 of that plan). It is a ticket at the head that a lane keeps while it runs a retry outside the window. Then no lease record exists, and the beat of D3 stays silent.
- So W4 extends the one function `liveHolder`: a live lease record or a live reservation at the head. The beat and `tryAcquire` then see the same rule (Q5).
- W5 lowers the cap of a hold. A shorter cap shortens the blind spot of a hung holder.

### 4.2 B: the stall rule reads the window lock and the queue

**The idea.** When a lane is silent, the heartbeat of the loop reads `.evolve/ship-window.lock` and the queue. The lane can have a ticket while a live holder holds the lock. Then the rule classes the lane as "waits" and moves its beat to now.

**The change surface.**

| File | Change | Protected |
|---|---|---|
| `go/internal/orchestrator/runs.go` | a heartbeat that also reads the window | no |
| `go/internal/orchestrator/guard_test.go` | none, but the pid test of a ticket owner needs `os.FindProcess` or a call that hides it | yes (F24) |
| `go/internal/shipwindow/shipwindow.go` | an exported read of the record and of the tickets | no |
| `go/cmd/evolve/cmd_loop_orchestrator.go` | pass the `.evolve` folder to the heartbeat (`:43`) | no |
| `go/internal/wavehealth/*`, `cmd_wave_checkin*.go` | the A5 list, from the same read | no |

**What can still go wrong.**

- *A hung holder.* The same blind spot as A.
- *A waiter that died while its ticket is listed.* If the pid is reused, B reads the ticket as a live wait. Then B hides a dead lane while any holder is live (F11).
- *The map from a lane to a ticket.* A ticket has only a pid. B takes the pid of the last event of the cycle stream. A cycle that resumed in a new process has the old pid until its first event.
- *The guard.* A pid test inside the orchestrator package goes against F24. A call through `shipwindow` passes the guard by its letter, not by its intent. The operator must rule on it.

**The tests.** Acceptance 1: `TestLease_ALaneWithATicketBehindALiveHolderIsNotStalled`, red before the fix. Acceptance 2: no ticket gives a stall; the ticket of a dead pid gives a stall. Acceptance 3: the A5 tests of A, from the window read at check-in.

**The fit with W0 to W5.** W4 changes what a ticket at the head means: it can be a reservation. B then needs a change in step with W4. The queue then has two readers that must agree. B adds no record for the monitor.

### 4.3 C: A5 separates the lanes that wait from the stalled lanes

**The idea.** The stall rule stays as it is. At check-in, A5 reads the lock and the queue. It moves each stall line whose lane now has a ticket to a "waits" list, and gives BRAKE only on the other lines.

**The change surface.** `go/internal/wavehealth/types.go` and `step_stalls.go`, `go/cmd/evolve/cmd_wave_checkin.go` and `cmd_wave_checkin_stalls.go`, and an exported read in `go/internal/shipwindow`. No file is protected.

**What can still go wrong.**

- The loop still publishes each false line, so acceptance 1 fails. `evolve wave status` and the monitor still show each line as a stall (`go/cmd/evolve/cmd_wave_status.go:481-493`).
- C judges an old line by the state at check-in. A lane that hung in Build and joined the queue later counts as "waits".
- A stuck holder and a dead waiter have the same limits as in B.

**The tests.** Acceptance 3 only. Acceptance 1 cannot pass.

**The fit with W0 to W5.** C reads the queue format, as B does, but only at check-in.

### 4.4 D: a higher stall limit

**The idea.** Set `fleet.orchestrator.stall_minutes` to 120 in `.evolve/policy.json`.

**Why it fails.** The waits of wave 197 were 56.7 to 166.3 minutes (section 2.4). At 10 lanes, a waiter at queue position k waits about k holds of 44 to 56 minutes (estimate, synthesis). Each true stall then waits 2 hours for its line. A change to a gate value needs the operator.

### 4.5 E: the gate logs of a holder as live evidence (not in this item)

E was slice S4 of round 1. Round 2 takes it out of this item, for three reasons:

- **It weakens D8.** A gate that keeps its writes and never ends keeps a stuck holder live until the hold cap of 60 minutes. That is a second "live" source on the holder lane, and D8 forbids the first.
- **The class is wider than the window.** A lane in any composed gate of more than 30 minutes has no live evidence. Under W4, the verify runs outside the window, and the same class stays.
- **It is not in the acceptance lines.** The item asks for the lanes that wait. The holder line of 2765 was recovered at 01:58:49Z and did not decide the BRAKE.

Recommended direction for the item of its own: count a finished test package as progress, not a write of the log. A hung package then gives its line 30 minutes after the last finished package, so the guarantee of D8 stays (synthesis). Q1 asks the operator to file that item.

### 4.6 The scored comparison

Each criterion has a score of 0 (fails), 1 (partial) or 2 (meets). The scores are the author's own judgment, from the facts of each section above.

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Acceptance 1: no line on a lane that waits | 2 | 2 | 0 | 1 |
| Acceptance 2 and G4: a silent lane, a dead waiter and a blocked queue still stall | 2 | 1 | 1 | 0 |
| Acceptance 3: A5 lists the lanes that wait | 2 | 2 | 2 | 0 |
| A hung holder stays visible on its own lane | 2 | 2 | 1 | 0 |
| No protected file and no guard question | 2 | 1 | 2 | 1 |
| Fit with W0 to W5 | 2 | 1 | 1 | 0 |
| Record for the monitor (G6) | 2 | 0 | 0 | 0 |
| Size of the change | 1 | 1 | 2 | 2 |
| **Total of 16** | **15** | **10** | **9** | **4** |

### 4.7 Why A wins

- The waiter is the only party that knows that it waits. A puts the proof of the wait in the one loop that waits.
- The beat comes from the acquire loop of the waiter. If the waiter dies or its loop stops, its beats stop. So a dead waiter or a reused pid cannot hide its own stall.
- A changes no protected file and asks no question about the orchestrator guard.
- A has a declared blind spot: a hung holder with a live heartbeat goroutine. The holder line names it, and the hold cap bounds it at 60 minutes.

Rejected options, one line each:

- **B:** a pid test of a ticket hides a dead lane behind a reused pid. It also needs that test inside the guarded orchestrator package.
- **C:** the loop still publishes each false stall line, so acceptance 1 fails.
- **D:** the waits of wave 197 passed 2 hours, and a higher limit delays each true stall.

What changes our mind:

- If W4 moves each wait out of `shipwindow.Acquire`, the beat must move with it. B then gets a second look.
- If wave 198 shows a stall line on a lane with a wait beat younger than 10 minutes, the beat does not reach the stream. We then read the sink of `cmd_cycle.go:469-473` before any other change.
- If a hung holder costs a wave more than one hold cap, the blind spot is too wide. W5 then moves before W4.

### 4.8 Worked example: wave 197 under A

- Cycle 2768 asks for the window at 02:01:49Z. Cycle 2765 holds it, and 2764 is the head. So 2768 is second, not the head.
- For each due beat, 2768 reads the lease record itself (D3). The record of 2765 is live, so the first beat comes at 02:06:49Z, then one each 5 minutes.
- At 02:14:04.86Z, 2765 releases, and 2764 takes the window at 02:14:05.14Z. The gap is 0.28 s, inside one poll, so no beat is lost (D4).
- At 02:31:48Z, the time of the old stall line, the last beat of 2768 is from 02:26:49Z. It is 5 minutes old, so the rule publishes no line.
- At 02:58:31.69Z, 2768 takes the window, 0.30 s after the release of 2764.
- Cycles 2766, 2769 and 2770 follow the same path. A5 at 03:2xZ reads 1 line, the line of 2765, recovered at 01:58:49Z. A5 lists 2766, 2769 and 2770 as waiters, and gives OK.

```mermaid
flowchart TD
  Q[write the ticket] --> T{own ticket is the head and the lock is free?}
  T -->|yes| G[take the lock, emit SHIP_WINDOW_ACQUIRED]
  T -->|no| D{beat due?}
  D -->|no| P[poll again after 500 ms]
  D -->|yes| R[read the lease record with liveHolder; scan the queue read-only]
  R --> H{live holder?}
  H -->|yes| B[emit SHIP_WINDOW_WAITING with wait_ms, position, queue_len and the owner]
  H -->|no| S[stay silent; the beat stays due]
  B --> P
  S --> P
  P --> T
```

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The acquire loop of `go/internal/shipwindow` emits the wait beat through `Options.OnWaiting`. | F6, F7, F12 | a beat from the loop process: it cannot see the waiter (B) |
| D2 | The beat interval is the constant `DefaultWaitBeat`, 5 minutes, the same as the holder beat. | F9, F2 | 1 minute: 60 events each hour of wait for no gain |
| D3 | For each due beat, the waiter reads the lease record itself and emits only with a live holder. | F10, F11, F27, G4 | the read of `tryAcquire`: a waiter that is not the head never reaches it |
| D3a | One function, `liveHolder(lockPath, o)`, owns the test of a live holder. It reads the record once and returns the record that it tested with its present and live flags. `tryAcquire` uses that same record for the stale break and for `reportStaleBreak`, and the beat calls the same function. | F10, F27, Q5 | two copies: W4 then extends one and not the other |
| D4 | A due beat with no live holder stays due and is tried at the next poll. | F6, F10 | a skip to the next interval: a normal hand-off then drops a beat |
| D5 | The event is `SHIP_WINDOW_WAITING`, module `ship`, kind `ship.warning`, severity INFO. | F13, F17 | WARN: A4 then counts each beat as a shared fault |
| D6 | The fields are `holder`, `wait_ms`, `position`, `queue_len`, `owner_pid`, `owner_heartbeat_at` and `beat_ms`. | F12, F13, F28 | `waited_ms`: a second name for the wait of a lock |
| D6a | The projection of `LockQueue` to `position` and `queue_len` has one home in `signalcenter`. | F28 | a map in `ShipWindowSignal.Waiting`: a second copy of the projection |
| D7 | The stall rule of the loop does not change. | F3, F26 | a wait class in `lease.go`: a second home for the wait state |
| D8 | The holder heartbeat never counts as live evidence of the holder lane. | F9 | count it: a hung holder then hides for 60 minutes |
| D9 | A5 lists a lane when its last beat follows its last grant and is younger than 2 × `beat_ms`. | F14, F16 | a copy of `stall_minutes` in A5: D7 of the check-in plan forbids it |
| D9a | The A5 list shows the lane, the position, the queue length, the wait and the owner pid. | F27, D6 | the lane of the holder: the lease record has no cycle |
| D10 | A5 keeps its BRAKE rule on the still-silent lines. | F14, F15, F16 | a new rule: a beat already recovers the lines of its lane |
| D11 | No protected file changes. The wait sites keep their calls. | F23, F25 | an edit of `ship_recovery.go`: it needs a protected approval for no gain |
| D12 | The change has no stage key. Its rollback is a revert. | F3, F17 | a shadow stage: the beat changes no gate, and a flag adds a branch |
| D13 | This item does not make the composed-gate logs live evidence. | F19 to F22, D8 | S4 of round 1: it weakens D8 and covers a wider class |
| D14 | A test pins the default stall limit at 2 beats or more. `newLaneLeases` warns on a lower operator value. | F2, F29, D2 | prose only: a change of the beat then brings false lines back with no red test |

The item asks that "the stall rule counts a lane with a fresh wait heartbeat whose holder heartbeat is also fresh as waiting". D3 and D7 meet this at the source. The waiter tests the holder before it beats, so the loop needs no read of the lock.

## 6. Components

| Id | Component | Files (protected) | Red test first | Owner |
|---|---|---|---|---|
| S0 | Copy the wave 197 evidence and the stream extracts of section 2.4. Add the research-index entry of this plan. | `docs/research/sources/2026-12-04-lane-stall-ship-window/`, `docs/research-index/` (no) | none: evidence | console |
| S1 | The wait beat in the window, `liveHolder` and the read-only queue scan | `go/internal/shipwindow/` (no) | the `TestShipWindowLease_` tests of section 4.1 (D1, D3, D4) | console |
| S2 | The signal, the `LockQueue` projection and the wiring at both wait sites | `go/internal/signalcenter/`, `core/shipwindow_hold.go`, `phases/ship/shipwindow_lease.go` (no) | the `TestShipWindowSignal_` tests, `TestHoldShipWindow_ARecoveryWaitEmitsTheWaitBeat`, `TestEnterShipWindow_AShipWaitEmitsTheWaitBeat`, and the acceptance 1 test | console |
| S3 | The A5 list of the lanes that wait | `go/internal/wavehealth/`, `cmd_wave_checkin.go`, `cmd_wave_checkin_stalls.go` (no) | the acceptance 3 tests and the two D9 tests of section 4.1 | console |
| S4 | The pin of the stall limit against the beat | `go/cmd/evolve/cmd_loop_orchestrator.go` (no) | the two `TestNewLaneLeases_` tests of section 4.1 | console |

Notes for the build:

- The acceptance 1 test lives in package `orchestrator` as an internal test. It imports `shipwindow` and `signalcenter`, and neither imports `orchestrator`. The guard of F24 reads only production files (`guard_test.go:43-45`).
- The acceptance 1 test sets `OnWaiting`, so it does not compile before S1. The behavioral red comes from the S1 tests.
- The beat uses `Options.Now` and the poll of the loop. It adds no ticker, so its tests run on a fake clock. `signalcenter.WithClock` lets the same fake clock stamp the stream.
- The acceptance 2 pins pass before the fix. They guard the change against a beat that hides a stall.

## 7. Order

1. S0 first, because each fact of section 2 must cite a file under `docs/`.
2. S1, because S2 sets its callback.
3. S2, with the acceptance 1 test.
4. S3, because it reads the event of S2.
5. S4, because it reads `DefaultWaitBeat` of S1.

The slices land as one console unit, one commit for each slice. The change adds no timed step, so it can run in wave 198 beside the timed change of that wave (synthesis).

## 8. Verification

| Measure | Before (wave 197) | Target (wave 198) | Source of the after value |
|---|---|---|---|
| Stall lines on a lane that waits behind a live holder | 4 of 5 lines | 0 | the loop stream and the cycle streams |
| Stall lines on a holder in a composed re-check of more than 30 minutes | 1 of 5 lines | no target: D13 leaves this class to its own item | the same |
| A5 BRAKE with a live holder and no silent lane | 1 (03:2xZ) | 0 | `evolve wave checkin` |
| Wait beats for each hour of wait | 0 | 12 | `evolve signals tail --code SHIP_WINDOW_WAITING` |
| A stall line on a lane with no event and no live wait | at 30 minutes | at 30 minutes | the acceptance 2 tests |
| A hung holder: its own line, and the time its queue stays blocked | not measured | the line at 30 minutes; the queue moves within 60 minutes of the grant | the G4 pins; the `SHIP_WINDOW_ACQUIRED` of the next lane against the grant of the hung holder. A hung holder can stay hung and never call `Release`, so its `SHIP_WINDOW_RELEASED` can be absent. |

How each acceptance line is checked:

- Acceptance 1: the red tests of S1 and S2, then the stall lines of wave 198 against the wait beats of each lane.
- Acceptance 2: the pins of section 4.1. A true stall of wave 198, if any, must still give its line.
- Acceptance 3: the tests of S3, then each A5 reading of wave 198.

While a hung holder holds the window, A5 lists its waiters as waiters, each with the same owner pid. The holder lane is in the stall lines of the same reading. The console reads the pair as a hung holder.

Limits:

- A beat proves that the waiter loop runs and that a live lease exists. It does not prove that the holder makes progress.
- A hung holder alone gives one stall line and no A5 BRAKE. The hold cap of 60 minutes bounds its cost.
- The design does not make a wait shorter. A wait of hours behind a long queue stays a wait.
- The lane deadline still counts the time of a wait.
- The acceptance 1 test runs on a fake clock. The stall lines of wave 198 are the real check.

## 9. Risks

| Risk | Control |
|---|---|
| A beat hides a true stall of a waiter. | The beat comes from the loop of the waiter, and only with a live holder (D3). A dead or blocked waiter goes silent. |
| A holder hangs with a live heartbeat goroutine, and its waiters stay live. | The holder lane gets its own line at 30 minutes (D8). The hold cap moves the queue within 60 minutes (F9). W5 lowers the cap. |
| A hung holder gives no A5 BRAKE. | One line is under the threshold. The holder line and the A5 list with one owner pid name it. Q8 asks the operator to accept the 60-minute bound. |
| A healthy holder in a long re-check gets a stall line. | The class stays as today for a holder. Its own item owns it (D13, Q1). These lines alone do not reach 3 in 60 minutes in the measured pattern. |
| A reused pid or an orphan ticket blocks the queue with no holder. | No live holder, so each waiter goes silent and A5 gives a true BRAKE. |
| W4 adds a reservation with no lease record, and the waiters go silent. | W4 extends `liveHolder` with the live reservation (D3a, Q5). |
| The beat scan removes a ticket that the head scan owns. | The beat scan is read-only (D3), and a test pins it. |
| The beats fill the console sink of each cycle. | 12 INFO lines each hour of wait (`cmd_cycle.go:482`). If they are noise, the sink filters the code. |
| A4 counts the beats. | The beat is INFO, and A4 reads only WARN and ERROR (F17). |
| The stall limit falls under 2 beats, and false lines come back. | A test pins the default, and `newLaneLeases` warns on a lower operator value (D14). |
| The A5 reading changes, and a test that pins the text fails. | The reading adds the list only when a lane waits. The fixtures of `cmd_wave_checkin_test.go:190` and `:230` have no wait. |
| W0 and this change both edit `shipWindowOptions`. | One function. The unit that lands second rebases it. |

## 10. Open questions

- **Q1. Do you file an item of its own for a lane in a composed gate of more than 30 minutes?**
  - *Facts:* 1 of 5 lines of wave 197 was a holder in a re-check of 31.8 minutes. 2 of 3 measured re-checks passed 30 minutes (F19).
  - *Recommendation:* yes. Its design counts a finished test package as progress, so a hung gate still gives its line (section 4.5).
- **Q2. Is the beat interval a constant in `shipwindow` or a policy key?** *Recommendation:* a constant of 5 minutes, beside `DefaultTTL` and `DefaultMaxHold` (`shipwindow.go:23`, `heartbeat.go:13`). D14 pins it against the stall limit.
- **Q3. Does the change need a shadow stage?** *Recommendation:* no (D12). It changes no gate, and a revert rolls it back.
- **Q4. Do you accept the scope correction?** The item names `go/internal/fleet/`. The real scope is `shipwindow`, `signalcenter`, `core/shipwindow_hold.go`, `phases/ship/shipwindow_lease.go`, `wavehealth`, the check-in files and `cmd_loop_orchestrator.go`.
- **Q5. Does the W4 design of the ship-window plan extend `liveHolder` with its live reservation?** *Recommendation:* yes, as a line in its W4 section. Else each lane behind a reservation goes silent and gets a stall line.
- **Q6. Does the lane deadline exclude the time of a wait?** *Recommendation:* no change now. File an item if a lane deadline fires on a waiter in wave 198.
- **Q7. Does a stall limit under 2 beats stop the loop, or print a WARN line?** *Recommendation:* a WARN line in `newLaneLeases` (D14). The stall line is a signal, not a gate, so a refusal to start costs more than it saves.
- **Q8. Do you accept that a hung holder alone gives no A5 BRAKE, with its cost bounded at 60 minutes?**
  - *Facts:* before the fix, the waiters of a hung holder also gave lines, and A5 braked. After the fix, only the holder lane gives a line (section 4.1).
  - *Recommendation:* yes, until W5 lowers the cap. If you want a BRAKE, A5 can brake on a stall line while 2 or more lanes wait behind one owner pid. That rule is a second change, with its own tests.

## 11. Review round 1: findings and changes

| Finding (seat, severity) | Change in round 2 | Where |
|---|---|---|
| D4 and both conditions of D9 have no red test (architecture, HIGH) | three named tests, each with its red reason | section 4.1 tests; S1, S3 |
| The holder test of the beat is not reachable for a waiter that is not the head (code review, MAJOR) | the beat reads the record itself; F27 cites `shipwindow.go:216-218` and `:220`; a test for a waiter behind the head | F27; section 4.1; D3; diagram |
| "A beat proves that the waiter process lives" is wrong; a hung holder keeps the queue live (code review, MAJOR) | the claim is now "the loop runs and the lease is live"; G4 reworded; the blind spot, its bound and its owner are stated | G4; section 4.1; 4.7; 8; 9; Q8 |
| S4 weakens D8 (code review, MAJOR) | S4 leaves this item; a separate item with a progress rule that keeps D8 | section 4.5; D13; Q1 |
| `waited_ms` drifts from `wait_ms` and `LockQueue` (architecture, MEDIUM) | `wait_ms`; one projection of `LockQueue` in `signalcenter` | F28; D6, D6a |
| The stall limit and the beat have no code link; W4 extends two predicates (architecture, MEDIUM) | a test and a WARN line (D14); one function `liveHolder` (D3a) | D3a, D14; S4; Q5, Q7 |
| F2 cites `:65` (architecture, LOW) | `:66` | F2 |
| The acceptance 1 test must read the real sink (code review, MINOR) | G1 names it | G1 |
| A5 cannot name the holder lane (code review, MINOR) | the A5 list shows the owner pid only | D9a |
| The scores favor A (code review, MINOR) | the table says that the scores are the author's own | section 4.6 |
| The ship-window plan is not linked (code review, MINOR) | a link when that plan lands | header |
