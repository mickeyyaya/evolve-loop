# internal/cli/inboxcmd

> The plan of record is [split-cmd-evolve-2026-11.md](../../plans/split-cmd-evolve-2026-11.md), step 1.

## Purpose

`internal/cli/inboxcmd` holds the `evolve inbox` verb group and the `evolve inbox-mover` verb. The group moved out of `go/cmd/evolve` so that a lane which edits an inbox verb does not hold the admission cell of `package main`.

## Design

- `Run(args, stdin, stdout, stderr, deps)` dispatches the verb. `RunMover(args, stdin, stdout, stderr, deps)` runs `inbox-mover`.
- `go/cmd/evolve/cmd_inbox.go` is the only inbox file left in `main`. It builds `Deps` from the functions of `main` and calls `Run` and `RunMover`.
- `Deps` has six fields: `QueueGate`, `LaneForbidden`, `PrintVerbJSON`, `HumanWriter`, `CheckRootHasEvolve` and `NewSignalCenter`. Each field is a function that only `main` can build. `Run` and `RunMover` pass the `Deps` value down to verbs and helpers, with no package global.
- The flag helpers `TakeFlagValue` and `TakeProjectRoot` live in `cmd/evolve/cmdutil`, because `main` and this package both use them.
- `main` calls five exported functions: `ReconcileConsumedFingerprints`, `ReconcileConsumedBindings`, `CheckInboxTrailerBytes`, `ReadInboxItemObject` and `SplitForbidden`.

- `intakeItem` is the one intake of the verb `inbox add` and of the filer of the request channel. It takes the inbox lock (`.bump.lock` of `inboxfile`), checks the overlap, and files the item. It returns the result or a typed error.
- An item fault is a `*RefusedError`, which wraps `agentrequest.ErrItemRefused` and the cause (for example `*inboxcurator.OverlapError`). Any other error is a fault of the pipeline. Only `intakeFailure` of the verb maps the error to an exit code. A replay of the same `source` and id returns the item that exists.
- The host functions come from `intakeInput`, so the filer works in the cycle process without CLI dispatch state.
- `NewFiler(deps, stderr)` returns an `agentrequest.FileFunc`, and `cmd/evolve` wires it into the channel. The filer files an item with the origin `cycle` and a `source`. A `*RefusedError` is a fault of the item. Its cause has no advice for the flags of the verb.

- `inbox list` names the project root that it resolved. A caller in a linked worktree can read a populated list from a root that it did not mean. The text form prints `root: <path>` before the count.
- The `--json` form keeps stdout as a bare array, so a consumer of the array does not break. The line `root: <path>` goes to stderr.
- `inbox curate` writes `.evolve/inbox-curator-seen.json` with `atomicwrite.JSON` when publishing (`--apply`, `--event` or `--follow`). Load, prune and save take no lock. Two concurrent runs can lose one digest, which causes at most one extra repeat signal and never a torn file.

## Invariants

- At `local`, `inbox curate` runs no `gh` command (S3-D27, slice S3c). `openPRMatcherWith` resolves the main source first. At `local`, no item has an open pull request. A source that does not resolve prints `WARN open-pr lookup skipped` and runs no `gh` command. At `github`, the lookup is the `gh pr list` of today. Pinned by `TestInboxCurateAtLocalRunsNoGhCommand`, `TestInboxCurateAtGitHubStillListsTheOpenPullRequests` and `TestInboxCurateWarnsAndRunsNoGhCommandWhenTheSourceDoesNotResolve`.

- The exit codes and the output of each verb are the same as before the move (`TestC2503_003_TheInboxVerbBehavesTheSameThroughTheProductionBinary`).
- Only the shim stays among the non-test `cmd_inbox*.go` files of `main` (`TestC2503_002_OnlyTheShimRemainsAmongTheNonTestInboxFilesOfMain`).
- The package tests use `testDeps` in `host_test.go`. The tests that need the real queue gate stay in `main` and go through the shim (`cmd_inbox_live_lane_test.go`).
