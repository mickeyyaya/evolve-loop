---
score_cap:
  - criterion: "wave watch prints its lines from the loop and cycle channels and ends on the loop.exit of its own loop"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestWaveWatch_PrintsTheSameLinesFromChannels' ./cmd/evolve"
  - criterion: "a live loop.lost record exits with verb code 21; a historical loss or a loss of another loop never ends the watch"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestWaveWatch_ALostLoopExitsFour|TestWaveWatch_AStaleOrHistoricalLossNeverExitsFour' ./cmd/evolve"
  - criterion: "a new arm replays nothing and no record prints twice"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestWaveWatch_ANewArmReplaysNothingAndNeverPrintsARecordTwice' ./cmd/evolve"
---

# Eval: E12 wave watch over the event channels

> Source incident: the audit of cycle 2717 (H1). The first build moved only `signals tail` and the phase watchdog. Acceptance 1 and 3 name the wave watch tests and the live drive through `events watch --channel loop,cycle`. Negative: a lost loop of another pid ends nothing. Edge: a record before the arm never prints.
