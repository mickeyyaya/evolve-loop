# Build Explanation — Cycle 2807

## Build Binding
- Cycle: 2807
- Base SHA: a7bb5c7e1bcc680490b7777341f137932cbbd1c7

## Summary
A lane queued for the ship window enters phase ship in `LanePhases`. It releases its bare package, hub, family, and reach cells, keeping only its final diff files. Pending todos in the same package can start immediately when their files do not intersect that final diff.

## Rationale
Because `admission.Holding` previously lacked a phase, one `cmd/evolve` lane at the ship window held its whole package cell until launch returned. That idled other `cmd/evolve` todos with `admission_refused`. Modeling phase and final-diff files in `admission.Holding` and wiring `Oversight` to `Pool.Phases` restores throughput while keeping file-level conflict safety.

## Changed Areas
- `go/internal/admission/admission.go` — adds `PhaseBuild`, `PhaseShip`, `Holding.Phase`, `Holding.FinalDiff`, `Release`, and `Admitter.OnRelease`. Ship-phase holdings keep non-empty final-diff files and fall back to build holds when empty.
- `go/internal/orchestrator/phases.go` — adds the `LanePhases` thread-safe registry that binds to `Intake` and wakes the pool when a lane moves to ship phase.
- `go/internal/orchestrator/pool.go` — adds `Pool.Phases`, `AdmitByCellPhased`, and `RecordRelease` with `(holder, todo)` deduplication, and clears phase state on `PoolExited`.
- `go/internal/orchestrator/oversight.go` — handles `signalcenter.CodeShipWindowWaiting` through `FinalDiff` and `Phases.Set`, and resets or clears phases on ejection or exit. It keeps build holds and emits `CodeCellReleaseSkipped` when `FinalDiff` is empty.
- `go/internal/orchestrator/orchestrator.go` — defines and registers `CodeCellReleased` (`LOOP_ORCH_CELL_RELEASED`) and `CodeCellReleaseSkipped` (`LOOP_ORCH_CELL_RELEASE_SKIPPED`) on `signalcenter.ModuleLoop`.
- `go/cmd/evolve/cmd_loop_orchestrator.go` — wires one `LanePhases` across `orchestratorPool`, `cellAdmissionWithFileGrain`, and `startOversight`, and resolves `laneFinalDiff` from the lane cycle state and `core.ChangedWorktreePathsSinceBase`.
- `docs/architecture/signal-codes.md` — adds the generated registry rows for `LOOP_ORCH_CELL_RELEASED` and `LOOP_ORCH_CELL_RELEASE_SKIPPED`.

## Design Decisions
`Admitter` checks ship-phase holders against a candidate file list, directory, or text package instead of a `filePk` blocker. Non-`FileCells` packages like `internal/inboxrank` encode candidate `.go` files as package edits. Release signals fire only when a ship-phase holder's full footprint blocks the admitted candidate, avoiding false signals on unrelated packages.

## Verification
All 5 cycle-2807 ACS predicates (`./acs/cycle2807`), `./internal/admission` (100.0% statement coverage), `./internal/orchestrator` (100.0% statement coverage), `./internal/gateregistry`, and targeted `./cmd/evolve` tests pass.

## Compatibility
`AdmitByCell` preserves its existing signature by delegating to `AdmitByCellPhased(a, nil)`, and holdings with an empty phase default to build-phase behavior.

## Limitations
Final-diff resolution in `cmd_loop_orchestrator.go` depends on `cycle-state.json` or `run.json` carrying a non-empty `active_worktree`. When `FinalDiff` returns nil or empty, `Oversight.shipWaiting` emits `LOOP_ORCH_CELL_RELEASE_SKIPPED` at `WARN` and keeps the lane in build phase with all cells held.
