# Build Explanation — Cycle 2761

## Build Binding
- Cycle: 2761
- Base SHA: f5279404235dabc585b1eebc6f3dc5e7efa20417

## Summary
Three callers now ask `internal/term.IsTerminal` if stdin is a terminal. A tree-wide guard test in `internal/repocontract` refuses the mode-bit predicate elsewhere, and tests use a real pty through `internal/term/termtest.OpenPTY`.

## Rationale
The `os.ModeCharDevice` mode bit is true for `/dev/null`, so `/dev/null` counted as a terminal. `term.IsTerminal` asks the kernel with an ioctl so only a real terminal counts. Moving all three callers to `term.IsTerminal` and `/dev/null` stand-in tests to `termtest.OpenPTY` enforces one terminal predicate and full statement coverage.

## Changed Areas
- `go/internal/cli/agentcmd/input.go` — removes local `isTerminal` and calls `term.IsTerminal` so `primaryInput` uses one shared predicate.
- `go/internal/phases/ship/verify.go` — removes local `isTerminal` and calls `term.IsTerminal` in `verifyManualConfirm`.
- `go/internal/cli/phasecmd/phase_cycle.go` — replaces the `os.ModeCharDevice` check in `stdinCarriesRequest` with `term.IsTerminal`.
- `go/internal/term/termtest/termtest_unix.go` — adds the shared `OpenPTY` helper and `openPTY` seam for unix tests.
- `go/internal/term/termtest/termtest_darwin.go` — adds darwin ioctl steps to grant, unlock, and name the pty slave.
- `go/internal/term/termtest/termtest_linux.go` — adds linux ioctl steps to unlock and name the pty slave.
- `go/internal/term/termtest/termtest_other.go` — adds a skipping stub for non-unix platforms.
- `go/internal/term/termtest/doc.go` — documents the `termtest` package.
- `go/internal/term/termtest/apicover_named_test.go` — names `OpenPTY` in a real assertion on a live pty pair.
- `go/internal/term/termtest/termtest_unix_test.go` — covers the skip and fatal error branches of `openPTY`, `unlockSlave`, and `ioctl` for 100% statement coverage.
- `go/internal/repocontract/modebit_predicate_test.go` — walks the Go module inside the `repocontract` pack package and fails if a non-test file outside `internal/term` uses `os.ModeCharDevice`.
- `go/.apicover-enforce` — enrolls `./internal/term/termtest`.
- `go/.cover-split` — adds `./internal/term/termtest ./internal/term` so `coversplit` merges split test coverage.
- `go/.darwin-set` — adds `./internal/term/termtest` so macOS CI runs the new darwin-tagged pty package.
- `go/internal/cli/agentcmd/agent_admit_test.go` — updates `TestAgentRun_InputErrors` and `TestAgentRun_TerminalStdinWithAnAttachedFileRuns` to open a real pty with `termtest.OpenPTY`, covering all branches of `primaryInput`.
- `go/internal/cli/phasecmd/phase_backfill_test.go` — updates `TestStdinCarriesRequest` to use `termtest.OpenPTY` and adds `TestRequestForCycle_TerminalStdinIsNotARequest` to cover `stdinCarriesRequest` through `RequestForCycle`.
- `go/internal/phases/ship/pty_coverfix_darwin_test.go` — removed because `termtest.OpenPTY` replaces per-package copies.
- `go/internal/phases/ship/pty_coverfix_linux_test.go` — removed because `termtest.OpenPTY` replaces per-package copies.
- `go/internal/phases/ship/pty_coverfix_test.go` — delegates `openPTYForCoverfix` to `termtest.OpenPTY`.
- `go/internal/phases/ship/ship_coverfix_test.go` — uses a real pty pair for manual confirmation tests in `verifyManualConfirm`.
- `go/internal/phases/ship/coverage_test.go` — removes tests for the deleted local `isTerminal` helper.
- `go/internal/phases/ship/coverage_raise_test.go` — removes tests for the deleted local `isTerminal` helper.

## Design Decisions
Placing `TestNoModeCharDevicePredicateOutsideTerm` in `internal/repocontract` satisfies `repocontract.TestPackages_HoldEveryTestThatReadsTheWholeTree` without editing the protected `repocontract.go` manifest. Splitting `openPTY` and returning errors from `ioctl` and `unlockSlave` lets tests hit every error branch with real failures. `OpenPTY` remains the sole exported symbol. Two files retain `os.ModeCharDevice` by design and stay exempt in the guard test: `internal/bridge/sandbox_terminal.go` and `internal/events/wake/wake.go`.

## Verification
The cycle 2761 ACS suite (`go test -tags acs -count=1 ./acs/cycle2761`) passes after the final edit. Integration coverage runs for `agentcmd`, `phasecmd`, and `termtest`, plus the repo-contract and coversplit gates, also pass.

## Compatibility
Behavior changes only when stdin is `/dev/null` or another non-terminal character device: it no longer reads as a terminal.

## Limitations
`termtest.OpenPTY` supports darwin and linux; other platforms skip.
