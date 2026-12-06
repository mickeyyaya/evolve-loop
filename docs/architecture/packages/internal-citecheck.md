# internal/citecheck

> Plan: [incident retrospective](../../plans/incident-retrospective-2026-11.md) (I16, D25).

## Purpose

`internal/citecheck` checks offline `path:line` citations and relative Markdown links inside Markdown documents.

## Design

- **Leaf package.** `internal/citecheck` imports only the Go standard library.
- **Code citations.** Outside fenced code blocks, `Check` scans backtick spans of the form `path:N`, `path:N-M`, or comma lists of those parts. It reports `KindPathAbsent` when the target file does not exist. It reports `KindLineOutOfRange` when any part has `N < 1`, `M < N`, or `M` above the file line count.
- **Relative links.** Outside fenced code blocks and code spans, `Check` strips `#anchor` from relative `](target)` links. It checks if the target path exists relative to the document directory (`KindLinkBroken`). Network URLs, `mailto:`, and pure `#anchor` links are skipped.
- **Missing document.** An unreadable document returns an error that wraps `fs.ErrNotExist`.

## Invariants

- The enforced `apicover` gate lists `./internal/citecheck`, and `apicover_named_test.go` executes every exported symbol.
- `evolve docs cite-check` in `go/cmd/evolve/cmd_docs.go` is the production caller.
