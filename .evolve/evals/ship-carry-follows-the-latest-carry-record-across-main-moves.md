---
score_cap:
  - criterion: "A second main move after a rebind takes the rebind path again with no audit dispatch, through the orchestrator loop, recoverFromShipError and the pending-change check on real git"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_001_' ./acs/cycle2677/"
  - criterion: "The real ship binding re-binds on the latest carry of the audit and refuses the earlier carry that names the first main"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_002_' ./acs/cycle2677/"
  - criterion: "A fourth hop, and a hop whose carried change is not the audited change, re-audit as today"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_003_' ./acs/cycle2677/"
  - criterion: "The wave report counts the carries and the re-audits that a moved main caused"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_004_' ./acs/cycle2677/"
  - criterion: "Each changed function in core, ship and wave has 100% coverage"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_005_' ./acs/cycle2677/"
  - criterion: "The change adds no code comment and changes production code"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_006_' ./acs/cycle2677/"
  - criterion: "The ADR note and the core and ship package notes state the hop rule and pass ste-lint --strict"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2677_007_' ./acs/cycle2677/"
---

# Eval: the audited-change carry follows the latest carry across main moves

> The audited-change carry worked for one main move only. After the first
> rebind, `pendingAuditedChange` compared the lane HEAD with the audit row's
> base, which never advances, so a second main move re-ran a deep-tier audit
> (wave 184, cycles 2563 and 2575). This eval pins the fix: the carry holds
> across up to three hops, each hop is proven byte for byte against the
> audited change, and a fourth hop or a changed lane re-audits as before.
> The wave report counts both outcomes.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| second-move-rebind | second move takes the rebind path, no audit dispatch | 4/10 | `TestC2677_001_` |
| ship-latest-carry | ship binding follows the latest carry of the audit | 6/10 | `TestC2677_002_` |
| hop-cap | fourth hop and non-identical hop re-audit | 4/10 | `TestC2677_003_` |
| wave-counts | wave report counts carries and re-audits | 6/10 | `TestC2677_004_` |
| changed-func-coverage | 100% on each changed function | 7/10 | `TestC2677_005_` |
| no-comments | zero added code comments | 7/10 | `TestC2677_006_` |
| docs-ste | ADR and package notes in STE | 7/10 | `TestC2677_007_` |
