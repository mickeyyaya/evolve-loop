# internal/incidentkb

> Plan: [incident knowledge base](../../plans/incident-knowledge-base-2026-11.md) (I2, D1, D2, D11) and [incident retrospective](../../plans/incident-retrospective-2026-11.md) (I16, D23, D24, I17, D26 to D30, I18, D32).

## Purpose

`internal/incidentkb` parses, validates, renders, and lists Markdown incident records under `docs/incidents/`. It enforces the `incident-record/1` and `incident-record/2` frontmatter schemas, the ten section order, and the generated status, actions, and effectiveness regions.

## Design

- **Leaf package.** `internal/incidentkb` imports only the Go standard library. It parses the YAML frontmatter subset with stdlib code so no internal or third-party import enters the leaf.
- **Renderer.** `Render` parses the frontmatter, validates fields, and fills the `status`, `actions`, and `effectiveness` marker pairs deterministically. Prose outside the markers stays unchanged, and a second call returns identical bytes. `RenderFor` takes the expected id, which is the file name, and refuses a record whose `id` differs. `evolve issue render <id>` calls `RenderFor` and writes the file only when the bytes change.
- **Schema 1 check.** `CheckBytes`, `Check`, and `CheckAll` validate frontmatter fields and verify that the filename matches `id`. A `fixed` status requires a PR or commit (`prs`, `commits`, or an action). A `verified` status requires at least `effectiveness.checks` results. They check the ten `## ` headings in order and compare each generated region against `Render`. Every failure names its field or section heading.
- **Schema 2 check.** `CheckV2`, `CheckWith`, and `CheckAllWith` enforce the `incident-record/2` citation rules after `CheckBytes`. Each `incident-record/2` record needs a bundle manifest at `knowledge-base/incidents/<id>/manifest.json` (`CodeNoBundle`). Each `fixed` record needs an action (`CodeNoAction`), and each record that names a test needs a `REGRESSION-COVERAGE-INDEX.md` row (`CodeNoIndexRow`). Each `ev:src-NN` or `ev:<id>/src-NN` citation must resolve to a bundle entry (`CodeAbsentEntry`). Each `## Timeline` row needs an exact UTC time (`CodeInexactTime`) and an `ev:` citation (`CodeUncitedRow`).
- **Key logs and resolvers.** Each fenced block under `## Key logs` needs an `ev:` citation above its open fence (`CodeUncitedLog`). A `Resolver` checks commits, PRs, items, and test names offline (`CodeUnknownCommit`, `CodeUnknownPR`, `CodeUnknownItem`, `CodeUnknownTest`).
- **Cutoffs.** Files without frontmatter that have no date prefix or a date before `incidentkb.LegacyCutoff` are legacy (`IsLegacy`). Records of `incident-record/1` dated before `incidentkb.CitationCutoff` keep schema 1 rules in `CheckWith` and `CheckAllWith`. Records of `incident-record/1` dated on or after `CitationCutoff` fail with `CodeSchema2Required`.
- **List.** `List` reads all record and legacy files, skips index and session-log files and retrospectives, and filters by `--status` and `--code`.
- **Retrospective record.** A file with `schema: incident-retro/1` (`RetroSchema`) is a wave retrospective. `ParseRetro` reads its frontmatter and `CheckRetroBytes` validates it. `Check`, `CheckAll` and their `With` forms route it to `CheckRetroBytes`. The check covers the id, the title, the status, the trigger kind, the window, the scope counts and each cause entry.
- **Causes and proofs.** Each `RetroCause` entry carries `status` (`hypothesis`, `inconclusive`, `confirmed`, `refuted`), `ruled_out` alternatives and `proof` runs. A cause with an empty `ruled_out` list fails the check. A `confirmed` cause requires a `red-first` proof of three runs (red, green, red) or a `controlled-rerun` proof with a factor and a red-to-green transition. `UpdateRetroCauseProof` rewrites the status and proof of one cause in frontmatter while it keeps all other fields.
- **Scope collector.** `CollectRetro` reads each `RetroSource` for one `RetroWindow` and writes `scope.ndjson` and `timeline.ndjson` in the bundle directory of the retrospective. Each event is one scope row. An event with run output is three rows, which are `<id>/stdout`, `<id>/stderr` and `<id>/exit`.
- **Mapping.** A source that fails to read adds one `source-unreadable` event. That event stays unmapped (D28). The `RetroMapper` maps each event to a record, a session-log row or an exclusion (`MapRecord`, `MapSessionLog`, `MapExclusion`). An exclusion needs a reason from `ExclusionReasons`. `RetroScope.Summary` prints `events=E mapped=M excluded=X unmapped=U`.
- **Append-only ledgers.** Each ledger line holds the previous hash, its own hash and one row. The hash is the SHA-256 of the previous hash and the row bytes.
- **Second runs.** A second run appends the new events and never rewrites a line. A later run that maps an unmapped event appends a new row for the same entry. `VerifyRetroChain` returns `ErrRetroChain` when a line changes. `CheckRetro` returns `CodeRetroLedgerChain` for each broken ledger and `CodeUnmappedEvent` for each unmapped event. `SignalRecords` gives the signal code index that the verb uses as its mapper.
- **States.** `RetroStates` lists the seven states of plan section 6.4. `NextRetroState` moves a record one state when the check of its row passes. A failed check returns `ErrRetroCheckFailed` and keeps the state.
- **Amendments.** A new event after `analyzed` returns a move back to `scoped` with `Amendment` set (D30). A class that recurs after `verified` does the same. `AppendRetroAmendment` writes that move as a timeline row.
- **Triggers.** `RetroDue` returns the four triggers of D29 (`TriggerBrake`, `TriggerRepeat`, `TriggerShare`, `TriggerOperator`). Each trigger carries its inputs. The thresholds come from `incident.retro.repeat_records` and `incident.retro.share_trigger` in `policy.json`. The keys `effectiveness_waves` and `retry_ratio_budget` have defaults for later items.

## Invariants

- The enforced `apicover` gate lists `./internal/incidentkb`, and `apicover_named_test.go` executes every exported symbol.
- `evolve issue check`, `evolve issue render` and `evolve issue list` in `go/cmd/evolve/cmd_issue.go` are the production callers.
- `evolve issue retro` in `go/cmd/evolve/cmd_issue_retro.go` is the production caller of the collector, the check, the signal index and the triggers.
- `evolve issue prove` in `go/cmd/evolve/cmd_issue_prove.go` is the production caller of `ParseRetro` and `UpdateRetroCauseProof`.
- The verb reads three sources. The signal stream holds gate refusals and floor retakes as WARN signals. The self-heal incidents of the window and the loop brake file are the other two. Each source joins through the `RetroSource` interface. A `RetroEvent` can carry a `Ref` to a record that its source already names.
- The verb maps an event in this order: a record, then a session-log row that names the code, then an exclusion. The flag `--exclude CODE=reason` gives the exclusion. The reason must be one of `ExclusionReasons`, or the verb exits 10 and writes no ledger.
- A source that fails once leaves an unmapped event in the ledger. The ledger is append-only, so the operator starts a new retrospective id to clear it.
