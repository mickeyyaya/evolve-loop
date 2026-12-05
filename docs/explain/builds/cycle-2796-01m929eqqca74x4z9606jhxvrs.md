# Build Explanation — Cycle 2796

## Build Binding
- Cycle: 2796
- Base SHA: 8ec0b8b47abfe3150d778ec07e4a0b88470f0807

## Summary
`evolve issue retro` writes each event of a wave window to an append-only scope ledger and a timeline. It prints `events=E mapped=M excluded=X unmapped=U`. It exits 1 while one event is unmapped. The same change adds the retrospective record type and the seven-state check table. It also adds the four triggers and the four policy keys for decisions D26 to D30.

## Rationale
No verb listed the events of a wave, so a complete scope held by convention only. A hash-chained ledger that only grows makes each event a row that a later run cannot rewrite. An unreadable source becomes an unmapped event, so the count cannot claim completeness that the collector did not check.

## Changed Areas
- `go/internal/incidentkb/retro_ledger.go` — adds the `Ref` field of `RetroEvent`, `CollectRetro`, `ReadRetroScope`, `CheckRetro`, `VerifyRetroChain`, `AppendRetroAmendment` and `SignalRecords`, the hash-chained `scope.ndjson` and `timeline.ndjson`, and the mapping rules.
- `go/internal/incidentkb/retro_state.go` — adds `NextRetroState` with the seven states and the amendment move back to `scoped`, and `RetroDue` with the four triggers that log their inputs.
- `go/internal/incidentkb/retro_record.go` — adds the `incident-retro/1` record type with `ParseRetro` and `CheckRetroBytes`.
- `go/internal/incidentkb/check.go` — routes a retrospective to `CheckRetroBytes` in `CheckBytes` and skips it in `List`.
- `go/internal/incidentkb/check_v2.go` — routes a retrospective to `CheckRetroBytes` in `checkRecordWith`.
- `go/internal/incidentkb/yaml.go` — extracts `parseFrontmatterMap` from `Parse` so `ParseRetro` shares the frontmatter reader.
- `go/internal/policy/incident.go` — adds the `incident.retro` block with `repeat_records`, `share_trigger`, `effectiveness_waves` and `retry_ratio_budget`, and their four getters.
- `go/cmd/evolve/cmd_issue_retro.go` — adds the `retro` verb with `--wave` and `--window` input, `--json`, `--due` and the repeatable `--exclude CODE=reason`.
- `go/cmd/evolve/cmd_issue_retro_sources.go` — adds the self-heal incident source, the brake source, the session-log reader, the `--exclude` flag value and the mapper order record, session log, exclusion.
- `go/cmd/evolve/cmd_issue_retro_repair_test.go` — covers the exclusion flag, the session-log map, the precedence, the incident and brake sources, and a full window at `unmapped=0`.
- `go/cmd/evolve/cmd_issue.go` — dispatches `retro` and adds it to the usage text.
- `go/internal/incidentkb/apicover_named_test.go` — names the new retrospective types in the enforced apicover gate.
- `go/internal/incidentkb/retro_edge_test.go` — covers the remap, error and record branches of the collector.
- `go/internal/incidentkb/retro_internal_test.go` — covers a chained row that is not a scope row.
- `go/internal/policy/incident_retro_type_test.go` — names `IncidentRetroPolicy` in a real assertion.
- `go/cmd/evolve/cmd_issue_retro_extra_test.go` — covers wave windows, bad input and unreadable stores of the verb.
- `docs/architecture/packages/internal-incidentkb.md` — describes `incident-retro/1`, the collector, the ledgers, the states and the triggers.

## Design Decisions
Ledger lines hold the previous hash, the line hash and the row bytes, so a changed byte breaks the chain without a second file. A remap appends a new row for the same entry. The reader keeps the last row of each entry. A filed record can thus clear an unmapped event without a rewrite. `ParseRetro` ignores the keys of later plan items instead of rejecting them. The leaf package stays standard-library only, so the signal source and the wave window live in the command.

## Verification
The twelve cycle 2796 ACS predicates pass. `go test -count=1` on `internal/incidentkb` reports 100.0% statement coverage, and the named functions are at 100%. The apicover check reports 0 uncovered symbols in `internal/incidentkb` and `internal/policy`. `evolve docs ste-lint --strict` reports 0 findings on the package page.

## Compatibility
Existing records, `evolve issue check`, `render` and `list` keep their behavior. A file with `schema: incident-retro/1` now passes through the retrospective check instead of failing as an unknown field.

## Limitations
The verb reads the signal stream, the self-heal incidents and the loop brake. Gate refusals and floor retakes reach the scope as WARN signals only. A separate floor-retake ledger is not read. The `--brake` selector is not built. A source that fails once leaves an unmapped event that the append-only ledger cannot clear, so the operator starts a new retrospective id. The `--due` command takes its repeat counts from the record classes and reads no brake or cycle share data yet.
