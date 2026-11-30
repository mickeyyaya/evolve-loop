# Build Explanation — Cycle 2727

## Build Binding
- Cycle: 2727
- Base SHA: 0952775e099c4ae475cfa603a7a3a4d4f6b7deb9

## Summary
The check-in step A4 and the in-wave stall trigger now count only the events stamped at or after the wave start.

## Rationale
A resumed cycle logs events before the wave starts. These events made one old kind look like a shared fault of the wave. One shared window function keeps A4 and the trigger on the same reading.

## Changed Areas
- `go/internal/wavehealth/step_abnormal.go` — tallyKinds and countsAsAbnormal take the window start; A4 names it in the reading.
- `go/internal/wavehealth/stalls.go` — abnormalTrigger passes the same window start to tallyKinds.

## Design Decisions
An event with an empty or unreadable timestamp stays in the count. A zero window start (wave start unknown) cuts nothing.

## Verification
The ACS predicates TestC2727_001 to 010 pass, and the wavehealth package has 100.0% statement coverage.

## Compatibility
No exported signature changes. The A4 reading gains a suffix that names the window start.

## Limitations
The window start comes from the wave facts only; a snapshot without them counts every event.
