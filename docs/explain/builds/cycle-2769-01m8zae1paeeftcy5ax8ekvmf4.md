# Build Explanation — Cycle 2769

## Build Binding
- Cycle: 2769
- Base SHA: c7b989283ebc153a24c6dd895c9a1cfc809c59af

## Summary
When `evolve sync-main` commits inbox stamps at local `main_source`, it carries the pre-sync green strong verdict record to the new head. The carry runs only when every changed path lies under `.evolve/inbox/` and the pre-sync head has a green strong record covering `LocalPack`.

## Rationale
At a local boundary, `stampLanding.keepAll` commits tracked `.evolve/inbox/` edits after the base commit already passed `LocalPack`. The new head lacked `.evolve/local-ci/<sha>.json`, so `evolve wave next` refused to launch (`S3-D22`). Checking an inbox-only tree diff before carrying the parent record avoids re-running the local floor for inbox edits while blocking inheritance on code changes.

## Changed Areas
- `go/internal/integration/localci.go` — adds `LocalCI.CarryBoundary` to validate the parent record through `LocalCI.Read` and atomically link a green `BoundaryProfile` record onto the new head.
- `go/cmd/evolve/cmd_syncmain.go` — records pre-sync `HEAD`, runs `carryLocalBoundaryRecord` after `stampLanding.keepAll` on `MainSourceLocal`, and checks `onlyInboxPaths` on `git diff --name-only -z --no-renames`.

## Design Decisions
- Reused `LocalCI.Read`, `BoundaryProfile`, and `publishVerdict` with `os.Link` in `go/internal/integration/localci.go` instead of duplicating validation or file staging in `cmd/evolve`.
- Checked `git diff --name-only -z --no-renames <before> <head>` against `inboxstamps.Pathspec` (`".evolve/inbox/"`) rather than trusting commit subjects or assuming hooks made no other edits.
- Left `go/cmd/evolve/cmd_wave_next.go` unchanged because `statusLocalMainCI` and `LocalPeek` already accept `BoundaryProfile` through `strongProfiles`.

## Verification
Tests in `./internal/integration`, `./cmd/evolve`, and `./acs/cycle2769` cover all cases. They verify green carries, no-stamp no-ops, hook edits, intermediate code commits, invalid parents, and `wave next` readiness.

## Compatibility
`VerdictRecord` schema `evolve.local-ci/1`, `BoundaryProfile` (`"boundary"`), and GitHub `syncFromOrigin` behavior stay unchanged.

## Limitations
Only local `sync-main` commits carry a strong parent record. Any non-inbox change or non-green, lane, partial, or missing parent record leaves the new head without a record.
