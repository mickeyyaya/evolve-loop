# Build Explanation — Cycle 2837

## Build Binding
- Cycle: 2837
- Base SHA: 9256c9d46fd7c33f2fb15570bfdb121a1a675abc

## Summary
The dry-run label of the boundary step ratchet-tighten now follows the resolved main source. At local main it names no pull request.

## Rationale
At local main the step takes the local round and opens no pull request, so the constant label misdescribed it. A function that resolves the source keeps one home for the choice.

## Changed Areas
- `go/cmd/evolve/cmd_boundary_ratchet.go` — adds the local label and a function that picks the label from the resolved main source, with the github text as the fallback.
- `go/cmd/evolve/cmd_boundary.go` — the halt steps use the function instead of the constant.

## Design Decisions
An unresolvable source falls back to the github label, so the dry run never breaks.

## Verification
The four ACS predicates of cycle 2837 pass.

## Compatibility
The github label text is unchanged.

## Limitations
The label resolves the source once per plan build.
