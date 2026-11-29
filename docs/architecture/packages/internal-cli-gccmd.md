# internal/cli/gccmd

> The plan of record is [split-cmd-evolve-2026-11.md](../../plans/split-cmd-evolve-2026-11.md), step 3.

## Purpose

`internal/cli/gccmd` holds the `evolve gc` verb group: the sweep and the `check` subcommand. The group moved out of `go/cmd/evolve` so that a lane that edits `gc` does not hold the `package main` admission cell.

## Design

- `Run(args, stdin, stdout, stderr, deps)` dispatches `gc check` and the `gc` sweep with its `--only` scopes.
- `go/cmd/evolve/cmd_gc.go` is the only non-test `cmd_gc*` file left in `main`. It builds `Deps` with `gcDeps()` and hands over to `Run`.
- `Deps` holds nine functions that `main` owns: `PrintVerbJSON`, `RootWarner`, `Getwd`, `PlanRunDirGC`, `WorktreeGCOptions`, `DevWorktreeGCOptions`, `LastCycleNumber`, `PlanStaleLanes` and `RemoveStaleLane`. It also holds the runner `Exec`, which `newGCRun` reads; a nil `Exec` means `sysexec.DefaultRunner`. `Run` and `RunCacheScope` pass `Deps` down by value through `gcPlan`, `gcRun`, `runGCCheck` and `resolveGCProjectRoot` with no package-level `Deps` global.
- `StaleLane` is the package copy of the `staleLane` record of `main`. The shim converts between the two in `cmd_worktree_stale.go`.
- `PlanInputs`, `PlanInputsOf` and `Block` share the `policy.Policy` to `gc` inputs mapping between `gccmd` and the loop hook in `main`.
- The loop hook calls these exported helpers: `SealLedger`, `LedgerSealMode`, `TrimTestCache`, `DevCounts`, `Processes`, `ReapDispatches`, `ActiveReapers` and `Size`.
- The PR and sentinel helpers are `GhOpenPRUpdates`, `GhPullRequestHeads`, `GhClosedPullRequestTips`, `GhMergedPullRequestTips`, `MidWaveRun`, `RunCacheScope`, `TakeLease` and `GoCacheDir`.
- `InjectedReapers` and `InjectedProcessHost` are the test injection points that `ActiveReapers` and `Processes` read.
- `SetDiskFreeBytes` and `SetGoCacheDir` are the test seams of the cache step. Each returns a restore function. The cache trim and `gc check` read the cache directory only through the `SetGoCacheDir` seam.
- `ghTimeout` repeats the 30 second value of `devGHTimeout` in `main`, because a constant does not cross the package edge through `Deps`.

## Invariants

- Exit codes, messages and JSON of `gc` match the pre-move binary (`TestGcCmdRun` and the moved `cmd_gc*` suite).
- Only `cmd_gc.go` stays among the non-test `cmd_gc*` files of `main`, at 40 lines or fewer (`TestC2688_002_OnlyTheShimRemainsAmongTheNonTestGcFilesOfMain`).
- A test that runs the cache step never reads the host go build cache. It sets `SetGoCacheDir` to a test directory, or it isolates the host with `gctest` (`TestDiskFloorOneHome_GCReadsTheTestCacheNotTheHostCache`).
- Package tests use `testDeps` in `host_test.go`. Tests that call the loop hook (`runGCHook`) or the real stale-lane code stay in `main` and run through the shim.
- No package test runs the host `gh`. `testDeps` refuses the host `gh` at its runners and its pull-request lookups, and it runs a `gh` that a test makes.
- `TestMain` fails the package run when a test caused a refusal (`TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand`).
- A test of a fallback path gives the fallback a fixture input (`TestRunGCCheck_CLIModesAndErrors`).
