# Build Explanation — Cycle 2794

## Build Binding
- Cycle: 2794
- Base SHA: 8ec0b8b47abfe3150d778ec07e4a0b88470f0807

## Summary
Admission now gives each declared file outside the Go module graph a path cell. Two todos that declare the same notes file no longer run at once.

## Rationale
Before the change, a todo with no Go path had an empty footprint. Two practice items on one notes file ran together. This caused a rebase conflict and a predicate conflict. A path cell reuses the existing conflict rule, so no new rule or flag is needed.

## Changed Areas
- `go/internal/admission/admission.go` — adds a path set to the footprint. The set holds declared files that no package encloses. A shared path counts as a shared edit.
- `go/internal/admission/admission_test.go` — the oracle and the outside-Go tests now expect one cell for each declared file.
- `go/internal/admission/family_test.go` — the no-family check looks for family cells only, not for an empty cell list.
- `docs/architecture/packages/internal-admission.md` — states the new path-cell rule.

## Design Decisions
A global-zone file keeps the hub cell and gets no path cell. Path cells join the shared-edit rule, so the reach rule and the optimistic rule both hold the second todo.

## Verification
The tests in `go/internal/orchestrator/reach_holder_notes_test.go` and the three predicates of `go/acs/cycle2794` pass. The admission, orchestrator and fleet packages pass.

## Compatibility
Todos on different files, and todos that declare Go files, keep their earlier behavior.

## Limitations
Two todos that edit one directory through different files still run together.
