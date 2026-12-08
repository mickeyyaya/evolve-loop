# Build Explanation — Cycle 2864

## Build Binding
- Cycle: 2864
- Base SHA: 0ebf20631f7ff3b0db2a88f706074d1e27b309ae

## Summary
The apicover Makefile targets run the helper through go run. They no longer write a binary or a directory list into BIN_DIR.

## Rationale
In a dev worktree, go/bin is a protected link, so mkdir and go build into it failed. go run builds in the Go temp directory and removes the output itself. This needs no override and no new setting.

## Changed Areas
- `go/Makefile` — apicover and apicover-check run the helper with go run. The package directory list is held in a shell variable instead of a file under BIN_DIR.

## Design Decisions
go run was chosen over a mktemp directory with a trap. The second option needs an rm in the recipe and keeps a cleanup path to maintain. Other targets keep BIN_DIR.

## Verification
The six predicates of cycle 2864 pass. They cover an unwritable BIN_DIR, a linked BIN_DIR, an unchanged go/bin and a still-failing false-green check.

## Compatibility
Targets, variables and output text are unchanged. Every other target still builds into BIN_DIR.

## Limitations
The helper compiles on each run, because no binary is cached.
