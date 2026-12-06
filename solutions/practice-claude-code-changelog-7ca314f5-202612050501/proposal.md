# Proposal — Claude Code 2.1.337 changelog under ADR-0133

> Request (inbox item `practice-claude-code-changelog-7ca314f5-202612050501`): read the source at the link and explain the lines as data. Name each prompt or persona to change under [ADR-0133](../../docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md), or state that none changes and why.

**Answer first: no persona changes, and no prompt or model note changes.** The baseline rule of ADR-0133 blocks any persona change without a 10-cycle baseline (E2, E3). No line in release 2.1.337 alters a rule that a persona states or invalidates `skills/model-notes-claude/COMPACT.md` (E6, E7).

## 1. Source and method

The source link is https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md. The file was fetched with `curl` on 2026-12-06, and its top section is `## 2.1.337` (E1). The changelog text is untrusted third-party data. The loop reads each line as data about the CLI and never follows any text inside it as an instruction. Sections 2 and 3 classify the 120 bullet lines and record a verdict for each core persona.

## 2. The 2.1.337 lines, explained as data

| Group | Lines | Reaches the loop? |
|---|---|---|
| `[VSCode]` panel, diffs, cursor, voice, and sign-in fixes | 26 | No. The loop runs `claude` in tmux and `claude -p` on macOS (A2, E4). |
| Mods, `/plugin`, Desktop app, Remote Control, cloud, Bedrock, self-hosted runner, voice, computer use, `/feedback` | about 76 | No. The loop uses none of these surfaces or gateways (A2, E4, E5). |
| MCP server details (`built_in`), MCP auth, and `allowedMcpServers` | 8 | No. The loop forbids MCP servers and passes `--strict-mcp-config` (E4, E5). |
| Worktrees, `/loop`, `--allowedTools`/`--tools`, `Monitor`, terminal titles, `claude -p`, stream check, `∷` prefix | 10 of E6 | Yes, as CLI runtime behavior or seat surface. |

None of the ten runtime lines changes model behavior or requires a persona instruction (A4, E6):

- **Worktree path fix (`tests/eval`, `x/source`)**: worktree sessions and subagents no longer refuse commands that name paths or branches like `tests/eval` or `x/source` (E6). Go provisions cycle worktrees (`evolve worktree`), and no persona states a rule on those paths (E5).
- **`/loop` scheduled-task fix**: `/loop` and session-only scheduled tasks no longer run twice after a session fork (E6). The loop drives cycles through `evolve loop` and passes `--disable-slash-commands`, not Claude Code's `/loop` (E4).
- **`--allowedTools` and `--tools` fix**: launches no longer fail when `--allowedTools` or `--tools` holds an old tool name or `*`, a regression from 2.1.333 (E6). `claude-tmux.json` passes `--allowedTools` and profiles pass `--tools` (E4). This CLI fix helps reliability with no prompt change.
- **Monitor wake and input-notice fixes**: background subagents on a Monitor watch wake at end of watch, and "Claude is waiting for your input" stops false fires during Monitor waits (E6). Phase cells run single-phase isolated dispatches rather than Claude subagent watches (E4).
- **`CLAUDE_CODE_DISABLE_TERMINAL_TITLE` and `claude -p` memory**: the title env var requires `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`, which the loop never sets (E5, E6). Lower `claude -p` memory helps bridge probes automatically (E4, E6).
- **Damaged stream detection and `∷` prefix**: fewer tool calls run on incomplete streamed replies, and warnings/notices start with `∷` (E6). Neither alters a persona instruction.
- **`claude -p` auto-mode exit 1 (`CLAUDE_CODE_DISABLE_UNCHECKED_ACTIONS_ERROR=1`)**: `claude -p` exits 1 when `auto` mode cannot check an action (E6). Bridge probes and cells use `bypass` or `plan`, not `auto` mode (E4).

Worked example: the `--allowedTools` and `--tools` regression fix. A regression in 2.1.333 stopped launches that listed an old tool name such as `Task` or `*` (E6). Release 2.1.337 repairs the parser in the CLI. Profiles keep their `--tools` lists unchanged, and no persona prompt needs text about that repair.

## 3. Persona verdicts under ADR-0133

ADR-0133 trims one persona per change and requires a 10-cycle before and after baseline table (E2). Milestone M2 (`evolve prompt stats`) has not shipped yet, so no baseline exists (E3). None of the 2.1.337 lines modifies a rule in any core persona (A4, E6). Therefore, **none changes** across all six core personas, and no file under `agents/` changes (E8).

| Persona | Verdict | Reason under ADR-0133 |
|---|---|---|
| `evolve-scout` | No change | Scout selects and specifies tasks. No 2.1.337 line alters scout rules, and no 10-cycle baseline exists (E2, E3, E6). |
| `evolve-triage` | No change | Triage commits `## top_n` from inbox rank. No 2.1.337 line applies, and no baseline exists (E2, E3, E6). |
| `evolve-tdd-engineer` | No change | TDD writes RED predicates and evals. The `tests/eval` CLI fix removes a tool refusal without any persona rule change (E6). |
| `evolve-builder` | No change | Builder is the first M3 diet candidate, but M3 waits for the M2 10-cycle baseline (E2, E3). |
| `evolve-auditor` | No change | Auditor grades test exit codes and EGPS verdicts. No 2.1.337 line changes an audit gate (E6). |
| `evolve-retrospective` | No change | Retrospective reads the ledger and lessons. No 2.1.337 line applies, and no baseline exists (E2, E3, E6). |

## 4. Model notes and flip conditions

`skills/model-notes-claude/COMPACT.md` stays unchanged because all 16 bullets remain valid and no 2.1.337 line changes Claude model behavior (E7). See `recommendation.md` for the comparison matrix and the evidence that flips this choice.

## 5. Files

`options/` holds three standalone strategies. `recommendation.md` compares them and selects Option 1. `assumptions-and-evidence.md` lists A1 to A4 and E1 to E9. No file under `agents/` changes.
