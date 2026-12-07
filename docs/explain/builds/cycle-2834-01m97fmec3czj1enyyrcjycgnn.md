# Build Explanation — Cycle 2834

## Build Binding
- Cycle: 2834
- Base SHA: ddbf4b1169a2b77ee6199bec41e77bc4857cc7e7

## Summary
A cycle whose triage drops every candidate item for a protected surface now closes with `SKIPPED_PROTECTED` instead of `SKIPPED_UNKNOWN`. Unexplained skips continue to resolve to `SKIPPED_UNKNOWN`.

## Rationale
Mapping drop reasons at the planned no-work closeout keeps `finalizeOutcome` untouched inside the protected `cyclerun.go` surface. It also names the known cause on the sealed verdict and wave status line.

## Changed Areas
- `go/internal/cyclestate/verdict.go` — defines `CycleOutcomeSkippedProtected` (`"SKIPPED_PROTECTED"`) and `SkippedOutcome(dropReasons []string)`, which returns `SKIPPED_PROTECTED` when every drop reason starts with `protected-surface` and `SKIPPED_UNKNOWN` otherwise.
- `go/internal/core/phase.go` — re-exports `CycleOutcomeSkippedProtected` beside `CycleOutcomeSkippedUnknown` so `core` callers and tests share the same constant.
- `go/internal/core/cycle_closeout.go` — updates `cycleRun.recordPlannedNoWorkOutcome` to read `dropped[].reason` from `triage-decision.json` through `triageDropReasons` and set `cr.result.FinalVerdict` with `cyclestate.SkippedOutcome`, while keeping `VerdictSKIPPED` on the recorded triage phase timing entry.
- `go/internal/core/triage_termination.go` — extends `IsTriageNoWorkResult` to include `CycleOutcomeSkippedProtected` so protected no-work cycles take the same planned closeout without triggering `shouldWarnSkippedUnknown`.
- `go/cmd/evolve/cmd_loop_sequential_outcome.go` — treats `core.CycleOutcomeSkippedProtected` in `emptyOrBlocked` alongside `CycleOutcomeSkippedUnknown` and `CycleOutcomeSkippedAuditAdvisory` for goal-stall tracking.

## Design Decisions
- Kept `triageDropReasons` unexported inside `go/internal/core/cycle_closeout.go` using `committedset.DecisionFile` and `committedset.DroppedBucket` instead of adding a new exported helper to `committedset`.
- Preserved `VerdictSKIPPED` as the phase verdict passed to `recordTriageEnding` because `phaseOutcomeFrom` enforces `IsVerdict` on phase outcomes while `FinalVerdict` carries the cycle outcome constant.
- Left `finalizeOutcome` unchanged because it already passes any non-`VerdictSKIPPED` value through untouched.

## Verification
- `go test -count=1 ./internal/cyclestate` passes `TestSkippedOutcome` and `TestSkippedProtectedIsADistinctNamedOutcome`.
- `go test -count=1 ./internal/core -run 'TestRunCycle_TriageDropForProtectedSurfaceEndsSkippedProtected|TestIsTriageNoWorkResult_CoversTheProtectedOutcome|TestShouldWarnSkippedUnknown_SilentForTheProtectedOutcome'` passes.
- `go test -count=1 ./cmd/evolve -run 'TestWaveCycleText_PrintsTheProtectedOutcomeName|TestProtectedOutcomeCountsAsNonShipping'` passes.
- `go test -tags acs -count=1 ./acs/cycle2834` and `./go/bin/evolve acs suite --cycle 2834` verify all four cycle predicates (`TestC2834_001` through `TestC2834_004`).

## Compatibility
Existing cycles with no drops, non-protected drop reasons, mixed drop reasons, or deferrals continue to resolve to `SKIPPED_UNKNOWN`. `waveCycleText` and `nonShippingOutcome` work without changes because `waveCycleText` prints `c.Verdict` verbatim and `nonShippingOutcome` negates `core.IsShippingVerdict`.

## Limitations
Mixed drop lists where one item has a `protected-surface` reason and another has a different reason resolve to `SKIPPED_UNKNOWN`. `SkippedOutcome` requires every dropped item to carry the `protected-surface` prefix.
