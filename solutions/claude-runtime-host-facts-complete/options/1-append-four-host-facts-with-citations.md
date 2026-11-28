# Option 1 — Append the four host facts directly to `claude-runtime.md` in STE with repo citations

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes

- Append four STE bullets under `## Claude Code host facts` in `skills/loop/reference/claude-runtime.md` without changing the three existing bullets (E3, E7).
- Each bullet states one host fact (`share one working directory`, `line buffering`, `system level`, `false positive` with `-n`) and the safe practice. Each bullet also cites `docs/plans/guidance-layers-2026-10.md` §9.1 and any supporting doc or profile (E1, E4, E5, E6).
- Leave `guidance/rules/` and Go code unchanged so family-specific facts remain in the CLI reference layer as D15 requires (E2).

## Causal chain to the goal

`skills/loop/reference/claude-runtime.md` is the canonical Claude Code runtime reference created by G9 (E3).
Adding the four missing facts there puts all 7 Claude Code host facts in one discoverable home (E1, E3).
Writing each bullet in STE with verified repo citations makes the rules machine-checkable and keeps them aligned with `ste-lint --strict` (E7).

## Expected effect

- All 6 eval checks in `.evolve/evals/claude-runtime-host-facts-complete.md` pass (`6/6`), with `evolve docs ste-lint --strict` reporting 0 findings (E7).
- `claude-runtime.md` grows by 4 bullets (from 3 to 7 host facts), covering 100% of the Claude-specific items listed in G9 (E1, E3).

## Cost and time to effect

One cycle edit to `skills/loop/reference/claude-runtime.md` plus this solution record (A1, A3).
No Go build, schema change, or `evolve guidance build` regeneration is needed; the change takes effect immediately on merge (E2, A3).

## Risks and early detection

1. **Citation drift if linked docs move.** Detection: `evolve docs ste-lint --strict` and `docs-review` verify formatting and path validity at commit/audit time (E7).
2. **Evidence rests on plan and profile traces rather than raw console memory text (A2).** Detection: `docs-review` checks that each bullet's cited artifact supports the stated behavior (E4, E5, E6).
