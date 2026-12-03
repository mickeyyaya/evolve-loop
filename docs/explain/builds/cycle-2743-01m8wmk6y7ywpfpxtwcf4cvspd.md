# Build Explanation — Cycle 2743

## Build Binding
- Cycle: 2743
- Base SHA: af92c760ee286446d72f3231e05fbe079a50688d

## Summary
The `evolve integration withdraw` sub-verb moves a live console branch record into the superseded store. That removes the withdrawn branch from the next batch order and keeps the record readable with its reason and optional landing commit.

## Rationale
When a branch's content lands on main under another unit, the batch train still sees the live record and tries to compose it. Previously, the operator had to move the JSON file by hand into `superseded/`. Adding the verb automates that move and validates inputs before any disk write.

## Changed Areas
- `go/internal/integration/withdraw.go` — adds `WithdrawBranch`, which reads the live console branch record, writes a `supersededRecord` entry with `recordFile.publish`, and removes the live file.
- `go/cmd/evolve/cmd_integration_withdraw.go` — adds `withdrawVerb` to parse `--branch`, `--reason`, `--landing`, `--project-root`, and `--help`, validate required flags, and dispatch to `integration.WithdrawBranch`.
- `go/cmd/evolve/cmd_integration.go` — registers `"withdraw": withdrawVerb` in `integrationVerbs` and documents the sub-verb in `integrationUsage` and the sub-verb prompt.
- `go/internal/integration/withdraw_test.go` — adds unit tests for withdrawal, second-try refusal, blank inputs, corrupt records, and live-record preservation on write and remove errors.
- `go/cmd/evolve/cmd_integration_withdraw_unit_test.go` — adds CLI tests for `--help`, unknown flags, an absent `--project-root`, sub-verb listing, and `--project-root` without `--landing`.
- `go/cmd/evolve/cmd_integration_withdraw_test.go` — adds CLI journey tests that verify batch removal, superseded storage, and refusal handling.
- `go/acs/cycle2743/predicates_test.go` — adds `TestC2743_001_WithdrawTakesARecordOutOfTheNextBatchAndKeepsItWithItsReason` to run both CLI withdrawal tests under `-tags acs`.

## Design Decisions
`WithdrawBranch` keeps `supersededRecord` and `supersededRecordPath` unexported inside `integration` because no external package calls them. It writes the destination atomically through `recordFile.publish` before it removes the live record, so a failed write leaves the live record untouched.

## Verification
The cycle ACS predicate `TestC2743_001_WithdrawTakesARecordOutOfTheNextBatchAndKeepsItWithItsReason` and all four `TestWithdraw*` tests in `cmd/evolve` pass alongside the three unit tests in `internal/integration`.

## Compatibility
Existing live record schemas, `BranchRecordPath`, and `ListRecords` behavior stay unchanged. Files under `superseded/` live in a subdirectory outside the `ListRecords` glob, so existing readers ignore them.

## Limitations
This build only adds the `evolve integration withdraw` sub-verb. The automatic landed-on-main settle in `go/internal/integration/train.go` and the console withdrawal of `cl/latency-policy-m1` remain console follow-up items outside this lane.
