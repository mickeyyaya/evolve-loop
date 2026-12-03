# Build Explanation — Cycle 2749

## Build Binding
- Cycle: 2749
- Base SHA: f356e0fa4948e9b12ad8432b47fdf74ab9a4732a

## Summary
The repo-contract suite now enforces that every file in `go list` `IgnoredGoFiles` carries a `//go:build` line or an allowlist entry with a reason.

## Rationale
Go treats a trailing OS or architecture token in a file name as a build constraint and drops the file silently. Checking `go list -json ./...` catches untagged files before merge. Storing exceptions in JSON separates data from guard logic and avoids a feature flag.

## Changed Areas
- `go/internal/repocontract/ignored_go_files_allowlist.json` — adds the allowlist data file with non-empty reasons for `cmd/evolve/cmd_loop_detach_sid_linux_test.go`, `cmd/evolve/cmd_loop_detach_sid_darwin_test.go`, `internal/term/term_linux.go`, and `internal/term/term_darwin.go` so the guard passes on both Darwin and Linux hosts.

## Design Decisions
The guard uses `go list -json ./...` instead of custom filename suffix parsing because the Go toolchain is the authority on ignored files. It clears `GOFLAGS` before `go list` so fixture modules without a `vendor` directory work cleanly. The allowlist keys files by module-relative path instead of bare file name so an accidental duplicate name in another package still fails.

## Verification
`go test -count=1 ./internal/repocontract/...`, `go test -tags acs -count=1 ./acs/cycle2749`, and `go vet ./internal/repocontract/...` pass after the final edit.

## Compatibility
`repocontract.Packages()` already includes `./internal/repocontract/...`, so the commit-gate pack runs the new guard automatically without schema or API changes.

## Limitations
The guard inspects files that `go list` ignores on the current host platform. Unused allowlist entries for other platforms remain unchecked until that OS runs the suite.
