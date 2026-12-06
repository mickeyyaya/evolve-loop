---
schema: incident-record/1
id: 2026-11-29-a-gc-floor-test-read-the-host-go-build-cache
title: "A gc floor test read the host go build cache, so a large cache turned the test red on this host"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: [SHIP_REPO_CONTRACT_GATE, BUILD_FLOOR_RETAKE_RED, AUDIT_CIPARITY_GATE_FAILED]
prs: [1929]
items: []
actions:
  - {id: A1, type: prevent, owner: console, item: "", pr: 1929, done: "readFloorThroughGC redirects GOCACHE via gccmd.SetGoCacheDir", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A gc floor test read the host go build cache, so a large cache turned the test red on this host

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

The `evolve gc` reader of the tests `TestDiskFloorOneHome_*` ran the real cache step. That step found the host go build cache through `go env GOCACHE`. On 2026-11-29 the host cache held 67.12 GB. The open-file probe of the cache step ran out of time, so `evolve gc` exited 1, and four tests failed. CI runners have a small cache, so CI stayed green. The fix adds the seam `gccmd.SetGoCacheDir`, and the test helper points it at an empty test directory.

## Trigger and level

- **Trigger:** three cycles of wave 194 went red on the same tests in the ship, build and audit phases. The console floors of three console PRs went red on the same four tests.
- **Impact:** cycles 2707, 2717 and 2720 lost their gates for about 2.5 hours. No wrong code landed.
- **Level:** record. A test on main depended on the state of the host, and the dependence stopped live cycles.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 10:30 | The audit of cycle 2717 finds the four tests red on the lane base `ade365123` too, so it does not blame the lane. | signal `AUDIT_CIPARITY_TIER_BASE_RED_ATTRIBUTED`, cycle 2717 |
| 11:24 | The ship of cycle 2720 stops on the repo-contract importer backstop: `TestDiskFloorOneHome_NewKeyAloneIsOneFloorForEveryReader` is red. | signal `SHIP_REPO_CONTRACT_GATE`, cycle 2720 |
| 12:28 | The serialized floor retake of cycle 2717 is red on the same tests. | signal `BUILD_FLOOR_RETAKE_RED`, cycle 2717 |
| 12:42 | The ship of cycle 2720 stops again for the same cause. | signal `SHIP_REPO_CONTRACT_GATE`, cycle 2720 |
| 12:57 | The audit of cycle 2707 fails on the integration tier, with these tests among 13 offenders. | signal `AUDIT_CIPARITY_GATE_FAILED`, cycle 2707 |
| about 13:45 | The console reads the failure text in its own floors and finds the host cache path, 67.12 GB, and `list open paths: context deadline exceeded`. | console floor log of PR branch `cl/swarm-pool-04` |
| about 13:50 | The console runs `go clean -cache`. Free disk goes from 127 GiB to 177 GiB. The four tests pass on main in 6.8 s. | `df` and `go test` output |
| about 14:20 | The fix branch shows the new test red before the routing change and green after it. | `go test` output on branch `cl/gc-floor-test-reads-no-host-cache` |

## Key logs

```text
cmd_disk_floor_one_home_test.go:110: evolve gc exit 1:
evolve gc --dry-run: 0 go build cache file(s) would be trimmed to fit the 20.00 GB cap (0.00 GB, least recently used first); 67.12 GB would remain
evolve gc: go build cache error: spared .../go-build/10/1090...-a: liveness unknown: list open paths: context deadline exceeded
```

## Root cause and contributing factors

This section describes the code at `ade365123`, before the fix.

- **Root cause:** `readFloorThroughGC` in `go/cmd/evolve/cmd_disk_floor_one_home_test.go` ran `evolve gc --dry-run --only cache`. It replaced the free disk reading through `gccmd.SetDiskFreeBytes`. No seam replaced the cache directory. `gcRun.goCache` read the host cache through `GoCacheDir` (`go/internal/cli/gccmd/cmd_gc.go:514`).
- **Contributing factor:** the cache step spares an entry when the open-file probe cannot answer. On a cache of 67.12 GB the probe ran out of time, so the step reported errors and exited 1.
- **Contributing factor:** the host cache grew past its 20 GB cap. The cap never trims an entry younger than two hours, and many builds ran at the same time.
- **Not verified:** the commit that added the gc reader to the test. The test file changed on 2026-11-25 (`00b778e32`) and on 2026-11-29 (`41079144b`).

## Analysis

- The test asserts the floor reading of `evolve gc`. The size of the host cache is not part of that assertion, so the host cache is not a valid input.
- The other readers of the same test (loop preflight and cycle start) took all their inputs from the test. Only the gc reader reached the host.

## Approaches taken

1. Clear the host cache (`go clean -cache`). This unblocked the cycles at once, but the cache grows back.
2. Add the seam `SetGoCacheDir` beside `SetDiskFreeBytes`, and make the test set it to an empty test directory. This removes the host input. It is the root-cause fix.
3. Run the test with `gctest.WorktreeEnv`, as the `gccmd` package tests do. This also isolates the host, but it changes each reader of the shared test table. Approach 2 is smaller.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | #1929 | readFloorThroughGC redirects GOCACHE via gccmd.SetGoCacheDir | done |
<!-- GENERATED:actions END -->

- The seam `gccmd.SetGoCacheDir` and the test `TestSetGoCacheDir_TheCacheStepReadsTheNamedDirUntilTheRestore`.
- `readFloorThroughGC` sets the seam to a test directory.
- The regression test `TestDiskFloorOneHome_GCReadsTheTestCacheNotTheHostCache` asserts that the cache trim names the test directory. It is red when the cache step reads `GoCacheDir` directly.
- The package note of `internal/cli/gccmd` states the rule as an invariant.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the console floors and the lane floors keep the four tests green while the host cache is over its cap.

## Lessons

- A test that runs a verb in process must replace each host input of that verb, not only the input that it asserts.
- A red test that is red on the lane base too points at main or at the host. Read its failure text before the next retake.
