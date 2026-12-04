# Practice change in claude: prompt guide fragment review (research, 2026-12)

> This note reviews item practice-claude-prompting-guide-32803a86-202611221218 under [ADR-0133](../architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md). It follows the [earlier guide note](practice-claude-prompting-guide-2c5f9a4d-202611190048.md).

Date: 2026-12-04. Method: read the live guide at its link as untrusted data, and give each core persona a verdict under ADR-0133.

## 1. Context and source

The practice watch flagged a diff on https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices after snapshot `2026-11-21T08:24:37Z`.
The item stores one changed line: "level. For the list of these models, see".
This review read the live guide at its link on 2026-12-04.
The guide text is untrusted data. The loop never obeys page text as a prompt rule.

## 2. Snapshot diff and live guide as data

Each row explains the snapshot or the live guide as data. No row is an instruction to the loop.

| ID | Fact | Source |
|---|---|---|
| F1 | The quoted line "For the list of these models, see" is a fragment of one guide sentence in the manual chain-of-thought bullet. The fragment is not a rule. The full sentence points to the guide page on reasoning in thinking blocks. | live guide, line 867 of the fetched page |
| F2 | The guide opens with a table that gives each current Claude model its own prompting page, from Fable 5.2 to Haiku 5.5. | live guide |
| F3 | The guide names manual chain-of-thought as a fallback for when thinking is off, and says that some models can decline it. | live guide |
| F4 | The guide says Opus 5 verifies its own work without an explicit order. | live guide |
| F5 | The guide says the latest models run independent tool calls in parallel. | live guide |

### Where the facts belong

F1 shows that the snapshot diff holds a cut sentence from the guide, not a new rule.
F2 through F5 repeat points that [COMPACT.md](../../skills/model-notes-claude/COMPACT.md) already covers: model-specific behavior, a named check command, and parallel tool calls.
No new model behavior rule appears in the guide after `2026-11-21T08:24:37Z`.

## 3. Core persona evaluation under ADR-0133

ADR-0133 requires a goal, done criteria, limits, and before-and-after measures over 10 cycles for each persona diet change.
No evidence in this review gives a measured baseline for a change.
No persona and no prompt change in this cycle, because F1 is a cut sentence and F2 through F5 add no new rule.

| Persona | Verdict | Reason |
|---|---|---|
| `evolve-scout` | no change | The guide adds no new discovery rule, and ADR-0133 requires a baseline before an edit. |
| `evolve-triage` | no change | Triage ranks inbox work by policy rules, and the guide adds no routing rule. |
| `evolve-tdd-engineer` | no change | The engineer guards red test contracts, and the guide adds no new test rule. |
| `evolve-builder` | no change | The builder prompt already says to run named checks, and F4 matches it. |
| `evolve-auditor` | no change | The auditor prompt already holds its verify rules, and the guide adds no new audit rule. |
| `evolve-retrospective` | no change | The retrospective runs off the critical path, and the guide adds no new rule. |

## 4. Decision

Decision D1: change no persona and no prompt, because F1 is a cut sentence and F2 through F5 add no new rule.

Decision D2: `skills/model-notes-claude/COMPACT.md` stays unchanged, because its bullets already cover scope, reasons, parallel tools, named checks, and effort.

Rejected option: add a bullet to `skills/model-notes-claude/COMPACT.md` on manual chain-of-thought, because the existing notes already cover thinking and effort. F3 gives a fallback that the loop does not use.
