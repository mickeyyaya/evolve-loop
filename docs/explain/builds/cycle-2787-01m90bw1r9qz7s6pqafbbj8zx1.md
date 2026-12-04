# Build Explanation — Cycle 2787

## Build Binding
- Cycle: 2787
- Base SHA: 0011d44bbff827191f4393857d8cb9442926575c

## Summary
A new research record explains the two beta organization webhook events external_key.failed and external_key.recovered as untrusted data. The record states that no persona changes under ADR-0133.

## Rationale
The events report the state of a customer-managed encryption key. They add no prompting practice, so a record closes the practice-watch item with the smallest diff.

## Changed Areas
- `docs/research/claude-release-notes-external-key-webhooks.md` — new record with the source link, the facts as data, a verdict for each core persona and the decision with its reasons.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/proposal.md` — answer-first proposal that links the record and states that no persona changes.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/recommendation.md` — comparison matrix of three options, the winner, the runner-up and the flip conditions.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/assumptions-and-evidence.md` — numbered assumptions and evidence that the options cite.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/options/1-no-persona-change-record-verdict.md` — option to record a verdict and change no persona.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/options/2-edit-personas-now.md` — option to edit personas now, rejected for lack of a baseline.
- `solutions/practice-claude-model-release-notes-d1174e3f-202611221218/options/3-watch-filter-for-api-only-lines.md` — option to filter API-only lines in the watch.
- `.evolve/evals/claude-release-notes-webhook-no-persona-change.md` — the six graders of this cycle, written by the TDD phase.

## Design Decisions
The record follows the shape of the Managed Agents note. No file under `agents/` and no model note changes.

## Verification
The six eval graders run against the record, including `evolve docs ste-lint --strict`.

## Compatibility
No existing document, persona or prompt changes.

## Limitations
The page was read up to character 100000 of 158729. The entry of November 16, 2026 sits in the part that was read.
