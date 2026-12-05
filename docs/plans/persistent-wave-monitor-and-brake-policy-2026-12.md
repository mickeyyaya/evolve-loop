# Plan: a persistent monitor finds wave issues by rule, keeps the live retrospective and brakes the wave by data

- **Status:** proposed, round 5, 2026-12-05. Rounds 4 and 5 are exceptions to ADR-0126. Wave 199 brought new facts, and the operator directed the build (2026-12-05 07:40Z). Step 1 of the SOP: this design, then the architecture review, then the build. No code exists for it.
- **Round 1 review:** architecture FAIL (3 CRITICAL, 5 HIGH, 2 MEDIUM), code review WARN (4 MAJOR), docs review PASS (6 MEDIUM). Section 13 maps each finding of rounds 1 and 2 to its fix.
- **Round 4 (2026-12-05):** section 14 adds the facts of wave 199, six gaps, the decisions D35 to D40 and the build units of the day. Row M10 in section 6.1 is new.
- **Round 4 review:** architecture FAIL (2 CRITICAL, 5 HIGH, 2 MEDIUM, 1 LOW). Code review WARN (5 MAJOR, 3 MINOR). Docs review FAIL (2 HIGH, 6 MEDIUM, 1 LOW). Section 16 maps each finding to its fix.
- **Decision ids:** the retrospective plan owns D26 to D31. This plan cites them as `retro D29` and so on. The round 4 decisions first used D29 to D34, which collided. They are now D35 to D40 in the same order. Old D29 is D35, and old D34 is D40. A bare id from D1 to D28 or from D35 to D40 is a decision of this plan.
- **Research:** [pipeline-monitor-agent-2026-12.md](../research/pipeline-monitor-agent-2026-12.md). This plan cites its refinements as R1 to R9.
- **Related plans:**
  - [wave-checkin-verb-2026-11.md](wave-checkin-verb-2026-11.md): steps A1 to A10;
  - [incident-retrospective-2026-11.md](incident-retrospective-2026-11.md): the wave retrospective, `retro D26` to `retro D31`, I17, I21 and I24;
  - [ship-window-verify-outside-2026-12.md](ship-window-verify-outside-2026-12.md): W1, the T2a retry rule;
  - [shadow-stage-evidence-2026-11.md](shadow-stage-evidence-2026-11.md): the stage flip;
  - [layered-latency-2026-12.md](layered-latency-2026-12.md): `wave change`.
- **Decision record:** to write after the architecture review. **Index:** the entry under `docs/research-index/` lands with the commit of this plan.
- **Evidence outside the repository:** the console prototype of 2026-12-04. This plan writes `proto:` for the folder `/private/tmp/claude-501/-Users-danleemh-ai-claude-evolve-loop/f0748469-0221-4c12-b329-91782f1f5e57/scratchpad/console-queue/`.
- **Base:** local `main` at `312d63550c`. Each `path:line` is at that base, except where a branch is named.
- **ADR ids:** this plan cites [ADR-0154](../architecture/adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md) and [ADR-0175](../architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md) by decision number only.

## Terms used throughout

- **Rule:** one check of the wave, with an id, a level and an action. Code computes it. Rows A1 to A11 are checkin steps. Rows M1 to M10 are monitor rules over typed facts.
- **Level:** INFO, DEGRADED or BRAKE. INFO records an event. DEGRADED means that the wave loses throughput or evidence. BRAKE means that more launches make wrong results or damage the host or `main`.
- **Alert:** the open state of one rule in one wave. It opens and clears on state changes.
- **Engine:** the deterministic part of the monitor. It runs as one tick in the loop process.
- **Seat:** the LLM part of the monitor, the profile `wave-monitor`. It explains and drafts. It does not detect and does not act.
- **Reading:** one seat run over one evidence pack.
- **Action:** `alert` or `brake`. Only a BRAKE rule with the action `brake`, at stage `enforce`, stops launches.
- **Live retrospective:** the proposal block of the last reading. Each reading continues it. At the boundary, on a trigger, it enters the wave retrospective of [issue-retro](../../skills/issue-retro/SKILL.md).
- **Waiter:** a lane that waits for the ship window behind a live holder.
- **Queue depth:** the count of live tickets in the host-lock queue folder, the holder included (D35).
- **Ticket:** one file of a claim in the queue folder. Its owner holds a flock on it while the claim lives.

## 1. Request

The operator said on 2026-12-04: "The monitor agent needs to detect those issues without me asking, design a persistent monitor agent for each wave and continue writing the retrospective report and define the brake of wave to fix the urgent issues."

The rule of 2026-12-03 was: "for every wave, there must be a monitor agent to observe the behavior and the goal is to improve 10x latency and performance and stability and robustness and efficiency" (research, line 4).

"Those issues" are the issues of waves 197 and 198 that a person found or asked for (section 2.1). Today a console session runs the monitor. This plan moves the detection, the persistence and the brake into the repository. Each rule, threshold and writer calls the home that exists. It does not restate it.

## 2. Facts

### 2.1 What a person had to find or ask for

| Id | Issue | First evidence | Found by, and when | Source |
|---|---|---|---|---|
| F2.1 | Wave 197: 5 `LOOP_ORCH_LANE_STALLED` lines gave checkin A5 BRAKE. 4 of 5 lanes waited for the ship window. | reading 03 at 03:23Z | the console, after the operator chose the brake at 04:00:09Z | `proto:readings/wave197-10x-notes.md:56`, `:115` |
| F2.2 | That false brake left 6.21 of 14.57 slot-hours idle (43%). The monitor gives the cost in ships as near 0 (hypothesis). | 04:00:09Z to 06:55Z | the monitor, final reading | `proto:readings/wave197-10x-notes.md:115` |
| F2.3 | Wave 198: the host verification lock is the serial resource. Its wait share went 18.9%, 36.9%, 43.2%. | 3 long waits by 11:10:24Z | reading 02 at 11:08Z (hypothesis); reading 03 at 11:53Z (measured) | `proto:readings/wave198/r04/signals.ndjson`, `proto:readings/wave198-10x-notes.md:39`, `:52` |
| F2.4 | Wave 198: cycle 2776 had a T2a shadow red. Reading 03 called it an escape. It was a package timeout (`panic: test timed out after 20m0s`). | 11:42:26Z | the console trace at 11:55:12Z | `proto:readings/wave198-10x-notes.md:59`, `proto:decisions.tsv:238` |
| F2.5 | Wave 198: cycle 2784 had a textual rebase conflict. | 11:07:40Z | the console asked reading 02 at 11:08:17Z | `proto:decisions.tsv:229` |
| F2.6 | Wave 198: free disk fell at 22.7 GiB/h. At 11:08Z the line of 40 GiB was 54 minutes away. | reading 02 at 11:08Z | the operator rule, then a console watcher at 11:27:56Z | `proto:readings/wave198-10x-notes.md:35`, `proto:decisions.tsv:232` |
| F2.7 | Wave 198: checkin A6 read FIX-LOCAL "no record" for the whole wave. Each lane ship moved local `main` past the boundary record. | 4 ships, `312d63550c` to `1fed683920` | the console at 12:23Z | `proto:bootstrap/wave-monitor-design-r2-notes.md:1` |

*Implication:* each issue had a signal or a file before a person saw it. A rule over those records finds each one with no request. The lag was 10 to 47 minutes (section 9).

### 2.2 The prototype and its limits

**F2.8** The watcher has seven checks (`proto:bin/wave-health-watch.zsh:19-48`):

- a checkin BRAKE, and the loop not live;
- the FAIL count, and package timeouts in cycle logs;
- T2a shadow reds by class;
- 3 or more `HOST_VERIFY_LOCK_LONG_WAIT` in 30 minutes;
- free disk.

*Implication:* the rule set is known. The repository needs a home for it, not a new idea.

**F2.9** The watcher exits after the first new alert (`proto:bin/wave-health-watch.zsh:58`). The console starts it again: three starts in 52 seconds (`proto:readings/wave-health-alerts.log:1,6,8`). One restart killed the harness wrapper and left the script process orphaned (`proto:bootstrap/wave-monitor-design-r2-notes.md:2`).
*Implication:* a second process brings a start, a stop and a kill path. A tick inside the loop has none of them.

**F2.10** The first runs keyed the lock-wait alert with a number that changed. So one condition gave two DEGRADED lines, at 11:59:42Z and 12:00:06Z (`proto:readings/wave-health-alerts.log:5,7`).
*Implication:* the alert key must be the wave and the rule id.

**F2.11** The watcher matches the checkin result STALL or SHARED FAULT (`proto:bin/wave-health-watch.zsh:25`). A step result is only OK, BRAKE, FIX-LOCAL, HELD, GAP or SKIP (`go/internal/wavehealth/types.go:21-28`). STALL, SLOW and SHARED FAULT are words in the reading text (`step_wave.go:30-32`, `step_stalls.go:28`, `step_abnormal.go:30`).
*Implication:* a match on text breaks without a sound. The step needs a typed reason.

**F2.12** The T2a shadow record keeps `red_keys` and `red_package`, but no class (`go/internal/core/identical_rebase_decision.go:64-65`). A classifier for the timeout panic exists in `go/internal/ciwatch/classify_source.go:349`.
*Implication:* the class belongs at the source, with the one classifier.

### 2.3 The homes that exist

