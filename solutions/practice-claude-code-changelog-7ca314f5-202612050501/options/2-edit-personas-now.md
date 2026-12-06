# Option 2 — Edit affected personas and model notes now

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

Edit `evolve-builder.md`, `evolve-tdd-engineer.md`, and `skills/model-notes-claude/COMPACT.md` to mention the `tests/eval` worktree fix, `--tools` support, and `claude -p` auto-mode exit behavior (E6, E7, E8).
Trim emphatic capitals in the same pass.

## Causal chain to the goal metric

Adding notes aims to align phase prompts with 2.1.337 CLI behavior and reduce retries.
Without an M2 baseline, any change in ship rate or tokens cannot be attributed to the edit (A3, E3).

## Quantified expected effect

Unknown effect on ship rate and tokens because M2 (`evolve prompt stats`) does not exist (E3).
Violates ADR-0133 decision 4 by changing 2 or more personas at once without a 10-cycle baseline (E2).

## Cost and time to effect

Cost: edits across 3 files plus 10 + 10 cycles per persona under ADR-0133 D8, totaling at least 40 measured cycles (E2, E9).
Time to effect: 20 or more cycles per persona to measure.

## Top two risks

1. Unmeasured prompt edits break ADR-0133 D7/D8 and degrade phase compliance without a baseline (A3, E2). Early detection: `evolve eval` and audit contract-gate blocks.
2. Adding notes for CLI bug fixes duplicates CLI behavior and adds prompt bytes with no model-level benefit (E6, E7). Early detection: token telemetry from `evolve tokens report`.
