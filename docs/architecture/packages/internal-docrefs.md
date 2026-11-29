# internal/docrefs

## Purpose

`internal/docrefs` proves that each `path:line` cite, relative link and anchor in a doc exists. A cite to a missing file, or to a line past the end of a file, is a false proof. The package finds each such reference and fails it, unless a shrink-only baseline lists it. This is the check V4a of the deliverable verification design (pull request 1861).

## Design

- **Scope.** The scope is `docmd.Record`, the one list of the docs of record, plus `docs/plans` and `docs/research`.
  - `docmd.Record` holds `docs/architecture`, `docs/incidents`, `docs/conventions`, `docs/operations` and `skills` with the recursive mode, and the files directly in `agents`. The named-test guard reads the same list. `docs/private` is not in scope.
  - `InScope` is the one test of the scope. `Docs` and the verb `evolve docs cite-check --changed` both use it.
- **Cite grammar.** A cite is `path:line` or `path:line-line`.
  - The path starts with `go/`, `docs/`, `skills/`, `agents/`, `guidance/`, `.github/` or `scripts/`.
  - A path that starts with `internal/`, `cmd/`, `pkg/` or `acs/` is a path inside `go/`.
  - A name with no `/` is a cite only when a file of that name is in the repository root.
  - The character before the path is not a path character, so `../x.go:1` and `a/go/x.go:1` are not cites.
  - A letter after the line number also voids the cite.
- **Link grammar.** A link is `](target)`, with an optional title.
  - The target is skipped when it has a scheme such as `https:`, when it starts with `//`, or when it holds a placeholder character.
  - A target in a code span is skipped.
  - The path is decoded as a URL path. A target that starts with `/` is read from the repository root. Any other target is read from the directory of the doc.
  - A target that leaves the repository is a miss.
- **Skipped text.** A fenced block is skipped, with the fence and the marker rules of Markdown.
  - A region between `<!-- GENERATED:... BEGIN` and `<!-- GENERATED:... END` is a copy of another doc, and it is skipped.
  - A marker inside a fence is text.
  - `internal/docmd` holds the fence rule, the region rule and the heading rule. The STE linter calls the same functions, so the two gates skip the same code. The named-test guard shares only the region rule, and it reads fenced blocks.
  - A region that has a `BEGIN` and no `END` is a miss of the kind `region-unclosed`. The rest of the doc is not read, and the miss says so.
- **Rules.** The file must exist and must be a file. The line, and the end of a range, must be from 1 to the number of lines of the file. A range that ends before it starts, such as `a.go:9-2`, is a miss. A link target must exist. When the target is a Markdown file and the link has a fragment, the fragment must match an anchor of the target.
- **Anchors.** `anchorsOf` reads each heading of the target outside a fence. The fragment of a link is decoded as a URL path before the comparison, so `#caf%C3%A9` matches the heading `Café`.
  - The slug follows the GitHub rules. It is lower case, and each space becomes `-`. Each character that is not a letter, a digit, `-` or `_` is dropped. Link text and tags keep only their text.
  - A second heading with the same slug gets `-1`, and a third gets `-2`.
  - An `id` or `name` attribute is also an anchor. The comparison is not case-sensitive.
- **Miss kinds.** `file-missing`, `line-past-end`, `link-missing`, `anchor-missing`, `region-unclosed` and `cite-outside`. A cite whose cleaned path leaves the repository is `cite-outside`. A `Miss` has the doc, the line, the kind, the cite text and a reason. `Collect` returns the misses of the named docs, sorted by doc, line and cite text. The resolver reads each file once.
- **Baseline.** `baseline.json` maps a doc path to the sorted cite texts that are missing today. A row is a doc and a cite text, not a line and not a count. A doc that holds a baselined miss can repeat the same cite text on a new line, and the gate does not see it. `Judge` returns the verdict: the misses outside the baseline, the stale rows and the count of baselined misses.
  - `Check` fails on each miss outside the baseline and on each baseline row that is no longer a miss.
  - The console removes a stale row, because the baseline is on the protected surface with the rest of the package.
  - A baseline only shrinks. Never add a row to make a new miss pass: fix the cite.
- **Base comparison.** `docmd.Judge` and `docmd.GrownAgainst` hold the baseline contract that the named-test guard shares, and this package gives only its fix hint. `CheckAgainstBase` reads `baseline.json` at the merge base and on disk. It returns one sorted line for each row that the disk holds and the base did not hold. A base with no baseline returns nothing. The build floor runs it (`docrefsFloorFailures`), so one diff cannot add a false cite and its row together.
- **One scan.** `Scan` reads a repository root and returns the sorted problems. The gate registry entry `doc-citations`, the test `TestDocsOfRecord_EveryCitedPathLineAndLinkResolves` and the verb `evolve docs cite-check` all call the functions of this package.

## Verb

`evolve docs cite-check [--changed BASE] [--json] [--project-root P]` prints each miss outside the baseline with its doc, line, kind and reason. It also prints each stale baseline row. It uses `Judge`, the same verdict function as the gate, so the verb and the gate never disagree.

The verb prints the counts of the misses, of the stale rows, of the baselined misses and of the docs checked. With `--changed BASE` it reads only the docs that changed since `BASE`, and the untracked docs. Then it reports the stale rows of those docs only. It exits 1 when one miss is outside the baseline or one row is stale. The baselined misses are counted and not printed.

## Not yet in scope

V4b is open: ids and named numbers in docs. A bare file name such as `run.go:12` is not a cite, because the name does not say which file. The setext heading is not an anchor.

## Invariants

- **The problem list is sorted and repeatable.** Pinned by `TestCollect_ReturnsMissesInSortedOrder` and `TestCheck_ANewMissFailsAndAStaleRowFailsAndListedRowsPass`.
- **A line bound is exact.** Pinned by the case "a cite one line past the end fails" of `TestCollect_JudgesEachCitationKind`.
- **The baseline only shrinks.** Pinned by `TestCheckAgainstBase_RefusesARowThatTheBaseDidNotHold` and, in the build floor, by `TestDocrefsFloorFailures_RefusesABaselineRowThatTheBaseDidNotHold`.
- **The build floor runs the comparison.** Pinned by `TestStaticBuildFloorChecks_RunsTheDocCitationFloor`.
- **A fence and a generated region are not read.** Pinned by `TestCollect_SkipsFencesAndGeneratedRegions` and `TestCollect_ReadsOnlyTheFenceAndRegionEdgesOfTheMarkdownRules`.
- **The verb and the gate give one verdict.** Pinned by `TestJudge_SplitsTheMissesIntoOutsideBaselinedAndStale` and by `TestDocsCiteCheck_AMissOutsideTheBaselineExitsOneAndNamesIt`.
- **The package is one protected fragment.** The guard manifest lists `go/internal/docrefs/` as a whole, with `baseline.json`, so a new file of the package is protected at once.
- **The real tree holds the contract.** `TestDocsOfRecord_EveryCitedPathLineAndLinkResolves` in `internal/repocontract` runs `Scan` on the checked-in tree. `internal/repocontract` is in the scanner pack, so the test runs for each change.
