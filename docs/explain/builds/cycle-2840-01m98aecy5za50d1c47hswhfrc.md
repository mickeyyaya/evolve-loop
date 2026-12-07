# Build Explanation — Cycle 2840

## Build Binding
- Cycle: 2840
- Base SHA: 38d6db07b1f180c2005a31b05c100ac3026acf63

## Summary
A test child no longer receives a variable that is named like a credential. The projection sits in `ipcenv.GoTestEnv`, which `acsrunner.RunIn` already uses.

## Rationale
The incident of 2026-12-01 showed that a test child inherits each variable of the user shell. One home for the projection, `GoTestEnv`, fixes each caller at once. A second filter in `acsrunner` duplicates it.

## Changed Areas
- `go/internal/ipcenv/scrub.go` — adds `IsCredentialName` and makes `GoTestEnv` drop credential-named variables after the `EVOLVE_` scrub.
- `go/internal/ipcenv/credential_name_test.go` — pins the suffix rule, including the names that must stay (`_SECRETARY`, `_TOKENIZER_MODE`).
- `docs/incidents/2026-12-01-a-builder-test-printed-the-process-environment-with-live-api-keys.md` — records the class fix and what stays open.

## Design Decisions
A deny rule on the name suffix keeps the toolchain variables (`PATH`, `HOME`, `GOFLAGS`) with no list to maintain. An allowlist was rejected: a test child needs many unnamed variables. `ciparity.CIEnv` is already an allowlist, so it needed no change.

## Verification
`go test -count=1` of `ipcenv`, `acsrunner` and `ciparity` pass. The four predicates of `go/acs/cycle2840` pass.

## Compatibility
A test that reads a `*_TOKEN` or `*_API_KEY` variable from its parent now sees nothing. A test that needs one must set it itself.

## Limitations
The rotation of the keys is an operator action and the repository has no proof of it.
