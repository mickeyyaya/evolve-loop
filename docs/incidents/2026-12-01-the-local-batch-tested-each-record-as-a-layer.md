---
schema: incident-record/1
id: 2026-12-01-the-local-batch-tested-each-record-as-a-layer
title: "The local batch tested each record as a layer, so batch 2 of 67 records ran 2 h 52 min and landed nothing"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: [9b5a74829c]
items: [local-batch-runs-affected-package-tests-serially]
actions:
  - {id: A1, type: prevent, owner: console, item: local-batch-runs-affected-package-tests-serially, commit: 9b5a74829c, done: "local integration batch verifies the tip once with acs-durable", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The local batch tested each record as a layer, so batch 2 of 67 records ran 2 h 52 min and landed nothing

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

At `local`, `evolve integration batch` ran one test layer for each record. Each layer tested all the packages that the records so far affected. Local batch 2 had 67 records and ran 2 h 52 min. Layer 1 alone took about 2.5 h. The console stopped it, and main did not move.

Batch 3 had one record. Its layer took 30 min and its floor took 28 min, and it landed `378204b3ec`. The fix of slice S1c-1 removes the layer at `local`. The tip of a batch now gets one verify. The design is [local-first-s1c](../architecture/local-first-s1c.md).

## Trigger and level

- **Trigger:** the console saw that batch 2 was still in the affected-package step after 90 minutes. The process tree showed one `go test -count=1 ./internal/<pkg>/...` at a time.
- **Impact:** 2 h 52 min of the host, and 67 records that did not land. The 82 held records stayed in `bootstrap/held-records/batch2-hold`.
- **Level:** record. The cost of a batch grew with the number of records, so the queue of the local landing can not finish.

## Timeline

| Time (2026-12-01, UTC) | Event | Evidence |
|---|---|---|
| 03:19 | The dry run of `evolve integration batch --dry-run` orders 83 records, ejects 16 on conflicts and keeps 67. | item `local-batch-runs-affected-package-tests-serially` |
| 03:20:37 | Batch 2 starts with a binary built from `2269acae41`. | the item, and the decision log row of 03:20:00Z |
| 04:51:03 | After 90 minutes the batch is still in the affected-package step. The load averages are 3.93, 8.36 and 10.41. The console files the item and lets the batch run, because an abort wastes the 90 minutes. | decision log row `LOCAL BATCH THROUGHPUT` |
| 06:14:26 | The console stops batch 2 at 2 h 52 min. Main stays at `7e3fd9f`. Layer 1, the S1b record alone, took about 2.5 h. | decision log row `BATCH 2 ABORTED` |
| after 06:14 | Batch 3 holds the S1b record alone. Its layer takes 30 min and its floor takes 28 min. It lands `378204b3ec`. | the brief of slice S1c-1 |
| 07:12:40 | The verdict record of `378204b3ec` ends green. Its six tiers took 16.99 s, 752.34 s, 869.62 s, 8.96 s, 17.57 s and 2.71 s, in all 1668.2 s or 27.8 min. | `runtime/.evolve/local-ci/378204b3ec3f43b02106550aff2e9e0fcb2e0822.json` |
| later | The console runs the tier `acs-durable` one time on main `378204b3ec`. All 44 packages print `ok`. The package times sum to 78.5 s. | `scratchpad/console-queue/bootstrap/acs-durable-main.txt` |

## Key logs

```text
BATCH 2 ABORTED  at 2h52m: local batch runs a full layer per record (cmd_integration_local.go:100-101
forces L2 enforce, Pack nil) and each layer tests every package affected by the CUMULATIVE change since
base, one go test at a time (batchtest.go:175-187) = O(records x affected); layer 1 (S1b) ~2.5h, 67
layers = days.
```

The block is the decision log row of 06:14:26Z, cut to its cause.

## Root cause and contributing factors

This section describes the code at `2269acae41`, before the fix.

- **Root cause:** `localPorts` built a batch test with no pack and with the stage `enforce` (`go/cmd/evolve/cmd_integration_local.go:99-101`). So `batcher.compose` called the layer after each compose. A layer takes the paths from the batch base to the new prefix. So layer k tested the importer closure of the first k records. Each layer had a new tip, so no layer reused a green result.
- **Contributing factor, one command for each package:** each layer ran one `go test` for each pattern, one after another. Each command made its own detached worktree of the tip. The S1b record has 171 patterns, so layer 1 ran about 171 commands.
- **Contributing factor, the pack tests the same packages again:** `make test-integration` in the tiers `cover-changed` and `cover-strict` already tests each non-ACS package with `-race`. So the layer added time and no test.
- **Contributing factor, one class of tests had no tier:** the tag-free tests under `go/acs/regression/` ran only in the layer. The pack skips them.
- **Not verified:** the wall time of layers 2 to 67. Batch 2 stopped in layer 1.

## Analysis

- The design of S1 chose a layer for each record, so that a culprit is ejected before the full floor (plan decision D7). The cost is the records times the affected packages.
- The first escape was the size of the tests. The S1 tests of the local landing use three or four records. No test shows the cost of a layer for a large batch.
- The second escape was the watch of the batch. The console saw the slow step after 90 minutes.
- The base record of `7e3fd9f` had six tiers. With a seventh tier in the pack, `Watch` passes that record and never runs the new tier (F3.16 of the spec). The fix compares the tier names of a record with the pack. So the first check of the base runs only the missing tier.

## Approaches taken

1. Remove the layer at `local`, and test the tip once with the pack and the tier `acs-durable` (S1c-1). This was kept. A green batch costs one verify.
2. Run each layer as one `go test -p k` command (option E of the spec). It was dropped. Each layer still tests the closure of all earlier records, so the batch still runs N commands.
3. Cap the batch size at 4 records (option C). It was dropped: 67 records make 17 batches, about 9.8 h before any layer.
4. A bisection of a red over the prefixes (S1c-2) and keyed probes (S1c-3). These are the next slices. S1c-2 needs an operator approval of two protected files.

The one-time step for the base: after S1c-1, the record of the base `378204b3ec` has six tiers. The first batch runs the tier `acs-durable` on the base one time, through the check of the tier names. No hand move of the record is needed.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console | local-batch-runs-affected-package-tests-serially | 9b5a74829c | local integration batch verifies the tip once with acs-durable | done |
<!-- GENERATED:actions END -->

- `localPorts` builds no batch test. Pinned by `TestTrainForChoosesThePortsOfTheMainSource` and `TestIntegrationBatchLocalTestsTheTipOnce`.
- `integration.LocalPack` is the pack of the layer and the tier `acs-durable`. Pinned by `TestLocalPack_IsTheLayerPackAndTheDurableACSTierAtItsEnd` and `TestIntegrationBatchLocalRunsTheDurableACSTier`.
- `LocalCI.Read` and `Watch` compare the tier names of a record with the pack. Pinned by `TestLocalCIWatchRunsTheTiersThatTheRecordLacks` and `TestTrainAtLocalSourceRefusesABaseThatIsRedOnATierItsRecordLacks`.
- A single-record red names its batch and its tip. Pinned by `TestLocalCIRedBatchSplitsAndLandsCleanHalf`.
- A static pin that each untagged ACS test sits under `go/acs/regression/`: `TestEveryUntaggedACSTestIsInTheDurableTier`.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when a green local batch of comparable size runs one verify of about 35 min, and not 2 h 52 min. The verdict record of the tip keeps the seconds of each tier.

## Lessons

- A test step in a batch must have a cost bound that does not grow with the number of records. Measure it at the size of the real queue before it lands.
- A gate that reads a stored record must compare the record with the current list of checks. A new check must run on the old commit.
