# internal/perfreadings

> Plan: [module-performance-budgets-2026-11](../../plans/module-performance-budgets-2026-11.md) (MB3). Spec: [module-performance-budgets](../module-performance-budgets.md) section 4, the readings file.

## Purpose

`internal/perfreadings` writes one file for each wave: `perf-readings.ndjson`. The file holds one row for each block and lane. A block with no source writes a row with the state `missing`. The silence of a block is therefore a visible state, not a gap in the file.

The wave stop calls `Write`. The file is at `.evolve/waves/wave-<N>/perf-readings.ndjson`, where N is the newest wave record. The package reads files that exist, and it adds no measure of its own.

## Design

- One data table, `blocks`, lists the 16 blocks `BB1` to `BB16`. Each entry has the id, the default SLI and unit, the scope and a reader function. The Source column below is the one home of the sources. A reader takes its SLI and unit from its block, unless it states its own. A block with no reader is always missing.
- A lane is a cycle in the bounds of the wave record. The lane key is `cycle-<id>`. A block of scope `lane` writes its rows for each lane. A block of scope `wave` writes its rows once, with an empty lane.
- A wave with no lane writes one missing row with an empty lane for each lane block. The silence of all lanes is thus a breach.
- The field names follow the spec: `wave`, `lane`, `cycle`, `phase`, `attempt`, `block`, `sli`, `value`, `unit`, `n` and `state`. The plan text names the last two `count` and `try`. The spec wins, because the boundary snapshot (MB8) reads its names.
- `Write` uses `atomicwrite.Bytes`. A read error of one source does not stop the file. The lane reads as missing, and `Write` returns the joined errors with the path. A write error returns an empty path.
- The state `breach` is not written here. The registry rows of MB5 hold the budgets, and the readers of MB4 and MB8 judge them.
- The window of the wave is `wave.Record.WindowEnd`, the one home that `pipelinerates` also uses. A wave that is still open has a zero end, and the slot use then holds the last sample. `Write` takes no clock.
- `cmd_wave_latency.go` and `cmd_wave_latency_check.go` read the window end through `WindowEnd` too, so every reader of a wave window has the same end.
- A project with no wave record writes no file and returns no error.
- The wiring is one call in `evolve wave stop`. See [cmd-evolve.md](cmd-evolve.md).

| Block | SLI and unit | Source |
|---|---|---|
| `BB1` | `boot_s`, s | `boot_ms` of `phase-timing.json`, one row for each phase |
| `BB2` | `phase_wall_s`, s; `attempt_count`, count | the phase spans of `signals.ndjson` without ship; `attempt_count` of `phase-timing.json` |
| `BB6` | `ship_wall_s`, s | the ship spans of `signals.ndjson` |
| `BB7` | `lock_wait_s`, s | the `HOST_VERIFY_LOCK_WAIT` events of the lane; `n` counts them |
| `BB12` | `live_share`, ratio | the `LOOP_ORCH` samples of the wave (wave scope) |
| `BB13` | `llm_calls`, count | the records of `llm-calls.ndjson` of the lane |
| `BB3`, `BB4`, `BB8`, `BB9`, `BB10`, `BB15` | none | no source: always missing, for each lane |
| `BB5`, `BB11`, `BB14`, `BB16` | none | no source at the wave stop: always missing, wave scope |

## Invariants

- A fixture wave with two lanes has a row for each block and lane. Pinned by `TestWrite_TwoLanesWriteARowForEachBlockAndLane`.
- A block with no source writes one missing row with value 0 and n 0. Pinned by `TestWrite_ABlockWithNoSourceWritesAMissingRow`.
- Each reading carries the value of its source. Pinned by `TestWrite_ReadingsCarryTheValuesOfTheirSources`.
- A wave with no lane writes a missing row for each lane block. Pinned by `TestWrite_AWaveWithNoLaneWritesAMissingRowForEachLaneBlock`.
- The file is NDJSON with the exact field names. Pinned by `TestWrite_TheFileIsNDJSONWithTheExactFieldNames`.
- A project with no wave record writes no file. Pinned by `TestWrite_AWaveRecordIsRequired`.
- An unreadable wave record returns an error. Pinned by `TestWrite_AnUnreadableRecordIsReported`.
- An unreadable timing file returns an error and the file is still written. Pinned by `TestWrite_AnUnreadableTimingFileIsReportedAndTheFileIsStillWritten`.
- A write failure returns the error and no path. Pinned by `TestWrite_AWriteFailureReturnsTheError`.
- An encode failure writes no file. Pinned by `TestWrite_AnEncodeFailureReturnsTheErrorAndWritesNoFile`.
- An open wave gives the slot use that the wave check gives: the last sample holds no time. Pinned by `TestWrite_AnOpenWaveReadsUntilNow`.
- A lane outside the bounds of the newest wave is left out. Pinned by `TestWrite_ALaneOutsideTheWaveBoundsIsLeftOut`.
- `Write` reads only the cycles inside the bounds. An unreadable cycle outside them does not change the lane rows. Pinned by `TestWrite_AnUnreadableCycleOutsideTheWaveLeavesTheLaneRowsIntact`.
- A phase with `boot_ms` 0 or `attempt_count` 0 writes no BB1 row and no `attempt_count` row. Pinned by `TestWrite_ASilentTimingEntryWritesNoBootAndNoAttemptRow`.
- The ship span is not a BB2 row. Pinned by `TestWrite_TheShipSpanIsNotAPhaseRowOfBB2`.
- A closed wave holds its last sample until `EndedAt`. Pinned by `TestWrite_AClosedWaveHoldsItsLastSampleOnlyUntilItsEnd`.

## Limits

- A row proves that a block reported. It does not prove that the value is right.
- `BB13` counts all calls of a lane. The call records name no advisor, judge or observer role, so the count is not split by role.
- `BB12` reads the slot use of the signal stream. It does not read the host pressure, which is a live reading and not a record of the wave.
