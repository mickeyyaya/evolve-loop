# Build Explanation — Cycle 2774

## Build Binding
- Cycle: 2774
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
`CycleFreshest` in `go/internal/orchestrator/runs.go` now reads each `composed-gate-*.log` file in the cycle workspace. It counts the modification time only when the last line reports a finished Go test package.

## Rationale
A holder running a composed gate over 30 minutes tripped `LOOP_ORCH_LANE_STALLED` because `CycleFreshest` checked only signals and phase-live files (`-pane-watch.json`, `-events.ndjson`, `-stdout.log`). Counting every log write can mask a hung test that emits noise. Only completed package summaries (`ok  \t`, `FAIL\t`, `?   \t`) advance the heartbeat.

## Changed Areas
- `go/internal/orchestrator/runs.go` — updates `CycleFreshest` with `isComposedGateLog` and `composedGateEndsWithFinishedPackage`. Composed-gate logs now advance the heartbeat only when the last line is a finished package summary.

## Design Decisions
Checking `isComposedGateLog` before `phaseLiveSuffixes` prevents a gate named `stdout` from matching `-stdout.log`. This keeps log-write filtering inside `CycleFreshest` with no change to `openComposedGateLog`. Inspecting the modification time with `until` and the current freshest timestamp avoids extra disk reads when a log cannot advance the result.

## Verification
All tests in `go/internal/orchestrator`, `go/internal/wave`, and `go/acs/cycle2774` pass after the final edit, including `TestC2774_001` and `TestC2774_002`. `gofmt -l` and `go vet` report no issues.

## Compatibility
`CycleFreshest`, `RunsHeartbeat`, and `LaneLastEvent` keep their signatures and existing signal and phase-live file behavior. Non-package lines in `composed-gate-*.log` never move the heartbeat forward.

## Limitations
Progress detection inspects only the last line of each `composed-gate-*.log` file. A log where a test line follows the last finished package does not advance the heartbeat until the next package finishes.
