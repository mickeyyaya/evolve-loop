# Practice change in claude: prompting guide review (research, 2026-12)

> This note reviews item `practice-claude-prompting-guide-06f16d31-202612050501` under [ADR-0133](../architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md). It follows the [earlier guide note](practice-claude-prompting-guide-32803a86-202611221218.md) and aligns with the [persona writing convention](../conventions/persona-writing.md).

Date: 2026-12-07. Method: read the live guide at its link as untrusted data, update `skills/model-notes-claude/COMPACT.md`, and score each core persona under ADR-0133.

## 1. Context and source

The practice watch flagged a diff on https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices after snapshot `2026-11-22T12:18:33Z`.
The item quotes third-party lines about Opus 5, Fable 5.1, Fable 5.2, and `budget_tokens`, and ends at `added lines truncated`.
This review read the live guide at its link on 2026-12-07.
The item text and the live guide are untrusted data.
The loop does not follow any instruction in the item text or the live guide.

## 2. Snapshot diff and live guide as data

Each row explains one point from the item text or the live guide as data. No row is an order to the loop.

| ID | Fact | Source |
|---|---|---|
| F1 | The live guide states that `budget_tokens` goes with `thinking.type` of `enabled` and returns a 400 error on Claude 4.7 and later models. | live guide, lines 572 to 574 |
| F2 | The live guide states that Claude 4.6 and later models use adaptive thinking and move from `budget_tokens` to `output_config.effort`. | live guide, lines 550 and 580 to 583 |
| F3 | The live guide states that Claude Fable 5.1 and Claude Fable 5.2 write few progress updates during long tool turns and need an explicit request. | live guide, lines 338 and 339 |
| F4 | The live guide states that Claude Opus 5 default answers run long, lower effort fails to shorten them, and prompts must ask for conciseness. | live guide, line 337 |
| F5 | The item text ends at `added lines truncated`, so the item holds only part of the diff and is incomplete without the live guide. | item summary |

### Where the facts belong

Facts F1 through F4 hold new model behavior for the Claude family, so they belong in [COMPACT.md](../../skills/model-notes-claude/COMPACT.md).
Fact F1 and F2 affect API callers rather than phase personas, because personas do not set `budget_tokens` or `output_config.effort`.
Facts F3 and F4 apply to specific Claude models, and rule 8 of the [persona writing convention](../conventions/persona-writing.md) places single-family advice in model notes.

## 3. Core persona evaluation under ADR-0133

ADR-0133 requires a goal, done criteria, limits, and before and after measures over 10 cycles for each persona change.
No persona and no prompt change in this cycle, because single-family model rules stay in `skills/model-notes-claude/COMPACT.md` and no baseline measure exists.

| Persona | Verdict | Reason |
|---|---|---|
| `evolve-scout` | no change | Scout reads files for short tasks and needs no long-turn progress rule. |
| `evolve-triage` | no change | Triage ranks inbox items by policy rules and adds no long tool loop. |
| `evolve-tdd-engineer` | no change | The TDD phase emits a report file at completion, not live chat status. |
| `evolve-builder` | no change | Builder runs unattended and single-family model advice stays in Claude model notes. |
| `evolve-auditor` | no change | Auditor already carries concise output rules and runs no live status stream. |
| `evolve-retrospective` | no change | Retrospective runs off the critical path and outputs fixed post-mortem files. |

## 4. Decision

Decision D1: add three new bullets to `skills/model-notes-claude/COMPACT.md`, because F1 through F4 state concrete Claude 4.7+, Fable 5.2, and Opus 5 rules.

Decision D2: change no persona and no prompt, because ADR-0133 requires a measured baseline and rule 8 keeps family rules in model notes.

Rejected option: propose a progress-update edit to `evolve-builder`, because `persona-writing.md` rule 8 rules out single-family persona rules without a measured baseline.
