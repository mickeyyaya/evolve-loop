# Plan: the pipeline sees a stalled wave, stops it, and sizes the verification capacity before it widens the fleet

- **Status:** proposed, 2026-11-21.
- **Incident:** [2026-11-21-wave-185-verification-lock-stall.md](../incidents/2026-11-21-wave-185-verification-lock-stall.md). **Retrospective:** [wave-185-verification-lock-stall.md](../retrospectives/wave-185-verification-lock-stall.md).
- **Related plans:** [fleet-host-adaptive-window-2026-11.md](fleet-host-adaptive-window-2026-11.md), [wave-orchestrator-2026-10.md](wave-orchestrator-2026-10.md).
- **Verify-lock design:** the item `verify-lock-holder-gets-the-host-budget`. Its design document is on another branch, and I do not link it.
- **Addendum, 2026-11-30:** [section 12](#12-addendum-the-verify-lock-blocker-of-wave-195) gives the design for the verify-lock blocker of wave 195, and its line to component T1 of the throughput plan.

**Terms used throughout:**

- **Host verification lock:** the one `flock` file that serializes the floor coverage run and the ACS suite. The audit integration tier has a second lock file.
- **Lane budget:** the processors that `lanebudget.Procs` gives to each `go test`: `max(1, hostCPUs/width)`.
- **Stall:** a wave with live lanes and no ship for longer than a bound.
- **Shared fault:** one fault class that recurs in several lanes of one wave.
- **Brake:** the state that stops the pool from backfill (`loopchain.BrakeEngaged`).

## 1. Request

The operator said on 2026-11-21: "Why the brake doesn't work? When we bump into consistent failure, we need to pause all the tasks and fix the blocking issue first". Then: "Write the incident report and retrospective, improvement plan". The operator asked on 2026-11-20 for 12 lanes with host-adaptive sizing, shadow first. This plan must also say what blocks that goal.

## 2. Facts

| Id | Fact | Source |
|---|---|---|
| F1 | Wave 185 shipped 0 of 9 cycles in 5.7 hours at 8 lanes. Wave 184 shipped 5 of 8 at 4 to 5 lanes. | incident record, Results |
| F2 | The lock timed out 75 times in cycles 2582 to 2590, against 6 in cycles 2575 to 2580. Each timeout is a 15 minute wait. | `runs/cycle-*/abnormal-events.jsonl` |
| F3 | The lock holder gets `max(1, hostCPUs/width)` processors, so 1 at width 8 on 14 CPUs. | `go/internal/lanebudget/lanebudget.go:48-54` |
| F4 | Three runs take a lock. The floor coverage run (`build_floor_reviewer.go:329`) and the ACS suite (`acssuite.go:159`) share one file. The audit tier uses a second file (`go/internal/ciparity/tierscope.go:13`). | code reads |
| F5 | The audit tier ran `-race -p 1 -parallel 1` and hit the 10 minute timeout in cycles 2582, 2585, 2588 and 2589. | `runs/cycle-*/audit-fail-reason.json` |
| F6 | No breaker reads a stall. The zero-ship halt runs at the wave boundary (`cmd_loop_window.go:47`). The blocker breaker reads cycle failures. The system halt needs a signal from a cycle. | code reads |
| F7 | `LOOP_ORCH_LANE_STALLED` fired 9 times with `stall_minutes=30`. It has no reader that acts. | `.evolve/signals.ndjson` |
| F8 | The host window ran at shadow with `applied=false` and flipped 10 times between 4 and 5 lanes from 10:38Z to 11:45Z. It voted 7 to 8 at 13:55:06Z. | 25 `LOOP_ORCH_HOST_PRESSURE` signals |
| F9 | The wave latency budget was exceeded in 22 waves from 159 to 183. | `loop.warning` of 08:20:16Z |
| F10 | `ClassifySeat` returns `blocked` for a live idle session. An agy seat that waits on the lock looks idle. | `go/internal/bridge/panestream/seathealth.go:39-53` |
| F11 | Outside practice: alert on the symptom a user sees and keep causes on the dashboard. Queue duration is a stall signal in CI fleets. A breaker opens when recent failures pass a threshold in a window. `-parallel` defaults to GOMAXPROCS and `-p` limits the packages that run at the same time. | section 3 |

## 3. Outside survey

**P3.1** The Google SRE book chapter on monitoring says that a monitor answers what is broken (the symptom) and why (the cause). It advises to alert on the symptom and to keep cause data on dashboards. Cause alerts fit a limit that has no symptom before it is too late, such as quota or disk. [SRE book, chapter 6](https://sre.google/sre-book/monitoring-distributed-systems/).

A search summary also gave four properties of an alert: urgent, important, actionable and real. I did not verify that wording in the book.
*Implication:* "no ship for N minutes with live lanes" is a symptom alert for this fleet. The lock timeout and the lane stall are cause signals for the dashboard and for the trip reason.

**P3.2** GitLab alerts on CI job queue duration. Its runbook raises an alert when the p95 queue time passes 10 minutes, against a normal value below 2 minutes. [GitLab runbook](https://runbooks.gitlab.com/ci-runners/alerts/CiRunnersServiceQueuingQueriesDurationApdexSLOViolation/).

A GitLab incident review found about 55 hours to detect pipelines stuck in "running" with no active jobs, because no alert existed. [GitLab incident 21470](https://gitlab.com/gitlab-com/gl-infra/production/-/issues/21470). I read only the search summary of this source.
*Implication:* the wave 185 gap (3.8 hours at the console, 5.5 hours in total) is the same class. A time-based alert on queue or ship rate closes it.

**P3.3** The circuit breaker pattern opens when recent failures pass a threshold in a time window. It then waits. A half-open state tries a limited call before it closes. [Fowler](https://www.martinfowler.com/bliki/CircuitBreaker.html); [Azure architecture guide](https://learn.microsoft.com/azure/architecture/patterns/circuit-breaker).

My search found no source on a breaker for a CI fleet. The use here is synthesis.
*Implication:* the in-wave breaker counts a fault class over a window across lanes, opens by the brake, and closes by a console act. That is a half-open state with the console as the trial.

**P3.4** A mutex is a counting semaphore with one slot. A strict FIFO semaphore can let a large request at the head block small requests. A rule that lets later arrivals take free slots uses the resource more, but it can starve a large request.

The only source I found is a patent text, which I read as a snippet and not in full. [US 7,984,439](https://image-ppubs.uspto.gov/dirsearch-public/print/downloadPdf/7984439).
*Implication:* one lock slot with one processor is the least work-conserving choice. A lock with K slots, each with a budget of host divided by K, keeps the host full and keeps the cap on the load. This point is synthesis, and a measure must confirm it.

**P3.5** `go test -parallel` limits tests that call `t.Parallel` inside one test binary. It defaults to GOMAXPROCS. `-p` limits how many packages run at the same time. [go testflag man page](https://manpages.debian.org/unstable/golang-go/go-testflag.7.en.html); [Go issue 36741](https://golang.org/issue/36741).

I read search summaries of both sources.
*Implication:* the budget of a run is the product of `-p` and `-parallel`. The lane budget sets both to the same number, so a holder at 1 runs one test at a time. A holder with the host budget needs `-p` and `-parallel` set from the host divided by the slots.

## 4. Goals and non-goals

**Goals.**

1. A wave with live lanes and no ship stops within 60 minutes of its first stall signal. The bound is open (question 1).
2. One shared fault engages the brake without a person.
3. The verification run that holds the lock finishes in a time that is the same as at 4 lanes.
4. A width increase has a capacity measure that it passes first.

**Non-goals.** This plan does not change the audit rules or the ship gate. It does not remove the lock correctness: verification correctness outranks wave throughput ([internal-verifylock.md](../architecture/packages/internal-verifylock.md), Findings).

## 5. Candidate designs

| Design | What it is |
|---|---|
| A | Fix each mechanism: a budget for the holder, a lock-wait signal for the window, the in-wave brake, a stall watch and a capacity check. |
| B | Remove the host lock. Rely on the lane budget alone. |
| C | One verification service. Every heavy run of every lane goes to a queue and runs with the full host budget. |
| D | A lower fixed width, for example 4 or 5, and no other change. |

| Criterion (score 1 to 5, 5 is best) | A | B | C | D |
|---|---|---|---|---|
| Removes this stall at its cause | 4 | 3 | 5 | 3 |
| Sees the next stall of another cause | 5 | 1 | 2 | 1 |
| Host safety: no false RED from a loaded host | 4 | 2 | 5 | 4 |
| Throughput at width 8 or 12 | 4 | 3 | 4 | 2 |
| Size and time to land | 3 | 5 | 1 | 5 |
| Fits the 12 lane goal | 4 | 2 | 4 | 1 |
| Total | 24 | 16 | 21 | 16 |

The scores are my judgement from F1 to F11. They are not measured.

**Why A wins.** It is the only design that adds the missing control, a symptom check on the wave (F6, F7). B removes the lock waits. But the lock exists since ADR-0080, because two lanes plus the ACS run turned a 43 second suite into false REDs. B brings that failure back.

C is the best end state for capacity. It is a new service, and it needs its own design and proof. D is correct as the interim. It changes none of the controls.

**What we use of the others.** D runs now (5 lanes by policy). C stays a later option. What changes our mind: a measured wait with K slots at width 8 above the bound in two waves. Then open the design of C.

## 6. Decisions

| Id | Decision | Because | Rejected option and why |
|---|---|---|---|
| D1 | Run 5 lanes by policy until C1 lands. | F1, F2 | Stay at 8: 0 of 9 shipped. |
| D2 | Give the holder of each verification lock the host budget less a reserve for unlocked runs and LLM sessions. Consider K slots. | F3, F4, P3.4, P3.5 | Remove the lock (design B): it brings back false REDs. |
| D3 | Publish lock wait as a signal. The host window reads it as a pressure input. | F8 | Raise the CPU threshold of the window: the host is not full. |
| D4 | The in-wave breaker counts a fault class over lanes and a time window. It starts at shadow. | F6, F7, P3.3 | Lower the threshold of the wave zero-ship breaker: it runs at the wave boundary. |
| D5 | A stall trigger in the wave watch and the console: ships against wave age, and the rate of one abnormal event kind. | F7, P3.1, P3.2 | More polling by the console: the memory rule forbids it. |
| D6 | A width increase passes a capacity check first. Fleet-12 enforce needs it. | F1, F8 | A trust in the host window: it does not read the lock. |
| D7 | Seat health names a seat that waits on a lock. | F10 | A new health state without data: it needs the signal of D3. |
| D8 | One alert for the wave latency budget, with an owner and an action. | F9, P3.1 | Delete it: the budget breach is real. |
| D9 | The one-full-suite rule of the console becomes a check. | the retrospective, M3 | A stronger note: it did not stop three agents. |

## 7. Components

Each component maps to an inbox item, or says "needs an item" with a draft. The drafts are JSON files in `build/followups-w185/` of the session scratchpad. The console files them.

| Id | Component | Red test first | Item or draft |
|---|---|---|---|
| C1 | The holder gets the host budget. It covers the floor coverage run, the ACS suite and the audit tier. | with width 8 and the lock held, the `go test` argv of the holder carries the host budget and not `-p 1` | item `verify-lock-holder-gets-the-host-budget` (the tier lock is not named in its summary: add it at design review) |
| C2 | A lock-wait signal for each acquire, and the window reads it. | a shadow record shows that the window does not widen while the wait of the last window passes its bound | item `verify-lock-holder-gets-the-host-budget` |
| C3 | The in-wave brake on a shared fault. | a fixture wave whose lanes write one abnormal event kind past the bound engages the brake, and the pool launches no lane | item `in-wave-brake-trips-on-a-shared-fault` |
| C4 | A stall trigger in `evolve wave watch` and the console: ships against wave age, and the rate of one abnormal event kind. | a replay of the wave 185 log wakes the watch before 10:00Z, and a replay of wave 184 does not | needs an item: draft `wave-watch-wakes-on-a-stall` |
| C5 | Seat health names a seat that waits on the lock. | a live idle seat with a held lock file shows `waiting`, not `blocked` | item `verify-lock-holder-gets-the-host-budget` (its fix text) |
| C6 | One alert for the wave latency budget, with an owner and an action. | a replay of waves 159 to 183 gives one open alert and not 22 items | needs an item: draft `wave-latency-breach-alerts-once-with-an-owner` |
| C7 | A capacity check before a width increase, and a gate on fleet-12 enforce. | a width increase over the measured capacity is refused with the measure named | needs an item: draft `fleet-width-increase-needs-a-capacity-check` |
| C8 | The one-full-suite check of the console during a wave. | a second console full suite while a wave runs is refused with the reason | needs an item: draft `console-full-suite-guard-during-a-wave` |
| C9 | The related floor failure of cycle 2583. | a top-level test without `t.Parallel` is named, and the full suite runs 0 times | item `floor-runs-structure-guards-first-and-keeps-failure-detail` |

## 8. Order

1. D1: the 5 lane policy. It is a setting and it stops the loss now.
2. C1 and C2 together: they share one design review and one files list. They remove the cause.
3. C3 at shadow, then C4. They catch the next stall. C3 needs a replay of the wave 185 log, and C4 reads the same log.
4. C5, which needs the signal of C2.
5. C7, after C1 and C2 give a measure. Without a measure, the check has no input.
6. C6 and C8, in any order. They are small.
7. C3 to enforce, on a verified shadow record, never before.

## 9. Verification

| Goal | Measure | Before | Target |
|---|---|---|---|
| 1 | minutes from first stall signal to a brake or a wake | 288 minutes (09:09:43 to 13:58, by hand) | 60 minutes or less |
| 2 | brake engaged without a person in a replay | 0 | 1 in the replay of wave 185 |
| 3 | lock timeouts for each cycle at the same width | 8.3 (75 in 9 cycles) | at most 1, as in wave 184 (6 in 6 cycles) |
| 4 | width increase without a capacity record | allowed | refused |
| all | cycles shipped in a wave at width 8 | 0 of 9 | at or above wave 184 (5 of 8) |

Each target needs one measured wave, as the acceptance of the items says.

## 10. Risks

| Risk | Control |
|---|---|
| A holder with the host budget loads the host and brings back false REDs. | The budget leaves a reserve. C2 feeds the window. A measured wave runs before the width goes up. |
| The in-wave breaker trips on normal signal volume and stops good waves. | It starts at shadow. The acceptance replays waves 184 and earlier and requires no trip. |
| The stall trigger repeats the alert fatigue of S5. | One alert for each wave, with an owner and an action (C6). |
| K slots starve a large run (P3.4). | Open question 2. |
| The audit tier lock is a second lock and C1 misses it. | The design review of C1 lists each lock file. |

## 11. Open questions

1. What bound for "no ship with live lanes"? A start value of 60 minutes is my guess. Wave 184 and earlier waves give the real spread of the first ship.
2. How many slots K? The item names the option. It needs a measure of one holder at the host budget against two.
3. Does the audit tier timeout come only from the budget? Run the tier on a quiet host to find out.
4. Why does the host window flip between 4 and 5? It needs a hold time. This is a follow-up of the shadow data.

## 12. Addendum: the verify-lock blocker of wave 195

- **Date:** 2026-11-30. **Status:** built on the branch `cl/verify-lock-fifo-blocker` in two slices. Decisions D10 to D25 and tests AT2, AT3, AT7, AT8 and AT9 are in place. The measured wave of section 12.5 has not run. Questions 5 to 11 stay open.
- **Items:** `verify-lock-wait-bound-under-load`, the blocker, whose acceptance asks for "the chosen design". `throughput-t1-cpu-token-semaphore`, component T1 of the throughput plan.
- **Related documents, not on `main` at the time of writing:** the wave 194 incident record `docs/incidents/2026-11-29-wave-194-verify-lock-contention.md`, on the branch `cl/wave-194-incident-records`. The throughput plan `docs/plans/pipeline-throughput-10x-2026-11.md`, in PR #1950.
- **Package note:** [internal-verifylock.md](../architecture/packages/internal-verifylock.md).

**Terms used in this section:**

- **Waiter:** a run that asks for the host verification lock while another run holds it.
- **Ticket:** one file for each waiter, in a queue folder beside the lock file. The waiter holds a `flock` lock on its ticket.
- **Queue head:** the oldest ticket whose owner is alive.
- **Old bound:** `MaxWait`, 15 minutes (`go/internal/verifylock/verifylock.go:26`).
- **Unserialized run:** a verification run that starts without the lock, beside the holder.

### 12.1 Problem

Wave 195 stopped at 2026-11-30 12:49Z. Step A4 of `evolve wave checkin` read BRAKE. Wave 194 stopped on the same fault. The next wave starts only after the fix merges.

| Id | Fact | Source |
|---|---|---|
| F12.1 | A4 read "verify-single-flight-unavailable: 18 event(s) in 11 cycle(s); SHARED FAULT". The threshold is 15 events of one kind in 3 cycles. A2 read 10 of 19 cycles shipped, at 0.74 ships per hour. | the console capture of the check-in at 12:48Z |
| F12.2 | At 12:38:10Z the wave watch named 16 events in 10 cycles, from cycle 2723 to cycle 2741. | the console capture of the wave watch |
| F12.3 | Of the 18 events, 15 come from build floors and 3 from ACS suites. 13 events name the 15m0s bound. 5 events have the short text `verifylock: context deadline exceeded`. The times are from 00:55:43Z to 12:42:22Z. | a `jq` tally of `abnormal-events.jsonl` in `.evolve/runs/cycle-2723` to `cycle-2745` |
| F12.4 | The signal streams of the same cycles hold 94 `HOST_VERIFY_LOCK_WAIT` signals in 17 cycles: 87 `acquired` and 7 `unserialized`. Each `unserialized` wait is 900 s. | a `jq` tally of `signals.ndjson` in the same folders |
| F12.5 | Of the 87 acquired waits, 51 are 0 s. The p90 (nearest rank) is 429 s. The longest is 754.8 s for a build floor and 608.1 s for an ACS suite. The 94 waits add up to 4.47 h. | the same tally |
| F12.6 | Wave 194 had 53 events in 14 cycles, and 43 of them came from 10 cycles of the wave itself. The console engaged the brake at 16:51:48Z on 2026-11-29. | the wave 194 incident record, Summary and Timeline |
| F12.7 | `AcquireAt` tries `flock` with `LOCK_NB`, and it sleeps 250 ms between two tries. No waiter knows of another waiter. | `verifylock.go:20`, `:65-84` |
| F12.8 | `acquireWithin` sets a 15-minute deadline. When that deadline ends and the context of the caller is live, it returns "no turn at the host verification lock within the 15m0s wait bound, so this run goes unserialized". | `verifylock.go:26`, `:36-44` |
| F12.9 | The kernel releases a `flock` lock at the last close of the file. A process exit frees each descriptor of the process. Go opens each file with `O_CLOEXEC`, so a `go test` child does not keep the lock. | `man 2 close`, `man 2 flock`; `$GOROOT/src/os/file_unix.go:261` of Go 1.27.2 |
| F12.10 | The `go test` run of a floor holder has `-timeout 20m` for each test binary, and its context bounds the whole run. An ACS holder has `go_timeout_s` from policy (default 60 s) and a `WaitDelay` of 30 s. | `go/internal/core/build_floor_reviewer.go:296`, `:402`; `go/internal/addedtests/budget.go:3`; `go/internal/acssuite/acssuite.go:32`, `:281`, `:286-294` |
| F12.11 | The ship window has a FIFO ticket queue. A ticket name is the enqueue time in nanoseconds, a sequence and the pid. The head is the first ticket of a live pid. A peer removes the ticket of a dead pid. | `go/internal/shipwindow/shipwindow.go:120`, `:200-217`, `:253-263` |
| F12.12 | The sandbox of a linked-worktree pane grants a write to the lock file only, not to its folder. | `go/internal/bridge/sandbox_paths.go:78-80` |
| F12.13 | `evolve wave suite` claims the one console suite slot while a wave runs. Its `go test ./...` takes no host verification lock. | `go/cmd/evolve/cmd_wave_suite.go:30-44` |
| F12.14 | `runCoverPass` reads each error of `go test` as `coverStatusTestsFailed`. This includes the error of a context that ended. | `build_floor_reviewer.go:401-409` |

*Implications:*

- The poll gives no order (F12.7). After a release, the first waiter that tries wins the lock. A waiter can lose each turn and starve (synthesis).
- A dead holder does not block a waiter (F12.9). The next try gets the lock, 250 ms or less later. So the old bound protects only against a live holder, and a live holder has its own bounds (F12.10).
- The old bound does not end the work. It starts a second heavy run beside the holder (F12.8, section 12.1.1). The extra load makes each floor slower, so more waits pass the bound. This is a positive feedback loop (synthesis). The wave 194 record gives the same chain.

#### 12.1.1 The callers of the bounded wait

`evolve code callers acquireWithin` gave one production caller, `go/internal/verifylock/observer.go:21`. The code index was 34 commits behind `origin/main`, and it did not resolve the calls of a method. So a text search of `go/` for `.AcquireWithin(` and `verifylock.MaxWait` found the two callers of this table.

| Caller | Wait | What it does after the error |
|---|---|---|
| The coverage pass of the build floor, `firstCoverPass` (`build_floor_reviewer.go:329-338`) | `coverLockWait`, which is `MaxWait` (`:293`), and the context of the floor | It writes the abnormal event `verify-single-flight-unavailable` and a WARN line (`:454-463`). Then it runs the coverage pass at the lane share `lanebudget.Current()` (`:322`, `:348`), beside the holder. |
| The ACS suite, `acquireSuiteLock` (`acssuite.go:160-168`) | `suiteLockWait`, which is `MaxWait` (`:36`), and `context.Background()` | It writes the same event and a WARN line (`:170-183`). Then it runs the suite at `lanebudget.ShareFor(false)` (`:165`), beside the holder. |
| `Observer.AcquireWithin` (`observer.go:21-26`) | the wait of its caller | It emits `HOST_VERIFY_LOCK_WAIT` with `outcome=unserialized` at WARN (`:28-38`). |

Two other places name the bound. The remediation hint of the event names `verifylock.MaxWait` (`go/internal/dispatchevents/events.go:180`). The integrity surface lists `coverLockWait = verifylock.MaxWait` as a gate guarantee (`go/internal/guards/integrity_surface.go:109`).

Seven tests pin the fallback:

- `TestAcquireWithin_AWaiterBehindAHeldLockGivesUpAtTheBoundAndSaysSo` and `TestMaxWait_EndsBeforeAHungHolderUsesItsWholeGoTestBudget` (`go/internal/verifylock/bounded_wait_test.go:13`, `:68`);
- `TestObserverAcquireWithin_AWaitThatEndsAtTheBoundIsAWarnOfOutcomeUnserialized` (`go/internal/verifylock/observer_test.go:52`);
- `TestScopedCoverFunc_BehindAHeldLockWaitsOnlyItsBoundThenRunsUnserialized` and `TestCoverLockWait_IsTheSharedVerificationWaitBound` (`go/internal/core/floor_cover_lock_wait_test.go:14`, `:45`);
- `TestAcquireSuiteLock_BehindAHeldLockWaitsOnlyItsBoundThenRunsUnserialized` and `TestSuiteLockWait_IsTheSharedVerificationWaitBound` (`go/internal/acssuite/suite_lock_wait_test.go:11`, `:36`).

**Limits of the evidence.**

- No record holds the time that each run held the lock. The wave 194 record states the same gap.
- 13 events name the bound, but the streams hold only 7 `unserialized` signals (F12.3, F12.4). This section does not explain the difference (question 6).
- No test and no controlled rerun proves the feedback loop. It is synthesis from the code and the counts.

### 12.2 Candidate designs

| Design | What it is |
|---|---|
| A | Remove the unserialized fallback for a wait. Each waiter takes a ticket in a FIFO queue beside the `flock` file. The context of the caller and the bounds of the holder end a wait. |
| B | Build all of T1 now: a FIFO semaphore of CPU tokens, in shadow first, as its item states. |
| C | Keep the fallback, and raise `MaxWait`, for example to 19 minutes. |
| D | Use the lease of the ship window (F12.11) as the verification lock. |
| E | Keep the fallback. Pool admission holds the backfill while the host load for each core is over a threshold. This is option (b) of the item. |
| F | Keep the fallback. `evolve wave suite` takes the host lock. This is option (c) of the item. |

| Criterion (score 1 to 5, 5 is best) | A | B | C | D | E | F |
|---|---|---|---|---|---|---|
| Ends the feedback loop now | 5 | 2 | 1 | 5 | 2 | 1 |
| No waiter starves | 5 | 5 | 1 | 5 | 1 | 1 |
| Host safety: no false RED from an overlap | 5 | 4 | 1 | 4 | 3 | 3 |
| Lane time at width 5 | 3 | 4 | 3 | 3 | 2 | 3 |
| Size and time to land | 4 | 1 | 5 | 3 | 3 | 4 |
| One design line with T1 | 5 | 5 | 1 | 2 | 2 | 3 |
| A long wait and a hung holder are visible | 4 | 4 | 2 | 4 | 3 | 3 |
| Total | 31 | 25 | 14 | 26 | 16 | 18 |

The scores are my judgement from F12.1 to F12.14. They are not measured.

**Why A wins.** A removes the cause of the loop: no wait starts a run beside the holder. It keeps the `flock` as the one truth of liveness (F12.9). It also adds the order that the poll does not have (F12.7). A is the first slice of T1, so the two items keep one design line (section 12.4).

**Why not B now.** The T1 item starts in shadow, and in shadow "the old lock still decides" (its acceptance 4). T1 also depends on T0, and its token count needs the `testrusage` data of T0. So B keeps the fallback until enforce, and the waves stay braked for that time. B is the target, and A is its first slice.

**Why C is rejected.** C keeps the bypass, so the loop of section 12.1 stays. C only moves the point where a wait becomes an A4 event. Fewer events reach A4, and the brake reads OK while the same overlap runs. That is a timeout raise that hides the signal of a fault, and it weakens a gate: `integrity_surface.go:109` lists the bound as a gate guarantee.

The tail of the waits is not known, because 13 waits passed 900 s (F12.3). The pin at `bounded_wait_test.go:68-76` keeps the bound below 20 minutes, so C gets at most 5 more minutes. C also keeps the starvation.

**Why not D.** The lease of D is a file, not a kernel lock. D finds a dead holder by its pid and a heartbeat, and a reused pid makes a dead owner look alive. D also adds a heartbeat to each verification run. A takes the ticket idea of D, and keeps `flock` as the test of liveness.

**Why not E or F.** Both keep the fallback, so both keep the loop. At 12:48Z the A8-load step read OK, with a lowest sample of 0.37 per core in 60 samples of 15 minutes. So a load gate at that threshold did not see this fault in that window (synthesis). F puts the console load in the queue, and decision D22 of A takes that part.

**What changes our mind.** The measured wave of section 12.5 decides. If it ships less than 0.74 per hour (F12.1) and its top wait is the lock, start the enforce work of T1.

### 12.3 Decisions

| Id | Decision | Because | Rejected option and why |
|---|---|---|---|
| D10 | A wait at the host verification lock has no bound of its own. A waiter past 15 minutes keeps its place. | F12.8, F12.9, F12.10 | The 15-minute bound with a bypass: it feeds the loop of section 12.1. |
| D11 | Each waiter takes a ticket in the folder `evolve-verify.queue` beside the lock file. Only the queue head tries the lock. | F12.7, F12.11 | The plain poll: it gives no order, and a waiter can starve. |
| D12 | A waiter holds a `flock` lock on its ticket. A peer removes a ticket whose lock it can take. | F12.9 | The pid test of the ship window: a reused pid keeps a dead ticket alive. |
| D13 | A waiter writes its ticket under a temporary name, locks it, and then renames it into the queue. | synthesis | A ticket that is visible before its lock: a peer can remove it as dead. |
| D14 | A ticket name is the enqueue time in nanoseconds, a sequence and the pid, as in the ship window. | F12.11 | A counter file: it needs its own lock and a repair for a dead owner. |
| D15 | When the context of the caller ends, the waiter removes its ticket, and the run does not start. | F12.3, F12.14 | A run with a dead context: it fails at once and reads as a test failure. |
| D16 | An unusable lock keeps the current path: the abnormal event, the WARN line and a run at the lane share. | F12.12, `events.go:180` | A red floor: a missing sandbox grant then stops every lane. |
| D17 | The holder writes a JSON record into the lock file: pid, source, cycle and start time. | section 12.3.3, last row | No record: a person cannot name a hung holder. |
| D18 | The note of a waiter gives the wait, the queue position and the holder. | F12.7, D17 | The current note: it gives only the wait (`verifylock.go:75`). |
| D19 | At 15 minutes, a waiter emits `HOST_VERIFY_LOCK_LONG_WAIT` (WARN) once and keeps its place. | F12.4, `cmd_loop_hostpressure.go:208-214` | A new abnormal event: A4 then brakes on a long queue that has no fault. |
| D20 | `HOST_VERIFY_LOCK_WAIT` keeps one signal for each acquire, with new outcomes and two new fields. | F12.4 | A signal for each try: it fills the stream. |
| D21 | The release emits `HOST_VERIFY_LOCK_HELD` with `held_ms`. | the limits of section 12.1.1 | No hold time: the queue and T1 have no measured service time. |
| D22 | `evolve wave suite` takes a ticket in the same queue while a wave runs. | F12.13; the item, acceptance 3 | A separate slot: the console load stays outside the queue. |
| D23 | The sandbox of a linked-worktree pane gets a write grant for the queue folder. | F12.12 | No grant: a pane cannot take a ticket, and D25 then runs. |
| D24 | The change enforces at once, with no shadow and no policy mode. | section 12.3.4 | A shadow: it keeps the bypass, and the bypass is the fault. |
| D25 | A waiter that cannot write its ticket prints one WARN line that names the queue folder and the error. It then polls the lock without order, as before D11. It stays serialized and the acquire does not fail. | F12.12; D23 | A failed acquire: a sandbox that denies the queue folder then stops every lane. |

#### 12.3.1 The steps of a waiter

1. Write a ticket under a temporary name, lock it, and rename it into the queue folder.
2. Read the queue folder in name order. Remove each older ticket whose lock you can take.
3. If your ticket is the first live ticket, try the lock file with `LOCK_NB`.
4. If the try succeeds, remove and close your ticket, write the holder record, and return the release.
5. If the try fails, or your ticket is not first, sleep 250 ms and go to step 2.
6. When the context ends, remove and close your ticket. Return an error that gives the position and the wait.

Step 2 makes the queue heal itself. A waiter that the system kills loses its ticket lock at its exit (F12.9), so the next reader removes its ticket.

#### 12.3.2 Notes and signals

The text in this table is the proposed text. `<path>` is the lock path.

| Moment | stderr line | Signal |
|---|---|---|
| after 5 s, then each 60 s | `[verify] single-flight: wait 6m0s for the host verification lock, queue position 2 of 3, holder build-floor cycle 2741 pid 4242 for 9m12s — <path>` | none |
| at 15 minutes, once | `[verify] WARN: wait 15m0s at queue position 1 of 2; the caller keeps its place in the queue; holder build-floor cycle 2741 pid 4242 for 22m3s — <path>` | `HOST_VERIFY_LOCK_LONG_WAIT`, WARN; fields `source`, `position`, `queue_len`, `holder_pid`, `holder_source`, `holder_cycle`, `held_ms` |
| the acquire | none | `HOST_VERIFY_LOCK_WAIT`, INFO; `outcome=acquired`, `wait_ms`, and `position` and `queue_len` at entry |
| the context ends | `[verify] WARN: the context of the caller ended at queue position 2 of 3 after a wait of 11m4s, so the caller did not get the lock — <path>` | `HOST_VERIFY_LOCK_WAIT`, WARN; `outcome=abandoned` |
| an unusable lock | the current WARN line of each caller | `HOST_VERIFY_LOCK_WAIT`, WARN, `outcome=unserialized`; and the abnormal event `verify-single-flight-unavailable` |
| the release | none | `HOST_VERIFY_LOCK_HELD`, INFO; fields `source`, `held_ms` |

`HOST_VERIFY_LOCK_LONG_WAIT` has no `wait_ms` field. The host window adds the `wait_ms` of each `HOST_VERIFY_LOCK_WAIT` signal (`cmd_loop_hostpressure.go:208-214`), and one name for one field keeps each wait counted once. After this change, the outcome `unserialized` and the abnormal event come only from an unusable lock, and A4 still counts them.

#### 12.3.3 The bounds on a holder

| Holder state | Bound | Source |
|---|---|---|
| Dead: the process exited | The kernel frees the lock. The queue head gets it at its next try, 250 ms or less later. | F12.9 |
| Live, in a hung test of a build floor | `-timeout 20m` ends the test binary. | F12.10 |
| Live, in a long floor of many packages | The context of the floor ends the run. | `build_floor_reviewer.go:402` |
| Live, in a hung ACS suite | `go_timeout_s` and the `WaitDelay` of 30 s. | F12.10 |
| Live, hung outside `go test` | This design gives no mechanical bound. The note and the signal of D19 name the holder pid, and step A5 of the check-in reads the stalled lanes. | D17, D19 |

#### 12.3.4 Why the change enforces at once

- In wave 195, 87 of 94 acquires took the lock (F12.4). The change keeps that path and adds the order. It removes only the 7 bypasses.
- A shadow cannot show "wait, do not bypass" while the bypass runs. The bypass is the fault that stopped two waves.
- The change adds no gate verdict. The floor and the ACS verdict keep their rules, so the change adds no source of a false RED.
- The wave brake is the measurement: one full wave at width 5 with A4 OK, as acceptance 2 of the item states.
- To roll back, revert the change. A policy mode for a fallback is a feature flag, and the project rules forbid it.

**Consequences.**

- Good: no wait starts a run beside the holder. No waiter starves. The note names the holder.
- Bad: a lane that ran unserialized before now waits for its turn. Lane time at the lock can go up until T1 adds tokens.
- Bad: a holder that hangs outside `go test` blocks the queue until a person acts.

#### 12.3.5 The files of the build

- `go/internal/verifylock/verifylock.go` and a new queue file in the same package: D10 to D18. Remove `MaxWait` and `acquireWithin`.
- `go/internal/verifylock/observer.go` and `go/internal/signalcenter/registry.go:62`: D19 to D21.
- `go/internal/core/build_floor_reviewer.go`: remove `coverLockWait`, and D15 for the floor.
- `go/internal/acssuite/acssuite.go`: remove `suiteLockWait`.
- `go/internal/dispatchevents/events.go:180` and `go/internal/guards/integrity_surface.go:109`: the hint and the rationale text.
- `go/cmd/evolve/cmd_wave_suite.go`: D22. `go/internal/bridge/sandbox_paths.go`: D23.
- [internal-verifylock.md](../architecture/packages/internal-verifylock.md): the Design and Invariants text of the bounded acquire.

### 12.4 The line to T1

- T1 keeps the queue, the ticket liveness, the notes and the signals of D11 to D21.
- T1 replaces the one lock slot with a pool of token slots. The queue head asks for k tokens, and it gets them when k slots are free.
- The ticket then carries k, so the queue stays FIFO for requests of different sizes. P3.4 of this plan gives the trade-off.
- The policy mode of T1 (lock or semaphore, shadow or enforce) then selects one slot or the token pool. This build adds no mode.
- For one slot, this build meets acceptance 1 and 2 of the T1 item: FIFO order, and no unserialized run past 15 minutes. T1 keeps its acceptance 3 to 5.

**The item that the build closes.** The build closes `verify-lock-wait-bound-under-load`:

- Acceptance 1 and 3 are tests of this build (AT2, AT3 and AT7).
- Acceptance 2 is the measured wave of section 12.5.
- Acceptance 4 is the item `wave-checkin-abnormal-step-counts-only-events-of-the-wave`. Its tests are on `main` (`go/acs/cycle2727/predicates_test.go:74`).

`throughput-t1-cpu-token-semaphore` stays open (question 9).

### 12.5 Acceptance tests, red first

| Id | Test (behavior) | Red on the current tree because | Package |
|---|---|---|---|
| AT1 | Two waiters queue behind a holder, the second half a poll interval after the first. In 20 rounds, the first waiter gets each grant first. | The poll gives no order (F12.7). Each round is close to a coin toss, so 20 rounds in order by chance are unlikely (synthesis). | `verifylock` |
| AT2 | A floor waits behind a held lock, with the long-wait mark set to 100 ms. It starts no `go test` until the holder releases. It prints the WARN line of D19 and writes no `verify-single-flight-unavailable` event. | The floor runs unserialized at the bound (`floor_cover_lock_wait_test.go:14-43`). | `core` |
| AT3 | The test of AT2, for an ACS suite. | The suite runs unserialized at the bound (`suite_lock_wait_test.go:11`). | `acssuite` |
| AT4 | A child process takes the lock, and the test kills that child by its pid. The waiter gets the lock within 1 s. | Not red: this is a guard. The current tree passes it (F12.9). | `verifylock` |
| AT5 | A child process takes a ticket, and the test kills that child by its pid. A later waiter gets the lock at the release of the holder. | No queue exists. | `verifylock` |
| AT6 | A holder and two waiters, with the note interval set to 50 ms. The second waiter prints "queue position 2 of 2" and its wait. | The note gives no position (`verifylock.go:75`). | `verifylock` |
| AT7 | A wave is live and a lane holds the lock. `evolve wave suite` starts no `go test ./...` until the lane releases. | The suite takes no host lock (F12.13). | `cmd/evolve` |
| AT8 | The context of a floor ends in the queue. The floor returns `coverStatusPlumbingError`, starts no `go test`, removes its ticket and emits `outcome=abandoned`. | The floor starts the run with the dead context (F12.14). | `core` |
| AT9 | Each acquire emits one `HOST_VERIFY_LOCK_WAIT` with `position` and `queue_len`. Each release emits one `HOST_VERIFY_LOCK_HELD` with `held_ms`. | The fields and the code do not exist. | `verifylock` |

**Mutation probes.**

1. Put back a bound that returns an error: AT2 and AT3 fail.
2. Let each waiter try the lock: AT1 fails.
3. Remove the removal of dead tickets: AT5 fails.

**The pins.** The seven tests of section 12.1.1 change with this design. A stricter test of this table replaces each one. The build does not delete a pin to make the floor green. The entry of the swapped variable at `go/internal/core/parallel_default_test.go:225` changes with them.

**The measured wave.** Run one full wave at width 5 after the merge. The targets:

- A4 reads OK.
- No `unserialized` outcome comes from a wait.
- The `HOST_VERIFY_LOCK_WAIT` waits are compared with F12.5, and the `held_ms` values give the service time of the queue.

### 12.6 Open questions

5. Which deadline does the context of a build floor carry? 5 of 18 events ended at the deadline of the caller (F12.3). D15 makes that deadline the outer bound of a floor wait.
6. Why do 6 of the 13 bound misses have no `unserialized` signal in the cycle streams (F12.3, F12.4)? AT9 covers the acquire, but not a nil signal center.
7. Does the operator accept D23? It widens the write grant of a pane sandbox, and that grant is a protected surface. **Answered on 2026-11-30: yes.** The operator approved D23.
8. Does the console accept D22? A full suite holds the lock for a long time, and the lane floors wait behind it. **Answered on 2026-11-30: yes.** The console full suite waits in the same FIFO order as each lane floor.
9. Does the console edit the T1 item, so that its acceptance 1 and 2 cite this build? **Answered on 2026-11-30: yes.** The console edits the item when this build merges.
10. D16 keeps an unserialized run for an unusable lock. Is a red floor the better answer when the sandbox grant is missing? **Answered on 2026-11-30: no.** An unusable lock is a fault of the host. D16 keeps the loud event and the run, and D25 keeps a waiter with no ticket serialized.
11. The build removes `coverLockWait`, which `integrity_surface.go:109` names as a gate guarantee. Does that change need the operator, as a change of gate configuration? **Answered on 2026-11-30: yes, and the operator approved the removal.** The replacement guarantee is FIFO order with no unserialized run, and stricter tests pin it.
