---
score_cap:
  - criterion: "The cli-routing help line that names policy.json also names init, set, unset and migrate"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCLIRouting_HelpNamesSubverbsThatWritePolicy$' ./cmd/evolve"
  - criterion: "The cli-routing registry summary names the writing subverbs and carries no blanket read-only claim"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestRegistry_CLIRoutingSummaryNamesWriters|TestRegistry_NoReadOnlyClaimOverVerbWithWritingSubverbs)$' ./cmd/evolve"
---

# Eval: cli-routing help names the subverbs that write policy.json

> Pins the help of `evolve cli-routing` after cycle 2702. The registry summary said
> "(read-only)" for the whole verb, while init, set, unset and migrate write
> `.evolve/policy.json`. The tests keep the summary and the usage text honest.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| help-names-writers | One help line names policy.json with the four writing subverbs | 6/10 | `go test -run TestCLIRouting_HelpNamesSubverbsThatWritePolicy ./cmd/evolve` |
| summary-no-blanket-claim | Summary names the writers and has no blanket read-only claim | 6/10 | `go test -run TestRegistry_CLIRoutingSummaryNamesWriters ./cmd/evolve` |
