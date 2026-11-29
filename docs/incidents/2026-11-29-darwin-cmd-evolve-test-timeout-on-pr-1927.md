---
schema: incident-record/1
id: 2026-11-29-darwin-cmd-evolve-test-timeout-on-pr-1927
title: "The darwin Go job of PR #1927 hit the 30-minute test timeout in cmd/evolve, though the PR changed only sandbox and bridge test files"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1927, 1947]
items: [cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout, ci-classify-names-a-test-timeout-and-a-rerun-red]
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The darwin Go job of PR #1927 hit the 30-minute test timeout in cmd/evolve, though the PR changed only sandbox and bridge test files

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-11-29 the darwin Go job of PR #1927 failed with `panic: test timed out after 30m0s` in `go/cmd/evolve` (`src-01`). The package ran for 1815.710 s (`src-03`). The PR changed only two test files, in `internal/adapters/sandbox` and in `internal/bridge`. A rerun of the failed job passed, and the console recorded the PR (`src-02`).

This is the known near-limit class of the [2026-11-26 record](2026-11-26-cmd-evolve-darwin-suite-at-the-30m-limit.md). The cause is a hypothesis. The status is fixed: PR #1947 moves the dossier-show mutant harness out of `cmd/evolve`, and it landed on main in batch PR #1948 (commit `f92f10e88`). On the macOS job of that batch, `cmd/evolve` ran 961.282 s (`src-07`). That is check 1 of the 5 checks of the measure. Here `fixed` means only that the fix landed on main: the cause stays a hypothesis, and the status `verified` waits for the 5 checks.

## Trigger and level

- **Trigger:** the darwin job of the `required` workflow of PR #1927 ended with exit code 2 at 17:30:23 (`src-01`).
- **Impact:** one rerun of the darwin job. The console recorded the PR 34 min 47 s after the red job ended (`src-01`, `src-02`). No wrong code landed.
- **Level:** record. It is one more red of a recorded class, in a PR that did not touch the package.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 16:53:50 | The commit `5de879edd` of PR #1927 changes `go/internal/adapters/sandbox/messaging_test.go` and `go/internal/bridge/sandbox_wrap_test.go` only. | commit `5de879edd` |
| 16:53:56 | The gate queue prints "cl-swq-04 gate rc=0 ship rc=0 PR #1927 created" (file time). | `src-04` |
| 16:54:35.0296780 | The darwin job starts, on the merge ref `pull/1927/merge`. | `src-03`, lines 1 and 34 |
| 17:29:59.9217040 | `panic: test timed out after 30m0s`. A running test is `TestCLIContract_HarnessKillsEachMutantOfDossierShow/write-in-home`. | `src-01` |
| 17:30:20.5285120 | `go test` prints `FAIL` for `go/cmd/evolve` after 1815.710 s. | `src-03`, line 292106 |
| 17:30:23.5949450 | The job ends: `make: *** [test-integration] Error 1`, then exit code 2. | `src-01` |
| 17:33:25 | The console saves the full log of the job (file time). | `src-03` |
| not captured | The console asks for a rerun of the failed job. The job id and the log of the rerun are not captured. | `src-02` |
| 18:05:10 | The console task prints "rerun rc=0", "#1927 ci rc=0" and "recorded PR #1927" (file time). | `src-02` |
| 21:07:17.1633120 | The darwin job of PR #1936 hits the same panic. Three subtests of `TestCLIContract_HarnessKillsEachMutantOfDossierShow` run, each for 4m17s. | `src-05` |
| 22:50:35 | PR #1947 lands on main in batch PR #1948, with PRs 1929, 1940 and 1946, as commit `f92f10e88`. | commit `f92f10e88` |
| 23:12:32.4339830 | On the macOS job of batch PR #1948, `go test` prints `ok` for `go/cmd/evolve` after 961.282 s. | `src-07`, line 289609 |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`. The ids `src-01` and `src-02` are the ids of the manifest of the bundle `bundles-wave194/2026-11-29-darwin-cmd-evolve-test-timeout-on-pr-1927/`, where each copy is `src-NN-<file>`. The row of each other source names its place. A "file time" is the modification time of the source at its source address, read with `stat` on 2026-11-30.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `ci1927-extract.txt`, a verbatim extract of the log of run 46286563280, job 141420568320 | `fa563e1490d903fcd438822f7df766caf45fe943f6676f13eb03701c2c138fdb` |
| `src-02` | `bse4hkqny.output`, the rerun task | `fa4e1a868bc5b2a6c627e93723f156e33ed5c2d980bc8bc702198726bc002b2f` |
| `src-03` | `ci1927.txt`, the full log of 292567 lines, as `<sha256>.ci1927.txt` | `d886907b4246e2566851a27ee40a512f0bddeec8083848e37b025aeeac39c4fb` |
| `src-04` | `boojr7xgx.output`, the gate queue, as `<sha256>.boojr7xgx.output` | `13a465f80041cf0a8db40cb74eda5a424fc54d34cda2ea7a0d3da032fab0fc5f` |
| `src-05` | `job-141481735188.txt`, the darwin job of PR #1936, as `<sha256>.pr1936-job-141481735188.txt` | `2be1d33f0a23dc4667a49ae257df3b82f9c11f8b0a344f834622f605ff2299a1` |
| `src-06` | `status.json` of wave 194, copy `src-02` of the bundle `2026-11-29-wave-194-verify-lock-contention` | `cf2b751b48d4032ff1552142c1d2a948efd1e79a74959712e96971b643211731` |
| `src-07` | the log of the macOS job 141526193804 of run 46320025023, batch PR #1948, as `<sha256>.pr1948-macos-job-141526193804.log` | `b4dc8e26f150490db471e1e236e47a02c2d333ad4ffd61aeb62785919bfc64f0` |

