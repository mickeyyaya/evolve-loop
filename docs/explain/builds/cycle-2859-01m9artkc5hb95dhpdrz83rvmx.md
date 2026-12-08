# Build Explanation — Cycle 2859

## Build Binding
- Cycle: 2859
- Base SHA: e0d291e2c79c86ca9d9a011e43fade1a37af31f0

## Summary
A `--writable-dir DIR` grant keeps new files only. The fence reverts an edit to an existing file under DIR. The warning now says so.

## Rationale
The old warning called a writer seat a read-only phase and hid the cause. One decision, new files only, avoids a wider grant.

## Changed Areas
- `go/internal/treefence/fence.go` — a writer gets writer wording and the rule line when a directory grant exists.
- `docs/architecture/cli-contract.md` — states the decision in one line.
- `docs/explain/builds/cycle-2859-01m9artkc5hb95dhpdrz83rvmx.md` — this document.

## Design Decisions
The rule text lives in one exported constant, `WritableDirRule`. Read-only phases keep their old wording.

## Verification
The treefence and agentcmd packages pass. The four cycle ACS predicates pass.

## Compatibility
The restored marker and the patch path format stay unchanged.

## Limitations
The fence does not keep an edit to an existing file under a directory grant.
