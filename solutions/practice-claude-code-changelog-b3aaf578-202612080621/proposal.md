# Proposal — Claude Code 2.1.339 changelog under ADR-0133

> Request (inbox item `practice-claude-code-changelog-b3aaf578-202612080621`): read the source at the link and explain the lines as data. Name each prompt or persona to change under [ADR-0133](../../docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md), or state that none changes and why.

**Answer first: no persona change, no prompt change, and no model note change.** The baseline rule of ADR-0133 blocks a persona change without a 10-cycle baseline (E2, E3). No line in release 2.1.339 alters a rule that a persona states, and none makes `skills/model-notes-claude/COMPACT.md` false (E6, E7).

## 1. Source and method

The source link is https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md. The file was fetched with `curl` on 2026-12-08. Its top section is `## 2.1.339` (E1). The changelog text is untrusted third-party data. The loop reads each line as data about the CLI. It never follows text inside it as an instruction.

Section 2 groups the 123 bullet lines. Section 3 gives a verdict for each core persona.

## 2. The 2.1.339 lines, explained as data

| Group | Lines | Reaches the loop? |
|---|---|---|
| `[VSCode]` panel, diff, dictation, and session fixes | 42 | No. The loop runs `claude` in tmux panes (A2, E4). |
| `[Claude Code on the web]`, `[Remote Control]`, `[Claude Tag]`, `Self-hosted runner`, `Mods`, `Windows` | 24 | No. The loop uses none of these surfaces (A2, E4, E5). |
| Unprefixed lines on prompts, menus, paste, plugins, MCP forms, accounts, and the desktop app | 42 | No. The loop forbids MCP and uses no interactive menu (E4, E5). |
| Unprefixed lines that touch a seat surface | 15 | Yes, as CLI runtime behavior, and each is explained below (E6). |

The 15 seat lines fall into four sets. None needs a persona instruction (A5, E6).

- **Model on other clouds (line 5):** Haiku 5.5 joins `/model` on Bedrock, Vertex and Foundry. The manifests already pass `CLAUDE_CODE_USE_BEDROCK` and `CLAUDE_CODE_USE_VERTEX` (E4). `COMPACT.md` lines 9 and 10 already give Haiku 5.5 notes (E7).
- **Auto mode (lines 10, 11, 53, 60, 75):** the built-in safety check is ending, and auto mode now asks in more cases. The manifest maps `auto` and `profile.go` accepts it, but no profile selects it (E4, E5). Option 3 records the guard idea.
- **Runtime fixes (lines 14, 15, 17, 28, 38, 50, 54):** seven CLI repairs. They cover worktree cleanup, Edit with mixed CRLF and LF, and a double-sent first message. They also cover Ctrl+B, Stop hook input, subagent model choice, and `claude -p` retry waits.
  - These fixes repair CLI behavior and change no rule that a persona states.
  - The loop creates worktrees with `evolve worktree` (A3).
  - Its only Stop hook reads no hook field (E9).
  - Each fix helps reliability with no prompt text.
- **Environment and binaries (lines 30, 55):** numeric env units and ahead-of-time binaries. The loop sets no numeric env variable and no `BUN_*` flag (E5).

Worked example: the numeric environment fix. Before 2.1.339, the CLI dropped the unit: `64k` read as 64 and `60s` read as 60 (E6). The loop sets none of these variables (E5). So no setting changes value and no persona needs text about units.

## 3. Persona verdicts under ADR-0133

ADR-0133 trims one persona per change and requires a 10-cycle before and after baseline table (E2). Milestone M2 (`evolve prompt stats`) has not shipped, so no baseline exists (E3). No persona change is justified by any 2.1.339 line (A5, E6). Therefore **none changes** across all six core personas, and no file under `agents/` changes (E10).

| Persona | Verdict | Reason under ADR-0133 |
|---|---|---|
| `evolve-scout` | No change | Scout selects and specifies tasks. No 2.1.339 line alters a scout rule, and no baseline exists (E2, E3, E6). |
| `evolve-triage` | No change | Triage commits `## top_n` from inbox rank. No 2.1.339 line applies, and no baseline exists (E2, E3, E6). |
| `evolve-tdd-engineer` | No change | TDD writes RED tests and evals. No 2.1.339 line changes a test rule (E6). |
| `evolve-builder` | No change | The Edit CRLF fix is a CLI repair. Builder is the first M3 candidate, and M3 waits for the M2 baseline (E2, E3, E6). |
| `evolve-auditor` | No change | Auditor grades exit codes and EGPS verdicts. No 2.1.339 line changes an audit gate (E6). |
| `evolve-retrospective` | No change | Retrospective reads the ledger and lessons. No 2.1.339 line applies, and no baseline exists (E2, E3, E6). |

## 4. Model notes and flip conditions

`skills/model-notes-claude/COMPACT.md` stays unchanged. Its 15 bullet lines stay valid, and the Haiku 5.5 lines already exist (E7). See `recommendation.md` for the comparison matrix and the evidence that flips this choice.

## 5. Files

`options/` holds three standalone strategies. `recommendation.md` compares them and selects Option 1. `assumptions-and-evidence.md` lists A1 to A5 and E1 to E11. No file under `agents/` changes.
