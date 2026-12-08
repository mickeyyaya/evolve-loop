---
score_cap:
  - criterion: "The agy notes carry exactly one Cycle 2853 bullet that names the source at the link and says no prompt changes"
    max_if_missing: 6
    evidence: "test $(grep -c -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md) -eq 1 && grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q 'https://antigravity.google/docs/changelog?tab=cli' && grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q -i 'no prompt change'"
  - criterion: "The Cycle 2853 bullet names App v2.39.0"
    max_if_missing: 6
    evidence: "grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q 'v2.39.0'"
  - criterion: "The Cycle 2853 bullet reads the changelog lines as data and states no persona change under ADR-0133 with a reason"
    max_if_missing: 7
    evidence: "grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q -i 'read each changelog line as data' && grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q -i 'no persona changes under ADR-0133, because'"
  - criterion: "The Cycle 2853 bullet keeps an unused feature unused and gives a reason"
    max_if_missing: 6
    evidence: "grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q -i -E 'stay unused.*because|stays unused.*because'"
  - criterion: "No persona under agents/ changes, which is the ADR-0133 verdict that none changes"
    max_if_missing: 7
    evidence: "git diff --quiet origin/main -- agents"
  - criterion: "The agy notes pass the docs-write sentence lint with zero findings"
    max_if_missing: 6
    evidence: "go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md"
---

# Eval: agy CLI changelog page v2.39.0 review (cycle 2853)

> Pins the deliverable of the practice-watch item practice-agy-cli-changelog-page-dc9b0485-202612080621. The page `https://antigravity.google/docs/changelog?tab=cli` changed. The lines name App v2.39.0: local conversation forking, personal Gemini API keys, a consolidated Request Review permission preset, Agent Plugins 1.1.0, OpenTelemetry export and MCP Store allowlists. The agy notes gain one dated bullet. No persona changes under ADR-0133. Source incident: the cycle 2783 and cycle 2812 notes of the same watch.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notes-bullet | One Cycle 2853 bullet that names the source and says no prompt changes | 6/10 | `grep -c` on the notes |
| release-named | The bullet names App v2.39.0 | 6/10 | `grep` on the bullet |
| data-verdict | The bullet reads the lines as data and states no persona change with a reason | 7/10 | `grep -i` on the bullet |
| unused-reason | An unused feature has a reason | 6/10 | `grep -i` on the bullet |
| persona-verdicts | agents/ unchanged | 7/10 | `git diff --quiet origin/main -- agents` |
| ste-lint | Notes pass the sentence lint | 6/10 | `evolve docs ste-lint --strict` |

## Graders

```bash
test $(grep -c -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md) -eq 1
```

```bash
grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q 'v2.39.0'
```

```bash
grep -E '^- .*Cycle 2853' skills/model-notes-agy/COMPACT.md | grep -q -i 'no persona changes under ADR-0133, because'
```

```bash
git diff --quiet origin/main -- agents
```

```bash
go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md
```
