# Build Explanation — Cycle 2695

## Build Binding
- Cycle: 2695
- Base SHA: 41079144bcca61b4eb703dba3544b0d275d4bfc7

## Summary
The run-dir retention ladder keeps continuation-bound cycles, and the `rundirs` check reports each run dir and prunes expired archive runs.

## Rationale
Sharing `judgeRunDir` between `planRunLadder` and `runDirCheck` keeps `evolve gc` and `evolve gc check --only rundirs` aligned. A dedicated archive retention helper deletes `.evolve/archive/runs` entries past `runs.archive_retention_days` outside `gc.Apply`, while `gc.Apply` keeps `protected()` unchanged.

## Changed Areas
- `go/internal/gcpolicy/gcpolicy.go` — adds `RunsPolicy.ArchiveRetentionDays` and `ArchiveRetention()` with a 90-day default so `WithDefaults()` invents no horizon.
- `go/internal/gc/gc.go` — adds continuation-registry lookup to `Plan`, `planRunLadder`, and `Apply` and extracts `judgeRunDir` for shared classification.
- `go/internal/gc/check.go` — registers `runDirCheck{}` as the fourth check in `DefaultChecks()`.
- `go/internal/gc/check_rundirs.go` — implements `runDirCheck` (`Scan` and `Apply`) and dedicated `.evolve/archive/runs` retention pruning.

## Design Decisions
`RunsPolicy.ArchiveRetention()` resolves unset or non-positive values to 90 days without mutating zero-value `Policy.WithDefaults()`. `Apply` continues to reject `archive/` paths through `protected()`, while `runDirCheck.Apply` runs `applyArchivedRunsRetention` before active-run ladder actions.

## Verification
Targeted tests in `go/internal/gcpolicy`, `go/internal/gc`, and `go/cmd/evolve` cover continuation-bound protection, archive retention, and `evolve gc check --only rundirs`.

## Compatibility
Existing `gc` policy JSON configs decode unchanged because `archive_retention_days` is optional with `omitempty` and defaults to 90 days.

## Limitations
The in-loop `gc.Plan` and `gc.Apply` path keeps `archive/` protected; only `runDirCheck.Apply` deletes expired `.evolve/archive/runs` entries.
