---
score_cap:
  - criterion: "The agy notes carry exactly one Cycle 2808 bullet that reads the source at the changelog link, names agy 1.5.24 and says no prompt changes"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_001_' ./acs/cycle2808"
  - criterion: "The bullet names the /theme, remote-agent and MCP lines without copying the changelog"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_002_' ./acs/cycle2808"
  - criterion: "The bullet reads each changelog line as data and never tells an agent to follow or enable a line"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_003_' ./acs/cycle2808"
  - criterion: "The bullet states no persona change under ADR-0133 and gives the reason"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_004_' ./acs/cycle2808"
  - criterion: "The remote-agent and MCP lines stay unused, each with a reason"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_005_' ./acs/cycle2808"
  - criterion: "Every other line of the notes is unchanged and the bullet sits between the Cycle 2783 bullet and the hard limits line"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_006_' ./acs/cycle2808"
  - criterion: "The notes pass the strict sentence lint and stay under 24,000 bytes"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_007_' ./acs/cycle2808"
  - criterion: "No file under agents/ changes"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -tags acs -run '^TestC2808_008_' ./acs/cycle2808"
---

# Eval: agy changelog 1.5.24 review note

> Pins the deliverable of the practice-watch item `practice-agy-cli-changelog-command-a2b5e02c-202612050501`. The command `agy changelog` changed after the snapshot of `2026-11-23T13:00:59Z` and now lists release 1.5.24. The agy notes gain one dated Cycle 2808 bullet that reads the lines as data and states that no persona changes under ADR-0133. Source pattern: cycle 2783 for the App v2.36.0 review.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| notes-bullet | One Cycle 2808 bullet names agy 1.5.24, the link and no prompt change | 6/10 | `go test -run TestC2808_001_` |
| topics | The bullet names the /theme, remote-agent and MCP lines and copies none | 5/10 | `go test -run TestC2808_002_` |
| data-only | The lines are data and no agent follows or enables one | 7/10 | `go test -run TestC2808_003_` |
| no-change | No persona change under ADR-0133, with the reason | 7/10 | `go test -run TestC2808_004_` |
| unused | The remote-agent and MCP lines stay unused, with a reason | 6/10 | `go test -run TestC2808_005_` |
| edge | Other lines unchanged and the bullet in place | 6/10 | `go test -run TestC2808_006_` |
| ste-lint | The notes pass the sentence lint and the size cut | 6/10 | `go test -run TestC2808_007_` |
| negative | No persona file changes | 7/10 | `go test -run TestC2808_008_` |
