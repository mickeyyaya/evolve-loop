---
score_cap:
  - criterion: "The S3-T9 row of the test table names two slices: S3c for the proof half and one more slice for the ship half"
    max_if_missing: 5
    evidence: "awk -F'|' '/^\\| S3-T9 /{n=gsub(/S3[a-z]/,\"&\",$5); found=1; ok=(n>=2)} END{exit !(found&&ok)}' docs/architecture/local-first-s3.md"
  - criterion: "A slice row of section 9 other than S3c lists S3-T9 in its Tests cell, so the ship half has an owner"
    max_if_missing: 5
    evidence: "grep -Eq '^\\| (\\*\\*)?S3[abdefg-z](\\*\\*)? \\|.*S3-T9([^0-9]|$)' docs/architecture/local-first-s3.md"
  - criterion: "The S3c row keeps S3-T9 and stays the owner of the proof half"
    max_if_missing: 4
    evidence: "grep -Eq '^\\| S3c \\|.*S3-T9([^0-9]|$)' docs/architecture/local-first-s3.md"
---

# Eval: S3-T9 ship half has an owning slice

> Pins acceptance 1 of the inbox item: the S3 spec names the slice that owns the ship half of S3-T9 (push and mainsync fetch at `local`). S3c built the proof half only, and S3d, S3e and S3f are built, so the owner is a slice that the spec does not name today. Acceptance 2 (TestMovedMainAtLocalRebasesWithoutFetch) is deferred by triage, because `landing/push.go` is a protected path. Source: cycle 2745.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| test-table-row | The S3-T9 row names a second slice | 5/10 | awk on the `| S3-T9 |` row |
| slice-table-row | A non-S3c slice row lists S3-T9 | 5/10 | grep on section 9 |
| proof-half-kept | S3c keeps S3-T9 | 4/10 | grep on the S3c row |
