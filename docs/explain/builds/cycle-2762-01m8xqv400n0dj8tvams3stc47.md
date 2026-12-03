# Build Explanation — Cycle 2762

## Build Binding
- Cycle: 2762
- Base SHA: 766aa73af77bb4cbad29a46820aaf4360dd17211

## Summary
The wave latency check now excuses free slot-hours with operator-chosen close causes (`operator_stop`, `system_halt`, `run_cap`) alongside `supply_empty` and `family_held`. It also names them.

## Rationale
`go/internal/lanetime/idle.go` already filters excused free slot-hours out of judged capacity through `excusedIdleCauses`. Defect causes and the host gate ceiling stay strict breaches. Extending that map and its left-out message in `go/internal/lanetime/check.go` is the smallest compatible change.

## Changed Areas
- `go/internal/lanetime/idle.go` — add `operator_stop`, `system_halt`, and `run_cap` to `excusedIdleCauses`.
- `go/internal/lanetime/check.go` — update the excused live-lane left-out message to name `operator_stop`, `system_halt`, and `run_cap`.
- `docs/architecture/packages/internal-lanetime.md` — document the three newly excused close causes in the wave check rule table.

## Design Decisions
Reused `excusedIdleCauses` and `judged := slots.CapacitySlotHours - excusedIdleSlotHours(samples, from, to)` instead of adding a new close-cause branch. Rejected excusing `LOOP_ORCH_LANE_LAUNCHED` or waiving all shortfalls when any excused cause appears, because that hides genuine underutilization and defect idle causes.

## Verification
All `internal/lanetime` unit tests pass at 100.0% statement coverage. The `cmd/evolve` `TestWaveLatency*` tests pass, `acs/cycle2757` passes 6/6, and `acs/cycle2762` passes 5/5.

## Compatibility
No public API, CLI flag, signal schema, or `policy.json` setting changed. Existing `supply_empty`, `family_held`, defect-cause, and host-gate rules behave as before.

## Limitations
Waves whose breach comes from host gate share (such as wave 187) or unexcused free slot-hours (`unknown`, `bench`, `admission_refused`, `host_pressure`, `disk_floor`) still breach as designed.
