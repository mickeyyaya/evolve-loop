# cmd/spawnshim

## Purpose

`cmd/spawnshim` counts the `git` and `go` processes that each test package starts. The macOS job puts it on `PATH` under the names `git` and `go`. Each call adds one line to the file that `TESTRUSAGE_SPAWN_OUT` names. Then the shim starts the real binary.

## Design

- **The package comes from `testrusage`.** `testrusage` exports `TESTRUSAGE_PKG` to each test binary. The test binary passes it to its children, so the shim reads the package from its own environment.
- **The real binary.** `realBinary` walks `PATH`. It skips empty entries, directories, files without an execute bit and the shim itself. It finds the shim with `os.SameFile`, so a symlink or a hard link in any directory is skipped.
- **Exec, not spawn.** `run` replaces the shim process with the real binary through `syscall.Exec`. The real binary keeps the stdio, the arguments and the exit code. The shim adds no process and no wait.
- **The file is an artifact.** The macOS job uploads `go/test-spawns.tsv` with the other coverage artifacts, so C14 can read the counts after the run.
- **One line per call.** `recordSpawn` makes one `O_APPEND` write of `<package>\t<tool>\n`. Concurrent packages do not interleave their lines.

## Invariants

- **The shim never changes a result.** A missing `TESTRUSAGE_PKG`, a missing count file or a write error still runs the real binary. Pinned by `TestShim_MissingPackage_RunsCommandAndWritesNothing`, `TestShim_MissingCountFile_RunsCommandAndWritesNothing` and `TestRecordSpawn_UnopenableCountFile_IsIgnored`.
- **The exit code passes through.** Pinned by `TestShim_FailingRealCommand_KeepsItsExitCode`.
- **One call adds one count to its package.** Pinned by `TestShim_OneGitCallUnderPackage_AddsOneCountToThatPackage`.
- **A missing real binary exits 127.** Pinned by `TestShim_NoRealBinary_Exits127`.

## Findings

- The count line is written before the exec. A real binary that fails to start is still counted.
- A count write error is ignored on purpose. A warning on stderr can change the output of a test.
- The environment keys `TESTRUSAGE_PKG` and `TESTRUSAGE_SPAWN_OUT` come from [internal-testtelemetry](internal-testtelemetry.md), the one home that `testrusage` also uses. Both are in the allowlist of `go/acs/regression/envtaint/antirename.go`. Both are external input from the CI job.
- The function `run` takes the environment as a parameter. Only `main` calls `os.Environ`. A test passes an explicit list. A test writes only under its own temporary directory. A test run cannot add a count to the count file of the CI job.
- Only the macOS job installs the shim. If the build fails, the job prints a warning and runs without counts.

Plan: component C13 of [ci-wall-time-2026-10](../../plans/ci-wall-time-2026-10.md). Related: [cmd-testrusage](cmd-testrusage.md).
