# Build Explanation — Cycle 2879

## Build Binding
- Cycle: 2879
- Base SHA: 43c3b219b024ba36df4d8ed9f81f05c935e162c1

## Summary
The host sentinel functions no longer take bool flag arguments, and none takes more than three parameters. Each wide signature now takes one small parameter object. Each flag is now a named type.

## Rationale
A bool argument hides its meaning at the call site, and a long parameter list hides which values belong together. A reading of the host (sample, config, time) always travels as a unit, so it becomes one value. A tick has three kinds, so a three-value type replaces the two bools of `observe`. The same rule covers `RunCacheScope`, whose `cancellable` bool is now the strategy type `Cancellation`. The rejected option was a named bool type: it passes the compiler but keeps the flag.

## Changed Areas
- `go/internal/hostsentinel/signals.go` — `emit` takes one `signalcenter.Event` and fills the module, origin and a copy of the fields.
- `go/internal/hostsentinel/decide.go` — `due` takes a `cadence` value; `decideHold` and `decideRelease` take a `reading` value.
- `go/cmd/evolve/cmd_loop_sentinel.go` — adds `readDepth` and `tickKind`; `observe` and `releaseOrDefer` take a `tickKind`.
- `go/cmd/evolve/cmd_loop_sentinel_reader.go` — `read` takes a `readDepth`.
- `go/cmd/evolve/cmd_loop_pool.go` — `widthFile` moves into `poolControl`, so `rollingPool` takes three parameters.
- `go/cmd/evolve/cmd_loop_window.go` — the caller passes the width file inside `poolControl`.
- `go/internal/cli/gccmd/cmd_gc.go` — adds the `Cancellation` strategy type; `RunCacheScope` and `gcRun` use it in place of the bool.
- `go/internal/cli/gccmd/cmd_gc_scope.go` — `stopped` asks the `Cancellation` value.
- `go/cmd/evolve/cmd_loop_sentinel_test.go` — the fake read port takes a `readDepth`.
- `go/cmd/evolve/cmd_loop_sentinel_reader_test.go` — the calls pass `depthFull` and `depthLight`.
- `go/cmd/evolve/cmd_loop_pool_resupply_test.go` — the calls pass the width file in `poolControl`.
- `go/internal/cli/gccmd/cmd_gc_midwave_test.go` — the fixture sets `CancelHonoured`.
- `go/internal/cli/gccmd/apicover_named_test.go` — names `Cancellation`, `CancelHonoured` and `CancelIgnored` in a real assertion.

## Design Decisions
`emit` takes an `Event` because the event already holds each field that it needs. `Cancellation` has the methods `parent` and `stopped`, so the two places that read the old bool now ask one value. The zero value, `CancelIgnored`, equals the old default.

## Verification
The named sentinel, decide, pool and mid-wave tests pass unchanged in what they assert. The predicates of cycle 2879 parse the source and check each signature.

## Compatibility
No behavior changes. The tests only change in how they pass the old flag values.

## Limitations
`RunCacheScope` still takes six parameters. The task limits only the sentinel functions to three.
