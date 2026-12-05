# Evidence: a seat can plant agent config that a later seat loads (EXPOSED, latent) — 2026-12-05 ~00:10Z

Found by: the multi-host security research (supply-chain + containment notes, docs/research/sources/2026-12-04-multi-host-scaling/research_notes/Evolve loop multi host security/) and a read-only code investigation (console agent, 2026-12-05).

Verdict: EXPOSED (latent; no indicator of compromise found).

Mechanism (file:line from the investigation):
- Claude seats run with --dangerously-skip-permissions (no profile sets permission_mode; empty maps to bypass): launch.go:67-70, realizer.go:30-37, claude-tmux.json:59-64; engine adds --allow-bypass (engine.go:337).
- 28 profiles set settings_scope: project -> --setting-sources project --settings {...} (claude-tmux.json:96-104, launch.go:250): these seats load <worktree>/.claude/settings.json. ~80 others pass no flag (user+project+local).
- Working dir = the worktree (driver_tmux_prepare.go:35); every phase gets the active worktree (cyclerun_dispatch.go:40,65); the folder-trust dialog is auto-answered Yes (claude-tmux.json:193-215).
- The builder sandbox grants the whole worktree (builder.json {worktree_path}, sandbox_wrap.go:172-182); fixed denies cover only git internals (sandbox_paths.go:81-87); no profile denies .claude, .mcp.json, .evolve/plugin, go/bin.
- The protected-write layer covers /.claude/settings.json only when isolation.i7 = enforce (bridge/protected_write.go:24-49); i7 unset -> shadow (policy/stage_resolve.go:12-13), report only.
- The role guard checks Edit/Write only (role.go:33-35); Bash writes pass.
- The ship gate refuses .claude/settings.json (integrity_surface.go:54, ship/integrity.go:11-31, verify.go:131) and the build floor flags it (build_floor_reviewer.go:59-80), BUT the floor correction re-dispatches a builder into the same worktree (cyclerun_correction.go:41-72), which loads the planted hooks at boot.
- Not protected / not refused: .claude/settings.local.json, .claude/agents/**, .claude/skills/**, .mcp.json, .evolve/plugin/** (builder/auditor pass --plugin-dir .evolve/plugin, relative), go/bin/evolve (every hook runs $CLAUDE_PROJECT_DIR/go/bin/evolve, .claude/settings.json:10..62).
- Host-wide: every sandboxed seat may write ~/.gemini and ~/.config (adapters/sandbox/sandbox.go:52-63): a seat can plant an MCP server for all later agy seats (agy-tmux.json:41; preflight only warns, looppreflight/mcpconfig.go:67-77) and ~/.config/git/config (core.fsmonitor would run UNSANDBOXED when ship/console run git). agy seats run --dangerously-skip-permissions (driver_agy.go:37) and load AGENTS.md/GEMINI.md/.agents/** (prompt-injection surface).
- Claude .mcp.json alone: MITIGATED by --strict-mcp-config (claude-tmux.json:38, claude-p.json:24, realizer.go:71-72).

Indicator-of-compromise audit (console, 2026-12-05 ~00:15Z): CLEAN.
- ~/.config/git: only `ignore` (2026-02-10); no config file. ~/.gitconfig: no fsmonitor/hooksPath/sshCommand.
- ~/.gemini/settings.json (mtime 2026-05-20) and ~/.gemini/antigravity/mcp_config.json (2026-10-17): mcpServers = [] (names only read).
- 389 worktrees: no uncommitted change under .claude, .mcp.json, .evolve/plugin.
- git log --all --since 21 days on those paths: only 1ce687c52 (2026-11-27, console "guard hooks fail closed") and its integration 9c23bc1db/a27f399d9 (PR 1853).

Fix options (investigation, smallest first): (a) deny_subpaths .claude, .mcp.json, .evolve/plugin, go/bin in builder.json (PROTECTED), tdd-engineer.json, console-builder.json; (b) add /.claude/, /.mcp.json, /.evolve/plugin/, /.agents/, /go/internal/bridge/manifests/ to integrity_surface.go (PROTECTED); (c) deny ~/.gemini/{settings.json,config,antigravity/mcp_config.json} and ~/.config/git in sandbox_wrap.go (PROTECTED); (d) durable: claude-tmux.json --setting-sources user + guard hooks in the frozen seat settings (seat_settings.go) calling the host binary.
