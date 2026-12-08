# Option 3 — Add a Go check for auto mode in a follow-up cycle

All quantified claims cite `assumptions-and-evidence.md`.

## What changes, for whom

File one follow-up inbox item for the Go bridge. The item makes `evolve doctor` report any profile or manifest that selects the `auto` permission mode (E4, E5).
Release 2.1.339 says the built-in safety check of auto mode is ending, and it changes when auto mode asks or refuses (E6).
No persona changes. The check lives in code, not in a prompt.

## Causal chain to the goal metric

Today `profile.go` accepts `auto` as a valid `permission_mode`, and the manifest maps it (E4). No profile selects it (E5).
A deterministic check can fail fast if a future profile selects `auto` while its safety check changes under the CLI.
The check costs zero prompt tokens.

## Quantified expected effect

0 persona edits (E10).
0 prompt bytes added (E4).
0 live failures prevented today, because no profile uses `auto` (E5).

## Cost and time to effect

Cost: one Go build cycle with a caller proof and a reachability test (E11).
Time to effect: after triage of the follow-up item.

## Top two risks

1. The build floor rejects a guard with no live target as dead code. Early detection: caller proof at the build handoff (E5).
2. The check blocks a deliberate later use of `auto`. Early detection: the check reports at warning level first, and a test pins the level.
