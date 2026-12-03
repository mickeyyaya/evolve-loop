# Build Explanation — Cycle 2752

## Build Binding
- Cycle: 2752
- Base SHA: 593fe0e9770e9e0923f1951b59e07cd652a1f15e

## Summary
The build-floor retake lock helper now emits `HOST_VERIFY_LOCK_WAIT` when it waits on a held integration-tier lock.

## Rationale
`lanetime.readCycle` subtracts every `HOST_VERIFY_LOCK_WAIT` duration from phase host time. Previously `acquireFloorRetakeLock` called `flock.LockWithin` without a wait signal, so `lanetime.Check` counted retake contention as build gate time. Checking `flock.TryLock` first identifies real contention cleanly and keeps a free or unopenable lock silent.

## Changed Areas
- `go/internal/core/build_floor_retake.go` — `acquireFloorRetakeLock` probes `flock.TryLock` first and measures wait time with `flock.LockWithin` on contention. `emitFloorRetakeLockWait` emits `HOST_VERIFY_LOCK_WAIT` (`source=build-floor-retake`, `outcome=acquired` or `unserialized`).

## Design Decisions
Probing `flock.TryLock` in `acquireFloorRetakeLock` avoids changes to `internal/adapters/flock` and avoids extra parameters on `LockWithin`. A free lock returns at once with zero signal overhead. An open error falls back to an unserialized WARN without a false wait event.

## Verification
Targeted `go test -count=1 ./internal/core`, `go vet`, and `go test -tags acs -count=1 ./acs/cycle2752` pass after the final edit.

## Compatibility
All existing `ReviewInput`, `retakeFloorRun`, `retakeFloorOutcome`, and `HOST_VERIFY_LOCK_WAIT` signal schemas stay unchanged.

## Limitations
The audit CI-parity tier lock in `go/internal/phases/audit/ciparitygate/tierlock.go` is protected scope and stays a console follow-up. Overall wave gate share also reflects real host gate runs, so AC 1 requires a measured wave after deployment.
