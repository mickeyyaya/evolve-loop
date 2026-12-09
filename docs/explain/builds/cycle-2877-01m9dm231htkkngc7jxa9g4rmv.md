# Build Explanation — Cycle 2877

## Build Binding
- Cycle: 2877
- Base SHA: e77c4345cb77312954828c3c1529bcebeca6a9f1

## Summary
The status report now carries the main source as a typed field. The wave check-in reads that field to choose the A6 table.

## Rationale
The old code compared the workflow display label with `local-floor`. A rename sent a local reading to the GitHub table, where no record is BRAKE. A typed field removes that coupling.

## Changed Areas
- `go/cmd/evolve/cmd_status.go` — adds the `Source` field to `statusRemote` and sets it to the GitHub source on the GitHub path.
- `go/cmd/evolve/cmd_status_local.go` — sets the local source on every return of the local main CI reading.
- `go/cmd/evolve/cmd_wave_checkin.go` — `ciStateOf` reads `Source` and no longer reads the workflow label.

## Design Decisions
The field reuses the existing `policy.MainSourceLocal` and `policy.MainSourceGitHub` constants, so no second vocabulary exists. An empty source selects the GitHub table.

## Verification
The ACS predicates TestC2877_001 and TestC2877_002 pass. They run tests for the typed source and for a renamed label.

## Compatibility
The JSON field `source` is new and omitted when empty. Existing fields are unchanged.

## Limitations
The display label constant remains, as it is still the label of the local run.
