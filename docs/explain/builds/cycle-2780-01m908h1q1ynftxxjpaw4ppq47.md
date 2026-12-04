# Build Explanation — Cycle 2780

## Build Binding
- Cycle: 2780
- Base SHA: 334d18e815d8331f4a778b3ef6428038c764aa10

## Summary
`TddTestAuditFailures` now writes a warning to `os.Stderr` when git path discovery fails and the audit narrows to `acs/cycle<N>`.

## Rationale
`TddTestAuditFailures` previously discarded the error from `worktreePathsSince`. When git failed, the TDD floor audited only `acs/cycle<N>` with no trace of the missed packages or the git error.

## Changed Areas
- `go/internal/core/build_testaudit_check.go` — captures the error from `worktreePathsSince` in `TddTestAuditFailures` and logs `[tdd-floor] WARN test-audit scope narrowed` with the scope and git error to `os.Stderr` while it still audits `acs/cycle<N>`.
- `go/internal/core/tdd_predicate_floor_test.go` — adds `TestTddTestAuditFailures_ScopeNarrowingThroughTheRealTddFloor` to drive both unreadable and readable git states through `NewOrchestrator(nil, nil, nil).performEffectsAndReview`.

## Design Decisions
Emitting the warning from `TddTestAuditFailures` to `os.Stderr` keeps `tdd_predicate_floor.go` untouched and keeps clean predicates approved when git fails. Returning a failure line instead breaks fail-open behavior and existing unit tests on non-git temporary directories.

## Verification
`TestTddTestAuditFailures_` and `TestTddPredicateFloor_` pass under `go test -race -count=1 ./internal/core`. `go test -count=1 ./internal/testaudit ./internal/cli/phasecmd`, `go vet`, and `gofmt -l .` pass.

## Compatibility
`TddTestAuditFailures` keeps its signature and return slice contract. Callers receive identical failure lines when git is readable or unreadable, and readable git states emit no warning.

## Limitations
The narrowing warning writes to `os.Stderr` rather than `ReviewInput.Stderr` because `tdd_predicate_floor.go` is protected and calls `TddTestAuditFailures` without an `io.Writer`.