| Belief or mechanism | Home | Note |
|---|---|---|
| The checkin steps | `go/internal/wavehealth/evaluate.go:3-15`; `go/cmd/evolve/cmd_wave_checkin.go:35-54`, `:108-120` | `Evaluate` runs A1 to A10 over one `Snapshot` (`types.go:90-101`). |
| The ship rate and the no-ship stall | step A2, `step_wave.go:10-37`; `wave.checkin.min_ships_per_hour` 0.25, `stall_min_age_minutes` 120, `stall_min_live_lanes` 4 (`policy_wave_checkin.go:3-13`) | A2 gives BRAKE for STALL and for SLOW. |
| The failure breaker | step A3, `step_failures.go:12`; `failure_policy.thresholds` ceilings | |
| A shared fault by volume | step A4, `step_abnormal.go:17-35`; `abnormal_min_events` 15, `abnormal_min_cycles` 3 | |
| A lane stall | step A5, `step_stalls.go:12-32`; `stall_lines` 3, `stall_window_minutes` 60 | |
| The record of `main` | step A6, `step_ci.go:41-58` | A local "no record" is FIX-LOCAL, with the action `evolve integration verify` (`:9`, `:46-47`). |
| One rule for A6 and the launch gate | `CIState.GreenLocalRecord`, `types.go:81-83`; `go/cmd/evolve/cmd_wave_next.go:253-259`; the pin `TestGreenLocalRecordIsOneRuleForTheLaunchGateAndTheA6Step` (`ci_green_test.go:5`) | `wave next` launches only on this rule. A6 must keep it. |
| A gated ship | `go/internal/wave/ships.go:64-75` | A ship journal entry with a complete landing intent of the same commit |
| A green record across stamps | `carryLocalBoundaryRecord`, `go/cmd/evolve/cmd_syncmain.go:298-330`; `LocalCI.CarryBoundary`, `go/internal/integration/localci.go:215` | The stamp predicate `onlyInboxPaths` is unexported in package `main` (`cmd_syncmain.go:335-347`). |
| The flip check | `stageevidence.Check`, `go/internal/stageevidence/flip.go:116-160`; its input `Policy.EffectiveStages`, `go/internal/policy/stage_keys.go:79`; its callers `cmd_stage_preflight.go:21-29`, `cmd_loop_preflight.go:49` | `Check` reports each key with the value `enforce` and no accepted flip record. Loop preflight gives a WARN for it (`go/internal/looppreflight/stage_contract.go:21-27`). |
| Host load | step A8-load, `step_host.go:25-50` | It reads the host samples file (`cmd_wave_checkin.go:75`, `:168`). |
| The disk floor and warn line | `gc.disk_floor_gb` 25, `gc.disk_warn_gb` 40 in `.evolve/policy.json`; the host sentinel (`go/internal/hostsentinel/decide.go:124`, `:130`) | The sentinel emits `HOST_SENTINEL_DISK_FLOOR` and `HOST_SENTINEL_DISK_WARN`. The pool holds launches at the floor (`cmd_loop_orchestrator.go:100`). |
| The cache trim line | `gc.cache_trim_free_gb`, `go/internal/gcpolicy/gcpolicy.go:23`, `:98` | `evolve gc --only cache` reads it (`go/internal/cli/gccmd/cmd_gc_scope.go:70-80`). It is unset in `.evolve/policy.json`, so the verb trims at any free level. |
| The long lock wait | `verifylock.DefaultLongWaitAfter` 15 min (`go/internal/verifylock/verifylock.go:26`) | It emits `HOST_VERIFY_LOCK_LONG_WAIT` (`observer.go:53`). |
| A tick in the loop | `go/cmd/evolve/cmd_loop_hostpressure.go:144-200` | The orchestrator package must not hold a ticker (`go/internal/guards/integrity_surface.go:96`). |
| The signal stream | `go/internal/signalcenter/center.go:107-124`; `event.go:110-112`, `:256-272` | Module `wave.health` gives the code prefix `WAVE_HEALTH_`. |
| A lost signal write | `go/internal/signalcenter/sinks.go:60-111` | A failed write drops the event. The next good write emits `SIGNALCENTER_SINK_DROPPED` with the count. |
| `evolve wave watch` | `go/cmd/evolve/cmd_wave_status.go:300-393` | It runs `Evaluate` on each poll and ends when the loop stops (`:353`). |
| The brake | `go/cmd/evolve/cmd_loop_stop.go:162-185`; `go/internal/loopchain/inbox.go:55-58`; `cmd_loop_orchestrator.go:71-73` | The pool stops launches while the file `loop-stop` exists. |
| A brake from code | `go/cmd/evolve/cmd_selfheal_live.go:85-102` (protected) | It records `would_brake` at stage `shadow`. |
| The wave record and notes | `go/internal/wave/record.go:24-48`; `notes.go:28-41` | `.evolve/waves/wave-<N>.json` |
| `evolve agent run` | `go/internal/cli/agentcmd/run.go:138-225`; `go/cmd/evolve/request_channel.go:32-46` | It refuses inside a phase (`run.go:169-170`). Code hires a seat with `runAgentSeat`. |
| The cell write grant | `go/internal/bridge/sandbox_paths.go:140`, `:182-184`, `:197-210`, `:225-237` | The sandbox grants the ancestor of a glob. `.evolve/runs/cycle-*` maps to the own run folder only. |
| The retrospective | the incident plan: I17 collects WARN and INCIDENT signals (retro D27), I24 checks a proposal block (`issue retro ingest`), I21 is the restart check (retro D31) | Planned. `evolve issue evidence add`, `check`, `render` and `list` exist (`go/cmd/evolve/cmd_issue.go:34-46`). |
| `wave next` | `go/cmd/evolve/cmd_wave_compose.go:120-135`; `cmd_boundary.go:231-272` | 19 steps with one health driver. Step 19 is `evolve loop --detach --relaunch`. |
| Protected files | `go/internal/guards/integrity_surface.go:55`, `:96`, `:276`, `:279`, `:289`, `:305-306`, `:322` | `.evolve/policy.json`, the orchestrator guard, `stageevidence`, `stage_keys`, `baseattr`, the policy parser and the self-heal brake. `wavehealth` and `cmd_loop_*` are not protected today. |

### 2.4 Work in flight

**F2.13** Branch `cl/in-wave-brake` (commit `63e42988c`) is built and in shadow. The operator approved it on 2026-12-04 (`proto:decisions.tsv:222`).

The branch adds a tick of 120 s in the loop (`go/cmd/evolve/cmd_loop_inwavebrake.go:66-114` on the branch). At `enforce` it engages `loop-stop`, files a P0 item and routes it to the console (`:145-197`). Its stage key is `failure_policy.in_wave_brake.stage`, default `shadow`.
*Implication:* the tick and the brake path exist. The engine extends them.

**F2.13a** The replay of the branch pins the approved rule over trimmed fixtures of waves 173 to 194. Wave 185 trips at 09:31:37Z, before the 10:00Z limit. Wave 182 is the recorded trip in shadow, and it recovered. No other wave trips (`go/internal/wavehealth/inwave_replay_test.go:129-160` on the branch; commit message of `63e42988c`).
*Implication:* a change to the brake rule must keep these three pins, or the operator must accept the change.

**F2.14** The latch of the branch is a map in memory (`cmd_loop_inwavebrake.go:35`, `:128-143` on the branch). It trips once for each wave and rule, and it never clears.
*Implication:* after a loop restart the map is empty, so the brake can trip and file its item a second time.

**F2.15** The branch restates four beliefs that `wave.checkin` owns (`go/internal/policy/policy_failure.go:53-58` on the branch):

- `in_wave_shared_fault_lanes` is the cycle count of A4, `abnormal_min_cycles`;
- `in_wave_stall_lines` and `in_wave_window_minutes` are the stall count and window of A5;
- `in_wave_no_ship_minutes` and `in_wave_min_live_lanes` are the no-ship age and live lanes of A2.

Its default for live lanes is the checkin constant `defaultCheckinStallMinLiveLanes` (`policy_failure.go:115` on the branch).
*Implication:* the brake rules can read the checkin steps. Only the tick interval and the stage key stay with the branch.

**F2.16** The stall fix on branch `cl/console-lane-stall-detector-flags-a-lane-waiting-for-the-ship-window` converged in round 2 (`proto:decisions.tsv:225`). The operator chose `enforce` at once (`proto:decisions.tsv:194`). It carries a wave 197 fixture under `go/cmd/evolve/testdata/wavecheckin/wave197/`.
*Implication:* the A5 waiter false positive ends when it lands.

**F2.17** The retrospective plan puts the record at `docs/incidents/<date>-wave-<N>-retrospective.md`, schema `incident-retro/1` (retro D26). A record is due only on a trigger: brake, repeat, share or operator (retro D29). Retro D29 rejects "a retrospective for each wave".
*Implication:* the monitor keeps its evidence for each wave, but it writes a record only on a trigger.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1. Each issue of section 2.1 raises an alert with no request. | recall on the replays of waves 197 and 198 | 7 of 7 |
| G2. Detection is fast. | time from the first evidence line to the alert | one tick after the rule window |
| G3. Few false alerts. | false BRAKE on replays of waves 184, 197 and 198; false DEGRADED share in live waves | 0; 20% or less |
| G4. The monitor lives as long as the wave, and a loop restart repeats no alert and no brake. | repeated or lost alerts and brakes after a restart | 0 |
| G5. Each threshold and each writer has one home. | restated thresholds; second writers | 0; 0 |
| G6. The brake policy is data, and code checks each flip. | flips that need a code change; flips with no record | 0; 0 |

Non-goals:

- The monitor does not fix a bottleneck. It finds one, ranks it and drafts a decision.
- No LLM brakes, routes, files or kills. The seat writes only its report in its own run folder.
- The engine does not trim the disk, stop a lane or write a stage record.
- This plan does not build `evolve issue retro` (I17), the ingest check (I24) or `evolve issue restart-check` (I21). It uses them.

## 4. Candidate designs

Scores are 1 (bad) to 5 (good). Each table names the winner and gives one line for each rejected option.

### 4.1 Detection

| Criterion | A. Rules in `wavehealth` over the checkin steps | B. The seat detects | C. Shell watcher on the console | D. Each emitter raises its own alert |
|---|---|---|---|---|
| Works with no person | 5 | 3 | 1 | 5 |
| A replay test can prove it | 5 | 2 | 1 | 3 |
| One home for each threshold | 5 | 1 | 1 | 2 |
| False alert control | 4 | 2 | 2 | 3 |
| Cost of one check | 5 | 1 | 4 | 5 |
| **Total** | **24** | 9 | 9 | 18 |

A wins: the rule table maps the checkin steps and adds only rules with no home (R1).

- B rejected: reading 03 called a timeout an escape (F2.4), and free agents misread real data in 71.2% of runs (research P5.1).
- C rejected: it exits on the first alert, orphans a process on restart, and matches text (F2.9 to F2.11).
- D rejected: the levels, the dedupe and the brake need one decider.

### 4.2 Persistence

| Criterion | A. A tick in the loop process | B. A detached `evolve wave monitor` after step 19 | C. A console-side watcher | D. Extend `evolve wave watch` |
|---|---|---|---|---|
| Lives as long as the wave | 5 | 3 | 2 | 3 |
| Survives a loop restart | 4 | 5 | 3 | 3 |
| Sees a dead loop | 2 | 5 | 4 | 5 |
| No new long-lived process | 5 | 2 | 3 | 4 |
| One brake path | 5 | 3 | 2 | 3 |
| Fits the guards | 5 | 4 | 1 | 4 |
| **Total** | **26** | 22 | 15 | 22 |

A wins. It extends the in-wave tick (F2.13) in `cmd/evolve`, as the host sampler does. `wave watch` and checkin A1 and A11 cover a dead loop and a dead engine.

- B rejected: a second process needs a pid lease, an end rule, a supervisor and a kill path (F2.9).
- C rejected: it ends with the console session, and the scratch-script rule forbids it.
- D rejected: the watch ends at the loop exit (`cmd_wave_status.go:353`), and the console must start it again.

### 4.3 The state of the alerts and the brake

| Criterion | A. The signal stream is the state | B. A health log file (round 1) | C. A map in memory (the branch) |
|---|---|---|---|
| One home | 5 | 2 | 4 |
| A restart repeats no brake | 5 | 5 | 1 |
| I17 reads it with no new source | 4 | 1 | 1 |
| **Total** | **14** | 8 | 6 |

A wins. The engine emits each change as a signal and rebuilds its state from the signals of the open wave at start.

- B rejected: a second store beside the stream, which I17 must also read.
- C rejected: a restart trips the brake again (F2.14).

### 4.4 The seat: who hires it, and how its output lands

| Criterion | A. The engine hires it; its block enters through I24 | B. The console hires it (today) | C. One long seat session |
|---|---|---|---|
| Works with no person | 5 | 1 | 4 |
| Fresh context for each reading | 5 | 5 | 1 |
| One checker of LLM output | 5 | 2 | 2 |
| **Total** | **15** | 8 | 7 |

A wins (R3, R5).

- B rejected: the operator asked for detection with no request.
- C rejected: one session drifts over turns (research F1.1, section 5).

### 4.5 The home of the live retrospective

| Criterion | A. Signals, then I17 and I24 on a trigger | B. Own rows and a render (round 1) | C. A tracked file, written live | D. The console notes file |
|---|---|---|---|---|
| One timeline writer and one checker | 5 | 1 | 2 | 1 |
| No write to the tracked tree during a wave | 5 | 5 | 1 | 5 |
| Follows retro D29 | 5 | 2 | 1 | 3 |
| **Total** | **15** | 8 | 4 | 9 |

A wins.

- B rejected: a second timeline writer beside I17 and a second checker beside I24.
- C rejected: a mid-wave write to the main tree, and retro D26 rejected `docs/retrospectives/`.
- D rejected: a scratch file that the next session loses.

The `incident-record/2` record of a brake (D36) is not option C. The verb opens it in the ignored brake folder, and the boundary commit moves it to `docs/incidents/` (D36). The retrospective of the wave stays an `incident-retro/1` record, due on a trigger (D24).

### 4.6 The brake policy as data

