# Throughput T3c: one exact test selection for a change, recorded in shadow and enforced at the build and audit tiers

> - **Plan:** `docs/plans/pipeline-throughput-10x-2026-11.md`, component T3c: section 5 (D6, D7, D12), the index row of section 6.1, section 6.2, section 7 (item 6) and section 8. The plan is in PR #1967 and is not on `main`.
> - **Research:** `docs/research/pipeline-throughput-10x-2026-11.md`, finding F3.5, findings P3.6 and P3.7, and requirement R7. It is in PR #1967 too.
> - **Inbox item:** `throughput-t3c-test-selection`, which depends on `throughput-t3b-same-tree-reuse`.
> - **ADR:** none for T3c. The stage keys follow [the shadow-stage contract](shadow-stage-contract.md). Question Q1 can amend [ADR-0166](adr/0166-composed-gates-test-only-the-affected-packages.md), and only the operator decides it.
> - **Local substrate:** ADR-0177, `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, and its design `docs/architecture/local-first-integration.md`. Both are proposed, on the branch `cl/local-first-integration`. T3c reads only local evidence.
> - **Sibling specs, each in its own worktree and not on `main`:** `docs/architecture/throughput-t0.md`, `throughput-t3a.md`, `throughput-t3b.md`, `throughput-t3d.md`, `throughput-t4b.md` and the draft `throughput-t4c.md`. Section 10 gives what T3c needs from each and what each needs from T3c.
> - **Related:** [composed-gate-scope](composed-gate-scope.md), [internal-changedpkgs](packages/internal-changedpkgs.md), [internal-scopedset](packages/internal-scopedset.md), [internal-baseattr](packages/internal-baseattr.md) and [ADR-0082](adr/0082-regression-test-impact-selection-shadow.md).
> - **Review:** this is revision 3. The round-1 critic review found 4 CRITICAL, 1 HIGH, 7 MEDIUM and 2 LOW findings. The round-2 review found 2 CRITICAL, 1 HIGH, 4 MEDIUM, 1 LOW and 1 INFO finding. Section 14 maps each finding to its fix.
>
> This file is the spec of record for the selection of the tests of a change at the build floor and the audit tier.
>
> **Landing rule.** GitHub receives only official releases. Each slice lands through the local landing of ADR-0177, with no GitHub PR and no push (section 9.2).

**Terms used throughout:**

- **Test binary:** the binary that `go test` builds for one package. It holds the package, its tests and each package that they import.
- **Package line:** the line of `go list -e -test` for a package itself, with its build deps. A package with no test file has only this line, and `go test ./...` still builds it.
- **Link:** a test binary links a package when the package is in the deps of the test binary. A package links a package in its build deps.
- **Embedded file:** a file that a `//go:embed` line puts into a package. `go list` names it in `EmbedFiles`, or in the matching field of the test files or of the external test files. It names the pattern of the line in `EmbedPatterns`, or in the matching field of the test files or of the external test files. A deleted file leaves only its pattern.
- **Pack:** the packages that the patterns of `repocontract.Packages()` match. The build floor and the ship scan run them for each change.
- **Selection:** the output of `testselect.Select` for one change: each package to test, with its reasons.
- **Reason:** why a package is in the selection: `changed`, `importer`, `reader` or `pack`.
- **Row:** one declared read: a package, a path that its tests read, and an optional list of test names.
- **By-name member:** a package that the selection holds only through rows with test names. The selection holds only those tests of it.
- **Base:** the commit that a site diffs the change against.
- **Tier set:** the packages that a tier tests today for a change.
- **Subtree spill:** the packages that a `./dir/...` pattern adds below the changed package `dir`.
- **Full run:** one `go test` run of each package of the module on one tree, with a known green base and a whole `-json` stream.
- **Disagreement:** a red of a full run that the selection of the change does not hold. It is a red package outside the selection, or a red test of a by-name member outside its names. `baseattr` blames the change for it, or cannot judge it.
- **Full wave:** a wave whose first cycle ran with the named slices merged and the stage at `shadow`.
- **Hub:** `cmd/evolve`, the package that imports most of the module.

## Table of contents

