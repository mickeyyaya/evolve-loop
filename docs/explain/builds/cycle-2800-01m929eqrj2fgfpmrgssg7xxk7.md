# Build Explanation — Cycle 2800

## Build Binding
- Cycle: 2800
- Base SHA: aef0597379074065a64367ad55aa4b06aa0b689a

## Summary
A build phase can now make three stop_review rounds without a build floor step. The fourth round is refused. The cycle escalates with failure class capability, and it keeps its worktree and its item ids.

## Rationale
Cycle 2789 ran seven stop_review rounds in 2.7 hours and held a lane slot for 3.7 hours without a ship. The reviewer judged each round on its own, so no rule bounded the loop. A per-phase round window that a floor step resets bounds the loop without a cap on real progress.

## Changed Areas
- `go/internal/bridge/stopreview_cap.go` — new file. It holds the round window, the floor-step count, the refusal verdict, the signal and the lane item reader.
- `go/internal/bridge/driver_tmux_wait_checkpoint.go` — a build round passes through the cap before the reviewer. A refused round never reaches the reviewer.
- `go/internal/bridge/driver_tmux_wait_state.go` — the wait state holds the round window and the refused rounds.
- `go/internal/bridge/driver_tmux_wait_closeout.go` — the closeout builds the escalation report and adds the class, rounds, worktree and items when the cap refused a round.
- `go/internal/bridge/tmux_repl_report.go` — the report type has four optional fields. One writer serves both report paths.
- `go/internal/bridge/launchoutcome/cause.go` — adds the timeout cause `stop_review_cap` and lists it as known, so the marker of a capped build exit survives parsing.
- `go/internal/bridge/driver_tmux_wait_diagnostic.go` — the diagnostic selects `stop_review_cap` when the cap refused a round, so the capped exit is told apart from a plain review stop.
- `go/internal/bridge/launchoutcome/classify.go` — a launch outcome with cause `stop_review_cap` carries no artifact-timeout sentinel, so the loop does not retry the capped exit as an infra teardown.
- `docs/architecture/signal-codes.md` — the row of the new signal code, in sorted place.

## Design Decisions
The window counts rounds since the last floor step of the same cycle. Floor steps come from the signal center, so the cap needs no new channel. The refusal uses the existing stop verdict, so the existing closeout writes the report and the driver exits with the artifact timeout code. Other phases keep their own policy.

## Verification
- `go/internal/bridge/stopreview_cap_test.go`: eight `TestStopReviewCap_*` tests cover the refusal, the reset, the carry and the signal.
- `go/internal/bridge/stopreview_cap_named_test.go`: two unit tests cover the window and the code name.
- `go/internal/bridge/stopreview_cap_closeout_test.go`: three tests cover the cause on the capped exit marker, the plain review stop and the host record of the lane items.
- `go/internal/bridge/stopreview_cap_branches_test.go`: two tests cover the item reader and the report writer.
- `go/internal/bridge/launchoutcome/cause_test.go`: two `TestStopReviewCap_*` tests cover the known cause, the capped exit and a plain review stop.
- `go/acs/cycle2800/predicates_test.go`: the six predicates `TestC2800_001` to `TestC2800_006` run these paths.

## Compatibility
A report from a non-capped escalation has no new field, because each new field is omitted when empty. The constants and wire formats of other signals stay as they were.

## Limitations
The floor-step count reads the bounded recent buffer of the signal center. A floor step that the cap does not see, for example one that the buffer evicted before the next round, does not reset the window. The round count then stays high, and the cap can refuse a round that follows real floor progress. This false refusal escalates the cycle with its work kept, but it stops a build that was making progress.