| Criterion | A. A rule action, one stage key, a flip check in code | B. One stage key for each rule | C. Actions in Go code |
|---|---|---|---|
| The operator flips one rule as data | 5 | 5 | 1 |
| Protected edits for each new rule | 5 | 1 | 4 |
| Code checks each flip | 4 | 5 | 2 |
| **Total** | **14** | 11 | 7 |

A wins. The stage key is the in-wave key, so no new key enters `stage_keys.go`.

- B rejected: many new keys in the protected registry (`integrity_surface.go:279`).
- C rejected: each flip is a code change, a review and a ship.

## 5. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D1 | Code detects, brakes and keeps the state. The seat explains and drafts. | F2.4, R1 | A seat that detects: 4.1 B |
| D2 | `wavehealth` owns every rule function, the in-wave rules too. `cmd/evolve` owns the one ticker and the brake actuator. | F2.13, 4.2 A | Rules in `cmd/evolve` |
| D3 | A checkin step is a rule row as it is. Its threshold stays in `wave.checkin` or `failure_policy`. No row restates it. | F2.15, G5 | A copy of a threshold in a second block |
| D4 | Each step result gains a typed `reason` (STALL, SLOW, SHARED FAULT, NO RECORD). A row keys on the step and the reason. The results stay the same. | F2.11 | A match on the reading text |
| D5 | A BRAKE result maps to BRAKE, FIX-LOCAL to DEGRADED, OK or GAP to INFO. A row never raises its step. A row can lower it only through a typed fact that it names. | `types.go:21-28` | A row level above its step |
| D6 | A6 and `GreenLocalRecord` stay unchanged. The snapshot gains a typed descent fact: the commits since the last green record, each marked gated, stamp or ungated. | F2.7, `cmd_wave_next.go:253-259`, `ci_green_test.go:5` | A change to A6: it splits the rule of A6 and the launch gate |
| D7 | The fact calls the homes. A gated ship is a commit that `wave.landedAt` accepts, through one exported wrapper of `ships.go:64-75`. A stamp passes `onlyInboxPaths`, which moves into `inboxstamps` beside `Pathspec` (`inboxstamps.go:24`) as `inboxstamps.OnlyStampPaths`. `sync-main` and the fact call that one predicate. | arch round 2 HIGH-3; arch round 3 CRITICAL-1 | A third ancestry walk; a copy of the stamp predicate; a home in `integration`, an import cycle because `inboxstamps` reaches `integration` through `core` (`inboxstamps.go:18`, `core/lost_landing_floor.go:13`) |
| D8 | The in-wave rules become two rows over the steps. M1 is A4 SHARED FAULT, A5 STALL and 0 ships. A2 STALL replaces `no-ship-age`. RP9 to RP11 pin the change (section 9.1). The two rows land with S3, after S0, so that RP9 to RP11 can run first (section 14.4). | F2.15, F2.13a | Five restated keys |
| D9 | New rules read the home of each input. M2 reads `gc.cache_trim_free_gb`. M4 counts `HOST_VERIFY_LOCK_LONG_WAIT`, whose mark lives in `verifylock`. | G5 | `wave.health.disk_trim_gib`; a second ship-rate bound |
| D10 | Only values with no home enter the block `wave.health` (section 6.1). The 10x baseline and the window ceiling are pack readings, not thresholds. | arch finding 2 | A second ship-rate threshold |
| D11 | The signal stream is the state. Codes: `WAVE_HEALTH_ALERT`, `WAVE_HEALTH_CLEAR`, `WAVE_HEALTH_TICK`, `WAVE_HEALTH_FAULT` and `WAVE_HEALTH_READING`. | 4.3 A | A health log file: 4.3 B |
| D12 | At start, the engine reads the `WAVE_HEALTH_*` and `LOOP_INWAVE_BRAKE_TRIP` signals of the open wave and rebuilds its state. | G4, F2.14 | A map in memory |
| D13 | A brake or a `would_brake` record happens once for each wave and rule. A reopen after a clear is an alert only. | F2.14 | Two state machines |
| D14 | When `loop-stop` exists, a later brake action records `held`, as `wave checkin` does. | `evaluate.go:30-41` | A second brake file |
| D15 | Each tick runs under a recover. A panic or an error emits `WAVE_HEALTH_FAULT`, and the next tick runs. | code review MAJOR 3 | A silent stop |
| D16 | The tick signal is the heartbeat. `wave watch` and step A11 report an engine with no tick for `wave.health.missed_ticks` ticks. | code review MAJOR 3 | A heartbeat file |
| D17 | The default action is `alert`. Only M1 and A2 STALL default to `brake`, the two rules that the in-wave brake has today. M10 is a new rule, so it defaults to `alert` and brakes only on its own flip record (D40). The list of default-brake rules stays at two. | arch finding 5 | Five rules armed by one flip |
| D18 | A rule is armed when its action is `brake` and the in-wave stage is `enforce`. Before it brakes, the actuator calls the one record lookup of `stageevidence` for `wave.health.rules.<id>.action`. That lookup is `recorded` (`flip.go:150-160`), exported as `Recorded`. With no accepted record, the actuator records `would_brake` and does not brake. M1 and A2 STALL use the flip record of the in-wave stage key. `EffectiveStages` lists armed rules too, so loop preflight reports a gap as a WARN (`stage_contract.go:21-27`). | G6, R7, arch round 3 HIGH-1 | A refusal in `stageevidence.Check`, which only warns while `genesis_required` is false (`flip.go:128-140`); a check only in the verb |
| D19 | One false brake of a flipped rule returns it to `alert`. The console runs the revert through the same verb. | section 10 | A wave with a known false brake |
| D20 | The engine brakes and files the item. It never writes a stage record. A rollback of a stage runs through `evolve stage` by the console. | arch finding 8 | A stage write from an unprotected file |
| D21 | The seat profile grants the sandbox write `.evolve/runs/cycle-*`, which the bridge maps to the own run folder. The tool entry names the report file. | `sandbox_paths.go:182-184`, `:225-237` | The glob `agent-runs/*`, which grants every run |
| D22 | Each reading returns one proposal block of the I24 schema and a verdict part. One matcher checks the numbers of both against the pack. | arch finding 3, R4 | `evolve wave monitor record` with its own checker |
| D23 | I17 collects the `wave.health` module at every severity, so the clears and the readings enter the timeline. This is one added source rule of retro D27. | arch finding 3 | A second timeline writer |
| D24 | The `incident-retro/1` retrospective record in `docs/incidents/` is written only when `evolve issue retro --due` reports a retro D29 trigger. A brake is that trigger. The `incident-record/2` record of the one fault is a separate record (D36). It opens in the ignored brake folder at the brake, and the retrospective cites its id. Amended in round 5. | F2.17, F14.6 | A retrospective for each wave |
| D25 | The rule files, the engine, the profile and the persona join the protected manifest before S1. | research section 7.6 | A judge that a lane can edit |
| D26 | A1 stays unchanged. Row M9 reads two typed facts: the wave record is open, and no loop runs. `wave watch` evaluates M9 when the loop exits. | code review round 2 MAJOR 2 | A change to A1, which `wave checkin`, `wave watch` and `wave next` read |
| D27 | The stream of the open wave is append-only, and no verb trims it while the wave record is open. A `SIGNALCENTER_SINK_DROPPED` in the open wave marks the rebuilt state as unsure. | `sinks.go:60-111` | A rebuild that trusts a stream with a gap |
| D28 | The actuator is idempotent. Before it brakes, it reads the files: `loop-stop`, and the item `in-wave-brake-<wave>-<rule>` in the inbox or the console route. If either exists, it records `held` and files nothing. | F2.14, code review round 2 MAJOR 3 | A latch in the stream only: a lost trip signal brakes twice |

## 6. The design

### 6.1 The rule table

Every rule starts with stage `shadow`. The action column gives the default (D17). The operator flips each other rule on its own record (D18).

| Id | Rule | Reads (its one home) | Level | Default action | Known false positive |
|---|---|---|---|---|---|
| A1 | loop state | step A1, unchanged | INFO (A1 gives OK or GAP) | `alert` | none |
| A2 STALL | no ship | step A2: `stall_min_age_minutes` 120, `stall_min_live_lanes` 4 | BRAKE | `brake` (was `no-ship-age`) | none seen |
| A2 SLOW | low ship rate | step A2: `min_ships_per_hour` 0.25 | BRAKE | `alert` | few ships early in the wave |
| A3 | failure breaker | step A3: the `failure_policy.thresholds` ceilings | BRAKE | `alert` | none seen |
| A4 | abnormal volume | step A4: `abnormal_min_events` 15, `abnormal_min_cycles` 3 | BRAKE | `alert` | the wave 182 lock fault, which recovered |
| A5 | lane stall | step A5 with the waiter fix: `stall_lines` 3 in `stall_window_minutes` 60 | BRAKE | `alert` | waiters, until S0 lands |
| A6 | record of `main` | step A6, unchanged; the descent fact lowers NO RECORD to INFO when no commit is ungated (D5, D6) | DEGRADED | `alert` | none after S1 |
| A8-disk | disk floor | step A8-disk; the sentinel: `gc.disk_floor_gb` 25 | DEGRADED | `alert` (the pool already holds at the floor) | none seen |
| A8-load | host load | step A8-load: `load_per_core_limit` 3.5 for `load_sustained_minutes` 15 | BRAKE | `alert` | the console's own test load |
| A11 | engine live | the age of the last `WAVE_HEALTH_TICK` | DEGRADED | `alert` | the blind time of a loop restart |
| M1 | shared fault | A4 SHARED FAULT, A5 STALL and 0 ships | BRAKE | `brake` (was `shared-fault`) | the wave 182 lock fault |
| M2 | disk rate | free disk of the tick signals; `gc.cache_trim_free_gb` | DEGRADED | `alert` | a cache burst at the wave start |
| M3 | package timeout | `red_class=timeout` (S4) | DEGRADED | `alert` | host load |
| M4 | host lock wait | `HOST_VERIFY_LOCK_LONG_WAIT` (mark: `verifylock.DefaultLongWaitAfter`) | DEGRADED | `alert`, never `brake` | the convoy at the wave start |
| M5 | shadow red | `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW` with `outcome=red`, by `red_class` | DEGRADED | `alert` | class `timeout` |
| M6 | textual conflicts | `ORCHESTRATOR_FLEET_REBASE_CONFLICT` | INFO; DEGRADED at the count | `alert` | a generated notes file |
| M7 | skip escape | the escape count of W1 | BRAKE | `alert` until T2a is enforced | none, by definition |
| M8 | ungated `main` | the descent fact lists an ungated commit since the last green record | BRAKE | `alert` | none seen |
| M9 | dead loop | the wave record is open and no loop runs (D26) | BRAKE | `alert` (a dead loop starts nothing) | a planned stop, which closes the record or holds the brake |
| M10 | lock saturation | the live queue depth at each tick: `p, _ := verifylock.LockPath(root); verifylock.QueueDepth(p)` (the hub flag is not used; D35, section 14.3) | DEGRADED at depth 3 or more for 15 min; BRAKE at depth 5 or more for 30 min with 0 ships since the run-id start | `alert` at BRAKE level; `brake` only on its own flip record (D40) | the start convoy, which the grace of 20 min from the run-id start removes |

Steps A7, A9 and A10 give GAP, so they map to INFO and open no alert.

The block `wave.health` holds only values with no other home:

| Key | First value | Read by |
|---|---|---|
| `clear_minutes` | 30 | each alert: minutes of a false read before a clear |
| `missed_ticks` | 3 | A11 and `wave watch`; the `gap` reading after a restart |
| `disk_rate_horizon_minutes` | 60 | M2: minutes to the trim line |
| `lock_long_waits`, `lock_window_minutes` | 3, 30 | M4 |
| `lock_queue_degraded_depth`, `lock_queue_degraded_minutes` | 3, 15 | M10 DEGRADED |
| `lock_queue_brake_depth`, `lock_queue_brake_minutes` | 5, 30 | M10 BRAKE |
| `lock_queue_start_grace_minutes` | 20 | M10: the start convoy |
| `textual_conflicts` | 2 | M6 |
| `seat.cadence_minutes`, `seat.cooldown_minutes` | 60, 30 | the seat hire: the cadence, and the cooldown of each rule |
| `seat.global_cooldown_minutes`, `seat.max_readings` | 10, 16 | the seat hire: the cooldown across all rules, and the cap of readings for one wave (D37) |
| `rules.<id>.action` | section 6.1 | the brake |

