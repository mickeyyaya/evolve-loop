---
score_cap:
  - criterion: "A session gone while the prompt is pasted ends the run as pane_lost"
    max_if_missing: 6
    evidence: "cd go/internal/bridge && go test -count=1 -run '^TestRunTmuxREPL_ASessionRemovedWhileThePromptIsPastedEndsAsPaneLost$' ."
  - criterion: "A session removed during a busy wait ends the run as pane_lost within 2 ticks"
    max_if_missing: 6
    evidence: "cd go/internal/bridge && go test -count=1 -run '^TestRunTmuxREPL_ASessionRemovedDuringABusyWaitEndsAsPaneLostWithinTwoTicks$' ."
  - criterion: "A LIVENESS_PANE_STAGNANT edge followed by a missing session ends the run as pane_lost within 2 ticks"
    max_if_missing: 6
    evidence: "cd go/internal/bridge && go test -count=1 -run '^TestRunTmuxREPL_AStagnantEdgeThenAMissingSessionEndsAsPaneLostWithinTwoTicks$' ."
  - criterion: "Every git call the wait of a correction builder makes carries a deadline, so a hung git cannot hold the wait before its pane-loss check"
    max_if_missing: 7
    evidence: "cd go/internal/bridge && go test -count=1 -run '^TestRunTmuxREPL_EveryGitProbeOfAWaitingCorrectionBuilderIsBoundedSoAGoneSessionIsStillSeen$' ."
---

# Eval: A builder whose tmux pane dies ends the run as pane_lost

> Pins the contract that every wait for a builder pane that a lane can change ends within 2 ticks with the pane_lost cause once the tmux session is gone. Source incident: the P1c fix run of 2026-12-07 stalled 45 minutes with LIVENESS_PANE_STAGNANT and no session (inbox item builder-pane-death-is-detected-and-ends-the-run, cycle 2854).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| paste | Paste into a gone session is pane_lost | 6/10 | `go test -run TestRunTmuxREPL_ASessionRemovedWhileThePromptIsPastedEndsAsPaneLost` |
| busy-wait | Busy wait ends in 2 ticks | 6/10 | `go test -run TestRunTmuxREPL_ASessionRemovedDuringABusyWaitEndsAsPaneLostWithinTwoTicks` |
| p1c-edge | Stagnant edge then loss ends in 2 ticks | 6/10 | `go test -run TestRunTmuxREPL_AStagnantEdgeThenAMissingSessionEndsAsPaneLostWithinTwoTicks` |
| bounded-probe | Every git call in the wait has a deadline | 7/10 | `go test -run TestRunTmuxREPL_EveryGitProbeOfAWaitingCorrectionBuilderIsBounded` |
