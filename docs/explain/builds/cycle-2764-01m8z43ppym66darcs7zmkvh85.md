# Build Explanation — Cycle 2764

## Build Binding
- Cycle: 2764
- Base SHA: a3848d1710f8b73a277ec76bacec64019bf95bd1

## Summary
Incident records now support schema `incident-record/2` with offline citation checks, and `evolve docs cite-check` validates `path:line` citations and relative links in Markdown documents.

## Rationale
Offline citation resolution in `internal/incidentkb` and `internal/citecheck` keeps both packages as stdlib-only leaves with zero network calls inside gates. Reusing `testrefs.Defined` and `gitexec` in `cmd_issue.go` avoids a duplicate Go AST scanner.

## Changed Areas
- `go/internal/incidentkb/types.go` — adds `SchemaV2`, `CitationCutoff`, `Resolver`, and the twelve structured problem codes.
- `go/internal/incidentkb/check.go` — updates `validateFrontmatter` for `SchemaV2` and adds `CheckWith` and `CheckAllWith` alongside `Check` and `CheckAll`.
- `go/internal/incidentkb/check_v2.go` — implements `CheckV2` for bundle manifests, `ev:` citations, exact UTC timeline times, key-log citations, `fixed` actions, offline resolvers, and index rows.
- `go/internal/citecheck/citecheck.go` — implements `Check` to validate offline `path:line` spans and relative Markdown links outside fenced blocks.
- `go/cmd/evolve/cmd_issue.go` — wires `evolve issue check` through `CheckWith` and `CheckAllWith` with an offline `Resolver` backed by `gitexec`, `testrefs.Defined`, and `.evolve/inbox/`.
- `go/cmd/evolve/cmd_docs.go` — registers the `cite-check` subcommand and prints `0 finding(s)` or `FAIL <doc>:<line>: <kind>: <cite>` lines.
- `go/.apicover-enforce` — enrolls `./internal/citecheck` in the repo-wide API coverage floor.
- `docs/architecture/packages/internal-incidentkb.md` — documents `incident-record/2`, `CitationCutoff`, `CheckV2`, `CheckWith`, and `CheckAllWith`.
- `docs/architecture/packages/internal-citecheck.md` — documents the new `internal/citecheck` leaf package and its `evolve docs cite-check` caller.

## Design Decisions
`Resolver` uses function fields so `internal/incidentkb` stays stdlib-only while `cmd_issue.go` supplies git, `testrefs`, and inbox checks lazily with `sync.Once`. Records of `incident-record/1` dated before `CitationCutoff` keep schema 1 rules and never call the resolver.

## Verification
Unit tests in `incidentkb` and `citecheck` reach 100.0% statement coverage, CLI tests exercise both verbs offline, `go vet ./...` passes, and `evolve docs ste-lint --strict` reports zero findings.

## Compatibility
`Check`, `CheckAll`, and `incident-record/1` records dated before `CitationCutoff` preserve their existing behavior and output format.

## Limitations
`evolve docs cite-check` checks offline paths and relative links only and skips network URLs.
