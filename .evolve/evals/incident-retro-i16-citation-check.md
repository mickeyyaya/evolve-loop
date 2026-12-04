---
score_cap:
  - criterion: "The host-cache record replays as schema 2 and fails for its four named findings"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCheckV2_TheHostCacheRecordFailsWithItsFindings$' ./internal/incidentkb"
  - criterion: "A citation to an absent bundle entry fails"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCheckV2_ACitationToAnAbsentEntryFails$' ./internal/incidentkb"
  - criterion: "An unknown commit, test, item or PR fails"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCheckV2_AnUnknownCommitTestOrItemFails$' ./internal/incidentkb"
  - criterion: "A line outside the cited file fails the document cite-check"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestCiteCheck_ALineOutsideTheFileFails$' ./internal/citecheck"
  - criterion: "A record before the citation cutoff keeps the rules of schema 1"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCheckWith_ARecordBeforeTheCitationCutoffKeepsTheRulesOfSchema1$' ./internal/incidentkb"
  - criterion: "evolve issue check and evolve docs cite-check reach the checks from the CLI, with no remote call"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestRunIssue_CheckV2|TestRunDocs_CiteCheck)' ./cmd/evolve"
---

# Eval: schema 2 citation check and evolve docs cite-check (I16)

> Pins the I16 row of docs/plans/incident-retrospective-2026-11.md (decisions D23, D24, D25; ADR-0175 decisions 4, 5 and 20). Source incident: wave 194, where the host-cache record of commit 5a2c4acaf passed `evolve issue check` with no bundle, no action, three "about" times and no index row (cycle 2764 tdd).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| host-cache replay | the record of 5a2c4acaf fails with each named finding | 6/10 | `go test -run TestCheckV2_TheHostCacheRecordFailsWithItsFindings` |
| absent entry | a citation to an entry the bundle lacks fails | 7/10 | `go test -run TestCheckV2_ACitationToAnAbsentEntryFails` |
| unresolved fact | a commit, test, item or PR that does not resolve fails | 7/10 | `go test -run TestCheckV2_AnUnknownCommitTestOrItemFails` |
| line range | a cited line outside the file fails | 7/10 | `go test -run TestCiteCheck_ALineOutsideTheFileFails` |
| legacy | a record before the cutoff keeps schema 1 rules | 6/10 | `go test -run TestCheckWith_ARecordBeforeTheCitationCutoffKeepsTheRulesOfSchema1` |
| wiring | the CLI verbs reach both checks and call no remote | 6/10 | `go test -run 'TestRunIssue_CheckV2|TestRunDocs_CiteCheck' ./cmd/evolve` |
