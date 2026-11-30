---
score_cap:
  - criterion: "The phase watchdog wakes on a write and keeps one deadline"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestPhaseWatchdog_WakesOnWritesAndKeepsOneDeadline' ./internal/phasewatchdog"
  - criterion: "The watchdog source holds no poll timer"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestNoPollTimerInTheEventChannelSources' ./test/structure"
  - criterion: "Existing watchdog behavior has no regression"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 ./internal/phasewatchdog"
---

# Eval: E12 phase watchdog wake

[code] graders above. Negative: no write before the deadline gives the stall verdict once. Edge: a write at the deadline edge does not give a stall.
