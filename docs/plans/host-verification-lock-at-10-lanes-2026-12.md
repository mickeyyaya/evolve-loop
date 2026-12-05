# Plan: cut the hold demand on the host verification lock at 10 lanes

- **Status:** proposed, round 4, 2026-12-05. This is step 1 of the operator procedure: design, then architecture review, then build. Round 1 got 2 HIGH and 4 MEDIUM findings (architecture), 4 MAJOR findings (code) and 2 HIGH and 3 MEDIUM findings (docs). Section 11 maps each finding to its fix.
- **Round 3:** it adds the facts of wave 199 (section 2.10). It replaces the lever of wave 200 and sets the lever of wave 201 (sections 4.4 and 4.5). It adds decisions D9 to D12, components LS1 to LS7, the wave 201 test (section 8.4) and the lessons (section 12). The [incident record of wave 199](../incidents/2026-12-05-wave-199-stalled-behind-cmd-evolve-floors-on-the-host-lock.md) holds the timeline.
- **Round 4:** the design review of round 3 found 4 HIGH, 6 MAJOR and many MEDIUM findings. Round 4 fixes them. Section 11 maps each finding to its fix.
  - Evidence: it rebuilds the wave 199 tables with cycle 2794 (F46 to F51). It splits the retake claims out to the tier lock (F56). It measures the wait of each class (F51), closes Q10 (F57) and adds reading 08 (F58).
  - Design: B1 gets a zero value of one queue and a classifier by recorded floor time. It also gets a share rule for two holders and a new order of the components (sections 4.5, 5 and 6). B1 and B4 are rescored (section 4.5). D13 to D16 are new.
- **Research:** none. The facts come from the wave 198 and wave 197 monitor readings and from the code at base `312d63550c`. **Decision:** none yet. Q2 decides if this plan gets an ADR.
- **Related plans:** [holder share](verify-lock-holder-budget-2026-11.md), [FIFO queue](wave-stall-detection-and-verification-capacity-2026-11.md) (section 12), [split](split-cmd-evolve-2026-11.md), [admission cell](admission-cmd-evolve-cell-2026-11.md), [ship window](ship-window-verify-outside-2026-12.md), [10x](pipeline-throughput-10x-2026-11.md).
- **Package pages:** [internal-verifylock](../architecture/packages/internal-verifylock.md), [internal-lanebudget](../architecture/packages/internal-lanebudget.md).
- **Sources:** `r03` and `r06` are `readings/wave198/r03/` and `readings/wave198/r06/`. `notes198` is `readings/wave198-10x-notes.md`, and `w197` is `readings/wave197/r05/`. `cpu1` is `cpu-sample-1.txt`. All of them are in the console scratchpad of session `f0748469`, outside the repository.
- **Wave 199 sources:** `r07` is `readings/wave199/r07/` (`h.tsv`, `w.tsv`, `floor.tsv`, `status.json`). `brake` is `readings/wave199/brake-0652/`. `notes199` is `readings/wave199-10x-notes.md`. `retro199` is `readings/wave199-retrospective.md`. `retro198` is `readings/wave198-retrospective.md`. `decisions` is `decisions.tsv`.
- **Where they are:** the wave 199 sources are in the console scratchpad of session `f0748469`. The incident bundle `knowledge-base/incidents/2026-12-05-wave-199-stalled-behind-cmd-evolve-floors-on-the-host-lock/` holds a copy of each one that this plan cites.
  - `h.tsv`, `w.tsv` and `floor.tsv` of `r07` are `src-01`, `src-02` and `src-03`. The signal lines are `src-04` and `src-05`.
  - `retro199` is `src-06`. `notes199` is `src-15` (readings 01 to 08). `src-07` is the older copy up to reading 07.
  - `decisions` is `src-08` and `src-16`. The `checkin.json` of `brake` is `src-09`. `retro198` is `src-10`.
- **Corrected tables:** `src-11` (`h25.tsv`, 25 HELD events) and `src-12` (`w41.tsv`, 41 WAIT rows) add cycle 2794 to the tables of `r07`. `src-13` is the join script and `src-14` records the extraction command and its output. `src-17` holds the ship signals of cycle 2794. Every number of section 2.10 comes from `src-11` and `src-12`, unless the row names another source.
- **Wave 199 columns:** `h.tsv` has the time, the cycle, the source, the caller, `held_ms` and `cpu_ms`. `w.tsv` has the time, the cycle, the source, the caller, the outcome and `wait_ms`. `floor.tsv` has the time, the cycle, the step, the packages and the milliseconds.
- **Streams and code:** `streams` is `runtime/.evolve/runs/cycle-N/signals.ndjson` for cycles 2774 to 2792. Each code line is at base `312d63550c`. "Synthesis" marks our own arithmetic or inference.

**Terms used throughout.**

- **Host lock:** the host verification lock `evolve-verify.lock` in the common git directory of the hub. One process holds it at a time.
- **Grant, hold, wait:** a grant gives the lock to one claim. The hold is the time from the grant to the release (`held_ms`). The wait is the time from the request to the grant (`wait_ms`).
- **Gate claim:** a claim that a lane process makes for a gate. The gates are the cover pass of the build floor and the ACS suite of the audit.
- **Before-close claim:** the full floor run of the builder self-check before the build closes (`go/internal/core/builder_selfcheck.go:58-97`).
- **Seat claim:** a claim that an `evolve` CLI makes when a builder seat runs `evolve phase verify build`, `evolve selfcheck build` or `evolve acs suite`.
- **Serial holder:** a run that holds a serial resource for every lane. The lock holder and the composed re-check inside the ship window are the two serial holders.
- **Lane share, holder share, batch share:** the CPU count that `lanebudget.Procs`, `lanebudget.HolderProcs` and `lanebudget.ConsoleShare` give to a go test run. The value sets `-p`, `-parallel` and `GOMAXPROCS`.
- **The rest (R):** the CPU that the host uses outside the two serial holders: system processes, seats, lane processes and unlocked go work.
- **Busy span:** the time from the first grant to the last release in one reading window.
- **Lock wait share:** a lock wait total divided by the lane time. Section 8 fixes one instrument for it.
- **Heavy floor, light floor:** a heavy floor is a floor that the classifier of D13 puts in the default class. "Heavy" is a description of the floor, not a class value (D14). In the wave 199 data this is a floor whose package list includes `./cmd/evolve`. A light floor is every other floor. A heavy hold is a hold of a heavy floor.
  - The hold in `h.tsv` has no package field. So the tables of this plan class a hold as heavy when `held_ms` is 300,000 or more (the proxy, synthesis, F47).
  - F59 compares the proxy with the classifier.