`src-01` names the sha256 of `src-03` in its first line. The panic (`src-01`, lines 289033 to 289037 of `src-03`):

```text
2026-11-29T17:29:59.9217040Z panic: test timed out after 30m0s
2026-11-29T17:29:59.9321580Z 	running tests:
2026-11-29T17:29:59.9424570Z 		TestCLIContract_HarnessKillsEachMutantOfDossierShow/write-in-home (14s)
2026-11-29T17:29:59.9529010Z 		TestJourney_TheWaveRecordEndsBeforeTheHaltWritesItsFinalJSON/wave (4s)
2026-11-29T17:29:59.9633950Z 		TestStopJourney_AGreenBatchThatFixesNoKeyIsHeldAtEnforceAndLandsAtShadow/enforce (3s)
```

The package result (`src-03`, line 292106) and the rerun (`src-02`):

```text
2026-11-29T17:30:20.5285120Z FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	1815.710s
rerun rc=0
#1927 ci rc=0
```

## Root cause and contributing factors

- **Not the change of the PR:** the commit `5de879edd` changes only two `_test.go` files of other packages. Go compiles a `_test.go` file only into the test binary of its own package, so the change does not change the test binary of `cmd/evolve`.
- **Root cause (hypothesis):** the `cmd/evolve` package runs close to the 30-minute `go test` limit on the darwin runner. It ran 1815.710 s here (`src-03`) and 1807.872 s on PR #1936 (`src-05`). The [2026-11-26 record](2026-11-26-cmd-evolve-darwin-suite-at-the-30m-limit.md) names the mutant harness of `TestCLIContract_HarnessKillsEachMutantOfDossierShow`. It runs one subtest for each mutant, and each subtest took 1m39s in that record.
- **What the rerun shows:** the rerun used the same merge ref and passed (`src-02`). So the code alone does not decide the red. The rerun is not a controlled rerun of one named factor, because the runner and its load also changed. So it does not confirm the cause.
- **Contributing factor:** the item `cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout` was a focus item of wave 194 (`src-06`). No lane built it before this red.

## Analysis

- **Symptom:** the timeout panic in `go/cmd/evolve`, at 17:29:59 (`src-01`).
- **Chain (hypothesis):** 1. the darwin job fails ← 2. `go test` stops `cmd/evolve` at its 30-minute limit ← 3. the package needs about 30 minutes on this runner ← 4. the mutant harness runs one subtest for each mutant inside `cmd/evolve`.
- **Repeat:** on 2026-11-29 the same panic also hit PRs 1895 and 1897 (a record on the branch `cl/swarm-docs-incidents`, not on main) and PR #1936 (`src-05`). The 2026-11-26 record lists 4 earlier reds.
- **Escape:** a rerun turns the job green, so each red costs one rerun and the class stays. The item `ci-classify-names-a-test-timeout-and-a-rerun-red` of the 2026-11-26 record names a timeout red and counts a rerun green. If the console ran `evolve ci classify` on this red, its output is not captured.
- **Instance fix:** the rerun (`src-02`).
- **Class fix:** PR #1947 moves the dossier-show mutant harness out of `cmd/evolve`, so that it leaves the macOS run. It landed in batch PR #1948. On the macOS job of that batch, `cmd/evolve` ran 961.282 s (`src-07`). The batch also holds three other PRs, so this run does not show how much of the gain comes from PR #1947.
- **Regression test:** none in this record. The measure of the item is the margin of `cmd/evolve` on the macOS job.

## Approaches taken

1. **Rerun the failed job** (`src-02`). Kept as the immediate recovery. It passed, and it hides the class.
2. **Move the harness out of `cmd/evolve`** (PR #1947). Kept: it landed in batch PR #1948. It removes the time of the mutant subtests from the package run. The first macOS run after it gives 961.282 s (`src-07`).
3. **Raise the timeout.** Rejected, as in the 2026-11-26 record: it hides the growth of the package, and the operator owns the value.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Done: PR #1947 landed. Read the time of `cmd/evolve` on the macOS job of the next four PRs. The target of the item is at least 10 minutes of margin.
- Build the item `ci-classify-names-a-test-timeout-and-a-rerun-red`, so that each rerun green of this class is counted.
- Capture the job id and the log of each rerun, so that the record of a rerun has its own evidence.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the duration of `go/cmd/evolve` on the macOS job after PR #1947 merges. The target is 1200 s or less, which is 10 minutes of margin, on each of the next five PRs.
- Check 1 of 5: 961.282 s on the macOS job of batch PR #1948 (`src-07`). It meets the target.

## Lessons

- A red in a package that a PR does not touch is a property of main or of the runner. Read the changed files before the first rerun.
- A rerun green is a recovery, not a fix. The count of reruns of one class sets its priority.
