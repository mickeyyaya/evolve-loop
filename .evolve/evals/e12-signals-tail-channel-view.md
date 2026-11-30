---
score_cap:
  - criterion: "signals tail --follow is a view over the signals channel and arms no poll timer"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestSignalsTail_FollowIsAViewOverTheSignalsChannel' ./cmd/evolve"
  - criterion: "A new arm replays nothing and a record is never printed twice"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestSignalsTail_Follow' ./cmd/evolve"
  - criterion: "The no-poll guard lists the migrated files and passes"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestNoPollTimerInTheEventChannelSources' ./test/structure"
---

# Eval: E12 signals tail view

[code] graders above. Negative: an empty channel prints nothing and exits on cancel. Edge: a record written between the check and the watch is printed once.
