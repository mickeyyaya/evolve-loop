# Build Explanation — Cycle 2725

## Build Binding
- Cycle: 2725
- Base SHA: 0952775e099c4ae475cfa603a7a3a4d4f6b7deb9

## Summary
Evidence add and issue check now use one redaction rule, `redact.Scan`. The rule replaces the account name, secrets and random runs. It exempts runs that parse as plain text, so a Test name no longer fails the check.

## Rationale
Add used `Secrets` only, and check also ran the entropy rule. Check flagged 30,842 of 37,762 Test names, and add let all 10,000 random tokens through. One function that both commands call removes the disagreement. A test of word shape cannot separate Test names from random tokens at the bar of 9,990 of 10,000. A grammar can.

A run is plain when it is a hex digest, a UUID or a Go test name. A chain of plain segments and parts is also plain. A probe of 100,000 random base64url tokens let 4 pass. The probe used no other alphabet, so the figure does not cover hex or single-case tokens.

## Changed Areas
- `go/internal/redact/redact.go` — adds `Scan`, `Finding` and the kind names. Keeps `Secrets` and `EntropyRuns`, which now share the parse exemption. The account stage is new.
- `go/internal/incidentbundle/bundle.go` — `Add` copies the result of `Scan`, redacts `source_address`, and keeps `source_sha256` as the raw digest. `Check` reports each finding of `Scan`.
- `go/internal/redact/apicover_named_test.go` — names the new exports.
- `docs/architecture/packages/internal-redact.md` — states the one rule, the exemption table and the limit of the path exemption.
- `docs/architecture/packages/internal-incidentbundle.md` — states that `Add` and `Check` use `Scan`.

## Design Decisions
`EntropyRuns` stays exported, because a shipped predicate of cycle 2496 calls it. It shares `isRandomRun` with `Scan`. The Go test name shape is exempt by shape, because test names use one- and two-letter words that no length rule accepts.

## Verification
The tests of `go/internal/redact`, `go/internal/incidentbundle` and `go/cmd/evolve` cover the add and check agreement. They also cover the 10,000 random tokens, each secret pattern, each account form and the CLI. Both packages are at 100% function coverage. The ACS predicates of cycle 2725 and the shipped predicates of cycle 2496 pass.

## Compatibility
The manifest schema is unchanged. The `redactions` field now counts the findings of `Scan`, and `source_address` has `[ACCOUNT]` in place of the account name. A copy from before this change passes `check`, unless it holds an account name.

## Limitations
The parse exemption passes four more shapes, so a secret of one of these shapes is not flagged:
- a lowercase alphanumeric path segment, which includes a lowercase hex secret inside a path;
- a run of one letter case, lowercase or uppercase, with digits;
- a run that starts with `Test`, `Benchmark`, `Fuzz` or `Example`, and then holds an uppercase letter, a digit or an underscore;
- a chain of word-shaped parts.

The explicit secret patterns still redact each of these shapes when the pattern matches.
