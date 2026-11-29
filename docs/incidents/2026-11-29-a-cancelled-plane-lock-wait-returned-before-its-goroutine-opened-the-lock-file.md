---
schema: incident-record/1
id: 2026-11-29-a-cancelled-plane-lock-wait-returned-before-its-goroutine-opened-the-lock-file
title: "A cancelled plane write lock wait returned before its goroutine opened the lock file"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [1894]
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A cancelled plane write lock wait returned before its goroutine opened the lock file

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

PR #1894 builds the F12 bookkeeping flush. In round 5, the second commit gate found a defect in a draft of its plane write lock. When the caller cancelled its context, the wait returned at once. The goroutine that took the lock opened the lock file later. A test that removes its temporary directory can race with that open.

No wrong code reached main. The draft was fixed before the ship by `flock.LockWithinContext`. It ends the wait through one abandon step and opens the file before it returns.

## Trigger and level

- **Trigger:** gate 2 of the F12 ship chain refused the change on 2026-11-29 (the console tracker note for 04:55Z names the round and the cause). The defect was in a draft of `planeWriteLockWithin`, not in code on main.
- **Impact:** one extra fix round, and one extra gate run. The draft never reached CI.
- **Level:** record. A real concurrency defect was found by a gate and not by a test, and the fix changed a shared adapter (`go/internal/adapters/flock`).
- **Not verified:** the draft text of `planeWriteLockWithin` is not kept in git, because the branch holds one squashed commit. The text below about the draft comes from the commit message of `5bb69bdf1` and from the console tracker note. It does not come from a diff.

## Timeline

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| before 04:55 | The F12 draft wraps `flock.LockWithin` in its own goroutine so that a cancelled flush can return at once. | the commit message of `5bb69bdf1` ("no second goroutine layer") |
| about 04:55 | Gate 2 of round 5 finds that the outer goroutine can return on cancel before `LockWithin` runs `openLockFile` (`MkdirAll` and `O_CREATE`). | the console tracker note of 04:55Z |
| 04:55 to 05:55 | The fix adds `flock.LockWithinContext`. The new test probes "the lock is free" inside `onSettled`. The old two-layer design is killed 20 of 20 times by it. | the commit message of `5bb69bdf1` |
| by 05:55 | PR #1894 is shipped, green and bound. | the console tracker note of 05:55Z |

## Key logs

The gate text is not kept. The only durable evidence is the fixed code and its test. Source: commit `5bb69bdf1` on the branch `cl/train-f12-bookkeeping-flush`, which is not on `origin/main` at the time of writing.

```text
go/internal/adapters/flock/lockwithin.go:74   func LockWithin(path, wait, onSettled)  -> delegates to LockWithinContext
go/internal/adapters/flock/lockwithin.go:78   func LockWithinContext(ctx, path, wait, onSettled)
go/internal/adapters/flock/lockwithin.go:79   f, err := openLockFile(path)        // runs before the call can return
go/internal/adapters/flock/lockwithin.go:49   case <-ctx.Done():                  // same abandon step as the deadline
```

## Root cause and contributing factors

- **Root cause:** a cancelled wait and the goroutine that takes the lock were two separate layers. The outer layer returned on cancel. The inner layer opened the lock file after that. So the open ran after its caller had gone. A test that owned the directory then raced with the open.
- **Why one layer is correct:** on `origin/main`, `LockWithin` opens the file before it starts its goroutine (`go/internal/adapters/flock/lockwithin.go:70`). It ends the wait with one compare-and-swap (`lockwithin.go:47`, state `stateWaiting` to `stateAbandoned`). The deadline was the only reason to end a wait there (`lockwithin.go:41-51`). A done context needs the same step, not a second goroutine.
- **Contributing factor:** `LockWithin` had no context parameter, so the plane lock helper added its own layer to get cancel.

## Analysis

The defect needs two events in a fixed order: the cancel, then the late open. On a fast host the open runs first, so a plain run of the test passes. The gate found it by reading the structure of the helper. The fix made the order impossible, because the open now runs before the wait starts. The tests probe the state inside `onSettled`, which is the one point where the late lock is known to be released or held.

The earlier tests did not catch it. I cannot verify what they asserted, because the earlier rounds are not kept in git.

## Approaches taken

| Approach | Result | Kept |
|---|---|---|
| Keep the outer goroutine and wait for the inner one after cancel | The caller blocks until the lock is free, which defeats the cancel | No |
| Open the lock file in the outer layer, then start the inner goroutine | Fixes the order but keeps two abandon paths | No |
| Add `LockWithinContext`; a done context uses the same abandon step as the deadline, and `LockWithin` delegates to it | One abandon path, the file is open before return, no second layer | Yes |

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Fixed by PR #1894: `flock.LockWithinContext` (`go/internal/adapters/flock/lockwithin.go:78` on commit `5bb69bdf1`), called by `planeWriteLockWithin` (`go/cmd/evolve/cmd_loop_planeflush.go:40-44`).
- Regression test: `TestPlaneWriteLockWithin_ACancelledContextEndsTheWaitAndLeaksNoLock` in `go/cmd/evolve/cmd_syncmain_planelock_test.go:106`. The commit message states that it passes 50 of 50 runs under `-race`, and that it kills the old two-layer design 20 of 20 times. I did not run it, because the branch is not on `origin/main`.
- Coverage index row: added in `REGRESSION-COVERAGE-INDEX.md` as covered by this test.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The fix is in PR #1894. Verify the path:line claims again after the batch lands it on main.

## Lessons

- A wait that a deadline can end must also end on a done context, through the same abandon step. A second goroutine layer for cancel creates a window in which the work runs after its caller.
- A test of an abandoned wait must probe the state inside the settle callback, not after the return. The return is too early to know if a late lock is held.
- Gates that read structure find defects that a fast host hides. The commit gate for a concurrency change must stay in the ship chain.
