# Build Explanation — Cycle 2799

## Build Binding
- Cycle: 2799
- Base SHA: 27458d57ee1ad37df7215289debf3bbecebca085

## Summary
`evolve tokens report` has a new source, `--source llm-calls`. It reads the rows of `llm-calls.ndjson`, so its totals equal the row sums. The old phase-timing view stays as `--source timing`, and it is still the default.

## Rationale
The timing view gave 18.60 M cache-read tokens where the rows hold 26.25 M. A report that reads the rows removes the gap. A new package keeps the arithmetic in one place and keeps the command file small.

## Changed Areas
- `go/internal/tokenreport/tokenreport.go` — new package. It selects cycles or waves, sums the rows, computes CWU and M2, splits by dimension and renders text.
- `go/internal/tokenreport/tokenreport_test.go` — tests for the weights, the ranges, the split, the wave bounds and the text.
- `go/internal/tokenreport/apicover_named_test.go` — names each exported symbol in a real assertion.
- `go/cmd/evolve/cmd_tokens.go` — adds `--source`, `--cycles`, `--waves` and `--by`. The timing code moves into its own function.
- `go/.apicover-enforce` — enrolls the new package in the apicover gate.
- `docs/architecture/packages/internal-tokenreport.md` — the package note.

## Design Decisions
The default source stays `timing`. The plan flips it after one shadow wave. The weights are read from `policy.json` in the new package, because the policy key of task T8 is not merged yet. A wave includes its `cycle_floor`, as the ACS fixture requires.

## Verification
The cycle 2799 predicates pass. They run the built binary. The package tests and the `cmd/evolve` token tests pass.

## Compatibility
Calls with no `--source` print the old view with no change.

## Limitations
The `step` dimension is missing, because the ledger row has no step field. The quota percent for each wave is not defined.
