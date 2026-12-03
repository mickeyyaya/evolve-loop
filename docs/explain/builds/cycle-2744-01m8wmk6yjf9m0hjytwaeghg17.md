# Build Explanation — Cycle 2744

## Build Binding
- Cycle: 2744
- Base SHA: f356e0fa4948e9b12ad8432b47fdf74ab9a4732a

## Summary
`incidentbundle.Add` archives each raw evidence source under `source_sha256` before changing state, enforces per-source and bundle byte budgets in size order, and reports each demotion. `evolve gc` protects `evidence-archive`, and `evolve issue evidence add` prints the entry state and one line per demotion.

## Rationale
Silent deletion of full copies under template-repeat eviction lost raw evidence, and template order dropped small files before multi-megabyte logs. Archiving raw sources first under a bounded folder and demoting largest entries first preserves source fidelity and holds the bundle budget.

## Changed Areas
- `go/internal/incidentbundle/bundle.go` — adds `Limits`, `Result`, `Demotion`, `StateExtract`, `ArchiveDir`, and `ArchiveCapError`. Archives raw sources first, extracts large sources, demotes in size order, and checks pointers against the archive.
- `go/internal/evidencex/archive.go` — exports `ArchiveDirName`, enforces total archive disk bytes in `localArchive.Put`, and adds read-only `ArchiveContains`.
- `go/internal/policy/incident.go` — adds `source_cap_bytes` and `archive_cap_bytes` fields with `IncidentEvidenceSourceCapBytes` and `IncidentEvidenceArchiveCapBytes` getters.
- `go/internal/gc/gc.go` — adds `evidencex.ArchiveDirName` to `protected` so `Plan` and `Apply` never delete `.evolve/evidence-archive`.
- `go/cmd/evolve/cmd_issue.go` — passes all three policy limits to `incidentbundle.Add` and prints one `demote` line per demotion after the `evidence` line.
- `docs/architecture/packages/internal-incidentbundle.md` — documents the archive-first flow, entry states, size-ordered demotion, policy keys, and `evidence-archive` checks.

## Design Decisions
Demotion shares one `demotePhase` loop across `StateFull` to `StateExtract` and `StateExtract` to `StatePointer` instead of duplicating eviction loops. `Check` uses read-only `evidencex.ArchiveContains` rather than `NewLocalArchive` so verification never creates `.evolve/evidence-archive`.

## Verification
All eight cycle 2744 ACS predicates pass, `go test -count=1 ./internal/incidentbundle` reaches 100.0% statement coverage, `ste-lint --strict` reports 0 findings on `docs/architecture/packages/internal-incidentbundle.md`, and `go vet ./...` is clean.

## Compatibility
`incidentbundle.Add` now accepts `Limits` and returns `(Result, error)`. Existing callers in `cmd/evolve` and `internal/incidentbundle` tests are updated in this cycle.

## Limitations
Backfilling legacy wave 194 pointer entries without archived sources remains separate console follow-up work.
