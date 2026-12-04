---
score_cap:
  - criterion: "The agy notes carry exactly one Cycle 2783 bullet that says it read the source at the link and says no prompt changes"
    max_if_missing: 6
    evidence: "test $(grep -c -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md) -eq 1 && grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q 'at https://antigravity.google/docs/changelog?tab=cli' && grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q -i 'no prompt change'"
  - criterion: "The Cycle 2783 bullet reads the changelog lines as data and states no persona change under ADR-0133"
    max_if_missing: 7
    evidence: "grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q -i 'read each changelog line as data' && grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q -i 'no persona changes under ADR-0133'"
  - criterion: "The Cycle 2783 bullet keeps the agents/skills discovery unused and gives a reason"
    max_if_missing: 6
    evidence: "grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q -i -E 'agents/skills.*stays unused.*because'"
  - criterion: "No persona under agents/ changes, which is the ADR-0133 verdict that none changes"
    max_if_missing: 7
    evidence: "git diff --quiet origin/main -- agents"
  - criterion: "The agy notes pass the docs-write sentence lint with zero findings"
    max_if_missing: 6
    evidence: "go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md"
---

# Eval: agy CLI changelog page v2.36.0 and v2.35.2 review (cycle 2783)

> Pins the deliverable of the practice-watch item practice-agy-cli-changelog-page-f9438f6f-202611290055. The page `https://antigravity.google/docs/changelog?tab=cli` changed after the snapshot of 2026-11-25T02:13:06Z. The lines name App v2.36.0 and v2.35.2: a floating composer, Auto mode edits, voice context and custom skill discovery in `~/.agents/skills`. The agy notes gain one dated bullet between the Cycle 2699 bullet and the hard-limits line. No persona changes under ADR-0133. Source incident: the cycle 2699 notes of the same watch.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notes-bullet | One Cycle 2783 bullet that says it read the source at the link and says no prompt changes | 6/10 | `grep -c` on the notes |
| data-verdict | The bullet reads the lines as data and states no persona change under ADR-0133 | 7/10 | `grep -i` on the bullet |
| skills-path | The bullet keeps the agents/skills discovery unused, with a reason | 6/10 | `grep -i` on the bullet |
| persona-verdicts | agents/ unchanged (none changes under ADR-0133) | 7/10 | `git diff --quiet origin/main -- agents` |
| ste-lint | Notes pass the sentence lint | 6/10 | `evolve docs ste-lint --strict` |

## Graders

```bash
test $(grep -c -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md) -eq 1
```

```bash
grep -E '^- .*Cycle 2783' skills/model-notes-agy/COMPACT.md | grep -q -i 'no prompt change'
```

```bash
git diff --quiet origin/main -- agents
```

```bash
go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md
```