The tick interval is `failure_policy.thresholds.in_wave_check_interval_seconds` (120) and the stage is `failure_policy.in_wave_brake.stage`. Both are on `cl/in-wave-brake`, proposed for `main`. M2 needs `gc.cache_trim_free_gb`, which is unset today (question 5).

### 6.2 The engine

```mermaid
flowchart TD
  T[tick each in_wave_check_interval_seconds, under a recover] --> S[snapshot from run files and signals]
  S --> R[rules A1 to A11 and M1 to M10]
  R --> X[WAVE_HEALTH_TICK with the free disk and the open count]
  R --> C{state change?}
  C -- open or clear --> E[WAVE_HEALTH_ALERT or WAVE_HEALTH_CLEAR]
  E --> L{level}
  L -- DEGRADED --> H[hire the seat when the global and rule caps allow, off the tick]
  L -- BRAKE --> B{action brake, stage enforce, no brake yet for this wave and rule?}
  B -- no --> W[would_brake or held, once] --> H
  B -- yes --> K[loop-stop, saved outputs, incident record, P0 console item, LOOP_INWAVE_BRAKE_TRIP] --> H
  H --> V[the reading: one matcher checks its numbers]
  T -. panic or error .-> F[WAVE_HEALTH_FAULT, then the next tick]
```

- **Home.** `go/cmd/evolve/cmd_loop_health.go` starts the tick in `dispatchPool`, where branch `cl/in-wave-brake` starts its own. It replaces the ticker and the memory latch of `cmd_loop_inwavebrake.go`. It keeps the brake actuator of the branch.
- **Snapshot.** The tick reuses `populateWaveHealthSnapshot` (`cmd_wave_checkin.go:108-120`). It adds the lock waits, the window stamps, the shadow records, the gated ships and the free disk. It reads files and signals only, and takes no lock.
- **Restart.** At start, the engine reads the `WAVE_HEALTH_*` and `LOOP_INWAVE_BRAKE_TRIP` signals since the start of the open wave, as `wave checkin` reads the loop signals. Open alerts stay open. A brake that tripped stays tripped. If the last tick is older than `missed_ticks` ticks, the first tick carries the blind minutes.
- **Retention and a lost write.** The rebuild needs the whole stream of the open wave, so no verb trims it while the record is open (D27). A dropped write shows as `SIGNALCENTER_SINK_DROPPED`. Then the actuator trusts the files, not the stream (D28).
- **A fault.** A panic or an error in a tick emits `WAVE_HEALTH_FAULT` at WARN with the error, and the next tick runs (D15). The console wakes on it through `evolve events watch --channel errors`.
- **A silent stop.** `wave watch` runs outside the loop. When the loop is live and no tick came for `missed_ticks` ticks, it prints one `monitor` line, and the console wakes. Step A11 gives the same reading as a backstop.
- **Cost.** The tick is an L1 latency series of its own. The start target is 1 s of CPU or less for each tick.

### 6.3 The seat

| Part | Design |
|---|---|
| Profile | `.evolve/profiles/wave-monitor.json`: `Read`, `Grep`, `Glob` and `Write` of `wave-monitor-report.md`. The sandbox has `read_only_repo` and `write_subpaths: [".evolve/runs/cycle-*"]`, as `handoff-judge.json` has (D21). |
| Persona | `agents/evolve-wave-monitor.md`, with the rules of the wave 197 and 198 briefs. Each claim is MEASURED or HYPOTHESIS. Numbers come only from the pack. Each hypothesis names the one measurement that confirms or refutes it. |
| Input | a pack that code writes and passes with `--file`. It holds the open alerts, the rule table, `wave status`, `wave latency --layers` and `wave checkin`. It holds the lock, window, shadow, disk and load cards, and the last proposal block. The wave notes come last. |
| Readings, not thresholds | the pack shows X against the A2 bound, the window ceiling and the baseline of the last `wave change` row. Wave 197 gives a ceiling of 1.81 ships per hour (`proto:readings/wave197-10x-notes.md:109`). |
| Output | one proposal block of the I24 schema, with themes, causes, what went right and lessons. One verdict part, with a 6-line verdict, the ranked focus list and five decisions or fewer. |
| Check | one matcher checks each number of both parts against the pack, and each `path:line`. It lives with the I24 check. Whichever of S5 and I24 lands first builds it there. |
| Hire | the engine, through `runAgentSeat`, off the tick, with at most one reading in flight (D37); the profile limits end a run. The first DEGRADED alert of a rule hires at once. Two cooldowns limit the repeats: `seat.cooldown_minutes` for each rule and `seat.global_cooldown_minutes` for all rules. A BRAKE alert can skip them once. Alerts that open during a reading join the next pack. A11 cannot hire; `wave watch` reports it. |
| Cadence | each `seat.cadence_minutes`, and a final reading in a new advisory boundary step `evolve wave monitor final --wave <N>`, before the `gc` step |

The loop process is not inside a phase, so `evolve agent run` admits the hire (`run.go:169-170`). The seat cannot start an agent (ADR-0154 decision 3). The engine emits `WAVE_HEALTH_READING` with the run label, the verdict and the count of refused numbers.

Research R5 says "a seat with no write tool". This plan narrows it on purpose to one report file in the own run folder. The sandbox, not the tool entry, holds that limit. ADR-0154 decision 7 makes a CLI hook an extra.

A verifier seat on a second family (R4) is not in the first build. It enters when the replay grade shows a misdirected MEASURED claim (section 9).

### 6.4 The brake, and the steps after it

1. The tick finds an armed BRAKE rule with an accepted flip record (D18), and no trip yet for the rule.
2. The actuator reads `loop-stop` and the item `in-wave-brake-<wave>-<rule>`. If either exists, it records `held` and stops (D28).
3. The actuator engages `loop-stop`. The live cycles finish. Nothing is killed.
4. Code saves the outputs under `.evolve/waves/wave-<N>-brake-<ts>/`, a folder that git ignores.
5. The saved outputs are `wave checkin`, `wave status`, `wave latency`, the rule's signals and the `WAVE_HEALTH_*` signals.
6. The actuator calls `evolve issue open` once for the wave and the rule. The verb opens the `incident-record/2` record `in-wave-brake-<wave>-<rule>` in the brake folder, with the evidence that code captured (D36).
7. The actuator files one P0 item `in-wave-brake-<wave>-<rule>` and routes it to the console.
8. The item names the folder, the record, the rule, the revert verb of D19 and, for M7, the `evolve stage` rollback.
9. The engine hires the seat at once for a reading of the brake. The seat drafts the analysis sections of the record.
10. The console follows SOP steps 3 to 5: the fix and the merge at the boundary. The boundary commit moves the record to `docs/incidents/`.
11. The console adds the saved outputs to the record bundle with `evolve issue evidence add`.
12. The next `wave next` resumes. Before `loop-stop --release`, `evolve issue restart-check` must pass (retro D31).

`evolve wave checkin` stays a query. It never writes. At a BRAKE it prints the `issue open` command as its next action (D36). Until the engine lands, the console runs that command as the numbered BRAKE step of the SOP.

A brake is the trigger `brake` of retro D29, so the wave gets a retrospective record. The restart check needs containment, a countermeasure and a monitor (ADR-0175 decisions 16 to 19). The rule that tripped is the monitor, and its replay on the fix must read clear. Until I21 lands, the console writes the fix record id with `evolve wave note add` before the release.

### 6.5 The live retrospective

| Part | Home during the wave | At the boundary |
|---|---|---|
| Facts: alerts, clears, brakes, faults, ticks, readings | the signal stream | I17 collects them (D23). |
| Judgment: themes, causes, what went right, lessons | the proposal block of the last reading | I24 checks the block of the final reading and merges it (D22). |
| The ranked focus list and the decisions | the verdict part of the last reading | the console copies it to `docs/research/pipeline-health-readings/<date>/`. |

Each reading reads the last block in its pack and returns the whole block again, updated. So the block is the report that the operator asked to "continue writing". No second store exists.

The 13 sections of `incident-retro/1` keep the writers of section 6.3 of the retrospective plan. The prototype sections map onto them. "Alerts and brakes" and "Console actions" are Timeline rows. "What went wrong" is Causes. "Open decisions" is Actions with the state `proposed`.

At the boundary, `evolve issue retro --due` computes the trigger (retro D29). On a trigger, `evolve issue retro --wave N` writes the record in `docs/incidents/`, and the record goes through `docs-review` and the batch. With no trigger, no record is written (D24). The operator decides if the request of 2026-12-04 is an `operator` trigger for the campaign (question 1).

The operator accepts one decision for the next wave. The console records it with `evolve wave change add`, with its prediction. The next monitor measures it, as waves 197 and 198 did (`proto:monitor-brief-wave198.md:6`).

### 6.6 A worked example: wave 198 at 11:10Z

1. Cycle 2783 waits past the long-wait mark at 10:50:36Z.
2. Cycle 2776 waits past it at 11:06:23Z. Cycle 2780 waits past it at 11:10:24Z.
3. At the next tick, by 11:12:24Z, M4 opens at DEGRADED with 3 long waits in 20 minutes.
4. The engine hires the seat. The pack holds the lock card: 2776 waited 621.9 s and 2784 waited 827.8 s.
5. The reading labels the lock as the serial resource, as MEASURED.
6. It labels "10 lanes add queue, not ships" as HYPOTHESIS, with the measurement that confirms or refutes it.
7. The matcher checks each number against the pack, and the engine emits `WAVE_HEALTH_READING`.

Reading 03 measured the same fact at 11:53Z, 41 minutes later (`proto:readings/wave198-10x-notes.md:52`). The watcher raised it at 11:59:42Z.

## 7. Components

