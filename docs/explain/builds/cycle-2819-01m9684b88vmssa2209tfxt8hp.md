# Build Explanation — Cycle 2819

## Build Binding
- Cycle: 2819
- Base SHA: 9ab0e5dcfa4ffb5fe91d4d612d7c9accf10592b5

## Summary
The build reviews the Claude prompting guide change for item 06f16d31 as untrusted data. It adds three bullets to `skills/model-notes-claude/COMPACT.md` and records no-change persona verdicts under ADR-0133.

## Rationale
Reading the live guide at its link confirmed four model-specific facts beyond the truncated item text. Placing family-specific guidance in `skills/model-notes-claude/COMPACT.md` follows `docs/conventions/persona-writing.md` rule 8 while keeping shared personas unchanged until a measured baseline exists under ADR-0133.

## Changed Areas
- `skills/model-notes-claude/COMPACT.md` — appends three bullets for Claude 4.7+ adaptive thinking, `budget_tokens` 400 errors, Fable progress updates, and Opus 5 conciseness while keeping all old lines.
- `docs/research/practice-claude-prompting-guide-06f16d31-202612050501.md` — records the review context, five fact rows for the guide and truncation, six persona verdicts, and the ADR-0133 decision.
- `docs/research-index/2026-12-07-01-practice-claude-prompting-guide-06f16d31.md` — adds the research index entry linking the review note.
- `docs/research-index.md` — regenerated with `evolve docs index generate` so the index links the new entry.

## Design Decisions
Appending three bullets to `skills/model-notes-claude/COMPACT.md` (19 lines total, within the 20-line limit) preserves every existing note and isolates Claude-family rules from shared personas. No persona prompt is edited in this cycle because ADR-0133 requires before and after measures over 10 cycles and no stall baseline exists.

## Verification
All ten predicates in `go/acs/cycle2819/predicates_test.go` and strict STE lint on the updated documents pass, and `evolve acs suite --cycle 2819` verifies zero red predicates across the cycle suite.

## Compatibility
No persona under `agents/`, no Go source under `go/internal`, `go/cmd`, or `go/pkg`, no regression predicate, and no other model-family notes file changed.

## Limitations
This note relies on the live guide fetched on 2026-12-07 and collects no 10-cycle baseline for Fable 5.2 silent stalls. Any future persona edit must run in a separate cycle with before and after measures.
