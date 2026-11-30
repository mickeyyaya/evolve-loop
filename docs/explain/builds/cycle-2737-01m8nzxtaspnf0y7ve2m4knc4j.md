# Build Explanation — Cycle 2737

## Build Binding
- Cycle: 2737
- Base SHA: 7b8f4384f065b29705fbe77360fee1d64b0d98dd

## Summary
A persona-standard lint now checks rules L1 to L7 of the persona-writing convention. It reports each finding as a warning and blocks nothing.

## Rationale
The convention lists L1 to L7 as candidate scripts. The lint runs inside `evolve skills check`, which already reports warnings, so no new command or flag is needed.

## Changed Areas
- `go/internal/prompts/persona_standard_lint.go` — adds the seven rule functions, `LintPersona` and `LintPersonaTree`.
- `go/internal/skillcheck/skillcheck.go` — prints each finding as a `WARN:` line and keeps the exit code.
- `docs/architecture/packages/internal-prompts.md` — records the lint design and its invariants.

## Design Decisions
Each rule is one function over a parsed document, so a rule is added by one table entry. Fenced code and inline code are excluded from the prose rules. A finding carries a severity, and only `warning` exists.

## Verification
`go test -count=1 ./internal/prompts ./internal/skillcheck` passes. The cycle predicates in `go/acs/cycle2737` run the same tests and the real agents tree.

## Compatibility
A finding never changes the exit code of `evolve skills check`. A missing `agents/` directory skips the lint. A new exit path exists: when `agents/` exists but cannot be read, `evolve skills check` prints the error and returns 1 (`go/internal/skillcheck/skillcheck.go:126-129`).

## Limitations
L8 and L9 stay with the reviewers. A placeholder such as `<dir>` in prose reports under L7.