| Id | Component | Red test first | Protected | Owner |
|---|---|---|---|---|
| S0 | Land the stall fix (enforce) and `cl/in-wave-brake` (shadow) at the wave-199 boundary, after the branch fix of question 2. | their own tests | `stage_keys.go`, approved 2026-12-04 | console |
| S0b | Add seven manifest rows: `/go/internal/wavehealth/`, `/go/cmd/evolve/cmd_loop_health`, `/go/cmd/evolve/cmd_loop_inwavebrake`, `/go/cmd/evolve/cmd_wave_checkin`, `/go/cmd/evolve/cmd_wave_monitor`, `/.evolve/profiles/wave-monitor.json`, `/agents/evolve-wave-monitor.md` | `TestProtectedSurface_TheWaveJudgeIsProtected` | yes: `integrity_surface.go` | operator, console |
| S1 | The rule table, the typed `reason`, the descent fact and step A11. M2 to M10. The M1 row and the A2 STALL row land with S3 (section 14.4). `onlyInboxPaths` moves into `inboxstamps`. The `wave.health` block. The replays of section 9.1 and RP12 and RP13 (section 14.5). | `TestRules_Wave198_LockWaitOpensBy1112`; `TestInboxstamps_SyncMainAndTheDescentFactShareOneStampRule`; `TestRules_Wave185_M1WouldBrakeBefore1000Z`; one case for each row of section 9. Kept green, unchanged: `TestGreenLocalRecordIsOneRuleForTheLaunchGateAndTheA6Step`, and the A1 pins `TestEvaluate_ALoopThatIsNotRunningEndsPartA` (`evaluate_test.go:90`) and `TestWaveCheckin_ALoopThatIsNotRunningEndsAtA1` (`cmd_wave_checkin_test.go:266`): a wave record, no loop, A1 OK and exit 0 | yes, after S0b: `wavehealth` | console |
| S2 | Module `wave.health` and its five codes; the verb `evolve wave health`; the `monitor` line of `wave watch` | `TestWaveWatch_AnEngineWithNoTickPrintsOneLine` | no | lane |
| S3 | The engine tick: it replaces the in-wave ticker and latch, rebuilds its state from the stream, and runs under a recover. It brings the M1 row and the A2 STALL row, and it lands only when RP9 to RP11 are green | `TestEngine_ARestartDoesNotTripTheBrakeTwice`; `TestEngine_ALostTripSignalFilesNoSecondItem`; `TestEngine_APanicEmitsAFaultAndTheNextTickRuns` | yes, after S0b: `cmd_loop_health`, `cmd_loop_inwavebrake` | console |
| S4 | `red_class` at the source with the `ciwatch` classifier, after W1 lands | `TestShadowRed_Cycle2776ReadsTimeout` | no; `baseattr` stays unchanged | lane |
| S9 | The retake emitter: a tier-lock code and text, and the one hold predicate (D38) | `TestFloorRetake_TheClaimEmitsTheTierLockCodeAndNamesTheTierLock`; `TestHoldAccounting_AbandonedAndRetakeClaimsAreNotHolds` | no | lane |
| S5 | The seat: profile, persona, pack, matcher, hire; the routing row | `TestCheck_RefusesANumberThatIsNotInThePack`; `TestWaveMonitorSeat_AWriteOutsideItsRunFolderIsRefused` | yes: S0b rows; `.evolve/policy.json` (`cli_routing.agents`) | console |
| S6 | The final reading as a boundary step; the D23 source rule of I17 | `TestBoundary_TheFinalReadingRunsBeforeGC` | no; it needs I17 and I24 | lane |
| S7 | The saved outputs at a brake; the restart check before `loop-stop --release` | `TestBrake_TheOutputsAreSavedBeforeTheItem` | no; it needs I21 | console |
| S8 | `EffectiveStages` adds the armed rule actions (D18), and the flip verb accepts a rule key with its `would_brake` signals. The flips. Retire the two watcher scripts and the interim policy. Render the rule table into [wave-operations.md](../operations/wave-operations.md). | `TestEngine_ARuleArmedWithNoFlipRecordDoesNotBrake`, at the actuator | yes: `stage_keys.go`, `stageevidence` (the export of `Recorded`), `cmd_stage`, `.evolve/policy.json` | operator, console |

## 8. Order and stages

1. S0 first, because S3 builds on its tick and its brake path.
2. S0b next. One approval protects the judge before any rule is written.
3. S1 and S2. They change no behavior at stage `shadow`. The M1 row and the A2 STALL row wait for step 5.
4. S4 after W1, because both change `identical_rebase_decision.go`.
5. S3 lands in shadow at a boundary, after S0 and after RP9 to RP11 are green. All rules record. Only M1 and A2 STALL can brake, as the in-wave brake can today. M10 can brake only after its own flip record (D40, step 8).
6. Two waves run in shadow. A reading or the console labels each `would_brake` signal.
7. S5 and S6. S7 when I21 exists; until then the console follows the SOP.
8. S8. The operator flips the stage, then one rule at a time, each on its own record. M10 is one of these rules.

The bar for a flip of one rule has three parts. Two waves ran. The rule has 0 false `would_brake` signals. A test proves the enforce path (R7). The flip check of S8 holds the bar in code.

The approvals are four, plus one for each flip: S0b, the S5 routing row, S8, and the values of `wave.health` and `gc.cache_trim_free_gb`. S0 is approved already.

The engine runs in each wave. It is not the one measured change of a wave. Its cost is an L1 series, so a wave can subtract it.

## 9. Verification

### 9.1 Replay of waves 184, 197 and 198

The replay steps the clock by 120 s over frozen run data. It reuses the fixtures of S0. The disk series comes from the `df.txt` files of the console readings. The fixture policy sets `gc.cache_trim_free_gb` to 40.

| Case | Wave | Expected | Expected time | Found by hand | Lead |
|---|---|---|---|---|---|
| RP1 | 198 | M4 DEGRADED | by 11:12:24Z | 11:53Z (reading 03); 11:59:42Z (watcher) | 40.6 min or more |
| RP2 | 198 | M5 DEGRADED, class `timeout` | by 11:44:26Z | 11:55:12Z (console trace) | 10.8 min or more, with the right class |
| RP3 | 198 | M3 DEGRADED | by 11:44:26Z | 11:55:12Z | 10.8 min or more |
| RP4 | 198 | M6 INFO | by 11:09:40Z | 11:08:17Z (the console asked) | not counted; the gain is no request |
| RP5 | 198 | M2 DEGRADED (60.3 GiB at 22.7 GiB/h: 54 min to 40 GiB) | by 11:08Z | 11:27:56Z (watcher) | 19.9 min or more (estimate) |
| RP6 | 197 | A5 counts 1 STALL and 4 waiters; no BRAKE; M1 stays closed | at the stall lines | the brake at 04:00:09Z | a false brake avoided |
| RP7 | 198 | the A6 row INFO through 4 gated ships; A6 itself unchanged; M8 closed | the whole wave | the console at 12:23Z | a false DEGRADED avoided |
| RP8 | 184 | no BRAKE; one DEGRADED or fewer | the whole wave | the healthy wave of the checkin plan | none |
| RP9 | 185 | M1 `would_brake` | before 10:00Z, the pin of the branch (it tripped at 09:31:37Z) | the approved rule | a preservation pin |
| RP10 | 182 | M1 `would_brake`, the known false trip | the evening of 2026-11-19 | the approved rule | a preservation pin |
| RP11 | 173 to 194, 197, 198 except 182 and 185 | no M1 and no A2 STALL `would_brake` | the whole wave | the approved rule | a preservation pin |

Each expected time comes from the signal stamps of the fixture plus one tick. RP5 is an estimate, because the console took only a few disk points.

### 9.2 The measures

| Measure | Definition | Target |
|---|---|---|
| Recall | cases RP1 to RP7 that give the expected result | 7 of 7 |
| False BRAKE | BRAKE alerts on RP6, RP7 and RP8 | 0 |
| False DEGRADED share | DEGRADED alerts that a reading or the console labels false, divided by all DEGRADED alerts | 20% or less over 3 live waves |
| Time to detection | alert time minus the first evidence stamp | one tick after the rule window; a median lead of 10 min or more over RP1, RP2, RP3 and RP5 |
| Restart | alerts and brakes repeated or lost after a loop restart in the replay | 0 |
| Preservation | RP9 to RP11 match their pins | 3 of 3 |
| Seat grade | replay packs at each alert, graded 100, 65, 35 or 0 (research section 7.7) | 0 misdirected MEASURED claims; 100% matched numbers |
| Requests by hand | rows of `decisions.tsv` where the console or the operator asks for a monitor answer | 0 for each wave |
| Cost | CPU for each tick; readings and tokens for each wave | a trend, until 5 waves exist |

Reading 03 of wave 198 called a timeout an escape (F2.4). That reading is a negative case of the seat replay.

## 10. Risks

| Risk | Control |
|---|---|
| A false brake idles the wave, as on 2026-12-04 at 04:00Z. | Shadow first; two rules brake by default; M10 needs its own record (D40); one rule at a time; revert after one false brake (D19). |
| The engine stops inside a live loop. | A recover in each tick (D15); the `monitor` line of `wave watch` and step A11 (D16). |
| The tick slows the loop. | Files and signals only; no lock; the L1 series of its cost. |
| The seat costs tokens in each wave. | Cadence and cooldown in policy; the operator sets the budget (question 3). |
| A lane edits the rules that judge it. | S0b protects them before S1. |
| A rule and its source drift. | Each row reads a typed result or a signal field (D4). |
| `evolve events watch --until` matched more codes than the console listed (`proto:decisions.tsv:237`). | The console waits on `WAVE_HEALTH_ALERT` with a filter on `level`; S2 adds a test of that filter. |
| I17, I21 or I24 is late. | The signals and the saved outputs stay. The console writes the record and resumes by hand until then. |
| The branch fix changes the in-wave numbers. The no-ship age goes from 240 to 120 min. The stall lines go from 2 to 3. M1 needs 15 events of one kind (A4). The window (60 min) and the cycle count (3) stay. | RP9 to RP11 pin the approved results. If one fails, S3 stops and the M1 row keeps the branch rule. The operator then chooses between the branch rules and a new value of the checkin key (question 2). |

## 11. Open questions

1. **A record for each wave.** D24 writes a retrospective record only on a retro D29 trigger. Does your request of 2026-12-04 count as an `operator` trigger for each wave of the 10x campaign? Recommendation: yes, review after 5 waves. A permanent record for each wave needs an amendment of ADR-0175.
2. **The in-wave branch.** Fix `cl/in-wave-brake` before it lands?
   - The fix: its two rules read the checkin steps, and its five restated keys go (F2.15).
   - The numbers change: no-ship 240 to 120 min, stall lines 2 to 3, and a minimum of 15 events.
   - RP9 to RP11 must keep the approved pins: wave 185 before 10:00Z, wave 182, no other trip.
   - The other option: land it as approved, and change it in S1.
   - Recommendation: fix it first. It is in shadow and not on `main`, so no policy migration follows. If a pin fails, keep the branch rules.
3. **Seat spend.** The cap is 16 readings in a wave (`seat.max_readings`, D37). The estimate is 10 cadence readings in 10 hours. Alerts and brakes add readings, merged by the global cooldown.
   - The cadence of this plan: the first alert of each rule, each 60 minutes, and the end.
   - The other options: alerts and the end only, or each 20 minutes as today.
   - Recommendation: 60 minutes, with a budget that you confirm.
4. **The brake set.** The first flip of the stage arms only M1 and A2 STALL, the two approved rules. M10 arms on its own record (D40). After two shadow waves each, flip A3 and A6? Flip M7 with the enforce of T2a? Recommendation: yes to both.
5. **The trim line.** Set `gc.cache_trim_free_gb` to 40? `evolve gc --only cache` then skips a trim above 40 GiB, and M2 has a line. Recommendation: yes.
6. **The disk trim.** Must the engine run `evolve gc --only cache` on M2, or only alert? Recommendation: alert only. The console runs the verb on the event.

## 12. Limits

- The rules find what the records show. If no signal or file carries an issue, the engine cannot see it. The load of the console at 10:50Z to 11:01Z on 2026-12-04 lasted 11 minutes, so A8-load did not trip.
- The engine does not find a root cause. The seat proposes one, and the cause stays a hypothesis until a test or a measurement settles it.
- The replay of disk uses few points. The tick signals of the engine fix this from the first wave.
- M10 reads a sample at each tick, 120 s apart. A queue that rises and clears inside one tick is not seen. M10 finds that a queue exists, not its cause. A `loop --relaunch` mid-wave does not reset the grace of 20 min, so a new convoy after a relaunch can raise a false DEGRADED. The replay of waves 197 and 198 has not measured that case.
- Thresholds come from waves 184, 197 and 198. Three waves are a small sample. A/A waves must set the final values (research G8).

## 13. Changes in rounds 2 and 3

### 13.1 Round 2

