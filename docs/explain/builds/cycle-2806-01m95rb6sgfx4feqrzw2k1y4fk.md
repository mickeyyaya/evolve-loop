# Build Explanation — Cycle 2806

## Build Binding
- Cycle: 2806
- Base SHA: 9ab0e5dcfa4ffb5fe91d4d612d7c9accf10592b5

## Summary
The ship-window hard cap now spares a holder in the land step for `LandGrace` after `MaxHold`. Every `LostError` and break signal now carries the holder `step`, and `deliver` refuses to write a deliverable record when the lease is lost.

## Rationale
In cycle 2780, a lane hit the 60-minute hard cap and later wrote a deliverable record for a landing that did not push. Extending `MaxHold` by `LandGrace` after `MarkLanding` lets a live landing finish while `requireShipWindow` in `deliver` prevents unleased deliverable records.

## Changed Areas
- `go/internal/shipwindow/heartbeat.go` — adds `DefaultLandGrace`, `StepHold`, `StepLand`, `MarkLanding`, `LostError.Step`, `step` in `Fields()`, and the step-aware cap in `pulse()`.
- `go/internal/shipwindow/shipwindow.go` — adds `Options.LandGrace` and normalizes zero values to `DefaultLandGrace`.
- `go/internal/phases/ship/land_stamp.go` — calls `shipwindow.MarkLanding(s.ctx)` in `stampLandStart`.
- `go/internal/phases/ship/deliverable.go` — checks `requireShipWindow(s.ctx, s.result)` in `deliver` before `writeDeliverable`.
- `docs/architecture/packages/internal-shipwindow.md` — documents decision D15, the D6 addendum, the design rules, and the new invariants.

## Design Decisions
`MarkLanding` writes an atomic boolean on `beat` so the beat goroutine reads the step and cap without lock contention. `deliver` reuses `requireShipWindow` instead of adding a new error code or editing the protected file `go/internal/phases/ship/landing_intent.go`. `LostError.Fields()` emits `step` only when `Step` is non-empty so existing callers with an empty `Step` keep two fields.

## Verification
The `shipwindow` race tests, the targeted `phases/ship` integration and parallel-default tests, the cycle 2806 ACS predicates, and `evolve docs ste-lint --strict` pass after the final edit.

## Compatibility
`Options.LandGrace` defaults to `DefaultLandGrace` (10 minutes), so existing callers need no change. `LostError.Step` and the `step` signal field are additive.

## Limitations
A holder that has not reached `stampLandStart` before `MaxHold` still breaks at `MaxHold`, and a silent holder still breaks at `DefaultTTL`.
