# Build Explanation — Cycle 2782

## Build Binding
- Cycle: 2782
- Base SHA: cb05464d22a9f5ed40491e79d1d6890a65f4f8dc

## Summary
The pipeline temp sweep now makes read-only directory trees writable and retries removal on permission errors. `evolve gc` reports any remaining temp-sweep failure as a `WARN` and exits 0.

## Rationale
Killed tests leave read-only directories in the temp root. Previously `ReapPipelineTemp` failed on the first `os.RemoveAll` permission error and `pipelineTemp` exited 1, which halted wave boundary step 12.

## Changed Areas
- `go/internal/gc/tempdir.go` — adds `removeTempEntry` and `makeTreeWritable` so `ReapPipelineTemp` grants owner permissions on directories (skipping symlinks) and retries removal when `fs.ErrPermission` occurs.
- `go/internal/cli/gccmd/cmd_gc.go` — updates `gcRun.pipelineTemp` to print each sweep error as `evolve gc: WARN: temp sweep: ...` on stderr and return `false`.
- `go/internal/gc/tempdir_test.go` — adds unit coverage for nested `0o555` and `0o000` stale directories and symlink-target safety.
- `go/internal/cli/gccmd/cmd_gc_temp_test.go` — adds a full `evolve gc --project-root` test proving a temp-sweep error warns and exits 0.
- `go/internal/cli/gccmd/cmd_gc_backfill_e2_test.go` — updates `TestGCPipelineTemp_ARemoveFailureIsReportedAndFailsTheStep` to assert `WARN` and non-failing return.
- `go/internal/cli/gccmd/cmd_gc_disk_branches_test.go` — updates `TestPipelineTemp_SparesAHeldArtifactAndNamesARemoveError` to assert `WARN` and non-failing return.

## Design Decisions
`makeTreeWritable` runs top-down through `filepath.WalkDir` only after `fs.ErrPermission` and skips symlinks so targets outside the temp tree stay untouched. `pipelineTemp` downgrades temp-sweep errors to warnings while `tempCheck.Apply` in `check_temp.go` still returns errors for `evolve gc review`.

## Verification
All three cycle 2782 ACS predicates (`TestC2782_001` through `TestC2782_003`) pass after the final edit. Targeted unit tests in `internal/gc` and `internal/cli/gccmd`, `gofmt`, and `go vet` pass.

## Compatibility
`ReapPipelineTemp` preserves its signature, `TempReapReport` fields, and error strings for non-permission failures. Dry-run and live-holder checks keep their prior behavior.

## Limitations
OS-level immutable flags (such as `chflags uchg` on macOS) block `os.Chmod`. When that happens, `evolve gc` logs a `WARN` with the path and exits 0.
