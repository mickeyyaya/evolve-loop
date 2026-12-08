# Recommendation — practice-claude-code-changelog-b3aaf578-202612080621

Every quantified claim cites `assumptions-and-evidence.md`. The full line review is in [proposal.md](proposal.md).

## Options Compared

| Criterion | Option 1: no persona change, record verdict | Option 2: edit personas now | Option 3: Go check for auto mode |
|---|---|---|---|
| Persona edits (E10) | 0 | 2 or more (breaks ADR-0133 D7) | 0 |
| Baseline for D8 (E2, E3) | not needed | missing, cannot prove gain (A4) | not needed |
| Prompt bytes added | 0 | more bytes in each dispatch | 0 |
| Seat lines of 2.1.339 covered (E6) | all 15, as data | all 15, as prompt text | 5 auto mode lines |
| Live failures prevented today (E5, E6) | 0 (none live) | 0 (unmeasured) | 0 (no profile uses `auto`) |
| Cost (E2, E11) | 1 document cycle | 20 or more measured cycles | 1 Go build cycle |
| Fits ADR-0133 | yes | no | yes, low current value |

## Recommendation

**Adopt Option 1: no persona change, no prompt change, and no model-note change in this cycle.**
ADR-0133 requires one persona per change and a 10-cycle before and after baseline (E2). `evolve prompt stats` (M2) has not shipped (E3).
Each of the 15 seat lines is a CLI fix or a warning for an unused mode. One line adds a model that the notes already cover (E4, E5, E6, E7).

**Runner-up:** Option 3. It moves a check to code at zero prompt bytes, but it targets no live failure today (E5).

**Evidence that flips the choice:**
- A later release changes `claude -p` exit behavior, retry waits, or `--allowedTools` and breaks a bridge launch (A5, E4).
- A later release makes a bullet in `skills/model-notes-claude/COMPACT.md` false (E7).
- A profile adopts the `auto` permission mode (E5). Then Option 3 gets a live target.
- Milestone M2 ships and records the baseline (E3). Then M3 for `evolve-builder` can run as its own measured cycle.

**What this review cannot source:** the change in ship rate or tokens from the 2.1.339 fixes on live waves. No M2 baseline exists (E3).
