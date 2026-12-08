# Build Explanation — Cycle 2860

## Build Binding
- Cycle: 2860
- Base SHA: 2d9d5827a9369d8c0cddce44ce2fb1f7303a2a6c

## Summary
The build-floor retake now signals its wait at the integration tier lock as `HOST_TIER_LOCK_WAIT`. It no longer emits `HOST_VERIFY_LOCK_WAIT`. The lane-time and wave lock wait totals skip retake rows.

## Rationale
The retake claims the tier lock, not the host verification lock. The old code used the host code, so the retake wait inflated `lock_wait_ms`. A distinct code removes the false signal at its source. The readers also skip rows with the retake source, so old logs stay correct.

## Changed Areas
- `go/internal/signalcenter/event.go` — adds the code `CodeHostTierLockWait`.
- `go/internal/signalcenter/registry.go` — registers the new code under the host module.
- `go/internal/signalcenter/registry_host_test.go` — checks that both host lock codes are registered and distinct.
- `go/internal/core/build_floor_retake.go` — the retake emits the tier code for its wait.
- `go/internal/core/build_floor_retake_lockwait_test.go` — tests the tier code, the acquired outcome and the free-lock case.
- `go/internal/core/build_floor_retake_test.go` — adapts the existing retake test to the new code.
- `go/internal/lanetime/read.go` — a retake row adds no lock wait to a lane time cycle.
- `go/internal/lanetime/lockwait_class_test.go` — tests that retake rows are excluded and the floor row stays.
- `go/cmd/evolve/cmd_loop_hostpressure.go` — one predicate, `isHostVerifyLockWait`, that the host pressure tally and the wave tally share.
- `go/cmd/evolve/cmd_wave_status.go` — the wave tally uses that predicate.
- `go/cmd/evolve/cmd_wave_retake_lockwait_test.go` — tests the wave totals for the tier code and for run log rows.
- `go/acs/cycle2860/predicates_test.go` — the seven acceptance predicates.
- `docs/architecture/signal-codes.md` — lists the new code.
- `.evolve/evals/build-floor-retake-emits-a-host-verify-lock-wait-signal-for-a-tier-lock-claim.md` — eval graders for this task.
- `docs/private/research/archived-2026-12-08/superseded-predicate-packages/cycle2816/predicates_test.go` — archived superseded predicate package.
- `docs/private/research/archived-2026-12-08/unshipped-build-explanations/cycle-2816-01m965jqtrahmx5ntzqykvcb8c.md` — archived explanation of an unshipped cycle.
- `docs/explain/builds/cycle-2860-01m9axmb8sfep5gewanadhmvq4.md` — this document.

## Design Decisions
A new code is better than a flag on the old code. Each reader then needs no source check for new rows. The source check stays for old rows. The retake lock wait stays visible through the new code.

## Verification
The core, lanetime, signalcenter and cmd/evolve tests for the lock wait pass. The seven cycle predicates pass.

## Compatibility
`HOST_VERIFY_LOCK_WAIT` keeps its meaning for the floor and the audit. Old signal logs with a retake source row under the host code are still excluded.

## Limitations
The source string `build-floor-retake` is a literal in the lanetime package, because that package must not import core.
