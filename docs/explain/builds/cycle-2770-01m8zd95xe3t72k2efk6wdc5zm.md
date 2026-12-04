# Build Explanation — Cycle 2770

## Build Binding
- Cycle: 2770
- Base SHA: 01e15f16959405a1eba1297fc06b4dad6fa6df39

## Summary
`evolve marketplace-poll` no longer runs a no-op refresh step or logs a false `installed_plugins.json` refresh claim. After convergence, `Run` logs that it does not refresh `installed_plugins.json`, and dry-run logs match that behavior.

## Rationale
Production wired `DefaultReleaseSh` as a no-op, yet `refreshInstalledPlugins` logged that `release.sh` refreshed `installed_plugins.json`. No real `installed_plugins.json` refresh strategy exists in the repository, so option (b) removes the dead seam and makes the log honest.

## Changed Areas
- `go/internal/marketplacepoll/marketplacepoll.go` — removes `Options.ReleaseSh`, `Result.ReleaseShRunOK`, `DefaultReleaseSh`, and `refreshInstalledPlugins`, and updates `logDryRunPoll`. `Run` now logs that it does not refresh `installed_plugins.json`, because production never runs a refresh step.
- `go/internal/marketplacepoll/marketplacepoll_test.go` — updates unit tests for the removed `ReleaseSh` seam, removes the obsolete `DefaultReleaseSh` and `ReleaseSh` tests, and adds `TestRun_ProductionDefaults_NoFalseRefreshClaim` to verify production default seams.
- `go/internal/marketplacepoll/apicover_named_test.go` — removes `Options.ReleaseSh` and `Result.ReleaseShRunOK` from `TestResult_NamedType` so the API coverage test matches the updated struct definitions.
- `go/internal/marketplacepoll/releasesh_noexec_test.go` — removes the test file for the deleted `DefaultReleaseSh` symbol.
- `docs/architecture/packages/internal-marketplacepoll.md` — updates the package design and invariants to document that `marketplacepoll` polls only and does not refresh `installed_plugins.json`.

## Design Decisions
This build selects option (b) from the task design: remove the dead `ReleaseSh` seam and log convergence plus an explicit non-refresh line. We reject inventing a new `installed_plugins.json` writer because no strategy exists in the repository. `Options.RepoRoot` remains on `Options` so existing callers in `opscmd` and `releasepipeline` compile without extra changes.

## Verification
Targeted unit tests in `internal/marketplacepoll`, `internal/cli/opscmd`, and `internal/releasepipeline`, `gofmt`, `go vet`, `evolve docs ste-lint --strict`, and `evolve acs suite --cycle 2770` verify the build at 100.0% statement coverage in `marketplacepoll.go` and `marketplace_poll.go`.

## Compatibility
Callers that pass `Options.RepoRoot` (`opscmd` and `releasepipeline`) stay source-compatible. No production caller sets `Options.ReleaseSh` or reads `Result.ReleaseShRunOK`.

## Limitations
`evolve marketplace-poll` checks marketplace `plugin.json` convergence only and does not refresh `installed_plugins.json`. `Options.RepoRoot` remains an unused field on `Options` for caller compatibility.
