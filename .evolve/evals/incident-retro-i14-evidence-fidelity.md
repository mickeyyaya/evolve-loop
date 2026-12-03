---
score_cap:
  - criterion: "Each raw source is archived before any entry demotes, and each demoted entry resolves through Get"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestAdd_ArchivesTheRawSourceBeforeADemotion$' ./internal/incidentbundle"
  - criterion: "The bundle holds the budget and the 168-byte file stays full when a large log arrives"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestAdd_TheBundleNeverExceedsTheBudget|TestAdd_DemotesTheLargestFullEntryFirst)$' ./internal/incidentbundle"
  - criterion: "A failed archive write changes nothing in the bundle"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestAdd_AFailedArchiveWriteChangesNothing$' ./internal/incidentbundle"
  - criterion: "The verb prints one line for each demotion"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestIssueEvidenceAdd_PrintsOneLineForEachDemotion$' ./cmd/evolve"
  - criterion: "gc never deletes the evidence archive and a write over the archive cap names the policy key"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^(TestApply_NeverDeletesTheEvidenceArchive|TestProtected_TheEvidenceArchiveAndItsObjects)$' ./internal/gc && go test -count=1 -run '^TestAdd_AWriteOverTheArchiveCapFailsTheAddAndNamesThePolicyKey$' ./internal/incidentbundle"
---

# Eval: Evidence fidelity of evolve issue evidence add (I14)

> Pins plan D19 and D20 of the incident retrospective plan and ADR-0175 decisions 2 and 3. The evidence store dropped the content of 17 sources in wave 194, because a demotion deleted the copy and kept only the source address. The order of demotion kept a 49.5 MB log and dropped a 168-byte file. Source incident: cycle 2744, inbox item incident-retro-i14-evidence-fidelity.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| archive-first | Each raw source is archived and resolves through Get | 4/10 | `TestAdd_ArchivesTheRawSourceBeforeADemotion` |
| size-order | The budget holds and the small file stays full | 5/10 | `TestAdd_TheBundleNeverExceedsTheBudget` |
| atomic-add | A failed archive write changes nothing | 5/10 | `TestAdd_AFailedArchiveWriteChangesNothing` |
| visible-demotion | One printed line for each demotion | 6/10 | `TestIssueEvidenceAdd_PrintsOneLineForEachDemotion` |
| archive-kept | gc keeps the archive and the cap names its key | 5/10 | `TestApply_NeverDeletesTheEvidenceArchive` |
