---
score_cap:
  - criterion: "At local the ratchet-tighten dry-run step label names no pull request"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run TestC2837_001_LocalDryRunLabelNamesNoPullRequest ./acs/cycle2837"
  - criterion: "At github the ratchet-tighten dry-run step label is unchanged"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2837_002_GitHubDryRunLabelIsUnchanged|TestC2837_003_UndeclaredSourceDefaultsToTheGitHubLabel' ./acs/cycle2837"
---

# Eval: ratchet-tighten step label follows the resolved main source

> The boundary step ratchet-tighten was labelled "propose the tightened size-ratchet allowances as a pull request" by a constant. At local main the step takes ratchetLocalRound and opens no pull request, so the dry-run plan misdescribed it. The label must follow the resolved main source and keep the github text. Source incident: cycle 2837 inbox item boundary-ratchet-step-label-says-pull-request-at-local.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| local-label | no pull request wording at local | 6/10 | `go test -tags acs -run TestC2837_001 ./acs/cycle2837` |
| github-label | github text unchanged | 7/10 | `go test -tags acs -run TestC2837_002 ./acs/cycle2837` |
