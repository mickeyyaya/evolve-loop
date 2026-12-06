---
schema: incident-record/1
id: 2026-12-01-local-batches-4-and-5-failed-to-land-s1c-1-on-a-loaded-host
title: "Local batches 4 and 5 failed to land S1c-1, because cmd/evolve passed its time limit on a loaded host"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: [198cdf1545]
items: [flaky-test-train-record-wait-interrupt-under-load, cmd-evolve-four-long-tests-use-most-of-the-package-limit, console-sop-zsh-kill-of-a-pid-list-needs-word-split]
actions:
  - {id: A1, type: prevent, owner: console, item: "", commit: 198cdf1545, done: "local floor runs capped at k = 6 CPU tokens (T1a)", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# Local batches 4 and 5 failed to land S1c-1, because cmd/evolve passed its time limit on a loaded host

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-12-01, local batches 4 and 5 failed to land the slice S1c-1. In each batch, a run of the tier `cover-changed` was red, because the package `cmd/evolve` failed at 1204.8 s and at 1202.8 s. Its limit is 1200 s (`TEST_TIMEOUT ?= 20m`). The host load was 50 to 90 (decision rows of 10:28:09Z: 50-89; 11:10:46Z: 60-90). A repro of `cmd/evolve` at the S1c-1 commit `df3a043752` passed in 826 s at load 28, so S1c-1 had no defect. Batch 6 landed S1c-1 on a quiet host at 11:55Z, with the floor lanes paused by a typed resume check.

The structural fix is component T1 of the 10x plan. Its slice T1a landed at 15:07Z: each local floor run now uses k = 6 CPU tokens. The first capped batch, batch 10, ran `cover-changed` in 931 s and `cover-strict` in 787 s. The uncapped batch 9 took 1012 s and 1083 s.

In the stop of batch 5, the first kill missed an orphan `make` tree, because zsh does not split the words of an unquoted variable.

## Trigger and level

- **Trigger:** batch 4 ejected S1c-1 at 10:28Z after two red runs of `cover-changed`. Batch 5 was red the same way, and the console stopped it at 10:56Z.
- **Impact:** S1c-1 landed about two hours after its first batch started (09:49Z to 11:55Z). Each red run of the tier took about 21 minutes.
- **Level:** record. One failure came back in two batches, and a gate of the local floor depends on the host load.

## Timeline

The times are UTC on 2026-12-01. `fix.launched`, `decisions.tsv`, `state.json`, `items-pending/` and `bootstrap/` are in `scratchpad/console-queue/`, the work folder of the console. The verdict records are in `runtime/.evolve/local-ci/`. The logs of batches 4 and 5 are not kept: `bootstrap/` holds `batch6.log` and later logs only.

| Time | Event | Evidence |
|---|---|---|
| 09:49 | The console ships S1c-1 locally as `df3a043752`, and local batch 4 starts. | `fix.launched`, row of 09:49:02Z |
| 10:15 | The console writes the item for a flaky test that races a 1-second wait under load. | `created_at` of `items-pending/flaky-train-record-wait-test.json` |
| 10:20 | The tip of batch 4 is red on `cover-changed`: `TestTrainRecordPropagatesHeadOIDErrorsAndWaitInterrupts`, at load 89. The batch reruns the red tier. | `decisions.tsv`, row of 10:20:12Z |
| 10:27 | The rerun on tip `39e3d3b` is red: `cmd/evolve` fails at 1204.837 s. The tier took 1269 s. | the verdict record `39e3d3b11b3b…json`, `finished_at` 10:26:59Z |
| 10:28 | Batch 4 ejects S1c-1. The console pauses the floor lanes during landing batches, with a typed pause. Batch 5 starts at load 10.8. | `decisions.tsv`, row of 10:28:09Z |
| 10:50 | The verdict record of tip `4c32d807` is red: `cmd/evolve` fails at 1202.809 s. The tier took 1283 s. | the verdict record `4c32d807779b…json`, `finished_at` 10:49:54Z |
| 10:56 | The console stops batch 5 and its orphan `make` tree of 19 processes. The first kill missed. | `decisions.tsv`, row of 10:56:25Z |
| 10:56 | The 30 new or changed tests of S1c-1 in `cmd/evolve` take 27 s in total. So they are not the cause. | `decisions.tsv`, row of 10:56:25Z |
| 11:10 | A repro of `cmd/evolve` at `df3a043752` passes in 826 s at load 28, with no hang. | `decisions.tsv`, row of 11:10:46Z |
| 11:12 | Batch 6 starts at load 8, with the lanes paused (typed). Its log goes to a file. | `fix.launched`, row of 11:12:46Z |
| 11:53 | Batch 6 is green: `cover-changed` 1170 s, `cover-strict` 1121 s, `acs-durable` 42 s. | the verdict record `9b5a74829c2d…json`; `bootstrap/batch6.log` |
| 11:55 | S1c-1 is on local main `9b5a74829c`. | `fix.launched`, row of 11:55:09Z |
| 15:07 | Batch 9 lands T1a. It ran on the binary of before T1a: `cover-changed` 1012 s, `cover-strict` 1083 s. | `decisions.tsv`, row of 15:07:28Z; the verdict record `198cdf154505…json` |
| 16:03 | Batch 10 is green with each tier at 6 tokens: `cover-changed` 931 s, `cover-strict` 787 s. | the verdict record `7bee2c019db3…json`; `bootstrap/batch10.log` |

The tip of batch 5 is a synthesis: the record of `4c32d807` finished at 10:49:54Z, inside the window of batch 5.

## Key logs

```text
FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	1204.837s
FAIL
make: *** [test-integration] Error 1
```

Source: the verdict record of `39e3d3b11b3b`, tier `cover-changed`, the failure lines of the stored output.

```text
FAIL	github.com/mickeyyaya/evolve-loop/go/cmd/evolve	1202.809s
FAIL
make: *** [test-integration] Error 1
```

Source: the verdict record of `4c32d807779b`, tier `cover-changed`, the failure lines of the stored output.

```text
2026-12-01T11:10:46Z  BATCH 4/5 ROOT CAUSE (measured)  repro of cmd/evolve -race -timeout 20m
-tags integration in a hub worktree at df3a043752: PASS in 826 s at load 28, no hang. Long tests:
TestRatchet_CheckPassesOnTheRealModule 330 s, TestKBRecallFlip_TextOutputNamesTheDecision 324 s,
TestLegacyAdvisorDispatch_MatchesTheGolden 283 s, TestJourneySettle... 170 s. The floor ran at
load 60-90 (its own ~40 packages + the S3a builder -race suites) and cmd/evolve passed 20 m.
```

Source: `decisions.tsv`, row of 11:10:46Z, trimmed and wrapped.

```text
{"name": "cover-changed", "green": true, "seconds": 930.964081125, "tokens": 6}
{"name": "cover-strict", "green": true, "seconds": 787.414001958, "tokens": 6}
```

Source: the verdict record of `7bee2c019db3`, two of its seven tiers, with the `output` field left out.

## Root cause and contributing factors

- **Root cause, an unbounded floor on a shared host (verified):** before T1a, `make test-integration` ran about 40 packages at once with no CPU bound. The S3a builder ran its `-race` suites beside it, and the load was 50 to 90 (decision rows of 10:28:09Z: 50-89; 11:10:46Z: 60-90).
- **The limit (verified):** `TEST_TIMEOUT ?= 20m` (`go/Makefile:124`) bounds each package. `cmd/evolve` took 826 s at load 28 and 798 s at load 11 (`decisions.tsv`, rows of 11:10:46Z and 10:28:09Z). At load 50 to 90 (the same two rows) it passed 1200 s.
- **Contributing factor, four long tests:** four tests of `cmd/evolve` take 170 s to 330 s each. They use most of the margin of the package. The item `cmd-evolve-four-long-tests-use-most-of-the-package-limit` tracks them.
- **Contributing factor, a flake at load 89:** the first red of batch 4 was `TestTrainRecordPropagatesHeadOIDErrorsAndWaitInterrupts`, which races a 1-second wait. The item `flaky-test-train-record-wait-interrupt-under-load` tracks it.
- **Contributing factor, a missed kill:** the first kill of the batch-5 tree used an unquoted zsh variable that held many process ids. zsh does not split it into words, so the kill missed. A rerun with `${=T}` stopped 19 processes.
- **Not verified:** that the time limit stopped the package. The stored output names no test and holds no `panic:` line. The evidence is the time of 1204.8 s against the limit of 1200 s.
- **Not verified:** that the kill skipped the resume step of the queue. The kept evidence shows only the change of batch 6: its log goes to a file, "so a kill cannot skip the resume step".

## Analysis

- A per-package limit is a gate that depends on the host load. The same package passed at load 28 and failed at load 50 to 90 (decision rows of 10:28:09Z and 11:10:46Z).
- The [record of the first local batch](2026-12-01-the-first-local-batch-refused-on-a-flaky-base.md) named the same factor at 01:27Z, and its open follow-up was T1. T1a was not built when batches 4 and 5 ran.
- The pause of the floor lanes was not enough for batch 5. It started at load 10.8, but the floor and the S3a builder raised the load again.
- The repro separated a hang from a slow run. A PASS in 826 s with no hang showed that S1c-1 was not at fault.
- The cap of T1a removes the cause: the floor no longer takes the whole host. Batch 10 was faster on both tiers. The host load of batch 10 is not kept, so this record cannot separate the effect of the cap from a quieter host.
- The bash rules of the repository target bash 3.2. The console shell is zsh, and its word rules differ. A kill by a variable needs `${=VAR}` in zsh.

## Approaches taken

1. Rerun the red tier. Batch 4 did this by itself. The rerun was red again.
2. Pause the floor lanes during a landing batch, with a typed pause. It is chosen, and the queue keeps it (`state.json`, kind `landing-batch-done`).
3. Run `cmd/evolve` alone in a repro worktree. It is chosen as the diagnosis. It passed in 826 s.
4. Retry on a quiet host, after the S3a build. It is chosen, and batch 6 landed S1c-1.
5. Cap the CPU of each local floor run (T1a). It is the chosen structural fix, and it landed in `198cdf1545`.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | 198cdf1545 | local floor runs capped at k = 6 CPU tokens (T1a) | done |
<!-- GENERATED:actions END -->

- T1a landed in `198cdf1545`. A console run of the local floor uses half of `gates.cpu_token_pool` as `GOMAXPROCS`, and as `-p` and `-parallel` of a direct `go test` (`docs/architecture/control-flags.md`). On this host that is 6 tokens.
- Its tests include `TestBatchTest_EachGoTestOfTheFloorStartsAtTheConsoleK`, `TestLocalCI_TheRerunAndTheLocalFloorRunEachTierAtTheConsoleK`, `TestConsoleShare_IsHalfThePoolWithAFloorOfOne` and `TestLocalCIWatchKeepsTheTokensOfEachTierBesideItsSeconds`.
- The verdict record keeps the tokens of each tier beside its seconds.
- The console pauses the floor lanes during each landing batch. The typed resume check `landing-batch-done` resumes them when the batch exits.
- The item `flaky-test-train-record-wait-interrupt-under-load` tracks the flake of batch 4. This change files it in the inbox.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- One capped batch is on record. Batch 10 ran `cover-changed` in 931 s and `cover-strict` in 787 s, against 1012 s and 1083 s in batch 9.
- On 2026-12-02 on main `7bee2c019d`, the four tests named above passed: 5/5 PASS with `TestPool_TheDefaultLeavesTwoCPUsAndAFloorOfOne`.
- The next check is the time of `cmd/evolve` inside `cover-changed` in a capped batch at a high host load. The verdict record stores the tier time, not the package time.

## Open follow-up

- Shorten or split the four long tests of `cmd/evolve`. The decision row of 11:10:46Z names them as an item candidate for T3d. The item `cmd-evolve-four-long-tests-use-most-of-the-package-limit` tracks this.
- Fix the flake of `TestTrainRecordPropagatesHeadOIDErrorsAndWaitInterrupts` through its item.
- Keep the host load of each batch in its record, so that a slow tier shows its cause.
- Add the zsh word rule to [the console check-in SOP](../operations/console-checkin-sop.md), beside its rule R3 about zsh. No document holds it yet. The item `console-sop-zsh-kill-of-a-pid-list-needs-word-split` tracks this.

## Lessons

- A gate with a time limit must run at a bounded CPU share, or its verdict depends on the host load. T1a makes this bound.
- Before you call a red package a defect, run it alone. A pass with no hang shows a load problem.
- In zsh, use `${=VAR}` to split a list of process ids. A kill that misses leaves an orphan tree that keeps the load high.