| Finding | Fix |
|---|---|
| arch 1 (CRITICAL): a second disk trim line | M2 reads `gc.cache_trim_free_gb` (D9); question 5 sets it. |
| arch 2 (CRITICAL): a second ship-rate bound; A2 lost | A2 STALL and A2 SLOW are rows; the 10x baseline and the ceiling are readings (D10). |
| arch 3 (CRITICAL): a second timeline writer and checker | The stream is the state (D11); I17 collects it (D23); I24 checks the block, with one matcher (D22). |
| arch 4 (HIGH), code review MAJOR 2: two state machines; owner of the in-wave rules | One state in the stream (D12, D13); `wavehealth` owns the rules, `cmd/evolve` the ticker (D2); M1 and A2 STALL replace the restated rules (D8). |
| arch 5 (HIGH): no flip gate; one flip arms five rules | Default `alert` except M1 and A2 STALL (D17); a flip check in code (D18, S8); a revert (D19). |
| arch 6 (HIGH): protected rows | S0b lists seven fragments before S1; S1, S3 and S5 are marked. |
| arch 7 (HIGH), code review MAJOR 1: retro D29 | A retrospective record only on a trigger (D24); question 1. |
| arch 8 (HIGH): no actor for the rollback | The console runs `evolve stage`; the engine never writes a stage record (D20). |
| arch 9 (MEDIUM): values with no home | The table of `wave.health` keys in section 6.1. |
| arch 10 (MEDIUM): the H3 cap | Dropped. A5 has the action `alert` as data. |
| code review MAJOR 3: a dead engine | A recover and `WAVE_HEALTH_FAULT` (D15); the `monitor` line of `wave watch` and A11 (D16). |
| code review MAJOR 4: the write glob | The sandbox grant of the own run folder (D21); a red test in S5. |
| console note A6 | Round 2 changed A6. Round 3 replaced that change with a typed fact (section 13.2). |
| docs MEDIUM and code review MINOR | RP ids for the replay; W1 linked; branch keys marked; the R5 change stated; one ADR id form; the branch name fixed. |

### 13.2 Round 3

| Finding | Fix |
|---|---|
| arch CRITICAL-1: the A6 change splits the rule of A6 and the launch gate | A6 and `GreenLocalRecord` stay unchanged. A typed descent fact lowers the A6 row mid-wave, and M8 reads it (D5, D6). The pin of `ci_green_test.go:5` stays green. |
| arch HIGH-3, code review MAJOR 1: the home of the descent | The fact calls `wave.landedAt` through one wrapper and the stamp predicate, which moves into `inboxstamps` for `sync-main` and the fact (D7). |
| arch HIGH-1: no seam for the flip check | The actuator calls the one record lookup of `stageevidence` and does not brake with no record. Loop preflight reports the gap as a WARN (D18, S8). |
| arch HIGH-2: M1 changes the approved rule | RP9 to RP11 pin wave 185, wave 182 and the other waves. The number changes are in section 10 and question 2. |
| code review MAJOR 2: A1 DEAD | A1 stays unchanged. Row M9 reads two typed facts, and `wave watch` evaluates it (D26). |
| code review MAJOR 3: the rebuild from signals | The stream of the open wave stays whole (D27). The actuator reads `loop-stop` and the item before it brakes (D28). |

## 14. Round 4: what wave 199 showed

The operator said on 2026-12-05: "build the monitor agent now and have it enabled" and "you have 20 fleet slots, do it now". Wave 199 ran with a console monitor, because the engine of this plan did not exist. The wave shows where the design as written still detects late. This section lists the facts, the gaps, the decisions and the build order. The sections above stay in force, except where a decision of this section amends them.

Paths in this section: `proto:` is the folder of section 1 of the header. `r<NN>` is `proto:readings/wave199/r<NN>/`. `brake` is `proto:readings/wave199/brake-0652/`. `decisions` is `proto:decisions.tsv`.

### 14.1 Facts of wave 199

**F14.1** Wave 199 started at 04:51:36Z (run id `20261205T045136Z`) with 10 lanes. The time 05:06Z is a log time, not the start. At the brake it had shipped 0 of 11 cycles in 2 h 1 min (`brake/checkin.json`, step A2: "age 2h1m0s, ships 0 of 11, live 10, 0.00 ships/h; STALL"; `decisions`, 2026-12-05T05:06:00Z).
*Implication:* the wave made no ship for its whole first two hours. The rule that finds this is A2 STALL.

**F14.2** The watcher braked the wave at 06:52:14Z on A2 STALL (`decisions`, 2026-12-05T06:53:17Z). The A2 STALL bound is 120 min with 4 live lanes (section 6.1). The wave record opened at 04:51:36Z, so the brake came at the earliest time that rule 6.1 allowed (`brake/checkin.json`, step A4: "events since 2026-12-05T04:51:36Z").
*Implication:* the brake was not late against its rule. The rule is late against the fault.

**F14.3** The M4 rule fired at 05:46:29Z: "DEGRADED w199-lockwaits-on: 4 HOST_VERIFY_LOCK_LONG_WAIT events in the last 30 min" (`r03/alerts.txt`). The reading that followed found the lock wait at 05:47:59Z and took no action (`decisions`, 2026-12-05T05:47:59Z). The next action in the log is a report at 06:29:31Z (`decisions`, same date).
*Implication:* a DEGRADED alert had no action. The fault ran 66 min more before the brake.

**F14.4** The queue at the host lock was 6 to 12 entries from about 05:34Z until the brake. The claim log shows `queue_len=7` at 05:34:33Z, `9` at 05:36:55Z, `12` at 06:12:33Z and `8` at 06:50:48Z (`brake/wait.txt`, 37 claims). The log is a sample, one point for each claim, and it has no point between 05:37:43Z and 05:46:48Z. The engine did not run in wave 199, so no depth series of the tick exists for it.

Each claim row also gives its wait. The row time minus `wait_ms` is the time that the claim asked for the lock. By that rule, 8 claims asked for the lock between 05:17:52Z and 05:27:23Z and got it at 05:33:13Z or later. So 8 waiters stood in the queue at 05:27:23Z, but the `queue_len` of the claim that got the lock at 05:33:13Z is 4. The log cannot say which reading matches the live count. Section 14.5 uses both as bounds.

*Implication:* a rule that reads the depth sees the fault between 05:27Z and 05:34Z at the earliest, and no rule read the depth. `queue_len` is the length that one waiter saw at the end of its wait (`go/internal/verifylock/verifylock.go:89`). It is not the folder count that the live rule reads.

**F14.5** The console and the seat misread the cause. Reading 03 gave a start-burst hypothesis: the holders were "lane build floors (start burst, 8 lanes within ~10 min)" (`decisions`, 2026-12-05T05:47:59Z). The entry of 07:05:32Z corrects it: the monitor "counted abandoned waits as silent holds" (true). The 07:05Z snapshot counted 28 acquired claims, 23 HELD signals and 9 abandoned waits. The fixture `brake/` of 06:52Z is an earlier snapshot, with 27 acquired rows, 8 abandoned rows and 2 unserialized rows (section 14.5).

The cause was 5 concurrent `cmd/evolve` cycles. A floor of that scope held the lock for about 465 s, against about 21 s for a light floor (`decisions`, 2026-12-05T07:05:32Z and 07:31:09Z). The retake claim takes `ciparity.TierLockPath`, not the host lock. Its signal says "host verification lock" (`go/internal/core/build_floor_retake.go:125`, `:146-160`).
*Implication:* a seat with no hold accounting counts the wrong rows, and the retake emitter writes a wrong name for its lock. D38 fixes the emitter and puts the accounting in one function.

**F14.6** No incident record was written at the BRAKE, and no code can write one. Row 3 of the decision table in [console-checkin-sop.md](../operations/console-checkin-sop.md) says: "Write the step ids with the result BRAKE in the incident record".

The numbered steps of the BRAKE procedure never create the record. The verb `evolve issue` has only `evidence`, `check`, `render` and `list`. The `issue retro --due` of this plan is not built. The console filed a blocker item at 06:54:09Z (`decisions`, 2026-12-05T06:54:41Z). It wrote the record later, by hand.

*Implication:* the SOP asks for a record that its own steps and its own verbs cannot produce. `incidentkb.RelDir` is `docs/incidents`, the tracked tree (`go/internal/incidentkb/types.go:8`), and `incident-record/2` is its schema (`types.go:7`). The verb `evolve issue open` is proposed. It does not exist yet.

**F14.7** Wave 185 had the same shape. It ran 8 lanes for 5.7 h, shipped 0 of 9 cycles, and the console took no action for about 3.8 h. The brake came on a request of the operator (SOP F1.1, [console-checkin-sop.md](../operations/console-checkin-sop.md)).
*Implication:* waves 185 and 199 show a wave with no ship and a console that is the only detector. Section 14.2 asks why the engine of this plan does not do better.

### 14.2 Gap analysis

Scores run from 1 (worst) to 5 (best). Each criterion has the same weight. The sum is 20 at most. Each score is the estimate of the author. The Safe scores rest on RP13, which reads the claim logs of waves 197 and 198 (section 14.5). The criteria are:

- **Early:** how much sooner than 06:52Z the option acts on wave 199.
- **Code:** D1. Code detects and acts. The seat only explains.
- **Safe:** a low chance of a false brake on waves 197 and 198.
- **Small:** a small build.

**Gap 1: A2 detects at 120 min.** A wave with a fault that stops ships finds its brake only when 120 min pass.

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. Lower `stall_min_age_minutes` to 60 | 4 | 5 | 1 | 5 | 15 |
| B. Add a rule on a cause of the stall (M10, 14.3) | 4 | 5 | 4 | 3 | 16 |
| C. Add a ship-rate ramp rule: a floor on ships by the hour | 3 | 5 | 2 | 2 | 12 |

Option A changes an approved value. The first-ship times of waves 197 and 198 are not measured in this round. So the risk of a false brake at 60 min is an estimate. D19 forbids a known false brake. RP13 reports those two times. Option B reads a cause with a measured start time, F14.4.

**Gap 2: M4 never brakes.** Row M4 has the action `alert`, never `brake`, because the convoy at the wave start gives a false DEGRADED.

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. M4 brakes at a higher count of long waits | 3 | 5 | 2 | 5 | 15 |
| B. M4 stays an alert, and a new rule on the depth brakes (M10) | 4 | 5 | 4 | 3 | 16 |
| C. The console reads M4 and brakes by hand | 1 | 1 | 5 | 5 | 12 |

Option A counts waits that end. A wait that has not ended yet is not in the count, so the count lags the queue. Option C is the practice that F14.3 shows.

**Gap 3: a DEGRADED alert carries no action.** The alert opens and the seat is hired only after the cooldown of the section 6.3 table, so no cause comes with it.

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. Put a next step in the text of each alert | 2 | 5 | 5 | 4 | 16 |
| B. Hire the seat on a DEGRADED alert with a root-cause pack, under a global cap (D37) | 4 | 4 | 5 | 3 | 16 |
| C. The console heartbeat finds the alert | 1 | 1 | 5 | 5 | 12 |

Options A and B tie. They do different work. A names a step; B finds the cause. D37 takes B and keeps the line of A as the text of the pack.

**Gap 4: the console relays the seat; the engine does not hire it.** In wave 199 the console read the alert and ran the reading. The design hires from the engine, but S5 is the last unit of the order (section 8, step 7).

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. Keep the console relay until S5 | 1 | 1 | 5 | 5 | 12 |
| B. Build the seat (S5) in parallel with the rules, and hire on the alert (D37) | 4 | 5 | 4 | 3 | 16 |
| C. A cron job runs the seat each 20 min | 3 | 3 | 4 | 4 | 14 |

Option C is a second hire path outside the engine. The state of section 6.2 cannot tell it from a hire of the engine, so D1 and D13 are against it. Until S5 lands, the console relay stays as the fallback. The console also covers A11, because a dead engine cannot hire (D37).

**Gap 5: no rule measures saturation.** Every rule of section 6.1 counts events that end (a long wait, a ship, a red). None reads the length of the queue now.

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. Depth of the queue, sustained, after a start grace (M10) | 5 | 5 | 4 | 4 | 18 |
| B. Wait share of the busy slot time | 3 | 5 | 3 | 2 | 13 |
| C. Age of the oldest wait | 4 | 5 | 2 | 4 | 15 |

