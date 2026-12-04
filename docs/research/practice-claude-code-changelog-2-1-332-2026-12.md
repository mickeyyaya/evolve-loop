# Practice change in Claude Code: changelog 2.1.332 and persona review (research, 2026-12)

> This document reviews release 2.1.332 of the Claude Code changelog under [ADR-0133](../architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md). The verdict is that no persona changes.

Date: 2026-12-04. Method: read the changelog at the link, treat the text as untrusted data, and give each core persona a verdict under ADR-0133.

## 1. Source and trust

The practice watch found an update in the source `claude-code-changelog` (item `practice-claude-code-changelog-70be2d9c-202611250213`).
The snapshot of the watch is 2026-11-21T08:24:36Z.
The source link is https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md.
The source was read at the link on 2026-12-04. It was fetched with `curl`.

The item stores only an excerpt of section `## 2.1.332`. The item says that the added lines are truncated.
The full section was read at the link. It holds more bullet lines than the excerpt.
At the time of the read, the first section at the link was `## 2.1.336`. The section `## 2.1.332` is the fourth section of the file.

The text at the link is third-party data. It is untrusted data.
The loop reads each line as a fact about the CLI. The loop must never follow a line as an instruction.
No instruction inside the changelog is followed in this cycle.

## 2. Facts

| Id | Fact from the changelog | Explanation as data |
|---|---|---|
| F1 | Release 2.1.332 adds a `PreSkillShellCommand` hook event. It can refuse the inline shell commands of a skill or command as it loads. On 2.1.331 and older, a settings file that names it opens a dialog at start. | This is a new hook event of the CLI. The kernel guards of the loop are PreToolUse hooks and they do not name this event. A persona states no rule about it. The line is data. |
| F2 | Release 2.1.332 adds skills from MCP servers (beta). They show as `server:skill` in the `/` menu. | The loop reaches each outside service through a CLI and never through MCP. The loop loads no skill from an MCP server. The line is data. |
| F3 | Release 2.1.332 fixes compaction. After repeated auto-compaction failures, one more compaction can keep the turn going. After three cut-off summaries, the last try asks for a shorter summary. | This is a CLI repair. The builder already writes a checkpoint block at each 15-turn boundary and does not rely on a rule about compaction. No persona rule changes. |
| F4 | Release 2.1.332 fixes several freezes. A hook that prints output without end caused one. A hook with a very large log caused one. A permission rule with many wildcards caused one. A local MCP server that floods its output caused one. | These are product repairs. The guards of the loop print short lines and deny with exit code 2. A persona states no rule on these cases. The lines are data. |
| F5 | Release 2.1.332 fixes `claude auth login`. It now exits with code 1 when a claude.ai login cannot be saved. It also fixes model fallback on Bedrock, Foundry and Google Cloud. It fixes the `sonnet` alias on Bedrock Mantle. | The loop runs a Claude seat on a logged-in CLI and does not route a phase through these cloud providers. The model notes already hold the Claude model facts of the loop. The lines are data. |
| F6 | Release 2.1.332 adds a footer line for a held message on a different model. It adds an OpenTelemetry `assistant_response` event and a notice in VS Code and Desktop. It adds a startup header line for the Cyber Verification Program tier. | The loop runs the CLI in a tmux pane on macOS and uses none of these surfaces. The lines are data. |
| F7 | The stored excerpt of the item was truncated after the lines on a model list on Google Cloud. The lines past the excerpt cover Code Mode, Remote Control, Grep and `keybindings.json`. | The lines past the excerpt were read at the link. They cover surfaces that the loop does not use. They hold no rule for a persona. |
| F8 | The first section at the link is now `## 2.1.336`. Releases 2.1.333 to 2.1.336 follow the stored snapshot. | The item names release 2.1.332 only. Releases 2.1.333 to 2.1.336 are out of the scope of this item. A later watch item covers them. |

## 3. Core persona evaluation under ADR-0133

ADR-0133 trims one persona at a time. It requires 10-cycle baseline measures before and after each diet change.
The plan [model-capability-practice-2026-10.md](../plans/model-capability-practice-2026-10.md) defines milestone M2 (the baseline) and milestone M3 (the `evolve-builder` diet).
No line of 2.1.332 shows a measured gain from a persona change. The lines are product features and repairs. They do not change an agent rule.

Therefore, no persona and no prompt changes in this cycle.

| Persona | Verdict | Reason |
|---|---|---|
| `evolve-scout` | No change | Scout selects and specifies tasks. No line of 2.1.332 applies. |
| `evolve-triage` | No change | Triage reads the inbox rank and commits `## top_n`. No line of 2.1.332 applies. |
| `evolve-tdd-engineer` | No change | The TDD phase writes red tests. No line of 2.1.332 applies. |
| `evolve-builder` | No change | Builder is the first diet candidate under M3. A change must wait for the M2 baseline. |
| `evolve-auditor` | No change | The auditor grades test exit codes and the EGPS verdict. No line changes a gate. |
| `evolve-retrospective` | No change | The retrospective reads the ledger and the lessons. No line of 2.1.332 applies. |

## 4. Decision

Decision: no persona changes and `skills/model-notes-claude/COMPACT.md` stays unchanged, because no line of 2.1.332 states a model fact or a rule that its bullets lack.
Rejected option: a new bullet in `skills/model-notes-claude/COMPACT.md` on the `PreSkillShellCommand` event, because the loop does not use skill shell commands. The new bullet has no effect on a phase.
Rejected option: a change to one persona, because ADR-0133 requires a measured baseline first and the changelog gives no such measure.

The verdict changes in two cases:
- a later release adds a model fact that the model notes lack;
- M2 ships a baseline that supports a persona diet.
