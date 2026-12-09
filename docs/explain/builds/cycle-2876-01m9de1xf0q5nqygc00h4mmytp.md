# Build Explanation — Cycle 2876

## Build Binding
- Cycle: 2876
- Base SHA: b0228e1ae74b1a743de1bbcbc293a0dbbb4f38b9

## Summary
The cost line of `evolve wave status` now counts the same cycles as the outcome line. A resumed cycle that landed in the wave is one ship on both lines.

## Rationale
The outcome line read every cycle of the wave. The measures read only the cycles above the wave floor. A resumed cycle sits at or below the floor, so the cost line and the landed measure dropped it. Passing the full cycle list to the measures gives one source for both counts.

## Changed Areas
- `go/cmd/evolve/cmd_wave_status.go` — `buildWaveStatus` passes all cycles of the wave to `measureWaveRuns`, not the cycles above the floor.

## Design Decisions
The fix reuses the cycle list that the outcome already reads. No new field, option or flag exists. The blocker tally keeps its floor filter, because a blocker of a resumed cycle belongs to an earlier wave.

## Verification
The journey tests `TestWaveStatus_OneShipCount`, `TestWaveStatus_OneShipCountInTheJSONReport` and `TestWaveStatus_AWaveWithNoResumedCycleKeepsItsCount` cover the text report, the JSON report and a wave without a resumed cycle. The ACS predicates of cycle 2876 are green.

## Compatibility
The report fields and the text layout do not change. Only the counts of a wave with a resumed cycle change. The rule in `docs/architecture/packages/cmd-evolve.md:704` says that `measureWaveRuns` gets only the cycles above the floor. That rule is now false for the current wave, and this change does not update it.

## Limitations
The older runs in the measured list keep their own bounds. This change does not alter them. The count of a wave can change when the wave stops being current. The measures then read the cycles that the wave record bounds. The page `docs/architecture/packages/cmd-evolve.md` needs a separate change to state the new rule.
