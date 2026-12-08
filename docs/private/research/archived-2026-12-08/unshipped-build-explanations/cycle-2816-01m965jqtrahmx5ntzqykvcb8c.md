# Build Explanation — Cycle 2816

## Build Binding
- Cycle: 2816
- Base SHA: 400ac8e4d7f0f517cb1bdbd8357ca6f6cfefbbbc

## Summary
The build-floor retake claim on the integration-tier lock now emits `HOST_TIER_LOCK_WAIT` (`signalcenter.CodeHostTierLockWait`) instead of `HOST_VERIFY_LOCK_WAIT`. Wave and host-pressure lock-wait readers now exclude both legacy `HOST_VERIFY_LOCK_WAIT` retake rows (`source=build-floor-retake`) and `HOST_TIER_LOCK_WAIT`.

## Rationale
`ReviewInput.acquireFloorRetakeLock` acquires `ciparity.TierLockPath`, not the host verification lock. Emitting `HOST_VERIFY_LOCK_WAIT` caused `waveLockTally`, `sumWindowLockWait`, and `lanetime.ReadCycles` to add integration-tier retake waits into host verification lock wait totals and widening bounds. Giving the tier-lock retake its own registered `ModuleHost` code separates the two locks while preserving existing `source`, `wait_ms`, and `outcome` fields. Filtering out `source=build-floor-retake` in the host-lock readers keeps historical logs from polluting wave totals.

## Changed Areas
- `go/internal/signalcenter/event.go` — adds `CodeHostTierLockWait` (`HOST_TIER_LOCK_WAIT`) so callers and tests share one typed constant under `ModuleHost`.
- `go/internal/signalcenter/registry.go` — registers `CodeHostTierLockWait` under `ModuleHost` with its field documentation so `SignalCenter` accepts the event without drift.
- `go/internal/core/build_floor_retake.go` — switches `emitFloorRetakeLockWait` from `CodeHostVerifyLockWait` to `CodeHostTierLockWait` and updates the event reason to name the integration-tier lock.
- `go/cmd/evolve/cmd_loop_hostpressure.go` — adds `isHostVerifyLockWait` to filter out `source=build-floor-retake`. Both `verifyLockWaitMS` and `lockWaitTally.add` call it so `sumWindowLockWait` and wave lock tallies exclude retake rows.
- `go/cmd/evolve/cmd_wave_status.go` — updates `waveLockTally` to gate on `isHostVerifyLockWait`, sharing the single exclusion rule with host pressure sampling.
- `go/internal/lanetime/read.go` — excludes `source=build-floor-retake` from `spanBuilder.add` when reading `HOST_VERIFY_LOCK_WAIT`. Wave latency share calculations now exclude historical retake waits too.

## Design Decisions
A new `ModuleHost` signal code (`HOST_TIER_LOCK_WAIT`) identifies the integration-tier lock directly. Filtering `HOST_VERIFY_LOCK_WAIT` only by `source=build-floor-retake` leaves `verifylock.LockWait` untouched and was rejected as the sole fix. Keeping the legacy `source=build-floor-retake` exclusion in `isHostVerifyLockWait` and `lanetime.spanBuilder.add` avoids miscounting signals written before this fix.

## Verification
Targeted tests in `internal/signalcenter`, `internal/core`, `internal/lanetime`, `cmd/evolve`, and `acs/cycle2816` verify the fix. They confirm that the retake emits `HOST_TIER_LOCK_WAIT` with no `HOST_VERIFY_LOCK_WAIT`, that `waveLockTally` and `lanetime.ReadCycles` exclude retake rows, and that `docs/architecture/signal-codes.md` stays synchronized.

## Compatibility
Existing `HOST_VERIFY_LOCK_WAIT` consumers ignore `HOST_TIER_LOCK_WAIT`, and `isHostVerifyLockWait` plus `lanetime.spanBuilder.add` safely skip legacy `HOST_VERIFY_LOCK_WAIT` events carrying `source=build-floor-retake`. The `fields` map keys (`source`, `wait_ms`, `outcome`) on the retake event remain unchanged.

## Limitations
Other callers on `ciparity.TierLockPath` (such as `ciparitygate`, which was noted as out-of-scope in discovery) were not modified in this change. Historical `HOST_VERIFY_LOCK_WAIT` rows without `source=build-floor-retake` remain counted as host verification lock waits.
