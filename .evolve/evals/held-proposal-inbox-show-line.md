---
score_cap:
  - criterion: "evolve inbox show of an item claimed by a held cycle prints held-for-operator and the cycle"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2874_00[12]_' ./acs/cycle2874"
  - criterion: "an item of a cycle without a hold, and a pending item, keep their old status"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2874_00[345]_' ./acs/cycle2874"
  - criterion: "a passing Held test in inboxcmd covers the held branch and the not-held branch"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run Held ./internal/cli/inboxcmd"
---

# Eval: inbox show names the held-for-operator state

> Pins the behavior of `evolve inbox show` for an item that a held cycle claimed. The hold record under `.evolve/landing/held/cycle-N.json` decides the state. An item of a cycle without a held record, and a pending item, keep their old output. Source: inbox item held-proposal-inbox-show-line, cycle 2874.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| held-branch | show of a held item prints held-for-operator and the cycle | 4/10 | `go test -tags acs -run 'TestC2874_00[12]_' ./acs/cycle2874` |
| old-status-preserved | a non-held cycle and a pending item keep their old status | 6/10 | `go test -tags acs -run 'TestC2874_00[345]_' ./acs/cycle2874` |
| fixture-test | a passing Held test covers both branches | 5/10 | `go test -run Held ./internal/cli/inboxcmd` |
