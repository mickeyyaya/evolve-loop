# Build Explanation — Cycle 2854

## Build Binding
- Cycle: 2854
- Base SHA: 7c481c7ded6edc5e0bca57275b0233aaa2c3bd0f

## Summary
Each git call in the wait of a correction builder now has a 30 second deadline. A hung git cannot hold the wait before its pane-loss check. A prompt paste into a gone session also ends as pane_lost.

## Rationale
The wait loop runs the completion detector before the pane-loss check. The detector of a correction builder runs git rev-parse and git status with no deadline. A git call that hangs holds the loop, so a gone session is never seen. This is the most likely cause of the 45 minute P1c stall. The paste path also reported a transient timeout with no cause, and the busy and stagnant-edge waits already ended within two ticks. The boot wait in driver_tmux_boot.go is a protected path and stays with the console.

## Changed Areas
- `go/internal/bridge/completion.go` — a deadline helper bounds the git evidence probe.
- `go/internal/bridge/completion_worktree.go` — the worktree status probe uses the same deadline.
- `go/internal/bridge/driver_tmux_waitprobe_bound_test.go` — a test proves that each git call in the wait has a deadline.
- `go/internal/bridge/driver_tmux_dispatch.go` — a failed paste checks the tmux session and writes the pane_lost cause marker when the session is gone.
- `go/internal/bridge/driver_tmux_panedeath_test.go` — tests remove the session during the paste, during a busy wait, and after a stagnant edge.
- `go/acs/cycle2854/predicates_test.go` — predicates that run these tests.

## Design Decisions
The paste path writes the same marker line as the other waits. No new cause code and no new exit code exist. A live session keeps the transient behavior.

## Verification
The bounded-probe test fails before the change and passes after it. The pane-loss tests pass.

## Compatibility
The exit code stays ExitArtifactTimeout. Only the cause code changes, from artifact_timeout to pane_lost.

## Limitations
The boot wait still polls a gone session to its 60 second deadline until the console fixes it. Four codex manifest tests in the bridge package fail on model-name data. They are unrelated to this change.
