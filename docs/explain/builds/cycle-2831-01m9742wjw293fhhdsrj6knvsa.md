# Build Explanation — Cycle 2831

## Build Binding
- Cycle: 2831
- Base SHA: e5c10a75f6763ef7225993b47143ed0698f4fc61

## Summary
Seat health now classifies a live, non-busy seat whose tmux pane displays the verification lock wait note as `waiting-on-lock` instead of `blocked`. Both `wave status` JSON and text output report this state while keeping deliverable and dead-session precedence intact.

## Rationale
Reading the live pane through `bridgeSessionsDeps` avoids pane text in `panewatch` files. Reusing `verifylock.WaitNoteText` keeps the detector aligned with the lock note.

## Changed Areas
- `go/cmd/evolve/cmd_bridge_sessions.go` — adds `capturePane` to `bridgeSessionsDeps`, wires `bridgeSessionsCapturePane` in `defaultBridgeSessionsDeps`, and shares `runBridgeTmux` with `bridgeSessionsTmux`.
- `go/cmd/evolve/cmd_wave_status_seat.go` — captures the visible pane for live non-busy seats without a deliverable. It checks lines for `"waiting"` and `verifylock.WaitNoteText`, then sets `WaitingOnLock`.
- `go/internal/bridge/panestream/seathealth.go` — adds `SeatWaitingOnLock` (`"waiting-on-lock"`) and `SeatFacts.WaitingOnLock`, classifying `!Busy && WaitingOnLock` ahead of `SeatBlocked` and after deliverable and session-liveness checks.
- `go/internal/bridge/tmux.go` — exports `CapturePaneArgs` so `bridgeSessionsCapturePane` builds `tmux capture-pane -p -J` arguments from one shared definition.
- `go/internal/verifylock/verifylock.go` — exports `WaitNoteText` (`"for the host verification lock"`) and embeds it in `waiter.noteIfDue`.

## Design Decisions
`collectWaveSeatsWithDeps` skips `capturePane` when a seat is dead, busy, or already has a deliverable, avoiding extra tmux subprocesses while preserving classifier precedence. Using `CapturePaneArgs(session, 0, true)` reads the visible pane with `-J` line joining so wrapped lock-wait notices remain on one line. A nil `capturePane` field leaves `WaitingOnLock` false so existing test rigs remain valid without extra setup.

## Verification
Unit tests in `panestream`, `verifylock`, `bridge`, and `cmd/evolve`, plus all four `go/acs/cycle2831` predicates and the `evolve acs suite --cycle 2831` regression slice pass.

## Compatibility
Seats without the lock-wait note, seats with capture errors, and seats with unrelated `"waiting"` text continue to report `blocked`. Deliverables still outrank `waiting-on-lock` to report `idle`, and dead sessions still report `zombie` or `idle`.

## Limitations
Only the visible pane screen (`scrollback = 0`) is scanned, so a wait note scrolled completely above the visible viewport is not detected.
