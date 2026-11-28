# Recommendation — claude-runtime host facts complete

Citations: [assumptions-and-evidence.md](assumptions-and-evidence.md).

## Options Compared

| Criterion | 1 — Append four facts directly to `claude-runtime.md` | 2 — Store in `guidance/rules/` and generate |
|---|---|---|
| Satisfies all 4 missing G9 host facts in `claude-runtime.md` (E1, E7) | yes (7/7 host facts present) | yes, only after new generator code |
| Passes `.evolve/evals/claude-runtime-host-facts-complete.md` (E7) | yes (6/6 checks green) | only after generator lands |
| Respects D15 (no family facts in `guidance/rules/`) (E2) | yes | no — violates D15 |
| Passes `ste-lint --strict` with 0 findings (E7) | yes | requires generator template STE compliance |
| Scope fits a docs/document cycle (A1, A3) | yes (1 target doc + solution record) | no (requires Go code in `go/internal/guidance`) |
| Cost and time to effect (A3) | 1 cycle, immediate on merge | multiple cycles plus ADR revision |

## Recommendation

**Winner: Option 1**, implemented in this cycle. It completes all 7 Claude Code host facts in `skills/loop/reference/claude-runtime.md` (E1, E3) and passes all 6 checks in `.evolve/evals/claude-runtime-host-facts-complete.md` (E7). It also follows guidance decision D15 (E2) and finishes in one cycle without Go code changes (A1, A3).

**Runner-up: Option 2**, kept as a long-term structural alternative if D15 changes to let `evolve guidance build` render per-CLI reference sections (E2).

**Evidence that flips the choice:**

- An ADR-0145 / D15 amendment (E2) moves CLI-specific tool and hook traps into `guidance/rules/` for `evolve guidance index --cli claude`. Option 2 then becomes preferred for future host facts.
- A live Claude Code run shows changed behavior for one of the four facts (for example, `commit_hook_dash_n_false_positive` or `skill_tool_system_level`). The matching bullet in Option 1 must then update with that trace (A2).
