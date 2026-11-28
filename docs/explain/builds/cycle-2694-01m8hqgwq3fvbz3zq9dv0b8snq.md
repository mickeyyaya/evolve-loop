# Build Explanation — Cycle 2694

## Build Binding
- Cycle: 2694
- Base SHA: 3a8da2bbd56137ca9afdd5a964b5bb619d9e3de1

## Summary
File-grain lane admissions now emit a dedicated `LOOP_ORCH_ADMISSION_FILE_GRAIN` signal naming the pair and cells. The launch forwards `EVOLVE_FLEET_REACH_HOLDER`, and `evolve wave status` reports per-wave fail rates apart from reach-optimistic admissions.

## Rationale
`Admitter.Admit` previously fired `OnOptimistic` only on reach conflicts, leaving pairs admitted by `file_cells` unmeasured. Extending `Admitter`, `ReachHolders`, and `wavemeasure` closes the measurement loop without altering admission decisions or adding environment variables.

## Changed Areas
- `go/internal/admission/admission.go` — adds `Admitter.OnFileGrain`, returns a bool from `recordOptimistic` for precedence, and adds `recordFileGrain` with `sharedFilePackage` to report `file_cells` pairs without changing `Admit` decisions.
- `go/internal/orchestrator/orchestrator.go` — adds and registers `CodeAdmissionFileGrain` (`LOOP_ORCH_ADMISSION_FILE_GRAIN`) to the loop signal module.
- `go/internal/orchestrator/reach_holder.go` — adds `RecordFileGrain` and `takeAdmission`, clears both maps in `gate`, and updates `carryReachHolder` to set `EVOLVE_FLEET_REACH_HOLDER` and emit `CodeAdmissionFileGrain`.
- `go/internal/wave/measure.go` — generalizes `countOptimistic` into `countAdmissionKind` and populates `Facts.FileGrainAdmissions` and `Facts.FileGrainFailures` alongside optimistic counts.
- `go/internal/wavemeasure/wavemeasure.go` — adds `FileGrainAdmissions`, `FileGrainFailures`, and `FileGrainFailureRate` to `Facts` and `Measures` and extracts `failureRate` for both populations while keeping `Measures` comparable.
- `go/cmd/evolve/cmd_loop_orchestrator.go` — adds `cellAdmissionWithFileGrain` and wires `holders.RecordFileGrain` from `orchestratorPool` while keeping the four-argument `cellAdmission` helper for existing callers.
- `go/cmd/evolve/cmd_wave_measures.go` — updates `writeWaveMeasuresText` to print ` · file-grain F/N failed (R)` when `FileGrainAdmissions > 0`.
- `docs/architecture/signal-codes.md` — regenerates the signal registry table to include `LOOP_ORCH_ADMISSION_FILE_GRAIN`.

## Design Decisions
Reusing `ipcenv.FleetReachHolderKey` and `CodeOptimisticAdmissionFailed` lets `watchOptimisticAdmission` report file-grain failures with no new environment variable. Keeping separate admission signal codes (`CodeAdmissionFileGrain` vs `CodeAdmissionOptimistic`) keeps the two populations disjoint in `wave.MeasureFacts`. Adding `cellAdmissionWithFileGrain` preserves existing four-argument test callers of `cellAdmission`.

## Verification
`gofmt`, `go vet`, unit suites in `internal/admission`, `internal/orchestrator`, `internal/wave`, and `internal/wavemeasure`, targeted `cmd/evolve` tests, and all six cycle-2694 ACS predicates pass after the final edit.

## Compatibility
All existing JSON keys on `wavemeasure.Measures`, admission decisions, and `ReachHolders.Record` behavior remain backward compatible. `TestMeasures_TheJSONFieldNamesAreStable` now includes the three new `file_grain_*` JSON fields.

## Limitations
`evolve wave status` omits the file-grain text segment when a wave has zero file-grain admissions, and file-grain admissions remain scoped to leaf packages listed in `file_cells`.
