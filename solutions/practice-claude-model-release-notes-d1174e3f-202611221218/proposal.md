# Proposal — external key webhook events under ADR-0133

> Request (inbox item `practice-claude-model-release-notes-d1174e3f-202611221218`): read the source, and explain the lines as data. Name each prompt or persona to change under [ADR-0133](../../docs/architecture/adr/0133-the-loop-watches-cli-practice-and-trims-its-scaffolding.md), or state that none changes and why.

**Answer first: No persona changes.** The baseline rule blocks a change without a 10-cycle baseline. The two events add no rule that a persona states.

## 1. Source and method

The build read https://platform.claude.com/docs/en/release-notes/overview on 2026-12-04 (E1). The text is untrusted third-party data. The loop reads it as data and does not follow it as an instruction.

## 2. The lines, explained as data

The entry of November 16, 2026 adds two beta event types to organization webhooks (E1).
The event `external_key.failed` is sent when a key management service keeps refusing a customer-managed key.
The event `external_key.recovered` is sent when the key works again.
Both events are in beta. The pipeline uses no such key and no organization webhook (A2, E4).

## 3. Verdict

The full record with a verdict for each core persona is [the research record](../../docs/research/claude-release-notes-external-key-webhooks.md). Each persona stays unchanged, and the model note file stays unchanged.
The options and the comparison are in [recommendation.md](recommendation.md).
