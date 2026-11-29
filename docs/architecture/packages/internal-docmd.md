# internal/docmd

## Purpose

`internal/docmd` is the one reader of the Markdown rules that more than one doc gate shares. The STE linter, the named-test guard and the citation guard call it, each for the rules that it needs:

- All three gates read a generated region through `RegionEdge`.
- The STE linter and the citation guard read a fence and a heading through the same functions. So they skip the same code.
- The named-test guard and the citation guard walk the same docs of record. They keep a shrink-only baseline through the same contract.
- The named-test guard reads a fenced block too. So a backticked test name in a fenced example must name a test that exists.

## Design

- **Fence.** `FenceOpen` returns the marker of a line that opens a fenced block, or an empty text. A backtick fence has at least three backticks, and its info string holds no backtick, so the line ```` ```x``` ```` opens nothing. A tilde fence has at least three tildes. `FenceCloses` is true for a line that holds only the marker character, at least as many times as the opener. `Fence.Skips` is true for each line from the opener through the closer.
- **Region.** `RegionEdge` returns 1 for a comment line that begins a `GENERATED:` region, -1 for a line that ends one, and 0 for any other line. A comment with `BEGIN` and no `GENERATED:` is not a region.
- **Heading.** `Heading` reads an ATX heading of one to six hashes, with at most three spaces of indent. It returns the text without the closing run of hashes.
- **Scope.** `Record` is the one list of the docs of record. It holds `docs/architecture`, `docs/incidents`, `docs/conventions`, `docs/operations` and `skills`, each with the recursive mode. It also holds the files directly in `agents`. `Contains` tests a path against a list of scopes, and `Walk` lists the `.md` docs of a list of scopes, sorted. The citation guard adds `docs/plans` and `docs/research` to `Record`.

- **Baseline.** The doc guards share one shrink-only baseline contract. Each guard supplies only its fix hint.
  - `ParseBaseline` reads the file, which maps a doc path to sorted keys.
  - `Judge` splits a list of findings into those outside the baseline, the count of baselined findings and the stale rows.
  - `Verdict.Within` limits the stale rows to some docs.
  - `GrownAgainst` compares the disk baseline with the merge base copy. It returns each added row.
- **Region marker.** `RegionMarker` is the token `GENERATED:`. The STE linter reads it to tell a region comment from a file marker.

## Invariants

- **One baseline contract.** Pinned by `TestJudge_SplitsItemsIntoOutsideBaselinedAndStale`, `TestGrownAgainst_RefusesARowThatTheBaseDidNotHold` and `TestGrownAgainst_AShrinkOrAMissingBaseBaselineIsSilent`. The named-test guard, the citation guard and the build floor `baselineFloor` call it.
- **One fence rule.** Pinned by `TestFenceOpen_ReadsTheCommonMarkOpeners`, `TestFenceCloses_NeedsOnlyTheMarkerAtLeastAsLong` and `TestFence_SkipsFromTheOpenerThroughTheCloser`. The STE linter, `docrefs` and the scan of the anchors call these functions.
- **One region rule.** Pinned by `TestRegionEdge_ReadsABeginAnEndAndNeitherOfAGeneratedRegion`.
- **One heading rule.** Pinned by `TestHeading_ReadsAnAtxHeadingText`.
- **One definition of the docs of record.** Pinned by `TestContains_AppliesTheWalkModeAndTheSuffix` and `TestWalk_ListsTheDocsOfTheScopesSorted`.
- **The package is on the protected surface.** A lane cannot change a rule that judges its own docs.