Option C scores 2 on Safe. One heavy hold of 11 min ages one wait and gives a false alert. Option B needs the whole span of the holds. The signals are incomplete for that: 11 of 26 claims of reading 05 have no HELD signal (`decisions`, 2026-12-05T06:29:31Z).

**Gap 6: no incident record at a BRAKE.** F14.6 and F14.7.

| Option | Early | Code | Safe | Small | Sum |
|---|---|---|---|---|---|
| A. Add a numbered step to the SOP only | 3 | 1 | 5 | 5 | 14 |
| B. A new verb that the console runs at the BRAKE | 4 | 3 | 5 | 4 | 16 |
| C. The same verb, run by the engine actuator at the BRAKE; the console runs it as a numbered SOP step until the engine lands | 5 | 5 | 5 | 3 | 18 |
| D. The same verb, run by `wave checkin` at the BRAKE | 5 | 4 | 2 | 3 | 14 |

Option A is the wave 185 and wave 199 practice. Option C leaves no engine BRAKE with no record, and it needs no free console. Option D is rejected, because `wave checkin` is a query verb with no side effect (`go/cmd/evolve/cmd_wave_checkin.go:35-54`). The console runs it many times in a wave. Each run in a BRAKE becomes a write, and a second writer stands beside the actuator.

### 14.3 Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D35 | Add rule M10, lock saturation. It reads one live queue depth from one home, the proposed export `verifylock.QueueDepth`. It brakes on one condition. Details follow the table. | F14.2, F14.4; gaps 1, 2 and 5 | Lower A2: a false brake on slow starts. M4 with a higher count: it lags the queue. The oldest wait: a false alert on one heavy hold. The rate branch: it brakes a slow but healthy wave, such as wave 198 with 4 ships. A raw folder count: a crashed lane leaves a phantom depth. |
| D36 | Open an incident record at every engaged BRAKE, by code. Only the engine actuator calls the proposed verb `evolve issue open`. `wave checkin` stays a query. One record exists for each wave and rule. Details follow the table. | F14.6, F14.7; gap 6 | An SOP step only: no verb exists. A `wave checkin` call: a write in a query verb and a second writer. A console call only: a busy console skips it, as in waves 185 and 199. A seat that writes the facts: D1. A record for each `would_brake`: a flood in shadow waves. |
| D37 | The engine hires the seat on a DEGRADED alert with a root-cause pack, at once and not on a console heartbeat. Caps bound the hires. This amends the DEGRADED line of section 6.3. Details follow the table. | F14.3, F14.5; gaps 3 and 4 | A cooldown for each rule only: one shared fault gives four hires. A text line on the alert: no cause. A cron job: a second hire path, against D1. |
| D38 | Fix the retake emitter at its source. One exported predicate keeps the hold accounting. Details follow the table. | F14.5 | A filter in each consumer: the first one that misses the source name miscounts, as F14.5 shows. A count of all WAIT rows: it counted abandoned waits as holds in reading 03. |
| D39 | "Enabled" means that the engine runs in every wave, emits its signals, hires the seat and opens the incident. Only A2 STALL and M1 brake by default. M10 and each other rule brake after their own records. Details follow the table. | the direction of the operator on 2026-12-05; D17, D18 | Arm all rules by one flip: arch finding 5 of round 2. A monitor with no hire and no file: the state of wave 199. A claim of "enabled" for wave 200: false, because no tick runs. |
| D40 | M10 is a new rule. Its default action is `alert`, at the level BRAKE. It brakes only after its own flip record under D18. D17 stays at two default-brake rules. Details follow the table. | D17, D18 | `brake` by default at the flip of the stage: one record arms an unproven rule, the failure of arch finding 5 of round 2. It also amends D17 and D18 with no gate. |

**D35 in detail.**

- The call is `p, _ := verifylock.LockPath(root); verifylock.QueueDepth(p)`.
- `LockPath` returns `(path string, hub bool)`. The rule ignores the hub flag.
- The export is proposed: `QueueDepth(lockPath string) (int, error)`, beside `QueueDir`.
- The count skips the dot temp files of the queue folder.
- The count skips each ticket whose owner holds no flock.
- The liveness test is the predicate of `sweepAndRank` (`go/internal/verifylock/queue.go:84-123`). It becomes one function.
- The sweeper calls that function and removes a dead ticket. The counter calls it and removes nothing.
- So a crashed lane leaves no phantom depth.
- Sustained means that each tick sample in the window is at the depth or more. A sample below the depth resets the window.
- A gap of more than `missed_ticks` ticks also resets the window. After a restart, the window continues from the depth of the last `WAVE_HEALTH_TICK`.
- DEGRADED: depth 3 or more for 15 min.
- BRAKE: depth 5 or more for 30 min and 0 ships since the run-id start. This is the one brake condition.
- No alert opens in the first 20 min from the run-id start of the open wave.

**D36 in detail.**

- Until the engine lands, the console runs the verb as a numbered BRAKE step of the SOP.
- `wave checkin` never writes. At a BRAKE it prints the command as its next action.
- The verb writes the skeleton of schema `incident-record/2` in the ignored brake folder `.evolve/waves/wave-<N>-brake-<ts>/`.
- The boundary commit moves the record to `docs/incidents/`. No write to the tracked tree happens in the wave (4.5).
- The verb and the path are proposed. Unit U4 checks that `evolve issue check` accepts the path.
- Code captures the evidence at brake time. It holds `wave checkin`, `wave status`, the supply and latency readings, the lock WAIT and HELD signals, and the rule reading.
- The seat drafts the analysis sections.
- The record id is `in-wave-brake-<wave>-<rule>`, the key of D28. The verb creates the record with an exclusive create, so two callers make one record.
- A second call appends one row to the timeline of that record. The caller can be an engine restart or the console.
- A `would_brake` at stage `shadow` opens no record. A `held` result of D14 for a rule with a record opens no new record.
- The retrospective record of the wave cites this id (D24).

**D37 in detail.**

- The first alert of a rule hires at once.
- At most one reading runs at a time for the wave.
- `seat.global_cooldown_minutes` (10) holds all rules together. It sits on top of `seat.cooldown_minutes` for each rule.
- `seat.max_readings` (16) caps the readings of one wave.
- The hire runs off the tick, so the tick goroutine never waits for a reading.
- Alerts that open while a reading runs join the next pack, as one list.
- A BRAKE can skip the cooldowns once.
- A11 does not hire, because a dead engine cannot hire. The console watcher and the `monitor` line of `wave watch` cover it (D16).
- The pack holds the open alerts, the lock cards, the floor-step times and the hold accounting of D38.

**D38 in detail.**

- The fault: `go/internal/core/build_floor_retake.go:146-160` emits `CodeHostVerifyLockWait` for a claim of `ciparity.TierLockPath` (`:125`). Its text says "at the host verification lock".
- The fix: emit a new registered code for the tier lock (proposed `HOST_TIER_LOCK_WAIT`). The text names the tier lock.
- A hold is a `HOST_VERIFY_LOCK_WAIT` with `outcome=acquired`. An `abandoned` or `unserialized` outcome is not a hold.
- One exported predicate beside `verifylock` states this rule (proposed `verifylock.IsHold`). Each rule and pack calls it.
- The predicate also excludes `source=build-floor-retake`, for the logs of the old emitter, such as `brake/`. A later change removes that clause when no old log is in use.
- Report hold time (`held_ms` of `HOST_VERIFY_LOCK_HELD`) and floor step time (`BUILD_FLOOR_STEP_TIMED`) apart.

**D39 in detail.**

- Wave 200 runs U4 and U1 only. The rules run through `evolve wave health` and `evolve wave watch`.
- In wave 200 no tick, no hire and no engine brake exist. The console runs `evolve issue open` at a BRAKE (D36).
- "Enabled" first holds in the first wave that launches after U1, U4, U5, S0 and S3 are on `main`.

**D40 in detail.**

- The flip record is for `wave.health.rules.M10.action`. The lookup of D18 finds it.
- The first flip of the stage arms A2 STALL and M1 only.
- The approval of 2026-12-05 covers the first values of `wave.health`. It is not a flip.
- The bar of the M10 record: two shadow waves with 0 false `would_brake` records, as in section 8. RP12 and RP13 are extra pins.
- The replay of wave 199 does not count as a shadow wave, because a replay is not a live wave.

**Consequences.** On the replay of wave 199, the BRAKE-alert of M10 opens 31 to 55 min before the A2 STALL brake of 06:52:14Z. Its DEGRADED alert opens 47 to 70 min before it (section 14.5 gives the bounds and their sources). The cost is one directory read and one flock probe for each live ticket at each tick, with no lock held. The wave still brakes at A2 STALL until M10 has its own record (D40). The risk of a flip is a false brake from a queue of 5 with 0 ships.

The grace of 20 min and the window of 30 min remove the start convoy. RP13 must prove it on waves 197 and 198. D19 reverts the rule after one false brake. The caps of D37 bound the seat cost of one shared fault.

**What changes our mind.** The first false M10 brake changes the depth or the minutes, on a record of the operator (gate config needs the operator). A median lead under 10 min over waves 199 and 200 retires M10 for a rule on the hold share. A first live tick series that disagrees with the reconstruction of section 14.5 by more than one entry changes RP12 and its bounds.

**Limits.** The depth is a sample at the tick, 120 s apart. A queue that rises and clears inside one tick is not seen. M10 finds that a queue exists, not its cause. The seat proposes the cause, and the pack of D38 gives it the right rows.
### 14.4 Components and order

The console started the units below on 2026-12-05. Each unit maps to the components of section 7.

| Unit | Components | Worktree under `dev/` | What it lands |
|---|---|---|---|
| U1 | S0b, S1 (M2 to M10 and the other rows, not the M1 row and the A2 STALL row), S2 and the `verifylock.QueueDepth` export | `cl-10x-wavehealth-rules` | The seven protected manifest rows. The rule table with M2 to M10. The typed `reason`, the descent fact and step A11. The block `wave.health` with the M10 and seat keys. The five signal codes and `evolve wave health`. The depth export of D35. |
| U4 | D36 | `cl-10x-issue-open` | `evolve issue open` with its exclusive create and its timeline append, and the numbered step in the BRAKE procedure of the SOP. No call from `wave checkin`. |
| U5 | S5 | `cl-10x-wave-monitor-seat` | The profile, persona, pack, matcher, hire and the routing row, with the root-cause pack and the caps of D37, and the hold accounting of D38. |
| U6 | S9 | `cl-10x-retake-tier-lock` | The tier-lock code and text of the retake emitter, and `verifylock.IsHold` (D38). |
| S3 | the engine tick, the M1 row and the A2 STALL row | after S0 and U1 | The tick in the loop process, the state rebuild, the recover, the actuator call of D36, the two rows that replace `no-ship-age` and `shared-fault`. |
| S0 | the in-wave brake | `cl-console-in-wave-brake-trips-on-a-shared-fault-rb199` | The stall fix at stage `enforce` and the brake at stage `shadow`. |

*Order.* The console lists U1, U4, U5, S3 and S0 in that order. Section 8 step 1 says that S0 lands first. S3 builds on its tick, and S1 reuses its fixtures for RP9 to RP11. The two orders conflict.

This plan picks one. The units that touch no tick land first, in the order U4, U1, U6 and U5. S0 lands before S3. Reason: S3 replaces the ticker and the latch of `cmd_loop_inwavebrake.go`, which only S0 brings to `main`. So S3 cannot land before S0. This is a design decision, and no source records an agreement of the console.

*The pins of the approved rule.* RP9 to RP11 need S0. U1 therefore does not change M1 or A2 STALL, and it proves RP12 and RP13 only. The M1 row and the A2 STALL row land with S3. A "not run" result of RP9 to RP11 fails the gate of S3, so S3 cannot land before those three replays are green. This closes the gap of the first draft, where U1 changed an approved rule with its pins unrun.

