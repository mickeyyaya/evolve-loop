---
score_cap:
  - criterion: "evolve land refuses a union-kept stale line and names the file, on --patch and --salvage"
    max_if_missing: 4
    evidence: "cd go && go test -count=1 -run '^(TestRunLand_AUnionMergeThatKeepsALineThePatchRemovesIsRefusedNamingTheFile|TestRunLand_ASalvageLeafWithAUnionKeptStaleLineIsRefusedNamingTheFile)$' ./cmd/evolve"
  - criterion: "a rebuild equal to its patch, and a keep-both union append, land with no refusal"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^(TestRunLand_ARebuildThatEqualsThePatchPassesWithNoRefusal|TestRunLand_AUnionAppendOnAnAppendOnlyListIsNotRefused)$' ./cmd/evolve"
  - criterion: "the tracked .gitattributes names the CHANGELOG.md union rule with git applying it"
    max_if_missing: 7
    evidence: "git check-attr merge -- CHANGELOG.md | grep -q ': merge: union'"
---

# Eval: land refuses a rebuild that differs from its patch

> Pins the rebuild check of `evolve land`: a 3-way apply under `merge=union` can keep a line that the patch removes with no conflict marker. The source incident is the 2026-12-01 rebuild of unit S3a (`docs/incidents/2026-12-01-a-three-way-apply-merged-a-package-spec-wrong-with-no-conflict-marker.md`), cycle 2747.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| silent-keep | refusal names the file on both land paths | 4/10 | `go test -run TestRunLand_A...Refused... ./cmd/evolve` |
| over-refusal | clean rebuild and union append still land | 6/10 | `go test -run TestRunLand_ARebuild...|TestRunLand_AUnionAppend... ./cmd/evolve` |
| invisible-rule | CHANGELOG.md union rule is tracked | 7/10 | `git check-attr merge -- CHANGELOG.md` |
