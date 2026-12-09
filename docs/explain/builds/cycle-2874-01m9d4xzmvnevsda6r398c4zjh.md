# Build Explanation — Cycle 2874

## Build Binding
- Cycle: 2874
- Base SHA: 2752e9c359f9b1bc04a9f353202716fd49967ba2

## Summary
The command `evolve inbox show <id>` now names the state held-for-operator and the cycle for an item that a held cycle claimed. An item of a cycle without a hold record keeps its old output.

## Rationale
A held cycle claims its items under `processing/cycle-N`, so the pending list never contains them. The old code gave only a "not pending" line. The hold record `.evolve/landing/held/cycle-N.json` is the source of the state, so the command reads that record.

## Changed Areas
- `go/internal/cli/inboxcmd/cmd_inbox_show.go` — adds the held branch before the "not pending" fallback and splits the output writer so both branches share it.
- `go/internal/cli/inboxcmd/cmd_inbox_show_held_test.go` — covers the held branch and the not-held branch with a fixture hold record.

## Design Decisions
The held lookup uses the existing `ResolveDispatchState` and `heldproposal.ReadRecord`. No new package and no new exported symbol are added. A record with a status other than held-for-operator, for example approved, does not change the output.

## Verification
The Held tests of the inboxcmd package and the six ACS predicates of cycle 2874 pass. The native ACS suite reports red=0.

## Compatibility
The exit codes and the output of a pending item and of an item of a not-held cycle do not change.

## Limitations
The command does not show the hold reasons or the approval state of the cycle.