- **Hold, cover step:** the hold is the `held_ms` of a `HOST_VERIFY_LOCK_HELD` event. The cover step is the `BUILD_FLOOR_STEP_TIMED` time of the cover pass. A cover step can include time outside the lock. This plan uses the two names for the two values and never mixes them.
- **Host lock, tier lock:** the host lock is `evolve-verify.lock`. The tier lock is `integration-tier.lock` of the CI-parity tier. The floor retake takes the tier lock (F56).
- **Head-of-line blocking:** a short claim waits in a first-in first-out queue behind a long claim that arrived before it.
- **X:** ships per hour.
- **MEASURED, HYPOTHESIS:** a MEASURED value comes from a file, a signal or a command output that this plan cites. A HYPOTHESIS is an estimate with its method.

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
- [11. Review findings and their fixes](#11-review-findings-and-their-fixes)
- [12. Lessons of wave 199](#12-lessons-of-wave-199)

## 1. Request

The console brief of 2026-12-04 asks for this design: "Write the DESIGN (not code) for the next 10x lever of the evolve-loop Go project." It adds: "The operator chose this fix as wave 200's one measured change."

The brief names the constraint: "The serial bottleneck at 10 lanes is the host verification lock, not the ship window." It asks for at least four approaches, scored against the measured evidence. For each approach, it asks for these items:

- the expected change in the lock wait share and in X;
- the change surface, with its protected files;
- the risk and a test plan;
- the wave 200 measure.

The round 1 review adds four requests. Fix the composed re-check timeout first, as its own change. Redo the CPU budget of C from measured use. Give the pass test a control for host load and a stable instrument. Weigh the `cmd/evolve` split again, with its cost at admission.

## 2. Facts

Rows F26 to F45 cite files outside the repository. A reviewer of this round cannot check them. The landing copies them to `docs/research/sources/2026-12-04-host-lock-10-lanes/`.

### 2.1 The lock

| Id | Fact | Source | Implication |
|---|---|---|---|
| F1 | The lock is `evolve-verify.lock` in the common git directory of the hub. Each lane worktree and each console worktree resolves to the same file. | `go/internal/verifylock/verifylock.go:18`, `:66-73`; live file `.repo.git/evolve-verify.lock` | One lock serves the whole host. |
| F2 | A waiter puts a ticket in `evolve-verify.queue`. Only the ticket at position 1 tries the `flock`. | `verifylock.go:195-234`, `go/internal/verifylock/queue.go:42-60` | The queue is strict first in, first out, with one holder. |
| F3 | The grant writes a holder record with the pid, the source, the cycle and the start time. The release truncates the file and unlocks it. | `verifylock.go:186-192`, `:272-281`; `go/internal/verifylock/holder.go:10-28` | The holder record names each holder, also a holder that emits no signal. |
| F4 | `verifylock.Observer` emits `HOST_VERIFY_LOCK_WAIT` when the acquire returns, with the outcome `acquired`, `abandoned` or `unserialized`. It emits `HOST_VERIFY_LOCK_LONG_WAIT` after 15 minutes and `HOST_VERIFY_LOCK_HELD` at the release. | `go/internal/verifylock/observer.go:27-60`, `:68-83`; `verifylock.go:26`; codes at `go/internal/signalcenter/event.go:235-237` | `notes198` cites `event.go:229`. At this base, that line holds the GC review codes. |
| F5 | An `Emit` on a nil signal center returns at once. | `go/internal/signalcenter/center.go:107-110` | A claim with no center holds the lock and leaves no WAIT and no HELD event. |
| F6 | `Observer` already has a `Tokens` field, and its events carry `tokens` when the caller sets it. Only the console wave suite sets it. | `observer.go:18-25`, `:68-72`, `:92-97`; `go/cmd/evolve/cmd_wave_suite.go:51` | The share field exists. The gates do not fill it. |

### 2.2 The claims on the lock

```mermaid
flowchart LR
  subgraph lane[Lane process]
    BF[handoff floor cover pass]
    BC[before-close floor]
    AS[audit ACS suite]
  end
  subgraph seat[Builder seat CLI]
    PV[evolve phase verify build]
    SA[evolve acs suite]
  end
  CW[console wave suite]
  L((host lock))
  BF -->|signals| L
  AS -->|signals| L
  CW -->|signals| L
  BC -->|no signals| L
  PV -->|no signals| L
  SA -->|no signals| L
```

| Id | Fact | Source | Implication |
|---|---|---|---|
| F7 | The cover pass of the build floor acquires at `build_floor_reviewer.go:358-359` and takes the holder share at `:363`. The hold covers every split run (`:377-378`). The release is at the return (`:362`). | `go/internal/core/build_floor_reviewer.go` | One floor holds the lock for its whole cover pass. |
| F8 | After a red first pass, the retake runs after the release of the host lock. `firstCoverPass` returns the plan without the holder share, so `plan.share` stays `lanebudget.Current()` (`:347`). The retake takes the tier lock `integration-tier.lock` (`ciparity.TierLockPath`) and waits for it up to `ciparity.TierLockWait`, which is 5 minutes. If it gets no grant, it runs unserialized. | `build_floor_reviewer.go:347-350`, `:378`; `go/internal/core/build_floor_retake.go:119-167`; `go/internal/ciparity/tierscope.go:13` | At width 10 a retake runs at 1 CPU and takes no host lock. A change of the holder share acts on the first pass only. The retake waits on another lock (F56). |
| F9 | The ACS suite acquires at `acssuite.go:172-184`. It takes the holder share at `:183`, and the lane share on the unserialized path at `:181`. The audit passes its signal center (`audit.go:385`). `evolve acs` passes none (`cmd_acs.go:163`). | `go/internal/acssuite/acssuite.go`, `go/internal/phases/audit/audit.go`, `go/cmd/evolve/cmd_acs.go` | A seat run of `evolve acs suite` is a silent claim. |
| F10 | The before-close check runs the full floor (`builder_selfcheck.go:85`) on `ReviewInputFor` (`:66`). `ReviewInputFor` sets no signal center (`build_handoff_floor.go:112-123`). The handoff path sets one (`correction_exhaustion.go:25-32`). | `go/internal/core/` | A before-close claim is silent. |
| F11 | `evolve phase verify build` runs the same floor through `BuildSelfCheck.withFloor`, with no signal center. | `go/internal/cli/phasecmd/phase_verify.go:65-67`, `go/internal/cli/phasecmd/build_selfcheck.go:54-63` | A seat claim is silent. |
| F12 | The sandbox gives each seat write access to the lock file and to its queue folder. | `go/internal/bridge/sandbox_paths.go:78-79` | The seat claims are by design, not a leak. |
| F13 | The fleet width and the live width pass into the seat cell. | `go/internal/ipcenv/markers.go:17` (`FleetWidthKey`, `FleetLiveWidthKey`, in cell: true) | A seat floor also takes the holder share at `:363`. |
| F14 | Other paths take no host lock. The CI-parity tier uses `integration-tier.lock`. The composed re-check and the integration batch run unlocked. `gc` uses its own lease file. | `go/internal/phases/audit/ciparitygate/tierlock.go:12-41`, `go/internal/ciparity/tierscope.go:17-19`, `go/cmd/evolve/cmd_composition_wiring.go:154-172`, `go/cmd/evolve/cmd_integration_procs.go:43-50`, `go/internal/cli/gccmd/cmd_gc.go:96-100` | These runs share the CPU with the holder, outside the queue. |

### 2.3 The CPU shares

| Id | Fact | Source | Implication |
|---|---|---|---|
| F15 | The lane share is `max(1, CPUs ÷ width)`. The holder share is `max(lane share, CPUs − (width − 1) × lane share)`. | `go/internal/lanebudget/lanebudget.go:54-59`, `:74-80`, `:84-89` | The holder formula keeps one lane share for each other lane. |
| F16 | The host has 14 CPUs: 10 performance cores and 4 efficiency cores. | `sysctl -n hw.ncpu hw.perflevel0.physicalcpu hw.perflevel1.physicalcpu`, 2026-12-04 | All shares below use 14. |
| F17 | At width 10, the lane share is 1 and the holder share is 5. At width 5, they are 2 and 6. At width 2, they are 7 and 7. | synthesis from F15, F16 | The 10-lane wave cut the holder share from 6 to 5. |
| F18 | The composed re-check sets `GOMAXPROCS` from `lanebudget.Env`, which is the lane share. `make test` runs `go test -race -count=1 -cover -timeout 20m` with no `-p`. | `cmd_composition_wiring.go:162`; `go/Makefile:111-114`, `:124` | With no `-p`, go test takes `-p` and `-parallel` from `GOMAXPROCS`. At width 10 it runs one package at a time and one test at a time. |
| F19 | The package set of the composed `test` gate is the scope of the change (`FAST_PKGS`), or the whole fast set when the scope is full. | `cmd_composition_wiring.go:69-76`, `:92-105`; `go/Makefile:59` | A change to `cmd/evolve` runs that package at 1 CPU with `-race`. |
| F20 | The batch takes `ConsoleShare(pool, cpu_token_console, cpus)`. The runtime policy sets neither `cpu_token_pool` nor `cpu_token_console`, so the pool is 12 and the batch share is 6. | `cmd_integration_procs.go:43-50`; `lanebudget.go:148-164`; `runtime/.evolve/policy.json`, read 2026-12-04 | The T1a cap bounds only the tests of the batch. The batch share is the one home of the share of a CI-tier run. |
| F21 | Two tests compute their expected share through `lanebudget.HolderProcs`: one in the protected `acssuite` folder and one in `core`. Only `lanebudget_test.go` pins values. | `go/internal/acssuite/suite_holder_budget_test.go:65`; `go/internal/core/lanebudget_floors_test.go:46`, `:130`; `go/internal/lanebudget/lanebudget_test.go:370-399` | A new formula needs no edit of a protected test. |
| F22 | `TestFloorGoTestRunners_BuildTheirArgvFromTheBudgetedBuilders` pins that `runCoverPass` builds its argv with `coverTestArgs`. It does not pin the share value. | `go/internal/guards/gotest_budget_test.go:64-74` | The guard test stays green with any share. |

### 2.4 Why `cmd/evolve` takes about 20 minutes

| Id | Fact | Source | Implication |
|---|---|---|---|
| F23 | `go/cmd/evolve` is one package with 1,118 Go files: 812 test files and 306 production files. It has 137,948 test lines and 45,493 production lines. | `ls`, `wc -l` at `312d63550c` | Each change to the package tests the whole package. |
| F24 | The package has 4,696 top-level tests and 3,586 `t.Parallel()` calls. `serialTests` lists 965 tests that run one at a time. | `/usr/bin/grep` at `312d63550c`; `go/cmd/evolve/parallel_serial_tests_test.go`, checked by `go/cmd/evolve/parallel_default_test.go:19` | About 20% of the tests get no gain from more CPU. |
| F25 | The largest test files are `cmd_integration_mainstate_test.go` (784 lines), `cmd_wave_test.go` (778), `cmd_skills_publish_test.go` (743) and `cmd_closeout_unit_test.go` (700). The package limit is 20 minutes (`go/Makefile:124`, `go/internal/addedtests/budget.go:3`). | `wc -l` at `312d63550c` | No single file is the cause. The count of tests is the cause. |

### 2.5 Timeouts, waves and holds

| Id | Fact | Source | Implication |
|---|---|---|---|
| F26 | Batch 26 `cover-strict` failed: `cmd/evolve` ran 1,203.571 s at a 1-minute load of 95 to 98. | the incident record `docs/incidents/2026-12-04-local-batch-26-failed-because-console-builder-tests-loaded-the-host.md` on the branch `cl/console-incident-batch26-load`, line 30 | Host load alone pushes the package over the limit. |
| F27 | The composed re-check of cycle 2776 failed: "panic: test timed out after 20m0s", then `FAIL cmd/evolve 1201.189s`. The log has 0 `--- FAIL` lines and 0 races. One subtest ran at the alarm. | `runtime/.evolve/runs/cycle-2776/composed-gate-test.log`, lines 2628-2630 and 5491 | The red of 2776 was a timeout at 1 CPU (F18), not a failed test. |
| F28 | In wave 197 (width 5, `GOMAXPROCS` 2), 8 composed re-checks took 11,411.6 s, a mean of 1,426 s. All 8 were green. In wave 198, the shadows of 2783 and 2786 were green with 48.1 s and 45.2 s of CPU. | `wave197-10x-notes.md` reading 05; `notes198` reading 04 | 2 CPUs passed in wave 197. 1 CPU timed out in wave 198. |
| F29 | The lock wait share read 18.9% (reading 02) and 36.9% (reading 03), from the wave status. Reading 04 read 43.2% from the wave status. Reading 05 read 31.0% from the latency phases. | `notes198` readings 02 to 05 | Two instruments differ by 12 points at one time. The share also moves 18 points in one hour. |
| F30 | Reading 03 has 16 grants from 278.7 s to 1,299.4 s, 16,600.5 s in total. The queue at entry was 5 to 13. Build-floor had 8 grants (8,597.3 s) and acs-suite had 8 (8,003.2 s). | `r03/signals.ndjson` | A queue of 13 is more than 10 lanes. |
| F31 | From 10:38:23Z to 11:54:39Z (4,576 s), 18 HELD events cover 2,363.3 s: floors 1,745.4 s (38.1%) and ACS suites 618.0 s (13.5%). Seven gaps longer than 5 s add up to 2,213 s (48.4%). | `streams`; synthesis | Half of the busy time has no HELD event. |
| F32 | Each LONG_WAIT in a gap names a holder: pids 45508 (cycle 2780), 26777 (2779), 48182 (2782) and 99676 (2781). The lane pids are 26777 (2779), 26835 (2780) and 26802 (2781). | `streams` (`pid` and `holder_pid` fields) | 45508 and 99676 are not lane processes. 26777 is a lane hold with no HELD, which matches F10. |
| F33 | At 11:58Z the holder record named pid 84083, build-floor, cycle 2780. `ps` showed `evolve phase verify build --workspace .evolve/runs/cycle-2780` under the claude seat pid 80296. Pid 23996 ran the same command under `timeout 580` and waited in the queue. | `.repo.git/evolve-verify.lock`, `.repo.git/evolve-verify.queue`, `ps -o pid,ppid,etime,command`, 2026-12-04T11:58Z | A seat claim held the lock, and a second claim of the same seat waited. |
| F34 | The final panes of the builders show `evolve phase verify build` in cycles 2774, 2779, 2781 and 2782 (three runs in 2782). They show `acs suite --cycle 2777` in 2777. 10 of 15 workspaces (2774 to 2788) hold `builder-selfcheck-receipt.json`. | `runtime/.evolve/runs/cycle-N/build-*final-pane.txt`; `ls` of each workspace | Seat claims are common. A final pane shows only its last screen, so the counts are a floor. |
| F35 | The floor holds by package: `./cmd/evolve,./internal/signalcenter` 628.7 s (1 hold). `./internal/core` 233.4 s and 228.6 s: two holds of cycle 2780, the second in the `naming` step. `./internal/core` with two more packages 324.0 s. `./internal/cli/gccmd,./internal/gc` 227.7 s. `./internal/cli/gccmd` 96.2 s. Two small packages 5.8 s and 1.1 s. | `streams`, `BUILD_FLOOR_STEP_TIMED` and `HOST_VERIFY_LOCK_HELD` | `./internal/core` has 3 holds from 2 cycles. `./cmd/evolve` has 1. |
| F36 | The 10 ACS holds have a median of 33.1 s and a maximum of 222.6 s. | `streams`, source `acs-suite` | The ACS suite is a small part of the demand. |
| F37 | In wave 197 (holder share 6), 12 of 14 cover runs include `./cmd/evolve`, with 351.5 s to 525.1 s each. The other two took 0.2 s and 2.2 s. | `w197/cyc-*.jsonl`, `BUILD_FLOOR_STEP_TIMED` | The item mix and the load decide how much `cmd/evolve` costs the lock. |
| F38 | The ship window was busy 35.8% at reading 03 and 40.1% at reading 05. X was 1.766 at reading 03 (3 ships) and 2.079 at reading 05 (4 ships). Wave 197 gave 1.194. | `notes198` readings 03 and 05 | One ship moves X by about 0.5 at this n. |

### 2.6 Host load and CPU use

| Id | Fact | Source | Implication |
|---|---|---|---|
| F39 | `LOOP_ORCH_HOST_PRESSURE` read `load1` from 11.38 to 36.27 between 10:10Z and 12:20Z: a load per core from 0.81 to 2.59. The console saw 85 to 94 at 10:50Z to 11:01Z. | `r06/pool-signals.txt`; `notes198` reading 02 | The load changes by a factor of 3 inside one wave. |
| F40 | At 12:23Z, with no lock holder, `top` gave three 10-second samples of 4.7 to 5.1 busy CPUs. Go test binaries used 2.7 to 3.3. System processes used 1.1 to 1.3. Lane `evolve` processes used 0.1 to 0.6. All claude and agy seat processes together used 0.1 to 0.2. | `cpu1` (`top -l 4 -s 10 -o cpu`) | Ten seats in a wait use about 0.02 CPU each. |
| F41 | In the same samples, `top` showed 59.7% idle at a load of 14.29. | `cpu1` | On this host, the load average is not a pure CPU measure. |
| F42 | At 11:53Z, during an ACS hold, `ps` showed the go tools at about 3.5 CPUs (`gofmt` 176.6%, five `go` processes 148%, `link` 25.4%). A `core.test` from the worktree of 2780 used 193.9%, and the claude seats used 12.1%. | `r03/top.txt` (`ps %CPU`, a decayed average) | Unlocked go work of lanes takes 2.7 to 5.4 CPUs in bursts. |

### 2.7 The `cmd/evolve` footprint at admission

| Id | Fact | Source | Implication |
|---|---|---|---|
| F43 | At 10:10:16Z the pool held at 8 live lanes. It refused 5 todos with the footprint `cmd/evolve`, held by one todo in progress. Optimistic admissions then admitted 3 todos by 10:14:59Z. | `r06/pool-signals.txt`, `LOOP_ORCH_POOL_HELD`, `LOOP_ORCH_ADMISSION_OPTIMISTIC` | One `cmd/evolve` item blocked the start of 2 lanes. |
| F44 | At 12:03:53Z and 12:05:42Z, `LOOP_ORCH_POOL_IDLE` gave the cause `admission_refused` at 9 and then 8 live lanes. The same 5 todos were refused on the footprint `cmd/evolve`, held by one todo in progress. The slots were still idle at 12:21Z. | `r06/pool-signals.txt`; `notes198` reading 06 | 2 of 10 slots (20%) stayed idle for at least 16 minutes. |
| F45 | One refused todo is `split-cmd-evolve-wavecmd`, a move of the split plan. The pool made 0 file-grain admissions in the wave. | `r06/pool-signals.txt`; `notes198` reading 06 (`file_grain_admissions 0`) | A move of the split cannot run in a lane while another `cmd/evolve` item runs. |

### 2.8 What limits throughput

The queue never emptied from 10:38Z to 11:54Z (F30, F32), so the lock was busy for the whole span. For a busy single server, the ships per hour through it are the ships divided by the busy seconds. A cut of the hold seconds for each ship by a fraction r raises that ceiling by `1 ÷ (1 − r)`. This is synthesis from the utilization law.

Three results follow. First, a cut of the wait without a cut of the hold does not raise X. Second, while the lock is busy, idle lane slots (F44) cost no X, because more lanes only add to the queue. Third, half of the hold demand is invisible today (F31), so no wave can attribute the lock time until each claim emits its events.

### 2.9 The CPU budget

| Consumer | CPUs | Source |
|---|---|---|
| System processes | 1.1 to 1.3 | F40 |
| Ten LLM seats | 0.1 to 0.2 | F40, F42 |
| Lane `evolve` processes | 0.1 to 0.6 | F40 |
| Unlocked go work of lanes: compile, link, `gofmt`, seat tests and retakes | 2.7 to 5.4 | F40, F42 |
| The rest R, the sum of the four rows | 4.0 to 7.5 | synthesis |
| Composed re-check inside the ship window, after slice H | 6 | F20, slice H |
| Lock holder | 5 now, 8 after C | F17, approach C |

The old holder formula keeps 9 CPUs for 9 lanes in the queue. A lane in the queue uses about 0.02 CPU (F40). So most of that reserve goes to unlocked go work, which is not on the serial path. Section 4 sizes C on this table, not on the lane count.

Two limits apply to this table. It has two samples at two times, and a `ps` value is a decayed average. Component G5 records the CPU and the load of each hold, so wave 199 gives a series.

### 2.10 Wave 199

Wave 199 ran at 10 lanes with the changes H, G and S2. The brake A2 stopped it at 2 hours with 0 ships of 11 cycles. Rows F46 to F55 hold the measured facts. The raw files are outside the repository (section 9).

| Id | Fact | Source | Implication |
|---|---|---|---|
| F46 | Cover STEP time, not the hold: 7 cover steps with `./cmd/evolve` took 4,493.2 s (mean 642 s). One step (1,704.7 s, cycle 2803) is the retake run of 06:22:19Z (F56). It is not a hold. The other 6 steps took 2,788.6 s (mean 464.8 s). 4 steps without it took 84.0 s (mean 21.0 s). The ratio of the two means is 22. | `src-03` (`r07/floor.tsv`), step `cover`; `src-12` row 06:22:19; `notes199` reading 07 and the corrections of reading 08 | The scope of the floor sets the cost. The count of floors does not. The hold means are in F47. This row never gives a hold. |
| F47 | 25 HELD events add up to 5,450.6 s, with the 2 holds of cycle 2794 (6.1 s and 44.8 s) that `r07` misses. 10 holds of 300 s or more add up to 4,774.5 s (87.6%, mean 477.5 s, standard deviation 70.1 s). 15 holds under 300 s add up to 676.1 s (12.4%, mean 45.1 s). The 15 are 9 ACS suites (584.7 s, mean 65.0 s) and 6 light floors (91.3 s, mean 15.2 s). The 10 heavy holds are 6 gate floors, 3 seat claims and 1 before-close claim. Only the gate floors match a cover step (F59). | `src-11` (`h25.tsv`); `src-14`; synthesis: the class comes from `held_ms`, because HELD carries no package field | Heavy holds are 88% of the busy time. The hold means are 477.5 s (heavy), 45.1 s (all light) and 15.2 s (light floors). The ratio of heavy to light-floor holds is 31. Limit of the proxy: the before-close hold of cycle 2793 (457.9 s, `cpu_ms` 3,212) is an idle hold, not a test run. The proxy puts it in the heavy class. LS2 removes the proxy. |
| F48 | `cpu_ms ÷ held_ms` has a median of 1.535 over 25 holds, a maximum of 3.495 and a minimum of 0.007. The heavy holds give 1.56 and the light holds give 1.50 (ratio of sums). The holder share is 5. | `src-11`; `notes199` readings 05 and 06 (medians 1.35 and 1.53) | A hold is not CPU-bound. The premise of C (more CPU shortens the hold, section 4.2 C) is false for this mix. |
| F49 | The 41 WAIT rows of 07:05:58Z (`src-12`) add up to 39,505.5 s. The host lock has 38 rows and 38,645.8 s: 29 `acquired` (31,000.0 s) and 9 `abandoned` (all `before-close`, 7,645.9 s). The tier lock has 3 retake rows and 859.7 s: 1 `acquired` (259.7 s) and 2 `unserialized` (600.0 s) (F56). The `w.tsv` of `r07` has 39 rows and 35,906.8 s. It misses the 2 waits of cycle 2794 (3,598.7 s), and 35,906.8 + 3,598.7 is the status total of reading 07. The console counted 31,615 s in the first 2 hours, and this plan cannot rebuild that count. | `src-12`; `src-14`; `src-15` reading 07; `decisions` row 2026-12-05T07:05:32Z (`src-08`); `retro198` line 197 (`src-10`) | In 2 hours, wave 199 used more lock wait than all of wave 198 (24,457.4 s in 15.4 hours). This plan uses the host-lock total of 38,645.8 s as the base of its arithmetic. The status total of 39,505.5 s includes the tier-lock rows. |
| F50 | The 9 acquired ACS-suite claims waited 8,059.9 s (mean 895.5 s, maximum 2,430.4 s) to hold the lock for 584.7 s. The wait is 13.8 times the hold. | `src-11`, `src-12`, `src-14` | A light claim waits behind heavy holds: head-of-line blocking. |
| F51 | MEASURED wait of each class of the 29 acquired host-lock claims. The join is in `src-13`, and all 25 HELD events match. 10 heavy claims waited 11,284.9 s (mean 1,128.5 s). 15 light claims waited 15,823.0 s (mean 1,054.9 s). The 15 are 6 light floors (7,763.2 s, mean 1,293.9 s) and 9 ACS suites (8,059.9 s, mean 895.5 s). 4 claims with no HELD waited 3,892.0 s (mean 973.0 s). | `src-11`, `src-12`, `src-13`, `src-14` | All 29 claims waited 31,000.0 s (mean 1,069.0 s). The light claims waited 93% of the heavy mean (1,054.9 ÷ 1,128.5), as a first-in first-out queue predicts. They waited 23 times their hold (15,823.0 ÷ 676.1). The light claims are 41% of the host-lock wait (15,823.0 ÷ 38,645.8) and 12% of the hold. |
| F52 | The watcher fired the A2 BRAKE at 06:52:14Z (age 2 h, 0 of 11 shipped, 10 live). The first ship, cycle 2794, landed `85926b317c` at 07:00:50Z. Its ship scan ran about 25.6 min outside the window, and the window hold was about 6 s. X was about 0.48 ships/h at 07:05:58Z (wave 198: 0.911). | `brake/checkin.json` (`src-09`); `notes199` reading 07; `retro199` | The ship window did not limit the wave. The lock did. |
| F53 | The trigger was the data change S2 of the boundary of wave 199. It moved items from the `cmd/evolve` directory to files. With `fleet.orchestrator.file_cells` set to `["cmd/evolve"]`, they stopped conflicting at admission. The `decisions` row counts 15 items, and the S2 file lists 18 (14 name the directory `go/cmd/evolve/`). 5 cycles ran a floor with `./cmd/evolve` (2793, 2796, 2797, 2798 and 2803; `src-03`). 3 of them ran `cmd/evolve` test processes at the same time at reading 02 (2796, 2797 and 2798). | `decisions` row 2026-12-05T07:05:32Z; `src-03`; `src-15` readings 01 and 02; `s2-files-rewrite.tsv`; [admission cell plan](admission-cmd-evolve-cell-2026-11.md) D6 | Removing a throttle moved the queue to the lock, the most expensive place. Wave 198 admitted one `cmd/evolve` item at a time, behind the whole-package cell. The counts 14, 15 and 18 are not reconciled, and the trigger does not depend on them. Round 3 said "five at once". The data show 5 cycles with the floor and 3 at once. |
| F54 | The count of holds had an error. Readings 05 and 06 counted `abandoned` and `unserialized` WAIT events as holds with no HELD event. The truth is 29 acquired host-lock claims, 25 HELD events and 4 acquired claims with no HELD (3 seat, 1 gate). Reading 07 gave 28, 23 and 5, without cycle 2794. Its fifth claim was the retake of cycle 2803, which holds the tier lock. The G changes added no acquisition. | `src-15` readings 07 and 08; `decisions` row 2026-12-05T07:05:32Z; `src-14` | The plan of G2 (a HELD event for each claim) rested on a wrong count, and was stopped. |
| F55 | The 9 abandoned claims are before-close claims of the host lock that gave up in the queue (F33 shows a `timeout 580` on the seat claim). A claim that is abandoned does not appear in a hold count, but it costs lane time: 7,645.9 s. | `src-12`; `retro199` (`src-06`) | The abandoned wait is 19.8% of the host-lock wait (7,645.9 ÷ 38,645.8). |
| F56 | The retake claim (`build-floor-retake`) takes the tier lock, not the host lock. `acquireFloorRetakeLock` locks `ciparity.TierLockPath(root)` (`build_floor_retake.go:125`). It waits up to `floorRetakeLockWait` (5 minutes), then runs unserialized. But `emitFloorRetakeLockWait` (`:146-160`) emits `HOST_VERIFY_LOCK_WAIT` with the text "at the host verification lock" and no caller. So 3 retake rows (859.7 s) sit inside the status total of the host lock. FINDING: the signal names a resource that the claim does not take. | `go/internal/core/build_floor_retake.go:119-167`; `go/internal/ciparity/tierscope.go:13`, `:17-18`; `src-12` rows 06:22:19, 06:27:19, 06:39:10 | Round 3 treated the retake as a claim with a missing field. It is a claim with a wrong signal. Component RT1 fixes the signal. No reader may add a retake row to a share of the host lock. |
| F57 | Q10 is answered. The ship scan of cycle 2794 ran from 06:35:06Z to 07:00:44Z: 99 packages, 98 uncacheable, about 25.6 min, with 0 `HOST_VERIFY_LOCK` events. The window hold was 5.7 s (`SHIP_WINDOW_ACQUIRED` 07:00:44Z, `SHIP_WINDOW_RELEASED` 07:00:50Z). The scan runs `go test` with `lanebudget.Args` and `lanebudget.Env`, the lane share, and takes no host lock. | `src-17` (`SHIP_SCAN_SHADOW_TALLY`, `SHIP_WINDOW_ACQUIRED`); `src-16` (decision row 2026-12-05T07:26:47Z); `go/internal/phases/ship/repocontract.go:171-175`, `:250-252` | B1 does not depend on the answer for correctness. The scan is a third `cmd/evolve` run with no queue, beside the two holders. It belongs in the load bound (section 4.5, B1 load). |
| F58 | Reading 08 gives the first measure of the composed re-check after slice H. Cycle 2801 took 838.1 s (13.97 min) at a host load of 17 to 18, with `GOMAXPROCS` 6 in the 4 gate logs. The CPU time was 2,323.7 s, so the mean use was 2.77 CPUs. Wave 198 gave 36.7 to 45.3 min under load and 22.7 min on a quiet host. | `src-15` reading 08 | H works on duration. 838.1 s is 62% of the quiet figure (13.97 ÷ 22.7) and 31% to 38% of the loaded figures. Reading 08 gives 38% against the quiet figure, and that is an error of its text. Part of the gain may come from a smaller change (HYPOTHESIS). The re-check used 2.77 of 6 CPUs, so it is not CPU-bound. The load bound of B1 uses 6 for the re-check as an upper value. |
| F59 | The proxy (`held_ms` of 300 s or more) and the package rule agree on wave 199. All 6 heavy gate holds end when a cover step with `./cmd/evolve` ends. The 5 light gate holds are cover steps without it, or the light floor of cycle 2794. No hold lies between 105.2 s and 394.7 s, but the two do not agree on wave 198. F35 gives 5 floor holds of 200 s or more: `./cmd/evolve,./internal/signalcenter` 628.7 s, `./internal/core` 233.4 s, 228.6 s and 324.0 s, and `./internal/cli/gccmd,./internal/gc` 227.7 s. The proxy of 300 s puts 3 of them in the light class, and the list `["./cmd/evolve"]` puts 4 of them there. | `src-03`; `src-11`; F35 (wave 198 streams) | A list of one package is not enough outside wave 199. D13 defines the classifier. Section 4.5 shows it on both waves. |
| F60 | The lock was busy 79.5% of the window (5,450.6 s of 6,857 s, from 05:11:41Z to 07:05:58Z). The heavy part is 69.6% and the light part is 9.9%. The lock was idle for 1,406.4 s (20.5%) while 8 to 11 claims waited. The 4 claims with no HELD event add unmeasured hold time. The gaps between a release and the next grant add more. This plan does not split the two (HYPOTHESIS: the unmeasured holds explain most of the idle time). | `src-11`, `src-12`; `src-15` readings 04 to 07 | The busy share is a floor, not the true share. The queue model of section 4.5 is an open queue. The system has 10 lanes, so it is a closed queue (the queue held 8 to 11 claims). An open model can overstate the wait of every design (HYPOTHESIS). Read each after-state wait of section 4.5 as an upper bound. |

*Implication of F46 to F51:* the hold demand was not the cost. The order of the queue was. A 15 s light-floor claim waited 1,294 s behind claims of 477 s (the mean of the 10 heavy holds). All 15 light claims waited 15,823.0 s. Section 4.5 designs a lock by scope that removes this order effect.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| No package timeout at 20 minutes | `FAIL` at 1,199 s or more in floors, ACS suites, composed re-checks and batches | 0 for each wave |
| Each hold is visible | share of the busy span that HELD events cover | 51.6% now; 95% or more after wave 199 |
| Fewer lock seconds for each ship | all-class lock wait share at width 10 (section 8) | wave 200 (P0): 15% or less, the level of wave 198 (11.08%). Wave 201 (B1): the bars of section 8.4. (The round 2 target of a 10% cut belonged to C, which is on hold.) |
| More ships at 10 lanes | X | above the wave 199 value |

Non-goals:

- The ship window hold. The [ship-window plan](ship-window-verify-outside-2026-12.md) owns it. Slice H changes only the CPU share of the re-check inside it.
- The 20-minute limit. A higher limit hides the cause and keeps the hold long.
- The disk rate of 23.4 GiB per hour. The boundary `gc` owns it.
- The schedule of the console builders. The operator rule "TEST SLOTS" owns it until approach E lands.

## 4. Candidate designs

### 4.1 The defect fix before any lever: slice H

H is not a candidate. It is a defect fix that comes first, as its own change and its own incident record.

| Item | Content |
|---|---|
| Defect | The composed re-check runs at the lane share, 1 CPU at width 10, with `-race` and no `-p` (F18, F19). Cycle 2776 timed out at 1,201.189 s with 0 failed tests (F27). Wave 197 passed at 2 CPUs (F28). |
| Fix | The composed re-check takes the batch share, 6 at 14 CPUs (F20). It calls the one resolver of the batch share, `(*consoleTokens).procs` (`cmd_integration_procs.go:43-50`, component C0). The composed log records `GOMAXPROCS` and the CPU time of each gate (`processCPU`, `cmd_composition_wiring.go:174`). |
| Why the batch share | The boundary batch runs the same make tiers on a composed tree, at the boundary, not in the wave. So it never competes with a composed re-check, which runs in the wave inside the ship window. Two other users take the same share: the loop batch gate (`cmd_loop_driver.go:170`) and the console wave suite (`cmd_wave_suite.go:35`). This plan does not show if they run beside a re-check. G5 and the H pass test show it in wave 199. |
| Surface | `go/cmd/evolve/cmd_composition_wiring.go` and `go/cmd/evolve/cmd_integration_procs.go` (not protected). An incident record under `docs/incidents/`. |
| Risk | Low. The re-check takes 6 CPUs during about 26% of the wave. That is 40.1% window busy (F38) × 63.9%. The 63.9% is the re-check share of a recovery hold in wave 197 (`wave197-10x-notes.md` reading 05). The product is synthesis. |
| Test plan | Red first: a composed `test` gate at width 10 runs with `GOMAXPROCS=6`. It runs with `GOMAXPROCS=1` now. A second test reads `GOMAXPROCS` in the gate log. |
| Pass test (wave 199) | 0 composed `test` gate timeouts at 1,199 s or more. The log shows `GOMAXPROCS=6` at width 10. The median `recheck_ms` of re-checks that include `./cmd/evolve` is 1,000 s or less (wave 197 mean: 1,426 s at 2 CPUs). |

H changes the time of each re-check that runs. T2a decides how many re-checks run. So the two do not share a metric in wave 199 (Q1).

### 4.2 The approaches

Eight approaches follow. A to E come from the brief. F and G come from facts F10, F11 and F31 to F34.

#### A. Shard the `cmd/evolve` tests

| Item | Content |
|---|---|
| Mechanism | A1: continue the [split plan](split-cmd-evolve-2026-11.md), so that a floor tests only its verb group. A2: the floor selects the tests of `cmd/evolve` by changed file, like the repo-contract selection. |
| Cost 1, the lock | With the wave 198 mix, `cmd/evolve` is about 26% of the busy span (F32, F35). That is 628.7 s of gate hold and about 549 s of seat hold in cycle 2781. With the wave 197 mix, 12 of 14 floors include it (F37). |
| Cost 2, admission | One `cmd/evolve` item in progress refused 5 todos twice, and 2 of 10 slots stayed idle (F43, F44). The split item itself was refused (F45). |
| Lock wait share | HYPOTHESIS. An 80% cut of the `cmd/evolve` part gives r ≈ 0.21 at the wave 198 mix: about 29%. At the wave 197 mix, r is up to 0.7: below 15%. |
| X | HYPOTHESIS. +25% at the wave 198 mix. Up to 3 times the lock ceiling at the wave 197 mix. The admission gain adds only after the lock stops the queue (section 2.8). |
| Surface | A1: many files of `go/cmd/evolve` move. The protected ones include `cmd_integration_batch.go`, `dispatch_gate.go`, `request_channel.go`, `handoff_judge.go`, `cmd_landing.go` and `held_audit_wiring.go` (PROTECTED). A2: `go/internal/testselect/` (PROTECTED) and `build_floor_reviewer.go` (PROTECTED). |
| Risk | A1: many boundaries, and each move needs a boundary with no lane in the package. Each move also changes the floor time of `cmd/evolve`. A2: a red outside the selection moves to the composed re-check and the batch, which run in serial resources. |
| Test plan | A1: the red test of each move in the split plan, section 7. A2: a selection shadow that compares the selected set with the full package on each floor. |
| Wave 200 measure | Not the wave 200 change. A1 starts as a boundary track after wave 200 (D5). Its measures are the hold of floors with `./cmd/evolve`, and the count of `admission_refused` events on the footprint `cmd/evolve`. |

#### B. Lock by scope

| Item | Content |
|---|---|
| Mechanism | Tokens for each package or tier replace the one lock. Claims with no common package run together within a CPU budget. |
| Lock wait share | HYPOTHESIS. 15% to 25%: two or three holders serve the queue at once. |
| X | HYPOTHESIS. −10% to +30%. The serial holders already take most of the CPU budget (section 2.9), so each extra holder slows the others. |
| Surface | `go/internal/verifylock/` (not protected). The call sites `build_floor_reviewer.go:358-363` (PROTECTED) and `acssuite.go:172-184` (PROTECTED). The protected rationale of the floor names "a first-come first-served queue". |
| Risk | High. More timeouts at load (F26, F27). The lock protects CPU, not packages (`verifylock.go:1`), so the scope adds nothing that a CPU budget does not give. |
| Test plan | Two claims with no common package hold at once. Two claims with a common package do not. A claim above the budget waits. |
| Wave 200 measure | Not chosen. |

#### C. Size the holder share to the CPU budget

| Item | Content |
|---|---|
| Mechanism | The holder share becomes `max(old share, CPUs − batch share)`, through the seam below. At 14 CPUs, that is 8 at widths 2 to 10, and 14 at width 1. The two serial holders then take 8 + 6 = 14 CPUs together (section 2.9). |
| Resolver | One function resolves the batch share for H, C and the batch: `(*consoleTokens).procs` in package `main` (`go/cmd/evolve/cmd_integration_procs.go:43-50`). It is the resolver that exists. It reads `cpu_token_pool` and `cpu_token_console` from the policy, then calls `lanebudget.Pool` and `lanebudget.ConsoleShare`. |
| Seam | `lanebudget` cannot import `policy`, because `policy` depends on `lanebudget` (architecture review, round 2). So `dispatch` (`go/cmd/evolve/main.go:8`) injects the resolver once, through a new `lanebudget.SetBatchShareSource(func() int)`. `Holder()` calls the source once in each process. It passes the result to a new `lanebudget.HolderProcsFor(cpus, width, batchShare)`. Each process that runs a floor or an ACS suite is an `evolve` process: the lane, the seat CLI and the console. |
| Seam rules | `HolderProcsFor` returns 0 when the width is below 1, as for the console today. It returns `HolderProcs(cpus, width)` when the batch share is below 1, that is, when no source is set. Else it returns `max(HolderProcs(cpus, width), cpus − batchShare)`. `HolderProcs(cpus, width)` keeps its signature, because the protected test `suite_holder_budget_test.go:65` calls it. |
| CPU sum | MEASURED rest, synthesis sum. When no composed re-check runs (about 74% of the time), the sum is 8 + R = 12.0 to 15.5 on 14. When both serial holders run, it is 8 + 6 + R = 18.0 to 21.5 on 14. Today it is 5 + R, or 5 + 1 + R with the 1-CPU re-check. |
| Why oversubscribe | The rest is parallel work off the serial path (section 2.8). A slower compile costs one lane. A slower holder costs each claim in the queue, which held 5 to 13 claims (F30). macOS shares CPU by runnable thread, so the holder gets more CPU with more threads. This model is a HYPOTHESIS, and G5 measures it. |
| Why 8 and not 12 | 12 leaves 2 CPUs for the rest and for the re-check together, and the rest alone uses 4.0 to 7.5 (F40, F42). 8 keeps the serial pair within the 14 CPUs, so a re-check never competes with a holder that takes the whole host. |
| Pass shapes | A pass of one large package (`./cmd/evolve`, `./internal/core`) runs up to 8 test threads. A pass of n packages runs up to `min(8, n)` binaries with `GOMAXPROCS=8` each, as today with 5. The model of this plan applies to the first shape only. The second shape is a known limit (Q5). |
| Lock wait share | HYPOTHESIS. Method: the new hold ÷ the old hold = `s + (1 − s) ÷ k`. The serial part s is about 0.2 (F24, by test count). The CPU ratio k is 1.3 under load and 1.6 on an idle host, so the hold falls by 18% to 30%. Floor-class holds are about 80% of the busy span (F31, F13), so r ≈ 0.15 to 0.24. The share falls by the same fraction. |
| X | HYPOTHESIS. +17% to +31% while the lock binds (`1 ÷ (1 − r)`). |
| Surface | `go/internal/lanebudget/lanebudget.go:74-89` and its test, `go/cmd/evolve/main.go:8` and `go/cmd/evolve/cmd_integration_procs.go:43-50` (not protected). The two protected calls stay as they are: `build_floor_reviewer.go:363` and `acssuite.go:183` (PROTECTED) call `ShareFor(true)`, which calls `Holder()`. A test binary of `core` or `acssuite` sets no source, so the protected tests keep their values (F21, F22). C3 adds `lanebudget.go` to the protected surface (PROTECTED manifest). |
| Risk | Medium. The rest runs slower. More `-parallel` can show flaky tests. A first pass gets the new share, but a retake keeps 1 CPU (F8). |
| Test plan | C0 pins the resolver once. C1 pins `HolderProcsFor` with the share as an argument, and the `dispatch` source. C2 pins the floor argv. Section 6 gives the values. |
| Wave 200 measure | Section 8: CPU for each hold second and hold for each package in one load band, all-class wait share, X. |

#### D. Cap the lanes for each lock

| Item | Content |
|---|---|
| Mechanism | An admission stops a lane before verify when the queue holds more claims than the lock serves in a set time. |
| Lock wait share | Synthesis. The share falls toward 0 by design, but the same time moves to the admission wait. |
| X | No change. The lock stays busy, so the ships per hour stay `1 ÷ (hold seconds for each ship)` (section 2.8). |
| Surface | `go/internal/orchestrator/` (not protected, but its `guard_test.go` is PROTECTED) and a new `fleet` key in `.evolve/policy.json` (PROTECTED). |
| Risk | Low for the code. The real risk is a false signal: the lock metric improves and X does not. |
| Test plan | A lane does not enter verify while the queue is above the cap. The lane enters when a slot frees. |
| Wave 200 measure | Not chosen. |

#### E. Host-wide test admission

| Item | Content |
|---|---|
| Mechanism | The proposal of the batch 26 incident. One owner gives CPU tokens from one pool to each go test run on the host: gates, re-checks, the batch, the console and the seats. Serial holders get their tokens first. |
| Lock wait share | HYPOTHESIS. 15% to 25% after all slices. The owner can give a holder the whole budget when the ship window is idle, which a static C cannot do. |
| X | HYPOTHESIS. 2.2 to 3.0 ships per hour. The timeouts of F26 and F27 stop when the load stays at or below the pool. |
| Surface | Large. `go/internal/verifylock/` and `go/internal/lanebudget/` (not protected). `go/cmd/evolve/cmd_integration_procs.go`, `cmd_wave_suite.go` and `cmd_composition_wiring.go` (not protected). `go/internal/acssuite/` (PROTECTED), `build_floor_reviewer.go` (PROTECTED), new keys in `.evolve/policy.json` (PROTECTED), and a `go` shim on the seat path near `go/internal/bridge/sandbox_paths.go` (PROTECTED). |
| Risk | Medium. Four or more slices. A raw `go test` of a seat stays outside the admission until the shim lands. |
| Test plan | Each slice gets four red tests. A claim above the pool waits. A gate claim blocks new small claims. A dead holder frees its tokens. A batch or a gate never runs when the load is above the pool. |
| Wave 200 measure | Not ready. C gives the CPU result that sizes its tokens. |

#### F. One floor run for each tree

| Item | Content |
|---|---|
| Mechanism | Two slices stop the repeat of a floor on a tree that a floor already judged. F-a1: a seat claim on a tree that its receipt already judged prints the stored result and runs no floor. F-a2: the handoff floor uses a green before-close result on the same tree, base and binary. |
| Trust | F-a1 is advisory, because the gate still runs. F-a2 keeps the result in the memory of the lane process, which runs both floors (F10). No file that a seat can write causes a skip. |
| Lock wait share | HYPOTHESIS. 48.4% of the busy span has no HELD event (F31). If F removes half of it, r ≈ 0.24: about 28%. |
| X | HYPOTHESIS. About +30%. F also cuts CPU demand, unlike C. |
| Surface | F-a1: `go/internal/cli/phasecmd/build_selfcheck.go` and `go/internal/core/builder_selfcheck_receipt.go` (not protected). F-a2: the floor skip in `build_floor_reviewer.go` or `build_handoff_floor.go` (PROTECTED). The builder persona `agents/evolve-builder.md` (PROTECTED) tells the seat to run the self-check. |
| Risk | Medium. If F-a1 hides a flaky red, the seat sees a stale result. F-a2 must compare the tree, the base and the binary. |
| Test plan | A seat claim on a judged tree runs no floor. A changed tree runs it. A green before-close result on tree T lets the handoff floor skip its cover pass on T. A change of T, of the base or of the binary forces a full run. |
| Wave 200 measure | The alternative wave 200 change under the switch rule of section 4.4. |

#### G. Make each claim visible

| Item | Content |
|---|---|
| Mechanism | Each claim emits WAIT and HELD with its caller class: gate, before-close, seat or console. HELD carries the share, the CPU time and the load of the hold. The readers report the gate-class wait and the all-class wait. |
| Lock wait share | No change, by design. The instrument becomes complete. |
| X | No change, by design. |
| Surface | `go/internal/core/builder_selfcheck.go:66`, `go/internal/cli/phasecmd/build_selfcheck.go`, `go/cmd/evolve/cmd_acs.go`, `go/internal/verifylock/` and `go/internal/signalcenter/registry.go` (not protected). G4 sets `Tokens` at `build_floor_reviewer.go:358` and `acssuite.go:174` (two PROTECTED lines). |
| Risk | Low. Seat events in the cycle stream can enter the latency layers by mistake. The caller field separates them. |
| Test plan | Section 6, G1 to G6. |
| Wave 200 measure | Not a lever. Wave 199 uses G as the baseline instrument. |

### 4.3 Scores

Each criterion scores 1 (bad) to 5 (good). The gain counts two times, because X is the goal. The one-wave measure counts, because the operator rule allows one measured change in each wave. Protected scores 5 when no protected file changes and no gate behavior changes.

| Approach | Gain (×2) | Evidence | Small size | Low risk | Protected | One-wave measure | Total |
|---|---|---|---|---|---|---|---|
| A1 split | 5 | 4 | 1 | 3 | 2 | 2 | 22 |
| A2 select | 4 | 3 | 2 | 1 | 1 | 3 | 18 |
| B scope | 2 | 2 | 3 | 2 | 2 | 3 | 16 |
| C budget share | 2 | 3 | 5 | 3 | 3 | 4 | 22 |
| D cap | 1 | 4 | 3 | 4 | 2 | 4 | 19 |
| E admission | 5 | 3 | 1 | 3 | 1 | 2 | 20 |
| F one run | 4 | 3 | 3 | 3 | 2 | 3 | 22 |
| G visible | 0 | 5 | 4 | 5 | 3 | 5 | prerequisite |

The table shows the raw gain, and the total counts it two times. A1 gained one point from round 1 for its admission cost (F43 to F45). C lost one point of gain, because the measured budget allows 8, not 12.

### 4.4 The lever of wave 200: C is not landed (revised in round 3)

**Round 2 text (superseded).** A1, C and F tied at 22. The tie went to C: one formula in a file that is not protected, and one wave can measure it. A switch rule chose between C and F-a1 from the G data of wave 199. F-a1 replaced C when two inputs held:

- seat and before-close claims were 40% or more of the busy span;
- repeat claims on a judged tree were 15% or more.

**What wave 199 shows.**

- The premise of C is that a hold is CPU-bound, so more CPU shortens it. The holds used a median of 1.535 CPUs against a share of 5 (F48). The heavy holds used 1.56 and the light holds used 1.48. So a share of 8 adds CPUs that the hold does not use. The estimate of C in section 4.2 (a hold cut of 18% to 30%) has no base.
- The switch rule had two outcomes, C and F-a1. It did not foresee the scope of the floor as the cost driver. A floor with `./cmd/evolve` held the lock 31 times longer than a light floor (477.5 s against 15.2 s, F47). The rule has no outcome for this cause.
- The rule inputs did not settle. Reading 07 gave (a) 46.8% (met) and (b) 8.5% (not met). Both outcomes of the rule fail to explain F46 and F50.

The operator decided on 2026-12-05 at 07:11:25Z (auto-approved after 5 minutes). C does not land at the boundary of wave 200 (D9). Wave 200 runs with the `cmd/evolve` file cell off (P0): `cmd/evolve` leaves `fleet.orchestrator.file_cells`, and 10 lanes stay. This is the admission regime of wave 198. The lever of wave 201 is lock by scope (D10).

Wave 200 has one measured change, P0. It is a clean measurement of the trigger. If the lock wait share falls to the level of wave 198 (11.08%), the trigger is confirmed. The wave also gives the baseline for the lever of wave 201, and the class fields of LS2 give the split by scope.

**The admission regime of wave 201 (D16).** P0 stays on at wave 201: `cmd/evolve` stays out of `fleet.orchestrator.file_cells`. The reason is the rule of one measured change for each wave. If the file cell returned at wave 201, the wave changes two things: the admission and the lock. The light wait and X cannot be assigned to B1. Two cases follow, and the plan states what each one shows.

| Case at wave 201 | What the test shows |
|---|---|
| P0 stays on, B1 lands | The change is B1 alone. The baseline is wave 200 at the same admission. The light wait bar reads B1 only. |
| The file cell returns with B1 | Not tested in wave 201. It is a later wave (wave 202) with B1 already measured. The question is then if the heavy queue alone serves the 5 cycles with `cmd/evolve` of wave 199. The heavy holds were 69.6% of the window then (F60), and the heavy waits stay long in a first-in first-out heavy queue (F51). HYPOTHESIS: the heavy queue stays near saturation, and the file cell stays off. |

With P0 on, the heavy demand falls to the wave 198 regime. The light wait may then pass the bar of 60 s with no B1. So wave 201 has an exit (section 8.4). B1 lands only if the light claims of wave 200 waited more than 60 s at the median. If not, the light queue has no head-of-line problem in the P0 regime, and the lever of wave 201 is A1.

**What changes our mind.** C returns to the list only when a later measurement shows a hold that uses 60% or more of its share. Then more CPU can shorten it.

### 4.5 Lock by scope, round 3

The approach B of section 4.2 had one mechanism: one token for each package. Round 2 rejected it (D7) because it added holders on a full CPU budget. Wave 199 changes two inputs. Holds use 1.5 CPUs of 5 (F48). The cost sits in the order of one queue (F50, F51). So B gets four designs now, which differ in mechanism.

**The arithmetic.** All after-state numbers are HYPOTHESES. Each design names its method. Round 4 rebuilt every input from `src-11` and `src-12` (F47 to F51, F60).

- The heavy hold demand is 4,774.5 s in 10 holds (mean 477.5 s). The light demand is 676.1 s in 15 holds (mean 45.1 s, coefficient of variation squared 0.586). Both come from F47.
- The reading window is 05:11:41Z to 07:05:58Z, 6,857 s. The utilization of the one lock is 5,450.6 ÷ 6,857 = 79.5%. The heavy part is 69.6%. The light part is 9.9% (F60).
- The mean waits are MEASURED for each class (F51). Heavy 1,128.5 s. Light 1,054.9 s (ACS suites 895.5 s, light floors 1,293.9 s). No HELD 973.0 s.
- The after-state totals start from the host-lock wait of 38,645.8 s (F49). The 3 retake rows (859.7 s) belong to the tier lock and stay outside every total.
- A light change leaves the 9 abandoned claims (7,645.9 s) as they are, or lowers them by the heavy factor below.
- The 4 acquired claims with no HELD (3,892.0 s) count as heavy. This is an assumption. If they are light, the light cut is larger.
- The heavy factor is the change of the heavy wait when the light holds leave the queue. In an open first-in first-out queue the wait scales with 1 ÷ (1 − ρ). The factor is (1 − 0.795) ÷ (1 − 0.696) = 0.68. The heavy wait falls to 68% at best, and stays the same at worst.

#### B1. Two queues by floor weight

| Item | Content |
|---|---|
| Mechanism | A second lock file `evolve-verify-light.lock` with its own queue folder. The claim has a class. The zero value is the default class, and it takes the old lock `evolve-verify.lock`. So a claim that nobody classed runs in one queue, as today. One heavy holder and one light holder can hold at the same time. |
| Mechanism, mode | The policy key `verify_lock.mode` is `single` or `scoped`, and an absent key reads as `single` (D15). The light class is explicit, and only `ClassFor` returns it. |
| Mechanism, light class | `ClassFor` returns light when the classifier of D13 puts the floor in the light class, and the class is a label in every mode (LS2). Only the lock that a claim takes depends on the mode. In the `scoped` mode a light claim takes the light lock. In the `single` mode every claim takes the one default lock and keeps its label. Each ACS suite is light. The revert of the operator is the explicit value `single`. |
| What changes in `verifylock` | `verifylock` gets `Class` (zero value: default), `ClassFor(pkgs, rule)`, a `Class` field in `Claim`, `LockPathFor(root, class)` and `LockPaths(root)`, which lists the lock file of each class. The observer carries `class` and `packages` in WAIT and HELD. `verifylock` computes the class from the packages that the claim passes. |
| What changes in the claims | The floor claim at `build_floor_reviewer.go:358` passes `plan.pkgs` and the source. The ACS claim at `acssuite.go:172` passes its source. The seat paths `evolve phase verify build` and `evolve acs suite` run the same floor and the same suite, so they take the same class without a change (F9, F11). The rule reaches `verifylock` through one source that `dispatch` sets once (section 6, LS3). A process with no source reads the rule as `single`. |
| Wait arithmetic, light | A light claim waits only for the light queue. The Pollaczek-Khinchine mean wait is ρ·E[S]·(1 + cv²) ÷ (2·(1 − ρ)). With ρ = 0.099, E[S] = 45.1 s and cv² = 0.586 (F47) it gives about 4.5 s. Arrivals come in bursts, so the bar is 60 s. The 15 light claims drop from a MEASURED mean of 1,054.9 s (F51) to 60 s or less. The light total falls from 15,823.0 s to 900 s or less, a cut of 14,900 s or more (38.6% of the host-lock wait). |
| Wait arithmetic, round 3 | Round 3 gave a cut of 12,000 s. It used a mean wait that nobody measured. The measured light wait replaces it. |
| Wait arithmetic, heavy | The heavy claims lose the light holds in front of them. Their utilization falls from 79.5% to 69.6%. A first-in first-out wait scales with 1 ÷ (1 − ρ). The factor is 0.68 (section 4.5, the arithmetic). The 14 heavy and no-HELD claims waited 15,176.8 s. After B1 they wait 10,250 s to 15,177 s. |
| Wait arithmetic, parts | Light 900 s or less. Heavy and no-HELD 10,250 s to 15,177 s. Abandoned 5,170 s to 7,646 s. |
| Wait arithmetic, total | The total is 16,300 s to 23,723 s. The base is 38,645.8 s. The cut is 38.6% to 57.8%. The method is the factor of 0.68 for the low end and no change for the high end. |
| X | The lock ceiling is the ships divided by the busy seconds of the heavy lock. It rises by 1 ÷ (1 − 0.124) = 1.14 while the heavy lock binds (the light holds are 12.4% of the busy time, F47). HYPOTHESIS: +14%. Round 3 gave +13% to +30%, and the upper end had no method, so round 4 drops it. The saved light wait (about 1,000 s for each claim) adds to X only if the lock stops binding. This plan does not estimate that case. |
| Risk, load | At most 2 holders at once. One rule sets their shares (D14, LS2b). The two shares add up to today's holder share H, which is 5 at width 10. The holder of the default lock takes 3 and the light holder takes 2 (D14). So the sum of the shares of the lock does not rise (section 4.5, "The CPU bound of B1"). The [incident of 2026-11-14](../incidents/2026-11-14-composed-gates-loaded-the-host-to-75-at-four-lanes.md) shows a load of 50 to 75 with unbounded gates. |
| Risk, tests | A heavy hold has `./cmd/evolve` and a light hold has not. So the heavy packages are disjoint from the packages of a light hold. The test interference is the one that unlocked seat runs already give. |
| Risk, sandbox | A sandbox that does not grant the light lock makes a seat claim `unserialized`. The grant lands at the wave 200 boundary, before any claim can take the light path (section 6, order). |
| Protected files | The minimum is 4 files and 8 edit sites (section 6, "The protected edits"). `build_floor_reviewer.go`: `:358` (the acquire), `:363` (the share) and `:492` (`recordUnserializedFloor`). `acssuite.go`: `:172`, `:181-183` and `:187` (`recordUnserializedSuite`). `go/internal/bridge/sandbox_paths.go:78-79` (the grant becomes a loop over `LockPaths`). `.evolve/policy.json` (the key `verify_lock.mode`, one operator edit at wave 201). |
| Protected, LS6 dropped | Round 3 added a fragment of `integrity_surface.go` (LS6). Round 4 drops it. `verifylock` is not protected today, so a lane can already change the lock. The class adds no new power. The protected rationale of the floor (`integrity_surface.go:110`: "a first-come first-served queue ... never an unserialized run") stays true for each queue. |
| Test plan, classes | `ClassFor` of a floor with `./cmd/evolve` is the default class in the `scoped` mode (a heavy floor). `ClassFor` of `./internal/bridge` is light. The zero `Class` takes the old lock path. The `single` mode and an absent mode put every claim on the default lock, and each claim keeps its class label. An empty list and an empty record give the default class, not light. |
| Test plan, locks | Two claims of different classes hold at once. Two claims of one class do not. A light claim behind a heavy holder gets its grant at once. A seat sandbox grants every path of `LockPaths`. |

#### B2. Light floors take no host lock

| Item | Content |
|---|---|
| Mechanism | A light floor and an ACS suite run at the lane share and take no lock. Only a heavy floor takes the lock. |
| What changes | The claim in `acssuite.go:172-184` and the light branch of `build_floor_reviewer.go:358-363` call no `Acquire`. |
| Wait arithmetic | Light wait is 0. The after-state matches B1 with the light total at 0: 15,420 s to 22,823 s, a cut of 41% to 60%. The method is the one of B1 with the light part at 0 instead of 900 s. |
| X | The same as B1 (+14%), because the heavy lock sets the ceiling. |
| Risk | High. At width 10, up to 10 light runs can start at once. Each takes the lane share of 1 CPU, on top of the heavy holder (5) and R. That is 19.0 to 22.5 CPUs of share on 14. The load of 50 to 75 of the incident of 2026-11-14 came from this class of change. The protected rationale names "never an unserialized run" (`integrity_surface.go:110`), so B2 reverses a written guarantee. |
| Protected files | The same call sites as B1, and a change of the rationale text at `integrity_surface.go:110`. |
| Test plan | A light claim runs with no lock file. The test cannot show the host load. Only a wave can. |

#### B3. A lock of tokens, sized by the CPU of each hold

| Item | Content |
|---|---|
| Mechanism | Approach E in small form. The lock holds a token budget. A claim asks for tokens. The grant goes to the head of the queue when its tokens fit. The size of a claim comes from the measured use: 2 tokens for each hold (F48: median 1.535 CPUs, maximum 3.5). A budget of 6 tokens serves 3 holds at once. |
| What changes | `verifylock` loses the single `flock`. It needs a slot table with a lock around it, a holder record for each slot, and a recovery of the slots of dead holders. The holder share formula changes, because 3 holders of 5 are 15 CPUs. This binds B3 to the question of C. |
| Wait arithmetic | With 3 servers, the heavy utilization for each server is 69.6% ÷ 3 = 23%. The heavy wait falls to a few seconds by the P-K formula. The after-state has the abandoned claims (7,646 s) and a few hundred seconds for the other claims. That is about 8,200 s, a cut of about 79% of 38,645.8 s. The abandoned claims fall with the queue too, so this is an upper bound of the after-state. |
| X | The ceiling rises by up to 3. This holds only if 3 heavy holds do not slow each other. Reading 02 of `notes199` saw 3 lanes in `cmd/evolve` test runs at a load of 26 to 30, with one process at 315% CPU. So the ceiling gain is a HYPOTHESIS with a known counter-signal. |
| Risk | High. A new lock protocol is a new failure class: a stuck slot, a double grant. Three `cmd/evolve` runs at once repeat the load of reading 02. |
| Protected files | The call sites of B1, the file `lanebudget.go` (C3 of section 6), and `integrity_surface.go` for two new fragments. |
| Test plan | A claim above the budget waits. A dead holder frees its tokens. Three claims of 2 tokens hold at once with a budget of 6. |

#### B4. Shortest job first in one queue

| Item | Content |
|---|---|
| Mechanism | One lock, one holder. The queue serves the claims of the light class before the claims of the heavy class. A claim that has waited 15 minutes (`DefaultLongWaitAfter`) goes back to its place in the order of arrival. |
| What changes | The name of a ticket in `queue.go` carries the class, and the sort puts the light tickets first. The callers pass the class, as in B1. No second lock file and no sandbox change. |
| Wait arithmetic, light | A light claim still waits for the heavy holder in progress. The mean residual of a heavy hold is E[S_h²] ÷ (2·E[S_h]), about 244 s. The 10 heavy holds have a mean of 477.5 s and a standard deviation of 70.1 s. The heavy holder is in progress 69.6% of the time. So the light wait is 0.696 × 244 s = about 170 s, plus the light queue (about 5 s). The 15 light claims drop from a mean of 1,054.9 s (MEASURED, F51) to about 175 s: a cut of about 13,200 s. |
| Wait arithmetic, total | The heavy claims wait up to 10% more (HYPOTHESIS: the light claims go first, so each heavy claim waits for them). The after-state is 25,450 s to 26,970 s, a cut of 30% to 34% of 38,645.8 s. The abandoned claims stay at 7,646 s. |
| X | No change: one holder serves all claims, so the ceiling stays. |
| Risk | Low for the host: one holder, as today. Starvation of a heavy claim by a stream of light claims. The 15-minute rule bounds it. |
| Protected files | The two acquire call sites (`build_floor_reviewer.go:358`, `acssuite.go:172`) and the policy key. No `sandbox_paths.go` change, no second lock path to record (`:492` and `:187` stay), and no share change. 3 edit sites in 3 files, against 8 sites in 4 files for B1. |
| Test plan | A light ticket that arrives after a heavy ticket gets the grant first. A heavy ticket that has waited 15 minutes goes first. |

#### The classifier on the data (D13)

B1 needs one rule that says if a floor is heavy. Round 3 used the list `["./cmd/evolve"]`. It agrees with the proxy of F47 on wave 199 only. The rule of round 4 has two parts and one home.

- **The list.** `verify_lock.heavy_packages`, default `["./cmd/evolve", "./internal/core"]`. A floor that has a package of the list is heavy. The list is the seed for the first waves, and the operator override.
  - A package is spelled as a directory, like `./cmd/evolve`. The policy load checks each entry against the packages of the module and refuses an unknown entry.
  - The admission list `fleet.orchestrator.file_cells` names the same directory as `cmd/evolve`. It has a different grain (admission against lock weight), so the two lists do not need to match.
- **The recorded floor time.** The record of a package is the smallest cover-step time of any floor that had this package (`BUILD_FLOOR_STEP_TIMED`, step `cover`). It is an upper bound of the cost of the package.
  - A floor is heavy when the largest record of its packages is 200 s or more (`verify_lock.heavy_floor_seconds`, default 200).
  - The records are a table that the boundary refreshes from the signals of the finished waves. A claim reads the table and never writes it. So a seat needs no write grant, and the class of a package does not change inside a wave.
- **Light is proven.** In the `scoped` mode a floor is light only when every package has a record under the threshold and no package is in the list. A package with no record gives the default class, which takes the old lock. A new package is never light by default.

Both parts agree with the proxy on the data of two waves:

| Wave | Floor holds | Proxy of 300 s | List only | List and records, 200 s |
|---|---|---|---|---|
| 199 | 10 heavy holds, 6 light floors (F47) | 10 heavy | 6 of the 6 gate holds with `./cmd/evolve` (4 holds have no package record) | The same split. No hold lies between 105.2 s and 394.7 s. |
| 198 | 5 holds of 200 s or more, 3 under 100 s (F35) | 2 heavy, 3 of the 5 are light | 4 of 5 heavy (`./cmd/evolve`, and `./internal/core` three times). `./internal/cli/gccmd,./internal/gc` at 227.7 s is light. | 5 of 5 heavy. `./internal/cli/gccmd` 96.2 s and the two small floors are light. |

Known limits of the classifier:

- An ACS suite is always light in the `scoped` mode. One ACS suite of wave 198 held 222.6 s (F36). A 200 s rule calls it heavy, but it stays light by construction. It can block the light queue for 3.7 minutes. This happened 1 time in 19 ACS suites (9 in wave 199, 10 in wave 198). The wave 201 test reads the 90th percentile of the light wait (300 s) and shows it.
- The wave 198 values are holds from F35, and the records are cover steps. The two agree to the millisecond where both exist in wave 199 (555,780 ms and 555,781 ms for cycle 2793).
- A package that only ran beside a heavy package keeps a heavy record. This errs toward the old lock, which is the safe side.
- The records come from past floors. A package whose test set grew keeps an old time until the next refresh. The bar of the heavy hold in section 8.4 detects a wrong class after the fact.

#### The CPU bound of B1 (D14)

Two holders each took `lanebudget.ShareFor(true)` in round 3 (`acssuite.go:181-183`, `build_floor_reviewer.go:363`). That is 5 + 5 at width 10, and the sum with R and the unlocked runs rose. Round 4 fixes the sum before the wave. The rule has one home, `lanebudget.HolderSharesFor(cpus, width)`, which returns the share of the heavy holder and of the light holder. It is a function of the holder count, not two literals. `ShareFor(held)` gets a sibling that takes the class of the claim.

- The light share is `min(2 × lane share, ⌊H ÷ 2⌋)`. H is the holder share of F15. The heavy share is `H − light`. The two shares add up to H.
- At 14 CPUs: width 10 gives H = 5, light 2 and heavy 3. Width 5 gives H = 6, light 3, heavy 3. Width 2 gives H = 7, light 3, heavy 4. Width 1 gives H = 14, light 7, heavy 7.
- The share follows the lock and the mode, as D14 defines. In the `single` mode the holder takes H. In the `scoped` mode the holder of the default lock takes the heavy share above, whatever the floor is.

The worst-case sum at width 10, in CPUs of share, for each state of the host. R is 4.0 to 7.5 (F40, F42). The scan and the re-check run outside the lock:

| State | Today (one holder) | B1 of round 3 (5 + 5) | B1 of round 4 (3 + 2) |
|---|---|---|---|
| Locked work and R | 5 + R = 9.0 to 12.5 | 10 + R = 14.0 to 17.5 | 5 + R = 9.0 to 12.5 |
| With one ship scan (lane share 1, F57) | 10.0 to 13.5 | 15.0 to 18.5 | 10.0 to 13.5 |
| With the composed re-check (6, F58) and one scan | 16.0 to 19.5 | 21.0 to 24.5 | 16.0 to 19.5 |

The two shares of B1 add up to the share of today. So the CPU sum of B1 equals the sum of today in every state. The ship scan and the re-check add the same CPUs to both. This is the bound before the wave. The load test of section 8.4 stays as a check after the wave.

Wave 199 reached a load of 26 to 30 with one holder and 3 `cmd/evolve` floors (reading 02). So the unlocked runs already load the host. A failed load test must not be blamed on B1 alone. The report counts the concurrent ship scans and the re-checks beside it.

The price is a heavy share of 3 instead of 5. The heavy holds used 1.56 CPUs (F48), and the serial tests are 20% of the package (F24). HYPOTHESIS: the heavy hold does not grow with a share of 3. The bar "heavy hold" of section 8.4 measures it, and it reverts LS8 (D15) if the median heavy hold grows by more than 15%.

#### Scores

The criteria are the criteria of section 4.3. The gain counts two times. Round 4 rescored B1 and B4. Round 3 gave 27 and 25, and two of the points had no basis. Both designs rest on the same measured split (F47, F51) and the same light wait test. So Evidence is 4 for both, and One-wave measure is 4 for both.

| Design | Gain (×2) | Evidence | Small size | Low risk | Protected | One-wave measure | Total |
|---|---|---|---|---|---|---|---|
| B1 two queues | 4 | 4 | 3 | 4 | 2 | 4 | 25 |
| B2 no lock for light | 4 | 4 | 4 | 2 | 1 | 4 | 23 |
| B3 token lock | 5 | 3 | 1 | 2 | 1 | 2 | 19 |
| B4 shortest first | 2 | 4 | 4 | 5 | 3 | 4 | 24 |

The basis of each score that differs between B1 and B4:

- **Gain, B1 4 and B4 2.** B1 cuts the host-lock wait by 38.6% to 57.8% and raises the lock ceiling by 14% (F47). B4 cuts the wait by 30% to 34% and keeps one holder, so it keeps the ceiling. By section 2.8 a cut of the wait without a cut of the hold does not raise X. Round 3 gave B4 a gain of 3, and round 4 gives 2. This gap is 4 points of the total, and it decides the choice.
- **Small size, B1 3 and B4 4.** B4 changes the ticket name and the sort in `queue.go`. B1 adds a lock file, the class, the share rule, the enumeration and the sandbox grant.
- **Low risk, B1 4 and B4 5.** B4 keeps one holder. B1 has two holders, bounded by the share rule (D14) and by the zero value of one queue (D15).
- **Protected, B1 2 and B4 3.** B1 has 8 edit sites in 4 files. B4 has 3 in 3 files.

B1 wins by 1 point (25 against 24), and the margin is thin. B4 gets 3 points on size, risk and protection. B1 gets 4 points on gain. A 1-point change of one score flips the order.

The choice rests on the aim of the plan: more X. Only B1 raises the ceiling of the lock. B2 reverses a written guarantee and has no bound on the load. B3 is the largest gain and the largest change, and it needs the answer of C first.

**Choice: B1.** B4 is the fall-back, and it needs no second lock file. The exit of D16 applies first: if the light claims of wave 200 wait 60 s or less at the median, no design lands.


## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | H, the composed re-check share, lands at the wave 199 boundary with its own incident record and pass test. | F18, F19, F27, F28 | H after wave 200: the guard of C cannot tell a C timeout from this defect. |
| D2 | G lands at the wave 199 boundary, so wave 199 gives the baseline with the full instrument. | F5, F10, F11, F29, F31 | G with C at the wave 200 boundary: the instrument of P2 changes at the same time as the lever. |
| D3 | **Superseded by D9 in round 3.** Wave 200 had one measured change: C, the holder share `max(old share, CPUs − batch share)`. | F15, F17, F20, F40, section 2.9 | 12 CPUs: the serial pair takes 18 of 14 CPUs before the rest. |
| D4 | **Superseded by D9 in round 3.** The switch rule of the round 2 text of section 4.4 can replace C with F-a1. | F31 to F34 | F with no data: its size is unknown. |
| D5 | A1 moves earlier: a console boundary track from the wave 201 boundary, one group at each boundary. The wave group goes first. | F43 to F45, F37 | A1 in lanes: the pool refuses the split item (F45). A1 at the 200 boundary: it changes the `cmd/evolve` time that wave 200 measures. |
| D6 | E follows F, in slices. C gives the CPU result that sets its token sizes. | F20, F26, section 2.9 | E first: four or more slices, and no single wave can measure it. |
| D7 | B, D and A2 are rejected. **B is reopened by D10 in round 3.** | `verifylock.go:1`, section 2.8 | B adds holders on a full CPU budget (F48 shows that holds use 1.5 of 5 CPUs). D lowers the lock metric and leaves X the same. A2 moves reds into the serial composed re-check and the batch. |
| D8 | C reverts at the next boundary if its guard fails. The guard counts only the runs that C changes: floor cover passes and ACS suites. | F8, D1 | A guard on all timeouts: H owns the composed re-check and the batch. |
| D9 | C does not land at wave 200. Wave 200 runs with the `cmd/evolve` file cell off (P0), at 10 lanes. This is the operator decision of 2026-12-05T07:11:25Z. | F48, F53 | C at 200: F48 refutes its premise. A wave with no change: it gives no measure of the trigger. |
| D10 | The lever of wave 201 is lock by scope, design B1: two queues, one for heavy floors and one for light floors and ACS suites. B4 is the fall-back. | F46, F47, F50, F51, section 4.5 | B2: it reverses the protected guarantee "never an unserialized run" and has no load bound. B3: a new lock protocol and the open question of C. B4 first: one holder keeps the ceiling, and it cuts 30% to 34% of the wait against 39% to 58%. The scores are 25 for B1 and 24 for B4 (section 4.5), and the margin is thin. |
| D11 | The hold count of every reader counts `acquired` claims only. A reader never counts `abandoned` or `unserialized` as a hold. | F54, F55 | A count over all WAIT events: it gave 42% and 38% silent holds that did not exist. |
| D12 | Superseded by D13 and D15 for the class rule and the landing. The class of a claim comes from the package list of the floor and one policy list. | F47, F12 | One landing for all slices: a seat claim on a sandbox with no grant of the light lock runs unserialized (risk 4 of B1). |
| D13 | The class of a floor comes from one rule with two parts. The first is the list `verify_lock.heavy_packages` (default `["./cmd/evolve", "./internal/core"]`). The second is the recorded floor time of each package against `verify_lock.heavy_floor_seconds` (default 200). A floor is light only when every package has a record under the threshold and none is in the list. An ACS suite is light. LS2 labels each claim with this rule at the wave 200 boundary, so the P0 split test reads the rule that B1 uses. | F47, F59, F35, F36 | The list alone: it misses `./internal/cli/gccmd,./internal/gc` at 227.7 s (wave 198). The proxy of 300 s alone: it misses 3 of the 5 floors of 200 s or more of wave 198. HELD has no package field. The threshold alone: it has no value for a package with no record. |
| D14 | The share follows the lock that a claim holds. The class has two values: `default` (the zero value, on `evolve-verify.lock`) and `light` ("heavy" describes a floor, not a class value). In the `single` mode the default-lock holder gets H, as today. In the `scoped` mode it gets `H − light`, and the light holder gets `light = min(2 × lane share, ⌊H ÷ 2⌋)`. So the sum is H in every state. `lanebudget.HolderSharesFor` is the one home. | F15, F48, F57, F58, section 4.5 | Two shares of H (5 + 5): the CPU sum rises by 5. A fixed light share with no rule of H: it is a second literal that drifts from F15. |
| D15 | The zero value of the class is the default class, and it takes the old lock: one queue. The light class is explicit. The policy key `verify_lock.mode` is `single` or `scoped`, and an absent key reads as `single`. The revert is the explicit value `single`. A guard test catches a path that forgets the rule (section 6, LS3). | F10, F11, section 4.5 | An empty list that routes every floor to the light lock. An unwired constructor then looks like an operator choice. Two heavy holders run at once. |
| D16 | P0 stays on at wave 201. B1 lands only if the light claims of wave 200 waited more than 60 s at the median (LS2 measures it). | section 4.4, section 8.4 | The file cell back at wave 201: two changes in one wave. B1 with no measured light wait: a lever with no premise (lesson L2). |

## 6. Components

| Id | Component | Red test first | Owner |
|---|---|---|---|
| H1 | The composed re-check takes the batch share from the source of the batch. | A composed `test` gate at width 10 runs with `GOMAXPROCS=6`. It runs with 1 now. | lane (`go/cmd/evolve/cmd_composition_wiring.go`) |
| H2 | The composed gate log records `GOMAXPROCS` and the CPU time of each gate. | The log of a gate run holds a `GOMAXPROCS` line. | lane, with H1 |
| H3 | An incident record for the 1-CPU timeout of cycle 2776. | not a code change | console |
| G1 | The before-close floor gets the signal center of the lane, with caller `before-close` and the tree digest. | A before-close floor that holds the lock emits WAIT and HELD. It emits nothing now (F10). | lane (`go/internal/core/builder_selfcheck.go`) |
| G2 | Seat runs of `evolve phase verify build`, `evolve selfcheck build` and `evolve acs suite` emit to the stream of their workspace, with caller `seat` and the tree digest. | A seat run emits WAIT and HELD with caller `seat`. It emits nothing now (F9, F11). | lane (`go/internal/cli/phasecmd/`, `go/cmd/evolve/cmd_acs.go`) |
| G3 | The observer and the holder record carry the caller class and the tree digest. The readers report two wait shares: gate class, and all classes. | A seat WAIT adds to the all-class share and not to the gate-class share. | lane (`go/internal/verifylock/`, `go/internal/signalcenter/registry.go`) |
| G4 | The floor and the ACS suite set `Tokens` to the holder share before the acquire. HELD carries it. | A floor HELD at width 10 carries `tokens=5`. | console: `build_floor_reviewer.go:358` and `acssuite.go:174` are PROTECTED |
| G5 | HELD carries `cpu_ms`, the CPU time of the child processes in the hold, and the load per core at the grant. | A hold of a busy child reports `cpu_ms` above 0 and a load value. | lane (`go/internal/verifylock/`, with `go/internal/hostpressure`) |
| G6 | The coverage count reads each WAIT outcome: acquired, abandoned and unserialized. | An abandoned claim counts in the all-class wait. | lane, with G3 |
| C0 | `(*consoleTokens).procs` stays the one resolver of the batch share. The batch, H1 and the `dispatch` source call it. | A pin, green today: with the `cpus` seam (`cmd_integration_procs.go:20`) at 14, it returns 6 with no policy keys and 8 with `cpu_token_console: 8`. | lane (`go/cmd/evolve/cmd_integration_procs_test.go`) |
| C1 | `lanebudget.HolderProcsFor` and `lanebudget.SetBatchShareSource` (section 4.2 C, seam rules). `Holder()` uses them, and `dispatch` sets the source. | `HolderProcsFor(14, 10, 6)`, `(14, 5, 6)` and `(14, 2, 6)` return 8. `(14, 1, 6)` returns 14. `(14, 10, 8)` returns 6. `(14, 10, 0)` returns 5. `(14, 0, 6)` returns 0. A `dispatch` test with `cpu_token_console: 8` reads `Holder()` equal to `HolderProcsFor(cpus, width, 8)`. | console, because it changes two protected gates (Q2) |
| C2 | A wiring test pins the share of the floor cover pass. | With a source of 6 at width 10 and 14 CPUs, `firstCoverPass` runs `go test -p 8 -parallel 8` with `GOMAXPROCS=8` through the `coverPass` seam (`build_floor_reviewer.go:436`). | console, with C1 |
| C3 | `go/internal/lanebudget/lanebudget.go` joins the protected surface as part of the gate CPU policy. | The manifest test lists the file. | console, with operator approval (Q2) |

C0 to C3 are on hold since D9. They return only if a measurement shows a hold that uses 60% or more of its share (section 4.4).

The lock by scope (B1, D10) has these components:

| Id | Component | Red test first | Owner |
|---|---|---|---|
| RT1 | The retake emits its own signal for the tier lock: a new code, with the cycle and the outcome, and no `HOST_VERIFY_LOCK_WAIT`. No reader of the host lock reads it. | A retake that waits for the tier lock emits the new code and emits no `HOST_VERIFY_LOCK_WAIT`. It emits the host code today (F56). | lane (`go/internal/core/build_floor_retake.go`, `go/internal/signalcenter/event.go`); not protected |
| LS1 | `verifylock.Class` with the zero value `default`, the explicit class `light`, `Claim.Class`, `LockPathFor(root, class)` and `LockPaths(root)`. The default class takes `evolve-verify.lock`. The light class takes `evolve-verify-light.lock` with the queue folder `evolve-verify-light.queue`. `LockPaths` lists the lock file of each class. | A zero `Class` returns the old lock path. `LockPaths` returns both paths. `LockPathFor(root, light)` returns the light path. Nothing of this exists today. | lane (`go/internal/verifylock/`) |
| LS2 | The classifier of D13: `ClassFor(pkgs, rule)`, and the table of recorded floor times that a boundary step refreshes from the signals of the finished waves. WAIT and HELD carry `class` and `packages`. The readers report the wait and the hold for each class. In the `single` mode the class is a label and the lock is one file. | A floor of `./cmd/evolve` is the default class (a heavy floor). A floor of `./internal/bridge` with a record of 42.9 s is light. A floor of a package with no record is the default class. An empty list with an empty table gives the default class, not light. A HELD event carries `class` and `packages`; it carries neither today (F47). | lane (`go/internal/verifylock/`, `go/internal/signalcenter/registry.go`, the boundary reader) |
| LS2b | `lanebudget.HolderSharesFor(cpus, width)` and the class-aware share for a claim (D14). | `HolderSharesFor(14, 10)` is default-lock 3 and light 2. `(14, 5)` is 3 and 3. `(14, 2)` is 4 and 3. `(14, 1)` is 7 and 7. The two shares add up to `HolderProcs`. A claim in the `single` mode gets `HolderProcs`, and a default-class claim in the `scoped` mode gets the default-lock share. | lane (`go/internal/lanebudget/`); not protected |
| LS3 | The rule source and the policy keys. `dispatch` sets one source once. The source reads `verify_lock.mode` (`single` or `scoped`), `verify_lock.heavy_packages` and `verify_lock.heavy_floor_seconds`. The defaults are in the policy package, so `.evolve/policy.json` needs no edit to land. The policy load refuses a list entry that is not a package of the module. A process with no source reads `single`. | A policy with no key reads `single` and the defaults. A policy with `mode: scoped` reads the list. An entry that is not a package fails at the load. A guard test runs each floor path with a `scoped` policy: the handoff floor, the before-close floor, the seat `evolve phase verify build` and the base-red floor. The claim of each path takes the class of its packages. The test is red when a path runs with no source. | lane (`go/internal/policy/`, `go/cmd/evolve/main.go`); not protected |
| LS4 | The sandbox grants each path of `LockPaths(root)` and its queue folder to a seat. The grant is a loop over the enumeration, so a new class needs no edit here. | The write list of a cell equals the paths of `LockPaths`, each with its queue folder. It holds the two paths of the default class today (F12). The test asserts set equality with the enumeration, not 4 literal names. | console: `go/internal/bridge/sandbox_paths.go:78-79` is PROTECTED |
| LS5 | The call sites pass the packages and take the class from `verifylock`. The floor claim passes `plan.pkgs` at `:358`. It takes the share of its class at `:363`. It records the unserialized run on the lock path of its class at `:492`. The ACS claim does the same at `acssuite.go:172`, `:181-183` and `:187`. In the `single` mode nothing changes in the lock. | With a `scoped` policy, a floor of `./cmd/evolve` and an ACS suite hold at the same time. Two floors of `./cmd/evolve` do not. A light claim behind a heavy holder gets its grant with no wait. The unserialized event of an ACS suite names the light lock path. With a `single` policy, one lock serves all of them. | console: `build_floor_reviewer.go` and `acssuite.go` are PROTECTED |
| LS7 | The package page `internal-verifylock.md` states the two queues, the class rule and the sandbox grant. | `evolve docs index check` and the package page check pass. | lane, with LS5 |
| LS8 | The operator sets `verify_lock.mode: scoped` in `.evolve/policy.json`. This is the only change of the wave 201 boundary. The revert is the value `single`. | The policy load reads `scoped`. The reader of the wave counts claims of the light class. | operator: `.evolve/policy.json` is PROTECTED (gate config) |

LS6 of round 3 (a fragment of `integrity_surface.go`) is removed. `verifylock` is not on the protected surface today. A lane can already change the lock or remove it, so the class adds no new power. The class is computed in `verifylock` from the packages that the protected call sites pass.

**The protected edits (Q9).** The minimum is 4 files and 8 edit sites. Each edit is small, and the first 7 land at the wave 200 boundary with no change of the lock.

| File | Sites | Why |
|---|---|---|
| `go/internal/core/build_floor_reviewer.go` | `:358` the acquire, `:363` the share, `:492` `recordUnserializedFloor` | the claim passes the packages and takes the share of its class. The abnormal event names the lock of its class. |
| `go/internal/acssuite/acssuite.go` | `:172` the acquire, `:181-183` the share, `:187` `recordUnserializedSuite` | the same for the ACS claim |
| `go/internal/bridge/sandbox_paths.go` | `:78-79` the grant | a loop over `LockPaths(root)` |
| `.evolve/policy.json` | one key at the wave 201 boundary | the operator selects `scoped` |

**Order inside the landing.** The sandbox grant (LS4) lands with, or before, the call sites (LS5). With the grant in place a claim on the light path can run. In the `single` mode no claim takes the light path, so the order cannot make a claim run unserialized.

G5 has one limit. The CPU time of the child processes counts every child that ends in the hold. A floor runs inside the lane process with no other child work, so the count is close for a gate claim.

## 7. Order

Steps 4 to 6 of this list are superseded by the order of round 4 below (D9). Steps 1 to 3, 7 and 8 stand.

1. H1 to H3 land at the wave 199 boundary. H is a defect fix with its own pass test.
2. G1 to G6 land at the wave 199 boundary. G changes no gate.
3. Wave 199 runs the change of the operator (T2a), measures H, and gives the G baseline.
4. At the wave 200 boundary, the switch rule of section 4.4 picks C or F-a1.
5. C0 to C3 land at the wave 200 boundary after the operator approves Q2.
6. Wave 200 runs at 10 lanes with C as its one change.
7. From the wave 201 boundary, A1 moves one `cmd/evolve` group at each boundary.
8. F slices follow, then E slices, each with its own measured wave.

**Order of round 3 (superseded by round 4).** It replaced steps 4 to 6 above. It put LS2 at the wave 200 boundary and the protected call sites at the wave 201 boundary. So LS2 cannot fill its fields. It also put LS3 in two waves.

**Order of round 4 (D9, D10, D13 to D16).** Each component lands with what it needs.

1. A design review of this plan (architecture and docs) runs before any build. The operator approves Q9 (the protected edits) at the same time.
2. The boundary of wave 200: P0, RT1, LS1, LS2, LS2b, LS3, LS4, LS5 and LS7. P0 is the operator edit that removes `cmd/evolve` from `fleet.orchestrator.file_cells`. The mode is `single` (the key is absent), so the lock stays one file and the class is a label. The protected call sites of LS5 land here with LS4, so nothing waits for a later wave.
3. Wave 200 runs at 10 lanes with P0 as its one measured change. LS2 gives the class split and the wait of each class (P0 split, section 8.4).
4. The exit of D16 reads the wave 200 light wait. If the median is 60 s or less, B1 does not land.
5. The boundary of wave 201: LS8 only (the operator sets `verify_lock.mode: scoped`).
6. Wave 201 runs at 10 lanes, P0 still on, with B1 as its one measured change (section 8.4). The revert is `single`.
7. A1, F and E follow as in steps 7 and 8 above, each with its own measured wave.

H comes first because the guard of C needs a clean timeout baseline. G comes in wave 199 because P1 and P2 need its fields on both sides of C. A1 starts after wave 200, so that the `cmd/evolve` floor time does not change inside the wave that measures C.

## 8. Verification

### 8.1 The instrument

P2 uses one instrument. It is the sum of `wait_ms` of all WAIT events of the wave, for all caller classes and all outcomes. The sum is divided by the lane time of `latency.json .phases.lane`. The reading is the final reading of the wave.

The gate-class share is reported beside it. This replaces the wave status total, which disagreed with the latency phases by 12 points (F29). A seat wait is lane time, so the all-class share is the one that counts.

**Wave 199 has three totals for one period, and they are one instrument.**

- The status total of 39,505.5 s is the sum of all WAIT rows with the host code. It includes the 3 retake rows (F49, F56).
- The table `w.tsv` of `r07` has 35,906.8 s because it misses cycle 2794. The count of 31,615 s of the console covers the first 2 hours only.
- The baseline of wave 198 (24,457.4 s, 11.08%) is a status total. So it is the same instrument as the 39,505.5 s.
- RT1 lands at the wave 200 boundary, so the sum of wave 200 has no retake rows. In wave 199 the retake rows are 2.2% of the status total (859.7 ÷ 39,505.5).
- The bar of 15% has a margin of 3.9 points over the 11.08% of wave 198. So this change does not decide the bar. Wave 200 reports the host-lock sum and the tier-lock sum as two named totals.

### 8.2 Wave 199 (H, and the G baseline)

| Test | Bar | Source |
|---|---|---|
| H pass | 0 composed `test` gate timeouts at 1,199 s or more; `GOMAXPROCS=6` at width 10; median `recheck_ms` of re-checks with `./cmd/evolve` at 1,000 s or less | composed gate logs, `ORCHESTRATOR_IDENTICAL_REBASE_SHADOW` |
| G coverage | 95% or more of the busy span has a HELD event with a caller class | `streams` |
| G baseline | all-class and gate-class wait shares; caller split of the busy span; `cpu_ms ÷ held_ms` and hold for each package and load band | `streams`, G3 to G6 |

### 8.3 Wave 200 (C): on hold since D9

This section tests C. C does not land at wave 200. The tests of wave 200 are in section 8.4. This section returns only if C returns (section 4.4, "What changes our mind").

The baseline is the final reading of wave 199 at width 10. The load band is a load per core of less than 2.0 at the grant (G5). F39 shows that most readings of wave 198 fall in that band.

| Test | Bar | Source |
|---|---|---|
| P1a, CPU use | Median `cpu_ms ÷ held_ms` of one-large-package holds rises by 15% or more | G5 fields |
| P1b, hold | Median hold of `./internal/core` or `./cmd/evolve` holds in the band falls by 10% or more | HELD with G5 |
| P1 sample | 5 holds or more on each side for one package in the band | `streams` |
| P2 | All-class lock wait share falls by 10% or more | section 8.1 |
| P3, reported only | X at 1.13 times the wave 199 value or more, with 6 ships or more | ships ÷ wave hours |
| Guard | 0 floor cover passes and 0 ACS suites `FAIL` at 1,199 s or more. The first-pass cover red rate is not above wave 199, for floors of one package and of several packages. | floor and ACS logs |

The bars sit below the low estimate of C (section 4.2). Thus the noise of a median of 5 holds does not fail a C that works.

Wave 200 passes when P1a, P1b, P2 and the guard pass, for at least one package. If no package reaches the P1 sample, the result is "no result", not a pass. Then the operator chooses one more wave with no new change, or the revert.

The rule reads each outcome:

- If P1a passes and P1b fails, the hold is bound by its serial part, and C does not help. F goes next.
- If P2 passes and P3 does not, the next limit is outside the lock. The monitor names it from the layer data.
- If the guard fails, D8 reverts C.

P3 is noisy. One ship moves X by about 0.3 at 6 ships. The wave 197 notes estimate about 26 shipped cycles on each side for a proof of a 2 times change.

### 8.4 Waves 200 and 201 (round 3)

**Wave 200 (P0).** The baseline is wave 198 (X 0.911, all-class lock wait share 11.08%). Wave 199 gives 39,505.5 s of wait in 2 hours, and 38,645.8 s of it are host-lock rows. The test is:

| Test | Bar | Source |
|---|---|---|
| P0 trigger, admission | At most 1 cycle has a heavy claim in flight at any time. A claim is in flight from its request (the time of the WAIT row minus `wait_ms`) to the end of its hold. The lock admits one holder, so a count of holders is always 1 by construction. The count of claims in flight is the admission signal. | WAIT and HELD with `class`, joined as in `src-13` |
| P0 trigger, share | All-class lock wait share of 15% or less. The instrument is the status total (section 8.1). The wave 198 baseline is the same instrument. | `status.json`, section 8.1 |
| P0 split | The class split of LS2 is in at least 20 HELD events. The heavy share of the busy time is in the range of 80% to 95% (wave 199: 87.6%). The report gives the median and the 90th percentile of the wait of each class | HELD and WAIT with `class` |
| D16 exit | The median wait of the light claims of wave 200. If it is 60 s or less, B1 does not land at wave 201, and the lever of wave 201 is A1 | WAIT with `class=light` |

**Wave 201 (B1).** The baseline is wave 200 at width 10, with P0 still on (D16). The only change is `verify_lock.mode: scoped`.

| Test | Bar | Source |
|---|---|---|
| X | 1.10 times the value of wave 200 or more, with 6 ships or more. Reported, as P3 | ships ÷ wave hours |
| Light wait | The median wait of an acquired light claim is 60 s or less. The 90th percentile is 300 s or less. The median is also at most half of the wave 200 median, so the gain is B1 and not a quiet wave. Wave 199 gave a mean of 1,054.9 s (ACS suites 895.5 s) | WAIT with `class=light` |
| Heavy wait | The median wait of an acquired heavy claim is not above the wave 200 value | WAIT with `class=default` (heavy floors) |
| Heavy hold | The median heavy hold is at most 1.15 times the wave 200 median. The heavy share is 3 and not 5 (D14). A longer hold reverts LS8 | HELD with `class=default` (heavy floors) |
| Load | The median `load_per_core` of HELD events is 2.0 or less. No HELD event shows more than 3.44 (wave 199 maximum, `notes199` reading 05). 0 floors and 0 ACS suites `FAIL` at 1,199 s or more. The report counts the concurrent ship scans (F57) and composed re-checks at each reading, so a failed load test is not blamed on B1 alone | HELD with G5 fields, floor logs, ship signals |
| Sandbox | 0 WAIT events with the outcome `unserialized` from a light claim | WAIT outcome |
| Wiring | The share of floor claims with the default class is reported for each path (handoff, before-close, seat, base-red). A path above 20% (HYPOTHESIS: a new package has no record) is named, and the guard test of LS3 must cover it | WAIT with `class=default` |
| Accounting | The reader counts `acquired` claims only (D11) and counts the retake rows apart (RT1). The sum of heavy and light holds equals the count of HELD events | `signals tail`, `src-11`-style tables |

**The instrument.** The signals `HOST_VERIFY_LOCK_WAIT`, `HOST_VERIFY_LOCK_HELD` and `BUILD_FLOOR_STEP_TIMED`, read with `evolve signals tail --project-root <runtime>`. The fields are `class`, `packages`, `outcome`, `wait_ms`, `held_ms`, `cpu_ms` and `load_per_core`. `class` and `packages` come from LS2.

**What reverts it.** One of these events at the next boundary reverts LS8 (the operator sets `verify_lock.mode: single`; both claims return to one path, and the class labels stay):

- the load test fails;
- a floor or an ACS suite fails at 1,199 s or more;
- a light claim runs `unserialized`;
- the median heavy hold is above 1.15 times the wave 200 value;
- the first-pass cover red rate is above the value of wave 200.

The revert is the explicit value `single`. An empty `verify_lock.heavy_packages` is not a way back. With an empty list and no records, every floor takes the default class, which is one queue as today (D15). The zero value is safe, and the revert is a visible act.

If the light wait test fails but the load test passes, the next step is B4 (section 4.5), with no second lock file.

### 8.5 What the tests cannot prove

- P1 compares the same packages in one load band. It cannot remove a change in the tests of a package between waves.
- G5 counts each child process that ends in the hold (section 6).
- A pass of several packages runs `min(8, n)` binaries at once. P1 does not judge that shape.
- G4 sets `tokens` before the grant, and the hold takes its share after the grant. A live width change between the two calls makes them differ.

## 9. Risks

The first 8 rows below belong to C and the slices of rounds 1 and 2. They are on hold since D9, except the rows for H and G. The rows for B1 and P0 follow them.

| Risk | Control |
|---|---|
| C slows the rest: compiles, seat tests and retakes. | P1a shows the CPU that the holder gained. The lane phase times of wave 200 show the cost. |
| The serial pair (8 + 6) and the rest exceed the host when both serial holders run. | H and C sum to 14 by design. The H pass test of wave 200 must stay green, and it is reported beside the guard of C. |
| More `-parallel` shows flaky tests in `cmd/evolve` and `internal/core`. | The guard compares the first-pass cover red rate with wave 199. A flaky test gets an incident record. |
| The operator sets `cpu_token_console` in the policy. Then the batch share changes, and C must read the same value. | H, C and the batch call one resolver (C0). The C1 test sets `cpu_token_console: 8` and reads a holder share of 6, so the pair stays at 14. |
| Seat events from G enter the latency layers. | G3 tags each event with its class, and the readers filter by class, with a red test. |
| Wave 199 carries T2a, H and G at one boundary. | H and T2a have separate metrics (section 4.1). G changes no gate. Q1 asks the operator. |
| The console load changes between waves (F39). | The console keeps one test slot in waves 199 and 200, and P1 uses one load band. |
| The raw evidence of this plan is outside the repository. | The landing copies `r03`, `r06`, `w197`, `cpu1`, the notes files, `r07`, `brake`, `retro199` and the rows of `decisions` to `docs/research/sources/2026-12-04-host-lock-10-lanes/`. |
| Two holders (B1) load the host more than one. | The two shares add up to the holder share of today (D14: 3 + 2 at width 10). So the CPU sum does not rise (section 4.5). The measured use is 1.5 CPUs for each hold (F48). The load test of section 8.4 reverts LS8, and it counts the ship scans (F57) and the re-checks. |
| The heavy share of 3 lengthens the heavy hold. | The bar "heavy hold" of section 8.4 (at most 1.15 times wave 200) reverts LS8. |
| The heavy class is wrong: a floor with a long hold has no package of the list. | The records of floor times classify by time, not only by name (D13). LS2 reports `packages` for each hold. The wave 200 split shows the share of each class before B1 lands. The operator changes the list and the threshold with no code. |
| A constructor or a path leaves the rule unset. | The zero value is one queue (D15), so a miss is safe. The guard test of LS3 and the wiring bar of section 8.4 make it visible. |
| The retake signal names the wrong lock. | RT1 gives the tier lock its own code. No reader adds a retake row to the host lock (F56). |
| A seat claim runs `unserialized` on the light path. | LS4 lands with LS5 and before LS8, and the sandbox test of section 8.4 counts these outcomes. |
| Light claims wait 60 s or less in wave 200 already, so B1 has no premise. | The exit of D16: B1 does not land, and A1 is the lever of wave 201. |
| The 1-point margin of B1 over B4 is thin. | The choice rests on the aim (X). The fall-back is B4. The light wait bar of section 8.4 decides in the wave. |
| Heavy claims starve behind a bounded heavy queue. | The heavy queue is first in, first out, and the wave 201 test compares its median wait with wave 200. |
| P0 holds only if the operator keeps `cmd/evolve` out of `fleet.orchestrator.file_cells`. | D9 is an operator decision, and D16 keeps P0 on at wave 201. The wave 200 test (P0 trigger, admission) reads the count of heavy claims in flight. |

## 10. Open questions

1. **Q1, the wave 199 boundary (answered, superseded by D9).** H and G landed at the wave 199 boundary. C moved out of wave 200.
2. **Q2, approval of C (on hold since D9).** C changes the CPU of two protected gates through `lanebudget.go`. It returns only with a measured hold that uses 60% or more of its share.
3. **Q3, the A1 track.** Does the operator approve one `cmd/evolve` group move at each boundary from wave 201?
4. **Q4, the admission cell.** Does K2 of the admission cell plan come before A1? 0 file-grain admissions ran in wave 198 (F45).
5. **Q5, passes of several packages.** Does a later slice set `-p` apart from `GOMAXPROCS`, so that n binaries share one budget?
6. **Q6, the T2a reading of cycle 2776.** `notes198` counts its RED shadow as an escape. F27 shows a timeout with 0 failed tests.
7. **Q7, the index.** This branch adds the plan, the incident record, its evidence bundle and 4 index rows. The research index entry follows at the landing.
8. **Q8, the heavy rule (answered by D13).** The rule is a list plus the recorded floor time of each package, with light proven by a record. Wave 198 and wave 199 show it (section 4.5). It needs a table of floor times that a boundary step refreshes (LS2).
9. **Q9, approval of the protected edits.** The minimum is 4 files and 8 edit sites (section 6). The list is the two call-site files with 3 sites each, `go/internal/bridge/sandbox_paths.go:78-79` and one policy key. Round 3 asked for LS3 to LS6 as one block. Round 4 drops the manifest fragment (LS6). Does the operator approve the 7 sites of the wave 200 boundary and the one key of wave 201?
10. **Q10, the ship scan (answered, F57).** The ship scan of cycle 2794 took no host lock (`src-16`). It ran 99 packages in about 25.6 min. B1 does not depend on it. The load bound counts the scan (section 4.5).

## 11. Review findings and their fixes

| Finding | Fix in round 2 |
|---|---|
| Architecture HIGH 1, code MAJOR 2, docs HIGH 2: the composed re-check timeout confounds the guard of C | Slice H (section 4.1) lands first with its own pass test. The guard of C counts floor and ACS runs only (D8). F18 and F19 name the full package set. |
| Architecture HIGH 2, code MAJOR 3, docs MEDIUM 4: P1 has no load control, a thin sample and an instrument that moves | P1 uses one load band and `cpu_ms ÷ held_ms` (G5), with 5 holds or more on each side. G lands one wave before C (D2). Section 8.1 fixes the instrument of P2. |
| Code MAJOR 1, docs HIGH 1: the arithmetic of C is wrong | Section 2.9 gives the measured budget. C is 8, not 12, and section 4.2 states the oversubscription of each case. |
| Code MAJOR 4: G3 must count the seat wait | G3 reports both shares, and P2 uses the all-class share. |
| Architecture MEDIUM 3, code MINOR: G4 duplicates the share decision | The callers set the `Tokens` field that exists (F6). G4 is two PROTECTED lines. |
| Architecture MEDIUM 4: the pass shapes and the widths | C states each pass shape. The red test has widths 1, 2, 5 and 10. The reserve is the batch share, not a bare number. |
| Architecture MEDIUM 5: C also acts on the silent floors | F13 records it. The estimate uses about 80% of the busy span. |
| Architecture MEDIUM 6, docs MEDIUM 3: the protected impact | C3 puts `lanebudget.go` on the protected surface. F21 and F22 name the guard tests. |
| Docs MEDIUM 5: the scores conflict with the switch rule | Section 4.4 gives the rule with its numbers, and says why round 1 data cannot decide it. |
| Architecture LOW 7, docs LOW, code MINOR: F4, F7 and the sources | F4 names the outcomes. F8 names `plan.share`. Section 2 marks the rows outside the repository. |
| Coordinator item 4: the admission cost of `cmd/evolve` | F43 to F45 and section 4.2 A. A1 moves earlier as a track (D5). |
| Round 2, architecture HIGH and code MAJOR: the batch share has no single home, and C1 names no seam | Section 4.2 C names the one resolver (C0), the `dispatch` source and `HolderProcsFor`. The protected calls and the protected tests stay as they are. |
| Round 2, MEDIUM and MINOR findings | H names the other users of the share and cites wave 197 for its risk. The bars sit below the low estimate. The guard counts floors of several packages. G1 and G3 carry the tree digest. |
| Round 3, the wave 199 stall: the premise of C is false and the scope of the floor is the cost | Section 2.10 (F46 to F55), the revised section 4.4 (D9) and the four designs of section 4.5 (D10). Also the components LS1 to LS7, the wave 201 test (section 8.4) and the lessons (section 12). The design review of this round found the items below. |
| Round 3 review, architecture HIGH 1 (H1): cycle 2794 is missing from F47 to F51 | The tables are rebuilt with the 2 holds and 2 waits of cycle 2794 (`src-11`, `src-12`, `src-14`). Every count and total of F47 to F51 and of the incident record is restated (25 holds, 29 acquired claims, 9 ACS suites). |
| Round 3 review, docs HIGH and code MAJOR: the 642 s is a cover step, not a hold | F46 gives the step means (642 s, and 464.8 s without the retake step of 2803, a ratio of 22). F47 gives the hold means (477.5 s, 45.1 s and 15.2 s). The incident title and root cause use the hold. |
| Round 3 review, architecture HIGH 2 (H2): the retake takes the tier lock | F8, F49, F55 and the arithmetic of section 4.5 split the retake rows out. F56 records the mislabelled signal. RT1 fixes it. |
| Round 3 review, code MAJOR: the light wait was theory | F51 measures the wait of each class from the joined tables. The cut is restated from the measured 15,823.0 s of light wait (section 4.5). |
| Round 3 review, docs MEDIUM and code MAJOR: Q10 is open | F57 and Q10 cite the answer of the console. Section 4.5 counts the ship scan in the load bound. |
| Round 3 review: the wave 199 re-check | F58 adds the measure of cycle 2801 (838.1 s, 2.77 CPUs, load 17 to 18). Its comparison with the quiet figure is corrected to 62%. |
| Round 3 review, architecture HIGH 3, code MAJOR, docs MEDIUM: two holders and the CPU sum | D14 and the table "The CPU bound of B1" (section 4.5). LS2b is the one home. |
| Round 3 review, code MAJOR and docs MEDIUM: the split must hold beyond wave 199 | D13 and the table "The classifier on the data" (section 4.5), checked on waves 198 and 199 (F59). |
| Round 3 review, architecture HIGH 4 (H4): the zero value is the revert | D15, LS1 and LS3. The zero value is one queue. The revert is the explicit `single`. A guard test covers each path. |
| Round 3 review, code MAJOR: LS2 needs protected call sites; LS3 in two waves | Section 6 and the order of section 7. The protected edits land at the wave 200 boundary with LS4. LS8 alone lands at wave 201. LS6 is removed. The protected list names 8 sites in 4 files. |
| Round 3 review, docs MEDIUM: the admission regime of wave 201 | D16 and the end of section 4.4. |
| Round 3 review, architecture MEDIUM 1: the scores of B1 and B4 | Section 4.5 rescores them (25 and 24), gives the basis of each score that differs, and drops the +30%. |
| Round 3 review, architecture MEDIUM 3 (M3): the sandbox grant is a second list | `LockPaths(root)` is the one enumeration. LS4 loops over it and tests set equality. |
| Round 3 review, architecture MEDIUM 4 (M4): two spellings of the heavy package | D13 spells both as a directory, checks the list against the module at the policy load, and states that the two lists have different grains. |
| Round 3 review, docs MEDIUM: three totals of the wait | Section 8.1 shows that the three totals are one instrument and an incomplete table. |
| Round 3 review, docs MEDIUM: "at most 1 floor at a time" is true by construction | Section 8.4 counts heavy claims in flight (admission), not holders. |
| Round 3 review, docs MEDIUM: "five at once" and "15 items" | F53 gives the measured counts (5 cycles with the floor, 3 at once) and says that 14, 15 and 18 are not reconciled. |
| Round 3 review, stale text of rounds 1 and 2 | Sections 7, 8.3 and 9 and Q1 and Q2 are marked superseded or on hold. |
| Not fixed in round 4 | The `held_ms ≥ 300 s` proxy stays in F47 as a known limit (LS2 removes it). The research index entry follows at the landing (docs LOW). The effectiveness block of the incident is filled (see the incident record). |
| Round 3 review, the open-queue model | F60 states that the model is open and that the system is closed, and reads each estimate as an upper bound. A closed-queue model is not built: it needs arrival data that the bundle does not hold. |

## 12. Lessons of wave 199

| Id | Lesson | Fact | The rule or guard that it becomes |
|---|---|---|---|
| L1 | A change that removes a throttle in front of a saturated resource moves the queue to the most expensive place. S2 let five `cmd/evolve` cycles run at once. The wave 198 lesson 1 already named the lock as saturated. | F53, F49 | Before a change to admission, name the resource behind it and its utilization. Name the hold demand that the change adds. A data change counts as a change, so it gets a pass test and a measured wave. D9 applies it: P0 is the clean measurement. |
| L2 | A lever needs its premise measured before it lands. C assumed that a hold is CPU-bound. `cpu_ms ÷ held_ms` showed 1.5 CPUs of 5. The switch rule offered C or F-a1 and did not allow a third cause. | F48, section 4.4 | Each lever with a switch rule lists the causes that it does not cover. The rule gets an exit: "no lever on this data". |
| L3 | Hold accounting counts acquired claims only. Readings 05 and 06 counted `abandoned` and `unserialized` WAIT events as holds, and the count gave 42% and 38% silent holds that did not exist. A wrong count started a wrong build (G2). | F54, F55 | D11. The monitor and each reader take the hold count from `outcome=acquired`. A count of holds is checked against the HELD events before a build starts on it. |
| L4 | A mean wait hides the order effect. A 15 s light-floor claim waited a mean of 1,294 s behind heavy claims of 477 s. The 15 light claims waited 15,823.0 s (F50, F51). | F50, F51 | Report the wait for each class of claim (LS2). The pass test of wave 201 reads the light wait and the heavy wait. |
| L5 | A table built from a stream must be checked against a second total before a design rests on it. The `r07` tables missed cycle 2794, and round 3 built every number on them. The status total of reading 07 differed from the table total by exactly the missing waits. | F47, F49 | A derived table names its extraction command and its check total (`src-14`). A count is checked against the HELD events and the status total before a build starts on it (with L3). |
| L6 | A signal must name the resource that it measures. The retake emitted the host-lock code for the tier lock, and the plan treated a wrong signal as a missing field. | F56 | RT1. A reader groups rows by the lock that the claim takes, not by the code only. |
| L7 | A step time is not a hold. A cover step can include the run of a retake outside the lock. | F46, F47 | Name the instrument in each figure: cover step or hold (the terms of the header). |
| L8 | The class of work in the queue is an input of the design. A hold has a scope. | F46, F47 | `packages` in HELD (LS2). |
