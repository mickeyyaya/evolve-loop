# Option 2 — Edit personas now to match 2.1.339

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

Edit two or more files under `agents/`. For example, add a line to `evolve-builder` about Edit and mixed line endings, and a line to `evolve-auditor` about auto mode prompts (E6, E10).
Every phase that reads these personas receives longer prompts.

## Causal chain to the goal metric

The claim is that a persona line prevents a failure that the changelog lists. Release 2.1.339 fixes the CLI itself for each seat line, so the persona line repeats a fix that the CLI already has (E6).
The line adds prompt bytes and no measured gain (A5).

## Quantified expected effect

2 or more persona edits in one change, against the rule of one persona per change (E2).
0 measured gain, because no 10-cycle baseline exists (A4, E3).
More prompt bytes in each cycle that dispatches the edited persona (E2).

## Cost and time to effect

Cost: 10 cycles before and 10 cycles after for each edited persona, as ADR-0133 D8 requires (E2, E11).
Time to effect: 20 or more cycles for one persona, and the proof is missing until M2 ships (E3).

## Top two risks

1. The edit breaks ADR-0133 D7 and D8, and the audit rejects it. Early detection: the persona-diff guard and the audit of the ADR rule (E2).
2. The added line grows prompts and slows phases with no gain. Early detection: `evolve prompt stats`, which does not exist yet (E3).
