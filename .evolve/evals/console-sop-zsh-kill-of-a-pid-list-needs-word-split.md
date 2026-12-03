---
score_cap:
  - criterion: "console-checkin-sop.md holds the zsh word-split rule with the ${=VAR} form"
    max_if_missing: 3
    evidence: "grep -F '${=' docs/operations/console-checkin-sop.md"
  - criterion: "the word-split rule links the incident record of batches 4 and 5"
    max_if_missing: 4
    evidence: "grep -F '2026-12-01-local-batches-4-and-5-failed-to-land-s1c-1-on-a-loaded-host.md' docs/operations/console-checkin-sop.md"
  - criterion: "the rule tells the console to confirm that no process of the killed tree remains"
    max_if_missing: 4
    evidence: "grep -E 'remain' docs/operations/console-checkin-sop.md | grep -iE 'process|tree'"
  - criterion: "the rule sits beside rule R3, between R2 and R5 of the rules list"
    max_if_missing: 3
    evidence: "awk '/R2\\.\\*\\*/{a=NR} /R5\\.\\*\\*/{b=NR} /\\$\\{=/{if(!c)c=NR} END{exit !(a&&b&&c&&c>a&&c<b)}' docs/operations/console-checkin-sop.md"
  - criterion: "ste-lint strict reports 0 findings on the SOP"
    max_if_missing: 5
    evidence: "go/bin/evolve docs ste-lint --strict docs/operations/console-checkin-sop.md"
---

# Eval: Console SOP zsh word-split rule for a kill by a variable

> Pins the document change that adds the zsh word-split rule (`${=VAR}`) beside rule R3 of the console check-in SOP, with a link to the incident record of local batches 4 and 5 and a step that confirms no process of the killed tree remains. Source incident: local batches 4 and 5 (2026-12-01), where an unquoted zsh variable holding many process ids was not split, the kill missed the tree, and the orphan make tree kept the host load high. Cycle 2755.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| word-split-form | `${=VAR}` form present | 3/10 | `grep -F '${=' docs/operations/console-checkin-sop.md` |
| incident-link | link to batches 4 and 5 record | 4/10 | `grep -F '2026-12-01-local-batches-4-and-5-...' ...` |
| confirm-no-remain | confirm no process of the tree remains | 4/10 | `grep -E 'remain' ...` |
| placement | rule beside R3 | 3/10 | `awk` over the rules list |
| ste-lint | strict lint clean | 5/10 | `evolve docs ste-lint --strict` |
