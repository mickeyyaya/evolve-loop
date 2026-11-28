# Build Explanation — Cycle 2688

## Build Binding
- Cycle: 2688
- Base SHA: ee1fdbaf54b878d6a4508c669198ba789d219db9

## Summary
The `gc` verb group now lives in `go/internal/cli/gccmd`. `go/cmd/evolve/cmd_gc.go` keeps a thin `runGC` and `gcDeps` shim backed by `gccmd.Deps`. Nine caller files in `go/cmd/evolve` import exported `gccmd` helpers and types (`TrimTestCache`, `ActiveReapers`, `SealLedger`, `LedgerSealMode`, `PlanInputs`, `PlanInputsOf`, `DevCounts`). They also import the PR lookup helpers, process reapers, mid-wave cache types, size formatter, and `StaleLane`. `go/internal/gctest` supplies shared test fixtures without duplicating bodies or embedding CLI family literals.

## Rationale
`go/cmd/evolve` held twelve `cmd_gc*.go` source files directly in `package main`. That layout blocked direct subpackage testing and enlarged the root CLI package. Moving `gc` into `go/internal/cli/gccmd` with a 9-field `Deps` struct isolates `gc` behavior behind explicit hooks while preserving `main`-owned registry, worktree, continuation, and outcome integrations. Adding `go/internal/gctest` removes duplicate test helpers across `cmd/evolve` and `gccmd`. Parameterizing `DispatchTable(root, agentComm)` avoids CLI family literals in flow code, and enrolling `internal/gctest.AgedBindingsRoot` keeps inbox-writer contract tests green.

