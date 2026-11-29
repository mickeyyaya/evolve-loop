# Build Explanation — Cycle 2691

## Build Binding
- Cycle: 2691
- Base SHA: 3a8da2bbd56137ca9afdd5a964b5bb619d9e3de1

## Summary
The scout persona files now follow the persona writing standard, and the persona diet plan records the before reading and after counts for step P2.

## Rationale
Shortening the scout persona files and removing emphasis capitals reduces prompt size and follows vendor guidance while keeping every parser contract field intact.

## Changed Areas
- `agents/evolve-scout.md` — rewrote the persona into the seven-part shape with zero loud capitals, one headless line, a closing checklist, and all required gate names.
- `agents/evolve-scout-reference.md` — removed stale history, dead script paths, token counts, and loud capitals while keeping the table of contents, headers, and templates.
- `agents/evolve-scout-scan.md` — aligned the slice scanner prompt with the seven-part shape and headless line while keeping its `ScanDigest` output contract.
- `docs/plans/persona-diet-2026-11.md` — filled the before row from the last ten closed scout cycles and recorded the after counts with runtime measures marked pending the 10-cycle window.

## Design Decisions
Keeping the `## Reference Index` marker at the bottom of `agents/evolve-scout.md` preserves prompt compaction while placing `## Before you hand off` as the final dispatched section.

## Verification
Twenty-two of 23 cycle 2691 predicates and the prompt, router, explanation-docs, phase-coherence, eval-gate, and eval-quality-check tests pass; TestC2691_007 fails on TestC1647_007.

## Compatibility
All frontmatter keys, `phasecontract.Scout` sections, router header directives, challenge token markers, and `eval-format-template` examples remain compatible with existing readers.

## Limitations
Runtime ship rate, retries, contract blocks, and token averages for the rewritten scout persona remain pending until ten cycles complete after this change. TestC2691_007 conflicts with TestC1647_007 until TDD scopes the cross-cycle predicate.
