---
score_cap:
  - criterion: "Each event of the window is one row of the scope ledger (5 WARN, 2 gate refusals, 3 floor retakes, 1 brake give 11 rows)"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestRetro_EveryEventOfTheWindowIsInTheScopeLedger$' ./internal/incidentkb"
  - criterion: "An unmapped event and an unreadable source fail the check"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestRetro_AnUnmappedEventFailsTheCheck|TestRetro_AnUnreadableSourceIsAnEventNotASkip)$' ./internal/incidentkb"
  - criterion: "A second run appends and never rewrites; a rewritten row breaks the hash chain"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestRetro_ASecondRunAppendsAndNeverRewrites|TestRetro_ARewrittenRowBreaksTheChain)$' ./internal/incidentkb"
  - criterion: "Stdout, stderr and the exit code are separate entries"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRetro_StdoutStderrAndExitCodeAreSeparateEntries$' ./internal/incidentkb"
  - criterion: "Each trigger of D29 logs its inputs"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestRetroDue_' ./internal/incidentkb"
  - criterion: "A record moves between the seven states only through the check of its row, and a new event moves it back to scoped with an amendment row"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestRetroState_' ./internal/incidentkb"
  - criterion: "evolve issue retro reaches the collector from the CLI and prints the scope counts"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestRunIssue_Retro' ./cmd/evolve"
  - criterion: "The verb maps an event to an exclusion (--exclude CODE=reason from the fixed list) or a session-log row, so a real window reaches unmapped=0 (audit H1)"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2796_011_' ./acs/cycle2796"
  - criterion: "The verb reads the self-heal incidents and the brake of the window as events (audit M1)"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run '^TestC2796_012_' ./acs/cycle2796"
---

# Eval: wave retrospective collector and its triggers (I17)

> Pins the I17 row of docs/plans/incident-retrospective-2026-11.md (decisions D26 to D30; ADR-0175 decisions 1, 4, 11 to 15 and 24). Source incident: wave 194 and wave 185, where no verb listed the events of a wave and the scope was complete by convention only (plan F2.14, F2.16, F2.17).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| scope ledger | each event of the window is one row | 7/10 | `go test -run TestRetro_EveryEventOfTheWindowIsInTheScopeLedger` |
| unmapped fails | an unmapped event or unreadable store fails the check | 7/10 | `go test -run 'TestRetro_AnUnmappedEventFailsTheCheck|TestRetro_AnUnreadableSourceIsAnEventNotASkip'` |
| append only | a second run appends, a rewritten row breaks the chain | 7/10 | `go test -run 'TestRetro_ASecondRunAppendsAndNeverRewrites|TestRetro_ARewrittenRowBreaksTheChain'` |
| separate streams | stdout, stderr and exit code are three entries | 6/10 | `go test -run TestRetro_StdoutStderrAndExitCodeAreSeparateEntries` |
| triggers | each trigger logs its inputs | 6/10 | `go test -run TestRetroDue_` |
| states | one check moves one state; a new event amends back to scoped | 7/10 | `go test -run TestRetroState_` |
| wiring | the verb reaches the collector from the CLI | 7/10 | `go test -run TestRunIssue_Retro ./cmd/evolve` |
| exclusion and session log | an event maps to an exclusion or a session-log row from the verb (audit H1) | 7/10 | `go test -tags acs -run TestC2796_011_ ./acs/cycle2796` |
| more sources | self-heal incidents and the brake are events (audit M1) | 6/10 | `go test -tags acs -run TestC2796_012_ ./acs/cycle2796` |
