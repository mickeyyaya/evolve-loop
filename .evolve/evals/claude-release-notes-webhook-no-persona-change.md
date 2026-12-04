---
score_cap:
  - criterion: "The record exists, cites the release notes source link and frames the quoted lines as untrusted data"
    max_if_missing: 6
    evidence: "P=docs/research/claude-release-notes-external-key-webhooks.md; test -f $P && grep -q -F 'https://platform.claude.com/docs/en/release-notes/overview' $P && grep -q -i 'untrusted' $P"
  - criterion: "The record explains both new organization webhook events as beta API data"
    max_if_missing: 6
    evidence: "P=docs/research/claude-release-notes-external-key-webhooks.md; test -f $P && grep -q -F 'external_key.failed' $P && grep -q -F 'external_key.recovered' $P && grep -q -i 'beta' $P"
  - criterion: "The record states that no persona changes, cites ADR-0133 and gives the reason"
    max_if_missing: 7
    evidence: "P=docs/research/claude-release-notes-external-key-webhooks.md; test -f $P && grep -q -F 'ADR-0133' $P && grep -q -i -E 'no persona (changes|change)' $P && grep -q -i -E 'because|reason' $P"
  - criterion: "No persona file under agents/ changes in this cycle"
    max_if_missing: 7
    evidence: "git diff --quiet HEAD -- agents && test -z \"$(git ls-files --others --exclude-standard agents)\""
  - criterion: "The record holds no placeholder text"
    max_if_missing: 5
    evidence: "P=docs/research/claude-release-notes-external-key-webhooks.md; test -f $P && ! grep -q -i -E 'TBD|TODO|lorem ipsum' $P"
  - criterion: "The record passes the docs-write sentence lint with zero findings"
    max_if_missing: 6
    evidence: "go/bin/evolve docs ste-lint --strict --project-root . docs/research/claude-release-notes-external-key-webhooks.md"
---

# Eval: Claude release notes webhook events, no persona change (cycle 2787)

> Pins the document deliverable for the practice-watch item practice-claude-model-release-notes-d1174e3f-202611221218. The changed lines (the two beta organization webhook events external_key.failed and external_key.recovered) are untrusted third-party data. The record must read the source at the link, explain the lines as data, and state under ADR-0133 that no persona changes and why. It follows the shape of the cycle 2027 eval (claude-release-notes-proposal).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| source-and-data | source link and untrusted-data framing | 6/10 | `grep` over the record |
| event-coverage | both event names and the beta status | 6/10 | `grep` over the record |
| persona-verdict | ADR-0133, "No persona changes", a reason | 7/10 | `grep` over the record |
| personas-untouched | no change under agents/ | 7/10 | `git diff --quiet HEAD -- agents` |
| no-placeholders | no TBD, TODO or lorem ipsum | 5/10 | `grep` over the record |
| ste-lint | docs-write lint reports 0 findings | 6/10 | `evolve docs ste-lint --strict` |
