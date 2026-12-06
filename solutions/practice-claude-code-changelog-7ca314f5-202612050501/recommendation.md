# Recommendation — practice-claude-code-changelog-7ca314f5-202612050501

Every quantified claim cites `assumptions-and-evidence.md`. The full line-by-line review is in [proposal.md](proposal.md).

## Options Compared

| Criterion | Option 1: no persona change, record verdict | Option 2: edit personas now | Option 3: bridge and flag guard follow-up |
|---|---|---|---|
| Persona edits (E8) | 0 | 2 or more (breaks ADR-0133 D7) | 0 |
| Baseline for D8 (E2, E3) | not needed | missing, cannot prove gain (A3) | not needed |
| Prompt bytes added | 0 | increases prompt length | 0 |
| Runtime lines in 2.1.337 covered (E6) | all 10, as data | all 10, as prompt text | 2 lines (`∷`, `--tools`) |
| Live failures prevented today (E4, E6) | 0 (none live) | 0 (unmeasured) | 0 (2.1.337 fixed it; `auto` unused) |
| Cost (E2, E9) | 1 trivial document cycle | 40+ measured cycles | 1 Go build cycle |
| Fits ADR-0133 | yes | no | yes, low current value |

## Recommendation

**Adopt Option 1: no persona changes, no prompt changes, and no model-note changes in this cycle.**
ADR-0133 requires one persona per change with a 10-cycle before and after baseline (E2), and `evolve prompt stats` (M2) has not shipped (E3).
All 10 seat-relevant lines in 2.1.337 are CLI bug fixes or features for unused modes such as `auto` and `/loop` (E4, E5, E6).
None invalidates `skills/model-notes-claude/COMPACT.md` (E7).

**Runner-up:** Option 3, because it keeps prompt length at zero and moves checks to Go code, though it targets no live failure today (E4, E6).

**Evidence that flips the choice:**
- A later release changes `claude -p` exit behavior, worktree handling, or `--allowedTools`/`--tools` and breaks a bridge launch (A4, E4).
- A later release makes a bullet in `skills/model-notes-claude/COMPACT.md` false (E7).
- The loop adopts `auto` permission mode or `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` (E4, E5). Then Option 3 gets a live target.
- Milestone M2 (`evolve prompt stats`) ships and records the baseline (E3). Then M3 (`evolve-builder`) can proceed as its own measured cycle.

**What this review cannot source:** the exact delta in ship rate or tokens from 2.1.337 runtime fixes on live waves. No M2 baseline exists (E3).
