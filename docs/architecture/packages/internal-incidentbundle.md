# internal/incidentbundle

> Plan: [incident knowledge base](../../plans/incident-knowledge-base-2026-11.md) (I3, D3, D13, D16) and [incident retrospective](../../plans/incident-retrospective-2026-11.md) (I14, D19, D20, I18).

## Purpose

`internal/incidentbundle` builds the evidence bundle at `knowledge-base/incidents/<id>/` and checks it. The bundle stays in git, so an incident record traces to its evidence after the run directories are gone.

## Design

- **Add and AddBytes.** `Add` reads a file on disk and `AddBytes` takes in-memory log bytes under one source name. Both skip a source with a known `source_sha256`. Both archive each new raw source under `source_sha256` in `.evolve/evidence-archive` before any entry changes state. A failed archive write stops the call and changes nothing.
- **Entry state.** `Add` redacts the source with `redact.Scan`. If the raw source exceeds `incident.evidence.source_cap_bytes` (64 KB), `Add` calls `evidencex.Extract` and stores the entry in state `extract`. Otherwise, `Add` stores the redacted copy in state `full`.
- **Demotion order.** When kept bytes exceed `incident.evidence.budget_bytes` (256 KB), `Add` demotes entries in size order from largest to smallest. It first demotes the largest `full` entry to `extract`. When no `full` entry remains and kept bytes still exceed the budget, it demotes the largest `extract` entry to `pointer`. A `pointer` drops the bundle copy and keeps `source_sha256`, `source_address` and `bytes`.
- **Archive cap.** The policy key `incident.evidence.archive_cap_bytes` (64 MB) bounds the `.evolve/evidence-archive` folder. A write above that cap fails with `*ArchiveCapError` and names the policy key. `evolve gc` protects `evidence-archive`.
- **Error template.** A line with `ERROR`, `FATAL` or `panic:` loses its leading timestamp, and its digit runs become `#`.
- **Check.** `Check` accepts `full` and `extract` copies. It flags a `pointer` whose `source_sha256` is absent from `evidence-archive`, without creating that folder. It also flags a changed copy, an unlisted file or a `redact.Scan` finding.
- **CheckAll.** It checks each bundle of the root.
- **Id.** The id is `yyyy-mm-dd-slug`, so it cannot name a path outside the bundle root.

## Limits

- The CLI is `evolve issue evidence add`, `evolve issue check` and `evolve issue prove` in `go/cmd/evolve/cmd_issue.go` and `go/cmd/evolve/cmd_issue_prove.go`. `evolve issue evidence add` prints one `evidence` line and one `demote` line for each demotion. `evolve issue prove` calls `AddBytes` once per intervention run.
