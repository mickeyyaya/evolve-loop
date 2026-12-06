# Build Explanation — Cycle 2810

## Build Binding
- Cycle: 2810
- Base SHA: f951cab33a1e8780c28dc91696d0311af3969c84

## Summary
The slot window of an open wave now ends at the current time. Before, it ended at the last pool sample, so a quiet pool stopped the window.

## Rationale
A quiet pool writes no sample. The window of an open wave ended at the last sample, so the window, used slot-hours, and average live lanes stopped. `SlotUse` now takes a clock value, and the command passes its own clock.

## Changed Areas
- `go/internal/lanetime/slots.go` — `SlotUse` takes `now` so an open window ends at `now` and never before the last sample.
- `go/internal/lanetime/idle.go` — `IdleUse` passes a zero `now` to `windowEnd`, so idle use keeps the previous window rule.
- `go/internal/lanetime/check.go` — `Check` calls `SlotUse` for an ended wave, so it passes a zero `now`.
- `go/internal/pipelinerates/waveflow.go` — `flowOf` passes a zero `now` to `SlotUse` to keep its prior behavior.
- `go/cmd/evolve/cmd_wave_latency.go` — `buildWaveLatency` takes `now` and passes the command clock into `SlotUse`.
- `go/cmd/evolve/cmd_wave_layers.go` — `layersQuery` carries `now` from the command clock into `buildWaveLatency`.
- `go/internal/lanetime/lanetime_test.go` — prior `SlotUse` calls pass a zero `now` for the updated signature.
- `go/internal/orchestrator/rotation_test.go` — the rotation invariant test passes a zero `now` to `SlotUse`.
- `go/internal/lanetime/slots_test.go` — new tests cover an open window, an ended wave, a past `now`, and a zero `now`.
- `go/cmd/evolve/cmd_wave_latency_now_test.go` — new tests use `newWavePlane` to verify the wave latency window at `now` and at wave end.
- `docs/architecture/packages/internal-lanetime.md` — the `SlotUse` row documents the `now` parameter and window rule.

## Design Decisions
The clock is an explicit `time.Time` parameter, not a system clock call, so tests inject deterministic times. A zero `now` preserves the prior last-sample rule for callers without a clock. `quietPoolPlane` builds an isolated temporary plane with `newWavePlane` instead of `latencyPlane`, so tests do not walk parent fixture directories.

## Verification
The `lanetime`, `pipelinerates`, `orchestrator`, `repocontract`, and `cmd/evolve` test suites, `go vet`, and the cycle 2810 ACS predicates verify the change.

## Compatibility
An ended wave keeps its recorded end time. Callers that pass a zero `now` see no change.

## Limitations
`internal/pipelinerates` passes a zero `now`, so its flow metric for an open wave still ends at the last sample.