1. [Request](#1-request)
2. [Goals](#2-goals)
3. [The problem, with measured evidence](#3-the-problem-with-measured-evidence)
4. [Candidate designs](#4-candidate-designs)
5. [The design](#5-the-design)
6. [Shadow measurement and the enforce bar](#6-shadow-measurement-and-the-enforce-bar)
7. [Rollback](#7-rollback)
8. [Red-first acceptance tests](#8-red-first-acceptance-tests)
9. [Build slices](#9-build-slices)
10. [Relations to the sibling components](#10-relations-to-the-sibling-components)
11. [Guards](#11-guards)
12. [Limits](#12-limits)
13. [Open questions](#13-open-questions)
14. [Review rounds 1 and 2 and their fixes](#14-review-rounds-1-and-2-and-their-fixes)

## 1. Request

The operator approved the 10x plan on 2026-11-30 (plan, section 10). The red test of T3c is: "The selected set of a change includes each package that imports a changed one and each package that reads a changed non-Go file" (plan, section 6.1).

The inbox item gives the fix: "Select the tests of a change from the reverse-import closure of the changed packages and from a declared map of the non-Go files that each package reads." It adds: "Selection runs at the build and audit tiers only. The composed verify keeps the full set (D6, D7)."

**The acceptance lines of the item.**

| Id | The text of the item | This spec |
|---|---|---|
| AC1 | The red test of the plan: the selected set includes each importer and each reader of a changed non-Go file. | AT1, AT1b, AT3b, AT7 |
| AC2 | Selection reads a declared map, and no package enters the selected set as affected by default. | AT2, AT2b, AT9, AT10 |
| AC3 | Selection runs at the build and audit tiers only, and the composed verify and the scan run the full set (D7). | AT6; F14 and Q1 give a departure |
| AC4 | Each selection records the `go test -json` time of each package and the count of disagreements against the full run. Each tier enforces only after several waves with zero disagreement. | Section 6; AT5, AT11, AT11b to AT13 |
| AC5 | The rollback value makes the tier run the full set. Changed functions at 100% coverage. | Section 7, AT14; F2 and Q2 give a departure |

## 2. Goals

| Goal | Measure | Target |
|---|---|---|
| G1. The selection holds each package whose test binary or package line links a changed package, or a package with a changed embedded file. A move and a delete keep this, for an embedded file too. | AT1, AT1b, AT1c, AT3b and AT7, against `go list -test` | 100% on the fixtures and in the shadow |
| G2. The selection holds each declared reader of a changed path, Go or non-Go, and the pack for a `.go` change. No other package enters without a reason. | AT2, AT2b | 0 packages without a reason |
| G3. No full run finds a red that the selection misses. | Disagreements in the chained full-run records (section 6) | 0 in three full waves |
| G4. The audit tier tests fewer packages that the change cannot reach. | The subtree spill of the audit tier | From 29.4% of its package runs (F6) to 0 at `enforce` |
| G5. Each tier record and each full-run record gives a time for each package. | `Elapsed` of `go test -json` | 100% of the records from slice 3 |
| G6. The composed verify of a landing keeps the full set (plan D6). | AT6 | No gate run outside the two tiers takes its list from `testselect` |

## 3. The problem, with measured evidence

The finding ids F1 to F25 are local to this spec. Each finding gives its source, and "synthesis" marks our inference. The measurements ran on 2026-12-01 in this worktree at `8c239d5e60`, with Go 1.27.2 on darwin/arm64. F18 to F25 come from the review of round 1 and were measured again for this revision. F26 to F32 come from the review of round 2. Their scratch modules are in section 14.

**F1. Five rules select the tests of a change today, and no two agree.**

| Tier | The rule | Source |
|---|---|---|
| Build floor | The directory of each changed `.go` file, and the package of each changed data file, as the exact package | `go/internal/core/phase_bindings_selfcheck.go:64-78`, `:167-185`; `go/internal/core/cover_changed_floor.go:212-227` |
| Audit tier | The `./dir/...` pattern of each changed `.go` file, from the handoff or from `FromGitChecked` against `HEAD` | `go/internal/phases/audit/ciparity.go:106-117`; `go/internal/changedpkgs/changedpkgs.go:13-26`; `go/internal/phases/audit/ciparitygate/tier.go:74-95` |
| Ship scan | The pack, the declared readers by name, the added tests, and the importer closure of the changed `.go` packages | `go/internal/phases/ship/repocontract.go:469-486`; `go/internal/phases/ship/repocontract_importers.go:34-75` |
| Composed re-check | `make test FAST_PKGS=<scope>`, where the scope is `changedpkgs.GateScope` | `go/cmd/evolve/cmd_composition_wiring.go:67-74`, `:105-117`; `go/Makefile:59`, `:114` |
| Scoped re-check shadow | The overlap of the lane and main closures, and each test file with a `"../` literal that names a changed path | `go/internal/scopedset/scopedset.go:40-67`, `:137-194` |

*Implication:* a red that one tier cannot see shows at a later tier. The rules need one home.

**F2. The build floor and the audit tier never run the full set.** The floor tests the changed packages only (F1). The audit tier tests the changed subtrees, and its whole-module branch needs a pattern `./...` (`tier.go:75-81`). `FileToPackage` gives `./...` only for a `.go` file at the root of `go/` (`changedpkgs.go:25`), and `ls go/*.go` finds no such file. The only whole-module runs today are the composed re-check fallback (F11) and `evolve wave suite` (`go/cmd/evolve/cmd_wave_suite.go:44`).

*Implication:* the plan model, a selection that narrows a full run at these tiers, does not hold here. At these tiers, a selection removes the subtree spill and adds readers and importers. The rollback of AC5 cannot return to a full set that never ran (Q2).

**F3. The importer rule of today misses packages whose tests link a changed package through a test import.** `ImporterClosureChecked` keeps a package when its build deps reach a target, or when a direct test import is a target (`go/internal/changedpkgs/importerclosure.go:83-95`). The package note calls this on purpose: "A test import counts one hop only" (`docs/architecture/packages/internal-changedpkgs.md:15`).

One case, checked by hand with `go list`: the tests of `internal/config` import `internal/core`, and `internal/core` imports `internal/lanetime`. So the test binary of `internal/config` links `internal/lanetime`. The build deps of `internal/config` do not hold it. A change of `internal/lanetime` thus misses `internal/config`.

The table compares the test-binary closure with the rule of today for sample packages. The closure comes from `go list -e -test -json=ImportPath,Deps,ForTest ./...`, 409 test binaries. The rule of today is replayed on the `go list -e -json` listing of 414 packages.

| Changed package | Test binaries that link it | Packages of the rule of today | Links that the rule misses |
|---|---|---|---|
| `internal/scopedset` | 2 | 3 | 0 |
| `internal/phases/ship` | 11 | 16 | 4 |
| `internal/skillcheck` | 19 | 17 | 4 |
| `internal/prompts` | 40 | 46 | 5 |
| `internal/core` | 118 | 117 | 25 |
| `internal/lanetime` | 119 | 111 | 30 |
| `internal/changedpkgs` | 160 | 149 | 27 |
| `internal/policy` | 190 | 185 | 18 |
| `internal/signalcenter` | 213 | 200 | 22 |
| `internal/sysexec` | 255 | 243 | 22 |

Over the last 200 non-merge commits before `8c239d5e60` (2026-11-25 to 2026-11-30), 97 changed a `.go` file under `go/`. For these 97, the rule of today misses 1,027 of 7,874 links (13.0%), in 64 commits. It also adds 1,370 packages that link no changed package, through the `./dir/...` form of `patternFor` (`importerclosure.go:172-178`). The graph is the one at `8c239d5e60`, not the graph at each commit.

*Implication:* the closure must come from the deps of each test binary. That closure is not larger: 7,874 against 8,217 in total, and at most 1.19 times the rule of today in one commit.

**F4. A change of only `_test.go` files needs no importer.** A `_test.go` file goes only into the test binary of its own package. 13 of the 97 commits changed only test files in their Go packages. For these 13, the importer rule of today selects 195 packages, and the exact rule selects 10.

*Implication:* the importer reason must come only from a changed non-test `.go` file, or from a file that non-test files embed (F18).

**F5. The fan-out of a real change is wide, and nearly each one holds the hub.** With F4, the 97 commits select these counts of the 409 test binaries:

| Minimum | p25 | Median | p75 | p90 | Maximum |
|---|---|---|---|---|---|
| 0 | 3 | 41 | 134 | 193 | 264 |

91 of the 97 selections hold `cmd/evolve`, and 47 of the 97 commits change it. The hub took 420.888 s to 755.011 s in the ship importer backstop (T3d F14).

*Implication:* importers at the audit tier cost a hub run with `-race` for about 44 of 97 changes. Section 5.4 keeps importers out of the tiers in T3c.

**F6. The audit tier spends 29.4% of its package runs on packages that the change cannot reach.** After the filters of the tier (`acs`, and `internal/bridge` as env-exclusive, `go/internal/ciparity/envexclusive.go:17-18`), the patterns of the 97 commits name 476 test packages. 140 of them (29.4%) link no changed package, in 60 commits. Section 5.7 gives a worked example.

*Implication:* an exact `changed` reason removes this spill at the audit tier. This is the host gain of T3c.

**F7. Build tags change the graph.** With `-tags integration`, `go list -test` gives 410 test binaries, and 27 of them link a module package that the listing with no tags does not show. The listing took 1.187 s with no tags and 2.413 s with the tag (wall time, `time`).

With the three embed-file fields of revision 2, three runs of the listing took 4.96 s, 5.25 s and 5.42 s. The load average was 46.35 (`/usr/bin/time -p`). With the format of D3 in revision 3, three runs took 1.09 s, 1.16 s and 1.17 s at a load average of 14.91.

*Implication:* the graph must use the tags of the run that the selection serves. The limit of the listing must hold a loaded host.

**F8. About a quarter of the test directories read a non-Go file outside their directory, and the declared map names fewer than half of them.** A text scan of the 410 test directories outside `acs/`, `testdata/` and `vendor/` gives these counts:

| Idiom | Test directories |
|---|---|
| A `"../` string literal | 73 |
| A name of a data file at the root of `go/`, for example `".darwin-set"` or `"Makefile"` | 10 |
| `show-toplevel` or a local repository-root helper | in the union |
| **Union of the idioms** | **96 (23.4%)** |
| The declared rows of `repocontract.DataFileReads()` | 41 packages |
| Directories of the union with no declared row | 67 |

T3a F15 finds 74 directories with a read outside `go/` through six idioms. 83 directories name a `"testdata` literal, and `PatternOf` maps such a path to its owner (`go/internal/changedpkgs/pathpattern.go:21-27`). The text scan gives an upper bound.

*Implication:* a map that holds only today's rows misses 67 reader directories. A guard must find the readers.

**F9. The declared rows exist, but each non-Go change selects all of them.** `dataFileReads` has 97 rows: 77 rows name a path, and 20 rows name the whole repository (`go/internal/repocontract/datafiles.go:8`, `:65`). The 20 whole-repository rows cover 20 packages, `cmd/evolve` among them. `ByNameTestsFor` returns each row when any changed path is not a `.go` file (`datafiles.go:31-39`).

A guard caps the rows at 775 tests, because "the pack runs every row at each floor and ship" (`datafiles_guard_test.go:11`, `:38`). The file is protected (`go/internal/guards/integrity_surface.go:288`).

*Implication:* new rows in `datafiles.go` add cost at each floor and scan, and each needs the console. T3c needs a second home for rows that the pack does not run.

**F10. Half of the changes have no Go file, and the composed test gate then tests nothing.** Of the 200 commits, 103 change no `.go` file, and 102 change no path under `go/`. For such a change, `GateScope` returns an empty scope (`go/internal/changedpkgs/gatescope.go:21-36`). The runner then skips the `test` gate and reports pass (`cmd_composition_wiring.go:99-101`, `:127-130`; ADR-0166 decision 4).

*Implication:* a reader of a changed document is not tested in the composed re-check today. A record of such a gate is no evidence of zero escapes.

**F11. A data file at the root of `go/` forces the whole module.** `PatternOf` maps each file at the root of `go/` to `./...` (`pathpattern.go:29-33`), and `GateScope` then returns `Full` (`gatescope.go:27-29`). The scoped re-check shadow `runtime/.evolve/scoped-recheck-shadow.ndjson` holds 192 records, cycles 2455 to 2739. 23 of them (12.0%) are whole-module for such a file:

| File | Records |
|---|---|
| `go/Makefile` | 14 |
| `go/.test-latency.json` | 6 |
| `go/.test-dup-baseline` | 2 |
| `go/.cli-lint-baseline.json` | 1 |

*Implication:* only `go.mod`, `go.sum` and `vendor/` change the build of each package. A declared reader of a data file is enough for the other root files.

**F12. Importer reds show only at ship today.** In the wave-194 log, `.evolve/logs/20261128T145433Z/loop.log`, 8 `SHIP_REPO_CONTRACT_GATE` errors came from the importer backstop, in cycles 2675, 2688, 2710, 2720 (2) and 2721 (3). One was a test red with `exit status 1`: `internal/cli/landcmd` in cycle 2688. The other 7 were `signal: killed` in `cmd/evolve`.

*Implication:* one red in wave 194 needed an importer at an earlier tier. The 7 kills are the hub time of T3d, not a selection miss.

**F13. The scoped shadow records sets and escapes, but no time.** Of the 192 records of F11, 14 hold escapes, 36 escape entries in total. The record has no duration field (`go/internal/scopedset/record.go:12-22`). Research F3.5 names this gap. T0 gives no per-package time and passes the question to T3d (T0-Q5).

*Implication:* the shadow of T3c must add the time of each package. T3b D34 adds `Elapsed` to `tierreuse.Tap`, which T3c can read.

**F14. Plan D7 and ADR-0166 disagree about the composed verify.** Plan D6 says: "The composed verify runs the full required set". D7 rejects "Selection in the composed verify". ADR-0166 (accepted, 2026-11-14) scopes the composed `test` gate to `GateScope` (decisions 1 to 4).

Its design names the backstop: "The whole-module CI run on the merged `main` still covers it" (`composed-gate-scope.md:42`). Under ADR-0177, the `batch` profile of the local floor runs `make build test-integration` on each batch tip (`local-first-integration.md:184`).

*Implication:* at `local`, the full set of plan D6 is the `batch` profile of each landing that runs the Go tier (F25). The lane composed re-check stays a selection under ADR-0166, with the gaps of F3, F10, F11 and F18. Q1 asks the operator.

**F15. The last selection shadow retired with no enforce.** ADR-0082 ran a test-impact shadow over the regression corpus. It retired on 2026-11-19, because "0 of 44 predicates are pure". It states the rule: "Under-selecting is a missed red that reaches main; over-selecting is only slower."

*Implication:* each fail path of T3c must resolve toward a larger run, and the shadow must change no run.

**F16. The selection code has no protection today.** `ProtectedSurfaceManifest` has no entry for `changedpkgs`, `scopedset` or the `cmd_composition_*` files (`grep` of `integrity_surface.go`). It protects `repocontract.go`, `datafiles.go` and `datafiles_guard_test.go` (`:287-289`), `baseattr/` (`:283`) and `ciparitygate/` (`:137`).

*Implication:* at `enforce`, a lane that edits the selector or its inputs can drop the judge of its own change. The selector and its inputs must join the protected surface.

**F17. One file of the plan list is not a selection.** `scopedelta` "adjudicates the work a phase agent produced outside its declared scope" (`go/internal/scopedelta/scopedelta.go:1`).

*Implication:* T3c does not change `scopedelta` (Q4).

**F18. Embedded files are inputs of a package, and 9 directories hold only embedded files.** `go list -e` with the three embed fields gives 11 packages that embed 30 files. No package embeds a file through its test files today. These 9 directories hold only embedded files and are not packages: `cmd/evolve/templates`, `internal/bridge/capabilities/catalogs`, `internal/bridge/interaction`, `internal/bridge/manifests`, `internal/bridge/recipe/recipes`, `internal/codeindex/benchdata/independent` and its `work`, `internal/dashboard/static` and `internal/skillcheck/templates`. `PatternOf` maps a path in such a directory to that directory (`pathpattern.go:18`, `:29-33`), and the pattern matches no package.

Some embedding packages have a wide fan-out, from the `go list -e -test` listing of this revision:

| Package | An embedded file | Test binaries that link the package |
|---|---|---|
| `internal/policy` | `routing_defaults.json` | 190 |
| `internal/testaudit` | `fakes.json`, `guards.json` | 119 |
| `internal/bridge` | `manifests/claude-tmux.json` | 40 |
| `internal/skillcheck` | `templates/skill.md.tmpl` | 19 |

An embed already turned `main` red. Commit `d0927d8dca`, on the branch `cl/incident-main-red-testdata-embed`, records ten hours of red on 2026-11-28. Its message says: "the cycle floor runs only the changed packages, so another package's integration tests did not run."

*Implication:* an embedded file is a changed input of the package that embeds it. A file that non-test files embed also needs the importers.

**F19. Tests read Go source as data, and the scan of today keeps them for each `.go` change.** `ByNameTestsFor` keeps the tree-reading tests, the `/` rows and the `go/` rows for a change of only `.go` files (`datafiles.go:31-39`). The 20 `/` rows and the 25 packages of `TreeReadingTests()` hold 38 packages. Four rows name `go/` (`datafiles.go:319`, `:687`, `:705`, `:714`), and one row names the file `go/internal/bridge/stopreview.go` (`:248`).

The 16 patterns of `repocontract.Packages()` match 18 packages, and none of them is among the 38 (`go list`). The pack holds scanners of Go source, for example `sizeratchet`, `rawgitratchet`, `emptytests` and `testmainexit`.

One case: a lane adds `go/internal/x/proc_darwin.go`. Then `TestDarwinSetFile_MatchesTheSetDerivedFromTheTree` (`go/internal/ciparity/darwin_set_test.go:115`), under the row `go/` (`datafiles.go:319`), can turn red. The test binary of `internal/ciparity` does not link `internal/x`.

*Implication:* a row must match each changed path, Go or non-Go. The pack needs a reason of its own. Otherwise each pack red that a lane causes is a disagreement, and G3 cannot pass.

**F20. A move loses its old path.** `ChangedFilesChecked` runs `git diff --name-status` and keeps only the last field of each line (`go/internal/changedpkgs/changedfiles.go:22`, `:28-33`). `diff.renames` is not set in this worktree (`git config --get diff.renames` exits 1), and git 2.54.0 detects renames. In a scratch repository, a move printed one `R100` line with the old path and the new path. With `--no-renames`, the same diff printed a `D` line for the old path and an `A` line for the new path.

`ChangedFilesChecked` has 7 call sites in 5 packages: `changedpkgs` (3), `core`, `phases/audit`, `phases/ship` and `cmd/evolve`. Two homes already diff with the flag: `go/internal/builddiff/builddiff.go:47` and the CI router (`.github/workflows/required.yml:61-62`).

*Implication:* the derivation must keep both paths. `--no-renames` in the shared `git diff` is not safe for each caller (F28).

**F21. `go list -e -test` keeps a broken importer, with the absent import in its deps.** In a scratch module, package `e` imports `ex.com/m/gone`, which does not exist. `go list -e -test` exits 0. It prints the line of `e.test` with `DepsErrors` set, and the deps of that line hold `ex.com/m/gone`. A package with a syntax error in a function body also keeps its `x.test` line.

*Implication:* when a lane deletes or moves a package, its importers are broken packages of the listing. A parser that skips them drops the packages that are sure to go red.

**F22. A build failure is a red with no key.** `ParseGoTest` sets `Unnamed` for a `FAIL\t<pkg>` line with no `--- FAIL` line before it, and for a panic (`go/internal/baseattr/parse.go:20-30`). `FAIL\t<pkg> [build failed]` has this form, so its package gives no key. `Attribute` then returns `Unjudged`, with `LaneOnly` equal to the keys (`attribute.go:20-21`; `Attributable` at `baseattr.go:78-80`). The composed gate parses a tail of 64 KiB (`cmd_composition_wiring.go:135`, `:149`).

*Implication:* an importer that no longer compiles after a delete, a move or an API change is the miss that D5 exists for. An escape must name its package, and an unjudged red must count until attribution judges it.

**F23. The subtree of a changed package holds packages that link it.** The deps of these test binaries hold their parent package, from the listing of this revision:

| Changed package | Test binaries in its subtree that link it |
|---|---|
| `internal/handoff` | `evidence`, `exit`, `request`, `site` |
| `internal/phases/ship` | `shiptest` |
| `internal/phases/runner` | `runnertest` |
| `internal/inboxrank` | `rankinputs` |
| `internal/codeindex` | `codeindextest` |

*Implication:* at `enforce`, the audit tier must keep each package of its tier set that the selection holds for any reason. F6 counts only the packages that link no changed package.

**F24. The audit tier reads the change against `HEAD`.** `changedPackagesForAudit` reads the handoff first, then calls `FromGitChecked` against `HEAD` (`ciparity.go:106-117`). For a lane that committed its work, that diff is empty. `PhaseRequest` carries `WorktreeBaseSHA` (`go/internal/core/phase.go:77`). The floor diffs against `in.WorktreeBaseSHA`, and against `HEAD` only when it is empty (`go/internal/core/comment_floor.go:103-108`).

*Implication:* each site must name its base. An empty selection beside a tier set that is not empty means a wrong base, not an empty change.

**F25. Some landings run no Go tier.** The local floor selects tiers by the path classes of the CI router (`local-first-integration.md:178`). The router selects no Go tier for a path under `.evolve/inbox/`, or for a `.md` file under `docs/reports/`, `docs/research/` or `docs/private/` (`required.yml:81-85`). Such a commit inherits the Go verdict of its parent (`local-first-integration.md:223`). Reader rows exist for `.evolve/` (`datafiles.go:170`), `.evolve/inbox/consumed/` (`:537`) and `docs/` (`:231`).

*Implication:* a `batch` verdict record is a full run only when its Go tier ran each package.

**F26. A deleted embedded file leaves only its pattern.** In a scratch module, package `t` embeds `templates/x.tmpl`, package `g` embeds the directory `tpl`, and package `j` embeds `all:assets data/*.json`. Package `u` imports the three and reads their files by name. After a delete of `templates/x.tmpl`, `go list -e -test` gives `t` no `EmbedFiles` and the error `pattern templates/x.tmpl: no matching files found`. Its `EmbedPatterns` still holds `templates/x.tmpl`, and `go test ./...` prints `FAIL ex.com/m/internal/u [setup failed]`.

The same holds for a delete of `tpl/b.tmpl`, of `data/b.json` or of `assets/.hidden`, and for a move of `tpl/sub/c.tmpl` to `moved/c.tmpl`. `EmbedFiles` drops the path, the pattern stays, and the test files of `u` fail. `EmbedPatterns` keeps the `all:` prefix as the source writes it. A package can also embed a file in the directory of another package: `sp` embeds `inner/f.txt`, `sp/inner` is a package, and `go build` exits 0.

At `8c239d5e60`, the 11 embedding packages of F18 have 16 patterns. Four are globs: `manifests/*.json` of `internal/bridge`, `catalogs/*.json`, `recipes/*.json` and `static/*`. No pattern has `all:`, no pattern is a directory, and no test file has a pattern (`go list -e`).

*Implication:* the embed rule must match each changed path, a `D` line included, against the patterns, not the files. It must check each listed package at or above the path, not only the nearest one.

**F27. A package with no test file has no test binary, but `go test ./...` builds it.** At `8c239d5e60`, `go list -e -test ./...` gives 414 package lines and 409 test binaries. The 5 packages with no test file are `acs/cycle1158`, `cmd/apicover`, `examples/secure-orchestrator`, `test/e2e` and `test/integration`. `cmd/apicover` imports `internal/apicover`.

In a scratch module, `cmd/tool` and `cmd/snap` have no test file and import `a`. After a rename of `a.API`, `go test ./...` prints `FAIL ex.com/m/cmd/tool [build failed]`, and the same line for `cmd/snap`. The listing holds only the package line of each, with `internal/a` in its deps.

*Implication:* the graph must keep the package lines with their deps. A package is an importer when its test binary or its package line links a target.

**F28. `--no-renames` in the shared derivation changes a live verdict.** `GateScope` maps each path of `ChangedFilesChecked` through `PatternOf` (`gatescope.go:16-31`). `ImporterClosureChecked` keeps each input pattern (`importerclosure.go:55-58`). `scopedTestPackages` passes the patterns to `make test` with no filter (`cmd_composition_wiring.go:72-74`, `:102`).

In a scratch repository, `git mv go/internal/r go/internal/r2` gives two `R100` lines. With `--no-renames`, it gives two `D` lines and two `A` lines. The `D` paths add the pattern `./internal/r/...`. Then `go test -race -count=1 -cover ./internal/r/... ./internal/r2/...` exits 1 with `pattern ./internal/r/...: lstat ./internal/r/: no such file or directory`. With the pattern of the new path only, it exits 0.

The test `TestChangedFilesChecked_RenameIsAddedAtTheDestination` expects one entry for a move (`go/internal/changedpkgs/changedfiles_test.go:37-44`). Each `ChangedFile` literal of the module names its fields (`grep` of `ChangedFile{`). With `diff.renames=copies`, a copy printed `C100 docs/x.md docs/y.md`, so an `R` line and a `C` line both hold the old path in their second field.

*Implication:* the old path must reach `testselect` only. A new field leaves the 7 call sites and their verdicts as they are.

**F29. The build floor and the ship scan run the pack for each change.** `PackRuns` reads the stage and the module path, not the change (`go/internal/repocontract/repocontract.go:298-309`). The floor calls it for each review (`go/internal/core/repo_contract_floor.go:62-72`). The ship scan runs the pack packages first (`go/internal/phases/ship/repocontract.go:106-108`).

Pack packages read files outside `go/` with no row. `internal/policy` reads `../../../.evolve/policy.json` (`effort_matrix_test.go:12`), `../../../skills` (`overlays_when_test.go:70`) and `../../../docs/architecture/policy-config.md` (`token_weights_test.go:84`). No row of `datafiles.go` or `repocontract.go` names `./internal/policy`. In a scratch module, a change of only `.evolve/policy.json` turned the pack package `pk` red.

*Implication:* the `pack` reason must fire for each change, as the floor and the scan run it. The tiers do not run the pack (D22, D23), so this adds no run.

**F30. A failed `test` gate can print no `FAIL` line.** The `test` target runs `go run ./cmd/evolve treewalk snapshot` before `go test`, and `treewalk check` after it (`go/Makefile:107-108`, `:111-116`). A compile failure of the first step, or a red check, ends the target with no `FAIL\t<pkg>` line.

A scratch Makefile of the same shape printed `cmd/snap/main.go:11:8: undefined: a.API` and `make: *** [test] Error 1`. In a second case, it printed `ok ex.com/m/internal/r` and `check: the tests left stray.txt in go/`. For both, `ParseGoTest` gives no key and `Unnamed` false (`go/internal/baseattr/parse.go:15-35`). The scoped shadow sets `Unnamed` when a failed gate has no key (`go/cmd/evolve/cmd_composition_shadow.go:42-45`).

*Implication:* a failed gate with no package and no key must set `unnamed`, as the scoped shadow does.

**F31. A by-name member hides the reds of its other tests.** Each selection holds the 38 packages of the `/` rows and the tree-reading tests by name (F19).

In a scratch module, a row names test A of package `r`, and test B of `r` reads `docs/x.md`. After a change of `docs/x.md`, a `go test -run` of test A alone in `./internal/r/` exits 0. `go test ./internal/r/` prints the `--- FAIL:` line of test B and `FAIL ex.com/m/internal/r`. A rule that works for each package counts `r` as held, so this red is not an escape.

*Implication:* an escape and a disagreement must work for each test of a by-name member. At `enforce`, a tier-set member must run as a whole package, as today.

**F32. Tests read Go source of other packages, and the tree holds tracked links.** `TestCLIContract_HarnessKillsEachMutantOfDossierShow` reads `../../cmd/evolve/cmd_dossier_show.go` (`go/internal/contractmutants/harness_integration_test.go:104`). `TreeReadingTests()` holds this test (`go/internal/repocontract/repocontract.go:182-184`), so a `/` row fires for it. The detector of D14 flags only reads of non-Go files, so a new test of this kind has no guard.

`git ls-files -s` gives 33 links (mode `120000`). 31 are under `.agents/skills/` and point at `../../skills/<name>`. 2 are under `.evolve/plugin/skills/` and point at `../../../.agents/skills/<name>`. D6 matches a row by its path, so a row at a link path does not fire for a change at its target.

*Implication:* slice 2 must give D14 the `.go` reads outside the package, and the row adapter must expand the tracked links.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. One exact selection | A new leaf package selects from the deps of each test binary and from declared rows. Each tier has its own stage. The shadow records at each tier and at each full run. |
| B. Extend `GateScope` | Add the declared rows to `changedpkgs.GateScope`, and let the floor and the audit tier call it. |
| C. Predictive selection | Learn from the history of failures which tests a change can break, as Meta does (research P3.7). |
| D. Selection from per-test coverage | Record which functions each test covers, and select the tests that cover a changed function. |
| E. No change | Keep the five rules of F1. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reasons are below the table.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| Recall against the import graph and the non-Go reads | 5 | 3 | 2 | 4 | 2 |
| Fewer packages that the change cannot reach | 4 | 2 | 5 | 5 | 2 |
| Reuse of built parts | 4 | 5 | 1 | 1 | 5 |
| Deterministic, and in line with plan D7 and D12 | 5 | 2 | 1 | 4 | 5 |
| Size of the first slice | 4 | 4 | 1 | 1 | 5 |
| A reason for each package, for T4c | 5 | 3 | 2 | 3 | 1 |
| **Total** | **27** | **19** | **12** | **18** | **20** |

**Why each score.**

- **Recall.** A follows the deps of each test binary (F3), the embedded files (F18), the rows for each changed path (F19) and a reader guard (F8). B keeps the one-hop rule and its 13.0% miss. C misses about 5% of single failures (research P3.7). D misses a read of a data file, which no coverage shows. E keeps each gap of F3, F8, F10 and F18.
- **Fewer packages.** A removes the subtree spill (F6) and the importers of a test-only change (F4). B keeps the `./dir/...` form. C and D select tests, not packages. E keeps the spill.
- **Built parts.** A reuses `ChangedFilesChecked`, the declared rows, the pack list, `baseattr`, `tierreuse.Tap`, the stage recorder and the stage contract. B is one function of today. C and D need new data and a new store.
- **Rules.** A is code over `go list` output. B puts the floor and the audit tier on the function of the composed gate, which plan D7 keeps apart. C needs a learned model and a store of past failures. A new model changes the selection of the same change, so the evidence of one decision version does not hold.
- **First slice.** A starts as a record beside the scoped shadow (section 9). C and D need weeks of data first.
- **Reasons.** T4c needs "each package with its reason: changed, importer, or reader of a changed non-Go file" (T4c section 6.9).

**Why A wins.** A is the only design with full recall on the import graph and a declared reader for each non-Go read. It also removes the spill. B costs less now, but it keeps the miss of F3 and couples the tiers to the composed gate. E scores 20 only because it builds nothing.

**What changes our mind.**

- If a row cannot fix a disagreement of the shadow, that class of change gets the reason `whole`. A read through a child process is an example.
- If T3d brings the hub under the budget of the audit tier, a later stage adds the `importer` reason at the audit tier (Q3).
- If the guard of D14 finds more than 150 reader packages, the rows move to a unit form, with the units of T3a.

## 5. The design

### 5.1 The flow

```mermaid
flowchart TD
    P["changed paths: each Path and each OldPath of ChangedFilesChecked"] --> K{"path class"}
    K -- "go/go.mod, go/go.sum, go/vendor/" --> W["whole: the tier keeps its set of today"]
    K -- ".go file, embedded file, other file in a package directory" --> C["changed: the exact package"]
    K -- "non-test .go file, or a path that a non-test embed pattern covers" --> I["importer: each package whose test binary or package line links the package"]
    K -- "any path, Go or non-Go" --> R["reader: each row whose path holds it; a / row for each change"]
    K -- "any change" --> PK["pack: each package of repocontract.Packages"]
    G["testselect/inputs: go list -e -test with the tier tags and the embed patterns"] --> C
    G --> I
    M["rows: DataFileReads, TreeReadingTests, go/.test-reads, the guard row"] --> R
    C --> S["Selection: each package with its reasons"]
    I --> S
    R --> S
    PK --> S
    S --> T1["build floor and audit tier: shadow records; enforce adds changed and .test-reads readers and runs the tier-set members of the selection whole"]
    S --> T2["T4c in-pane check: importer as tier 2"]
    S --> F["full-run record in the hash chain: disagreements and per-package time"]
```

### 5.2 Decisions: the selection

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | `go/internal/testselect` is the one home of the selection rule. It imports only the standard library and its sub-package `testselect/modulefile`, which also imports only the standard library. `Select(Input) Selection` is a pure function. | F1; T3b D8 and D31: a leaf keeps the decision version stable | A new rule in `changedpkgs`: its listing serves five callers (F1), so the rule then changes the scan and the composed gate at once. |
| D2 | `Input` holds the changed paths, the graph, the rows, the pack and the module path. The changed paths come from `changedpkgs.ChangedFilesChecked` (`changedfiles.go:16-45`). Slice 1 adds the field `OldPath` to `ChangedFile`, filled from the second field of an `R` or `C` line (`:28-33`). Only `testselect/inputs` reads it, and the selection gets each `Path` and each `OldPath`. | F20, F28; one git derivation | `--no-renames` in the shared `git diff`: a whole-package move then turns the composed `test` gate red (F28). A sibling function with `--no-renames`: two exports of one derivation, and a later caller can take the wrong one. A second `git diff`: two lists can differ on untracked files. |
| D3 | The loader of D40 runs `go list -e -test -race` with the tags of the run, as the composed `test` gate runs `go test -race`. It reads a JSON form, because a quoted pattern can hold a space. `testselect.ParseGraph` keeps each test binary with its module deps, without the ` [x.test]` suffix. It keeps each package line with its module deps and its three lists of embed patterns. It keeps each package that `-e` reports broken, and each dep that the listing does not hold. Only a line that it cannot parse makes the selection `Whole`, with the cause `graph`. | F3, F7, F18, F21, F26, F27 | The build deps and the direct test imports of today (F3). A skip of a broken package: it drops the importer that is sure to go red (F21). The embed files: a deleted file is not in them (F26). Test binaries only: a package with no test file drops out (F27). The text form with a space join: a quoted pattern with a space then splits. The JSON form is 7,999,429 bytes for one listing. |
| D4 | Reason `changed` has four sources. The first is the directory of each changed `.go` path under `go/`. The second is each listed package whose embed patterns cover a changed path (D43). The third is the owner of a `testdata` path, as `PatternOf` does. The fourth is the nearest listed ancestor package of each other path in a directory of `go/`. Each package is exact, not its subtree, and a listed package has a package line or a test binary. | F6, F18, F26, F27; `pathpattern.go:21-27` | The `./dir/...` form: 29.4% spill (F6). The literal directory of a non-Go path: 9 directories of embedded files are not packages (F18). |
| D5 | Reason `importer`: each package whose test binary or package line links a target. A target is a package with a changed non-test `.go` file. A package whose non-test embed patterns cover a changed path is a target too (D43). The target is the import path of the directory, also when the graph holds no package there. | F3, F4, F18, F21, F26, F27 | All `.go` files: 195 packages against 10 for the test-only changes (F4). A target only from the listed packages: a deleted package then gets no importer (F21). Test binaries only: `go test ./...` builds a package with no test file and reports it red (F27). |
| D6 | Reason `reader`: each row whose path equals a changed path, Go or non-Go, or is a directory above it. A `/` row fires for each change. A row with test names selects those tests by name. A row with no test names selects the package. | F8, F9, F19 | Rows for non-Go paths only: a `.go` change then drops the 38 packages of F19. One reader set for all non-Go changes, as `ByNameTestsFor` does (F9). |
| D39 | Reason `pack`: each package of the graph that a pattern of `repocontract.Packages()` matches. It fires for each change, because the floor and the scan run the pack for each change (F29). The pack holds 18 packages today. | F19, F29 | No pack reason: each pack red that a lane causes is then a disagreement (F19). The pack for a `.go` change only: a change of only `.evolve/policy.json` can then turn a pack package red outside the selection (F29). A `/` row for each pack package: the pack runs whole packages, not tests by name. |
| D7 | The selection is `Whole` only for `go/go.mod`, `go/go.sum`, a path under `go/vendor/` and an unreadable diff. It is also `Whole` for a graph that the loader cannot read or parse in its limit, and for a fault of the base (D41). A data file at the root of `go/` takes D6. The list of these module files has one home, `testselect/modulefile`. `changedpkgs.PatternOf` reads the same list, so the composed scope and the selection cannot disagree about it. | F11, F15; architecture review 3 of slice 1, finding 1 | `Whole` for each root file: 23 of 192 records (F11). |
| D8 | No default: a package enters only through D4, D5, D6 or D39, and each selected package carries at least one reason. | AC2 | A package with an unknown read as affected by each change: the selection then holds the whole module for each non-Go change. |
| D9 | A changed directory with no line in the graph and no listed ancestor package counts as `unlisted`. A package with no test file has a package line, so it is not `unlisted` (F27). A package with the tag `acs` only is not in the listing of `./...`, and is an example. It is not an error, and D5 still selects the importers of a deleted package. | F7, F21, F27 | A failure: each change of an `acs` predicate then fails the selection. |
| D10 | The filters of each tier stay in the tier: `acs`, env-exclusive (`TierScope`, `go/internal/ciparity/tierscope.go:21-37`) and the visibility rule (T4c D36). | One home for each filter | A copy of the filters in `testselect`: two homes. |
| D11 | The output is sorted. Each package gives its import path relative to `go/`, its reasons, and the test names when only by-name rows select it. The reasons are `changed`, `importer`, `reader` and `pack`. | T4c section 6.9 | A list of patterns: T4c F21 shows that patterns hide the packages. |
| D43 | An embed pattern covers a path, relative to its package, when `path.Match` matches the path or a directory above it. The `all:` prefix is removed first. So a directory pattern covers its subtree. Each changed path, a `D` line and an `OldPath` included, is matched against the patterns of each listed package at or above it. A non-test pattern makes the package a target of D5. A test pattern gives `changed` only. | F26 | The embed files of the listing: a deleted file is not in them (F26). The nearest listed package only: a package can embed a file in the directory of another package (F26). The embed error of the listing alone: a delete from a directory pattern gives no error. |

**What D2 changes for the callers of today.** Nothing. `OldPath` is a new field, and each `ChangedFile` literal of the module names its fields (F28). The 7 call sites keep their lists, so their verdicts do not change, and slice 1 stays shadow-only. A later item can give `OldPath` to a caller. It must also filter the patterns of `GateScope` to the directories that exist (`closure.Testable`, `importerclosure.go:73`).

### 5.3 Decisions: the read map

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D12 | The rows are the union of four sources. These are `repocontract.DataFileReads()`, the selections of `repocontract.TreeReadingTests()` with the path `/`, the file `go/.test-reads` and the guard row of D18. The adapters of D40 convert each source into `[]testselect.Row`. | F9, F19 | New rows in `datafiles.go`: each one raises the pack at each floor and scan under a cap of 775 tests, and needs the console (F9). |
| D13 | `go/.test-reads` has one row on each line: a package, a path and optional test names. A path is relative to the repository root. A directory ends in `/`, and `/` is the whole repository. `#` starts a comment. | The form of `go/.darwin-set` and `go/.cover-split` | A JSON file: the other lists of `go/` are lines. |
| D14 | A guard test fails a test package that reads a file outside its directory and has no row. The file is a non-Go file, or a `.go` file of a package that its test binary does not link (F32). Its detector is the T3a detector (T3a D25) and `climbsOutOfItsPackage` for a climb inside the module (`go/internal/repocontract/packages_test.go:186`). | F8, F32 | The `"../` literal of `scopedset` only: it misses four idioms of T3a F15. Reads of non-Go files only: a test that reads Go source of another package as data then has no guard (F32). |
| D15 | A calibration test holds the 96 directories of F8 as data, and each test directory that reads a `.go` file outside its package (F32). Each one has a row, or the data gives the reason that clears it, for example "reads its own `testdata` only". | F8, F32; T3a D35 | A detector proven only on fixtures. |
| D16 | A guard fails a row of `go/.test-reads` whose package and path pair is in `DataFileReads()`. | One home for each fact | A sync test between two copies: the rule of the project is one home. |
| D17 | Each literal path of a `testinput.Path` call must be under a row of its package. A `testinput.Root` call needs a `/` row. | T3a D12, D13 | No link: a migrated reader then has a read and no row. |
| D18 | `go/.test-reads` is not protected. Its guards live in `go/internal/testselect/inputs`, under the fragment of D26. The adapter adds one fixed row: the guard tests of D14, D16 and D17 by name, at the path `/`. So each change selects them, a change of `go/.test-reads` included. | F16; the pattern of T3a D24 | A protected data file: each new reader test of a lane then needs the console. The guard row inside `go/.test-reads`: a lane can delete it. A row for `go/.test-reads` only: the guard of D14 must also see each new test file. |
| D44 | From slice 2, the row adapter of D40 expands each tracked link of `git ls-files -s` (mode `120000`). A row at a link path also fires for a change below its target. A row at a target also fires for a change at each link to it. A chain of links resolves to its last target. | F32 | No expansion: a row at `.agents/skills/<name>/` misses a change of `skills/<name>/` (F32). The links on the disk at the time of the selection: `Select` is a pure function of its input (D1). |
| D40 | The graph loader and the row adapters live in `go/internal/testselect/inputs`, under the fragment of D26. The leaf `testselect` stays standard library only. A call site passes only the root, the base and the tags. The listing has a limit of 30 s. | F7, F16: at `enforce` the inputs decide what a tier runs | The loader and the adapters at the call sites: a lane can edit them to pass an empty graph or drop a source of rows. A manifest row for each call site: three homes of one loader. The limit of 120 s of `importerClosureTimeout` (`importerclosure.go:13`): F7 measured 5.42 s at most on a loaded host. |

A removed row turns a guard red, and an added row only widens the selection.

### 5.4 Decisions: where the selection runs

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D19 | Two stage keys select the mode: `test_selection.build.stage` and `test_selection.audit.stage`. The values are `off`, `shadow` and `enforce`, and the code default is `off`. The field type is the named type `policy.TestSelectionStage`. | Plan D12; T3b D20 | A feature flag or an environment value: the rules of the project ban both. |
| D20 | Each key has a seed in `go/internal/gateregistry/seed_stages.go`, with its decision code, its emit site and the closure `internal/testselect`. | Shadow-stage contract, section 4; T3b F16 | A key with no seed: the conformance tests refuse it. |
| D21 | Only the build floor and the audit tier take a run list from `testselect`. The composed verify, the ship scan, `evolve wave suite` and the local floor profiles never do. | Plan D7; F14 | Selection in the composed verify: plan D7 rejects it. |
| D22 | At `enforce`, the audit tier runs three groups of packages. The first is the `changed` members. The second is the `reader` members of the rows of `go/.test-reads` and of the guard row. The third is each package of its tier set that the selection holds for any reason, and each one runs as a whole package. A row with test names runs by name only for a package outside the tier set. The tier never drops a package, or a test, that both its tier set and the selection hold. | F5, F6, F19, F23, F31 | All importers: the hub runs for about 44 of 97 changes (F5). Only `changed` and `reader`: the tier then drops the subtree importers of F23. A tier-set member that runs by name: the tier then runs fewer tests of the package than today (F31). The pack and the `repocontract` rows: the floor pack runs them for each change (`go/internal/core/repo_contract_floor.go:62-72`, `go/internal/phases/ship/repocontract.go:37`), and the `/` rows hold the hub. |
| D23 | At `enforce`, the build floor adds to its unit pass the `reader` members of the rows of `go/.test-reads` and of the guard row. | The floor already runs the exact `changed` set (F1), and its pack runs the `repocontract` rows by name (`datafiles.go:31-39`) | The full selection at the floor: the same hub cost as D22. |
| D24 | If the selection is `Whole`, or if a step of the selection fails, the tier runs its set of today and records the cause. | F15 | The whole module at the tier: today no tier runs it, so a failure then costs more than today. |
| D41 | Each site names its base. The build floor diffs `in.Worktree` against `in.WorktreeBaseSHA`. The audit tier diffs `req.Worktree` against `req.WorktreeBaseSHA` (`phase.go:77`) and adds the files of the handoff. The composed record diffs against `main`, as `GateScope` does (`cmd_composition_wiring.go:108`). A full run diffs its tip against its base. | F24 | `HEAD`, the fallback of the audit tier of today (`ciparity.go:116`): a committed lane gives an empty diff. The handoff alone: a builder can leave a file out of it. |
| D25 | The `importer` members serve T4c tier 2 (T4c D7) and the records. A tier stage for importers waits for T3d. | F5, F12 | No importer reason: AC1 and T4c need it. |
| D26 | Slice 1 adds `/go/internal/testselect/` to `ProtectedSurfaceManifest` as a `GateGuarantee`. The fragment covers `testselect/inputs`. Before any `enforce`, slice 4 adds rows for `/go/internal/changedpkgs/changedfiles.go` and for the floor call site, `go/internal/core/build_floor_testselect.go`. The audit call site is in `ciparitygate/`, which is protected (`integrity_surface.go:137`). | F16, D40 | A lane-editable selector or input: a lane can then drop the judge of its own change at `enforce`. |

**The fault of the base (D41).** An empty base gives `Whole` with the cause `base`. An empty selection beside a tier set that is not empty gives the same. A `/` row fires for each change (D6), so only an empty diff gives an empty selection.

### 5.5 Decisions: the records and the signals

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D27 | From slice 1, each composed re-check writes one record to `.evolve/test-selection-shadow.ndjson` through `testselect.Append`. The call comes after the gate results, beside `recordScopedShadow` (`go/cmd/evolve/cmd_composition_shadow.go:20-51`; the call at `cmd_composition_wiring.go:115`). | F13; the composed re-check is the one site that has the lane change, a green base and a test run today | A field in `scopedset.Record`: the scoped shadow judges another rule, the skip of a re-check. A call before the gates: a slow listing then delays the verdict. |
| D28 | The record holds the cycle and the scope of the `test` gate: `full`, `scoped` or `skipped`. `skipped` is a gate that ran no package and reported pass (`cmd_composition_wiring.go:99-101`, `:127-130`). The record also holds the selection with its reasons, the count of each reason, `unlisted`, `closure_gap`, `escapes`, `unnamed` and `tail_cut`. Only a record at `full` or `scoped` counts escapes. A record with `unnamed` true is never zero-escape evidence (D30). | F10, F11, F13, F30 | Two scope values: a skipped gate then shows zero escapes as evidence, for 102 of 200 changes (F10). A count only: an escape then has no package to check. |
| D29 | `closure_gap` lists the `importer` members that `changedpkgs.Scope.Enforced` of the composed scope does not keep (`gatescope.go:39-50`). | F3 | No gap field: the miss of the one-hop rule stays unmeasured in production. |
| D30 | `escapes` lists each package outside the selection that has a `FAIL\t<pkg>` line in the output of the composed `test` gate. It also lists each red key of a by-name member whose test is not among its names (F31). Each entry names the red tests of its package, or no test, as for `[build failed]`. A new field, `Reds.Packages`, gives the packages, and `baseattr.ParseGoTest` fills it from each such line. `unnamed`, an escape of an unknown package, is true when `Reds.Unnamed` is true, or when the gate failed with no package and no key (F30). `tail_cut` is true when the gate wrote more than its 64 KiB tail. | AC4, F22, F30, F31 | Red keys only: a build-failed importer has no key (F22). A second parser of the `FAIL` lines in `testselect`: two parsers of one stream. `unnamed` as a copy of `Reds.Unnamed`: a gate that fails before or after `go test` then shows zero escapes (F30). A new scope value `incomplete`: the scoped shadow already marks this case `Unnamed` (`cmd_composition_shadow.go:42-45`), so one rule serves both records. A by-name member as held for each test: the red of a hidden read then never counts (F31). The `apicover` gate as well: it runs with `-tags integration`, so it needs a second graph. |
| D31 | From slice 3, an escape counts as a disagreement when `baseattr.Attributor.Attribute` puts it in `LaneOnly`, or when its verdict is `Unjudged` (`go/internal/baseattr/attribute.go:20-21`, `baseattr.go:26-34`). An `Unnamed` red and a build-failed package give `Unjudged` (`baseattr.go:78-80`). So each counts until an attribution judges it. | A red of the base or a flake is not a miss of the selection. An unjudged red can be one (F22). | Each raw red: a red `main` then counts against T3c. `Unjudged` as no disagreement: the bar can then pass while the selection misses importers. |
| D32 | From slice 3, each full run with a green base writes a full-run record. It holds the base, the tip and the tags of its Go run. It holds the selection of the diff from the base to the tip, with those tags. It also holds the red keys and packages, the disagreements, the `Elapsed` of each package, `full_ms` and `selected_ms`. | AC4; F7, F13 | The time of the tier only: the tier does not run the packages that it drops or adds. |
| D33 | The full runs are `evolve wave suite`, with no tags, and the verdict records of the `batch` and `boundary` profiles (ADR-0177 decision 8). A verdict record counts only when its Go tier ran each package of the module and kept its `-json` stream. Its selection then uses the tags of that tier: `integration` for `make test-integration` (`go/Makefile:135-137`). A composed record at scope `full` is not a full run, because it holds only a text tail. | F2, F14, F25 | Each `batch` record: a record with no Go tier then counts as a full run with zero disagreements (F25). A new full run for the shadow: it costs a module run with `-race` for each record. |
| D34 | The per-package time and the reds of a full run come from its whole `go test -json` stream, through `tierreuse.Tap` with its `Elapsed` field (T3b D15, D34). A run with no whole stream writes no full-run record. Slice 3 runs `evolve wave suite` with `-json` through `Tap`, which prints the rebuilt text (T3b D15). | One parser of the `go test` stream; F22 | A parser of the plain `ok` lines: a second parser of one stream. A text tail: it can drop the early reds (F22). |
| D42 | From slice 3, each full-run record is evidence in the hash chain. The writer goes through the stage recorder: one `decision` record under the key `test_selection.full_run`, with the counts and the sha256 of the NDJSON line. Then it seals the scope, as `ledgerChain.Seal` does (`go/cmd/evolve/cmd_integration_chain.go:32-46`). The scope is the `pool` of the wave of the run (`poolScope`, `:26-28`). The version is `stageevidence.DecisionVersion` over the closure `internal/testselect` (`go/internal/stageevidence/version.go:31`). | Shadow-stage contract, E1 to E3 | The NDJSON file alone: it is not in the chain, so an edit or a deletion passes (E1). The whole record in the chain: the `Elapsed` of each of 409 packages makes each entry large. |
| D35 | From slice 4, at `shadow`, each tier call emits one signal and writes one decision record for each package that `enforce` drops. The tier runs its set of today. | Shadow-stage contract, rule S1; T3b D27 | One record for each selected package: an added package can never be an escape. |
| D36 | The signal codes are `BUILD_TEST_SELECTION` (module `build`) and `AUDIT_TEST_SELECTION` (module `audit`). The fields are `stage`, `tier_set`, `changed`, `importer`, `reader`, `would_add`, `would_drop`, `dropped_red`, `tier_ms`, `would_ms`, `whole` and `degraded`. | T3a F18: a code carries the prefix of its module | One code for both tiers: the registry refuses a code without the prefix of its module. |
| D37 | `ScorerFor` of each key counts a decision record with `would_skip` "true" and `failed` "true" as an escape. `failed` is "true" when the tier names the dropped package red and `baseattr` blames the change. | T3b D28 | The default scorer: it cannot see this escape (T3b F15). |
| D38 | `evolve wave latency` adds a `selection` measure to the `base` object (T0 D15, D16). It holds `n` for each scope (`full`, `scoped`, `skipped`), `coverage`, `disagreements`, `escapes`, `selected_ms` and `full_ms`. It gives them for each tier and for the full runs. It counts escapes only from records whose `test` gate ran, and it never counts a record with `unnamed` true as zero escapes. It reads the full runs from the chain (D42). | T0 D16, D17; D28, D30 | A new verb: `wave latency` already holds the scope of a wave. |

### 5.6 Failure modes

Each failure keeps the tier verdict of today. The rule: if a step of the selection fails, the tier runs its set of today (D24).

| Failure | Behavior | Record |
|---|---|---|
| `git diff` fails | No selection. | `whole` with the cause `diff` |
| The base is empty, or the selection is empty while the tier set is not | No selection. | `whole` with the cause `base` |
| `go list` fails or passes its limit of 30 s (D40) | No selection. | `whole` with the cause `graph` |
| A line of the listing cannot be parsed | No selection. | `whole` with the cause `graph` |
| `-e` reports a package broken | The package stays, with its deps (D3). | none |
| A changed directory is not in the graph | The other packages are selected. D5 still selects the importers of the directory. | `unlisted` counts it |
| `go/.test-reads` has a bad line | No selection. The guard of D16 fails the change that adds the line. | `whole` with the cause `rows` |
| The output of the `test` gate passes 64 KiB | The escapes come from the tail. | `tail_cut` is true |
| The `test` gate fails with no `FAIL` line and no key, for example in its `treewalk` steps (F30) | The escapes are not known. | `unnamed` is true (D30) |
| The record cannot be written | A WARN line. The verdict does not change. | none |
| A chain write fails (slice 3) | The recorder marks the scope `incomplete` (shadow-stage contract E2). The verdict does not change. | The scope does not count toward the bar |
| A panic in `testselect` | A recover guard keeps the verdict, as `scanShadow.guard` does (`go/internal/phases/ship/scanshadow.go:145-162`). | `degraded` names the panic |
| `policy.json` cannot load | The stage reads as `off`, with a WARN line. | none |

### 5.7 A worked example

Cycle 2720 landed `c84504636d` on 2026-11-29. It changed five paths:

- `go/internal/core/history_floor_test.go` and `go/internal/core/history_template_key_test.go`;
- `go/acs/cycle2720/predicates_test.go`;
- `.evolve/evals/core-history-template-key-from-content.md`;
- `.evolve/inbox/consumed/2026-11-24T09-10-43Z-core-history-template-key-from-content.json`.

**Today.** The audit tier runs `./internal/core/...`, which names 9 test packages. 8 of them link no changed package: `internal/core/advisor`, `auditfacts`, `carryover`, `defectledger`, `evidence`, `failurediag`, `failurelearning` and `outcome`. In the replay of F3, the one-hop rule of the scan backstop and the composed gate selects 117 packages. Only test files of `internal/core` changed, so no importer can see the change (F4).

**The selection.**

| Package | Reason | Source |
|---|---|---|
| `internal/core` | `changed`; `reader`, by name | D4; a `/` row and a tree-reading selection (F19) |
| `internal/adapters/ledger` | `reader`, by name | the row `.evolve/` (`datafiles.go:170`) |
| `internal/inboxmover` | `reader`, by name | the row `.evolve/inbox/consumed/` (`datafiles.go:537`) and a tree-reading selection |
| The other 36 packages of the `/` rows and the tree-reading tests | `reader`, by name | D6, D12; the first `/` row at `datafiles.go:93` |
| The 18 packages of the pack | `pack` | D39: the pack fires for each change |
| `acs/cycle2720` | `unlisted` | D9: the tag `acs` only |

**At `enforce`.** The audit tier runs `internal/core` in full, and the guard tests of D18 by name. It also runs each row of `go/.test-reads` that names one of these paths. It drops the 8 core subpackages, because none of them links a changed package and the selection does not hold them. The floor pack runs the pack and the `repocontract` rows by name, as today (D22). The importer backstop of the scan still runs its 117 packages, because T3c does not change the scan (D21).

## 6. Shadow measurement and the enforce bar

### 6.1 What the shadow records

The shadow changes no run (F15). It has three sources, each from its own slice.

| Source | Slice | What it proves |
|---|---|---|
| The composed re-check record (D27 to D30) | 1 | The selection over real changes and the live gap of the one-hop rule. The reds of a `test` gate that ran, outside the selection. |
| The full-run record (D31 to D34, D42) | 3 | The disagreements against a full run, and the time of each package, bound in the hash chain |
| The tier records (D35 to D37) | 4 | The packages that `enforce` adds or drops at each tier, and a dropped package that the tier names red |

A composed record shows the shape of the selection and its escapes, but it is not a full run (D33). It holds a 64 KiB text tail, and its scope is `skipped` for 102 of 200 changes (F10). So slice 3 gives the full-run evidence.

### 6.2 The enforce bar

Each tier flips on its own bar. The bar uses three consecutive full waves at one decision version, as T3b does. The plan asks for "several waves", and one wave is not enough (plan, section 8). A full wave here starts after slice 4 merges with the stage at `shadow`. It also needs local-first slice S3, because `evolve wave next` refuses to start at `local` before it (ADR-0177 decision 19).

Each of the three waves must meet each row of its tier:

| Row | Source | Audit tier | Build floor |
|---|---|---|---|
| 1. Coverage 1.0 (T0 D17): each tier call carries a T3c signal | `AUDIT_TEST_SELECTION`, `BUILD_TEST_SELECTION` | yes | yes |
| 2. No escape in the chain of the stage | `evolve stage verify test_selection.<tier>.stage` | yes | yes |
| 3. Zero disagreements in the full-run records of the wave | the chained full-run records (D42), through the `selection` measure (D38) | yes | yes |
| 4. At least 10 full-run records with a selection that is not `Whole` | the chained full-run records, through the `selection` measure | yes | yes |
| 5. The wave median of `would_ms` is at most the wave median of `tier_ms` | `AUDIT_TEST_SELECTION` | yes | no: the floor only adds readers |

Over the three waves, `evolve stage verify` must return `ready`. The promotion data of the seed is `MaxEscapes` 0 and `MinDecisions` 90. The floor drops no package (D23), so its chain holds no `would_skip` record. Its `MinDecisions` is therefore 0, and rows 3 and 4 carry its evidence.

With zero disagreements in 30 full-run records, the 95% upper bound of the miss rate is about 10% (synthesis: the rule of three, 3/n). This bar is weaker than T3b. A miss at a tier costs one round when the next landing runs the Go tier of the `batch` profile (plan D6). A landing of only `.evolve/inbox/` paths, or of `.md` files under `docs/reports/`, `docs/research/` or `docs/private/`, runs no Go tier (F25). For such a landing, the next landing that runs the Go tier is the backstop.

**Local evidence only.** Each source is a file on this host: the run streams, the stage chain, the NDJSON records and the verdict records of the local floor. A GitHub CI run is not a source (ADR-0177 decision 2).

**Why row 5 binds the audit tier only.** At the audit tier, `enforce` drops the spill and adds readers. If the readers cost more than the spill, `enforce` makes the tier slower, and the stage stays at `shadow`. At the floor, `enforce` only adds readers, so its purpose is an earlier red, not time.

## 7. Rollback

| Step | Effect | Proof |
|---|---|---|
| Set `test_selection.<tier>.stage` to `shadow` | The tier runs its set of today and keeps its records. | AT14 |
| Set the stage to `off` | No graph load, no record, no signal and no decision record. | AT14 |
| Revert slice 1, 2 or 3 | The records stop. No verdict rule changes. A revert of slice 1 also removes `OldPath`, which no caller of today reads (F28). | AT6, AT3c |
| Revert a row of `go/.test-reads` | The guard of D14 turns red. Only an added row is safe. | AT9 |

AC5 asks that the rollback value runs "the full set". The build floor and the audit tier never ran the full set (F2). So the rollback value runs the set of today, which is the set before T3c (Q2).

## 8. Red-first acceptance tests

Each test fails on `8c239d5e60` for the reason in the last column. The builder names each test when it writes it. Each slice keeps its changed functions at 100% coverage (AC5).

| Id | Behavior | Slice | Red today because |
|---|---|---|---|
| AT1 | A fixture module has five packages. `b` imports `a`. The test of `c` imports `h`, which imports `a`. `d` reads `docs/x.md` under a row, and `e` is apart. A change of `a.go` and `docs/x.md` selects `a` (`changed`), `b` and `c` (`importer`) and `d` (`reader`). `e` is not selected. | 1 | `testselect` does not exist. `ImporterClosureChecked` misses `c` (F3). |
| AT1b | `t` embeds `templates/x.tmpl`, `g` embeds `tpl`, and `j` embeds `all:assets data/*.json`; `u` imports the three. `sp` embeds `inner/f.txt` of the package `sp/inner`, and `spu` imports `sp`. A change or a delete of a file that `t`, `g`, `j` or `sp` embeds selects the embedder (`changed`) and `u` or `spu` (`importer`). A move of `tpl/sub/c.tmpl` out of `tpl` does the same. `v` embeds `w.json` through a test file only, and `vi` imports `v`: a delete of `w.json` selects `v` (`changed`), and not `vi`. A change of another file below `t`, in a directory with no package, selects `t` (`changed`). | 1 | `testselect` does not exist. `PatternOf` maps `templates/x.tmpl` to a directory that is not a package (F18). A rule over `EmbedFiles` misses each importer after a delete (F26). |
| AT1c | Packages `cmd/tool` and `cmd/snap` have no test file and import `a`. A change of the API of `a` selects both as `importer`. A move of the directory `a` to `b` selects both as `importer` too. A change of a file of `cmd/tool` selects it as `changed`, not `unlisted`. | 1 | `testselect` does not exist. A rule over test binaries only misses both (F27). |
| AT2 | A reader of `docs/x.md` with no row is not selected. A row `docs/` selects it. A row `/` selects its package for each change: a non-Go change, a `.go` change and a `_test.go` change. Each selected package has at least one reason. | 1 | `testselect` does not exist. |
| AT2b | A fixture has four rows: `/`, `go/`, `go/internal/x/` and the file `go/internal/x/p.go`. It also has a pack of two patterns and one tree-reading selection. A change of only `go/internal/x/p.go` fires the four rows, the tree-reading selection and each package of the pack (`pack`). A change of only `go/internal/x/p_test.go` fires the same, except the row of the file. A change of only `.evolve/policy.json` fires the `/` row, the tree-reading selection and the pack. | 1 | `testselect` does not exist. The rows of `ByNameTestsFor` are not a selection with reasons (F19). |
| AT3 | A change of `go/go.mod` gives `Whole`. A change of `go/Makefile` gives only the readers of its rows. | 1 | `PatternOf` maps both to `./...` (F11). |
| AT3b | In a scratch repository, a commit moves `go/a/x.go` to `go/b/x.go`, and `go/a` keeps another file. It also moves `docs/x.md` to `docs/y.md`. `ChangedFilesChecked` returns one entry for each move: the new `Path`, `Added` true and the old `OldPath`. The selection holds `a` and `b` (`changed`), the importers of `a` and of `b`, and the readers of `docs/x.md`. | 1 | `ChangedFilesChecked` keeps only the new path (`changedfiles.go:33`, F20). |
| AT3c | Guard: a commit moves the package `go/internal/r` to `go/internal/r2`. `GateScope` and `FromGitChecked` give the same patterns as before slice 1, and no pattern of `go/internal/r`. `TestChangedFilesChecked_RenameIsAddedAtTheDestination` (`changedfiles_test.go:37-44`) stays green. | 1 | Guard for D2: it turns red when `--no-renames` reaches the shared `git diff` (F28). |
| AT4 | A test file with `//go:build integration` imports `a`. The loader of D40 with `-tags integration` selects its package, and the loader with no tags does not. | 1 | No graph with tags exists (F7). |
| AT5 | A fixture output of the composed `test` gate has a red key inside the selection and a red key outside it. It also has a `FAIL\t<pkg> [build failed]` line of a package outside it, and a panic. The record has two escape packages: the first with its test name, the second with no test. It also has `unnamed` true, the scope, the reasons and a `closure_gap` that holds `c`. An empty `GateScope` gives the scope `skipped`, and the measure counts no escape from it. A failed gate with no `FAIL` line and no key, before or after `go test`, gives `unnamed` true and never zero escapes. | 1 | No record exists. `ParseGoTest` names no package for the `[build failed]` line (F22), and gives `Unnamed` false for a gate output with no `FAIL` line (F30). |
| AT5b | The selection holds `r` by name, with test A only. The output of the composed `test` gate has the `--- FAIL:` line of test B and `FAIL` for `r`. The record has the escape `r` with test B. If the selection holds `r` as a whole package, the record has no escape. | 1 | No record exists. A rule for each package counts `r` as held (F31). |
| AT6 | Guard: only `core`, `ciparitygate` and `cmd/evolve` import `testselect` or `testselect/inputs`. `phases/ship` does not. The guard test is the list of record, and the change that adds `fastcheck` adds it to that list. `composedGatesTo` still passes the packages of `GateScope`, and `evolve wave suite` still runs `-count=1` over `./...`. | 1 | Guard for D21. |
| AT7 | `ParseGraph` keeps the module deps of each `x.test` binary and removes the ` [x.test]` suffix. It keeps the line of a package that `-e` reports broken, with the absent import in its deps. In a fixture, package `e` imports a deleted package `gone`, and a change of `gone` selects `e` as an `importer`. A line that cannot be parsed gives `Whole` with the cause `graph`. A change of only `_test.go` files adds no importer. | 1 | `ParseGraph` does not exist. |
| AT8 | A row of `go/.test-reads` that is in `DataFileReads()` fails the guard of D16. A bad line fails the parse. The adapter adds the guard row of D18, so a change of `go/.test-reads` selects the guard tests. | 2 | The file does not exist. |
| AT9 | The fixtures are one package for each idiom of T3a F15, and one package with a climb inside the module. Each one with no row fails the guard of D14. The calibration of D15 holds the 96 directories. | 2 | No guard exists. |
| AT10 | A `testinput.Path(t, "docs/a.md")` call with no row of its package for `docs/` fails D17. A `Root` call with no `/` row fails. | 2 | No link exists. |
| AT10b | A fixture tree tracks the link `.agents/skills/x`, which points at `../../skills/x`. A row at `.agents/skills/x/` fires for a change of `skills/x/SKILL.md`. A row at `skills/x/` fires for a change of the link. A test that reads a `.go` file of a package that it does not link, with no row, fails the guard of D14. | 2 | The adapter does not expand links, and D14 flags only non-Go reads (F32). |
| AT11 | Two full-run fixtures, each with a base, a tip and a `-json` stream. In the first, `baseattr` gives one `LaneOnly` key and one `BaseRed` key outside the selection: one disagreement. In the second, a panic makes the verdict `Unjudged`: one disagreement. In a third, a by-name member has a `LaneOnly` red test outside its names: one disagreement. Each record has `full_ms` and `selected_ms`. The chain holds each record, and an edit of an NDJSON line fails the digest check. | 3 | No full-run record exists. |
| AT11b | A `batch` verdict record of a change of only `docs/research/x.md` has no Go tier, so it writes no full-run record. A `batch` record whose Go tier ran each package with `-tags integration` writes one, with the selection of the graph of that tag. | 3 | No full-run record exists. |
| AT12 | A fixture change edits package `p` and one path of a row of `go/.test-reads`. `p` has two subpackages that do not import it, and a third that imports it. At `shadow`, the audit tier runs its set of today, with the graph of the tag `integration`. The signal has `would_drop` 2 and `would_add` 1, and the third subpackage is not dropped. | 4 | No stage key exists. |
| AT13 | At `shadow`, a dropped package that the tier names red, with a `LaneOnly` verdict, gives a decision record with `failed` "true", and `stage verify` returns `not ready`. | 4 | `ScorerFor` returns the default scorer (T3b F15). |
| AT14 | From `enforce` to `shadow`, the next audit tier runs its set of today. At `off`, the lister, the record writer and the signal sink get no call. | 4, 5 | No stage key exists. |
| AT15 | At `enforce`, the audit tier runs the `changed` members, the readers of `go/.test-reads` and the guard row, and the tier-set members that the selection holds. A by-name row runs as a `-run` selection only for a package outside the tier set. A tier-set member that a by-name row holds runs as a whole package. A `Whole` selection runs the set of today. An empty `WorktreeBaseSHA` gives `Whole` with the cause `base`, and so does an empty selection beside a tier set that is not empty. | 5 | No enforce path exists. |
| AT16 | At `enforce`, the floor adds the readers of `go/.test-reads` and of the guard row to its unit pass, and only those. | 5 | No enforce path exists. |

Each of these mutation probes must turn a test red:

- read the build deps in place of the deps of the test binary (AT1, the package `c`);
- ignore the embed patterns (AT1b);
- match a changed path against `EmbedFiles` in place of the embed patterns (AT1b);
- keep the `all:` prefix of a pattern (AT1b);
- match a directory pattern against the path only, not against the directories above it (AT1b);
- match a path only against the patterns of its nearest listed package (AT1b, the package `sp`);
- select only packages that have a test binary (AT1c);
- give the `importer` reason for a change of only `_test.go` files (AT7);
- select a reader with no row for each non-Go change (AT2);
- match the rows against non-Go paths only (AT2b);
- fire the pack only for a change with a `.go` path (AT2b);
- keep only the last path of a line of `git diff` (AT3b);
- add `--no-renames` to the `git diff` of `ChangedFilesChecked` (AT3c);
- skip a package that `-e` reports broken (AT7);
- drop a `FAIL` line with no test key (AT5);
- copy `Reds.Unnamed` as it is for a failed gate (AT5);
- count escapes from a record at scope `skipped` (AT5);
- hold each test of a by-name member as selected (AT5b, AT11);
- drop the tags that the loader gets (AT4);
- count a `BaseRed` key as a disagreement (AT11);
- count an `Unjudged` verdict as no disagreement (AT11);
- count a `batch` record with no Go tier as a full run (AT11b);
- load the graph with no tags at the audit tier (AT12, slice 4);
- drop a tier-set package that the selection holds as an importer (AT12, AT15);
- run a tier-set member by name (AT15);
- match a row only against the path of a link, not its target (AT10b).

## 9. Build slices

### 9.1 The slices

| Slice | Content | Decisions | Tests | Needs |
|---|---|---|---|---|
| 1 | The selector, its inputs package, the field `OldPath`, the packages of `FAIL` lines and the composed record | D1 to D12, D21, D26 (the fragment), D27 to D30, D39, D40, D41 (the composed base), D43 | AT1 to AT7, AT1b, AT1c, AT2b, AT3b, AT3c, AT5b | No code of T3a or T3b. It lands after T3b S1 (section 9.3). |
| 2 | `go/.test-reads`, its guards, the guard row, the calibration, the expansion of tracked links and the rows of the 67 readers of F8 | D13 to D18, D44 | AT8 to AT10, AT10b | T3a slice 3 (T3a D23 to D25, D35) and T3a slice 1 (`testinput`, staged) |
| 3 | The full-run record, its time, the base check and its chain | D31 to D34, D38, D42 | AT11, AT11b | T3b S2a (`Tap` with `Elapsed` and the rebuilt text, T3b D15, D34) |
| 4 | The stage keys, the seeds, the tier signals, the decision records, the scorer and the manifest rows of D26, at `off` by default | D19, D20, D26 (the rows), D35 to D37 | AT12 to AT14 | Slices 1 to 3; T3b S2a and S2b (the tiers run `-json`, T3b D21) |
| 5 | The enforce path of each tier | D22 to D25, D41 (the tiers) | AT14 to AT16 | Slice 4. The flip needs the bar of section 6.2. |

The item names T3b as a dependency of T3c. Slice 1 needs no code of T3b, but it edits two files that T3b S1 also edits (section 9.3). Slices 3 to 5 need the T3b decisions that the last column names.

### 9.2 The route

Slice 1 edits `integrity_surface.go` (D26) and `baseattr` (D30), which is protected (`integrity_surface.go:283`). Slice 2 adds the guards under the fragment of D26. Slices 4 and 5 edit `ciparitygate/`, `core/` and `gateregistry/`. Each slice is thus a console build. The review fleet runs, and the console attests the run.

Each slice lands only through the local console landing of ADR-0177, decision 18:

1. The console commits the slice on a console branch with `evolve ship --class manual`. At `local`, this ship pushes nothing.
2. The console records the slice with `evolve integration record --branch B`.
3. The local landing composes the slice, verifies it on the local floor and moves the integration main.

Until the two verbs of steps 1 and 2 are on the integration main, a built slice waits in the landable queue of the console. No slice opens a GitHub PR, pushes a branch or runs `evolve integration batch`.

### 9.3 The first build slice

Slice 1 is one unit of the local landing. It changes no verdict rule, no policy key, no signal code and no input of a gate of today. It adds two fields that no caller of today reads: `ChangedFile.OldPath` (D2) and `Reds.Packages` (D30). AT3c guards the first.

Its cost is one listing with the embed patterns for each composed re-check, after the gate results. Three runs took 4.96 s to 5.42 s on a loaded host, and 1.09 s to 1.17 s on a lighter one (F7). The limit is 30 s (D40).

- `go/internal/testselect/` (new, standard library only):
  - `Select`, `Input`, `Selection`, `Package`, `Row` and the reasons `changed`, `importer`, `reader` and `pack`;
  - `ParseGraph` for the text of D3;
  - `Record` and `Append` for `.evolve/test-selection-shadow.ndjson`, in the form of `scopedset.Append` (`record.go:24-37`).
- `go/internal/testselect/inputs/` (new): the loader of D3 with its limit of 30 s, and the adapters of `DataFileReads()`, `TreeReadingTests()` and `Packages()` (D40).
- `go/internal/testselect/modulefile/` (new, standard library only): `ChangesEveryPackage`, the one list of the module files of D7.
- `go/internal/changedpkgs/changedfiles.go`: the field `OldPath`, filled from the second field of an `R` or `C` line (`:28-33`, D2). The `git diff` of `:22` does not change.
- `go/internal/changedpkgs/pathpattern.go`: `PatternOf` takes the module files from `testselect/modulefile`. Its result does not change.
- `go/internal/baseattr/parse.go`: `Reds.Packages`, filled from each `FAIL\t<pkg>` line (D30).
- `go/cmd/evolve/cmd_composition_shadow.go`: `recordSelectionShadow`, called after the gate results, beside `recordScopedShadow`. It lists the graph with no tags, because the `test` gate runs `make test` with no tags (`go/Makefile:114`). It sets `unnamed` for a failed gate with no package and no key (D30).
- `go/cmd/evolve/cmd_composition_wiring.go`: `composedGatesTo` passes its scope (`:108`) to the recorder, for `closure_gap` (D29). `tailWriter` counts the bytes that it drops, for `tail_cut` (D30).
- `go/internal/guards/integrity_surface.go`: the row of D26.
- The package notes `docs/architecture/packages/internal-testselect.md`, `internal-testselect-inputs.md` and `internal-testselect-modulefile.md`. The note `internal-changedpkgs.md` gets two lines, and `internal-baseattr.md` gets one line.
- `go/.apicover-enforce`: add `./internal/testselect`, `./internal/testselect/inputs` and `./internal/testselect/modulefile`, one package pattern on each line.
- Tests AT1 to AT7, AT1b, AT1c, AT2b, AT3b, AT3c and AT5b, each red first. AT3c is a guard, so it is green first and red under its mutation probe.

**Landing order.** Slice 1 lands after T3b S1, or rebases onto it. The staged T3b S1 adds lines to `go/.apicover-enforce` after `./internal/testverdict` (`:770`) and to `integrity_surface.go` after `:228`. Slice 1 adds lines to the same two files.

Slice 1 meets AC1, the selection part of AC2, and the composed part of AC4. It gives T4c the function of its D7.

## 10. Relations to the sibling components

| Component | Relation | What T3c needs, or gives |
|---|---|---|
| T0 | T0 gives no per-package time (T0-Q5). Its `base` object and its coverage rule carry the T3c measure. | T3c needs T0 D15 to D17 for D38. Until T0 S1 lands, the measure prints at the top level of the report. |
| T3a | The detector, the list `go/.testinput-outside` and the helper `testinput.Path` of T3a mark the readers outside `go/`. | Slice 2 needs T3a D23 to D25 and D35. T3c adds D17, which ties a literal path of `Path` to a row. |
| T3b | T3b removes the repeats of one package across tiers, and T3c removes the packages that a change cannot reach. Both act for each package, so they compose (T3b section 10). | Slices 3 and 4 need T3b D15, D21 and D34. Slice 1 lands after T3b S1, because both edit `go/.apicover-enforce` and `integrity_surface.go`. T3c gives T3b nothing. |
| T3d | The hub is in 91 of 97 selections (F5). | When the shards of T3d bring the hub under the budget, the `importer` reason can join the audit tier (Q3). |
| T4b | T4b has no technical need of T3c (T4b F13). | Nothing. |
| T4c | T4c tier 2 is the importer closure until T3c lands (T4c D7). | Slice 1 gives `testselect.Select` with a reason for each package. T4c D6 can then read the exact packages from it, in place of the change of `importerclosure.go` in T4c S1b. |
| ADR-0177 | The `batch` profile runs the full Go set on a landing whose router selects the Go tier (F25). Its verdict record lists the red packages and tests (`local-first-integration.md:221`). | D33 reads such a record when its Go tier ran each package and kept its `-json` stream. |
| ADR-0166 | The composed gate keeps `GateScope` (D21). | Q1: `GateScope` plus the selection. |

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| One selection for the build floor and the audit tier | AT6, the import check | New in slice 1 |
| The composed verify and the scan never take a list from `testselect` | AT6 | New in slice 1 |
| Each selected package has a reason | AT2 | New in slice 1 |
| The closure follows the test binary, not the build deps | AT1 and its mutation probe | New in slice 1 |
| An embedded file is an input of the package that embeds it, after a delete or a move too | AT1b and its mutation probes | New in slice 1 |
| A package with no test file is an importer | AT1c and its mutation probe | New in slice 1 |
| A row matches each changed path, and the pack has its own reason for each change | AT2b and its mutation probes | New in slice 1 |
| A move keeps both of its paths | AT3b | New in slice 1 |
| Slice 1 changes no input of a gate of today | AT3c and its mutation probe | New in slice 1 |
| A broken importer stays in the graph | AT7 | New in slice 1 |
| An escape names its package, a build failure included, and a failed gate with no name is `unnamed` | AT5 | New in slice 1 |
| A red test outside the names of a by-name member is an escape | AT5b, AT11 | New in slices 1 and 3 |
| Each reader outside its directory has a row, a reader of Go source included | AT9, AT10b, with the calibration of D15 | New in slice 2 |
| A row fires for a tracked link and for its target | AT10b | New in slice 2 |
| One home for each row | AT8 | New in slice 2 |
| The full-run evidence is in the hash chain | AT11 | New in slice 3 |
| `off` changes nothing | AT14 | New in slice 4 |
| The stage has its seed, its signal and its scorer | AT13 and the conformance tests of `gateregistry` | New in slice 4 |
| At `enforce`, a tier never drops a package that its tier set and the selection hold, and runs each such package whole | AT12, AT15 | New in slices 4 and 5 |
| The selector and its inputs are on the protected surface | The manifest rows of D26 | New in slices 1 and 4 |

## 12. Limits

- The graph is the graph of the tree that the tier tests. The counts of F3 to F6 use the graph of `8c239d5e60` for each of the 97 commits, not the graph at each commit.
- A test that reads through a child process, the network or the clock can break with no link and no row. The full set of the `batch` profile is the backstop (plan D6).
- The `batch` profile runs no Go tier for a landing of only `.evolve/inbox/` paths, or of `.md` files under `docs/reports/`, `docs/research/` or `docs/private/` (F25). A reader of such a path that turns red shows at the next landing that runs the Go tier.
- The guard of D14 is static. A path that the code builds at run time from data escapes it. The full-run records count such a miss as a disagreement.
- The text scan of F8 gives an upper bound. The calibration of D15 decides each directory by hand.
- With zero disagreements in 30 records, a miss rate up to about 10% stays possible (section 6.2).
- Each selection holds the 38 packages of the `/` rows and the tree-reading tests, and the 18 of the pack (F19, F29). The tiers do not run them, because the floor pack runs them (D22, D23). The records count them for recall.
- The build floor reads its own changed paths with `git diff --name-only`, with no `--no-renames` (`go/internal/core/phase_bindings_selfcheck.go:41`). T3c does not change that list. At `enforce`, the floor takes only readers from the selection (D23).
- A composed record holds a 64 KiB tail. `tail_cut` marks a record whose early reds can be absent.
- A full run outside a wave has no `pool` scope, so it writes no full-run record (D42).
- T3c does not lower the cost of the hub. The audit tier keeps the hub when the hub is a changed package.
- T3c does not change the ship scan or the composed re-check. Their gaps of F3, F10, F11 and F18 stay until the operator decides Q1.
- No local tier runs on Linux (ADR-0177 decision 10). A red that only Linux shows is outside the reach of T3c.

## 13. Open questions

| Id | Question | Recommendation |
|---|---|---|
| Q1 | Plan D6 and D7 keep selection out of the composed verify, but ADR-0166 scopes the composed `test` gate through `GateScope` (F14). That gate misses 13.0% of links (F3) and skips 102 of 200 changes (F10). Which rule holds? | The composed verify never narrows. At `local`, the `batch` profile runs the full Go set of plan D6 when the router selects the Go tier (F25). After slice 3 shows zero disagreements, a separate console item can run `GateScope` plus the selection. The union closes the gaps of F3, F10, F11 and F18, and it drops no package that `GateScope` runs. That item amends ADR-0166 decisions 1 and 4. The operator decides. |
| Q2 | AC5 asks that the rollback value runs the full set. The build floor and the audit tier never ran it (F2). Does the rollback return to the set of today? | Yes. A return to a full set adds a module run with `-race` at each tier. |
| Q3 | The item puts the importers in the selected set at the build and audit tiers. T3c keeps them out of the tier runs and gives them to T4c (D22, D25). Is this split accepted? | Yes, until T3d brings the hub under the budget. The importer red of F12 then shows in the pane through T4c, at the cost of the Go cache. The tier-set members that are importers still run (D22). |
| Q4 | The plan lists `gatescope.go`, `importerclosure.go`, `scopedset.go` and `scopedelta.go` for T3c. T3c changes none of them in slices 1 to 5. Does the file list change? | Yes. `scopedelta` is not a selection (F17). The other three serve the scan and the composed gate, which D21 keeps apart. The one-hop rule of `importerclosure.go` stays until Q1, as a second rule that the spec marks for removal. T3c changes only two files: `changedfiles.go` gets the field `OldPath` for moves (D2), and `PatternOf` in `pathpattern.go` takes the module files from `testselect/modulefile` (D7). Only `testselect/inputs` reads `OldPath`, and the result of `PatternOf` does not change. |
| Q5 | Row 5 of the bar can keep the audit tier at `shadow` when its readers cost more than its spill. Is that the right result? | Yes. Then T3c at the audit tier costs more than it saves, and the console narrows the rows of `go/.test-reads` first. |

## 14. Review rounds 1 and 2 and their fixes

### 14.1 Round 1

The round-1 critic review gave the verdict FAIL with 14 findings. Revision 2 fixed each of them, and it rejected none. Each CRITICAL and HIGH fix lands in slice 1 with a red-first test. Revision 3 replaces part of the fixes of R1 and R3 (S1 and S3 in section 14.2).

| Finding | Severity | Fix in revision 2 |
|---|---|---|
| R1. The selection misses changes of embedded files. | CRITICAL | F18; D3, D4, D5; AT1b; the probe "ignore `EmbedFiles`" |
| R2. A `.go` change does not select the tests that read Go source as data. | CRITICAL | F19; D6, D12, D39; AT2, AT2b; the probes for the rows and the pack |
| R3. A move loses its old path. | CRITICAL | F20; D2 with `--no-renames`; AT3b; the probe for the last path |
| R4. The parser skips a broken importer. | CRITICAL | F21; D3, D5, D9; AT7; the probe for a broken package |
| R5. A build failure is not an escape, and an unjudged red is not a disagreement. | HIGH | F22; D30, D31, D34; AT5, AT11; the probes for `FAIL` lines and `Unjudged` |
| R6. A skipped gate looks like evidence. | MEDIUM | D28, D38; AT5 |
| R7. `enforce` drops the subtree importers. | MEDIUM | F23; D22; AT12, AT15 |
| R8. The Q1 recommendation narrows the composed verify. | MEDIUM | Q1: `GateScope` plus the selection |
| R9. A `batch` record with no Go tier counts as a full run. | MEDIUM | F25; D32, D33; sections 6.2 and 12; AT11b |
| R10. The tiers name no base. | MEDIUM | F24; D41; AT15 |
| R11. The inputs of the selector are not protected. | MEDIUM | D18, D26, D40; AT8 |
| R12. The full-run records are not in the hash chain. | MEDIUM | D42; section 6.2; AT11 |
| R13. The `apicover` line is wrong, and slice 1 and T3b S1 edit the same lines. | LOW | Sections 9.3 and 10 |
| R14. The tag probe cannot run in slice 1, and the listing limit is too long for a landing. | LOW | F7, D27, D40; section 8 |

**One change goes past the review.** D6 now fires the `/` rows for each change, and the `/` rows hold the hub. So D22 and D23 run at the tiers only the readers that the floor pack does not run. These are the rows of `go/.test-reads` and the guard row. Without this rule, the audit tier at `enforce` runs tests of the hub by name for each change.

### 14.2 Round 2

The round-2 review gave the verdict FAIL with 9 findings. Revision 3 fixes the 2 CRITICAL, the HIGH and the 4 MEDIUM findings, and it changes nothing else. Each fix has a red-first test. The slice-1 tests of S1 to S6 ran first as prototypes in a scratch module.

| Finding | Severity | Fix in this revision |
|---|---|---|
| S1. A delete of an embedded file, or a move out of its directory, misses the importers of the embedder. | CRITICAL | F26; D3, D4, D5, D43; AT1b; the probes for the patterns, `all:`, the directory and the nearest package |
| S2. A package with no test file that links a changed package is never selected. | CRITICAL | F27; D3, D5, D9; AT1c; the probe for test binaries only |
| S3. `--no-renames` in the shared `ChangedFilesChecked` changes a live verdict, so slice 1 is not shadow-only. | HIGH | F28; D2 with the field `OldPath`; sections 5.2, 7 and 9.3; AT3b, AT3c; the probe for `--no-renames` |
| S4. The pack fires only for a change with a `.go` path. | MEDIUM | F29; D39, the flow of section 5.1, sections 5.7 and 12; AT2b; the probe for the pack |
| S5. A failed gate with no `FAIL` line and no key shows zero escapes. | MEDIUM | F30; D28, D30, D38, section 5.6; AT5; the probe for `Unnamed` |
| S6. A red test outside the names of a by-name member is not an escape, and `enforce` runs a tier-set member by name. | MEDIUM | F31; the term "Disagreement", D22, D30; AT5b, AT11, AT15; two probes |
| S7. Slice 2 misses the reads of Go source of another package, and the tracked links. | MEDIUM | F32; D14, D15, D44, all in slice 2; AT10b; the probe for links |
| S8. Three small gaps: the fixture of AT3b, `.go` files under `testdata`, and cgo inputs. | LOW | Part 1 is fixed: the rewrite of AT3b for S3 keeps another file in `go/a`. Parts 2 and 3 are deferred, not rejected (below). |
| S9. The check of round 1. | INFO | No change. |

**Why parts 2 and 3 of S8 wait.** [ADR-0126](adr/0126-every-iterative-loop-converges-or-escalates.md) decision 2 defers each MEDIUM and LOW finding at round 3, and files it. The console took S4 to S7 into this round, and not S8.

Part 2 needs no change of the design: D4 already gives the owner of each `testdata` path, and only an AT is absent. The 24 tracked `.go` files under `testdata` in `apicover`, `overlap` and `adapters/codeindex/gotypes` are its cases (`git ls-files`). Part 3 has no case today: `go list -e` gives 0 `CgoFiles`, `SFiles`, `HFiles` and `SysoFiles` in the module. The console must file both for the builder of slice 1.

**Two changes go past the review.** First, the review asked to match a path against its nearest listed package. A scratch module shows that a package can embed a file in the directory of another package (F26). So D43 checks each listed package at or above the path. Second, D3 drops the three embed-file fields, because the patterns cover each embedded file (D43).

**The scratch evidence.** The modules are under `/private/tmp/claude-501/-Users-danleemh-ai-claude-evolve-loop/f0748469-0221-4c12-b329-91782f1f5e57/scratchpad/t3c-r3`, run on 2026-12-01 with Go 1.27.2 and git 2.54.0. The fixture `repo`, its scenario copies `sc-*` and the module `nest` give the listings, the diffs and the outputs of F26 to F31. The module `proto` runs each slice-1 test of this round against the rules of revisions 2 and 3. 6 of 6 subtests fail on revision 2, and 6 of 6 pass on revision 3. Its 9 mutants each turn a revision-3 subtest red.
