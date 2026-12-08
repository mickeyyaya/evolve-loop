# Retry loops and the whole floor: why five cycles of wave 200 held the host lock 48 times (research, 2026-12)

- **Status:** research, 2026-12-07. It does not decide. The plan decides.
- **Plan:** [Stop retry loops from re-running the whole floor](../plans/retry-loop-floor-reruns-2026-12.md).
- **Related:** [Gate, ship and retry waste](gate-ship-retry-waste-2026-11.md), [the build floor retry controller](build-floor-retry-controller-2026-11.md), [the retry ladder](retry-ladder-2026-10.md), [the host lock plan](../plans/host-verification-lock-at-10-lanes-2026-12.md).

Date: 2026-12-07. Method: we read the signals of five cycles with `python3` and `jq`. We read the reading of the console about the lock wait of wave 200 (`lock-wait-wave200-2026-12-07.md` in the console queue, outside the repository). Its totals are *measured, wave 200 signals*. They are 17.1 hours of lock wait and 8.53 hours of build-floor hold time. In the five cycles it counts 47 holds and 4.22 hours.

We opened each cited code line in this worktree. We fetched each outside page on 2026-12-07.

The operator asked why wave 200 lost 17 hours to lock waits, and what to do. The largest lever of the console reading is lever 1: the retry loops of failing cycles. This dossier measures that lever.

| Label | Meaning |
|---|---|
| *Measured* | a number from a signal file or a command, with its source |
| *Code read* | a `path:line` that we opened in this worktree |
| *Outside* | a page that we fetched on 2026-12-07 |
| *Inference* | our own arithmetic or conclusion |

**Terms used throughout.**

- **Floor:** the build floor. It runs `go test` for the packages that a change touches, and it takes the host verification lock.
- **Hold:** one `HOST_VERIFY_LOCK_HELD` event with `source=build-floor`. The `ts` of the event is the end of the hold.
- **Caller:** the `caller` field of the lock events. `seat` is the builder seat check. `before-close` is the check before the builder closes. `gate` is the orchestrator handoff floor.
- **Round:** one builder dispatch and the floor runs that follow it.
- **Retake:** the second run of a red package that the floor controller makes.

## Table of contents

