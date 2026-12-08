# Option 1 — Change no persona, record the verdict per persona

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

No file under `agents/` and no file under `skills/model-notes-claude/` changes (E7, E10).
The proposal records the 2.1.339 lines as untrusted data. It gives a no-change verdict to each of the six core personas under ADR-0133 (E2, E6).
Operators and future cycles receive a dated evidence record with flip conditions.

## Causal chain to the goal metric

The goal metric is phase ship rate and prompt efficiency without a quality regression (E2).
Unchanged personas keep current behavior until M2 gives a 10-cycle baseline (A4, E3).
A dated record of the 15 seat lines stops a second triage of release 2.1.339.

## Quantified expected effect

0 persona edits (E10).
0 added measurement runs (E2, E3).
15 seat lines out of 123 bullets classified, with 0 bytes added to any prompt (E1, E6).

## Cost and time to effect

Cost: one document cycle (E11).
Time to effect: immediate on ship.

## Top two risks

1. A CLI change, such as the auto mode prompts or the `claude -p` retry wait, affects a pane parser. Early detection: `evolve doctor probe claude` at wave boundaries (A1, A2).
2. Repeated no-change verdicts hide real prompt drift after M2 ships. Early detection: the flip conditions in `recommendation.md` fire when M2 lands (E3).
