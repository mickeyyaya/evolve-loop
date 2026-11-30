---
score_cap:
  - criterion: "A4 ignores events a resumed cycle logged before the wave start"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2727_00[123]_' ./acs/cycle2727"
  - criterion: "The in-wave stall trigger reads the same window as A4"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2727_00[45]_' ./acs/cycle2727"
  - criterion: "An event with an unreadable timestamp stays in the count"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2727_00[67]_' ./acs/cycle2727"
  - criterion: "The A4 reading names the window start"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2727_009_' ./acs/cycle2727"
  - criterion: "Wavehealth functions stay at 100 percent coverage"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2727_010_' ./acs/cycle2727"
---

# Eval: Check-in step A4 counts only the events of the wave

> Pins the wave window of check-in step A4 and of the in-wave stall trigger in
> go/internal/wavehealth. A resumed cycle logs events before the wave starts; those events
> must not raise a SHARED FAULT. Source incident: cycle 2727, ADR-0175 decision 14.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| window-cut | pre-wave events are not counted | 6/10 | `go test -tags acs -run TestC2727_00[123]_` |
| trigger-window | the stall trigger reads the same window | 6/10 | `go test -tags acs -run TestC2727_00[45]_` |
| unreadable-stamp | unreadable stamps stay counted | 7/10 | `go test -tags acs -run TestC2727_00[67]_` |
| window-start | the reading names the start | 7/10 | `go test -tags acs -run TestC2727_009_` |
| coverage | package stays at 100 percent | 6/10 | `go test -tags acs -run TestC2727_010_` |
