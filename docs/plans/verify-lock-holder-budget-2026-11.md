# Plan: the run that holds the host verification lock gets the host CPU budget

- **Status:** proposed, 2026-11-21.
- **Research:** none. The facts below come from the live wave 185 and the code. **Decision:** none. The rule is one formula in one package.
- **Related:** [internal-verifylock](../architecture/packages/internal-verifylock.md), [internal-lanebudget](../architecture/packages/internal-lanebudget.md), [signal-codes](../architecture/signal-codes.md).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)
11. [Addendum 2026-11-29: the budget of the integration tier](#11-addendum-2026-11-29-the-budget-of-the-integration-tier)

## 1. Request

The inbox item `verify-lock-holder-gets-the-host-budget`, from the operator on 2026-11-21:

> "The run that holds the host verification lock gets the host CPU budget, and lock waits feed the fleet window."

The operator braked the fleet until this lands. This plan covers two parts: the budget of the holder, and one signal for each acquire. The fleet window input and the seat-health label are follow-up items.

A worked example. The host has 14 CPUs and the fleet has 8 lanes. Lane A holds the lock and runs the coverage pass. It runs `go test -p 1 -parallel 1` with `GOMAXPROCS=1`. Seven other lanes wait at the lock, and each waits up to 15 minutes.

## 2. Facts

| Id | Fact | Source |
|---|---|---|
| F1 | One hub flock serializes the coverage pass of the build floor and the ACS suite. The wait bound is `MaxWait`, 15 minutes. After it, the run goes unserialized and writes `verify-single-flight-unavailable`. | `go/internal/verifylock/verifylock.go:26,36-44` |
| F2 | The two callers are `firstCoverPass` and `acquireSuiteLock`. | `go/internal/core/build_floor_reviewer.go:329`, `go/internal/acssuite/acssuite.go:159` |
| F3 | Each lane gets `max(1, hostCPUs/width)` for `-p`, `-parallel` and `GOMAXPROCS`. | `go/internal/lanebudget/lanebudget.go:48-64` |
| F4 | The coverage pass takes its argv and its environment through `lanebudget.Args` and `lanebudget.Env`. So the one holder runs at 14/8 = 1 CPU. Seen live on 2026-11-21: `go test -p 1 -parallel 1 -tags integration -coverprofile ./cmd/evolve`. | `go/internal/core/build_floor_reviewer.go:296,393` |
| F5 | The per-package unit runs of the floor take no lock and keep the lane budget. This is the decision of 2026-10-21. | `docs/architecture/packages/internal-verifylock.md` |
| F6 | Wave 185 had 8 lanes and 0 of 9 shipped. It had 75 `verify-single-flight-unavailable` events in cycles 2582 to 2590 (first count: 73). Wave 184 had 4 to 5 lanes: 6 events. | the console, 2026-11-21 |
| F7 | No event states how long an acquire waited. The wait is not measured. | `go/internal/dispatchevents/events.go:171` |
| F8 | A second lock, `integration-tier.lock`, serializes the retakes of the integration tier. The audit gate takes it in `retake` and the build floor takes it in its floor retake. The first try of each runs unlocked at the lane share, by design. In wave 185 the audit gate ran `-race -p 1 -parallel 1` and eight audit FAIL signals report the 10 minute test timeout of `go/cmd/evolve` (601 s). The retake lock timed out in cycles 2586 and 2589. | the console, 2026-11-21; `go/internal/ciparity/tierscope.go:11-13`, `go/internal/phases/audit/ciparitygate/tier.go:95-101`, `go/internal/core/build_floor_retake.go:118-124` |

*Implication of F3, F4 and F6:* the lock lets one run work while the others wait, and the one run uses 1/14 of the host. The lock holds the queue for the length of a 1 CPU run. The wait bound then expires, and the runs go unserialized anyway.

*Implication of F5:* only the locked run can use more than the lane share. The other runs of the other lanes still need their lane share.

## 3. Goals and non-goals

Goals:

1. The run that holds the lock gets a CPU budget of the host less the share of the other lanes. At width 8 on 14 CPUs it gets 7, not 1.
2. Each acquire emits one signal with the wait time.
3. The budget rule has one home: `lanebudget`.

Non-goals:

- The integration-tier retakes under `integration-tier.lock` (F8). See decision D8.
- No change to the wait bound or to the lock file.
- No change to the unlocked per-package runs.
- The lock wait as an input of the fleet window, and the seat-health label: two follow-up inbox items.

## 4. Candidate designs

Score each criterion from 1 (poor) to 3 (good).

| Criterion | A: host less the other lanes | B: K slots, host / K | C: the full host | D: live load reading |
|---|---|---|---|---|
| Holder speed | 3 | 2 | 3 | 2 |
| The other lanes keep their share | 3 | 2 | 1 | 2 |
| One home, no new constant | 3 | 1 | 3 | 1 |
| Size of the change | 3 | 1 | 3 | 1 |
| Testable without a real host | 3 | 2 | 3 | 1 |
| Total | 15 | 8 | 13 | 7 |

- **A.** The holder gets `hostCPUs - (width - 1) * laneShare`, never below the lane share. The other lanes run unlocked package runs at their lane share. So the holder gets what they leave. Results: width 8 gives 7, width 4 gives 5, width 1 gives 14.
- **B.** The lock has K slots. Each holder gets host / K. It needs a new lock design, a new constant K and a new slot protocol. It also lets K suites run at the same time. A suite on a loaded host gave false REDs (the batch halt in the verifylock note).
- **C.** The holder gets all CPUs. It is the simplest, and it oversubscribes the host when the other lanes run package units. Width 8 gives 14 + 7 = 21 CPUs of demand.
- **D.** The holder reads the load average and takes the free CPUs. It makes the argv depend on a reading that changes while the run starts. A test needs a fake load source, and the reading lags the real load.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The holder budget is `HolderProcs(hostCPUs, width)`. A width below 1 gives 0. Else it is `max(laneShare, hostCPUs - (width - 1) * laneShare)`. `Holder()` reads the width like `Current()` does, through one shared `laneWidth()`. | F3, F4, F5, and the scores of A | B: new lock design and a new constant. C: demand of 21 CPUs at width 8. D: unstable input. |
| D2 | The holder share is an explicit value. The caller asks `lanebudget.ShareFor(held)` after the acquire. It gets `Holder()` when it holds the lock, else `Current()`. It passes the value to the existing seams: `ArgsFor`, `EnvFor` and `scopeShare`. | F2, F5, and review finding H1: a run that did not get the lock never gets the value | A context mark: ACS has no context to carry it, and `Current()` stays a second way to read the share. A global flag: it also lifts the unlocked runs. |
| D3 | A console run (no fleet width) keeps a share of 0. | F3: a console run has no width | A holder share for the console: the console has no budget to lift. |
| D4 | `verifylock.Observer.AcquireWithin` measures the wait and emits one `HOST_VERIFY_LOCK_WAIT` signal in module `host`. Fields: `source`, `wait_ms`, `outcome` (`acquired` or `unserialized`). `AcquireAt` and `Acquire` stay free of it. The free `AcquireWithin` becomes the unexported body behind the observer, so each bounded acquire emits the signal. | F7. The module `host` exists and its prefix fits the code. | A new module `verify`: a closed-set entry for one code. A `dispatchevents` event: it is an abnormal-events log, not the signal center. |
| D5 | The floor uses `ReviewInput.Signals`. The ACS suite takes `Options.Signals`, and the audit phase passes its own center. A center is built only at the two process roots, and a guard test pins that. A manual `evolve acs` run passes no center and emits no signal. | Review finding H2: a nil center emits nothing, and a unit test with an injected center passes. The test of the audit phase proves the wiring. | A center built inside `acssuite`: the root guard test refuses it. A new field from the composition root of `evolve acs`: no production lock holder runs there. |
| D6 | The existing `verify-single-flight-unavailable` event stays. | The wave statistics of F6 read it. | Replace it: it breaks the baseline of the acceptance check. |
| D7 | No shadow stage, and a measured wave with a revert threshold. See section 8. | The change can move a verdict through `-parallel` (review finding H3). | A shadow of the budget: a shadow compares verdicts, and the budget has no second verdict to compare. |
| D8 | Three paths take a lock. Two take the verify lock: the floor coverage pass and the ACS suite. This change gives them the holder share. The third is the retake of the integration tier under `integration-tier.lock`, in the audit gate and in the build floor. It keeps the lane share, and a follow-up item owns it. | F8: the tier lock is a second lock with its own holder. A holder of each lock at the host budget asks for more than the host. The first try, which has the 601 s timeouts, runs without a lock, so the holder rule does not reach it. | The same rule for the tier lock now: two holders at 7 CPUs plus the other lanes ask for 20 CPUs on 14. One budget over both locks needs its own design. Amended by D11 (section 11.4). |

*Consequence of D1:* the holder budget is never below the lane share. It is at most the host. A lane at width 8 gets 7 CPUs for the coverage pass, 7 times the old value. The share sets `-p`, `-parallel` and `GOMAXPROCS` to the same number. So the product of the flags is a cap per flag, not a CPU count. The same model holds today at width 2, where a lane gets 7.

*Condition that changes the decision:* a measured wave shows a load above the host size during a locked run. Then add a reserve term for the LLM sessions. D1 has no reserve, because no measurement of it exists.

## 6. Components

| Id | Component | Red test first | Owner |
|---|---|---|---|
| C1 | `lanebudget.HolderProcs`, `Holder`, `ShareFor`, and the shared `laneWidth` | `TestHolderProcs_*`: width 8 on 14 CPUs gives 7, width 4 gives 5, width 1 gives 14, a width below 1 gives 0. `TestShareFor_*`: held gives the holder share, not held gives the lane share | `go/internal/lanebudget` |
| C2 | `verifylock.Observer.AcquireWithin`: wait time and one signal | `TestObserver_*`: a held lock gives a wait above 0 and one signal. An unserialized run gives `outcome=unserialized` | `go/internal/verifylock` |
| C3 | The floor passes the share to `coverPass` and `coverTestArgs`. The retake outside the lock keeps the lane share. | The real runner: width 8 and the lock held, the argv of the holder has `-p 7` and `GOMAXPROCS=7`. The retake has `-p 1`. A run that lost the lock has `-p 1`. | `go/internal/core` |
| C4 | The ACS suite passes the share to `discoverGoLane` and `scopeShare`, and takes its center from `Options` | The same test through `Run`. A test through `Run` counts one signal on the given center. A test through the audit phase counts one signal on the audit center. | `go/internal/acssuite` |
| C5 | The code `HOST_VERIFY_LOCK_WAIT` and the generated signal codes file | `evolve signals codes check` | `go/internal/signalcenter`, `docs/architecture/signal-codes.md` |
| C6 | Three follow-up inbox drafts, and one to retire the older event | none: data | the console |

## 7. Order

1. C1 first. It is the one home of the rule. The other components only call it.
2. C5 and C2 next. The signal needs the code before the observer emits it.
3. C3 and C4 last. They use C1 and C2 and they carry the acceptance tests.

## 8. Verification

| Goal | How it is measured |
|---|---|
| G1 holder budget | The tests of C3 and C4 run the real floor runner and read the argv and the environment. Width 8, lock held: `-p 7 -parallel 7`, `GOMAXPROCS=7`. |
| G2 one signal for each acquire | The tests of C2 count the signals of one acquire: 1. |
| G3 one home | The tests of `HolderProcs` pin the formula. Callers receive the value from `ShareFor` and never compute it. |
| G4 effect on a wave | One measured wave at width 8: fewer than 73 `verify-single-flight-unavailable` events in 9 cycles. The sum of `wait_ms` is the new baseline. |
| G5 verdict risk | The same wave: the count of floor retakes that turn green, and the red count of the ACS suite, against wave 185. A rise of either is the revert line. |

**Rollout.** This change has no shadow stage. A shadow stage compares a new verdict with the old one before the new one acts.

The budget has no second verdict to compare. It gives a CPU count to a `go test` run. But the count can move a verdict: `-parallel 7` runs tests at the same time that ran one by one before. A test with shared state can go red. The floor retake runs at the lane share, so it can hide such a red. The ACS suite has no retake.

The control is G5, plus one run of the floor and the ACS suite at the holder share on the host before the fleet starts. A revert undoes the change.

## 9. Risks

| Risk | Control |
|---|---|
| The holder and the unlocked runs together exceed the host. | D1 subtracts the share of the other lanes. The LLM sessions are the open part (section 10). |
| A run that failed to get the lock reads the holder share. | D2 gives the value only to a caller that holds the lock. C3 tests the lost lock. |
| The ACS acquires emit nothing in production. | D5 builds the center in `acssuite`. C4 counts the signal through `Run`. |
| More parallel tests turn a verdict red. | D7 and G5. |
| The signal write fails and breaks the lock. | `Center.Emit` has no return value and accepts a nil center. The lock never depends on it. |

## 10. Open questions

1. Q1. Do the LLM sessions need a reserve? Measure the load during a locked run of wave 186 first.

## 11. Addendum 2026-11-29: the budget of the integration tier

This addendum closes decision D8 and the open follow-up for the inbox item `integration-tier-retake-budget`. The sections above stay as written on 2026-11-21. Status of this addendum: proposed.

### 11.1 Request

The inbox item, from the console on 2026-11-21: "Wave 185 had eight audit FAIL signals (10:46Z to 13:41Z) with the same text: go/cmd/evolve hit the 10 minute test timeout (601 s)." The item asks for one budget over the verify lock and the tier lock. Two holders must not ask for more than the host.

### 11.2 Facts on origin/main (ade365123)

| Id | Fact | Source |
|---|---|---|
| F11.1 | The tier argv carries `-timeout` equal to `addedtests.PackageTimeout` (20 minutes). Commits 175e22f9a and 43f0acdfc of 2026-11-22 added it, one day after the item. Wave 185 ran without the flag, so Go used its default of 10 minutes (601 s). | `go/internal/phases/audit/ciparitygate/tier.go:27-30`, `go/internal/addedtests/budget.go:3` |
| F11.2 | The share of the tier is `lanebudget.Current()`, and 4 when no fleet width exists. At width 8 on 14 CPUs it is 1. Both tries use it for `-p`, `-parallel` and `GOMAXPROCS`. | `go/internal/phases/audit/ciparitygate/tier.go:20-30`, `go/internal/lanebudget/lanebudget.go:49-67` |
| F11.3 | The first try takes no lock. The retake takes `integration-tier.lock`, then rebuilds its argv from the share at that moment. | `go/internal/phases/audit/ciparitygate/tier.go:51-62,97-103`, pinned by `TestRetake_RebuildsTheShareAfterTheLock` in `go/internal/phases/audit/ciparitygate/tier_retake_share_test.go:30` |
| F11.4 | The deadline of each try is `TierAttempt`, which is `PackageTimeout` plus one minute (21 minutes). It is a fixed field and does not depend on the share. | `go/internal/phases/audit/ciparitygate/ciparitygate.go:69-84` |
| F11.5 | The race suite took 984 s at `GOMAXPROCS=3` on 2026-11-14, and `cmd/evolve` took 568 s. The 20 minute timeout is 2.1 times that value. No measurement exists at `GOMAXPROCS=1`. | `docs/architecture/packages/internal-lanebudget.md:56` |
| F11.6 | The holder rule of section 5 gives one holder `max(share, host - (width - 1) * share)`. Two holders of two locks each take that value. Width 8 on 14 CPUs gives 7 and 7. The 6 other lanes take 1 CPU each. The sum is 7 + 7 + 6 = 20 of 14. | `go/internal/lanebudget/lanebudget.go:69-77`, D8 above |
| F11.7 | Outside source: the race detector raises execution time by 2 to 20 times for a typical program (Go documentation, [Data Race Detector](https://go.dev/doc/articles/race_detector), read 2026-11-29). So the time at one CPU is not a fixed multiple of the time at three CPUs. Synthesis: a linear scale is an estimate. | outside |

*Implication of F11.1:* the 601 s symptom of wave 185 came from a missing flag. The 20 minute timeout already removed that exact text. A wave count of "601 s FAIL signals" now reads 0 even if the tier is still too slow. So acceptance 3 of the item needs a new baseline (see 11.7).

*Implication of F11.2 to F11.5:* at share 1 the same `cmd/evolve` run has 3 times less CPU than at the 2026-11-14 measure. A linear estimate gives 568 s x 3 = 1704 s, which is 28 minutes and above the 20 minute timeout. The tier can still time out for a real reason. The timeout of the tier does not follow the share, and that is the defect.

*Implication of F11.6:* the retake holder cannot take the holder share without a second rule, because two holders ask for more than the host.

### 11.3 Candidate designs

Score each criterion from 1 (poor) to 3 (good).

| Criterion | A: tier holder takes `ShareFor(true)` when the verify lock is free | B: the package timeout scales with the share | C: the first try of `cmd/evolve` runs under a lock | D: no change, measure first |
|---|---|---|---|---|
| Covers the first try (no lock) | 1 | 3 | 3 | 1 |
| Covers the retake | 3 | 3 | 1 | 1 |
| No demand above the host | 1 | 3 | 3 | 3 |
| One home in `lanebudget`, no new lock | 2 | 3 | 1 | 3 |
| Testable without a real host | 2 | 3 | 2 | 3 |
| Total | 9 | 15 | 10 | 11 |

- **A.** The retake probes the verify lock without a wait. If the lock is free, the retake takes `Holder()`. Else it keeps the lane share. The probe is a race: after it, two holders can run at 7. The first try never gets the benefit.
- **B.** `lanebudget.TimeoutFor(base, procs)` returns `base * ceil(ReferenceProcs / procs)`, with `ReferenceProcs` equal to 3, the share of the 2026-11-14 measure. At share 1 the 20 minute timeout becomes 60 minutes. At share 3 or more it stays 20 minutes. Every run that takes the lane share gets the same headroom as the measure had.
- **C.** A lock around the first try serializes eight lanes. A run of 9.5 minutes (F11.1) times 8 lanes queues the last lane for about 76 minutes. `TierLockWait` is 5 minutes. The lock times out and the run goes unserialized. The item reports the same failure for the retake.
- **D.** F11.1 shows that the timeout fix may be enough. But F11.5 gives an estimate of 28 minutes at share 1, which is above the fix. D keeps a known risk.

### 11.4 Decisions

| Id | Decision | Because (findings) | Rejected options and why |
|---|---|---|---|
| D9 | Choose B. Add `lanebudget.ReferenceProcs = 3` and `lanebudget.TimeoutFor(base time.Duration, procs int) time.Duration`. It returns `base * ceil(ReferenceProcs / procs)`. It returns `base` when `procs` is below 1 or above `ReferenceProcs`. | F11.2, F11.4, F11.5 | A: races on the probe and misses the first try. C: queue of 76 minutes against a wait bound of 5 minutes. D: leaves an estimated 28 minute run above a 20 minute bound. |
| D10 | The tier and the retake read the share once for each try. They use that one value for `-p`, `-parallel`, `-timeout`, the environment and the deadline of the try. | F11.3: the retake rebuilds its share after the lock. A share read twice can disagree. | Read the share in each helper: the argv and the deadline can then use two values. |
| D11 | The holders of the tier lock keep the lane share. This closes D8: the tier lock has no holder rule, and the verify lock keeps its own. | F11.6: two holder rules ask for 20 CPUs of 14. | The same holder rule for the tier lock: oversubscribes the host. A joint rule with a surplus split: needs a probe of both locks, which has the race of option A. |
| D12 | The build floor passes its share to `TimeoutFor` in `coverTestArgs`, and the self-check argv builders do the same. The ship added-test backstop is out of scope (see Q3). | F11.1: the floor and the tier use one `PackageTimeout`, so they must scale together. | Scale only the tier: the floor retake at share 1 then times out for the same reason. |
| D13 | Acceptance 3 of the item is a wave measurement with a new baseline. Count the `AUDIT_CIPARITY_TIER_DEADLINE_NO_VERDICT` warnings and the audit FAILs with the cause `deadline_with_markers`. Count them in the first wave after the build. | F11.1: the 601 s text no longer appears. | Compare with the 8 signals of wave 185: the baseline is void after 2026-11-22. |

*Consequence of D9:* the worst-case wall time of one tier try grows from 21 to 63 minutes at share 1. A fast tier keeps its speed, because `-timeout` is a ceiling. The ceiling only gives a slow run room to finish.

*Condition that changes D9:* a measure at `GOMAXPROCS=1` shows that the time grows by more than 3 times (F11.7). Then raise `ReferenceProcs` or the base. An outer deadline of the audit phase below 63 minutes plus the retake also changes D9. The 63 minute ceiling then does not fit. The builder must lower the base, or stop before the build (Q2).

*Limit:* B does not make the tier faster. It stops a slow tier from reporting a deadline that the share caused. A tier that needs a speed-up needs a smaller scope or a larger share, which is another design.

### 11.5 Components

| Id | Component | Red test first | Owner |
|---|---|---|---|
| C7 | `lanebudget.ReferenceProcs` and `lanebudget.TimeoutFor` | `TestTimeoutFor_ScalesInverselyToTheShare`: base 20 minutes gives 60 minutes at 1, 40 minutes at 2, 20 minutes at 3, 20 minutes at 14. `TestTimeoutFor_ReturnsTheBaseWithoutAShare`: procs 0 gives the base. `TestTimeoutFor_RoundsTheRatioUp`: procs 2 gives 2 times, not 1.5 times. | `go/internal/lanebudget` |
| C8 | `tierArgs` and the deadline of the try take one share per try. The argv `-timeout` is `TimeoutFor(PackageTimeout, share)`. The deadline is `TimeoutFor(TierAttempt, share)`. | Through `IntegrationTier` with width 8 on 14 CPUs: `TestIntegrationTier_FirstAttemptTimeoutFollowsTheShare` reads the argv and sees `-p 1` and `-timeout 1h0m0s`. `TestIntegrationTier_AttemptDeadlineFollowsTheShare` reads the deadline of the context in the fake runner and sees about 63 minutes. `TestRetake_TimeoutFollowsTheShareAfterTheLock` extends `tier_retake_share_test.go`. The first try has 1h0m0s at width 8. The retake, after the live width fell to 1, has the base `20m`, because the share is then 3 or more. The existing `TestIntegrationTier_FirstAttemptPassesTheSharedPackageTimeout` and `TestDefaultTimeouts_TierAttemptOutlivesThePackageTimeout` must stay green, with the base unchanged. | `go/internal/phases/audit/ciparitygate` |
| C9 | The floor: `coverTestArgs`, `unitTestArgs` and `taggedTestArgs` scale the timeout by their share. | `TestCoverTestArgs_TimeoutFollowsTheShare`: share 1 gives `-timeout 1h0m0s`, share 7 gives `20m`. The same for the self-check builders. | `go/internal/core` |
| C10 | The specs state the rule: `internal-lanebudget.md` gets `TimeoutFor`, and `internal-phases-audit-ciparitygate.md` (lines 65 and 76) states that the tier timeout follows the share. The generated signal and guard files stay unchanged. | `evolve docs ste-lint --strict` and the link check | `docs/architecture/packages` |
| C11 | Follow-up item for the wave measurement of D13. Data, not code. | none | the console |

Order: C7, then C8 and C9 (they only call C7), then C10. A builder runs the red tests of C8 before the change of `tier.go`. Each red test must fail on origin/main: the argv has `-timeout 20m` at share 1, so `TestIntegrationTier_FirstAttemptTimeoutFollowsTheShare` fails there.

### 11.6 Verification

| Goal | How it is measured |
|---|---|
| G6 timeout follows the share | The tests of C8 and C9 read the argv of the real gate and the real floor builder. |
| G7 one home | `TimeoutFor` is the only place of the formula. A grep guard test pins that no caller computes the ratio. |
| G8 effect on a wave | One wave at width 8, after the build. The count of `AUDIT_CIPARITY_TIER_DEADLINE_NO_VERDICT` and of `deadline_with_markers` FAILs is below the count of the last wave before the build. The audit wall time per cycle is the revert line: a median above the current median plus 20 minutes means revert. |

### 11.7 Risks and open questions

| Risk | Control |
|---|---|
| The linear scale is too small: the run at share 1 takes more than 3 times as long (F11.7). | The condition under D9, and G8. |
| A 63 minute try holds the audit phase longer. | G8 revert line. See Q2. |
| The retake lock `TierLockWait` of 5 minutes is below a longer try, so more retakes run unserialized. | The unserialized retake already exists (F11.3). The lock note in the log names it. Q2 covers a change. |

- Q2. Does the audit phase or the cycle have an outer deadline below 63 minutes plus the retake? A builder must read the phase budget before the build and state it in the pull request. If the deadline is lower, D9 does not hold as written (see the condition under D9).
- Q3. Does `repoContractTestTimeout` in `go/internal/phases/ship/repocontract.go:167` run under the lane share? If yes, add it to D12.
- Q4. Measure `cmd/evolve` under `-race` at `GOMAXPROCS=1` once, on a quiet host, to replace the estimate of F11.5.
