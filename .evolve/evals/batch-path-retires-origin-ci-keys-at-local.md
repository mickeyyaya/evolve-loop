---
score_cap:
  - criterion: "A local-source batch with a stop of origin-main-ci keys alone retires them with the GATE_REPO_MAIN_RED_STOP_KEYS_RETIRED signal and lands"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestStopOriginKeys_LocalHoldAdmitsATipWithNoRecordWhenOnlyOriginKeysHold|TestStopOriginKeys_LocalBatchRetiresOriginCIKeysAloneAndLands)$' ./cmd/evolve"
  - criterion: "A local batch retires only the origin keys of a mixed stop and still holds on the lane key"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestStopOriginKeys_LocalBatchRetiresOnlyTheOriginKeysOfAMixedStop$' ./cmd/evolve"
  - criterion: "A github-source batch keeps the origin keys and emits no retire signal"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestStopOriginKeys_GitHubBatchKeepsTheOriginKeys$' ./cmd/evolve"
---

# Eval: the local batch retires origin CI keys of a main-red stop

> Pins the batch path of the main-red stop. At a local main source no origin CI exists, so an origin-main-ci key can never turn green by CI; the local batch must retire it with the GATE_REPO_MAIN_RED_STOP_KEYS_RETIRED signal instead of holding on it until a tip record is green. At a github source the key stays, because an origin CI can clear it. Source: inbox item batch-path-retires-origin-ci-keys-at-local (cycle 2838).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| local-retire | origin keys alone are retired and the batch lands | 4/10 | `the hold-level and batch-level local retire tests` |
| mixed-stop | only origin keys are retired, the lane key still holds | 6/10 | `go test -run TestStopOriginKeys_LocalBatchRetiresOnlyTheOriginKeysOfAMixedStop` |
| github-keep | a github source keeps the origin keys | 5/10 | `go test -run TestStopOriginKeys_GitHubBatchKeepsTheOriginKeys` |
