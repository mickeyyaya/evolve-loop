# Option 2 — Store the four host facts in `guidance/rules/` with `families: [claude]` and generate `claude-runtime.md`

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes

- Author four rule files under `guidance/rules/` tagged `families: [claude]`.
- Extend `go/internal/guidance` and `evolve guidance build` to render a generated host-facts block into `skills/loop/reference/claude-runtime.md`.
- Run `evolve guidance build` and `evolve guidance check` in CI to keep the block in sync.

## Causal chain to the goal

Centralizing all rules in `guidance/rules/` lets `evolve guidance index --cli claude` query the four facts as structured entries.
However, D15 (`docs/plans/guidance-layers-2026-10.md:233`) explicitly bans family-specific tool/flag facts from `guidance/rules/` and pins them to the CLI overlay/reference layer (E2).

## Expected effect

- Exposes the 4 facts through `guidance/index.md`, at the cost of breaking D15's separation between cross-CLI rules and CLI driver facts (E2).
- Requires Go code changes in `go/internal/guidance`, which falls outside a docs-only cycle (A1, A3).

## Cost and time to effect

Multiple cycles across `guidance/rules/` and `go/internal/guidance`, plus an ADR amendment to reverse D15 (E2).
Effect waits until generator code, tests, and CI checks land (E2).

## Risks and early detection

1. **Architecture violation against ADR-0145 / D15 (E2).** Detection: `architecture-reviewer` or `docs-review` flags family-specific facts stored inside `guidance/rules/`.
2. **Increased context bloat in `guidance/index.md` for non-Claude CLIs.** Detection: `evolve guidance check` byte-budget and index size checks (E2).
