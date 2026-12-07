---
score_cap:
  - criterion: "A check whose hash changed between hand-off and audit is not held out"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'HeldOutShare_ACheckWhoseHashChanged' ./internal/qualitypanel"
  - criterion: "A check inside the builder write scope, or written by the builder, is not held out"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run 'HeldOutShare_ACheckInsideTheBuilderWriteScope|HeldOutShare_ACheckWrittenByTheBuilder|HeldOutShare_AScopeNamesADirectory|HeldOutShare_ADotDotPath' ./internal/qualitypanel"
  - criterion: "TQ4 reading is Wilson over all checks and TQ4 stays at stage shadow"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run 'HeldOutShare_TheReadingIsTQ4|HeldOutShare_NoChecks' ./internal/qualitypanel"
  - criterion: "Every function of heldout.go is at 100% coverage"
    max_if_missing: 7
    evidence: "cd go && go test -tags acs -count=1 -run TestC2842_004 ./acs/cycle2842"
---

# Eval: TQ4 held-out share measurement

> Pins the pure measurement `MeasureHeldOutShare` in `go/internal/qualitypanel` (inbox item
> `held-out-acceptance-share`, plan component Q10, spec `docs/architecture/llm-quality-indexes.md` section 7 TQ4).
> A check is held out when a phase other than the builder wrote it, it is outside the builder write scope,
> and its hash at audit equals its hash at hand-off. Source incident: cycle 2842 (no hash comparison existed).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| changed-hash | A rewritten check is not held out | 6/10 | `go test -run HeldOutShare_ACheckWhoseHashChanged` |
| builder-scope | In-scope and builder-written checks are not held out | 6/10 | `go test -run HeldOutShare_ACheckInsideTheBuilderWriteScope` |
| shadow-stage | TQ4 stays at shadow, registry unchanged | 7/10 | `go test -run HeldOutShare_TheReadingIsTQ4` |
| full-coverage | heldout.go functions at 100% | 7/10 | `go test -tags acs -run TestC2842_004 ./acs/cycle2842` |
