---
score_cap:
  - criterion: "The gocache check lists each age and cap victim with its rule, size and age, and spares held entries"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2708_001|TestC2708_002|TestC2708_003|TestC2708_004' ./acs/cycle2708"
  - criterion: "Scan removes nothing, Apply removes exactly the listed remove entries, a missing cache is an error"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2708_005|TestC2708_006' ./acs/cycle2708"
  - criterion: "The registry holds the gocache check and evolve gc check --only gocache reaches it"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2708_007|TestC2708_008' ./acs/cycle2708"
  - criterion: "The existing gocache tests are unchanged and pass"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2708_009' ./acs/cycle2708"
---

# Eval: The gc check registry covers the Go cache trim

> Pins the port of TrimGoCache into the gc check registry as the `gocache` check (plan PR #1585, decision D10, component X1c). The rule of the trim does not change; the report lists each entry with its rule (`gocache.age` or `gocache.cap`), its size and its age. Source incident: inbox item recycle-x1c-check-registry-cache, cycle 2708.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| listing | each victim has rule, size, age; held entries are spared | 5/10 | `TestC2708_001..004` |
| scan-apply | Scan is a preview; Apply matches it | 6/10 | `TestC2708_005..006` |
| registry-caller | the registry and the CLI reach the check | 6/10 | `TestC2708_007..008` |
| unchanged | the existing gocache tests stay unchanged and green | 5/10 | `TestC2708_009` |
