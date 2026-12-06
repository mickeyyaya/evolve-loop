---
score_cap:
  - criterion: "The agy notes carry exactly one Cycle 2812 bullet that says it read the source at the link, names App v2.38.0 and says no prompt changes"
    max_if_missing: 6
    evidence: "test $(grep -c -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md) -eq 1 && grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q 'at https://antigravity.google/docs/changelog?tab=cli' && grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q 'App v2.38.0' && grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q -i 'no prompt change'"
  - criterion: "The Cycle 2812 bullet reads the changelog lines as data and states no persona change under ADR-0133"
    max_if_missing: 7
    evidence: "grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q -i 'read each changelog line as data' && grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q -i 'no persona changes under ADR-0133'"
  - criterion: "The Cycle 2812 bullet keeps the continuing automations line unused and gives the loop reason"
    max_if_missing: 6
    evidence: "grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q -i -E 'automations.*unused.*because no LLM starts or directs another'"
  - criterion: "No persona under agents/ changes, which is the ADR-0133 verdict that none changes"
    max_if_missing: 7
    evidence: "git diff --quiet origin/main -- agents"
  - criterion: "The agy notes pass the docs-write sentence lint with zero findings"
    max_if_missing: 6
    evidence: "go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md"
---

# Eval: agy CLI changelog page App v2.38.0 review (cycle 2812)

> Pins the deliverable of the practice-watch item practice-agy-cli-changelog-page-246113ea-202612050501. The page `https://antigravity.google/docs/changelog?tab=cli` changed after the snapshot of 2026-11-29T00:55:51Z. The lines name App v2.38.0: continuing automations, a Hide name and email toggle, the context quota indicator, browser tab muting and cookie controls. The agy notes gain one dated bullet between the Cycle 2808 bullet and the hard-limits line. No persona changes under ADR-0133. Source incident: the cycle 2783 and 2808 notes of the same watch.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notes-bullet | One Cycle 2812 bullet that cites the link, names App v2.38.0 and says no prompt changes | 6/10 | `grep -c` on the notes |
| data-verdict | The bullet reads the lines as data and states no persona change under ADR-0133 | 7/10 | `grep -i` on the bullet |
| automations-unused | The continuing automations line stays unused, with the loop reason | 6/10 | `grep -i` on the bullet |
| persona-verdicts | agents/ unchanged (none changes under ADR-0133) | 7/10 | `git diff --quiet origin/main -- agents` |
| ste-lint | Notes pass the sentence lint | 6/10 | `evolve docs ste-lint --strict` |

## Graders

```bash
test $(grep -c -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md) -eq 1
```

```bash
grep -E '^- .*Cycle 2812' skills/model-notes-agy/COMPACT.md | grep -q -i 'no prompt change'
```

```bash
git diff --quiet origin/main -- agents
```

```bash
go/bin/evolve docs ste-lint --strict --project-root . skills/model-notes-agy/COMPACT.md
```
