---
score_cap:
  - criterion: "The agy notes carry exactly one Cycle 2855 bullet that reads the source at the changelog link, names agy 1.5.26 and says no prompt changes"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_001_' ./acs/cycle2855"
  - criterion: "The bullet names the remote-agent and MCP lines without copying the changelog"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_002_' ./acs/cycle2855"
  - criterion: "The bullet reads each changelog line as data and never tells an agent to follow or enable a line"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_003_' ./acs/cycle2855"
  - criterion: "The bullet states no persona change under ADR-0133 and gives the reason"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_004_' ./acs/cycle2855"
  - criterion: "The remote-agent and MCP lines stay unused, each with a reason"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_005_' ./acs/cycle2855"
  - criterion: "Every other line of the notes is unchanged and the bullet sits between the Cycle 2853 bullet and the hard limits line"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_006_' ./acs/cycle2855"
  - criterion: "The notes pass the strict sentence lint and stay under 24,000 bytes"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_007_' ./acs/cycle2855"
  - criterion: "No file under agents/ changes"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2855_008_' ./acs/cycle2855"
---

# Eval: agy changelog 1.5.26 review note

> Pins the deliverable of the practice-watch item `practice-agy-cli-changelog-command-e9cd0f4a-202612080621`. The command `agy changelog` changed after the snapshot of `2026-12-05T05:01:19Z` and now lists release 1.5.26. The agy notes gain one dated Cycle 2855 bullet that reads the lines as data and states that no persona changes under ADR-0133. Source pattern: cycle 2808 for the 1.5.24 review.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notes-bullet | One Cycle 2855 bullet names agy 1.5.26, the link and no prompt change | 6/10 | `go test -run TestC2855_001_` |
| topics | The bullet names the remote-agent and MCP lines and copies none | 5/10 | `go test -run TestC2855_002_` |
| data-only | The lines are data and no agent follows or enables one | 7/10 | `go test -run TestC2855_003_` |
| no-change | No persona change under ADR-0133, with the reason | 7/10 | `go test -run TestC2855_004_` |
| unused | The remote-agent and MCP lines stay unused, with a reason | 6/10 | `go test -run TestC2855_005_` |
| edge | Other lines unchanged and the bullet in place | 6/10 | `go test -run TestC2855_006_` |
| ste-lint | The notes pass the sentence lint and the size cut | 6/10 | `go test -run TestC2855_007_` |
| negative | No persona file changes | 7/10 | `go test -run TestC2855_008_` |
