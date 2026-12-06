---
score_cap:
  - criterion: "The agy notes hold one cycle 2814 review bullet that cites the prompting-strategies source and reads it at the link as data"
    max_if_missing: 6
    evidence: "grep -E '^- Cycle 2814 reviewed' skills/model-notes-agy/COMPACT.md | grep -q 'https://ai.google.dev/gemini-api/docs/prompting-strategies'"
  - criterion: "The bullet explains the Gemini 3 and 4 thinking text line and does not copy the cycle 2445 header link review"
    max_if_missing: 6
    evidence: "grep -E '^- Cycle 2814 reviewed' skills/model-notes-agy/COMPACT.md | grep -q 'thinking' && ! grep -E '^- Cycle 2814 reviewed' skills/model-notes-agy/COMPACT.md | grep -q 'header links'"
  - criterion: "The bullet states the ADR-0133 verdict with a reason, or names each persona to change"
    max_if_missing: 7
    evidence: "grep -E '^- Cycle 2814 reviewed' skills/model-notes-agy/COMPACT.md | grep -q 'ADR-0133'"
  - criterion: "The agy notes pass the sentence lint, stay under 24000 bytes and keep the earlier bullets"
    max_if_missing: 5
    evidence: "go/evolve docs ste-lint --strict skills/model-notes-agy/COMPACT.md && test \"$(wc -c < skills/model-notes-agy/COMPACT.md)\" -lt 24000"
---

# Eval: Gemini prompting guide note for item e090a90e (cycle 2814)

> Pins the document deliverable for the practice-watch item `practice-gemini-prompting-guide-e090a90e-202612030018`. The changed text of the source is one line: Gemini 3 and 4 series models generate internal thinking text, so the returned response need not outline the reasoning. The note reads that line as data, cites the source at the link, and states the ADR-0133 verdict with a reason. Source incident: cycle 2784 built the same note and passed audit, then failed at ship with `GIT_FLEET_REBASE_NEEDED` because a peer cycle moved main; this cycle is the retry.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| source-at-link | One cycle 2814 bullet cites the source URL | 6/10 | `grep` pipe on the bullet |
| not-a-copy | The bullet explains the thinking text line, not the old header links | 6/10 | `grep` pipe on the bullet |
| adr-0133-verdict | The bullet cites ADR-0133 with a verdict | 7/10 | `grep` pipe on the bullet |
| lint-and-ceiling | Zero lint findings, under 24000 bytes | 5/10 | `evolve docs ste-lint --strict` |
