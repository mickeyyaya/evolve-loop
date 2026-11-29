# internal/contractmutants

## Purpose

This package holds the mutant harness of the read-only rule of the always verbs. It has no production code. Its only file with logic is a test file.

The harness is `TestCLIContract_HarnessKillsEachMutantOfDossierShow`. It lived in `cmd/evolve` before. Component: `cmd-evolve-darwin-tests-stay-clear-of-the-go-test-timeout`.

## Design

- **One run of go test for each mutant.** The harness copies `cmd/evolve/cmd_dossier_show.go` with one planted fault. It runs `go test -overlay` on `./cmd/evolve` with the test `TestCLIContract_AlwaysVerbsWriteNothing`. The run must fail with the expected message.
- **Seven mutants.** They are `same-bytes-rewrite`, `mode-change`, `write-in-home`, `write-in-tmpdir`, `write-cwd`, `gh-call` and `git-call`. A mutant that passes fails the harness. The test `TestCLIContract_AlwaysVerbsWriteNothing` stays in `cmd/evolve`.
- **The nested go run uses the CPU limit of `gotooltest.Env`.** The old test got the same limit from `TestMain` of `cmd/evolve`. This package has no `TestMain`.

## Why a package of its own

Each mutant recompiles the whole test binary of `cmd/evolve`. Seven compiles ran in parallel inside the `cmd/evolve` package run. On the macOS job this cost minutes, and the package came close to the 30 minute `DARWIN_TEST_TIMEOUT`.

The harness proves nothing that depends on the operating system. The darwin set (`go/.darwin-set`) holds only packages with code or tests that differ on macOS. This package has no build constraint on `darwin` and no `runtime.GOOS` check, so `evolve ci darwin-set check` keeps it out of the set. The Linux job runs `make test-integration` over `./...`, so it still runs the harness there.

Measured cost of the harness inside the `cmd/evolve` run on macOS (measured, from the `test-integration.json` of two main runs of the darwin job):

| Run | Package elapsed | Sum of the seven mutant subtests | Slowest subtest |
|---|---|---|---|
| first file (`mb0-artifacts`) | 574.5 s | 213.8 s | 32.8 s |
| second file (`mb0-run2`) | 1296.3 s | 533.2 s | 119.2 s |

The subtests run in parallel, so the sum is CPU-bound time and not wall time. On the slow runner each subtest took more than three times as long as on the fast one. Local run of the moved harness (measured): 49.7 s wall for seven mutants, 46 to 49 s each.

## Guards

- The darwin set stays in sync through `TestDarwinSetFile_MatchesTheSetDerivedFromTheTree` in `internal/ciparity`. This package has no darwin-specific code, so that test keeps it out of the set.
- `TestCmdEvolveTests_StartNoNestedGoTestOfThePackage` fails when a test file of `cmd/evolve` runs `go test` with an argument that starts with `"-overlay` again. This covers the separate form and the joined form `"-overlay="+path`. A form that builds the flag name from parts passes it, so this guard is a tripwire.
- `evolve ci` selects the harness through `TreeReadingTests()` in `internal/repocontract`. The harness reads `cmd/evolve/cmd_dossier_show.go` and has no import edge to `cmd/evolve`.
- `TestPackage_ExportsNothingOutsideItsTests` keeps the package free of exports for `apicover`.

The counter of nested toolchain starts is not part of this change. It waits for the shared `counterbudget` package.
