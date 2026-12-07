---
score_cap:
  - criterion: "A catalog refresh leaves no older-generation model in the agy deep and top fallback chains"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2826_00[1-5]' ./acs/cycle2826"
  - criterion: "Current-generation and unrelated-family fallbacks survive the filter in order"
    max_if_missing: 6
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2826_00[26]' ./acs/cycle2826"
  - criterion: "Manifest default_model names no model older than its resolved model_tier_map"
    max_if_missing: 5
    evidence: "cd go && go test -tags acs -count=1 -run 'TestC2826_00[78]' ./acs/cycle2826"
  - criterion: "cli_routing is unchanged"
    max_if_missing: 4
    evidence: "cd go && go test -tags acs -count=1 -run TestC2826_009 ./acs/cycle2826"
---

# Eval: Fallback lists hold only latest models

> Pins the operator decision of 2026-10-21: a within-tier fallback steps only to a
> current-generation model. The agy deep and top chains named Gemini 3.1 Pro and
> Gemini 3.5 Flash after a Gemini 4 primary, and both agy manifests defaulted to
> gemini-3.5-flash. Source incident: cycle 2826 (inbox item fallback-lists-hold-only-latest-models).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| refresh-filter | no older model in deep/top chains after MergeFallbacks and Commit | 6/10 | `go test -tags acs -run 'TestC2826_00[1-5]'` |
| preservation | current-generation and unparseable entries keep their order | 6/10 | `go test -tags acs -run 'TestC2826_00[26]'` |
| manifest-default | default_model not older than the tier map | 5/10 | `go test -tags acs -run 'TestC2826_00[78]'` |
| routing | no cli_routing change | 4/10 | `go test -tags acs -run TestC2826_009` |
