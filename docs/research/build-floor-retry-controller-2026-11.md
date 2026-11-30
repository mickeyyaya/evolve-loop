# Research: the build floor retry controller

- **Status:** complete, 2026-11-30, cycle 2724.
- **Request:** inbox item `build-floor-retry-classifies-host-state-failures`: "The build floor classifies a repeated host-state failure before a retry, keeps a retry budget, and does not retry under host load".
- **Related:** [incident retrospective 2026-11](incident-retrospective-2026-11.md), [the go build cache incident](../incidents/2026-11-29-a-gc-floor-test-read-the-host-go-build-cache.md), [internal-core package page](../architecture/packages/internal-core.md).
- **Method:** the 14 floor runs and the 3 retake signals of cycle 2707 (`.evolve/runs/cycle-2707/signals.ndjson`, stored in `go/internal/core/testdata/floor_retake_cycle2707_trace.json`), and code reads with `path:line`.

## Terms used throughout

- **Floor run:** one call of the build floor. Each call takes the integration-tier lock before it retakes a red.
- **Retake:** the one extra run of a red test package under that lock.
- **Tree:** the changed files of the worktree, as one SHA-256 over `git diff HEAD` and the untracked files, without `.evolve/`.
- **Failure lines:** each `--- FAIL:` line and each `FAIL <package>` line of a run, without the timings.
- **C2:** cause C2 of the incident retrospective. The hypothesis: the floor retry treated a repeated host-state failure as transient, and so it added load to a host that was already slow.

## 1. The request, and the answer first

The floor retook every red once, in every floor run, with no memory. The answer: a controller in `retakeFloorOutcome` decides before each retake. It has three rules.

- It gives no retake when two runs at one tree gave the same failure lines.
- It gives no retake when the retakes of the cycle reach the budget.
- It gives no retake while the host load for each core is over the threshold.

The budget and the threshold come from `policy.json`.

## 2. The trace of the 14 floor runs of cycle 2707

| # | Signal seq | Clock (UTC, 2026-11-29) | Wait for the lock | Mode |
|---|---|---|---|---|
| 1 | 83 | 01:35:14 | 6m30s | acquired |
| 2 | 86 | 02:24:50 | 7m14s | acquired |
| 3 | 91 | 02:52:15 | 1m54s | acquired |
| 4 | 92 | 03:17:28 | 3m01s | acquired |
| 5 | 99 | 03:46:54 | 1m59s | acquired |
| 6 | 100 | 04:10:58 | 1m17s | acquired |
| 7 | 175 | 05:00:48 | 2m24s | acquired |
| 8 | 176 | 05:18:57 | 2m31s | acquired |
| 9 | 320 | 14:39:42 | 2m21s | acquired |
| 10 | 321 | 15:11:53 | 0s | acquired |
| 11 | 403 | 16:41:39 | 15m00s | unserialized |
| 12 | 405 | 17:21:59 | 0s | acquired |
| 13 | 413 | 18:12:51 | 15m00s | unserialized |
| 14 | 414 | 18:34:07 | 0s | acquired |

- **F1:** the 14 runs wait on the lock from 0 seconds to 15 minutes. Two runs wait the full 15 minutes and then run without the lock (`unserialized`). A run that waits is a sign of a loaded host.
- **F2:** the 3 retake signals of the cycle name `TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial` (twice RED) and the new-test flake of `TestDiskFloorOneHome_*` (seq 404). The retake of a repeated host-state failure gave the same lines again.
- **F3:** before this change `retakeFloorOutcome` had no state. Each of the 14 floor runs that met a red made a retake. The replay test on the tree before the change counted 14 retakes in 14 floor runs.

## 3. The approaches

| Approach | What it does | Score (of 10) |
|---|---|---|
| A. Budget only | Counts the retakes of a cycle and stops at the budget. It does not read the failure or the host. | 6 |
| B. Controller: classify, budget, host load | One decision point in `retakeFloorOutcome`. Rule 1: the same failure lines at one tree end the retakes. Rule 2: the budget. Rule 3: the load for each core. | 9 |
| C. Host load gate only | Skips a retake while the load is over the threshold. It does not stop a retake of a host-state failure when the host is quiet. | 5 |
| D. Remove the retake | Fails the floor on the first red. | 3 |

Scoring: each approach earns up to 3 points for each of three tests, and 1 point for the cost of a false RED.

- Test 1: a repeated failure at one tree gets no further run.
- Test 2: the runs of one cycle have a bound.
- Test 3: a loaded host gets no extra run.

Approach D scores 3 because it makes no extra run. It fails a one-off red that the retake clears (cycle 2151, `TestBuildFloorJourney_Cycle2151_AOneOffRedIsRetakenAndTheBuildGoesOn`).

- **D1 (decision):** approach B. Fact F3 shows that no single rule bounds the 14 runs in all three shapes. A budget alone (A) bounds the count but retakes a deterministic failure up to the budget. A load gate alone (C) does nothing on a quiet host.
- **Rejected:** D, because it fails a one-off red that the retake clears. A and C, because each leaves one of the three cases open.

## 4. How the controller decides

1. The retake takes the integration-tier lock first. The decision runs while the lock is held. The ledger, the budget and the load are then the state at the time of the retake. A skipped retake holds the lock only for the check.
2. **Rule 1, class `deterministic`:** a retake can give the same failure lines as the first run. The controller then settles that tree and those lines for the label. A later floor run at the same tree and lines gets no retake. A changed tree, or other lines, gets the retake again. A red retake signal carries `class=deterministic` when the lines match, and `class=varying` when they differ.
3. **Rule 2, class `budget_exhausted`:** `gates.floor_retake_budget` in `policy.json` is the retake count for one cycle. The default is 3. An explicit 0 is kept. The unit, tagged and cover floors share it.
4. **Rule 3, class `host_load`:** `gates.floor_retake_load_per_core` is the threshold. The default is 1.5, as for `fleet.adaptive.load_per_core_high`. A reading over it skips the retake. Without a reading, the retake runs and stderr says so.
5. A skip emits the WARN signal `BUILD_FLOOR_RETAKE_SKIPPED` with `fields.class`, and the same line on stderr. The budget skip names `fields.budget`. The load skip names `fields.load_per_core` and `fields.threshold`.

## 5. The replay of cycle 2707 under the new policy

| Replay | Floor runs | Retakes | Skips | Result |
|---|---|---|---|---|
| Worst case: the tree changes in each floor run and each retake is green | 14 | 3 (the budget) | 11, class `budget_exhausted` | within the budget |
| Host-state shape: one tree, the same `TestDiskFloorOneHome_*` red in each run | 14 | 1 | 13, class `deterministic` | within the budget |
| The tree before this change | 14 | 14 | 0 | the cause of the 14 runs |

The tests are `TestFloorRetake_BudgetReplayOfCycle2707WorstCaseStaysWithinTheBudget` and `TestFloorRetake_BudgetReplayOfCycle2707HostStateShapeMakesOneRetake`. The replay moves C2 from hypothesis to a measured cause. The unbounded retake gave 14 extra runs in the shape of the incident. The controller gives at most the budget.

## 6. Limits

- **L1:** the ledger is in the memory of the process. A restart of the evolve process resets the budget of a cycle. The cost is bounded by the budget for each process.
- **L2:** the load reading is the one-minute load. It lags a sudden peak.
- **L3:** the replay uses scripted test runs and the recorded clock of the 14 floor runs. It does not replay the host.
- **L4:** a retake of a `deterministic` failure is no longer possible at one tree. A truly flaky test that fails the same way twice is a RED. This follows the contract of the inbox item: two equal runs at one tree end the retakes.
