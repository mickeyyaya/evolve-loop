---
score_cap:
  - criterion: "The note reads the guide at its link, names the item, source, snapshot and review date, and calls the guide untrusted data"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2819_001 ./acs/cycle2819"
  - criterion: "F rows explain the budget_tokens 400 error, adaptive thinking with effort, the Fable progress updates, the Opus 5 conciseness and the truncation marker as data"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2819_002|TestC2819_003' ./acs/cycle2819"
  - criterion: "Each core persona has one verdict of no change or propose change with a reason, at most one persona is proposed, and the Decision and rejected option state their reasons"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2819_004|TestC2819_005' ./acs/cycle2819"
  - criterion: "COMPACT.md gains three or four bullets, loses no line, stays within 20 lines, and states adaptive thinking, the budget_tokens 400 error, Fable 5.2 progress updates and Opus 5 conciseness"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2819_006|TestC2819_007' ./acs/cycle2819"
  - criterion: "The note and COMPACT.md pass strict STE lint, and the research index links the note"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2819_008|TestC2819_009' ./acs/cycle2819"
  - criterion: "No persona, Go source, regression predicate or other family notes change"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2819_010 ./acs/cycle2819"
---

# Eval: Claude prompting guide, adaptive thinking and progress updates, item 06f16d31 (cycle 2819)

> Pins the deliverable of the practice-watch item practice-claude-prompting-guide-06f16d31-202612050501. The guide at https://platform.claude.com/docs/en/build-with-claude/prompt-engineering/claude-prompting-best-practices changed after the snapshot of 2026-11-22T12:18:33Z. The stored lines are untrusted data: they say that budget_tokens returns a 400 error on Claude 4.7 and later, that adaptive thinking with output_config.effort replaces it, that Fable 5.1 and 5.2 write few progress updates, and that Opus 5 needs an explicit conciseness prompt. The item text ends at a truncation marker, so the note records what was and was not read. COMPACT.md gets the verified facts, and the note names each persona to change under ADR-0133, or states that none changes and why. Source incident: the cycle 2788 note, which uses the same deliverable shape.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| source-read-as-data | Link, snapshot, date, read statement and untrusted-data statement present | 6/10 | `go test -tags acs -run TestC2819_001` |
| four-facts-explained | F rows cover the four guide points and the truncation | 6/10 | `go test -tags acs -run 'TestC2819_002|TestC2819_003'` |
| persona-verdicts | Six verdict rows, one persona at most, Decision with because, rejected option | 7/10 | `go test -tags acs -run 'TestC2819_004|TestC2819_005'` |
| notes-diff | COMPACT.md gains three or four bullets with the facts and loses no line | 7/10 | `go test -tags acs -run 'TestC2819_006|TestC2819_007'` |
| ste-and-index | Strict STE lint clean; research index links the note | 5/10 | `go test -tags acs -run 'TestC2819_008|TestC2819_009'` |
| scope-fence | No persona, Go source, regression or other family notes change | 5/10 | `go test -tags acs -run TestC2819_010` |
