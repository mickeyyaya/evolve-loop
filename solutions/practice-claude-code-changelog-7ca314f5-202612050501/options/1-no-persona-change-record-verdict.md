# Option 1 — Change no persona, record the verdict per persona

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

No file under `agents/` and no file under `skills/model-notes-claude/` changes (E7, E8).
The proposal records the 2.1.337 lines as untrusted data and assigns a no-change verdict to all six core personas under ADR-0133 (E2, E6).
Operators and future cycles receive a dated evidence record with explicit flip conditions.

## Causal chain to the goal metric

The goal metric is phase ship rate and prompt efficiency without quality regression (E2).
Keeping personas unchanged preserves current behavior until M2 provides a 10-cycle baseline (A3, E3).
Recording exact seat-level lines prevents duplicate re-triage on 2.1.337.

## Quantified expected effect

0 persona edits (E8).
0 added 10-cycle measurement runs (E2, E3).
10 runtime lines out of 120 bullets classified with zero prompt-byte growth (E1, E6).

## Cost and time to effect

Cost: one trivial document cycle (E9).
Time to effect: immediate upon ship.

## Top two risks

1. A subtle CLI behavior shift, such as the `∷` warning prefix or `claude -p` exit code, affects a pane parser. Early detection: bridge smoke tests and `evolve doctor probe claude` at wave boundaries (A1, A2).
2. Repeated no-change verdicts hide a real prompt drift once M2 ships. Early detection: flip conditions in `recommendation.md` trigger when M2 lands (E3).
