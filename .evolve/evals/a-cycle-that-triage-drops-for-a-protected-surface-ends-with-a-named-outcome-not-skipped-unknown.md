---
score_cap:
  - criterion: "a triage drop with the protected-surface reason maps to SKIPPED_PROTECTED"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestSkippedOutcome|TestSkippedProtectedIsADistinctNamedOutcome' ./internal/cyclestate"
  - criterion: "an unexplained skip still ends SKIPPED_UNKNOWN through the real cycle run"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestRunCycle_TriageDropForProtectedSurfaceEndsSkippedProtected' ./internal/core"
  - criterion: "the wave status line prints the new outcome name"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestWaveCycleText_PrintsTheProtectedOutcomeName' ./cmd/evolve"
---

# Eval: a protected-surface triage drop ends with a named outcome

> Pins the outcome mapping of a cycle whose triage dropped its only todo for a protected surface.
> The cycle ended SKIPPED_UNKNOWN, which hides a known cause (cycle 2834 inbox item).
> The eval keeps the unexplained-skip path on SKIPPED_UNKNOWN and keeps the planned no-work closeout for the new outcome.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| mapping | protected drop gives SKIPPED_PROTECTED | 6/10 | `go test -run TestSkippedOutcome ./internal/cyclestate` |
| end-to-end | RunCycle seals the named outcome, unexplained skips stay SKIPPED_UNKNOWN | 7/10 | `go test -run TestRunCycle_TriageDropForProtectedSurfaceEndsSkippedProtected ./internal/core` |
| status line | wave status prints SKIPPED_PROTECTED | 6/10 | `go test -run TestWaveCycleText_PrintsTheProtectedOutcomeName ./cmd/evolve` |
