# Build Explanation — Cycle 2728

## Build Binding
- Cycle: 2728
- Base SHA: 97359d9ec696fc160db247804fbafa9cd8058eb6

## Summary
Each test run of `cmd/evolve` and `internal/cli/gccmd` now gets a private GOCACHE and HOME. A guard test fails a test run that still reads the host values and names the test and the leaked paths.

## Rationale
Wave 194 showed that `TestDiskFloorOneHome_*` read a host go build cache of 58 to 67 GB and failed under load. The class is host state read by a test, so the fix isolates the state of the whole test process. It does not patch one test.

## Changed Areas
- `go/internal/testhost/hoststate.go` — adds `IsolateHostState`, `RequirePrivateHostState` and `StateT`. Isolation pins the module cache and the go config, so `go` still works offline.
- `go/internal/testhost/hoststate_test.go` — covers each function and each error branch of `hoststate.go` at 100%.
- `go/cmd/evolve/main_test.go` — `TestMain` isolates the host state first and restores it last.
- `go/internal/cli/gccmd/tmuxtest_main_test.go` — `TestMain` isolates the host state and restores it before exit.
- `go/cmd/evolve/hoststate_private_test.go` — the guard test of `cmd/evolve`.
- `go/internal/cli/gccmd/hoststate_private_test.go` — the guard test of `gccmd`.
- `docs/architecture/test-system.md` — section 5.5 scores four approaches and records the measured build time against the floor.
- `docs/architecture/packages/internal-testhost.md` — the package page lists the two new functions and the comparison rule.

## Design Decisions
The guard compares the process values with the private paths that the isolation recorded. A test that sets its own GOCACHE with `t.Setenv` is not a host read, and only the guard test calls the guard. The guard reads the two names from a list, so the environment registry sees no new fixed key.

## Verification
The ACS predicates of the cycle run the guard in a subprocess with a fixture that leaks the cache, the home and neither. A seeded 20 GiB host cache and home leave the floor tests green and untouched. Coverage of `hoststate.go` is 100%.

## Compatibility
No production file imports `internal/testhost`. A test that needs the host HOME or the host cache is now a test that fails; none in the two packages did.

## Limitations
Only the two packages with a guard test are isolated. A cold GOCACHE adds about 11 s for each test run that builds a binary. The test `TestLiveRefreshListers_ExecAgyWithItsManifestDefaultEnv` fails in the sandbox before and after this change.
