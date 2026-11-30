---
score_cap:
  - criterion: "Evidence add and issue check agree: after add, check finds nothing for each Test name, tracked path and random token"
    max_if_missing: 3
    evidence: "cd go && go test -count=1 -run '^TestScan_AddAndCheckAgree$' ./internal/incidentbundle"
  - criterion: "redact.Scan flags at least 9,990 of 10,000 random tokens of 40 characters"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestScan_FlagsRandomTokens$' ./internal/redact"
  - criterion: "Each secret pattern of redact.go still redacts through Scan"
    max_if_missing: 3
    evidence: "cd go && go test -count=1 -run '^TestScan_EverySecretPatternStillRedacts$' ./internal/redact"
  - criterion: "The account segment becomes [ACCOUNT] in the copy and in source_address, and source_sha256 stays the raw digest"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^TestScan_ReplacesEachAccountForm$' ./internal/redact && go test -count=1 -run '^TestScan_RedactsTheAccountName$' ./internal/incidentbundle"
  - criterion: "No Test name in go/ is flagged, and random tokens are caught at add and at check"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestScan_PassesEveryTestNameInGo|TestScan_RandomTokensAreCaughtAtAddAndAtCheck)$' ./internal/incidentbundle"
  - criterion: "The issue CLI reaches Scan from add and from check"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestRunIssue_AddRedactsWhatCheckFlags|TestRunIssue_CheckFlagsATokenPlantedInACopy)$' ./cmd/evolve"
  - criterion: "The capture keeps the bytes of a clean source (ADR-0175 decision 3)"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run '^TestScan_KeepsTheContentOfACleanSource$' ./internal/incidentbundle"
---

# Eval: One redaction rule, redact.Scan, for evidence add and issue check

> Pins plan decisions D21 and D22 of the incident retrospective (I15). Evidence add redacted with
> Secrets only, and issue check also ran the entropy rule, so check flagged 30,842 of 37,762 Test names
> in go/ and add let 10,000 of 10,000 random tokens through. One function, redact.Scan, now serves both,
> exempts a run that parses as a path, a word identifier, a hex digest or a UUID, and replaces the
> account segment with [ACCOUNT]. Source incident: wave 194 bundles (cycle 2725 lane).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| agreement | add then check is clean for names, paths and tokens | 3/10 | `TestScan_AddAndCheckAgree` |
| token bar | at least 9,990 of 10,000 random tokens flagged | 4/10 | `TestScan_FlagsRandomTokens` |
| secret patterns | each pattern still redacts | 3/10 | `TestScan_EverySecretPatternStillRedacts` |
| account | the account becomes [ACCOUNT], raw digest kept | 4/10 | `TestScan_RedactsTheAccountName` |
| test names | 0 of 37,762 Test names flagged | 4/10 | `TestScan_PassesEveryTestNameInGo` |
| caller | the CLI reaches Scan | 4/10 | `TestRunIssue_AddRedactsWhatCheckFlags` |
| content kept | a clean source is copied byte for byte | 5/10 | `TestScan_KeepsTheContentOfACleanSource` |
