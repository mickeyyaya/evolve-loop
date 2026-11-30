# internal/redact

> Plan: [incident knowledge base](../../plans/incident-knowledge-base-2026-11.md), decisions D13, D21 and D22.

## Purpose

`internal/redact` is the one home of the redaction rule. The pane trust boundary and the incident evidence bundle both call it. Two rules can drift apart, so the repository keeps one.

## The one rule

`Scan` is the one rule. The `add` command (`evolve issue evidence add`) and the `check` command (`evolve issue check`) both call it. A copy that `add` writes is a fixed point of `Scan`, so `check` finds nothing in it.

`Scan` returns the redacted text and one `Finding` for each replacement. It runs three stages in order:

1. **Account.** The account segment of `/Users/<name>/`, `/home/<name>/` and `-Users-<name>-` becomes `[ACCOUNT]`.
2. **Secret.** `Secrets` replaces each secret-shaped string with `Token`.
3. **Entropy.** A run of 32 or more base64 characters with 4.0 bits or more for each character becomes `Token`. A run that parses as plain text stays.

## Parse exemption

A run parses as plain text in one of these cases. A random token matches none of them.

| Shape | Rule |
|---|---|
| Hex digest | Pure hex of 40 or 64 characters. |
| UUID | The 8-4-4-4-12 hex form. |
| Go test name | `Test`, `Benchmark`, `Fuzz` or `Example`, then an uppercase letter, a digit or an underscore. |
| Segmented run | Each `/` segment is plain. A segment is plain when each part between `-` and `_` is a word sequence, or has 10 characters or fewer in one case. |
| Path segment | In a run that has a `/`, a segment of lowercase letters and digits is plain. |

A word sequence is a chain of words with three or more letters, an acronym of two or more capitals, and digit groups. `ValidatorInitialization2Base64` is a word sequence. `Zq8Xv3Lp` is not.

The fixed counts of the test `TestScan_FlagsRandomTokens` hold the bar: at least 9,990 of 10,000 random tokens of 40 characters are flagged. A probe of 100,000 tokens let 4 pass. The tree of `go/` has 0 flagged Test names.

## Design

- **Leaf.** The package imports the standard library only. `panetrust` and `evidencex` import it.
- **`EntropyRuns`.** It lists the runs that the entropy stage of `Scan` replaces. It shares the one predicate with `Scan`, so the two cannot differ.
- **Raw digest.** `source_sha256` stays the digest of the raw source. Only the copy and `source_address` change.
- **Clean source.** A source with no finding is copied byte for byte (ADR-0175, decision 3).
- **RE2.** All patterns are RE2, so no input causes a backtracking blowup.

## Invariants

- The enforced apicover gate lists the package, and `apicover_named_test.go` names each export.
- `panetrust.RedactSecrets` and `redact.Secrets` return the same text for the same input.
- A second `Scan` of a result changes nothing and reports no finding.
- The path exemption accepts a lowercase hash inside a path. A secret that is pure lowercase hex and stands inside a path is not flagged. Run `Secrets` patterns for such a secret.
