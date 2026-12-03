---
score_cap:
  - criterion: "A fixed record with no PR and no commit is refused"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCheck_AFixedRecordNeedsALandedChange$' ./internal/incidentkb"
  - criterion: "A verified record with fewer results than effectiveness.checks is refused"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestCheck_AVerifiedRecordNeedsItsChecks$' ./internal/incidentkb"
  - criterion: "Every real incident record still passes the check"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestRealTree_EveryRecordPassesTheCheck$' ./internal/incidentkb"
---

# Eval: the issue-record skill and the check define each record status

> Pins the status rules of `evolve issue check`: a fixed record names a landed change, and a verified record holds every check result. The skill `skills/issue-record/SKILL.md` defines the five statuses open, fixed, verified, reopened and unverifiable. Source: cycle 2759. The real tree holds fixed records with no PR, so the builder must backfill them for the real-tree test to stay green.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| fixed-needs-change | A fixed record needs a PR or a commit | 6/10 | `go test -run TestCheck_AFixedRecordNeedsALandedChange` |
| verified-needs-checks | A verified record needs every check result | 6/10 | `go test -run TestCheck_AVerifiedRecordNeedsItsChecks` |
| real-tree-green | Every real record passes the check | 7/10 | `go test -run TestRealTree_EveryRecordPassesTheCheck` |
