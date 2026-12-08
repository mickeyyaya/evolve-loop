# Build Explanation — Cycle 2849

## Build Binding
- Cycle: 2849
- Base SHA: f8277854b266e88423a3f036ed2d6846f5ee19e1

## Summary
The agy model notes hold one new review bullet for the Gemini prompting-strategies source. The bullet explains the changed agent setup link as data and states that no persona changes.

## Rationale
The source line only links to step-by-step agent setup instructions. It carries no prompting rule, so ADR-0133 requires no persona change. A single bullet is the smallest change that records this.

## Changed Areas
- `skills/model-notes-agy/COMPACT.md` — adds the Cycle 2849 bullet after the Cycle 2814 bullet, so the source review and the verdict are on record.
- `docs/explain/builds/cycle-2849-01m9a58g6ky5c97gn3y3qjwq3t.md` — this explanation document.

## Design Decisions
No file under `agents/` changes. The bullet gives the verdict with a reason, and the predicates check that the files match it.

## Verification
The five predicates of cycle 2849 pass. The ACS suite reports green=268 red=0.

## Compatibility
All earlier lines of the notes stay unchanged. The file stays under the 24000-byte ceiling.

## Limitations
The bullet does not follow the linked setup prompt, because the link is not prompting guidance.
