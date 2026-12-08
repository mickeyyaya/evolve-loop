# Build Explanation — Cycle 2866

## Build Binding
- Cycle: 2866
- Base SHA: 591499ddfd53775714ea1ae56de8a2cc1ae875d1

## Summary
A run lease now records the log run dir that its loop writes to. The new reader `evolve logs runs --log-run ID` lists the RunIDs that link to one log run dir.

## Rationale
The detached launch already passed `--log logs/<id>/loop.log` to the child, but the child argv dropped it. The loop process therefore knew no log run id. The new `--log-run-id` parameter carries the id, and a per-runs-dir binding hands it to the lease writer without a change to the orchestrator signatures.

## Changed Areas
- `go/internal/runlease/runlease.go` — adds `Lease.LogRunID`, `BindLogRun`, `BoundLogRun` and the reader `RunsForLog`.
- `go/internal/gcpolicy/logs.go` — adds `LogRunIDOfLoopLog`, the one helper that takes the id from a loop log path.
- `go/internal/core/runlease_hook.go` — `startRunLease` writes the bound log run id into the lease on a fresh start and on a resume.
- `go/cmd/evolve/cmd_loop_args.go` — adds `--log-run-id`, validates it, and adds it to the detached child argv.
- `go/cmd/evolve/cmd_loop.go` — adds `LogRunID` to the loop config and binds it at the start of `runLoopBatch`.
- `go/cmd/evolve/cmd_logs.go` — adds the verb `logs runs`, the production caller of the reader.
- `docs/architecture/packages/internal-runlease.md` — documents the link, the binding and the reader.

## Design Decisions
A binding keyed by runs dir was chosen over a new parameter on `CycleRequest` and the orchestrator. It keeps the change out of the fleet and orchestrator signatures and matches the existing package-level seams. A malformed id is a usage error, and a log path outside the run dir layout carries no id.

## Verification
The four predicates of cycle 2866 and the unit tests of `runlease`, `gcpolicy`, `cmd/evolve` and `core` (integration tag) pass.

## Compatibility
An older lease reads with an empty log run id, and an unlinked lease writes no new key.

## Limitations
Only a loop launched with a loop log path in the run dir layout carries the id.
