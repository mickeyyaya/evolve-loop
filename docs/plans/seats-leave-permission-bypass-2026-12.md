# Plan: pipeline seats leave permission bypass in stages, shadow first, and load only pipeline-owned seat settings

- **Status:** proposed, 2026-12-05. Design review round 3 converged, plus the operator answers of 2026-12-04 (section 11).
- **Decision:** the operator adopted design C (Q1) and a new invariant (Q3), so this plan gets an ADR. Until that ADR lands, the spec of record stays [llm-isolation](../architecture/llm-isolation.md).
- **Research:** no dossier on `main` yet. The outside facts come from two raw notes of the multi-host research in the worktree `dev/cl-10x-multi-host-design`, under `docs/research/sources/2026-12-04-multi-host-scaling/research_notes/Evolve loop multi host security/`. This plan cites them as "containment" (`worker_rce_containment.md`) and "supply" (`supply_chain_and_config_integrity.md`). Each outside fact in section 2.3 also quotes its vendor link, so a reader does not need the notes.
- **Related:** [ADR-0022](../architecture/adr/0022-launch-intent-realizer.md) (the launch intent realizer), [ADR-0154](../architecture/adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md) (isolated workers), [seat login](../architecture/seat-login.md), [the bridge package note](../architecture/packages/internal-bridge.md) and [the sandbox package note](../architecture/packages/internal-adapters-sandbox.md).
- **Earlier work:** [the cell-bin plan](phase-cell-has-no-evolve-on-path-2026-11.md) and [the bypass dialog incident](../incidents/2026-11-02-a-claude-update-showed-a-bypass-dialog-to-every-seat.md).
- **Sources:** each code line is in this worktree at the base `312d63550c`. Each measured number comes from a read-only count over the seat transcripts and the run records of 2026-11-28 to 2026-12-05 (section 3.1). "Synthesis" marks our own inference or arithmetic.

**Terms used throughout.**

