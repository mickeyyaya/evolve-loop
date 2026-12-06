# Build Explanation — Cycle 2805

## Build Binding
- Cycle: 2805
- Base SHA: f951cab33a1e8780c28dc91696d0311af3969c84

## Summary
`internal/citecheck` now parses comma-separated line numbers and ranges in backtick citations, and reports `KindLineOutOfRange` when any part falls outside the file.

## Rationale
Extending `citeSpanRE` and validating each comma-separated part in `checkCodeCite` fixes the skipped-span defect with one loop and no new dependencies. `runDocsCiteCheck` already exits 1 when `citecheck.Check` returns findings and prints a `FAIL` line for each finding.

## Changed Areas
- `go/internal/citecheck/citecheck.go` — updates `citeSpanRE` to accept comma-separated `N` or `N-M` parts and checks every part in `checkCodeCite` against the target file line count.
- `docs/architecture/packages/internal-citecheck.md` — documents comma-list code citations and per-part range validation in `internal/citecheck`.

## Design Decisions
`checkCodeCite` splits the span tail on `,` and validates each part with `strings.Cut` on `-`. A repeated regex capture group overwrites earlier elements, so splitting the tail keeps every part available. On the first invalid part, `checkCodeCite` returns one `KindLineOutOfRange` finding for the span. That avoids duplicate findings inside one backtick span.

## Verification
Unit tests in `internal/citecheck` reach 100.0% statement coverage. CLI tests in `cmd/evolve` cover bad and clean comma-list invocations. `go vet ./...` passes, and `evolve docs ste-lint --strict` reports zero findings.

## Compatibility
Single-line `path:N`, range `path:N-M`, relative-link, and exit-code behaviors remain unchanged, and existing clean Markdown documents stay clean.

## Limitations
`citeSpanRE` does not match whitespace around commas inside a backtick span, and `checkCodeCite` emits at most one `KindLineOutOfRange` finding per span.
