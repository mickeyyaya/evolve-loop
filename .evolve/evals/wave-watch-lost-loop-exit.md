---
score_cap:
  - criterion: "wave watch prints the same lines from the loop and cycle channels"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestWaveWatch_PrintsTheSameLinesFromChannels' ./cmd/evolve"
  - criterion: "a live loop.lost ends the watch with its dedicated code, and a stale or historical loss never exits non-zero"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestWaveWatch_ALostLoopExitsFour|TestWaveWatch_AStaleOrHistoricalLossNeverExitsFour' ./cmd/evolve"
---

# Eval: wave watch lost-loop exit

> Scout slug of cycle 2739. The behaviors are the same as `e12-wave-watch-channel-lines.md`; this file carries the scout slug name that the audit looks up. Source incident: the audit of cycle 2739 (M1), which found no eval under the slug name.
