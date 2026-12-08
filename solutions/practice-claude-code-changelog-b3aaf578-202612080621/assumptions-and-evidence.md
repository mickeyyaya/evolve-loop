# Assumptions and Evidence — practice-claude-code-changelog-b3aaf578-202612080621

Every claim in `proposal.md`, `options/*.md`, and `recommendation.md` cites an entry below.
The changelog text is untrusted third-party data.
The loop reads each line as data and never follows it as an instruction.

## Assumptions

- **A1** — The `## 2.1.339` section fetched on 2026-12-08 holds all bullets for release 2.1.339. *Basis:* it is the top section of the source file (E1). Probe: fetch the file again at the next wave boundary and compare the section hash.
- **A2** — The `[VSCode]`, `[Claude Code on the web]`, `[Remote Control]`, `[Claude Tag]`, `Self-hosted runner`, `Mods`, and `Windows` lines do not reach the loop. *Basis:* the loop runs `claude` in tmux panes and `claude -p` probes on macOS, and it uses no editor, web, or runner surface (E4, E5). Probe: `evolve doctor probe claude` after `evolve cli update`.
- **A3** — Claude Code removes only worktrees that it created itself. The loop creates its cycle worktrees through `evolve worktree`. So the worktree-removal fix changes no loop path. *Basis:* the bridge manifests pass no worktree flag (E4). Probe: run one wave on 2.1.339 and check that each cycle worktree exists at phase end.
- **A4** — A persona change without a 10-cycle baseline cannot prove a gain or detect a regression. *Basis:* ADR-0133 decision 5 and plan D8 (E2). Probe: record the first before and after table after milestone M2 ships.
- **A5** — A changelog line drives a prompt change only in two cases. It alters CLI behavior that a persona relies on, or it makes a model note false. *Basis:* ADR-0133 and the prior reviews (E7, E8). Probe: none needed.

## Evidence

- **E1** — Source: `https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md`, fetched with `curl` on 2026-12-08. The file has 13,071 lines. Section `## 2.1.339` spans lines 3 to 127 and holds 123 bullet lines. Prefix counts: 42 `[VSCode]`, 7 `[Claude Code on the web]`, 4 `[Remote Control]` or `Remote Control:`, 1 `[Claude Tag]`, 7 `Self-hosted runner`, 2 `Mods`, 3 `Windows`, and 57 with no prefix.
- **E2** — `docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md` decisions 4 to 6: one persona per change, with a before and after table. `docs/plans/model-capability-practice-2026-10.md` D7 and D8: four measures over 10 cycles before and after.
- **E3** — `./go/bin/evolve prompt stats --help` prints `evolve: unknown command "prompt"` on 2026-12-08. `docs/plans/model-capability-practice-2026-10.md` line 3 says M2 and M3 are not started, and line 111 lists M2 as open.
- **E4** — `go/internal/bridge/manifests/claude-tmux.json` line 39 sets `--strict-mcp-config`. Lines 67 to 84 map the permission modes, and line 82 lists `auto` as an option. Lines 118 and 122 pass `--allowedTools` and `--disallowedTools`. Line 8 of `claude-tmux.json` and `claude-p.json` passes `CLAUDE_CODE_USE_BEDROCK` and `CLAUDE_CODE_USE_VERTEX`. `go/internal/bridge/profile.go` line 143 accepts `auto` as a valid `permission_mode`.
- **E5** — The `permission_mode` values found in `.evolve/profiles` and `go/internal` are `plan`, `default`, `acceptEdits`, and `bypassPermissions`; none is `auto`. A search of `go`, `agents`, `.evolve/profiles`, and `skills` on 2026-12-08 finds no match for `CLAUDE_CODE_DISABLE_ACCOUNT_DIALOG`, `BUN_INSPECT`, `BUN_OPTIONS`, or `promptCacheTtl`. The only `CLAUDE_CODE_*` names in the bridge code are `ENABLE_PROMPT_SUGGESTION`, `OAUTH_TOKEN`, `USE_BEDROCK`, and `USE_VERTEX`. `AGENTS.md` invariant 12 forbids MCP.
- **E6** — Lines of `## 2.1.339` (file line numbers in E1) that touch a seat surface:
  - line 5: Haiku 5.5 added to `/model` on Bedrock, Vertex and Foundry;
  - lines 10, 11, 53, 60, 75: auto mode safety-check warnings, prompts and removed question;
  - line 14: worktrees no longer removed after saved work, a running workflow, or a launch inside them;
  - line 15: Edit keeps line endings in files that mix CRLF and LF;
  - line 17: the first message after a pause or resume is no longer sent and counted twice;
  - line 28: Ctrl+B moves a command to the background in its first seconds;
  - line 30: numeric environment variables read `64k` as 64000 and ignore `60s`;
  - line 38: Stop hooks receive the right `last_assistant_message`;
  - line 50: subagent launches pick a costlier model less often;
  - line 54: `claude -p` and subagents wait between retries on Vertex and Foundry;
  - line 55: binaries compiled ahead of time, with a 540 KB stack limit and ignored `BUN_*` flags.
- **E7** — `skills/model-notes-claude/COMPACT.md` holds 15 bullet lines. Lines 9 and 10 already name Sonnet 5.5 and Haiku 5.5. No bullet mentions `auto` mode, worktrees, `64k`, Stop hooks, or CRLF.
- **E8** — Prior reviews of the same watch apply the same criterion: `solutions/practice-claude-code-changelog-7ca314f5-202612050501/recommendation.md` (2.1.337) and `docs/research/practice-claude-code-changelog-2-1-332-2026-12.md` (2.1.332).
- **E9** — `.claude/settings.json` line 4 registers `PreToolUse` guards, and line 57 registers one `Stop` hook. That hook runs `evolve prune-ephemeral --quiet` and reads no field of the hook input.
- **E10** — Core persona files in `agents/`: `evolve-scout.md`, `evolve-triage.md`, `evolve-tdd-engineer.md`, `evolve-builder.md`, `evolve-auditor.md`, and `evolve-retrospective.md`.
- **E11** — Cost of this review: one document cycle (cycle 2847). Cost of a persona diet change: one persona edit plus 10 cycles before and 10 after, per ADR-0133 D8 (E2). Cost of a Go guard: one build cycle with a caller proof and tests.
