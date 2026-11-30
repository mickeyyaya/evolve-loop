---
score_cap:
  - criterion: "an escalation for a claimed id never acts on a parked origin-conflicts copy or a processed copy"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -v -run 'TestFindItem_IgnoresParkedAndProcessedCopies' ./internal/recurrence/ | grep -q -- '--- PASS: TestFindItem_IgnoresParkedAndProcessedCopies'"
  - criterion: "the per-run resumable-reason rule has one home in core and holder.go keeps no copy of it"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -v -run 'TestPerRunCheckpointResumable' ./internal/core/ | grep -q -- '--- PASS: TestPerRunCheckpointResumable' && ! grep -q IsResumableReason internal/inboxmover/holder.go"
  - criterion: "evolve inbox claims lists parked origin conflicts with a count"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -v -run 'TestCmd_InboxClaims_ListsParkedOriginConflicts' ./internal/cli/inboxcmd/ | grep -q -- '--- PASS: TestCmd_InboxClaims_ListsParkedOriginConflicts'"
---

# Eval: inbox claims delta follow-ups

> Pins the three acceptance criteria of inbox item inbox-claims-delta-followups (cycle 2711). The recurrence escalation walked the whole inbox, so a parked origin-conflicts copy or a processed copy of a claimed id read as an open item. The per-run resumable-reason rule lived twice (core and inboxmover/holder.go). `evolve inbox claims` hid the parked origin conflicts that absorb leaves behind.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| walk-reads-non-open-dirs | an escalation for a claimed id acts only on the open root copy | 6/10 | `go test -run TestFindItem_IgnoresParkedAndProcessedCopies ./internal/recurrence/` |
| rule-has-two-homes | core owns the per-run reason rule; holder.go calls it | 6/10 | `go test -run TestPerRunCheckpointResumable ./internal/core/` and no `IsResumableReason` in holder.go |
| parked-conflicts-hidden | the claims verb lists parked origin conflicts with a count | 6/10 | `go test -run TestCmd_InboxClaims_ListsParkedOriginConflicts ./internal/cli/inboxcmd/` |
