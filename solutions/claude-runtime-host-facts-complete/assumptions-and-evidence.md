# Claude runtime host facts — assumptions and evidence

Every claim in the options and the recommendation cites an entry here: `A<n>` for an assumption, `E<n>` for evidence.
Each entry was checked against the cycle 2698 worktree at base `0f5192d27d617b75e8bf567b1a524aecc8a6da12`.

## Assumptions

- **A1** — Triage marked cycle 2698 as `deliverable_kind: document`. The deliverable must satisfy both `skills/loop/reference/claude-runtime.md` acceptance and `evolve solution check`. Source: `.evolve/runs/cycle-2698/triage-report.md:6` and `go/internal/core/solution_floor.go:22-40`.
- **A2** — The four host facts in the guidance plan summarize real Claude Code behavior from console memory. Repo citations trace each rule without a live probe. Source: `.evolve/inbox/2026-11-23T16-35-05Z-claude-runtime-host-facts-complete.json:16` (operator-stated).
- **A3** — Keeping all four facts in `skills/loop/reference/claude-runtime.md` needs no registry code changes and takes one cycle. Source: build scope estimate from `skills/loop/reference/claude-runtime.md:94-98` and E1.

## Evidence

- **E1** — `docs/plans/guidance-layers-2026-10.md:199` lists eight family-specific driver rules (`G9`) moved out of console memory. Four stayed missing from `skills/loop/reference/claude-runtime.md`: `parallel_bash_cd_shares_one_shell`, `monitor_pipeline_line_buffering`, `skill_tool_system_level`, and `commit_hook_dash_n_false_positive`.
- **E2** — `docs/plans/guidance-layers-2026-10.md:233` (decision D15) and `docs/architecture/guidance-layers.md:86` (§4) ban family-specific facts from `guidance/rules/*.md`. Tool names, file names, and flags stay in the CLI reference and driver layer.
- **E3** — Commit `15f9cfa2` (PR #1738, `guidance-driver-instruction-loader`) added `## Claude Code host facts` to `skills/loop/reference/claude-runtime.md:94-98` with the first three STE bullets (`bypass-permissions confirmation dialog`, `message.model`, `evolve clihealth usage claude`).
- **E4** — `docs/architecture/guidance-layers.md:123` records `one shell for parallel calls` under `agent-brief`, matching `parallel_bash_cd_shares_one_shell`.
- **E5** — `docs/research/guidance-layers-2026-10.md:46` notes `a monitor buffering trap`, and `.evolve/profiles/orchestrator.json:124` allowlists `Bash(stdbuf:*)` for line-buffered pipeline monitoring.
- **E6** — `docs/adr/0002-disable-slash-commands-semantics.md:20` and `.evolve/profiles/builder.json:24-25,72` show `--disable-slash-commands` paired with explicit `Skill(<name>)` entries in `allowed_tools`.
- **E7** — `.evolve/evals/claude-runtime-host-facts-complete.md:1-21` defines 6 shell evidence checks. They require exact counts (`1` each) for `share one working directory`, `line buffering`, `system level`, and `false positive` with `-n`, `ste-lint --strict` exit 0, and the 3 existing bullets.
