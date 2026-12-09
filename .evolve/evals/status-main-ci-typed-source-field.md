---
score_cap:
  - criterion: "ciStateOf reads the typed source field, never the workflow display label"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestCIStateOf_ReadsTheTypedSourceAndNeverTheWorkflowLabel|TestCIStateOf_AnUnavailableReadingKeepsItsSourceTable|TestStatusLocalMainCI_CarriesTheLocalSourceOnEveryPath)$' ./cmd/evolve"
  - criterion: "a renamed workflow label does not change the A6 table"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestA6Table_ARenamedWorkflowLabelDoesNotChangeIt|TestA6Table_AGithubReadingUnderTheLocalLabelStaysOnTheGithubTable)$' ./cmd/evolve"
---

# Eval: evolve status carries the main source as a typed field

> Pins the typed Source field of statusRemote. Before this change, ciStateOf chose the local A6 table by comparing the display label of the workflow with `local-floor`, so a rename sent a local reading to the GitHub table, where no-record is BRAKE. Source incident: cycle 2877 scout report.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| typed-source | ciStateOf reads Source, not the label | 4/10 | `go test -run TestCIStateOf_ReadsTheTypedSourceAndNeverTheWorkflowLabel ./cmd/evolve` |
| rename-stable | a renamed label keeps the A6 table | 5/10 | `go test -run TestA6Table_ARenamedWorkflowLabelDoesNotChangeIt ./cmd/evolve` |
