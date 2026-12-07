---
score_cap:
  - criterion: "ClassifySeat names a live seat that waits on the verification lock waiting-on-lock and keeps blocked without the note"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'TestSeatHealth_ClassifySeatNamesAWaitOnTheVerificationLock|TestSeatHealth_TheWaitingStateIsNamedWaitingOnLock' ./internal/bridge/panestream"
  - criterion: "The wave status seat reader reads the pane tail: the wait note gives waiting-on-lock, no note and no output gives blocked"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestWaveStatus_SeatHealth_ASeatWhoseTailShowsTheLockWaitNoteReadsWaitingOnLock|TestWaveStatus_SeatHealth_ASeatWithNoNoteAndNoOutputReadsBlocked' ./cmd/evolve"
  - criterion: "The text of wave status prints the waiting label for such a seat"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'TestWaveStatus_SeatHealth_TheTextStatusPrintsTheWaitingLabelForSuchASeat' ./cmd/evolve"
---

# Eval: Seat health labels a lock wait as waiting

> Pins the seat health label of an agy seat that waits at the host verification lock. Before the fix, `ClassifySeat` mapped every live seat with `Busy=false` to `blocked`, so a seat in the verification queue looked stuck. The wait note comes from `verifylock` (`waiting ... for the host verification lock`). Source: cycle 2831, inbox item `seat-health-labels-lock-wait-as-waiting`.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| classifier | waiting-on-lock state and its precedence | 6/10 | `go test -run TestSeatHealth_ClassifySeatNamesAWaitOnTheVerificationLock ./internal/bridge/panestream` |
| reader | pane tail with the note reads waiting-on-lock; no note stays blocked | 7/10 | `go test -run TestWaveStatus_SeatHealth_ASeatWhoseTailShowsTheLockWaitNoteReadsWaitingOnLock ./cmd/evolve` |
| output | text status prints the label | 7/10 | `go test -run TestWaveStatus_SeatHealth_TheTextStatusPrintsTheWaitingLabelForSuchASeat ./cmd/evolve` |
