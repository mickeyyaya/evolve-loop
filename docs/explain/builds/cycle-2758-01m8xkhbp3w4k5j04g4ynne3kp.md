# Build Explanation — Cycle 2758

## Build Binding
- Cycle: 2758
- Base SHA: 63475e8b34a29cf5136fba968103d52d71f632f2

## Summary
The go build cache trim now emits one `HOST_GOCACHE_TRIMMED` signal per active trim pass to the project signal stream.

## Rationale
One helper on `gcRun` serves both `evolve gc` and the cache scope, so all trim callers emit identical events.

## Changed Areas
- `docs/architecture/signal-codes.md` — documents the new `HOST_GOCACHE_TRIMMED` code in the host table so the doc matches the registry.
- `go/internal/cli/gccmd/cmd_gc.go` — records the project root on `gcRun` and emits `HOST_GOCACHE_TRIMMED` per pass in `emitGoCacheTrims` from `goCache`.
- `go/internal/cli/gccmd/cmd_gc_scope.go` — sets `r.projectRoot` in `cacheScope` so `--only cache` and mid-wave trims emit signals, and in `salvageScope` to keep scope handlers uniform.
- `go/internal/signalcenter/event.go` — defines `CodeHostGoCacheTrimmed` (`HOST_GOCACHE_TRIMMED`) under the host module vocabulary.
- `go/internal/signalcenter/registry.go` — registers `CodeHostGoCacheTrimmed` with `ModuleHost` and documents `bytes_removed`, `reason`, `ttl`, and `cap`.
- `go/internal/signalcenter/sinks.go` — adds `AppendEvent` so short-lived CLI commands append normalized events to `signals.ndjson` without a new `Center`.

## Design Decisions
Using `HOST_GOCACHE_TRIMMED` under `ModuleHost` keeps the `signalcenter` prefix invariant intact. `AppendEvent` avoids new `signalcenter.New` root call sites.

## Verification
The `signalcenter`, `events`, `cmd/evolve` signal-code sync, and `gccmd` cache signal tests pass, and the cycle 2758 ACS suite passes.

## Compatibility
`gcRun.goCache` keeps its signature unchanged for callers and tests. Dry-run and zero-file passes emit no events.

## Limitations
Signal emission errors log a warning to standard error and do not abort the cache trim.
