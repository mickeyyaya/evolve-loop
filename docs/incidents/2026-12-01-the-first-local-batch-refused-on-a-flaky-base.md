---
schema: incident-record/1
id: 2026-12-01-the-first-local-batch-refused-on-a-flaky-base
title: "The first local batch refused on a flaky base, and no verb can rerun the floor of main"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: [378204b3ec]
items: []
actions:
  - {id: A1, type: prevent, owner: console, item: "", commit: 378204b3ec, done: "evolve integration rerun added and keepOutput preserves failure lines", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The first local batch refused on a flaky base, and no verb can rerun the floor of main

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

On 2026-12-01 at 01:27Z the first local batch (`evolve integration batch` at `integration.main_source: local`) refused to run. It said that main `7e3fd9f` was red. The red was a flake: a rerun of the same floor on the same commit exited 0. The operator had no way to clear the red, because no verb reran the floor of main at `local`. The verdict record also lost the line that names the failed package. This slice adds `evolve integration rerun` and keeps the failure lines in the stored output.

## Trigger and level

- **Trigger:** the batch printed `main 7e3fd9f is not green (red), so a batch would test a red base`. Then it printed `Next: rerun the failed job of main when the red is a flake, or land the fix alone with --main-red-fix <PR>`.
- **Impact:** one flaky base blocked every local landing. The only way out was a hand edit of the gate evidence, and that is not allowed.
- **Level:** record. The advice line named a remedy that the operator had no way to run.

## Timeline

| Time (2026-12-01, UTC) | Event | Evidence |
|---|---|---|
| 01:27 | The first local batch refuses: main `7e3fd9f` is red. | the output of `evolve integration batch` |
| after 01:27 | The console reads the verdict record. It shows red on the tier `cover-changed`. The stored output ends with a bare `FAIL` and `make: *** [test-integration] Error 1`. The line that names the failed package is not there. | `runtime/.evolve/local-ci/7e3fd9f188f7cc3805b456b7c7c9a599fda30fd2.json` |
| after 01:27 | The console reruns `make test-integration` on the same commit. It exits 0 and prints no `FAIL` line. | `scratchpad/console-queue/bootstrap/base-ti-full.txt` (414 lines) |

## Key logs

```text
main 7e3fd9f is not green (red), so a batch would test a red base
Next: rerun the failed job of main when the red is a flake, or land the fix alone with --main-red-fix <PR>
```

```text
FAIL
make: *** [test-integration] Error 1
```

The second block is the end of the stored output of the tier `cover-changed`. The host load was about 66 to 100 during that floor. `make test-integration` started about 42 test binaries at one time.

## Root cause and contributing factors

This section describes the code at `4c7b5fe4b0`, before the fix.

- **Root cause 1, no local rerun verb:** at `local`, only `Merger.test` called `LocalCI.Rerun`, and it did so for a batch tip. No verb reran the floor of the head of main. The advice line of `mainRefusalHint` named the rerun of a GitHub job.
- **Root cause 2, the record cut the failure line:** `tail` in `go/internal/integration/localci.go` kept the last 4096 bytes of the tier output. A go test run prints the `FAIL <package>` line before many later lines, so the tail lost it. The record gave no way to diagnose the red.
- **Contributing factor, the floor runs at the load it makes:** `make test-integration` starts about 42 test binaries at one time. A test with a time limit can fail on a host at load 66 to 100.
- **Not verified:** which test failed. The record has no line that names it, and the rerun was green.

## Analysis

- A gate that can go red by chance needs a verb that reruns it. Without the verb, a flake has the same cost as a real defect.
- The rerun is safe, because it runs only the red tier and the tiers behind it. The record of a green tier stays.

## Approaches taken

1. Add the sub-verb `evolve integration rerun`. It calls `LocalCI.Rerun` through the one `integrationEnv.localCI` pack. It refuses at `github` and names `gh run rerun --failed`. This is the chosen fix.
2. Let `integration batch` rerun a red base by itself. This hides a real red behind a retry, and the operator does not see the flake. It was not chosen.
3. Delete the record of the red tier by hand. The gate evidence is not editable, so this is not allowed.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | 378204b3ec | evolve integration rerun added and keepOutput preserves failure lines | done |
<!-- GENERATED:actions END -->

- The sub-verb `evolve integration rerun [--tip SHA] [--project-root P]`. Its tests are `TestIntegrationRerunOfARedMainAtLocalRunsTheRedTierAgainAndGoesGreen`, `TestIntegrationRerunThatStaysRedExitsOneAndNamesTheTier`, `TestIntegrationRerunOfAGreenRecordPrintsGreenAndRunsNothing`, `TestIntegrationRerunWithNoRecordExitsTwoAndNamesTheBatchVerb` and `TestIntegrationRerunAtGitHubRefusesAndNamesGhRunRerun`.
- The advice line at `local` names `evolve integration rerun`. At `github` it keeps its text. Its tests are `TestMainRefusalAdviceNamesRerunAtLocalAndKeepsTheGitHubText` and `TestIntegrationBatchAtLocalOnARedMainAdvisesTheRerunVerb`.
- `keepOutput` in `go/internal/integration/tieroutput.go` keeps each line that holds `--- FAIL`, `panic:`, `make: ***` or `timed out`, and each line that starts with `FAIL`. It keeps them with the tail, inside the limit of 4096 bytes. Its tests are in `localci_output_test.go`. `TestLocalCIRunKeepsTheFailureLineThatFallsOutsideTheTail` was red before the change.
- Two pin tests from the architecture review of slice S1: `TestShipReleaseAtLocalSourceStillPushesTheBranch` with `TestKeepsBranchLocalOnlyForAManualShipAtTheLocalSource`, and `TestPlaneOnABareHubFindsTheLinkedWorktreeThatHoldsMain`.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when a local batch that meets a flaky base ends with one `evolve integration rerun` and not with a hand edit.

## Open follow-up

- Bound the test parallelism of the local floor, so that the floor does not make the load that flakes it. This is component T1 of the 10x plan. This slice does not change the parallelism. Closed on 2026-12-01 by slice T1a (main `198cdf1545`): each command of the local floor runs at the console share of 6 tokens. The regression index row names its tests.

## Lessons

- Each advice line must name a command that the operator can run in the current mode.
- A stored log must keep the lines that name the failure, not only the last lines.
