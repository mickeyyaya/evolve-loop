# internal/cli/landcmd

> The plan of record is [split-cmd-evolve-2026-11.md](../../plans/split-cmd-evolve-2026-11.md), step 2.

## Purpose

`internal/cli/landcmd` holds the `evolve pr` and `evolve ci` verb groups. Both groups moved out of `go/cmd/evolve` so that a lane that edits `pr` or `ci` does not hold the `package main` admission cell.

## Design

- `RunPR(args, stdin, stdout, stderr, deps)` dispatches `pr merge`, `pr window`, `pr boundary` and `pr refresh`.
- `RunCI(args, stdin, stdout, stderr, deps)` dispatches `ci classify`, `ci watch`, `ci telemetry`, `ci runner-share` and `ci darwin-set`.
- `ci runner-share` reads one local rusage file and prints the Linux-portable share of its CPU. It routes each package through [`internal/runnerroute`](internal-runnerroute.md). It opens no network connection.
- `go/cmd/evolve/cmd_pr.go` and `go/cmd/evolve/cmd_ci.go` are the only non-test `cmd_pr*` and `cmd_ci*` files left in `main`. `cmd_pr.go` builds `Deps` with `landDeps()`, and both shims hand over to `RunPR` and `RunCI`.
- `Deps` holds six functions from `main`: `ResolveRoot`, `PrintVerbJSON`, `NewSignalCenter`, `DarwinSet`, `RefreshWorktree` and `LocalCI`. Both entrypoints pass the `Deps` value down to handlers, with no package global.
- `MainCIFetcher(root, warn)` gives the CI source of the ship phase: `ciwatch.NewGHClassifySource(root, module).LatestRunOn`. It reads the module path from `go/go.mod`, and an unreadable `go.mod` gets one WARN line on `warn`.
- `Deps.LocalCI(root, warn)` gives the `integration.LocalCI` of the plane and says if the main source is `local`. It is the one seam for the verdict records. Only the `sha:H` target of `ci classify` reads it. The targets `run:N`, `pr:N` and a bare run id still read GitHub (D23).
- `NewLocalRuns(ci)` gives `localRuns`, the one `ciwatch.ClassifySource` for verdict records (D21). It gives facts only. The rules of `ciwatch/classify.go` decide the label.
  - `LatestRunOn(sha)` reads the record of `sha`. A record that is absent, or that does not cover the current pack, gives a `RunStatus` with no run. An unsound record gives an error.
  - A red record gives one floor row for each red tier and one row for each package key. The floor row has the package `local-floor` and the tier as `Test` and as `Step`.
  - `Resolve(sha:H)` gives the full commit id, the first parent as `BaseSHA` and the paths of `git diff-tree` as `Files`. A target that is not a `sha:` is an error.
  - `MainRunsBefore(t, n)` walks at most 200 first-parent ancestors of the local main. It returns the first `n` records that finished before `t`.
  - `RerunFailed` runs `LocalCI.RerunRecord` on the last resolved commit and returns the result with `Attempt` one higher. The adapter keeps that commit from `Resolve`. `RerunFailed` first reads the record of that commit, and it refuses a run id that is not the id of that record.
- The shared flag parser (`CLIFlags`), `GHIn` and `PlaneLiveRuns` live in `go/cmd/evolve/cmdutil` so `main` and `landcmd` share one copy.

## Invariants

- Exit codes and output of each `pr` and `ci` verb match the pre-move binary (`TestC2564_004_PrAndCiBehaveTheSameThroughTheProductionBinary`).
- Only `cmd_pr.go` and `cmd_ci.go` stay among the non-test `cmd_pr*` and `cmd_ci*` files of `main`, each at 40 lines or fewer (`TestC2564_002_OnlyTheTwoShimsRemainAmongTheNonTestPrAndCiFilesOfMain`).
- Package tests use `testDeps` in `host_test.go`; channel and real-generator integration tests stay in `main` and run through the shims.
