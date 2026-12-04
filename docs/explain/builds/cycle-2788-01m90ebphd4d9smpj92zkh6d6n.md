# Build Explanation — Cycle 2788

## Build Binding
- Cycle: 2788
- Base SHA: cfb2b7006e0832be2624c41320f018924d28af17

## Summary
The build adds a review note for the Claude prompting guide item 32803a86. The note reads the guide at its link as untrusted data and gives each core persona a no-change verdict.

## Rationale
The stored item text is one cut sentence of the guide and gives no rule. ADR-0133 requires a measured baseline before a persona edit, so the smallest correct change is a note with no prompt edit.

## Changed Areas
- `docs/research/practice-claude-prompting-guide-32803a86-202611221218.md` — the review note with five fact rows, six persona verdicts and the decision.
- `docs/research-index/2026-12-04-01-practice-claude-prompting-guide-32803a86.md` — the index entry that links the note.
- `docs/research-index.md` — the generated index, regenerated so that it links the note.

## Design Decisions
The note follows the shape of the earlier guide note for item 2c5f9a4d. No persona and no model note changes, because no new rule appears in the guide.

## Verification
The ten predicates of cycle 2788 pass, and the strict STE lint reports no finding. The ACS suite reports green=273 red=0.

## Compatibility
No Go source, regression predicate or other family note changes.

## Limitations
The note does not measure persona size. A later diet cycle owns that measure.
