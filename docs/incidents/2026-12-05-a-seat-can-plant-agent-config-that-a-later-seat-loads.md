---
schema: incident-record/2
id: 2026-12-05-a-seat-can-plant-agent-config-that-a-later-seat-loads
title: "A seat can plant agent config that a later seat, or the host, loads"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# A seat can plant agent config that a later seat, or the host, loads

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-12-05 a read-only code investigation and the multi-host security research found a latent exposure. A sandboxed seat can write the agent config of its worktree. A later seat in that worktree loads that config at boot. The sandbox also lets each seat write `~/.gemini` and `~/.config`. So a seat can plant an MCP server for all later agy seats. A seat can also plant a `core.fsmonitor` that runs unsandboxed when the ship verb or the console runs git.

The audit for indicators of compromise found none.

This unit adds write denies for the worktree paths in eight profiles and for the home paths in the sandbox wrapper.

## Trigger and level

- **Trigger:** the security investigation of the console, 2026-12-05 about 00:10Z. No seat did harm.
- **Impact:** latent. A seat that plants a hook gets code execution in a later seat with bypass permissions.
- **Level:** record. The exposure spans all builder-class profiles and every sandboxed seat of the host.

## Timeline

| Time (UTC) | Event | Evidence |
|---|---|---|
| 2026-12-05T00:10:00Z | The investigation lists the write paths and the loaders of agent config. | ev:src-01 |
| 2026-12-05T00:15:00Z | The console audit for indicators of compromise ends with a clean result. | ev:src-01 |

The times are the times of the finding file, rounded to the minute. The operator approved the fix options (a) and (c) as item-scoped edits on 2026-12-05. The approval includes the protected files `.evolve/profiles/builder.json` and `go/internal/bridge/sandbox_wrap.go`.

## Key logs

Mechanism lines of ev:src-01, shortened:

```text
claude seats: --dangerously-skip-permissions (launch.go:67-70, realizer.go:30-37, claude-tmux.json:59-64)
builder sandbox: {worktree_path} granted for write (builder.json, sandbox_wrap.go:172-182)
fixed denies: git internals only (sandbox_paths.go:81-87)
home write grants: ~/.claude ~/.codex ~/.gemini ~/.cache ~/.config (adapters/sandbox/sandbox.go:52-63)
```

## Root cause and contributing factors

- **Root cause 1, no deny on the loaded paths:** no profile denied `.claude`, `.mcp.json`, `.evolve/plugin` or `go/bin`. Each Claude seat loads `<worktree>/.claude/settings.json` (28 profiles use `--setting-sources project`), and every hook runs `$CLAUDE_PROJECT_DIR/go/bin/evolve`.
- **Root cause 2, home grants are wide:** `homeStateWriteDirs` (`go/internal/adapters/sandbox/sandbox.go:52-63`) grants write on `~/.gemini` and `~/.config` for each seat. Agy loads `~/.gemini/antigravity/mcp_config.json`; git loads `~/.config/git/config`.
- **Contributing factor, partial detection:** the protected-write layer covers `.claude/settings.json` only when `isolation.i7` is `enforce` (`go/internal/bridge/protected_write.go:24-49`). The ship gate refuses `.claude/settings.json` but not `.claude/agents/**`, `.claude/skills/**`, `.mcp.json` or `.evolve/plugin/**`. The floor correction re-dispatches a builder into the same worktree, which loads planted hooks at boot (`go/internal/core/cyclerun_correction.go:41-72`).
- **Contributing factor, role guard scope:** the role guard checks Edit and Write only (`go/internal/guards/role.go:33-35`). A Bash write passes.

## Analysis

- Indicator-of-compromise audit, 2026-12-05 about 00:15Z: clean. `~/.config/git` holds only `ignore`. `~/.gitconfig` has no fsmonitor, hooksPath or sshCommand. `~/.gemini/settings.json` and `~/.gemini/antigravity/mcp_config.json` list no MCP server. 389 worktrees show no uncommitted change under `.claude`, `.mcp.json` or `.evolve/plugin`. The log of those paths over 21 days holds only commit 1ce687c52 and its integration.
- Agy runtime writes: no file under `~/.gemini/config` changed after 2026-11-20, although agy ran daily. `settings.json` dates from 2026-05-20 and the two `mcp_config.json` files from 2026-10-17. So agy does not write the denied files at runtime. The login files `oauth_creds.json` and `google_accounts.json`, and `~/.gemini/antigravity-cli`, stay writable.
- Claude `.mcp.json` alone is mitigated by `--strict-mcp-config`.
- The builder flow does not write the denied worktree paths. The console links `go/bin/evolve` into a worktree before the seats run, and no phase builds it inside a cell. `go build` without `-o` is forbidden by the briefs.

## Approaches taken