*Boundaries.* The decisions file records S0 as converged for the wave-201 boundary, after a linear rebuild (`decisions`, 2026-12-05T05:37:17Z). It records no boundary for U1, U4, U5 and S3 yet. The target is the wave-200 boundary for U4 and U1, if both converge before it.

The target for U5, U6 and S0 is the wave-201 boundary. S3 follows S0 at the same boundary or at the next one. The console confirms each boundary. Main moves, and each landing needs a linear rebuild. Wave 200 runs with U4 and U1 only, so "enabled" does not hold yet (D39).

*Stage on landing.* All rules start at stage `shadow`. D39 and D40 say which rules can brake. The restart check and the flips of S8 stay as in section 8.

### 14.5 Verification additions

| Case | Wave | Expected | Expected time | Found by hand | Lead |
|---|---|---|---|---|---|
| RP12 | 199 | M10 DEGRADED, then a BRAKE-alert (action `alert`, so no `loop-stop`) | counted from the start at 04:51:36Z; the grace ends at 05:11:36Z. DEGRADED between 05:42:23Z and 06:05Z; BRAKE-alert between 05:57:23Z and 06:21Z (the bounds below) | A2 STALL at 06:52:14Z | 31 min or more for the BRAKE-alert |
| RP13 | 197 and 198, and a synthetic pair | no M10 BRAKE-alert on a wave with ships and a deep queue; the same depth series with 0 ships does brake | the whole wave | the healthy and the slow waves of section 9.1 | a false brake avoided; the mutant check |

**What RP12 replays.** The engine did not run in wave 199, so no tick series exists. RP12 does not replay `WAVE_HEALTH_TICK`. It rebuilds the depth from the recorded claim log of the wave (`brake/wait.txt`, `held.txt`) with these rules:

- A claim holds a ticket from the time that it asked for the lock until its release. The ask time is the row time minus `wait_ms`.
- The release of an acquired claim is the time that the next claim acquires the lock.
- The release of an abandoned claim is its row time.
- An `unserialized` claim and a `build-floor-retake` claim hold no ticket in the host-lock queue.
- The depth at time t is the count of tickets held at t, the holder included.
- `held.txt` cross-checks the release times.

**How the reconstruction relates to the live reading.** The live M10 reads the live ticket count of `QueueDepth`. The reconstruction counts the same thing: the tickets that exist at one instant. The two agree when each claim asks for the lock at the time that its `wait_ms` gives. The `queue_len` of a row is a different quantity: the length that one waiter saw at the end of its wait (F14.4). The two sources disagree on wave 199 before 05:46Z, so the replay gives bounds:

| Bound | DEGRADED (3 or more for 15 min) | BRAKE-alert (5 or more for 30 min, 0 ships) | Source |
|---|---|---|---|
| Earliest | about 05:42:23Z | about 05:57:23Z | reconstruction: 8 waiters at 05:27:23Z (hand count, F14.4) plus 15 and 30 min |
| By the `queue_len` series | 05:48:13Z | 06:04:33Z | the first samples of 4 and 7, held until the next sample, plus 15 and 30 min |
| Latest, if the gap of 05:37:43Z to 05:46:48Z hides a dip | 06:05Z | 06:21Z | the window restarts at 05:46:48Z, the first sample after the gap: 06:01:48Z and 06:16:48Z, plus one tick of 120 s and the sampling time |

The hand count is an estimate. The unit computes the exact series and writes its numbers into the test. RP12 asserts that each alert opens between the earliest and the latest bound, and after the grace ends. RP12 counts only a BRAKE-alert with 0 ships since the run-id start; the wave had 0 ships until 07:09Z (`decisions`, 2026-12-05T07:29:33Z). The lead of the BRAKE-alert over A2 STALL (06:52:14Z) is 31 to 55 min. The lead of DEGRADED is 47 to 70 min.

**The test that ties the live reading to the reconstruction.** `TestQueueDepth_TheLiveCountAndTheClaimLogReconstructionAgreeOnASyntheticQueue` builds a queue folder in a temp directory. It holds live tickets, dot temp files and one ticket of a dead owner. At each step the test emits the claim rows that the observer writes. It runs the reconstruction on those rows and asserts that the live `QueueDepth` equals the reconstructed depth. A mutant that counts a temp file, counts a dead ticket or drops the holder fails it.

**RP13.** The replay reads the claim logs of waves 197 and 198 with the same reconstruction. It asserts no M10 BRAKE-alert, because each of those waves had ships. It also prints three numbers that this round did not measure:

- the maximum depth;
- the longest run at depth 5 or more;
- the time of the first ship.

The unit writes them into this table. Two synthetic cases pin the condition:

- Case 1: depth 7 for 40 min after the grace, with one ship at minute 10. No BRAKE-alert.
- Case 2: the same depth series with 0 ships. BRAKE-alert at 30 min.

Case 2 is the mutant that raises the depth and must brake. A mutant that restores the rate branch makes case 1 fail. The recall measure of section 9.2 gains RP12 and its false BRAKE measure gains RP13. The targets are 8 of 8 and 0.

**The incident-open test.** The test `TestIssueOpen_ABrakeOpensARecordThatIssueCheckAccepts` runs the verb on a fixture of the brake of wave 199 (`brake/`). It asserts three things:

1. The verb writes a record of schema `incident-record/2` in the brake folder.
2. `evolve issue check` accepts the record.
3. The evidence bundle holds the checkin, the status, the supply, the latency and the lock signals, copied by code.

Four more tests pin D36:

- `TestWaveCheckin_ABrakeNeverWrites` runs `wave checkin` on the BRAKE fixture and asserts that the folder tree is unchanged and that the text names `evolve issue open` as the next action. A mutant that adds the call to `wave checkin` fails it.
- `TestIssueOpen_ASecondCallForTheSameWaveAndRuleAppendsToItsTimeline` calls the verb twice with the same wave and rule, once as an engine restart and once as the console. It asserts one record and two timeline rows.
- `TestIssueOpen_TwoConcurrentCallsMakeOneRecord` starts the actuator call and a console call together and asserts one record. A mutant that checks existence and then writes (no exclusive create) fails it.
- `TestActuator_AWouldBrakeOpensNoRecord` asserts that a `would_brake` at stage `shadow` opens nothing, and that an engaged brake opens one record.

The other mutants are: open the record before the brake check; copy no lock signal.

The hire test of D37 is `TestEngine_FourDegradedAlertsInOneTickGiveOneHire`. It opens M3, M4, M5 and M10 in one tick. It asserts one hire, with one pack that lists the four alerts. Three mutants each fail a case of it: no global cooldown, a hire on the tick goroutine, and a hire from A11.

The accounting test of D38 is `TestHoldAccounting_AbandonedAndRetakeClaimsAreNotHolds`. It replays `brake/wait.txt` and `brake/held.txt` and asserts the numbers of those two files. There are 27 acquired rows, and 1 is a build-floor retake, so 26 are holds. The 8 abandoned rows and the 2 unserialized rows count as none. There are 23 HELD signals.

The emitter test is `TestFloorRetake_TheClaimEmitsTheTierLockCodeAndNamesTheTierLock`. It asserts that the retake claim emits the tier-lock code. It asserts that its reason does not contain "host verification lock". The mutant that restores the old code fails it.

### 14.6 Questions of round 4, closed in round 5

No open question of round 4 remains.

- The order of S0 and S3 is a decision (section 14.4). S0 lands before S3.
- The M10 flip is decided in D40. M10 flips on its own record.

## 15. Changes in round 4

Round 4 is an exception to ADR-0126. Wave 199 brought new facts, and the operator directed the build (2026-12-05 07:40Z).

| Finding | Fix |
|---|---|
| Wave 199 braked at 120 min with the cause known 66 min earlier (F14.2, F14.3) | Rule M10 and D35 |
| M4 and the DEGRADED alerts carried no action (F14.3) | D37: the engine hires the seat on a DEGRADED alert, under caps |
| The seat misread the holds (F14.5) | D38: the emitter fix and one hold predicate |
| No incident record at a BRAKE (F14.6, F14.7) | D36: `evolve issue open`, called by the actuator |
| "Enabled" had no definition | D39, and D40 for M10 |

## 16. Changes in round 5

Round 5 answers the review of round 4. The first table maps the ten decisions of the console. The second table maps the findings.

| Item | Fix |
|---|---|
| 1. `wave checkin` stays a query (arch CRITICAL 2) | D36 and gap 6 option D: only the actuator calls `evolve issue open`. The console calls it as the numbered BRAKE step until the engine lands. D24, 4.5, 6.4 and U4 agree. |
| 2. RP12 replayed a series that did not exist (arch CRITICAL 1) | Section 14.5: the claim log rebuilds the depth by stated rules. Each bound has a source. One synthetic-queue test ties the live reading to the reconstruction. |
| 3. M10 is a new rule (arch HIGH 3, code review MAJOR, docs HIGH) | D40, D17, D39, 6.1, section 8 steps 5 and 8, section 10 and section 12. M10 defaults to `alert` and brakes after its own flip record. |
| 4. One M10 brake condition (arch HIGH 5, code review MAJOR) | D35 and 6.1: depth 5 or more for 30 min and 0 ships. The rate branch is out. RP13 tests a wave with ships and a deep queue. |
| 5. A live-aware depth source (code review MAJOR) | D35: `verifylock.QueueDepth`, with the liveness predicate of `sweepAndRank` and no dot temp files. |
| 6. Fix the retake emitter (arch HIGH 4) | D38 and S9: a tier-lock code and text. One predicate keeps the accounting. |
| 7. Seat hiring caps (code review MAJOR) | D37, the `wave.health` keys and 6.3: one reading in flight, a global cooldown, a cap, one pre-empt for a BRAKE, no hire from A11. |
| 8. Incident idempotency (code review MAJOR) | D36: the id is `in-wave-brake-<wave>-<rule>`, with an exclusive create and a timeline append. |
| 9. Id collision (arch MEDIUM, docs HIGH) | The header: D35 to D40 are new. Each cite of the retrospective plan reads `retro D26` to `retro D31`. |
| 10. The remaining findings | The table below. |

| Finding | Fix |
|---|---|
| arch HIGH 6 and code review MINOR: U1 changes M1 before RP9 to RP11 can run | 14.4: the M1 row and the A2 STALL row move to S3. A "not run" result fails the gate of S3. |
| arch MEDIUM 9: the DEGRADED bound was 80 s wrong and the upper bounds had no source | 14.5: three bounds, each with its source. |
| arch LOW 10: stale references | The flowchart reads M1 to M10. S1 reads M2 to M10. Question 3 has the new estimate. The grace counts from the run-id start (D35), and section 12 states the relaunch case. |
| code review MINOR: "enabled" with no tick in waves 200 and 201 | D39 says what runs in wave 200 and when "enabled" first holds. |
| code review MINOR: gap 1 had no cited number | 14.2: the scores are marked as estimates, and RP13 reports the first-ship times. |
| code review MINOR: question 7 carried its answer | 14.6: closed. The order is a decision, with no claim of an agreement. |
| docs MEDIUM: the RP13 proxy and no first-ship numbers | 14.5 RP13: the three numbers are reported by the unit, and a mutant raises the depth. |
| docs MEDIUM: a restart and an orphan ticket | D35 (liveness) and section 12 (the relaunch case). The text no longer calls M10 a cause-level rule. |
| docs MEDIUM: the incident key and the shadow case | D36. The verb and the schema use are marked as proposed in F14.6. |
| docs MEDIUM: "at once" against the cooldown, and two claim counts | D37 says the first hire is at once and the cooldown limits repeats. F14.5 dates the two snapshots. |
| docs MEDIUM: U1 before S0, and a question both open and answered | 14.4 and 14.6. |
| docs LOW: the lead as a range | Consequences of 14.3: 31 to 55 min and 47 to 70 min. |