## Changed Areas
- `go/.apicover-enforce` — enrolls `./internal/cli/gccmd` and `./internal/gctest` so API coverage enforcement covers both new packages.
- `go/cmd/evolve/cmd_cycle_start.go` — updates cycle-start test-cache trimming to call `gccmd.TrimTestCache`.
- `go/cmd/evolve/cmd_gc.go` — replaces the monolithic `gc` verb implementation with `gcDeps` and the 3-line `runGC` shim calling `gccmd.Run`.
- `go/cmd/evolve/cmd_gc_check.go` — removes the `gc check` implementation from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_claims.go` — removes the stale claims reaper implementation from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_continuations.go` — removes continuation pruning logic from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_devwt.go` — removes developer worktree GC helpers and GitHub PR lookups from `package main` after moving them to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_disk.go` — removes disk floor and temp cleanup logic from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_dispatch.go` — removes dispatch table and orphan-process reaping from `package main` after moving them to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_ledger_seal.go` — removes ledger sealing helpers from `package main` after moving them to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_midwave.go` — removes mid-wave Go cache release logic from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_remote.go` — removes remote cleanup helpers from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_scope.go` — removes scoped `gc` subcommand routing from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_gc_testcache.go` — removes test-cache trimming implementation from `package main` after moving it to `go/internal/cli/gccmd`.
- `go/cmd/evolve/cmd_loop_control.go` — switches loop control orphan cleanup to `gccmd.ActiveReapers`.
- `go/cmd/evolve/cmd_loop_lane_reap.go` — switches fleet lane reaping to `gccmd.Processes` and `gccmd.ReapDispatches`.
- `go/cmd/evolve/cmd_loop_outcome.go` — rewires post-cycle ledger sealing, run-dir planning inputs, and dev worktree GC hooks to `gccmd` exports.
- `go/cmd/evolve/cmd_loop_sealed_gc.go` — updates sealed-cycle garbage collection to query `gccmd.Processes`.
- `go/cmd/evolve/cmd_loop_sentinel.go` — rewires sentinel cache release and policy extraction to `gccmd.MidWaveRun`, `gccmd.RunCacheScope`, `gccmd.TakeLease`, `gccmd.GoCacheDir`, and `gccmd.Block`.
- `go/cmd/evolve/cmd_loop_sentinel_reader.go` — updates sentinel reading to call `gccmd.GoCacheDir`.
- `go/cmd/evolve/cmd_wave_sentinel.go` — updates human-readable size formatting to call `gccmd.Size`.
- `go/cmd/evolve/cmd_worktree_stale.go` — adds `gcPlanStaleLanes` and `gcRemoveStaleLane` adapters translating between `staleLane` and `gccmd.StaleLane`.
- `go/internal/cli/gccmd/cmd_gc.go` — hosts `Run`, `RunCacheScope`, `TakeLease`, `GoCacheDir`, `Size`, `ActiveReapers`, and the core `gc` sweep steps.
- `go/internal/cli/gccmd/cmd_gc_check.go` — hosts the relocated `gc check` diagnostics and subcommand helpers in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_claims.go` — hosts stale claim directory cleanup in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_continuations.go` — hosts continuation cleanup calling `gccmd.PlanStaleLanes` and `gccmd.RemoveStaleLane`.
- `go/internal/cli/gccmd/cmd_gc_devwt.go` — hosts developer worktree pruning, `DevCounts`, and exported GitHub PR query helpers in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_disk.go` — hosts disk floor and warn threshold signal checks for temp and project paths.
- `go/internal/cli/gccmd/cmd_gc_dispatch.go` — hosts `Processes`, `ProcessHost`, `InjectedProcessHost`, `ReapDispatches`, and `loadDispatchTrees` in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_ledger_seal.go` — hosts exported `SealLedger` and `LedgerSealMode` in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_midwave.go` — hosts `MidWaveRun` and `MidWaveOutcome` for mid-wave cache release in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_remote.go` — hosts remote branch and worktree cleanup helpers in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_scope.go` — hosts `SetDiskFreeBytes` and the `cache` and `salvage` `--only` scope runners in `package gccmd`.
- `go/internal/cli/gccmd/cmd_gc_testcache.go` — hosts exported `TrimTestCache` and test-cache pruning helpers in `package gccmd`.
- `go/internal/cli/gccmd/deps.go` — defines `Deps`, `StaleLane`, `PlanInputs`, `PlanInputsOf`, `Block`, constants, and value-receiver dependency methods.
- `go/internal/cli/gccmd/doc.go` — provides package documentation for `internal/cli/gccmd` linking to its architecture note.
- `go/internal/gctest/doc.go` — provides package documentation for `internal/gctest`.
- `go/internal/gctest/gctest.go` — centralizes shared temp-dir GC test fixtures (`AgedBindingsRoot`, `DispatchTable`, `WritePolicy`, `FakeGoCache`, `AddDevAt`, `FakeGhOnPath`, and hookable isolation helpers).

## Design Decisions
Explicit `Deps` injection passes `Deps` by value through `Run`, `RunCacheScope`, `gcPlan`, `gcRun`, `runGCCheck`, and `resolveGCProjectRoot`. This boundary keeps `main`-owned hooks (`PrintVerbJSON`, `RootWarner`, `Getwd`, `PlanRunDirGC`, `WorktreeGCOptions`, `DevWorktreeGCOptions`, `LastCycleNumber`, `PlanStaleLanes`, and `RemoveStaleLane`) outside `internal/cli/gccmd` without circular imports or package-level `Deps` state. Adding `go/internal/gctest` with callback hooks satisfies `TestTestDuplicates_TheCountOfCopiesEqualsTheBaseline` without importing `gccmd` from `gctest`. Parameterizing `agentComm` in `DispatchTable` keeps CLI family names out of flow code.

## Verification
`gofmt -l`, `go vet`, `evolve docs ste-lint --strict`, `TestParallelDefault_`, `TestInboxWriters_`, `TestFlowCodeNamesNoFamily`, `TestNoCLIPackageStoresDepsInAProcessGlobal`, and `internal/testaudit` pass. Package tests for `./internal/gctest`, `./internal/cli/gccmd`, and the main-side `cmd_loop_sentinel_reader_test.go` mid-wave tests pass. All sixteen cycle 2688 ACS predicates pass.

## Compatibility
The `evolve gc` CLI surface, subcommands, JSON output shapes, and loop integration hooks preserve prior behavior through `runGC` and `gcDeps` in `go/cmd/evolve/cmd_gc.go`. Only internal package boundaries changed.

## Limitations
`InjectedReapers` and `InjectedProcessHost` remain package-level test injection seams for `ActiveReapers` and `Processes` in `go/internal/cli/gccmd`. Production callers pass `Deps` per invocation with no process-global `Deps` state.
