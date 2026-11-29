# Build Explanation — Cycle 2706

## Build Binding
- Cycle: 2706
- Base SHA: 4b3f76dd1044a27b3f64ce7e4a74b882ab76daed

## Summary
The `evolve gc check` registry now has a `processes` check. Its report names each finished-cycle orphan and each stale dispatch process with its pid, its rule and its evidence.

## Rationale
The process reaps ran only inside `evolve gc`, so an operator cannot preview them in the check report. The new check reuses the two existing selections and adds no new rule. A check report must signal no process, so Scan only lists.

## Changed Areas
- `go/internal/gc/check_processes.go` — adds the `processes` check, the `ProcessSource` input and the `ErrProcessSenderMissing` refusal.
- `go/internal/gc/check.go` — registers the check in `DefaultChecks` and adds the `Processes` field to `CheckContext`.
- `go/internal/cli/gccmd/cmd_gc_dispatch.go` — adds `processSource`, which builds the reaper and the dispatch options from the existing process host.
- `go/internal/cli/gccmd/cmd_gc_check.go` — passes the process source into the check context.
- `go/internal/gc/check_test.go` — the registry test expects five checks.
- `go/internal/gc/branchsweep_x11_test.go` — the select-all test expects five checks.
- `go/internal/cli/gccmd/cmd_gc_check_test.go` — the CLI report test expects the `processes` entry.
- `docs/architecture/packages/internal-gc.md` — adds the row of the new check to the package page.

## Design Decisions
Apply calls `ReapFinishedCycleOrphans` and `Reaper.Reap` with the legacy proofs, so the selection cannot drift from the existing reaps. The kill function wraps each sender error with `%w`, because the legacy report keeps only strings. A missing sender refuses before any signal. The alternative of a new rule set was rejected: it duplicates the selection.

## Verification
`go test -tags acs -count=1 ./acs/cycle2706` runs the eight predicates, and they pass. The `internal/gc` and `internal/cli/gccmd` check tests pass with the new counts.

## Compatibility
The reaps in `evolve gc` are unchanged. `DefaultChecks` grows from four to five entries, and the report gains one entry.

## Limitations
No production caller runs Apply of any check yet. Only tests call it, as for the four older checks.