- [The answer in short](#the-answer-in-short)
- [1. Measured: the five cycles](#1-measured-the-five-cycles)
- [2. Why each round started](#2-why-each-round-started)
- [3. What is built already, and why it did not act](#3-what-is-built-already-and-why-it-did-not-act)
- [4. The Go test cache and the rule `-count=1`](#4-the-go-test-cache-and-the-rule--count1)
- [5. Outside practice](#5-outside-practice)
- [6. Findings](#6-findings)
- [7. Limits](#7-limits)

## The answer in short

Five cycles ran the floor 6 to 13 times each. A normal cycle runs it three times. The runs beyond the first three held the lock for 3.0 hours (*measured*, section 1).

Most of the mechanism that the operator needs is on main. It is `floorConvergence` (the judge of progress across correction rounds), the retake controller, the retry ladder, and the selector `testselect` with its shadow record. They did not stop 2816 and 2832, for three reasons (section 3.1):

1. `floorConvergence` granted round 3 of 2816 on `2 findings before, 2 after`. Its finding identity judged one finding as new, and the failed tests were the same (F3.9). This is a defect of one function.
2. The callers `seat` and `before-close` run the full floor inside the builder dispatch. No mechanism sees them. They hold 2.32 of the 4.35 hours (F3.12).
3. The selector `testselect` runs only at the composed re-check after a rebase, at the constant stage `shadow`. It never ran in a build round, and its record holds escapes on the tests that held 2816 red (F3.11).

The retake controller limits one thing only: the second run of a red package (F3.1).

## 1. Measured: the five cycles

Source: `runtime/.evolve/runs/cycle-<N>/signals.ndjson`, codes `HOST_VERIFY_LOCK_HELD` and `HOST_VERIFY_LOCK_WAIT`. We counted holds with `source=build-floor` and a `ts` at or after the start of wave 200 (2026-12-06T13:09Z).

| Cycle | Holds | Hold hours | Holds beyond the first 3 | Hours beyond | By caller (seat, before-close, gate) | Signal span | Gate corrections |
|---|---|---|---|---|---|---|---|
| 2807 | 7 | 0.96 | 4 | 0.56 | 1, 2, 4 | 370 min | 1 |
| 2809 | 6 | 0.80 | 3 | 0.54 | 1, 2, 3 | 280 min | 3 |
| 2816 | 13 | 1.29 | 10 | 1.00 | 4, 3, 6 | 208 min | 2 |
| 2824 | 13 | 0.21 | 10 | 0.17 | 3, 4, 6 | 409 min | 2 |
| 2832 | 9 | 1.09 | 6 | 0.73 | 1, 3, 5 | 182 min | 4 |
| Total | 48 | 4.35 | 33 | 3.00 | | | |

**F1.1** The five cycles hold the lock 48 times for 4.35 hours. The console reading gives 47 holds and 4.22 hours. The difference is one hold and 0.13 hours (*measured*). We count by the `ts` of the event, and the reading may count by the start of the hold. We use our table, and the reading is the same order of size.

*Implication:* the numbers below are close to the numbers of the reading, not equal.

**F1.2** The holds beyond the first three add up to 3.00 hours (*measured*, table above). This is the upper bound for every approach that removes repeat holds.

*Implication:* no approach can save more than 3.0 hours of hold time in these five cycles. The wait time of the queue is a separate sum.

**F1.3** Cycle 2824 held the lock for 0.21 hours in 13 holds. Each hold lasted about one minute (*measured*).

*Implication:* the cost of 2824 is wall-clock time, not lock time. Its floor was cheap. The loop ran elsewhere (F2.3).

**F1.4** The signal file of 2824 spans 409 minutes. The console reading says the cycle ran 192 minutes. We do not reproduce 192 (*measured*).

*Implication:* the span of one file is not a cycle duration. The plan measures the duration from the phase events, not from this number.

**F1.5** The per-cycle sequence of cycle 2816, in minutes from the first event (*measured*):

| Minute | Caller | Hold (min) | Event that starts the next round |
|---|---|---|---|
| 20.4 | seat | 8.0 | |
| 41.8 | gate | 6.2 | `BUILD_FLOOR_RETAKE_RED` at 53.4 |
| 72.8 | gate | 3.1 | `BUILD_FLOOR_RETAKE_RED` at 77.6 |
| 96.2 | seat | 7.3 | `ORCHESTRATOR_GATE_CORRECTION` at 79.6 (round 2 starts) |
| 112.4 | before-close | 6.7 | |
| 120.0 | gate | 6.9 | `BUILD_FLOOR_RETAKE_SKIPPED` (budget) |
| 129.6 | gate | 2.2 | `BUILD_FLOOR_RETAKE_SKIPPED` (budget) |
| 141.7 | seat | 9.7 | `BUILD_FLOOR_CONVERGING` and `ORCHESTRATOR_GATE_CORRECTION` at 131.6 (round 3 starts) |
| 162.9 | before-close | 9.4 | |
| 165.8 | seat | 2.8 | |
| 173.3 | before-close | 2.8 | |
| 182.9 | gate | 9.2 | `BUILD_FLOOR_RETAKE_SKIPPED` (budget) |
| 198.8 | gate | 2.9 | `ORCHESTRATOR_PHASE_ABORTED` at 200.8 |

The table has 13 holds and the same two failing findings in both corrections.

**F1.6** The sequence of cycle 2832 has 9 holds in four rounds of correction and repair. The first two gate holds end at 51.7 and 62.0 minutes (*measured*).

*Implication:* a short hold of 0.2 minutes at 62.0 is a floor that stopped early. It still took a place in the queue.

## 2. Why each round started

Event codes that we used: `ORCHESTRATOR_GATE_CORRECTION`, `BUILD_FLOOR_CONVERGING`, `BUILD_FLOOR_RETAKE_RED`, `BUILD_FLOOR_RETAKE_SKIPPED`, `LADDER_DECISION`, `ORCHESTRATOR_PHASE_VERDICT_FAIL`, `ORCHESTRATOR_AUDIT_REPAIR_GRANTED`, `LADDER_AUDIT_FIX`, `ORCHESTRATOR_PHASE_ABORTED`, `ORCHESTRATOR_CYCLE_FAILED`, `BUILD_SELFCHECK_FINDINGS`.

**F2.1** In cycle 2816 the cause of both corrections is one text: "the tests of the changed packages fail under -tags integration" (*measured*: `ORCHESTRATOR_GATE_CORRECTION` at 79.6 and 131.6 minutes). The failing packages are `internal/core`, `internal/lanetime` and `internal/signalcenter`. At 131.6 minutes the event reports 2 findings after the correction and 2 before. It grants one further correction.

*Implication:* the third round started with no progress. The cycle then failed at 208 minutes. A judge that treats the two rounds as one failure stops 2816 after round 2 (see F3.9 for why the existing judge did not). The holds after that point last 0.61 hours (*measured*: six holds that end after 131.6).

**F2.2** In cycle 2832 each round has a different cause (*measured*). The first gate correction names three integration test failures (64.6 minutes). The second names a protected control-plane path, `strict_keys.go` (86.3). An audit FAIL at 131.3 opens a repair round through `tdd` (`ORCHESTRATOR_AUDIT_REPAIR_GRANTED`). The next gate correction names a coverage gap at 154.0: 1 of 44 changed functions is below 100% statement coverage.

*Implication:* a judge of a repeated failure saves nothing here. The tree changes each round, and each round needs a floor run. The work to save is the re-run of packages that the round did not change.

**F2.3** Cycle 2824 ran a different loop. After the audit it made four ship attempts that failed with `GIT_FLEET_REBASE_NEEDED` (*measured*: `ORCHESTRATOR_PHASE_ABORTED` at 187.5, 296.4, 308.2 and 371.8 minutes, "recovering via audit" or "recovering via build (attempt n/11)"). Each recovery through build ran the floor again, at 1 minute.

*Implication:* the cap of the ship recovery loop is 11 attempts. The floor controller cannot see this loop, and the loop has no round cap. The plan does not bound it (plan Q3).

**F2.4** In 2832 the first two floor reds had no retake because of `host_load`. The load per core was 1.69 and 1.90, and the threshold is 1.50 (*measured*: `BUILD_FLOOR_RETAKE_SKIPPED` at 51.7 and 61.5 minutes). A correction followed at 64.6 minutes.

*Implication (inference):* a red that the host load causes goes to the builder as a correction. These events do not prove that the red was load-induced. The test timings can show it.

## 3. What is built already, and why it did not act

The question of this section: with the mechanisms on main, why did cycles 2816 and 2832 still run the floor 13 and 9 times? We name each mechanism, its stage, the code line and the event.

**F3.1** The retake controller keeps its ledger in memory (`go/internal/core/build_floor_retake_controller.go:34-43`, *code read*). `floorRetakes` holds a map of retakes for each cycle and a map of settled states. `admit` counts a retake only.

It stops on three rules. The first is a settled state: the same tree and the same failure signature. The second is the budget (`FloorRetakeBudget`, default 3, `go/internal/policy/routing_gates.go:277`). The third is a load per core above the threshold.

*Implication:* the controller decides one question: "run the second try of this red package?" It never decides "run the next floor?".

**F3.2** In cycle 2816 the retake budget worked as written. Four `BUILD_FLOOR_RETAKE_SKIPPED` events with class `budget_exhausted` appear (*measured*). Nine of the 13 holds have one process id, 13016 (*measured*).

*Implication:* the "counter is per process" reason does not explain 2816. The budget stopped the retakes and did not stop the floor runs. The extra holds came from the rounds.

**F3.3** The `settled` rule needs the same tree. `floorTreeFingerprint` hashes the pinned diff and the content of untracked files (`go/internal/core/build_floor_retake_controller.go:61-79`, *code read*). A builder edit between rounds changes the tree, so a signature match across rounds does not count in this controller.

*Implication:* the retake controller has no memory of a failure across two rounds on two trees. Another mechanism owns that question (F3.8).

**F3.4** The manifest of protected files (`go/internal/guards/integrity_surface.go`, *code read*) lists these files that a change of this subject can touch.

They are `build_floor_reviewer.go` (:110), `build_handoff_floor.go` (:201), `cyclerun.go` (:123), `ship_recovery.go` (:144), `policy/stage_keys` (:279), `testselect/` (:290), `policy/core.go` (:305) and `policy/strict_keys.go` (:306). The manifest does not list `floor_convergence.go`, `build_floor_retake_controller.go`, `cyclerun_correction.go`, `builder_selfcheck.go`, `phasecmd/build_selfcheck.go`, `policy/fleet.go`, `policy/routing_gates.go`, `scopedset/` and `verifylock/`.

*Implication:* a lane can build a change in the unlisted files. A change in a listed file, `testselect/` included, stays with the console.

**F3.5** The earlier plans cover other waste. [Gate, ship and retry waste](../plans/gate-ship-retry-waste-2026-11.md) has 6 of 8 components built. Its S8, the scoped re-check, is at `shadow`. [The retry ladder](../plans/retry-ladder-2026-10.md) bounds the rungs of a capability failure.

The ladder is at `shadow` for build. `LADDER_DECISION` events with `stage=shadow` appear in 2816 at 19:25:53 and 20:35:05, and in 2832 at 04:13:24 and 04:58:50 (*measured*). A shadow decision records a raise and changes no run.

**F3.6** Two converged designs cover the same-tree cases. Design E (`same-tree-floor-reuse-2026-12.md`, in the worktree `cl-10x-same-tree-floor-reuse-design`, not on main) keys a verdict on the cycle, the tree digest and the names digest. The whole-tree guards plan gives the T2a skip of an identical rebase. Both reuse a verdict for **one tree**.

*Implication:* a correction round changes the tree, so neither reuses a verdict across rounds.

**F3.7** The host lock plan fixes the lock order and the classes. It has one queue, `evolve-verify.lock`, with first-in first-out order and one holder. Light floors take no host lock. The retake runs after the host lock is released and takes the tier lock (`host-verification-lock-at-10-lanes-2026-12.md` §2.1 F2, §4.5 B1 and B2, F8).

*Implication:* this plan must not change the order or the classes. A "run" in this dossier is a hold. A light floor and a retake are not holds.

**F3.8** `floorConvergence` already decides across correction rounds, on changed trees, if a round made progress (`go/internal/core/floor_convergence.go`: `observe` and `grant` :36-48, `floorFindingsConverge` :64-73, *code read*).

`observe` takes the findings of the new round. `floorFindingsConverge` is true when the new round has fewer findings, or the same count with at least one finding whose `findingIdentity` is new. `grant` allows one more correction while `used < bound`. The bound is `retry.floor_convergence_rounds`, default 1, maximum 3 (`go/internal/policy/fleet.go:54-55`). The runtime `policy.json` has no such key, so the default 1 applies (*measured*).

`observe` is called at `go/internal/core/cyclerun_correction.go:205` and `go/internal/core/resume.go:485`. Both sites sit in the correction loop of the review gate. The callers `seat` and `before-close` do not reach this loop (F3.12).

**F3.9** In cycle 2816 `floorConvergence.grant` fired with `before=2, after=2, round=1, bound=1` at 19:25:53 (`BUILD_FLOOR_CONVERGING`, *measured*). Equal counts grant only when one identity is new (F3.8). So `findingIdentity` judged one finding of round 2 as new, while F2.1 shows one cause text. `findingIdentity` is the sorted list of packages from `FAIL <pkg>` lines plus the sorted failed tests, or the label when no test is named (`go/internal/core/floor_convergence.go:83-100`).

The tests come from `baseattr.FailedTests`, which returns bare top-level names, and 160 test names repeat across packages. A fix of the identity must keep the package of each test.

The two correction texts differ in the lines that they show first. Round 1 shows `TestRatchet_NoNewRawGitFixtures (0.27s)`. Round 2 shows `TestC1761_009_OnlyTargetPackagesTouched (0.02s)` and `FAIL github.com/mickeyyaya/evolve-loop/go/acs/cycle10 0.239s` (*measured*, the first 300 characters of each `ORCHESTRATOR_GATE_CORRECTION` reason). The retake events of both rounds list the same nine failed tests (*measured*). The `pkg` list of a run changes between `./cmd/evolve,./internal/core,...` and `./internal/core,...` (*measured*).

*Implication (inference):* the failed tests are the same, and the package part of the identity moved between rounds. The event reason is cut, so we cannot rebuild the two full texts. The full texts are in the workspace of the cycle. The first red test of the plan takes them from there and tells which part moved.

**F3.10** In cycle 2832 `BUILD_FLOOR_CONVERGING` fired with `before=3, after=1` at 04:13:24 (*measured*). That is real progress, and the grant was right.

*Implication:* the judge is sound for 2832 and wrong for 2816. The repair is a change of the identity, not a new judge.

**F3.11** `internal/testselect` and `internal/scopedset` are built and wired at the composed re-check only (*code read*, *measured*).

- The caller is `composedGatesPinned` (`go/cmd/evolve/cmd_composition_wiring.go:159-180`). It acts when the context holds a `RecheckSite`. Only `identityCarryForward` and `scopedMergeCarryForward` stamp it (`go/internal/core/composition_carryforward.go:352`). The build floor never stamps it.
- The stage is the constant `shadowStage = "shadow"` (`go/cmd/evolve/cmd_composition_shadow.go:17`). `go/internal/policy` has no key for it.
- `testselect.Select` has the whole-set fallbacks: a module file gives `CauseModule`, a graph fault gives `CauseGraph` (`go/internal/testselect/select.go:23-40`, `types.go`).
- Records of the plane `.evolve` (*measured*): `scoped-recheck-shadow.ndjson` has 263 records of 193 cycles (2455 to 2831). 23 records have escapes, 68 escapes in all. `test-selection-shadow.ndjson` has 71 records of 61 cycles (2743 to 2831). 2 records have escapes, 11 escapes in all. Neither file has a record for cycle 2816 or 2832.
- The 2824 record of `test-selection-shadow.ndjson` holds the escapes `acs/cycle10` (`TestC1761_009_OnlyTargetPackagesTouched`, `TestRatchet_NoNewRawGitFixtures`, `pack`), `acs/cycle1946` and `acs/cycle1950`, a closure gap of 23 packages and `tail_cut=true` (*measured*). One of them, `acs/cycle10`, also appears in the round 2 text of 2816 (F3.9). The record belongs to cycle 2824, so the link to the failures of 2816 is partial (*inference*).

*Implication:* the selector exists and has a shadow record, but it never ran in a build round. The bar of its own plan (0 escapes in 2 waves, `internal-scopedset.md`) is not met. The measured escapes are the same tests that held 2816 red. A promotion today misses them.

**F3.12** The callers `seat` and `before-close` run inside the builder dispatch. `seat` is `go/internal/cli/phasecmd/build_selfcheck.go:69`. `before-close` is `go/internal/core/builder_selfcheck.go:85`. Both call the full floor, and neither asks `floorConvergence`, the retake ledger or a scoped set (*code read*). The seat runs in its own process, so a retake map in memory is not shared with the orchestrator (*inference*).

Holds by caller in the five cycles (*measured*, table of section 1): `seat` and `before-close` have 24 holds and 2.32 hours. The gate has 24 holds and 2.03 hours. Beyond the first `seat` or `before-close` hold of each cycle, 19 holds and 1.81 hours remain.

*Implication:* more than half of the hold time of the five cycles has no decision site at all.

### 3.1 Which mechanism is in charge, hold by hold

Clock times are UTC, from the `ts` of `HOST_VERIFY_LOCK_HELD`. A time is the end of a hold.

**Cycle 2816, 13 holds** (*measured*).

| Round | Holds (caller, end time, minutes) | Mechanism in charge | Stage | Why it did not stop the next run |
|---|---|---|---|---|
| 1 | seat 17:34 (8.0), gate 17:56 (6.2), gate 18:27 (3.1) | Retake controller | enforce | It acted: two retakes, both red (`BUILD_FLOOR_RETAKE_RED` 18:07, 18:31). The first run of a round is not a repeat. |
| 2 | seat 18:50 (7.3), before-close 19:06 (6.7), gate 19:14 (6.9), gate 19:23 (2.2) | Retake controller, then `floorConvergence` | enforce | The budget of 3 was spent (`BUILD_FLOOR_RETAKE_SKIPPED` 19:14, 19:23). `seat` and `before-close` have no decision site (F3.12). |
| 3 | seat 19:35 (9.7), before-close 19:57 (9.4), seat 20:00 (2.8), before-close 20:07 (2.8), gate 20:17 (9.2), gate 20:33 (2.9) | `floorConvergence` at 19:25:53 | enforce, bound 1 | It granted round 3 on `2 before, 2 after` (F3.9). The ladder raised R0 to R2 and R2 to R3 at stage `shadow` and changed nothing (F3.5). |

The 6 holds of round 3 last 36.8 minutes (0.61 hours). Four of them are `seat` and `before-close` holds that no mechanism sees (24.7 minutes).

**Cycle 2832, 9 holds** (*measured*).

| Round | Holds (caller, end time, minutes) | Mechanism in charge | Stage | Why it did not stop the next run |
|---|---|---|---|---|
| 1 | gate 03:38 (11.9), gate 03:49 (0.2) | Retake controller | enforce | It skipped both retakes on `host_load` (1.69 and 1.90 per core, threshold 1.50). Correction 1 followed at 03:51. |
| 2 | before-close 04:04 (9.3), before-close 04:24 (7.5), gate 04:32 (6.6) | `floorConvergence` at 04:13:24 | enforce | `3 before, 1 after` is real progress. The grant was right (F3.10). |
| 3 | gate 05:18 (7.8) | Audit repair, then the gate | enforce | An audit FAIL at 04:58:24 opened a repair round through `tdd` (`ORCHESTRATOR_AUDIT_REPAIR_GRANTED`). The new tree needs a gate run. |
| 4 | seat 05:29 (6.8), before-close 05:37 (7.6), gate 05:46 (7.6) | The gate | enforce | The gate correction at 05:21:06 names a coverage gap (1 of 44 functions). A new cause, a new tree. |

*Implication:* in 2816 one existing mechanism (`floorConvergence`) failed to stop a repeat, and one caller pair (`seat`, `before-close`) has no mechanism. In 2832 every mechanism acted as designed, and the remaining cost is the full floor at `seat` and `before-close` on trees that changed little. The selector that fits that case is built (F3.11), and it is at `shadow` with measured escapes.

## 4. The Go test cache and the rule `-count=1`

**F4.1** The floor runs `go test -count=1` (`go/internal/core/build_floor_reviewer.go:329`, *code read*). The flag disables the Go test cache for each run.

**F4.2** Go keys a cached test result on the files that the test opens and the environment variables that it reads. The `go` command ignores a file outside the module root, GOPATH or GOROOT. Its source says: "Do not recheck files outside the module, GOPATH, or GOROOT root" (file `cmd/go/internal/test/test.go` of go1.27.4, lines 2052 and 2061, *code read*, local GOROOT).

*Implication:* the module root of this repository is `go/` (`go/go.mod`). A test that reads `../docs/...` or `../AGENTS.md` opens a file outside the module root. The cache does not see a change of that file. The repository rule is right: a cached result can hide a change of a repository-root file.

**F4.3** The Go cache has a known gap. It hashes a `testdata` file after the run. A file that changes during a run gives a key for new content and an old read (*outside*: golang/go issue 26790, "cmd/go: cache not invalidated if testdata files are changed while the test is running", open, Backlog).

*Implication:* the cache has a second hole that a builder at work can hit. The builder edits files while the seat check runs.

**F4.4** Judgment: the rule `-count=1` still blocks the Go cache for the floor. A floor-level reuse must key on its own inputs, as design E does (tree digest and names digest), and not on the cache of Go.

*Implication:* design E reuses a result at the level of the floor, with a fail-closed key. This plan keeps `-count=1` and reuses no verdict.

## 5. Outside practice

**F5.1** gotestsum `--rerun-fails` re-runs the failed tests only. "Maximum attempts defaults to 2." The re-run is skipped "when there are too many test failures. By default this value is 10" (*outside*: https://pkg.go.dev/gotest.tools/gotestsum, fetched 2026-12-07). The brief states that gotestsum refuses `-failfast` with `--rerun-fails`. The page that we fetched does not say this, so the plan does not rely on it.

*Implication:* a cap on attempts and a cap on failures are normal. A mass failure suggests a broken change or a broken host, and a re-run adds no information.

**F5.2** CircleCI re-runs the failed tests of a workflow from the same commit. It needs the test results in JUnit XML with a `file` or `classname`. It "does not rerun individual tests": it re-runs the whole file or class (*outside*: https://circleci.com/docs/guides/test/rerun-failed-tests/, fetched 2026-12-07).

*Implication:* the re-run unit is the package, not the test function. That fits `go test`, where the package is the unit.

**F5.3** Cypress re-run optimization skips the specs that passed in earlier runs and looks back "up to 5 runs". A sixth re-run runs the passing work of the original run again (*outside*: https://docs.cypress.io/cloud/features/smart-orchestration/rerun-optimization, fetched 2026-12-07).

*Implication:* a skip of passed work has a limit on its age. After the limit, a full run is the regulator.

**F5.4** Test impact analysis of Azure Pipelines selects "existing impacted tests, previously failing tests, and newly added tests". It "falls back to running all tests" for a commit that it cannot understand, for example an HTML or CSS change. It can run all tests "at a configured periodicity", and Microsoft calls this "the means to regulate test selection" (*outside*: https://learn.microsoft.com/en-us/vsts/build-release/test/test-impact-analysis, fetched 2026-12-07).

*Implication:* approach A3 has three parts that the plan keeps: the impacted set, the earlier failures, and a full run as the regulator.

**F5.5** Datadog test impact analysis cannot see a change of data files, library dependencies or compiler options. It "might skip impacted tests". It suggests tracked files for build files, such as a Dockerfile, a Makefile or dependency files. A change of a tracked file runs all tests (*outside*: https://docs.datadoghq.com/tests/test_impact_analysis/, fetched 2026-12-07).

*Implication:* the plan needs a list of files that force a full run. In this repository: `go.mod`, `go.sum`, build tags files, `testdata`, the acs predicates, policy files and every protected path.

**F5.6** Bazel keys an action result on "inputs, output names, a command line, and environment variables". It does not track tools outside the workspace, so two machines can give one key to different outputs (*outside*: https://bazel.build/remote/caching, fetched 2026-12-07).

*Implication:* a content key is sound when the key names all inputs. A key with a hole gives a false hit. The floor key must name the tree, the check names, the tags and the `go` version.

**F5.7** Trunk merge queue test caching reuses a failure for the same set of PRs in one bisection, never a pass. "Test caching never marks a PR as passed." The cache is discarded when the base changes (*outside*: https://docs.trunk.io/merge-queue/batching, fetched 2026-12-07). We did not fetch the changelog page of the brief.

*Implication:* a reuse of a red is safe in the direction of a stop. A reuse of a green needs the full key.

**F5.8** Retry budgets. Envoy `RetryBudget` has `budget_percent`, default 20 percent. It limits concurrent retries as a share of active requests. Its `min_retry_concurrency` defaults to 3 (*outside*: https://www.envoyproxy.io/docs/envoy/v1.17.4/api-v2/api/v2/cluster/circuit_breaker.proto, fetched 2026-12-07).

The brief also cites Google SRE "Handling Overload" through a DZone article. It gives a cap of 3 attempts for one request and a retry budget near 10 percent of the traffic. The server returned 403, so we did not re-check these two figures. The plan does not use them.

*Implication:* two caps work together: a cap for one unit of work, and a share of the total load. The floor has the first cap for retakes (3). The plan adds no budget of whole-floor runs. The round caps bound each loop that has a cap. The one loop with no cap (ship recovery) is out of scope.

## 6. Findings

| Id | Finding | Evidence |
|---|---|---|
| R1 | The 48 holds of five cycles hold at most 3.00 hours beyond the first three holds of each cycle. | F1.1, F1.2 |
| R2 | The retake controller limits a retake of one package. It does not decide the next floor run. | F3.1, F3.2 |
| R3 | `floorConvergence` is the existing judge of progress across rounds. It granted round 3 of 2816 on equal findings. Its identity moved while the failed tests stayed. | F3.8, F3.9 |
| R4 | `floorConvergence` was right for 2832 (3 findings to 1). The repair is a change of the identity, not a second judge. | F3.10 |
| R5 | `seat` and `before-close` have 24 holds and 2.32 hours, and no decision site. | F3.12 |
| R6 | `testselect` and `scopedset` run at the composed re-check only, at a constant stage `shadow`. They never ran for 2816 or 2832. Their records hold 79 escapes, and the 2824 record partly matches the failures of 2816 (inference). | F3.11 |
| R7 | Cycle 2824 is a ship recovery loop with a cap of 11. Its floor holds are cheap. Its cost is time, not lock hours. | F1.3, F2.3 |
| R8 | A re-run of the packages of the round diff plus the earlier failures fits changed trees. It needs fail-closed fallbacks and a full run for the caller that feeds the audit. | F5.1 to F5.5 |
| R9 | The rule `-count=1` still holds. | F4.2, F4.4 |
| R10 | Designs E and T2a reuse a verdict for one tree. A correction round has a new tree. | F3.6 |

## 7. Limits

- We read five cycles of one wave. A second wave can show another mix of causes.
- The causes of F2.1 to F2.3 come from event reasons. We did not replay the failing tests.
- The hold times in the savings of the plan are arithmetic on measured holds. They are not a forecast of the next wave.
- We cannot rebuild the two full finding texts of 2816 from the signals, so the cause in F3.9 is an inference.
- The record counts of F3.11 are the file totals at 2026-12-07. A record has no wave field, so we did not split them by wave.
- We did not run a trial of the Go test cache on this repository. F4.2 comes from the source of `go` 1.27.4.
