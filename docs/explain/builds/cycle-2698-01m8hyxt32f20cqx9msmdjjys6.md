# Build Explanation — Cycle 2698

## Build Binding
- Cycle: 2698
- Base SHA: 0f5192d27d617b75e8bf567b1a524aecc8a6da12

## Summary
Added the four missing Claude Code host facts to `skills/loop/reference/claude-runtime.md` in Simplified Technical English with repository evidence. Added the cycle `solutions/claude-runtime-host-facts-complete/` deliverable required by Triage's `deliverable_kind: document` routing.

## Rationale
`docs/plans/guidance-layers-2026-10.md` §9.1 named four Claude-specific host traps missing from `skills/loop/reference/claude-runtime.md` after PR #1738. Appending them directly to `claude-runtime.md` preserves guidance decision D15 and keeps all seven Claude Code host facts in one reference file.

## Changed Areas
- `skills/loop/reference/claude-runtime.md` — appends four STE bullets under `## Claude Code host facts` with repository citations. They cover parallel shell working directories, pipeline line buffering, system-level `Skill` control, and `-n` false positives in commit hooks.
- `solutions/claude-runtime-host-facts-complete/assumptions-and-evidence.md` — records assumptions (`A1`–`A3`) and repository evidence (`E1`–`E7`) for the strategy comparison.
- `solutions/claude-runtime-host-facts-complete/options/1-append-four-host-facts-with-citations.md` — details the selected strategy implemented in this cycle.
- `solutions/claude-runtime-host-facts-complete/options/2-guidance-registry-claude-family-rules.md` — details the rejected registry-backed alternative that violates D15.
- `solutions/claude-runtime-host-facts-complete/recommendation.md` — compares both options and states the winner, runner-up, and flip evidence.

## Design Decisions
Kept the three existing host facts in `skills/loop/reference/claude-runtime.md` untouched. Appended the four new bullets directly under `## Claude Code host facts` rather than moving family rules into `guidance/rules/`, respecting ADR-0145 and D15.

## Verification
Executed all six shell checks in `.evolve/evals/claude-runtime-host-facts-complete.md`, `evolve docs ste-lint --strict` on all changed markdown files, `evolve solution check claude-runtime-host-facts-complete`, and `evolve phase verify build --workspace .evolve/runs/cycle-2698`.

## Compatibility
The existing headings and three prior bullets in `skills/loop/reference/claude-runtime.md` remain unchanged, preserving all downstream links and checks.

## Limitations
Evidence cites repository plans, architecture docs, ADRs, and profile JSON files (`docs/plans/guidance-layers-2026-10.md`, `docs/research/guidance-layers-2026-10.md`, `docs/architecture/guidance-layers.md`, `docs/adr/0002-disable-slash-commands-semantics.md`, `.evolve/profiles/orchestrator.json`, `.evolve/profiles/builder.json`) rather than out-of-repo console memory files.
