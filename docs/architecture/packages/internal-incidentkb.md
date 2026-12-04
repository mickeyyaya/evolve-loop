# internal/incidentkb

> Plan: [incident knowledge base](../../plans/incident-knowledge-base-2026-11.md) (I2, D1, D2, D11) and [incident retrospective](../../plans/incident-retrospective-2026-11.md) (I16, D23, D24).

## Purpose

`internal/incidentkb` parses, validates, renders, and lists Markdown incident records under `docs/incidents/`. It enforces the `incident-record/1` and `incident-record/2` frontmatter schemas, the ten section order, and the generated status, actions, and effectiveness regions.

## Design

- **Leaf package.** `internal/incidentkb` imports only the Go standard library. It parses the YAML frontmatter subset with stdlib code so no internal or third-party import enters the leaf.
- **Renderer.** `Render` parses the frontmatter, validates fields, and fills the `status`, `actions`, and `effectiveness` marker pairs deterministically. Prose outside the markers stays unchanged, and a second call returns identical bytes. `RenderFor` takes the expected id, which is the file name, and refuses a record whose `id` differs. `evolve issue render <id>` calls `RenderFor` and writes the file only when the bytes change.
- **Schema 1 check.** `CheckBytes`, `Check`, and `CheckAll` validate frontmatter fields and verify that the filename matches `id`. A `fixed` status requires a PR or commit (`prs`, `commits`, or an action). A `verified` status requires at least `effectiveness.checks` results. They check the ten `## ` headings in order and compare each generated region against `Render`. Every failure names its field or section heading.
- **Schema 2 check.** `CheckV2`, `CheckWith`, and `CheckAllWith` enforce the `incident-record/2` citation rules after `CheckBytes`. Each `incident-record/2` record needs a bundle manifest at `knowledge-base/incidents/<id>/manifest.json` (`CodeNoBundle`). Each `fixed` record needs an action (`CodeNoAction`), and each record that names a test needs a `REGRESSION-COVERAGE-INDEX.md` row (`CodeNoIndexRow`). Each `ev:src-NN` or `ev:<id>/src-NN` citation must resolve to a bundle entry (`CodeAbsentEntry`). Each `## Timeline` row needs an exact UTC time (`CodeInexactTime`) and an `ev:` citation (`CodeUncitedRow`).
- **Key logs and resolvers.** Each fenced block under `## Key logs` needs an `ev:` citation above its open fence (`CodeUncitedLog`). A `Resolver` checks commits, PRs, items, and test names offline (`CodeUnknownCommit`, `CodeUnknownPR`, `CodeUnknownItem`, `CodeUnknownTest`).
- **Cutoffs.** Files without frontmatter that have no date prefix or a date before `incidentkb.LegacyCutoff` are legacy (`IsLegacy`). Records of `incident-record/1` dated before `incidentkb.CitationCutoff` keep schema 1 rules in `CheckWith` and `CheckAllWith`. Records of `incident-record/1` dated on or after `CitationCutoff` fail with `CodeSchema2Required`.
- **List.** `List` reads all record and legacy files, skips index and session-log files, and filters by `--status` and `--code`.

## Invariants

- The enforced `apicover` gate lists `./internal/incidentkb`, and `apicover_named_test.go` executes every exported symbol.
- `evolve issue check`, `evolve issue render` and `evolve issue list` in `go/cmd/evolve/cmd_issue.go` are the production callers.
