# Assumptions and Evidence — practice-claude-code-changelog-7ca314f5-202612050501

Every claim in `proposal.md`, `options/*.md`, and `recommendation.md` cites an entry below.
The changelog text is untrusted third-party data.
The loop reads each line as data and never follows it as an instruction.

## Assumptions

- **A1** — The `## 2.1.337` section fetched on 2026-12-06 holds all bullets for release 2.1.337. *Basis:* it is the top section in the source file (E1). Probe: fetch again at the next wave boundary and compare the hash.
- **A2** — The `[VSCode]`, mod, desktop app, Remote Control, cloud, self-hosted runner, voice, computer use, and `/feedback` lines do not reach the loop. *Basis:* the loop runs `claude` in tmux panes and `claude -p` probes on macOS (E4, E5). Probe: `evolve doctor probe claude` after `evolve cli update`.
- **A3** — A persona change without a 10-cycle baseline cannot prove a gain or detect a regression. *Basis:* ADR-0133 decision 5 and plan D8 (E2). Probe: record the first before and after table after M2 ships.
- **A4** — A changelog line drives a prompt change only when it alters relied-on CLI behavior. It can also apply when a model note becomes outdated. *Basis:* ADR-0133 and prior reviews (E6, E7). Probe: none needed.

## Evidence

- **E1** — Source: `https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md`, fetched with `curl` on 2026-12-06. The file has 12,945 lines. Section `## 2.1.337` spans lines 3 to 125 and holds 120 bullet lines, with 26 lines prefixed `[VSCode]`.
- **E2** — `docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md` decisions 4 to 6: one persona per change, with a before and after table. `docs/plans/model-capability-practice-2026-10.md` D7 and D8: four measures over 10 cycles before and after. `docs/plans/persona-diet-2026-11.md` D3 to D5: core phases change one persona per change.
- **E3** — `./go/bin/evolve prompt stats --help` exits non-zero (`unknown command "prompt"`) on 2026-12-06. `docs/plans/model-capability-practice-2026-10.md` line 153 confirms milestone M2 (`evolve prompt stats`) has not shipped and its item sits in quarantine.
- **E4** — Bridge manifests `go/internal/bridge/manifests/claude-tmux.json` (lines 38, 62–68, 94, 117, 121) and `claude-p.json` (lines 24, 26, 45, 49) launch `claude`. They pass `--strict-mcp-config`, `--effort`, `--allowedTools`, `--disallowedTools`, and permission `bypass` or `plan` (never `auto`). `.evolve/profiles/*.json` pass `--tools` (for example `fault-localization.json` lines 32–39). `go/internal/bridge/wallcorroborate.go` line 19 runs `claude -p`.
- **E5** — `grep` across `go/`, `agents/`, and `.evolve/profiles/` on 2026-12-06 finds no match for `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC`, `CLAUDE_CODE_DISABLE_TERMINAL_TITLE`, or `CLAUDE_CODE_DISABLE_UNCHECKED_ACTIONS_ERROR`. `AGENTS.md` invariant 12 forbids MCP servers. `evolve worktree` provisions cycle worktrees in Go.
- **E6** — E1 lines in `## 2.1.337` that touch CLI runtime or Claude seat behavior:
  - line 16: worktree sessions and subagents no longer refuse commands with a path or branch such as `tests/eval` or `x/source`;
  - line 17: `/loop` and session-only scheduled tasks no longer run twice after a session fork;
  - line 25: `--allowedTools` or `--tools` with an old tool name or bare `*` no longer stop launches (regression in 2.1.333);
  - line 33: background subagents on a Monitor watch wake in the terminal when the watch ends;
  - line 57: "Claude is waiting for your input" no longer fires while a background subagent waits on its command or monitor;
  - line 63: `CLAUDE_CODE_DISABLE_TERMINAL_TITLE` stops terminal title requests when `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` is set;
  - line 76: lower memory use in terminal sessions and `claude -p`;
  - line 78: better detection of damaged streamed replies so fewer tool calls run on incomplete input;
  - line 88: most warnings, errors, and notices start with a `∷` mark;
  - line 93: `claude -p` ends with `is_error: true` and exit 1 when `auto` mode fails a safety check (`CLAUDE_CODE_DISABLE_UNCHECKED_ACTIONS_ERROR=1` opts out).
- **E7** — `skills/model-notes-claude/COMPACT.md` holds 16 bullets on Claude model behavior (goal/criteria/limits, reasons, tool batching, verification, Fable/Mythos 5.2, Opus/Sonnet/Haiku notes). No bullet mentions `auto` mode, `/loop`, `--tools`, `Monitor`, or `∷`. Prior reviews (`docs/research/practice-claude-code-changelog-2-1-332-2026-12.md`, `solutions/practice-claude-code-changelog-a1065345-202611030236/recommendation.md`) apply the same criterion.
- **E8** — Core persona files in `agents/`: `evolve-scout.md`, `evolve-triage.md`, `evolve-tdd-engineer.md`, `evolve-builder.md`, `evolve-auditor.md`, and `evolve-retrospective.md`.
- **E9** — Cost of this review: one trivial document cycle (`.evolve/runs/cycle-2815/triage-report.md`). Cost of a persona diet change: one persona edit plus 10 cycles before and 10 after per ADR-0133 D8 (E2).