1. Chosen fix: deny the worktree paths in the profiles. Deny the home paths in the wrapper. `resolveSandboxDenials` turns the profile denies into rules. `withHomeAgentConfigDeny` does the same for the home.
2. Add the paths to `go/internal/guards/integrity_surface.go` so that the ship gate refuses them. Not in this unit. It detects after the write and does not stop the later seat from loading.
3. Pass `--setting-sources user` and put the guard hooks in the frozen seat settings. Not in this unit. It is the durable design.
4. Move the seats off bypass mode. Not in this unit. It is the root fix and it needs a design.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Profiles `builder`, `tdd-engineer`, `console-builder`, `cloud-builder`, `bug-reproduction`, `build-planner`, `test-amplification` and `tester` now deny `.claude`, `.mcp.json`, `.evolve/plugin`, `go/bin` and `.agents`. Agy loads rules and skills from `<worktree>/.agents`. These are all the profiles with a `{worktree_path}` write grant. Only `builder.json` is protected.
- `withHomeAgentConfigDeny` in `go/internal/bridge/sandbox_agent_config.go` denies `~/.gemini/settings.json`, `~/.gemini/config`, `~/.gemini/antigravity/mcp_config.json`, `~/.gemini/antigravity-cli/settings.json` (a second agy config path) and `~/.config/git`.
- On Linux, `skipMissingOnLinux` skips a deny path that does not exist. It writes a WARN line with the path and the text "not denied on Linux: a seat can create it". The reason for the skip is that bwrap fails a `--ro-bind` of a missing path.
- The skip applies only to the agent-config class. That class is one set in `go/internal/bridge/sandbox_agent_config.go`: `worktreeAgentConfigRelPaths` (`.claude`, `.mcp.json`, `.evolve/plugin`, `go/bin`, `.agents`) and `homeAgentConfigRelPaths`.
- Round 2 restored the fail-closed refusal. Round 1b skipped every missing write-deny target on Linux. Now every other write-deny target must exist, or `osSandboxPrefix` refuses the wrap, as before. Examples are `.claude-plugin`, `skills` and `.evolve/state.json`.
- `splitAgentConfigDenies` is the one place that decides which class a deny path belongs to.
- Linux residual: when an agent-config path is missing at wrap time, it is not denied. A seat can create it, and a later seat loads it.
- The residual paths are `.mcp.json`, `.agents`, `.evolve/plugin`, `go/bin` and `.claude` in the worktree and the root. They also include the five home paths when absent. `~/.config/git` is usually absent, because it holds only `ignore`.
- The WARN line shows each case at launch. The fleet runs on macOS only today. The SBPL deny covers a missing path, because the rule is on the path and not on the file.
- A Linux seat in a linked worktree is refused (`sandboxGitWritePaths`). So on Linux the worktree paths reach only seats of a main checkout. The home paths reach every Linux seat.
- Next item for the Linux residual: the multi-host MH9 boundary proof closes it with Landlock path rules. Those rules can deny the creation of a missing path. This unit builds no Linux mechanism.
- An empty placeholder made before the wrap adds a write to the seat tree and to the home. So the unit does not build it.
- The agy data directory `~/.gemini/antigravity-cli` stays writable, because agy keeps its conversation store there. No code in the tree shows that agy writes `settings.json` there, and the unit denies only that file.
- The tests are in `go/internal/bridge/sandbox_agent_config_deny_test.go`: `TestProfiles_EveryProfileThatGrantsAWorktreeWriteDeniesTheAgentConfigPaths`, `TestSandboxWrap_DarwinRulesDenyWritesToTheAgentConfigPathsOfWorktreeAndRoot`, `TestSandboxWrap_LinuxRulesRoBindTheAgentConfigPathsOfWorktreeAndRoot`, `TestSandboxWrap_DarwinRulesDenyWritesToTheHomeAgentConfigForEverySeatProfile`, `TestSandboxWrap_HomeAgentConfigDenyComesAfterTheHomeStateWriteGrant`, `TestSandboxWrap_LinuxRulesRoBindTheExistingHomeAgentConfig`, `TestSandboxWrap_LinuxSkipsHomeAgentConfigThatDoesNotExistSoBwrapStillStarts`, `TestSandboxWrap_LinuxSkipsWorktreeDeniesForPathsThatDoNotExistSoBwrapStillStarts`, `TestSandboxWrap_DarwinKeepsWorktreeDeniesForPathsThatDoNotExist`, `TestSandboxWrap_HomeAgentConfigDenyLeavesTheAgyLoginFilesWritable` and `TestSandboxWrap_LinuxStillRefusesAMissingNonAgentConfigWriteDenyBesideAgentConfigPaths`. The refusal cases `TestLinuxSandboxDenialsAndUnsupportedTargets` and `TestDefaultSandboxWrap_RefusesAProfileItCannotBuildSafely` pin the must-exist rule for a write-deny target that is not agent config.
- Next item (b): add `/.claude/`, `/.mcp.json`, `/.evolve/plugin/`, `/.agents/` and `/go/internal/bridge/manifests/` to the integrity surface.
- Next item (d): pass `--setting-sources user`, and put the guard hooks in the frozen seat settings.
- Next item: write a design to move the seats off bypass mode.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows in the rendered rules: each seat cell denies the five worktree paths, and each seat cell denies the five home paths.

## Lessons

- A write grant on a whole worktree includes the config that the next seat loads. A grant of a directory needs a deny list of its loaded config.
- A home grant for login state must not include the config that other agents load. Grant the login files, and deny the config.
- A detector at the ship gate does not protect a seat that the floor correction re-dispatches into the same worktree.
