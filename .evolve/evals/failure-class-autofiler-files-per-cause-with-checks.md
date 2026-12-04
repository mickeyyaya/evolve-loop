---
score_cap:
  - criterion: "Two failures with different fingerprints in one class file two items, each with its failing check names and error lines"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run 'TestFailureClassCause_TwoFingerprintsOfOneClassFileTwoItemsEachWithItsChecksAndErrorLines|TestFailureClassItem_' ./internal/core"
  - criterion: "An item filed after the run dirs are removed still carries the cause text"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestFailureClassCause_AnItemFiledAfterTheRunDirsAreRemovedStillCarriesTheCauseText' ./internal/core"
  - criterion: "A recurrence-1 class with no readable cause files no item, and a cause-free class still files at the console floor"
    max_if_missing: 5
    evidence: "cd go && go test -count=1 -run 'TestFailureClassCause_ACauseFree' ./internal/core"
---

# Eval: The failure-class autofiler files one item per cause

> Pins the per-fingerprint filing of the failure-class autofiler. Each distinct exact fingerprint of a class files its
> own item, and the item copies the failing check names and the first error lines at filing time, so the evidence
> survives garbage collection of the run dir. A recurrence-1 class with no readable cause files nothing.
> Source incident: console triage of 2026-12-04, where 4 of 6 auto-filed class items had no files, no checks and several merged causes.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| per-fingerprint items | two fingerprints in one class file two items with checks and error lines | 4/10 | `go test -run TestFailureClassCause_TwoFingerprints… ./internal/core` |
| evidence survives gc | the item carries the cause after run dirs are removed | 5/10 | `go test -run TestFailureClassCause_AnItemFiledAfter… ./internal/core` |
| no-cause skip | recurrence 1 and no readable cause files nothing | 5/10 | `go test -run TestFailureClassCause_ACauseFree ./internal/core` |