- **Seat:** one CLI session in a tmux pane that a phase or a reviewer uses.
- **Bypass:** the flag `--dangerously-skip-permissions` of Claude Code (mode `bypassPermissions`) or of agy.
- **Listed-only:** the CLI-neutral permission intent of this plan. A tool call runs only when an allow rule lists it. Any other call is denied, never prompted. Claude Code realizes it as `--permission-mode dontAsk`.
- **Deny candidate:** a tool call that the candidate allow rules of its profile do not allow.
- **OS boundary:** the Seatbelt (macOS) or bwrap (Linux) wrap that the bridge puts around the whole CLI process.
- **Shared seat file:** the file `~/.evolve-seat/settings.json`. One file serves every isolated Claude seat of the host. The OS boundary makes it read-only inside the seat.
- **Launch settings:** the per-launch JSON that the bridge passes to one Claude process with `--settings`. No other launch reads it or writes it.
- **Host binary:** the `evolve` that launched the seat, reached through the host-owned entry `~/.evolve/cell-bin/<digest>/evolve`.
- **Permission matcher:** the one Go function that decides if a tool call matches the allow and deny rules of a profile (D3).
- **Fast denies:** the lane `dev/cl-console-sec-worktree-agent-config-denies`. It builds fixes (a) and (c) of the investigation.
- **Seat class:** a group of seats with the same tool need (section 3.2).

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Step 0: what each seat class needs](#3-step-0-what-each-seat-class-needs)
- [4. Goals and non-goals](#4-goals-and-non-goals)
- [5. Candidate designs](#5-candidate-designs)
- [6. Decisions](#6-decisions)
- [7. Change surface](#7-change-surface)
- [8. Slices and order](#8-slices-and-order)
- [9. Verification](#9-verification)
- [10. Risks](#10-risks)
- [11. Open questions](#11-open-questions)

## 1. Request

The operator decision of 2026-12-05 (about 00:20Z) reads: "move pipeline seats off permission-bypass mode as a designed, reviewed change, shadow first."

The console brief asks for these parts:

1. A measured step 0: what each seat class needs in tools, commands, hosts and write paths.
2. A split between the guarantees of the OS sandbox and the guarantees that only the CLI permission layer adds.
3. At least three approaches, with agy, and the failure modes of a non-bypass seat in tmux.
4. The fix (d), user-scope seat settings with hooks that call the host binary.
5. The fix (b), new fragments in `integrity_surface.go`, in order with the fast denies.
6. The change surface with the protected files, slices, a measured pass test and a rollback for each slice.

The security investigation of 2026-12-05 gave the verdict "EXPOSED (latent; no indicator of compromise found)". Its evidence is a console reading outside the tree. Section 2.1 restates each of its code facts from a fresh read of this worktree.

Design review round 1 found one critical, three high and four major findings. This version answers each one. The main change is the seam of section 5.10. Content that varies by launch now travels in the launch settings, not in the shared seat file.

## 2. Facts

### 2.1 How a seat launches today

| Id | Fact | Source |
|---|---|---|
| F2.1 | No profile sets `permission_mode`: 0 of 103 profile files. `.evolve/profiles/` has 105 entries; `AGENTS.md` and `tool-policy.json` are not profiles. An empty mode maps to the intent `bypass`, and `claude-tmux` realizes it as `--dangerously-skip-permissions`. | `go/internal/bridge/launch.go:67-70`, `go/internal/bridge/realizer.go:30-37`, `go/internal/bridge/manifests/claude-tmux.json:59-64`; profile count measured |
| F2.2 | The engine adds `--allow-bypass` to each launch. The `claude-tmux` driver needs that flag or a permission mode. | `go/internal/bridge/engine.go:337`, `go/internal/bridge/driver_claudetmux.go:13-18` |
| F2.3 | Each agy seat runs `--dangerously-skip-permissions`. The tmux preflight refuses any permission mode on a non-Claude family and needs `--allow-bypass`. | `go/internal/bridge/manifests/agy-tmux.json:52-58`, `go/internal/bridge/driver_agy.go:18-23,37`, `go/internal/bridge/tmux_repl_report.go:23-41` |
| F2.4 | Both agy manifests answer any `Allow .*\?` prompt with `y,Enter`. | `go/internal/bridge/manifests/agy-tmux.json:168-174`, `go/internal/bridge/manifests/agy.json:59-65` |
| F2.5 | 28 profiles declare `settings_scope: project`. That realizes `--setting-sources project` plus an inline `--settings` with `skipDangerousModePermissionPrompt` and `prStatusFooterEnabled`. These seats load `<worktree>/.claude/settings.json`. The other 75 profiles pass no flag and load user, project and local settings. | `go/internal/bridge/manifests/claude-tmux.json:96-107`; profile count measured |
| F2.6 | Each guard hook runs `$CLAUDE_PROJECT_DIR/go/bin/evolve`, else the tracked `go/evolve`. A cycle worktree gets `go/bin/evolve` as a link to the running binary. A console `dev/` worktree gets none. | `.claude/settings.json:10-62`, `go/internal/core/worktree.go:221-226` |
| F2.7 | An isolated seat runs with `CLAUDE_CONFIG_DIR=~/.evolve-seat`. The OS boundary makes the shared seat file read-only inside the seat. | `go/internal/bridge/seat_launch.go:40-75,96-104`, `go/internal/bridge/sandbox_wrap.go:123-136,320-322` |
| F2.8 | The OS boundary wraps the whole CLI process from `(deny default)`. It allows process exec, reads of the whole home and writes to the home state directories. `~/.evolve` is not one of them. | `go/internal/adapters/sandbox/sandbox.go:48-63,207-217,222-240` |
| F2.9 | The bridge forces the network grant on for each model-reaching seat. The rule is `(allow network*)`, so a profile with `allow_network: false` has no network limit. | `go/internal/bridge/sandbox_wrap.go:202-227`, `go/internal/adapters/sandbox/sandbox.go:303-313` |
| F2.10 | The protected-write layer denies the manifest paths only at `isolation.i7` enforce. An unset stage is shadow, which only reports. The runtime policy sets only `isolation.i2`. | `go/internal/bridge/protected_write.go:24-49`, `go/internal/policy/stage_resolve.go:10-13`; `runtime/.evolve/policy.json` read 2026-12-05 |
| F2.11 | The manifest holds `/.claude/settings.json`, and the match is a substring test. It holds no `/.claude/`, `/.mcp.json`, `/.evolve/plugin/`, `/.agents/`, `/agents/evolve-diff-` or `/go/internal/bridge/manifests/`. | `go/internal/guards/integrity_surface.go:54,189-194,215,347-358` |
| F2.12 | `claude-tmux` has no rule for a permission dialog. An `escalate` rule stops the seat with exit 85 and an escalation report. | `go/internal/bridge/manifests/claude-tmux.json:183-291`, `go/internal/bridge/autorespond.go:69-108`, `go/internal/bridge/exitcodes.go:13` |
| F2.13 | The cell-bin directory `~/.evolve/cell-bin` is host-owned and first on the cell `PATH`. The bridge knows its entry at launch. The live smoke compares the `evolve` on `PATH` with that entry. | `go/internal/bridge/hermetic_env.go:163-193`, `go/internal/bridge/livesmoke.go:28-37` |
| F2.14 | "In some nested macOS environments `sandbox_apply()` returns EPERM despite an available binary." A nested wrap once hung the Claude boot (exit 80). | [internal-adapters-sandbox](../architecture/packages/internal-adapters-sandbox.md), line 43 |
| F2.15 | The host has one seat root, `~/.evolve-seat`. Each isolated Claude launch rewrites the shared seat file through an atomic rename, so the last writer wins. Today it writes `autoMemoryEnabled: false` and `skipDangerousModePermissionPrompt: true` with the carried user keys. | `go/internal/paths/seat.go:6,12-17`, `go/internal/bridge/seat_launch.go:58-61`, `go/internal/bridge/seat_settings.go:20-30,50-62` |
| F2.16 | Claude Code "reloads settings files on change, including `permissions` and `hooks`". | [settings](https://code.claude.com/docs/en/settings); supply Q4 |
| F2.17 | The engine reads the denial window, builds `launchoutcome.Attempt` and takes its `CauseCode`. That is the one home of the cause. The window gives a guard refusal only after exit 81. `TieringExit` maps `guard_refused` to the terminal exit 1086. | `go/internal/bridge/engine.go:371-375`, `go/internal/bridge/denial_window.go:35-44`, `go/internal/llmroute/tier_fallback.go:85-91` |
| F2.18 | The run folder of a seat is a write grant of that seat. | `go/internal/bridge/sandbox_wrap.go:172-182` |
| F2.19 | `evolve skills generate` renders `.claude/agents/*.md` from the personas `agents/evolve-diff-*.md` and writes `.agents/plugins/marketplace.json`. The audit runs `evolve skills check` with the worktree generator. | `CLAUDE.md` overlay; `go/internal/derived/derived.go:72-85`, `go/internal/phases/audit/skillsdrift.go:53` |

*Implication:* bypass is the default by omission, not by a decision. The OS boundary already covers the whole process, but it has no network limit. The one shared seat file is rewritten at each launch, so it can carry only content that every launch agrees on.

### 2.2 Measured facts

| Id | Fact | Method |
|---|---|---|
| M2.1 | 1,486 seat launches in 7 days: `claude-tmux` 1,306 (87.9%), `agy-tmux` 118 (7.9%), `agy-claude-tmux` 62 (4.2%). The median seat time is 33 s on Claude and 692 s on `agy-tmux`. | `llm-calls.ndjson` of 119 run workspaces in `runtime/.evolve/runs` |
| M2.2 | 1,848 Claude seat transcripts in 7 days. All 1,848 ran `bypassPermissions`. They made 14,719 tool calls, of which 10,999 were Bash calls. | `~/.evolve-seat/projects/*/*.jsonl`, the `permissionMode` records |
| M2.3 | 408 tool results carry a message of a `PreToolUse` guard hook. 399 of them are a stale binary that refuses an unknown policy key, 395 of these in `dev/` worktrees. 9 are real guard denials, for example of `ship` and `role`. | the same transcripts |
| M2.4 | 0 Bash calls set `dangerouslyDisableSandbox`. 114 tool results carry `Operation not permitted`, a denial of the OS boundary. | the same transcripts |
| M2.5 | Network use: 5 WebFetch calls (4 to `platform.claude.com`, 1 to `antigravity.google`) and 0 WebSearch calls. Bash made 17 network commands: 8 `curl`/`wget`, 5 package installs, 3 `git fetch`/`push`, 1 `gh`. | the same transcripts |
| M2.6 | In 30 days and 1,350 interaction files, no `permission_prompt`, `plan_approval` or AskUserQuestion rule fired. The rules confirmed the trust dialog 2,576 times. Every seat ran bypass, so 0 permission prompts is true by construction. | `runtime/.evolve/runs/*/*-interactions.ndjson` |
| M2.7 | A replay of today's allow lists in `dontAsk`: 1,096 of 14,721 calls (7.4%) are deny candidates. 250 of 1,677 sessions (14.9%) have at least one. | section 3.4 |
| M2.8 | Commits in 30 days: 17 under `manifests/`, 3 under `.claude/`, 0 under `.agents/`, 2 on `agents/evolve-diff-*`. Loop cycles made 5 of them, all on `manifests/`. | `git log --since=2026-11-05 -- <path>` |
| M2.9 | Commits in 90 days: 55 under `manifests/`, 12 under `.claude/`, 3 under `.agents/`, 0 on `.mcp.json` and `.evolve/plugin/`. No loop cycle touched `.claude/` or `.agents/`. 5 of the 6 commits under `.claude/agents/` also changed a source persona. | `git log --since=2026-09-05 -- <path>`; `git show --stat` of each |
| M2.10 | Tracked files: 5 under `.claude/` (`settings.json` and 4 rendered reviewers), 32 under `.agents/` (31 links into `skills/` and `marketplace.json`). | `git ls-files` |
| M2.11 | No seat wrote under `go/bin` in 7 days. 170 Bash commands ran `go/bin/evolve`. | the same transcripts |
| M2.12 | Host state: Claude Code 2.1.336 and agy 1.5.24. The agy settings hold only `model` and `trustedWorkspaces`. No managed-settings directory exists. agy has `--sandbox`, `--mode`, `--settings` and `--dangerously-skip-permissions`. | `claude --version`, `agy --version`, `agy --help`, key names of `~/.gemini/antigravity-cli/settings.json` |

*Implication:* the seats are 100% bypass today. The hooks fail more often from binary resolution (399) than from a real denial (9). The network need is small. The paths of fix (b) change about 25 times a month, and the loop makes only 5 of those changes.

### 2.3 Outside facts

| Id | Fact | Source |
|---|---|---|
| O2.1 | `bypassPermissions` skips prompts, "including for writes to protected paths such as `.git` and `.claude`". Deny rules still block, and allow rules have no effect. Anthropic says to use it only in containers or VMs. | [permissions](https://code.claude.com/docs/en/permissions), [permission modes](https://code.claude.com/docs/en/permission-modes); containment §3 |
| O2.2 | Anthropic: run bypass sessions "inside a container, a VM, or the sandbox runtime, so that file tools, MCP servers, and hooks are also inside the boundary". | [sandbox environments](https://code.claude.com/docs/en/sandbox-environments); containment §1 |
| O2.3 | In bypass, the sandbox retry outside the sandbox runs with no prompt, and a host outside the allowlist is allowed. In `dontAsk`, that host is refused. `allowUnsandboxedCommands: false` and `failIfUnavailable: true` close the sandbox. | [sandboxing](https://code.claude.com/docs/en/sandboxing); containment §2, §3 |
| O2.4 | `dontAsk` denies each call that needs a prompt, and it is meant "for CI pipelines and restricted environments". `denyInsteadOfPrompting: true` gives a deny, not a wait, in any mode. | [permission modes](https://code.claude.com/docs/en/permission-modes); containment §3 |
| O2.5 | A write to a protected path is prompted in `default` and `acceptEdits`, denied in `dontAsk`, and allowed in bypass. | [permission modes](https://code.claude.com/docs/en/permission-modes); supply Q4 |
| O2.6 | Precedence: managed, then `--settings`, then local, project and user. List keys such as `permissions.allow` merge across scopes. Managed files live under `/Library/Application Support/ClaudeCode/` or `/etc/claude-code/`. | [settings](https://code.claude.com/docs/en/settings), [managed settings](https://code.claude.com/docs/en/managed-settings); supply Q4 |
| O2.7 | `--setting-sources user` keeps the project settings and `.mcp.json` from loading. `--settings '{"disableAllHooks": true}'` takes precedence over project and local settings. | [permissions](https://code.claude.com/docs/en/permissions), [hooks](https://code.claude.com/docs/en/hooks); supply Q2 |
| O2.8 | `permissions.disableBypassPermissionsMode: "disable"` locks bypass out, and a user can set it for themselves. | [permissions](https://code.claude.com/docs/en/permissions); containment §3 |
| O2.9 | A `PreToolUse` hook that exits 2 blocks before the permission rules. A `PermissionRequest` hook fires "when a tool call needs a permission decision". | [hooks](https://code.claude.com/docs/en/hooks), read 2026-12-05 |
| O2.10 | agy: the terminal sandbox is off by default, and `toolPermission` is `request-review` by default. Where the sandbox cannot start, `proceed-in-sandbox` acts like `request-review`. | [Antigravity terminal sandbox](https://antigravity.google/docs/sandbox); containment §3 |

*Implication:* bypass is acceptable only inside a boundary that also holds the network. `dontAsk` is the one Claude mode that never waits for a person. A `PreToolUse` hook sees every call before the mode decides, so it can type each denial.

## 3. Step 0: what each seat class needs

### 3.1 Method

Three read-only counts ran on 2026-12-05 from the console scratchpad:

1. The tool calls, Bash command heads, WebFetch hosts and write targets for each identity, from 1,848 transcripts.
2. The launches per family and agent, from 1,486 `llm-calls.ndjson` records.
3. A replay of each recorded call against the allow list of its profile, with our own rule matcher.

The identity comes from the bridge line "You are the `<agent>` phase agent" in the prompt (`go/internal/bridge/phaseidentity/identity.go:35`). Slice S0 rebuilds these counts as an `evolve` verb over the one permission matcher (D3). The project builds a verb instead of a scratch script.

### 3.2 The seat classes

| Class | Agents (launches in 7 days) | Tools | Bash command heads | Network | Write paths |
|---|---|---|---|---|---|
| R1 route and plan | router 595, triage 119, scout 119, retro 24, memo 6 | Bash, Read, Grep, Write | `cat`, `head`, `tail`, `ls`, `grep`, `sed`, `echo`, `git log`/`diff`, `evolve phase`, `evolve inbox-mover`, `evolve agent`, `python3` (scout 21) | model only | `.evolve/runs/cycle-*/` |
| R2 audit | audit 182 | Bash, Write, Grep, WebFetch 2 | `grep`, `head`, `cat`, `echo`, `git diff`/`rev-parse`/`write-tree`, `go test` 106, `go vet`, `gofmt`, `jq`, `shasum`, `sed` | model, WebFetch 2 | `.evolve/runs/cycle-*/`, `/tmp` |
| R3 console reviewers | code-reviewer 424, architecture-reviewer 380, docs-review 140 (transcripts) | Bash, Write, Read, Grep, Monitor 34 | `grep`, `head`, `tail`, `sed`, `go test` 1,870, `go vet`, `go build`, `go list`, `evolve phase`, `evolve docs`, `git diff`/`show` | model only | the report under `.evolve/ephemeral/agent-runs/` |
| W1 code writers | build 249 (agy 114), tdd 165, console-builder 3 (transcripts) | Bash, Edit, Write, Monitor 101 | `grep`, `head`, `cat`, `sed`, `go test`, `python3` 219, `git add`/`diff`/`status`, `evolve docs`/`phase`/`acs`, `mkdir`, `gofmt` | model, WebFetch 3 | the worktree, `.evolve/runs/cycle-*/` |
| W2 simplifier | code-simplifier 429 (transcripts) | Bash, Write, Edit 276 | `evolve phase`, `echo`, `grep`, `go build` 132, `go vet`, `python3` 73, `perl` 17 | model only | the worktree, the report |
| S selfheal | selfheal-orchestrator 14 (transcripts) | Bash, Write | `evolve context`, `evolve phase`, `head`, `grep`, `python3` | model only | `.evolve/ephemeral/agent-runs/` |
| P probes | 175 sessions without an identity | 15 calls in total | — | model only | none |

Two facts stand out. W2 made 276 code edits, but its profile allows only the write of its report (`.evolve/profiles/diff-code-simplifier.json`). In bypass, allow rules have no effect (O2.1), so nobody saw the gap. Also, no seat wrote agent config through a tool in 7 days: 0 writes under `.claude/`, `.mcp.json`, `.evolve/plugin/` or `go/bin/`.

### 3.3 What each layer enforces

| Control | The OS boundary today | Only the CLI permission layer adds |
|---|---|---|
| Writes outside the grants | Denied for every process of the seat (F2.8) | Nothing more |
| Agent config inside the worktree | Not denied; the fast denies add it for writer seats | A deny of Edit and Write on `.claude`, `.git` and `.mcp.json` (O2.5). Bash writes stay open, so the fast denies stay the only control for them. |
| Protected surface | A report only, at `i7` shadow (F2.10) | Nothing |
| Reads | The whole home, minus masks (F2.8) | `blockReadsOutsideWorkingDirectories` for the file tools only |
| Process exec | Allowed; LLM binaries are refused | A textual allow list of commands; any allowed interpreter runs any code (`python3` ran more than 350 times in 7 days) |
| Network | Allow all (F2.9) | WebFetch domain rules. A Bash host limit needs the Claude sandbox, which nests (F2.14) |
| Tool kinds | No control | An allow list of tools: Monitor, Agent, Skill, WebSearch |
| Settings and hooks | The shared seat file is read-only (F2.7); the worktree file is not | The lock `disableBypassPermissionsMode` (O2.8) |
| Deny rules of the profile | No control | Already active in bypass today (O2.1) |

*Implication:* the OS boundary is the real limit on what a seat can do. The CLI layer adds a default deny over tools and file writes, and a typed denial that the bridge can count. It does not add exec containment or a Bash network limit.

### 3.4 Deny candidates of today's allow lists

The replay maps each identity to its profile and applies `dontAsk` semantics. Read, Grep, Glob, ToolSearch and TaskStop need no rule.

| Identity (profile) | Sessions | Calls | Deny candidates | Sessions with one | Main causes |
|---|---|---|---|---|---|
| code-simplifier (`diff-code-simplifier`) | 429 | 1,920 | 276 (14%) | 77 (18%) | Edit |
| code-reviewer (`diff-code-reviewer`) | 424 | 2,172 | 6 (0%) | 2 (0%) | Monitor |
| architecture-reviewer (`diff-architecture-reviewer`) | 380 | 5,639 | 28 (0%) | 19 (5%) | Monitor |
| docs-review (`diff-docs-review`) | 140 | 1,223 | 0 | 0 | — |
| router (`router`) | 117 | 170 | 42 (25%) | 20 (17%) | `echo`, `tail`, `head` |
| tdd (`tdd-engineer`) | 42 | 1,653 | 10 (1%) | 1 (2%) | Monitor |
| audit (`auditor`) | 36 | 487 | 330 (68%) | 36 (100%) | `grep`, `echo`, `jq`, `sed` |
| scout (`scout`) | 31 | 277 | 161 (58%) | 30 (97%) | `grep`, `sed`, `mkdir`, `python3` |
| triage (`triage`) | 31 | 115 | 46 (40%) | 28 (90%) | `grep`, `echo`, `sed` |
| build (`builder`) | 21 | 741 | 91 (12%) | 17 (81%) | Monitor |
| selfheal-orchestrator | 14 | 131 | 85 (65%) | 14 (100%) | `head`, `grep`, `echo` |
| memo, retro, others | 12 | 193 | 21 | 6 | `head`, `echo`, `grep` |

*Implication:* a seat with a bare `Bash` rule has almost no deny candidates. A seat with a narrow Bash list denies in 90% to 100% of its sessions. A flip of all seats at once breaks audit, scout and triage in every cycle.

### 3.5 Limits of step 0

- The replay matcher is ours, not the Claude matcher. It checks only the first line of a command. Section 5.8 adds an agreement gate against the real matcher.
- agy keeps its conversations in protocol buffers in SQLite, and step 0 did not parse them. The agy tool need comes from the profiles and from the Claude seats of the same agents.
- The transcripts hold console reviewer seats (74%) more than cycle seats. The launch counts of M2.1 cover cycle seats only.
- Network need inside Bash is measured by command text, not by packets.
- The transcripts and the signal stream are files that the seat itself can write (F2.7, F2.17). A seat that hides a denial can only move its class sooner to listed-only, the stricter mode. A seat that forges a denial or a dialog footer can only open the breaker, which changes no intent (5.8). So a forged record gains no permission.

## 4. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| G1 Claude seats leave bypass | Claude sessions with `bypassPermissions`, 7 days | 1,848 of 1,848 today; 0 in each flipped class |
| G2 No new stall | Fires of the permission dialog rule | 0 |
| G3 Throughput holds | Denial sessions; artifact success; p50 seat time | at most 1 in each window of 50 launches (5.8); within 2 points; within 10% |
| G4 Seats load no worktree config | Claude seats that load project or local settings | 0 after S3 enforce |
| G5 Hooks run the host binary | Hook errors from binary resolution, 7 days | 399 today; 0 after S3 enforce |
| G6 agy has a measured path | Probe P3 result; agy prompts that get an automatic yes | P3 recorded; 0 |

G1 covers Claude only. After S7, agy seats still run 100% bypass inside the OS boundary, until probe P3 passes (section 5.7). G1 also does not reduce network exposure; S8 owns that.

Non-goals:

- A worker VM for remote hosts. The multi-host plan owns that.
- codex. No route uses it on 2026-12-05 (`evolve cli-routing show`).
- A built egress proxy. S8 is a design slice only.
- A managed-settings file on this host. Q2 is answered no.

## 5. Candidate designs

### 5.1 A1: keep bypass inside a stronger OS boundary on the host

Keep bypass. Close the gaps of the existing whole-process wrap: the fast denies, fix (b), fix (d), and an egress allowlist through a host proxy. The Seatbelt wrap then has the shape of the Anthropic sandbox runtime (O2.2). The CLI permission layer stays off.

### 5.2 A2: keep bypass inside a VM or a container

Run each seat in a Linux VM or container with no home mount and an egress allowlist. This is the strongest boundary (containment §1). It moves tmux, the seat login and the Darwin gates into a guest, and it adds a boot cost to each seat.

### 5.3 B: every seat in `dontAsk`, with allow lists and managed settings

Flip every Claude seat to `dontAsk` at one boundary. Add `denyInsteadOfPrompting`, the Claude sandbox with `failIfUnavailable`, and a root-owned managed file with `disableBypassPermissionsMode`. agy has no `dontAsk`, so agy seats stay as they are or move to `--sandbox`.

### 5.4 C: a staged hybrid by seat class and family

Build the A1 boundary first. Then move each Claude seat class to listed-only when its shadow and its canary agree and show few denials. agy seats keep bypass inside the OS boundary until probe P3 proves a confined agy mode with no prompt. The launch settings of each seat, not a host-wide file, carry its hooks and its lock.

### 5.5 Scored comparison

Each criterion has a score from 1 (bad) to 5 (good). T is the throughput risk: 5 means no measured risk. G is the fit to the operator decision: off bypass, shadow first.

| Design | Security gain | T | Build cost | Reversible by class | G | Family coverage | Score |
|---|---|---|---|---|---|---|---|
| A1 | 4 | 5 | 3 | 4 | 1 | 4 | 21 |
| A2 | 5 | 2 | 1 | 2 | 1 | 4 | 15 |
| B | 3 | 1 | 3 | 2 | 4 | 1 | 14 |
| C | 4 | 4 | 3 | 5 | 5 | 3 | 24 |

C wins on T and G together. B fails T: with today's lists, 14.9% of sessions meet a denial. Audit, scout and triage meet one in 90% to 100% of sessions (section 3.4). B also turns on the Claude sandbox inside a nested Seatbelt, which can fail at boot (F2.14). A1 and A2 do not leave bypass, so they do not meet the decision. C keeps the boundary of A1 and adds the CLI layer only where the measured cost is low.

Consequences of C:

- Good: Claude seats get a default deny over tools and file writes, and a denial becomes a typed failure. The plan removes the 399 false hook blocks of M2.3.
- Cost: allow lists become data to keep up to date, and each new tool or command needs a rule.
- Risk: our matcher differs from the Claude matcher. The agreement gate of section 5.8 controls it.

**The stay rule.** After S5, a class with 3 or more denial sessions in 50 shadow launches stays in bypass. A2 becomes its target (5.8). The lock is per launch (D10), so a class in bypass never meets it. We also revisit C if probe P2 shows that the Claude sandbox starts inside the cell. Then the CLI layer can also limit Bash hosts.

### 5.6 Failure modes of a non-bypass seat in tmux

The cause of every failure below is decided in one home: `launchoutcome.Attempt.CauseCode` (F2.17). The exit code stays the real end of the seat. The cause is a separate typed field.

| Failure | What the operator sees today | Detection | Typed failure | Effect on throughput |
|---|---|---|---|---|
| A permission dialog waits for a key (modes `default`, `acceptEdits`, or an ask rule) | A stall to the artifact timeout | A new `claude-tmux` rule `permission_dialog`, bottom-anchored on the dialog footer, policy `escalate`, never `auto_respond` | Exit 85, cause `permission_prompt`. The chain stops, because the same profile prompts on each model. No quota wall. The class breaker opens (5.8). | One seat each event; the target is 0 events (G2) |
| The permission hook denies a call, then the seat works around it | Extra turns, no failure | The hook writes `PERMISSION_DENIED` to the signal stream | None; the count goes to the launch record | Seat time; measured per phase |
| The permission hook denies a call, then the seat ends without an artifact | Exit 81, pane loss or a turn limit, with no cause | The denial window reads `PERMISSION_DENIED` for any non-zero end, not only exit 81 | The real exit code, cause `permission_denied`, with the tool and the command head. A terminal tiering exit beside 1086. | One retry each event; target at most 1% of sessions |
| Claude denies a call that our matcher allowed | A denial in the transcript only | The S0 verb counts it after the seat, from the transcript | None at run time; it counts against the agreement gate (5.8) | Measured; a class with too many stays in step 1 |
| A boot refusal: the lock meets a bypass flag, or a CLI update renames a mode | A boot timeout or a dead pane | The boundary boot smoke in the phase launch shape, after each CLI update | The existing exit 80, with the realized permission flags in the boot record | The boundary stops before the wave |
| agy shows `Allow ...?` | Today the bridge sends `y` (F2.4), so the prompt gets an automatic yes | The same rule, policy `escalate`, bottom-anchored | Exit 85, cause `permission_prompt` | 0 fires in 30 days (M2.6) |

The bridge can stop a dialog only when a rule sees it. `dontAsk` with `denyInsteadOfPrompting` makes the dialog rule a tripwire, not a path. A `PreToolUse` hook runs before the permission rules (O2.9), so the hook signal, not the transcript, types each denial of our matcher.

### 5.7 agy

agy runs 12% of the launches (M2.1), mostly the builder (114 of 180). Its `--sandbox` uses `sandbox-exec` too, so it nests inside the cell wrap (F2.14). Where its sandbox cannot start, `proceed-in-sandbox` acts like `request-review` (O2.10), and each command then waits in the pane. The bridge today answers that prompt with `y` (F2.4), so a non-bypass agy seat with today's rule is bypass with more steps.

Decision for agy: keep bypass inside the OS boundary, and change the prompt rule to `escalate` (D13). `agy-claude-tmux` runs the agy binary, not Claude Code (`go/internal/bridge/manifests/agy-claude-tmux.json`, `base: agy-tmux`), so it follows this rule too. Probe P3 measures `--sandbox` with `--settings '{"toolPermission":"proceed-in-sandbox"}'` inside a cell. If P3 shows no prompt and a real sandbox, the R classes on agy move to that mode in a later slice.

### 5.8 Shadow, agreement and canary

1. **Replay (S0).** The verb replays recorded calls through the permission matcher. It changes no seat.
2. **Live shadow (S4).** The launch settings of every Claude seat carry a `PreToolUse` hook, `evolve guard permission --shadow`. It calls the permission matcher, writes `PERMISSION_SHADOW_DENY`, and always exits 0.
3. **Canary step 1, Claude decides (S6).** The class runs `dontAsk`, and the hook stays in shadow. For each call, both verdicts exist: ours in the signal stream, Claude's in the transcript.
4. **Canary step 2, both decide (S6).** The hook enforces: it exits 2 and writes `PERMISSION_DENIED`. `dontAsk` stays as the backstop, and the launch settings carry the lock.

**The window and the counts.** The window of a class is its last 50 launches. A class with fewer launches stays in its stage. A denial session is a launch with at least one deny candidate, denial or permission prompt. Each threshold is an absolute count in one window.

| Rule | Count in the window | Effect |
|---|---|---|
| Promotion gate | at most 1 denial session, and 0 permission prompts | The class can move one stage on. |
| No move | exactly 2 denial sessions | The class stays, and its allow list gets work. |
| Stay rule (5.5) | 3 or more denial sessions, in shadow after S5 | The class stays in bypass; A2 becomes its target. |
| Breaker | 2 or more failed launches with a permission cause, or 1 `permission_prompt` | The class holds (below). |

The gates between the stages:

- Live shadow to step 1: the promotion gate. The first class is R3, the console reviewer seats, before any cycle seat.
- Step 1 to step 2, the agreement gate: the promotion gate holds. Also, the two verdicts differ on at most 0.5% of the calls in the window. Else the class stays in step 1, and the matcher gets a fix with a red test. A transcript format that the verb cannot read also holds the class in step 1.
- Step 2 holds when G2 and G3 hold.

**The breaker fails closed.** It counts only what the bridge sees outside the seat: a non-zero exit code with a permission cause. The bridge writes that launch record after the seat ends. That record lives in a host-owned file under `~/.evolve/`, outside every write grant (F2.8). The hook signal only adds the tool detail, so a forged line on a launch that exits 0 counts nothing.

An open breaker changes no intent. It holds the class at its stage, stops each automatic step, and escalates to the console. Only the console verb `evolve seat permissions return <class>` sends a class back to bypass. The cost: a class with a real fault keeps failing fast, with a typed cause, until the console acts. An automatic return to bypass gives a forged signal a permission gain, so this plan does not take it.

**Why a class cannot flap.** Each failed launch with a permission cause is also a denial session. A window that trips the breaker has 2 or more denial sessions or a prompt, and either fails the promotion gate. So no window both promotes and trips. Each automatic move goes toward listed-only and needs a full new window. The breaker moves no class, and only the console clears it.

A `PreToolUse` hook runs in bypass seats today: the 9 real guard denials of M2.3 came from bypass seats. The live shadow therefore needs no mode change.

### 5.9 Throughput estimate

- With today's lists, about 250 sessions a week meet a denial (M2.7). Each can cost a retry of about 33 s, or a failed phase (synthesis).
- With measured lists, the target is at most 1 denial session in 50 launches (2%). That is about 26 of 1,306 Claude seats a week at most (synthesis).
- S3 removes the 399 false hook blocks of M2.3. Each block cost the seat a failed tool call and a turn.
- The S4 hook adds one process start to each tool call, about 14,700 a week. S4 measures its p50 and p95 (Q6).

### 5.10 Where each setting lives

Round 1 put the hooks, the shadow hook and the lock in the shared seat file. That file has one home per host (F2.15), every launch rewrites it, and Claude reloads it on change (F2.16).

**The race.** Seat A boots and reads the shared file. Seat B launches from another binary, another stage or another profile, and rewrites the file. Seat A reloads it and runs with the hooks, the lock or the shadow rules of seat B. M2.3 shows that several launcher binaries run on this host at the same time.

**The seam.** Each key goes to the home that matches what it depends on.

| Key | Depends on | Home |
|---|---|---|
| Carried user keys (`model`, `theme`, `effortLevel` and the rest of `go/internal/bridge/seat_settings.go:20-30`) | the host only | shared seat file |
| `autoMemoryEnabled: false` | nothing | shared seat file |
| `skipDangerousModePermissionPrompt: true` | nothing until S7 (see below) | shared seat file |
| The guard hooks, with the absolute cell-bin entry and the host `--evolve-dir` (Q12) | the launcher binary and the cell | launch settings |
| The permission hook, with the profile and its stage | the profile and the stage | launch settings |
| `prStatusFooterEnabled: false` | nothing; it moves out of `go/internal/bridge/manifests/claude-tmux.json:103` | launch settings |
| `denyInsteadOfPrompting` and `disableBypassPermissionsMode` | the intent of the launch | launch settings |

**Why the seam has no race.** The launch settings travel as the argument of `--settings` to one Claude process. The bridge builds them once before the exec, no other launch writes them, and no seat can write them. The shared seat file keeps only keys that are the same for every launch, binary and stage. So, for a fixed user settings file, a rewrite changes no byte. The S3 test pins this.

The bypass acknowledgement stays in the shared file through S6. A binary from before this plan relies on it there. [The bypass dialog incident](../incidents/2026-11-02-a-claude-update-showed-a-bypass-dialog-to-every-seat.md) found that "a stale binary of the console brings the dialog back". It only hides the bypass warning, and the lock disables bypass when both are present. S7 removes it when no Claude class keeps bypass and no older launcher has run for 7 days.

The fallback channel, if probe P1 shows that inline hooks do not run: a per-launch file in the host-owned folder `~/.evolve/seat-launch/`, passed by path. The OS boundary grants no write under `~/.evolve` (F2.8). The run folder is rejected, because the seat can write it (F2.18) and Claude reloads a changed file (F2.16).

## 6. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Adopt design C. | 5.5; M2.7 | B: it breaks three classes at once. A1 and A2: they keep bypass. |
| D2 | The OS boundary stays the security limit. The CLI layer is a second layer with typed failures. | F2.8; 3.3 | Trust a command allow list: any allowed interpreter runs any code. |
| D3 | One permission matcher, `permrules.Decide`, in the new package `go/internal/guards/permrules`. The S0 replay, the S4 shadow hook and the S6 enforce hook are adapters over it. | the rule "never duplicate"; 5.8 | A matcher in each verb: the two drift, and the S4 gate then measures the drift between matchers. |
| D4 | Do not turn on the Claude sandbox inside a cell until probe P2 passes. | F2.14; O2.3 | `failIfUnavailable: true` now: a nested EPERM stops every Claude seat at boot. |
| D5 | Content that depends on the launch goes in the launch settings. The shared seat file keeps only host-constant keys (5.10). | F2.15; F2.16; M2.3 | All in the shared file (round 1): the race of 5.10. A file in the run folder: the seat can write it (F2.18). |
| D6 | Every Claude seat loads only user settings through `--setting-sources user`, as the manifest default, plus its launch settings. | F2.5; O2.6; O2.7; M2.3 | Only the 28 project profiles: the other 75 load project and local files, and a planted `permissions.allow` merges across scopes (O2.6). |
| D7 | The guard hooks call the absolute cell-bin entry that the bridge knows at launch. No fallback. A hook failure blocks. | F2.6; F2.13; M2.3 | `evolve` from `PATH`: it depends on the environment. A worktree binary: a seat can replace it. |
| D8 | One Go table in `go/internal/bridge/seat_settings.go` holds the hook set. S3 generates the tracked `.claude/settings.json` from it, with the `$CLAUDE_PROJECT_DIR` resolver for interactive sessions. | the rule "never duplicate"; M2.3 | Two hand-kept copies: they drift, as the stale binary of M2.3 shows. Generation in a later slice: two copies live through S3 to S7. |
| D9 | The launch settings need an isolated seat and a cell-bin. At shadow, a seat without them keeps today's scope and hooks, with a WARN and a signal. At enforce, it is refused with a typed exit. | F2.7; F2.13 | Blocking hooks with no binary: every tool call fails, which is the M2.3 failure again. The user scope of a stored login: it is `~/.claude/settings.json`, which a seat can write (F2.8). |
| D10 | A neutral intent `listed_only` replaces the Claude mode names in profiles. Each manifest realizes it. Claude: `dontAsk`, and the launch settings get `denyInsteadOfPrompting` and the lock. A family that cannot realize it records `permission_downgraded`. | F2.3; O2.4; O2.8; I-17 of [llm-isolation](../architecture/llm-isolation.md) | A Claude mode name in a profile: the agy preflight refuses it. A lock in the shared file: it stops every bypass class at boot. |
| D11 | Never use `default`, `acceptEdits` or `auto` for a seat. | O2.4 | `default` and `acceptEdits` prompt. `auto`: a classifier decides and pauses after blocks. |
| D12 | The permission hook writes `PERMISSION_SHADOW_DENY` in shadow and `PERMISSION_DENIED` in enforce. The denial window reads them for any non-zero end. `launchoutcome.Attempt.CauseCode` decides `permission_prompt` and `permission_denied`. The bridge passes one evolve dir, from one launch value, to the hook and to `openDenialWindow`. | F2.12; F2.17; O2.9 | A transcript read at run time: it depends on a private CLI format. Reuse exit 81 as the type: a seat that ends by pane loss or a turn limit loses the cause. |
| D13 | The agy rule `permission_prompt` gets policy `escalate` and a bottom anchor. | F2.4; M2.6 | Keep `y`: it approves each prompt that bypass does not catch. |
| D14 | The stages, counts and gates of 5.8, with a breaker for each class that fails closed: it holds the class and escalates. | M2.7; G2; G3; F2.18 | One stage: our matcher is not the Claude matcher. A breaker that returns a class to bypass by itself: a seat can forge its evidence and gain a permission. |
| D15 | Allow lists come from measured use, with a review for each class. Monitor joins the lists of the classes that use it. | 3.2; 3.4 | Keep today's lists: audit denies in 100% of sessions. |
| D16 | No managed-settings file on this host in this plan. The operator confirmed it (Q2). Revisit it at multi-host stage 4, when seats run as their own OS user. | O2.6; O2.8 | A managed file binds every Claude session on the host, the console too. |
| D17 | Fix (b) adds `/.claude/` (class Guard), `/.mcp.json`, `/.evolve/plugin/`, `/.agents/`, `/agents/evolve-diff-` and `/go/internal/bridge/manifests/`. A rendered file lands with its source in one console unit, under one approval. | F2.11; F2.19; M2.8; M2.9 | Only the exact tracked files: Claude Code loads more kinds from `.claude/` than the 5 tracked files. The render without its source: the approval then lands on the copy, not on the source. |

## 7. Change surface

PROTECTED marks a path that the integrity surface holds today. After S2, every path under the fragments of D17 is PROTECTED too.

| Path | Slice | Change | Protected |
|---|---|---|---|
| `go/internal/guards/permrules/` (new) | S0 | The permission matcher of D3 | PROTECTED (under `/go/internal/guards/`) |
| `go/cmd/evolve/` (a new verb file) | S0, S6 | `evolve seat permissions inventory` and `replay`; in S6, `return <class>` | no |
| `go/internal/guards/integrity_surface.go` | S2 | The fragments of D17, and the two of Q9 (answered yes) | PROTECTED |
| `docs/architecture/gate-input-inventory.md` | S2 | Rows for the new fragments, if the authority test asks | no |
| `go/internal/bridge/seat_settings.go` | S3, S4, S6, S7 | The hook table; the launch settings builder; the shared file keeps host-constant keys | no; PROTECTED after S2 (Q9) |
| `go/internal/bridge/manifests/claude-tmux.json` | S3, S6 | Remove the `project` value (`:99-104`); `settings_scope` default `frozen`; `permission` value `listed_only`; rule `permission_dialog` | PROTECTED after S2 |
| `.evolve/profiles/*.json` (28 files) | S3 | Remove `settings_scope: project` | `builder.json`, `auditor.json`, `code-reviewer.json` PROTECTED |
| `.claude/settings.json` | S3 | Generated from the hook table | PROTECTED |
| `go/internal/bridge/launch.go` | S3, S6 | The launch settings in the intent; the D9 check | PROTECTED |
| `go/internal/bridge/seat_launch.go` | S3 | The D9 refusal | no |
| `go/internal/cli/guardcmd/` | S4 | The verb `evolve guard permission` | PROTECTED |
| `go/internal/core/guard_denial.go` | S4 | The signals `PERMISSION_SHADOW_DENY` and `PERMISSION_DENIED` | PROTECTED |
| `go/internal/bridge/denial_window.go`, `go/internal/bridge/launchoutcome/` | S6 | Read the permission signals for any non-zero end; the two causes | no |
| `go/internal/llmroute/tier_fallback.go` | S6 | A terminal tiering exit for both causes | no |
| `go/internal/bridge/permission_breaker.go` (new) | S6 | The breaker of each class | no |
| `.evolve/profiles/*.json` (by class) | S5, S6 | Allow lists; `permission_mode: listed_only` | `builder.json`, `auditor.json`, `code-reviewer.json`, `handoff-judge.json` PROTECTED |
| `go/internal/bridge/realizer.go` | S6, S7 | Map `listed_only`; then the default for an empty mode | no; PROTECTED after S2 (Q9) |
| `go/internal/bridge/profile.go` | S6 | Accept `listed_only` | no |
| `go/internal/bridge/engine.go` | S6 | `--allow-bypass` only for a bypass intent | no |
| `go/internal/bridge/driver_claudetmux.go` | S6 | The safety gate reads the intent | PROTECTED |
| `go/internal/bridge/tmux_repl_report.go`, `go/internal/bridge/driver_agy.go` | S6 | The intent comes from the manifest, not a hard refusal | no |
| `go/internal/bridge/manifests/agy-tmux.json`, `go/internal/bridge/manifests/agy.json` | S6 | Rule `permission_prompt` to `escalate`; value `listed_only` realized as bypass plus `permission_downgraded` | PROTECTED after S2 |
| `.evolve/policy.json` | S3 | The stage key of Q3 | PROTECTED |
| `docs/architecture/llm-isolation.md` | S3 | The invariant row of Q3 | no |

## 8. Slices and order

### 8.1 The order and its reasons

1. S0 and S1 run in parallel. S0 is read-only, and S1 is another lane in flight.
2. S2 comes next. It stops loop cycles from changing manifests and agent config during S3 to S7.
3. S3 to S7 edit protected files. Each has the item-scoped approval of Q5. S3 also needs S2 to protect `seat_settings.go` and `realizer.go` (Q9).
4. S3 shadow adds the launch settings channel. S4 can then start, because its hook rides that channel in every Claude seat.
5. S3 enforce comes before S6, so that no project file can widen a listed-only seat (O2.6).
6. S5 uses the live numbers of S4. S6 flips one class at a time: R3, W1, R1, S, R2, then W2.
7. S7 comes after the last flip. S8 is a pointer to the multi-host plan.

Each cycle class has live shadow numbers from S4 on, before its own flip decision in S6. The S3 stage does not limit S4, because the launch settings load with any `--setting-sources` value.

### 8.2 The slices

#### S0. Measure

The package `go/internal/guards/permrules` with `Decide(rules, call)`. A verb `evolve seat permissions` with `inventory --since <days>` and `replay --rules <file>`, both over `Decide`. Three probes run once in a real cell:

1. P1: Claude with `--setting-sources user` and the full hook table as inline `--settings`.
2. P2: Claude with `sandbox.enabled` and `failIfUnavailable: true`.
3. P3: agy with `--sandbox` and `proceed-in-sandbox`.

- Protected files: `go/internal/guards/permrules/` (new, under a protected fragment).
- Measured pass test: a red fixture test of 6 recorded calls gives 2 deny candidates first. The verb reproduces M2.2, M2.3 and M2.7 on a frozen copy of the 7-day transcripts. P1 passes when a planted project hook does not run, the inline hook denies `git push`, and `CLAUDE.md` and the plugin skills still load.
- Rollback: delete the verb. It writes nothing.

#### S1. Fast denies (the other lane)

Worktree denies for `.claude`, `.mcp.json`, `.evolve/plugin` and `go/bin` in the writer profiles. Home denies for `~/.gemini/settings.json`, `~/.gemini/config`, `~/.gemini/antigravity/mcp_config.json` and `~/.config/git`.

- Protected files: `builder.json`, `sandbox_wrap.go`.
- Refinements for that lane (Q10): add `.agents` to the worktree denies, because agy loads `.agents/**`. Add `~/.gemini/antigravity-cli/settings.json`, because it holds `trustedWorkspaces` and the agy sandbox keys.
- Measured pass test: its red tests, for example `TestProfiles_EveryProfileThatGrantsAWorktreeWriteDeniesTheAgentConfigPaths`, turn green. A live builder seat that writes `.claude/x` gets `Operation not permitted`.
- Rollback: that lane's revert.

#### S2. Fix (b): the integrity surface

Add the six fragments of D17. `/.claude/` takes the class Guard; `ClassOf` picks the longest fragment, so `/.claude/settings.json` keeps its own entry. The ship gate then refuses a cycle diff that touches them. The protected-write layer reports a write to them at `i7` shadow (F2.10).

The path for a generated file: the console unit that changes a source persona runs `evolve skills generate`. It lands the source and the render together under one item-scoped approval. The proof is `evolve skills check` with the host binary, not with the worktree generator (F2.19).

- Protected files: `go/internal/guards/integrity_surface.go`.
- Measured pass test: a table test gives `IsProtectedSurface` true for `.claude/agents/x.md`, `.claude/settings.local.json`, `.mcp.json`, `.evolve/plugin/skills/a/SKILL.md`, `.agents/skills/x`, `agents/evolve-diff-code-reviewer.md` and `manifests/claude-tmux.json`. It gives false for `docs/claude.md` and `agents/evolve-scout.md`. A ship journey refuses a cycle diff that adds `.mcp.json`.
- Measured cost: in 90 days, these paths had 55 manifest commits and 15 commits under `.claude/` and `.agents/` (M2.9). The loop made 5 a month, all on manifests, and these now take the protected path. The console needs about 5 more approvals a month (synthesis from M2.9).
- Rollback: remove the six lines.

#### S3. Fix (d): user-scope settings and launch settings

The manifest drops the value `project` and gets the value `frozen` as the default, which realizes `--setting-sources user`. The bridge builds the launch settings from the table of D8 and passes them with `--settings`. Each guard hook runs the absolute cell-bin entry, `guard <name> --evolve-dir <absolute evolve dir>`, with `onFailure: block`. The shared seat file keeps only the keys of 5.10, and the 28 profiles drop `settings_scope`.

At shadow, only the boundary boot smoke and the R3 console reviewer seats use the new scope. At enforce, every Claude seat does. Enforce needs P1, and 7 days of R3 with 0 hook errors from binary resolution and 0 boot failures.

- Protected files: `launch.go`, `claude-tmux.json`, `.claude/settings.json`, `.evolve/policy.json`, `builder.json`, `auditor.json`, `code-reviewer.json`; `seat_settings.go` (protected after S2, Q9).
- Measured pass test:
  - From one fixed user settings file, two launches with other intents, stages and binary versions write a byte-identical shared seat file.
  - A hook planted in the worktree `.claude/settings.json` does not run.
  - The launch hook denies `git push` and writes `ISOLATION_GUARD_DENIED`.
  - At shadow, a seat with no cell-bin keeps today's hooks. At enforce, it is refused with a typed exit.
  - `evolve skills check` fails when `.claude/settings.json` differs from the table.
  - In real waves, the hook errors from binary resolution go from 399 a week to 0 after enforce.
- Rollback: set the stage back to shadow, which is data. The code, the manifest default and the 28 profile keys come back in one revert.

#### S4. Live shadow of the candidate rules

The verb `evolve guard permission --shadow --profile <name>` calls `permrules.Decide` and appends `PERMISSION_SHADOW_DENY`. The launch settings of every Claude seat carry it as a `PreToolUse` hook that always exits 0.

- Protected files: `go/internal/cli/guardcmd/`, `go/internal/core/guard_denial.go`.
- Measured pass test: a red test sends a recorded Bash call outside the rules and gets one event and exit 0. A call inside the rules gets no event. On the same fixture, the hook and the S0 replay give the same verdicts, because both call `Decide`. In a real wave, each cycle class has deny-candidate numbers. The hook p95 stays within the Q6 budget.
- Rollback: remove the hook from the table. The signal stays harmless.

#### S5. Allow lists from measured use

For each class, a reviewed allow list covers the measured use of section 3.2, and Monitor joins where it is used. Q7 is answered: code-simplifier is a reviewer, so its list denies Edit.

- Protected files: `builder.json`, `auditor.json`, `code-reviewer.json`, `handoff-judge.json`.
- Measured pass test: the replay gives at most 1 denial session in the window of 50 launches of each class. The live shadow confirms it in the next wave.
- Rollback: restore the old list of a profile. In bypass, a list has no effect, so the risk is low.

#### S6. Canary, then a flip for each class

This slice adds:

- the neutral intent and its realization for each family;
- the dialog tripwire and the two typed causes;
- the enforce mode of the permission hook;
- the breaker of each class;
- the agy rule change;
- `--allow-bypass` only for a bypass intent.

Then each class gets `permission_mode: listed_only` and passes the two canary steps of 5.8. R3 goes first.

- Protected files: `claude-tmux.json`, `agy-tmux.json`, `agy.json`, `driver_claudetmux.go`, `launch.go`, the class profiles.
- Measured pass test: unit tests realize `listed_only` as `--permission-mode dontAsk` with the lock on Claude. On agy, they realize bypass plus `permission_downgraded`. A seat that ends by pane loss after a `PERMISSION_DENIED` gets the cause `permission_denied`.
- Red test of the breaker: a seat appends forged `PERMISSION_DENIED` lines and prints the dialog footer, then exits non-zero. Its class stays at its stage, the breaker opens, and one escalation goes to the console. No later seat of the class launches in bypass. The same forged lines on a launch that exits 0 add nothing to the count.
- Gates for each class, in one window of 50 launches:
  - step 1: the promotion gate, and the two matchers differ on at most 0.5% of calls;
  - step 2: 0 fires of `permission_dialog`, and at most 1 denial session;
  - artifact success within 2 points of the bypass baseline of the same class;
  - p50 seat time within 10%.
- Rollback: an open breaker holds the class and escalates. The console verb `evolve seat permissions return <class>` sends the class back to bypass. The code stays.

#### S7. Enforce

An empty mode maps to `listed_only` for each family whose manifest realizes it. A class that the stay rule keeps in bypass declares `bypass` in its profile, so it never gets the lock. S7 removes the bypass acknowledgement from the shared seat file when no Claude class keeps bypass.

- Protected files: `.evolve/policy.json`.
- Measured pass test: in the 7 days after enforce, the transcripts hold 0 sessions with `bypassPermissions` outside the declared bypass classes. A boot smoke with a bypass flag and the lock fails with the typed boot record.
- Rollback: set the stage back to shadow. The launch settings then carry no lock.

#### S8. Egress allowlist (moved)

The egress allowlist design lives in slice MH12 of the multi-host plan, at its stage 0 (Q11). That plan is docs/plans/decentralized-multi-host-peers-2026-12.md on branch cl/10x-multi-host-design. This plan does not restate it. The protected files and the pass test of S8 moved with it.

## 9. Verification

| Measure | Before (2026-12-05) | After | Method |
|---|---|---|---|
| Claude sessions in bypass, 7 days | 1,848 of 1,848 | 0 in the flipped classes | S0 verb |
| agy sessions in bypass | 180 of 180 launches | unchanged until P3 passes | `llm-calls.ndjson` |
| Sessions with a deny candidate | 250 of 1,677 (14.9%) | at most 1 in each window of 50 launches | S0 replay, S4 shadow |
| Matcher disagreement in canary step 1 | not measured | at most 0.5% of calls each class | S0 verb over the canary transcripts |
| Hook errors from binary resolution, 7 days | 399 | 0 after S3 enforce | S0 verb |
| Claude seats that load worktree settings | 103 of 103 profiles | 0 after S3 enforce | launch record and P1 |
| Bytes that differ in the shared seat file between two launches | not measured | 0 | S3 test |
| Permission dialog fires | no rule exists | 0 | interaction records |
| agy prompts with an automatic yes | rule active, 0 fires in 30 days | rule removed | manifest test |
| Artifact success per class | per-class baseline from `llm-calls.ndjson` | within 2 points | S6 canary |
| p50 seat time | 33 s Claude, 692 s `agy-tmux` | within 10% | `llm-calls.ndjson` |

What a test cannot prove: a canary of 50 launches sees only common commands. The CLI layer can also change at each CLI update. The boot smoke after each update is the control.

## 10. Risks

| Risk | Control |
|---|---|
| A CLI update renames a mode or changes the dialog text | The boot smoke in the phase launch shape after each CLI update. The incident of 2026-11-02 found that "the doctor probe does not use the launch shape of a phase" ([the bypass dialog incident](../incidents/2026-11-02-a-claude-update-showed-a-bypass-dialog-to-every-seat.md)). |
| Inline `--settings` does not run hooks, or the launch line is too long for tmux | P1 checks both. The fallback is the host-owned file of 5.10. |
| `--setting-sources user` also drops `CLAUDE.md`, the plugin skills or a needed dialog acceptance | P1 checks each one before S3 |
| Our matcher differs from the Claude matcher | The agreement gate of 5.8 |
| A seat floods its turns with denied commands | The cause `permission_denied`, the breaker, and `max_turns` of the profile |
| An allowed interpreter runs any code | The OS boundary stays the limit (D2); the allow list is not a sandbox |
| A seat sends data out through Bash network while S8 is not built | Accepted for now: 17 network commands in 7 days (M2.5). G1 does not reduce this exposure. S8 points to slice MH12 of the multi-host plan (Q11). |
| Bash writes under `.claude` in a listed-only seat | S6 does not close them (3.3). S1 and S2 are the controls. |
| S2 slows the work on manifests and agent config | About 5 loop landings and 5 console approvals a month (S2); item-scoped approvals, which the operator gave (Q5) |
| A guard reads its policy from the worktree that the seat can write | The launch hook reads the policy of the host project and passes the host `--evolve-dir` (Q12, answered yes) |
| A branch that adds a policy key breaks the hooks of seats in that branch | Measured by the S0 verb; Q12 |
| The agy `escalate` rule matches agent text that starts with "Allow" | A bottom anchor and a tail limit, and the self-match guard test |

## 11. Open questions

Source of the answers: an A answer was auto-approved at 2026-12-04 17:08Z after the 5-minute rule, with no reply. An H answer was applied at 2026-12-04 17:12Z under the 8-hour approval of the recommended options by the operator.

- **Q1 [HOLD: critical design]** Adopt design C, with the stay rule of 5.5 for a class that stays in bypass?
  *Answered 2026-12-04:* yes (H1, applied under the 8-hour approval). Adopt design C. Claude seats leave bypass one class at a time, each after a trial run. agy stays in bypass inside the OS sandbox.
- **Q2 [HOLD: critical design]** Add a root-owned managed-settings file on this host? It binds every Claude session on the host, the console too (D16).
  *Answered 2026-12-04:* no (H6, applied under the 8-hour approval). Add no managed-settings file now, because it also binds the console session. Revisit it at multi-host stage 4, when seats run as their own OS user.
- **Q3 [HOLD: critical design]** Add an invariant "a seat loads only pipeline settings and runs listed-only", with a stage key? I-17 is the last row on 2026-12-05 (`docs/architecture/llm-isolation.md:2121`). The ADR author confirms the number.
  *Answered 2026-12-04:* yes (H7, applied under the 8-hour approval). Add a new invariant with its own stage key. The ADR author confirms the number.
- **Q5 [HOLD: critical design]** Give item-scoped protected approval for the protected files of S2 to S7 (section 7)?
  *Answered 2026-12-04:* yes (H2, applied under the 8-hour approval). The approval is item-scoped, for the protected files of S2 to S7. Each build shows its exact diff and stops at any file outside its list.
- **Q6 [AUTO-eligible]** Accept the counts of 5.8 in a window of 50 launches? Promotion at 1 denial session or fewer and 0 prompts, a breaker at 2 failed launches or 1 prompt, the stay rule at 3. Also 0.5% disagreement, 2 points, 10%, hook p95 100 ms.
  *Answered 2026-12-04:* yes (A1, auto-approved at 17:08Z after the 5-minute rule, with no reply). Accept the counts of 5.8 in a window of 50 launches.
- **Q7 [HOLD: critical design]** Is code-simplifier a writer (allow Edit) or a reviewer (deny Edit)? It made 276 edits in 7 days.
  *Answered 2026-12-04:* reviewer (H5, applied under the 8-hour approval). Code-simplifier is a reviewer, so Edit is denied. The other reviewers then judge a fixed tree, and its suggestions go through the fix round of the builder.
- **Q8 [AUTO-eligible]** On a host with a stored login, refuse the launch settings at enforce and WARN at shadow (D9)?
  *Answered 2026-12-04:* yes (A2, auto-approved at 17:08Z after the 5-minute rule, with no reply). Accept. Refuse at enforce, WARN at shadow.
- **Q9 [HOLD: critical design]** Add `seat_settings.go` and `realizer.go` to the integrity surface in S2? After S3 they hold the hook table and the permission mode.
  *Answered 2026-12-04:* yes (H4, applied under the 8-hour approval). `seat_settings.go` and `realizer.go` join the integrity surface in S2.
- **Q10 [AUTO-eligible]** Send refinements to the fast-deny lane: `.agents` in the worktree denies, and `~/.gemini/antigravity-cli/settings.json` in the home denies?
- **Q11 [HOLD: critical design]** Design the egress allowlist (S8) now, or after the multi-host plan?
  *Answered 2026-12-04:* design it once, inside slice MH12 of the multi-host plan at its stage 0 (H8, applied under the 8-hour approval). That plan is docs/plans/decentralized-multi-host-peers-2026-12.md on branch cl/10x-multi-host-design.
- **Q12 [HOLD: critical design]** The guards read their policy from the worktree today. Must the launch hook read the policy of the host project?
  *Answered 2026-12-04:* yes (H3, applied under the 8-hour approval). The launch hook reads the policy of the host project.
- **Q13 [AUTO-eligible]** After 90 days of S2, add a gate rule for a generated file? It accepts the file when its source is approved and the host `skills check` passes.
  *Answered 2026-12-04:* yes (A3, auto-approved at 17:08Z after the 5-minute rule, with no reply). Accept the gate rule after 90 days.

Q4 of round 1 is closed: D8 generates `.claude/settings.json` in S3.
