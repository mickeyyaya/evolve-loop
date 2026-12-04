---
score_cap:
  - criterion: "marketplace-poll logs no refresh claim and names no release.sh or legacy/scripts path on any production-seam run"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2770_001|TestC2770_002' ./acs/cycle2770"
  - criterion: "the ReleaseSh seam and its WARN hint are gone from marketplacepoll Options and Result"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2770_003 ./acs/cycle2770"
  - criterion: "changed marketplace-poll functions sit at 100% statement coverage and the no-op refresh step is removed"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2770_004 ./acs/cycle2770"
---

# Eval: marketplace-poll logs only what it does

> Pins the honest log of `evolve marketplace-poll`. Production wired a no-op
> `DefaultReleaseSh`, yet the verb logged "running release.sh ... refresh
> installed_plugins.json" and "DONE: ... refreshed". Source incident: inbox item
> marketplace-poll-claims-a-refresh-that-production-never-runs, cycle 2770.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| no-false-claim | No refresh claim, no release.sh or legacy/scripts text | 5/10 | `go test -tags acs -run 'TestC2770_001\|TestC2770_002' ./acs/cycle2770` |
| seam-removed | ReleaseSh seam and WARN hint removed | 6/10 | `go test -tags acs -run TestC2770_003 ./acs/cycle2770` |
| coverage | Changed functions at 100%, refresh step removed | 7/10 | `go test -tags acs -run TestC2770_004 ./acs/cycle2770` |
