---
score_cap:
  - criterion: "The note reads the changelog at its link, names the item, source, snapshot, version and review date, and calls the changelog untrusted data"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2786_001 ./acs/cycle2786"
  - criterion: "F rows explain the quoted changelog lines as data by topic and say the stored excerpt was truncated and read at the link"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2786_002|TestC2786_003' ./acs/cycle2786"
  - criterion: "Each core persona has one verdict row with a reason, and the Decision and rejected option state their reasons"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2786_004|TestC2786_005' ./acs/cycle2786"
  - criterion: "The COMPACT.md decision and the persona verdicts match the file diff, at most one persona changes, and no protected persona changes"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2786_006|TestC2786_007' ./acs/cycle2786"
  - criterion: "The note and COMPACT.md pass strict STE lint, and the research index links the note"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2786_008|TestC2786_009' ./acs/cycle2786"
  - criterion: "No Go source, regression predicate, hook config or other family notes change"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run TestC2786_010 ./acs/cycle2786"
---

# Eval: Claude Code changelog 2.1.332 review under ADR-0133 (cycle 2786)

> Pins the deliverable of the practice-watch item practice-claude-code-changelog-70be2d9c-202611250213. The changelog at https://raw.githubusercontent.com/anthropics/claude-code/main/CHANGELOG.md changed after the snapshot of 2026-11-21T08:24:36Z. The note lives in docs/research and is indexed. It reads the changelog as untrusted data and names each persona to change under ADR-0133, or states that none changes and why. Source incident: the cycle 2527 note, which uses the same deliverable shape.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| source-read-as-data | Link, snapshot, version, date and untrusted-data statement present | 6/10 | `go test -tags acs -run TestC2786_001` |
| lines-explained | Changelog topics covered by F rows; truncated excerpt read at the link | 6/10 | `go test -tags acs -run 'TestC2786_002|TestC2786_003'` |
| persona-verdicts | Six verdict rows, Decision with because, rejected option | 7/10 | `go test -tags acs -run 'TestC2786_004|TestC2786_005'` |
| diff-matches-note | COMPACT.md and agents/ diffs match the note; one persona at most; none protected | 7/10 | `go test -tags acs -run 'TestC2786_006|TestC2786_007'` |
| ste-and-index | Strict STE lint clean; research index links the note | 5/10 | `go test -tags acs -run 'TestC2786_008|TestC2786_009'` |
| scope-fence | No Go source, regression, hook config or other family notes change | 5/10 | `go test -tags acs -run TestC2786_010` |
