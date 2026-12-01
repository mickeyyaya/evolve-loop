# Throughput T3b: one green test result serves the later tiers of a cycle on the same tree

> - **Plan:** `docs/plans/pipeline-throughput-10x-2026-11.md`, component T3b (PR #1967, not yet on `main`).
> - **Research:** `docs/research/pipeline-throughput-10x-2026-11.md` (PR #1967), findings F3.1 to F3.7 and requirement R6.
> - **ADR:** [ADR-0134](adr/0134-fleet-landings-scale-through-content-keyed-verification-and-group-commit.md), decisions 2 to 4 and 16. They hold the key and the shadow rule, so T3b adds no ADR (section 13, Q1).
> - **Local substrate:** ADR-0177, `docs/architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md`, and its design `docs/architecture/local-first-integration.md`. Both are proposed, in the worktree `cl-local-first-integration`, and not yet on `main`. T3b reads only local evidence (section 6.4).
> - **Inbox item:** `throughput-t3b-same-tree-reuse`.
> - **Sibling specs:** `docs/architecture/throughput-t0.md`, `throughput-t3a.md` and `throughput-t2a.md`, each in its own worktree and not yet on `main`. Section 10 names what T3b needs from each sibling.
>
> This file is the spec of record for the reuse of a green package result across the tiers of one cycle. It holds the key, the records, the admission rule, the audit-tier stage, its signals and its evidence. [The shadow-stage contract](shadow-stage-contract.md) holds the rules of each stage key. [internal-testkey](packages/internal-testkey.md) and [internal-testverdict](packages/internal-testverdict.md) hold the key and the store.
>
> **Terms used throughout:**
>
> - **Tier:** one host test run of a cycle. The floor runs after build, the audit tier (the CI-parity integration tier) runs in audit, and the scan runs in ship.
> - **Tree id:** the SHA-256 digest over the path, the mode and the content of each tracked and untracked file of the worktree (`go/internal/phases/ship/scanshadow_tree.go:35-87`). T3a moves this walk to `go/internal/treeunits`, as the value of the unit `/` (T3a D8, D16).
> - **Command key:** the flags of a `go test` command that change the test binary or the verdict, in a fixed form (D3).
> - **Full key:** the key of `testkey.Compute`: the package, the toolchain, the command key, the tree id and the values of the named environment variables.
> - **Canonical command:** the one `go test` command and environment that the floor and the audit tier share after slice S3 (D12, D13).
> - **Record:** one green package result in the verdict store, with its full key, its gate and its cycle.
> - **Admit:** the decision that a record proves the result of a planned package run (D5).
> - **Escape:** an admitted package that then fails in a real run. The term comes from the shadow-stage contract.
> - **Decision record:** one record of the stage evidence chain for one admitted package (D27). `evolve stage verify` scores these records.
> - **Decision version:** the digest of the closure of the seed and of its policy subtree (`go/internal/stageevidence/version.go:31-54`). `evolve stage verify` counts only the records of the current version (`go/internal/stageevidence/score.go:314-318`).
> - **Paired package:** a planned package of the audit tier with a floor record of its cycle and tree id in the store index (D33).
> - **Full wave:** a wave whose first cycle ran with the named slices merged and the stage at `shadow` (sections 6.2 and 6.3).
> - **h:** the share of the packages of an audit tier that a floor record admits.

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
14. [Changes after the reviews of 2026-12-01](#14-changes-after-the-reviews-of-2026-12-01)

## 1. Request

The operator approved the 10x plan on 2026-11-30 (plan, section 10). T3b closes requirement R6 of the research: "The audit tier and the scan must reuse the result of the floor on an unchanged tree. A `-count=1` full run must stay at each boundary." The red test of the plan is "The audit tier takes the floor result for an unchanged tree" (plan, section 6.1).

The console gave this design a note: "Reuse one verified result across the build floor, the audit tier and the ship scan when the tree is the same." The note adds: "the key must be the tree hash plus the test command, never a timestamp."

## 2. Goals

| Goal | Measure | Target |
|---|---|---|
| G1 The audit tier takes the floor result for an unchanged tree | AT1 at `enforce` | The tier runs no `go test` for an admitted package |
| G2 The key holds no time | The fields of the full key (D2) | 0 time fields |
| G3 The floor and the audit tier run one command | `tierreuse.CommandKey` of both (AT4) | Equal after S3 |
| G4 No stale pass reaches `enforce` | Escapes in the chain over three full waves of shadow (section 6.3) | 0 |
| G5 Less audit-tier test time | The median `wall_ms` of `HOST_TEST_RUSAGE` with `source=audit-tier` for each cycle (D29). It compares the first full wave at `enforce` with the last full wave at `shadow`. | A fall of at least 0.9 × the median `would_save_ms` for each cycle of that shadow wave |
| G6 Each real run and each boundary run keeps `-count=1` | AT7 | 100% |

The factor 0.9 of G5 comes from D18 and D22: at `sample_every` 10, the tier still runs one admitted package in 10. Wave 194 spent 16h12m4s of audit host time (F1).

The order of the goals is the order of the slices (section 9). G2 and G6 hold from the first slice. G1 holds only at `enforce`.

## 3. The problem, with measured evidence

Each finding has its source. "Synthesis" marks our inference.

**F1** Wave 194 (cycles 2687 to 2721) ran 77 floors and 60 audit tiers. `evolve wave latency --wave 194` (run 2026-12-01) gives this split:

| Phase | Gates | Median gate | Host time | Lock wait |
|---|---|---|---|---|
| build | 77 | 18m48s | 26h38m18s | 5h58m54s |
| audit | 60 | 16m15s | 16h12m4s | 2h35m25s |

Test runs took 59.1 h, 55% of lane time (research F3.1). Most of the audit host time is the CI-parity tier and the lock wait (research F3.4).

*Implication:* the audit tier is the first target for the reuse of the floor result.

**F2** No two tiers run the same `go test` command today.

| Tier | `go test` flags today | Environment | What it records | Source |
|---|---|---|---|---|
| Floor, cover pass | `-count=1 -timeout 20m -tags integration -coverprofile <file>` | the scrubbed process environment | nothing | `go/internal/core/build_floor_reviewer.go:295-299`, `:401-409`; `go/internal/core/cover_changed_floor.go:80` |
| Floor, selfcheck pass | `-count=1 -timeout 20m <pkg>`, one package in each run | the scrubbed process environment | nothing | `go/internal/core/phase_bindings_selfcheck.go:92-98` |
| Floor, repo-contract pack | `-json -count=1 -timeout 20m <pack>` | the scrubbed process environment | greens of pure packages, gate `build-floor` | `go/internal/phases/ship/repocontract.go:133-175` |
| Audit tier | `-race -count=1 -timeout 20m -p p -parallel p -tags integration <pkgs>` | `ciparity.CIEnv`: 12 allowlisted names | nothing | `go/internal/phases/audit/ciparitygate/tier.go:27-30`, `:61`; `go/internal/ciparity/cienv.go:5-24` |
| Ship scan | `-json -count=1 -timeout 20m [-tags …] <pkgs>`, in three layers | the scrubbed process environment | greens of pure packages, gate `ship`; skips only at `enforce` | `repocontract.go:469-542`; `go/internal/phases/ship/scanshadow_enforce.go:32-66` |
| Local floor, `make test-integration` | `-race -count=1 -timeout 20m -tags integration -coverprofile=<file> [-json]` | the host environment of the local floor | none | `go/Makefile:135`, `:163-165`; local-first design, section 5 |

`lanebudget` adds `-p k -parallel k` to the floor and scan commands (`go/internal/lanebudget/lanebudget.go:86-101`). The floor cover pass and the audit tier differ only in `-race`, the cover profile and the environment. Under ADR-0177, GitHub CI runs `make test-integration` only on the release PR (`.github/workflows/go.yml:52`).

*Implication:* a key that holds the command cannot match across tiers until the floor and the audit tier share one command.

**F3** Both the floor cover pass and the audit tier take their packages from `ciparity.TierScope` (`go/internal/ciparity/tierscope.go:21-37`). The floor adds the env-exclusive packages and drops `testdata` (`cover_changed_floor.go:212-227`). The audit tier drops the env-exclusive packages (`tier.go:74-95`).

*Implication:* for one change, the floor set holds the audit set. Synthesis: the two sets come from two separate reads of git. This is true only when `TierScope` returns `wholeModule` false. For a whole-module change, the floor drops that value and tests nothing (`cover_changed_floor.go:214`). The tier then runs `go list ./...` (`tier.go:76-81`), and it has no paired package.

**F4** The key and the store that the note asks for exist. `testkey.Compute` encodes the package, the Go version, the build environment, the tags, the flags and the environment names. In whole-tree mode it also encodes the tree id (`go/internal/testkey/key.go:13-38`, `:58-73`). `testverdict.Store` keeps one file for each full key and gate (`go/internal/testverdict/entry.go:58-60`), and `Put` overwrites it (`store.go:31`). `Lookup` does not read `StoredAt` (`go/internal/testverdict/store.go:37-53`).

The scan shadow records and settles (`go/internal/phases/ship/scanshadow.go:182-212`) and counts escapes (`:294-309`). It prunes at `enforce` (`scanshadow_enforce.go:32-66`).

*Implication:* T3b extends a built design. It needs no new key and no new store.

**F5** The store skips nothing. The 33 `scanShadow.finish` signals of cycles 2687 to 2721 sum to 4,052 package results (run dirs, counted 2026-12-01). Of these, 3,961 are uncacheable, 59 recorded, 31 hits, 0 skipped and 1 escape. The 115 floor notes in `.evolve/logs/20261128T145433Z/loop.log` sum to 88 recorded greens and 5,444 uncacheable results.

A package is cacheable only with no tags, off the hand list, and "pure" (`scanshadow.go:220-225`). Pure means no reach to `os`, `os/exec`, `os/user`, `syscall`, `net` or `net/http` (`go/internal/regressiontia/regressiontia.go:123-130`). Fix F2 of the [shadow-stage contract](shadow-stage-contract.md) made this rule default-deny on purpose.

*Implication:* the purity rule fits a record that a later cycle reuses. It refuses nearly every package of this module, and the audit tier always has tags.

**F6** Cycle 2721 ran three scans, with 100, 112 and 181 package results. In the third scan, `bridge/phaseidentity` had a stored green from gate `ship` on the same full key, and the package failed. The signal `SHIP_SCAN_SHADOW_ESCAPE` of 2026-11-29T14:09:37Z holds the flags `-p -parallel -json -count=1 -timeout 20m`. The record does not hold the cause.

*Implication:* two runs on one key can disagree in production. A reuse design needs an escape count and a backstop. The flags also show that the scan key keeps `-p` and `-parallel` and drops their values (`go/internal/phases/ship/scanshadow_tap.go:57-74`).

**F7** 25 of the 115 floor notes say "degraded: … context deadline exceeded" for the tree id. After each of the 25, the floor WARN says that the pack ran 1 to 4 ms (`loop.log`). The pack and the tree id share the 120 s context of the pack (`go/internal/core/repo_contract_floor.go:17`, `:69-72`; `repocontract.go:141`).

*Implication:* the cost of the tree id did not cause these misses. The floor context was spent before the pack started, which is the scope of T4a.

**F8** In Go 1.27.2, the test cache keeps only a green result, and only with cacheable flags. `-count=1` turns it off (`src/cmd/go/internal/test/test.go:120-139`). The key of a file input is its size, mode and mtime, not its content (`test.go:2116-2121`, `:2148-2150`). The key drops reads outside the module root (`test.go:2052`, `:2061`). ADR-0134 rejected the Go test cache as the landing cache for the same gap.

*Implication:* the Go key holds a timestamp, the mtime. It cannot meet the note.

**F9** Without `-trimpath`, the compile key of a package holds its directory (`src/cmd/go/internal/work/exec.go:298-303`). Two worktrees thus miss each other's compile results. With `-trimpath`, "the recorded file names will begin either a module path@version … or a plain import path" (`go help build`). In `go/`, 49 files call `runtime.Caller`: 46 tests, 2 test helpers and 1 file under `vendor/` (search, 2026-12-01). `kerneltest/fixture.go:19-22` joins `../../..` to the file name that `runtime.Caller` returns.

*Implication:* `-trimpath` in a test run breaks each test that finds files through `runtime.Caller`. The 48 files outside `vendor/` need a change.

**F10** No tier sets `GOCACHE`. Only test helpers set it (`go/internal/gctest/gctest.go:44`, `:90`; `go/internal/testhost/hoststate.go:43`, `:91`). The audit tier passes `GOCACHE` and `HOME` through its allowlist (`cienv.go:5-8`). The floor and the scan pass the scrubbed process environment. `go env GOCACHE` gives `/Users/danleemh/Library/Caches/go-build` on this host.

*Implication:* the tiers share one host `GOCACHE` today. T3b keeps this with a guard test.

**F11** The audit tier retakes a red first try under the lock. A green retake absorbs the red as a flake (`tier.go:97-127`, `:140-141`).

*Implication:* the tier already gives no weight to one red sample on a tree. A second sample on the same tree adds little.

**F12** The Go documentation says: "for a typical program, memory usage may increase by 5-10x and execution time by 2-20x" with `-race` ([race detector](https://go.dev/doc/articles/race_detector)).

*Implication:* if the floor adopts `-race`, the floor gets slower and larger. The net gain depends on h, the lock and the memory (section 6.2).

**F13** This worktree has 20,549 tracked and untracked files, 152.9 MiB (`git ls-files --cached --others --exclude-standard`, 2026-12-01). A content hash of all of them took 3.21 s of wall time (probe: `xargs cat | shasum -a 256`). The tree id has a budget of 60 s and 2048 MB (`go/internal/policy/routing_gates.go:227-228`).

*Implication:* one tree id for each tier costs seconds against a median tier of 16 minutes.

**F14** The plan lists `ciparity/gatesteps.go` and `ciparity/composedgates.go` for T3b. The first maps CI step names to gates (`gatesteps.go:8-21`). The second lists the required composed gates (`composedgates.go:5-15`). Neither runs a test.

*Implication:* the files of T3b differ from the plan list (section 9, section 13 Q3).

**F15** `evolve stage verify` reads the stage evidence chain, not the signals (`go/cmd/evolve/cmd_stage.go:85-90`). `ScorerFor` returns the default scorer for each key (`go/internal/stageevidence/score.go:191-193`). The default scorer counts an escape only when the record has `would_skip` "true" and a `check`, and the outcome lists that check in `Failed` (`score.go:165-176`). `Seal.Outcome` never fills `Failed` (`go/internal/stageevidence/seal.go:63-65`). `core` and `ship` have a `StageRecorder` port (`go/internal/core/stage_evidence.go:29-41`, `go/internal/phases/ship/stage_evidence.go:7-18`). The audit tier has none.

*Implication:* a design with signals only gives `stage verify` an empty chain, and the default scorer cannot see a T3b escape. T3b writes chain records and gives them a scorer (D26 to D28).

**F16** The conformance tests refuse a stage key without a registered decision code and an emit site (`go/internal/gateregistry/stage_conformance_test.go:239-242`). The baseline of violations can only shrink (`:249-259`).

*Implication:* the stage key cannot land before the decider that emits its code. So the key and the audit-tier decider land in one slice (S2a), and the floor producer lands after them (S2b).

**F17** The floor cover pass takes the verify lock, and it runs unserialized when the wait times out (`build_floor_reviewer.go:329-338`). The first try of the audit tier takes no lock. Only the retake takes it (`tier.go:62`, `:100`). Build waited 5h58m54s for the lock in wave 194 (F1).

*Implication:* S3 moves `-race` work from an unlocked try into a locked pass. Without the tokens of T1 at `enforce`, each timeout adds an unserialized `-race` floor, the overload of plan F5.1. So S3 waits for T1.

**F18** `runCoverPass` serves two callers. The cover-changed floor calls it with the tags of `covchanged.DefaultTags` (`cover_changed_floor.go:80`). The apicover check calls it with no tags (`build_floor_reviewer.go:260`, `:302`).

*Implication:* a recorder on `runCoverPass` also sees the apicover pass. T3b attaches the recorder to the cover-changed pass only (D9).

**F19** The decision version hashes three parts (`version.go:31-54`, `:137`, `:183`). They are the `module`, `go` and `toolchain` lines of `go.mod`, the policy subtree, and the non-test files of the closure and its module-local reach. The closure of the first version of this spec was `testkey`, `testverdict` and `ciparity`. Its reach is 45 module-local packages (`go list -deps`, run 2026-12-01). `testkey` alone reaches 42, because it imports `overlap` (`go/internal/testkey/input.go:3`).

From 2026-11-01 to 2026-12-01, 146 commits changed the non-test Go files of these 45 packages, on 28 of 30 days. 58 of them changed `go/internal/policy` (`git log`, run 2026-12-01). Waves 192, 193 and 194 took 10.7 h, 11.0 h and 31.2 h (`started_at` and `ended_at` of `.evolve/waves/wave-192.json` to `wave-194.json`).

*Implication:* that closure gives a new decision version about once for each wave. 90 decisions at one version are then out of reach (contract §4.3: a wide closure "can keep `MinDecisions` out of reach"). D24 and D31 replace it with a leaf.

**F20** ADR-0177 (proposed) makes the hub ref `refs/heads/main` the integration main. GitHub main moves only at a release (decisions 1 and 2). The local floor replaces GitHub CI, and its `batch` profile runs `make test-integration` (design, section 5). The `boundary` profile adds Go 1.27 and `make vulncheck`, and `evolve integration verify` runs it (design, sections 5 and 6).

*Implication:* the canonical command matches the local floor, not a GitHub job. Each measure of T3b reads local evidence only.

**F21** Each slice edits the protected surface. The entries are `build_floor_reviewer.go` (`go/internal/guards/integrity_surface.go:109`), `cover_changed_floor.go` (`:114`), `ciparitygate/` (`:137`), `.evolve/policy.json` (`:55`), `gateregistry/` (`:270`), `stageevidence/` (`:271`), `policy/stage_keys` (`:274`) and `phases/ship/repocontract.go` (`:293`).

*Implication:* the guards refuse a lane edit of these files. Each slice is a console build (section 9.1).

**F22** In the window of F19, 1 commit changed the files whose code moves into the leaf of D31 (`21d35270c2`, 2026-11-16). These files are `scanshadow_tap.go`, `scanshadow_enforce.go` and `go/internal/ciparity/cienv.go`. `go/internal/testkey` and `go/internal/testverdict` had 0 commits. No commit changed the `go` or `toolchain` line of `go/go.mod`. `go/internal/sysexec` and `go/internal/ipcenv` had 7 commits on 7 days (`git log`, run 2026-12-01). `goEnv` calls `sysexec` and `testkey.BuildEnvNames` (`scanshadow_tree.go:89-103`).

*Implication:* a closure of a leaf that imports only the standard library resets about once in 30 days. Synthesis: the history of the moved code predicts the leaf. A leaf that imports `sysexec` adds 7 resets. So `goEnv` stays out of the leaf (D8).

**F23** The tap of today reads no `Elapsed` (`packEvent`, `repocontract.go:323-330`). `test2json` sets `Elapsed`, in seconds, on each `pass` and `fail` event of a package (`go doc cmd/test2json`, go1.27.2). The store keeps one index record for each package: the last `Put` of any gate (`store.go:34`, `entry.go:62-65`). `testverdict.Record` holds no tree id as a plain field (`types.go:27-34`).

*Implication:* the tier can find the floor record of a package by the package name, with no floor key. The record must hold the tree id, the cycle and the floor time.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. The Go test-result cache | The plan text and the item: align the flags, share `GOCACHE`, build with `-trimpath`, and drop `-count=1` in a tier that re-tests an unchanged tree. |
| B. The verdict store, one cycle | Extend the store of ADR-0134 to the floor and the audit tier. Key on the tree id and the command. Admit a record only in its own cycle. Keep `-count=1` in each real run. |
| C. One record for each tier run | Record the tree id, the command key, the package set and the verdict of a whole run. A later tier skips its whole run when a green record covers its set. |
| D. No reuse | Keep each tier as it is. Rely on T2a and T3c. |

Each criterion has a score from 1 (bad) to 5 (good). The scores are our judgment, and the reason of each score is below the table.

| Criterion | A | B | C | D |
|---|---|---|---|---|
| The key holds no time and holds reads outside the module | 1 | 4 | 4 | 5 |
| Reach: the packages that a later tier can skip | 4 | 4 | 2 | 1 |
| Reuse of built parts | 2 | 5 | 3 | 5 |
| An escape count in shadow with no extra test run | 3 | 5 | 4 | 1 |
| Size of the first slice | 2 | 4 | 5 | 5 |
| Fit with ADR-0134 and the shadow-stage contract | 1 | 5 | 4 | 5 |
| **Total** | **13** | **27** | **22** | **22** |

**Why each score.**

- **Key.** A keys a file on its mtime and drops reads outside the module (F8). A new mtime gives a miss, not a stale pass, but the note bans a time in the key. A also misses the reads of a child process (research P3.2). B and C hash the content of each file of the tree, so they also hold what a child process reads inside the tree (F4). D has no key, so no result can be stale.
- **Reach.** A and B skip each package with an equal key. C skips only a whole run, and the two sets come from two reads of git (F3). D skips nothing.
- **Built parts.** B reuses `testkey`, `testverdict`, the scan shadow, the stage registry and the stage evidence chain (F4, F15). A needs T3a, a change of the 48 files of F9 for `-trimpath` and a parser for `(cached)` lines. C needs a new kind of record. D builds nothing.
- **Escape count.** B settles each real result against the store, as the scan does today (F4). A must re-run each `(cached)` package with `-count=1` to see an escape.
- **First slice.** C is one record and one check. B starts with a pure move (S1). A needs the flag change, `-trimpath` and T3a.
- **Fit.** ADR-0134 rejects the Go test cache as the landing cache. B follows its decisions 2 to 4 and 16.

**Why B wins.** B is the only design that keeps the key free of a time and still reaches each package. A has the reach, but its key holds the mtime and it blocks on 48 files. C is safe, but it reaches only whole runs. C and D tie at 22, and neither meets the goal: D reuses nothing.

**What changes our mind.**

- If the S2 shadow shows h below the break-even of section 6.2, we do not align the commands (S3). T3b then stops after S2, and the gain moves to T3c.
- If escapes on the exact key spread over many packages, a deny list cannot hold them. The stage then stays at `shadow`, and we return to the purity rule.
- If a Go release keys file inputs on content, we revisit A for the reuse across cycles.
- If the S2 shadow shows more than one new decision version for each wave, the bar still counts decisions at one version (section 6.3). The `OtherVersions` field of `stage verify` shows each reset, and the console finds its cause.

## 5. The design

### 5.1 The flow

The floor runs the canonical command and records each green package under its full key and its cycle. The audit tier computes the same full keys before its first try. A record of the same cycle admits the package. At `shadow` the tier still runs the package and compares. At `enforce` the tier skips it. After the verdict, the tier writes one decision record for each admitted package into the stage evidence chain (D27).

```mermaid
flowchart LR
  F["floor cover-changed pass\ncanonical command, -json"] --> TP["tierreuse.Tap"]
  TP -->|"green in each pass,\ntree id before = after"| ST[("testverdict store\n.evolve/landing/testcache")]
  A["audit tier:\nplanned packages"] --> D{"tierreuse.Decide\nfull key, same cycle,\nnot denied"}
  ST --> D
  D -->|"admitted and enforce"| SK["skip: note and AUDIT_TIER_REUSE"]
  D -->|"miss, or shadow, or sample"| R["go test -json, -count=1"]
  R --> SE["settle: AUDIT_TIER_REUSE, escape"]
  SE --> CH[("stage evidence chain:\none decision record\nfor each admitted package")]
  SK --> CH
```

### 5.2 Decisions: the key and the data

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | The verdict store decides each reuse. Each real run keeps `-count=1`. The Go test-result cache decides nothing. | F4, F8 | Design A: its file key is the mtime, and it drops reads outside the module. |
| D2 | The key is `testkey.Compute` in whole-tree mode. Its environment names are the 12 names of `CIEnvAllowlist`, which S1 moves from `ciparity` to `tierreuse` (D8). | F4, F10, the note | A closure key: it needs the purity rule of F5. A time bound: the note bans a timestamp. |
| D3 | `tierreuse.CommandKey` keeps each flag that D4 does not drop, with its value. The table below gives the parse of each flag. A flag outside the table makes the key fail, and the package counts as `miss_key`. | F2, F6; `go help testflag`, `go help build`, `go help test` (go1.27.2) | A list of kept flags: two commands with another `-exec`, `-gcflags` or `-cpu` then share one key. Today's split keeps such a flag and drops its value (`scanshadow_tap.go:57-74`). |
| D4 | `CommandKey` drops `-json`, `-v`, `-count`, `-p`, `-parallel` and the path of `-coverprofile`, each with its value. `-coverprofile` counts as `-cover`. | F2, F6 | Today's split: it keeps `-p` and drops its value by accident (F6). |
| D5 | A record admits a planned run when its full key and its cycle are equal, and the package is not on the deny list. | F6, F11 | The purity rule: it admits about 2% (F5). Any cycle: drift outside the tree grows with time. |
| D6 | `testverdict.Record` gets `Cycle`, `TreeID` and `ElapsedMS`, each with `omitempty`. An old record thus keeps its checksum, and it never meets D5 or the pairing of D33. | `entry.go:29-33`; F23 | A new field without `omitempty`: each old record then fails its checksum and reads as damaged. |
| D7 | The tier calls `Lookup(file, env)` to get a candidate. `tierreuse.Decide` admits the candidate only when three values match. Its full key equals the planned full key, its gate is `build-floor`, and its `Cycle` equals the cycle of the tier. Else the package is a miss. | F4: one file for each full key and gate, and `Put` overwrites it | A new `LookupWhere` with a cycle filter: one key and one gate never hold two records, so the filter has nothing to choose. |
| D8 | S1 adds two packages. `go/internal/tierreuse` imports only the standard library. It gets the flag split, the package split and `Tap` from `phases/ship`, and `CIEnvAllowlist` from `ciparity/cienv.go:5-8`. `go/internal/tierkey` gets `GoEnv` from `phases/ship` and builds the key input of a tier run; it imports `tierreuse`, `testkey` and `sysexec`. The tree id comes from `treeunits` (T3a D8, D16), and T3b does not make that move. | the rule "one home"; F19, F22 | One package that also holds `GoEnv`: its reach then holds `testkey` and the 42 packages of F19. A copy in `core` and in `ciparitygate`: three parsers of one stream. A second walk beside the one of T3a. |

**The parse of the flags (D3, D4).** The source is the help text of go1.27.2. `-flag=value` and `-flag value` give one key. The split of package patterns uses the same table, so the value of `-coverpkg ./...` is never a package pattern. Today `scanshadow_enforce.go:13-30` reads that value as a pattern.

| Class | Flags | In the key |
|---|---|---|
| Dropped, with the next argument | `-count`, `-p`, `-parallel`, `-coverprofile` | No. `-coverprofile` adds `-cover`. |
| Dropped, with no value | `-json`, `-v` | No |
| Kept, with no value | `-race`, `-msan`, `-asan`, `-cover`, `-short`, `-failfast`, `-fullpath`, `-benchmem`, `-a`, `-trimpath`, `-linkshared`, `-modcacherw`, `-buildvcs` | The flag |
| Kept, with the next argument: test flags | `-tags` (sorted), `-run`, `-skip`, `-timeout`, `-coverpkg`, `-covermode`, `-cpu`, `-shuffle`, `-exec`, `-vet`, `-bench`, `-benchtime`, `-fuzz`, `-fuzztime`, `-fuzzminimizetime`, `-list` | The flag and its value |
| Kept, with the next argument: build flags | `-gcflags`, `-ldflags`, `-asmflags`, `-gccgoflags`, `-toolexec`, `-mod`, `-modfile`, `-overlay`, `-pgo`, `-buildmode`, `-compiler`, `-installsuffix`, `-pkgdir`, `-o` | The flag and its value |
| Kept, with the next argument: profile flags | `-outputdir`, `-cpuprofile`, `-memprofile`, `-memprofilerate`, `-blockprofile`, `-blockprofilerate`, `-mutexprofile`, `-mutexprofilefraction`, `-trace` | The flag and its value |
| Each other flag, and `-c` and `-args` | none | The key fails: `miss_key` |

### 5.3 Decisions: the floor, the command and the audit tier

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D9 | The floor records each green package of its cover-changed pass under gate `build-floor` and its cycle. The apicover pass records nothing. | F2, F3, F18 | A record from the selfcheck pass or the apicover pass: they run without tags, so their keys never meet the tier. A recorder on `runCoverPass`: it also serves the apicover pass (F18). |
| D10 | The floor records only when the tree id before the pass equals the tree id after the pass. The walk before is the one walk of T3a D17. The walk after is a T3b addition, at `shadow` and `enforce` only (section 13, Q8). | the integrity of the key; F13 | One tree id: a test that writes into the tree gives a record for a tree that no test saw. |
| D11 | The floor does not record a package that failed in any pass of the floor on this tree. | F6, F11 | The green of a retake: that package is then known to be unstable on this tree. |
| D12 | One canonical command lives in `tierreuse`: `go test -race -count=1 -timeout 20m -tags integration -coverprofile <file>`. D21 adds `-json` at `shadow` and `enforce`. | F2, F12, F20; `go/Makefile:135`, `:163` | The floor command at the tier: the tier then loses `-race`, and the `batch` profile of the local floor runs `-race` (F20). |
| D13 | The environment of the canonical command is `treeunits.Env` over `ciparity.CIEnv` (T3a D10, D18). `lanebudget` adds `GOMAXPROCS`, `-p` and `-parallel` as today. | F2, F10 | The scrubbed process environment: its open set of names cannot enter the key. |
| D14 | The floor cover-changed pass and the audit tier build their argument list and environment from D12 and D13. | F2 | Two lists in two files: they drift apart again. |
| D15 | Each `-json` run returns the text that `tierreuse.Tap` rebuilds. `Tap` copies the `Output` field of each event, and it copies each line that is not JSON as it is. Today's parsers read that text. | `repocontract.go:285-288` does this for the scan | A parser of the plain summary lines: a second parser of one stream. A text of the `Output` fields only: a message of the go command, such as "no packages to test", then vanishes. |
| D16 | The audit tier takes the tree id from the one walk of each gate run (T3a D17), before its first try. The walk has its own context and the limits of T3a D20. | F7, F13 | The context of the try: a slow hash then kills the test run. |
| D17 | At `enforce`, a tier with no package left passes with a note. The note names the count, the source gate and the tree id. | F1 | A `go test` with an empty package list: it tests the current directory. |
| D18 | At `enforce`, the tier still runs one admitted package in `sample_every`, chosen by the digest of its full key. | F6 | No sample: an escape at `enforce` stays invisible. |
| D19 | An escape is an admitted package that fails in the try that decides a red tier verdict. | F11 | Each red of a first try: the tier itself absorbs that red as a flake. |

The sample of D18 is a real run. If the sampled package fails, the tier verdict is red, as for each package today.

### 5.4 Decisions: policy, the decider, signals and the scan

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D20 | The stage key is `same_tree_reuse.audit.stage`, with `off`, `shadow` and `enforce`. The code default is `off`. Its field has the named type `policy.SameTreeReuseStage`, as `policy.ResumeIdentityStage` has (`go/internal/policy/resume_identity.go:5`). | plan D12; `go/internal/policy/stage_keys.go:31-52`; rule `string-typed-stage` (`stage_conformance_test.go:170-171`) | A plain `string` field: the rule refuses it. `config.Stage`, as the review proposes: it is an `int` with only a `String` method (`go/internal/config/vocabulary.go:3-12`), so `policy.json` cannot decode into it. A feature flag or an environment value: the hard rules ban both. |
| D21 | At `off`, T3b adds no lookup, no store write, no decision record, no T3b signal and no walk beyond the one of T3a D17. The floor and the tier keep today's argument lists, with no `-json`. At `shadow` and `enforce` the floor records. | shadow-stage contract S1; the floor pack recorder of today runs only when `gates.scan_cache_gate` is not `off` (`scanshadow.go:82-91`) | A floor that records at `off`: `off` then changes a behavior. A recorder that runs before its key exists: the same fault. |
| D22 | `same_tree_reuse.audit.sample_every` is an integer, default 10. A value below 1 reads as 10. | D18 | A fixed constant: the operator cannot trade cost against the watch on escapes. |
| D23 | `same_tree_reuse.audit.deny` is a list of a package and a reason. The scorer proposes an entry, and the console adds it. The list is inside the policy subtree of D24, so a change of it resets the evidence. | shadow-stage contract, fix F2; contract E4 | A list at `same_tree_reuse.deny`: it is outside the subtree `same_tree_reuse.audit`, so a deny edit keeps the old evidence. An automatic deny: "Nothing writes an override on its own" (contract, fix F2). |
| D24 | The stage key has a seed in `go/internal/gateregistry/seed_stages.go`. The seed names the decision code `AUDIT_TIER_REUSE`, its fields, its emit site in `ciparitygate` and the closure `internal/tierreuse` alone. `AUDIT_TIER_REUSE_ESCAPE` is a second registered code. | shadow-stage contract, section 4 and rule S1; F16, F19 | A seed with the escape code as its signal: the escape code has no `would_*` field, and rule S1 asks for one. A second registry: two homes for one stage. The closure of the first version (`testkey`, `testverdict`, `ciparity`): 45 packages, and a new version about once for each wave (F19). |
| D25 | The scan keeps its rule and its key `gates.scan_cache_gate`. It takes `CommandKey` and `Tap` from `tierreuse`, and `GoEnv` from `tierkey`. | F5, F7 | The rule of D5 at the scan now: the pack runs in the open process environment, which the key cannot hold. |
| D31 | `tierreuse` holds each rule of the decider. These are `CommandKey` (D3, D4), the canonical command (D12), `Decide` (D5, D7) and the sample choice (D18). They also include the settle rule (D19, D27) and the pairing rule (D33). Each rule takes plain values: key digests, the fields of a record, the cycle, the tree id, the deny entries and `sample_every`. `ciparitygate` is a thin caller. It reads the store, calls `tierkey`, emits the signals and writes the decision records. | F19, F22; contract §4.3, "a decider in its own package has a small closure" | The decider in `ciparitygate`: its reach is 21 module-local packages (`go list -deps`, run 2026-12-01). The settle step in `ciparitygate`: a change of what counts as an escape then keeps the old evidence, which contract E4 forbids. |
| D32 | `tierreuse` holds two constants, `KeyGolden` and `TreeGolden`. A guard test of `tierkey` builds the key of one fixed input, with a fixed `go env -json` text, and compares it with `KeyGolden`. It also compares the tree id of a fixed fixture tree, from `treeunits`, with `TreeGolden`. | contract E4; F19 | `testkey` and `treeunits` in the closure: the reach of F19. No binding: a change that drops the tree id from the key then keeps the old evidence. |
| D33 | For each planned package, the tier reads the index record of the package through a new `testverdict.Last(pkg)`. The package is paired when that record has the gate `build-floor`, the cycle of the tier and the tree id of the tier. The tier then adds the `ElapsedMS` of the record to `paired_floor_ms`, and the first-try `Elapsed` of the package to `paired_tier_ms`. | F23; section 6.2 | The tier builds the floor key again: it then needs the floor argument list, which lives in protected `core` (`build_floor_reviewer.go:295-299`). A map of each package in each signal: each signal then grows with the package count. |
| D34 | `tierreuse.Tap` keeps the `Elapsed` of each package `pass` and `fail` event, in milliseconds. The floor writes it to `Record.ElapsedMS` (D6). | F23 | `HOST_TEST_RUSAGE`: it gives one wall time for each try, not for each package (D29). |

Each `TESTINPUT_` value of T3a is a digest of a part of the tree, so the tree id of D2 already covers it. The key thus needs no new environment name for T3a.

The closure of the seed is the leaf `internal/tierreuse` (D8, D31). It imports only the standard library, so its module-local reach is the package itself. The policy subtree is `same_tree_reuse.audit` (`seed_stages.go:149`), which holds the stage, `sample_every` and the deny list. So a change of a rule of D31, of the allowlist or of the deny list gives a new decision version (contract E4).

D32 binds the inputs that stay outside the leaf. A change of the key encoding of `testkey`, of the names that `GoEnv` reads, or of the walk of `treeunits` makes the guard test fail. The test stays red until the console changes the constant in `tierreuse`, and that change gives a new decision version. The store is not in the version: `Decide` checks each admit condition again on the plain fields of the record. So a fault of `Lookup` gives a miss or a record that `Decide` refuses. F22 gives the cost: the moved code changed one time in 30 days.

The scan keys change once when D4 replaces today's split. Each scan then misses once for each package, which is safe.

The signals:

| Code | Module | Emit site | Fields | When |
|---|---|---|---|---|
| `BUILD_FLOOR_REUSE_RECORDED` | `build` | `core`, the floor cover-changed pass | `tree_id`, `command_key`, `packages`, `recorded`, `failed`, `tree_moved`, `degraded` | Each cover-changed pass, at `shadow` and `enforce` |
| `AUDIT_TIER_REUSE` (the decision code of the seed) | `audit` | `ciparitygate`, after the tier verdict | `stage`, `tree_id`, `tree_ms`, `packages`, `would_skip`, `skipped`, `sampled`, `would_save_ms`, `escapes`, `miss_no_record`, `miss_env`, `miss_other_cycle`, `miss_denied`, `miss_key`, `paired_floor`, `paired_floor_ms`, `paired_tier_ms`, `paired_red`, `degraded` | Each call of the tier at `shadow` and `enforce`, also with 0 packages |
| `AUDIT_TIER_REUSE_ESCAPE` | `audit` | `ciparitygate`, the settle step | `package`, `key`, `gate`, `cycle`, `tree_id`, `base_red` | Each escape |

- `would_save_ms` is the sum of the `Elapsed` of the admitted packages in the run of the tier (D34). It exists only at `shadow`.
- `paired_floor` counts the paired packages (D33). `paired_floor_ms` is the sum of their floor `ElapsedMS`, and `paired_tier_ms` is the sum of their `Elapsed` in the first try of the tier. `paired_red` counts the paired packages that the tier then names red. These four fields are 0 until S2b lands.
- The miss fields split the packages that D5 does not admit. `miss_no_record`: no `build-floor` record has the file key. `miss_env`: a record has the file key but another environment. `miss_other_cycle`: the record with the full key is from another cycle.

The signals serve the measures of `evolve wave latency`. The decision records of D27 serve `evolve stage verify`. The verdict of the stage reads only the chain (contract E3).

### 5.5 Decisions: the evidence, the measures and the route

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D26 | `ciparitygate` gets a `StageRecorder` port. The audit composition root fills it from the stage evidence site, as `go/cmd/evolve/cmd_cycle.go:603` fills `ship.Config.StageEvidence`. | F15 | Signals only: `stage verify` reads the chain, not the run dir (F15). |
| D27 | After the tier verdict, the settle step writes one decision record for each admitted package. Its fields are `would_skip` "true", `check`, `failed`, `tree_id`, `record_gate` and `record_cycle`. `check` is the import path. | F15, D19 | One record for each planned package, as the review proposes: a missed package always runs, so it can never be an escape. Its record raises `Decisions` with no proof, and `MinDecisions` then no longer bounds the admitted results. |
| D28 | `ScorerFor("same_tree_reuse.audit.stage")` returns a T3b scorer. It counts a record with `would_skip` "true" and `failed` "true" as an escape. `MinDecisions` thus counts admitted package results. | F15; contract E3 | The default scorer with a `Failed` list in the seal: the seal holds one list for each cycle. The failures of two tier calls in one cycle then mix. It also changes the seal of `core`. |
| D29 | The audit tier emits `HOST_TEST_RUSAGE` with `source=audit-tier` for each try, through `go/internal/rusage` (T0 D10). T3b owns this part of T0 (T0-R1). | T0 D9 covers only the floor; T0 has no slice for the tier | No tier measure: the RSS term of section 6.2 and the coverage of section 6.3 then have no source. |
| D30 | Four packages under `go/internal/` join the protected surface in S1: `tierreuse`, `tierkey`, `testkey` and `testverdict`. Each slice routes to the console (section 9.1). | F21 | A lane item: the guards refuse a lane edit of the files of F21. One of these packages outside the surface: a lane can then widen the admit rule of a gate at `enforce`. It can also drop the tree id from the key. |

The field `failed` of D27 is "true" when the package failed in the try that decides a red verdict (D19). It is "false" when the package passed, and empty when the package did not run at `enforce`. A tier that stops before its verdict writes no record. That tier gave no verdict, so it can hide no escape.

`HOST_TEST_RUSAGE` of D29 is a T0 measure. It runs at each stage, as the floor measure of T0 D9 does, and it changes no verdict. So D21 does not apply to it.

### 5.6 Failure modes

Each failure keeps the tier verdict of today. The rule: if a step of the reuse fails, the tier runs the package.

| Failure | Behavior | Signal |
|---|---|---|
| The tree id fails or exceeds its budget | No lookup and no record. The tier runs each package. | `degraded` names the cause |
| The tree id after a floor pass differs from the one before | The floor records nothing for that pass. | `tree_moved` = 1 |
| A package failed in any floor pass | The floor records nothing for that package. | `failed` counts it |
| The key of a package fails, for example on an unknown flag or an absent build value | That package runs. | `miss_key` counts it |
| The store cannot read or write | The tier runs each package. The first error is kept. | `degraded` |
| The chain write fails | The recorder marks the cycle `incomplete`, so its records do not count (contract E2). The tier verdict does not change. | `ORCHESTRATOR_STAGE_EVIDENCE_FAULT` (`go/internal/core/stage_evidence.go:15`) |
| `.evolve/policy.json` cannot load | The stage reads as `off`, with a WARN line. | none |
| A panic in `tierreuse` | The recover guard keeps the tier verdict, as `scanShadow.guard` does today (`scanshadow.go:145-162`). | `degraded` names the panic |
| The cover-changed floor is `off` | No producer runs. Each package misses. | `miss_no_record` |
| Each package is admitted at `enforce` | The tier passes with a note and takes no verify slot. | `skipped` = `packages` |

### 5.7 A worked example

A lane changes `go/internal/ciparity/tierscope.go`, so both tiers test `./internal/ciparity`. Today the floor cover pass runs `go test -p k -parallel k -count=1 -timeout 20m -tags integration -coverprofile <file> ./internal/ciparity`. The audit tier runs `go test -race -count=1 -timeout 20m -p k -parallel k -tags integration ./internal/ciparity` (`tier.go:29`).

Before S3, `CommandKey` gives `-cover -timeout 20m` for the floor and `-race -timeout 20m` for the tier, both with the tag `integration`. The full keys differ, so the tier signal has `miss_no_record` = 1. The index record of the package is the floor record of this cycle and tree, so `paired_floor` = 1. `paired_floor_ms` holds the floor `Elapsed` of the package, and `paired_tier_ms` holds its `Elapsed` in the first try of the tier.

After S3, both commands give `-cover -race -timeout 20m` with the tag `integration`. The floor records the green under the tree id of the lane and its cycle. At `shadow`, the tier runs the package, and the settle step writes one decision record with `check` set to the import path of `internal/ciparity`. If the package fails in the deciding try, the record has `failed` "true", and `evolve stage verify` counts one escape. At `enforce`, the audit tier runs no `go test` and prints one line: `[audit-tier] reused 1 package result(s) of build-floor at tree <tree id>; ran 0`.

Cycle 2721 is the real case for the shadow. Its third scan found a stored green on the full key of `bridge/phaseidentity`, and the package failed (F6). Under this design, the same event at the audit tier gives `AUDIT_TIER_REUSE_ESCAPE` and an escape in the chain, and the stage cannot reach `enforce`.

## 6. Shadow measurement and the enforce bar

### 6.1 What the shadow records

At `shadow`, the audit tier runs each package as today. After its verdict, it settles each planned package: admitted (`would_skip`), escape, or one miss reason. The signal of each run goes to the run dir of the cycle. The decision records go to the chain of the cycle (D27). T3b adds a `reuse` measure to the `base` object of `evolve wave latency` (T0 D15), with `n`, `coverage` and `citable` (T0 D16).

The shadow costs one extra tree id for each floor pass (D10) and one store write for each green package of the floor. It also costs one chain record for each admitted package. It adds no test run.

### 6.2 The decision rule for S3, the aligned command

S3 moves the cost of `-race` into the floor (F12). The rule compares the two tiers on the same packages only.

- The paired packages are those of D33. The floor cover-changed pass and the first try of the audit tier both ran them on one tree in one cycle.
- X̄ is the sum of `paired_floor_ms` over the cycles of a full S2 wave. R̄ is the sum of `paired_tier_ms` over the same cycles. `Tap` collects `Elapsed` (D34).
- h̄ is the sum of `paired_floor` divided by the sum of the planned packages that are not denied (`packages` − `miss_denied`), over the same cycles.
- `evolve wave latency` computes X̄, R̄ and h̄ in the `reuse` measure from the fields of `AUDIT_TIER_REUSE` (AT25).
- Today a cycle spends X + R on these packages. After S3 and `enforce`, it spends R in the floor plus (1 − h)·R in the audit tier.
- The gain is X − (1 − h)·R. It is positive when h > 1 − X/R. Synthesis.

A full S2 wave is a wave whose first cycle ran with S2a, S2b and S2c merged and the stage at `shadow`. For example, if R is 3·X (inside the 2-20x range of F12), h must exceed 2/3.

The first try of the tier runs with no lock and under contention (F17), so R̄ is high. A high R̄ raises 1 − X̄/R̄, so the rule is strict. After S3 the floor runs `-race` under the lock with less contention, so the real gain is larger than the estimate. Synthesis.

S3 lands only when both of these are true:

1. One full S2 wave gives h̄ > 1 − X̄/R̄.
2. T1 is at `enforce`: FIFO tokens, and no run bypasses them on a timeout (plan, T1 acceptance; F17).

S3 stays only when the first wave whose first cycle ran with S3 merged meets all of these. Else, revert S3 (section 7).

3. The median `wait_ms` of `HOST_VERIFY_LOCK_WAIT` with `source=build-floor` is at most the median of the last full S2 wave (`go/internal/verifylock/observer.go:21-39`). When T1 replaces the lock, the wait signal of T1 takes its place.
4. The largest floor `peak_rss_mb` of `HOST_TEST_RUSAGE` is at most the largest audit-tier `peak_rss_mb` of the same wave (D29).
5. The share of tier calls with `AUDIT_CIPARITY_TIER_DEADLINE_NO_VERDICT` (`ciparitygate.go:24`) is at most the share of the last full S2 wave.

After S3, both tiers of condition 4 run the same `-race -cover` binaries in that wave (D14). So a higher floor peak is a new load on the host of 64 GiB (`sysctl hw.memsize`, 2026-12-01).

S3 also moves each red that only `-race` or the allowlisted environment finds from audit to build. `paired_red` counts these reds. The rule above does not count this gain, so the rule is conservative.

### 6.3 The enforce bar

The bar is a count of decisions at one decision version. `evolve stage verify same_tree_reuse.audit.stage` must return `ready`, with at least 90 admitted results and 0 escapes at the current version. `stage verify` counts no record of an earlier version (`score.go:314-318`). These results must come from three or more consecutive full waves.

A full wave here is a wave whose first cycle ran with the stage at `shadow`, at the first version that holds the S4 decider. S4 changes `tierreuse` (D18, D31), so S4 gives a new version (contract E4). The `OtherVersions` field of `stage verify` shows the records of each earlier version apart. The console checks there that the count holds no pre-S4 record. A new version during the window starts the count again (F19, F22).

Each of the three waves must meet all of these conditions:

1. Coverage is 1.0, as T0 D17 defines it. Each cycle with a `HOST_TEST_RUSAGE` line of `source=audit-tier` (D29) also carries `AUDIT_TIER_REUSE`.
2. `evolve stage verify same_tree_reuse.audit.stage` lists no escape case in a cycle of the wave.
3. At least 30 package results of the wave are admitted, from the `reuse` measure. This condition spreads the evidence over the waves; the chain holds the bar.

Over the three waves, `evolve stage verify same_tree_reuse.audit.stage` returns `ready` on an intact chain.

`gatecontract.Promotion` holds the numbers (`go/internal/gatecontract/shadow.go:40-46`), but `stageSeed` has no field for it today (`seed_stages.go:16-22`). S2a adds a `promotion` field to `stageSeed`, and sets these numbers in the seed and in `go/internal/gateregistry/stage_contract_ratchet.json`:

| Field | Value | Reason |
|---|---|---|
| `MaxEscapes` | 0 | G4 |
| `MinDecisions` | 90 | Three waves of 30 admitted results. Each decision record is one admitted package (D27, D28). |
| `WindowCycles` | 105 | Three times the 35 cycles of wave 194 (F1) |

`Score` reads `MinDecisions` and `MaxEscapes`, and it does not read `WindowCycles` (`go/internal/stageevidence/score.go:295-334`). So the console checks the three-wave condition from the wave records before the flip. The flip is `evolve stage flip same_tree_reuse.audit.stage` (contract §6.1), which needs the `Enforce` value that S4 puts in the seed. `go/cmd/evolve/cmd_stage.go` has only `verify`, `report` and `migrate` today (`:24-28`). Until the flip verb exists, the stage stays at `shadow`, and no slice edits `policy.json` to `enforce` by hand. With zero escapes in 90 admitted results, the 95% upper bound of the escape rate is about 3.3% (synthesis: the rule of three, 3/n).

**Why three waves.** The plan asks for "several waves" with zero disagreement (plan, section 6.2, T3b). The plan also says that one wave is not enough, because wave 194 and wave 193 differ by 45.95 h of parks (plan, section 8). Two waves meet "several" only at its lowest reading, so T3b asks for three.

**Why not enforce at once.** F6 shows a disagreement on one full key in production. The cause is not known. The shadow is the only way to count such events before a skip hides them.

At `enforce`, the sample of D18 keeps the escape count live at a cost of one admitted package in 10.

### 6.4 Local evidence only

ADR-0177 moves the verify of the integration main to the local floor, and GitHub CI runs only on the release PR (F20). So T3b reads no GitHub CI run as evidence.

- The escape count and `MinDecisions` come from the stage evidence chain in the local ledger (contract E1 to E3).
- h, X̄, R̄, the lock wait, the peak RSS and the coverage come from the signals in the local run dirs, through `evolve wave latency`.
- The `-count=1` backstop of R6 is a local run. Today it is `evolve wave suite` (`go/cmd/evolve/cmd_wave_suite.go:44`). At `local`, it is also the `boundary` profile of the local floor (F20).
- A red on the release PR is not an escape of T3b, because the release commit is not the tree of a cycle. Its fix follows ADR-0177, decision 15.

## 7. Rollback

1. If an escape occurs at `enforce`, set `same_tree_reuse.audit.stage` to `shadow`. The next tier tests each package (AT10).
2. To stop the records, the lookups, the decision records and the `-json` runs, set the stage to `off` (AT10, AT21).
3. S3 has no mode. Revert the S3 commit through the local landing (section 9.1) if the floor time passes the break-even of section 6.2. Revert it also if condition 3, 4 or 5 fails.
4. After a revert of S3, the tiers run their old commands. The old records no longer meet a key, which is safe.
5. The store needs no migration. `evolve gc` trims it (`go/internal/cli/gccmd/cmd_gc_testcache.go`).

## 8. Red-first acceptance tests

Each test fails on `origin/main` today, for the reason in the last column. The builder writes it first. "Guard" marks a test that pins a rule that holds today.

| Id | Behavior | Home | Red today because |
|---|---|---|---|
| AT1 | The stage is `enforce`. A floor record of package P exists in cycle C, and an audit tier runs on the same tree in cycle C. The fake runner sees no P, and the tier passes with the note. | `go/internal/phases/audit/ciparitygate/` | The tier has no lookup (plan, section 6.1). |
| AT2 | One file of the tree changes after the floor. At `shadow` (S2a): `would_skip` is 0 and `miss_no_record` is 1. At `enforce` (S4): the tier runs P. | `ciparitygate/` | The same. |
| AT3 | A record of cycle C−1 with an equal full key. At `shadow` (S2a): `would_skip` is 0 and `miss_other_cycle` is 1. At `enforce` (S4): the tier runs P. | `ciparitygate/` | The same. |
| AT4 | The floor cover-changed pass and the audit tier give equal `CommandKey` values, with `-race`, the cover mode and the tag `integration`. | `go/internal/core/`, `ciparitygate/` | The floor has no `-race` (F2). |
| AT5 | A table test. `-coverprofile=x` and `-coverprofile x` give one key. `-json`, `-p`, `-parallel` and `-count` do not change it. `-race`, `-tags`, `-coverpkg X` and `-cpu 1,4` do. An unknown flag gives `miss_key`, and `-coverpkg ./...` adds no package pattern. `-race -coverprofile x` with and without `-covermode atomic` gives two keys: the key does not model the default mode. | `go/internal/tierreuse/` | The package does not exist. |
| AT6 | Guard: each tier passes the `GOCACHE` of its parent unchanged, and no tier sets it. | `core/`, `ciparitygate/` | Guard (F10). |
| AT7 | Guard: each real tier run keeps `-count=1`. A fake `suiteRun` of `evolve wave suite` gets `-count=1 ./...` while the store holds a green record for each package (`go/cmd/evolve/cmd_wave_suite.go:44`). When the tier table of ADR-0177 decision 8 exists, the test also covers its `batch` and `boundary` profiles. | `go/cmd/evolve/`, `core/`, `ciparitygate/` | Guard for the backstop of R6. |
| AT8 | Stage `shadow` and an admitted P: the tier still runs P, and the signal has `would_skip` 1 and `skipped` 0. | `ciparitygate/` | No signal exists. |
| AT9 | At `shadow`, an admitted P that fails in both tries gives `AUDIT_TIER_REUSE_ESCAPE` and a decision record with `failed` "true". A red first try with a green retake gives no escape. | `ciparitygate/` | No settle step exists. |
| AT10 | From `enforce` to `shadow`, the next tier runs P. At `off`, the store, the signal sink and the chain get no call, and the spy sees no walk beyond the one of T3a. | `ciparitygate/` | No stage key exists. |
| AT11 | A fake test pass writes a file into the tree: the floor records nothing, and `tree_moved` is 1. | `core/` | The floor cover pass records nothing. |
| AT12 | P is on `same_tree_reuse.audit.deny`: `miss_denied` is 1, and at `enforce` the tier runs P. | `ciparitygate/` | No deny list exists. |
| AT13 | The fixtures are a pass, a fail, a build failure, a panic, a timeout and a line of go-command stderr that is not JSON. For each one, the text that `Tap` rebuilds gives the offenders and floor diagnostics of the plain run. `Tap` also gives the `Elapsed` of each package in milliseconds. | `tierreuse/`, `ciparitygate/`, `core/` | `Tap` does not rebuild text. |
| AT14 | With `sample_every` 2 and two admitted packages, the one that its key digest selects runs. Its failure is an escape and a red verdict. A `sample_every` of 0 reads as 10. | `ciparitygate/` | No sample exists. |
| AT15 | The tree id exceeds its budget: the tier runs each package, the verdict is as today, and `degraded` names the cause. | `ciparitygate/` | No tree id at the tier. |
| AT16 | The stage key has a seed that the conformance tests of the registry accept. | `go/internal/gateregistry/` | No seed exists. |
| AT17 | A record of cycle C−1 that the floor of cycle C overwrites under one full key is admitted at C. A record of C−1 alone gives `miss_other_cycle`. A record of gate `ship` alone gives `miss_no_record`. A record with the file key and another environment value gives `miss_env`. | `tierreuse/` | No admit rule exists. |
| AT18 | A record written before D6 still opens, and it never meets the same-cycle rule. | `testverdict/` | `Cycle` does not exist. |
| AT19 | A package that is red in the first floor pass and green in the retake gets no record. | `core/` | The floor cover pass records nothing. |
| AT20 | A chain with one decision record of `would_skip` "true" and `failed` "true" makes `stage verify` return `not ready` with 1 escape. The same chain with `failed` "false" counts 1 decision and 0 escapes. | `go/internal/stageevidence/`, `ciparitygate/` | `ScorerFor` returns the default scorer for each key (F15). |
| AT21 | At `off`, the floor cover pass argument list has no `-json`, and the store gets no write. At `shadow`, the apicover pass keeps its plain argument list and records nothing. | `core/` | The floor has no stage key. |
| AT22 | A change of the deny list, the canonical command or the allowlist changes the decision version of the stage. A change of the admit rule, the settle rule or `KeyGolden` also changes it. | `gateregistry/` | No seed exists. |
| AT23 | A tier try with an injected rusage emits `HOST_TEST_RUSAGE` with `source=audit-tier`. An unavailable rusage gives `usage=unavailable` and the same verdict. | `ciparitygate/` | The tier emits no rusage (T0 D9). |
| AT24 | The key of the fixed input of D32 equals `KeyGolden`, and the tree id of the fixture tree equals `TreeGolden`. | `go/internal/tierkey/` | The package does not exist. |
| AT25 | The stage is `shadow`, and a tier runs in cycle C on tree T. The index record of P is a floor record of C and T with `ElapsedMS` 1200, under the floor key of today. The first try of the tier gives P an `Elapsed` of 3.0 s. The signal has `paired_floor` 1, `paired_floor_ms` 1200, `paired_tier_ms` 3000 and `would_skip` 0. An index record of another cycle or another tree gives `paired_floor` 0. From that one signal, `evolve wave latency` gives X̄ 1200 ms, R̄ 3000 ms and h̄ 1. | `ciparitygate/`, `go/cmd/evolve/` | No pairing exists. |
| AT26 | The audit phase that `wireOrchestratorDeps` builds reports its stage evidence as wired. This is the test of `go/cmd/evolve/cmd_stage_chain_test.go:330-350` for `core` and `ship`, extended to audit. | `go/cmd/evolve/` | The audit phase has no stage evidence port (F15). |
| AT27 | Guard: `go list -deps ./internal/tierreuse` lists no module-local package other than `tierreuse`. | `go/internal/tierreuse/` | The package does not exist. |

Each slice keeps its changed functions at 100% coverage (item acceptance 6). Each of these mutation probes must turn a test red:

- remove the cycle check (AT3, from S2a);
- drop the tree id from the key encoding of `testkey` (AT24, from S2a);
- make the pairing rule ignore the tree id of the record (AT25, from S2a);
- remove the tree id from the key (AT2, from S2a);
- make the T3b scorer return no escape (AT20, from S2a);
- add `-json` at `off` (AT21, from S2b);
- drop `-race` from the canonical command (AT4, from S3).

## 9. Build slices

| Slice | Content | Decisions | Tests | Gate before the slice |
|---|---|---|---|---|
| S1 | The pure move | D6, D8, D30 | AT18, AT27; the scan tests of today | None |
| S2a | The stage key, the leaf decider, the audit-tier shadow and its evidence chain, `off` by default | D2 to D5, D7, D16, D19 to D24, D26 to D28, D31 to D34 | AT2 and AT3 (shadow), AT5, AT8, AT9, AT10 (`off`), AT12, AT13 (tier), AT15, AT16, AT17, AT20, AT22, AT24, AT25, AT26 | S1 merged; T3a D9 and D16 merged |
| S2b | The floor producer behind the key | D9 to D11, D15 and D34 for the floor | AT11, AT13 (floor), AT19, AT21 | S2a merged |
| S2c | The audit-tier rusage (T0-R1) | D29 | AT23 | T0 S3 merged (T0 D9, D10) |
| S3 | The canonical command | D12 to D14 | AT4, AT6, AT7 | Section 6.2, conditions 1 and 2 |
| S4 | The enforce path, the sample and the `Enforce` value of the seed | D17, D18 | AT1, AT2, AT3, AT10, AT14 | The code lands at `shadow`; the flip needs section 6.3 |
| S5 | The scan as a consumer of D5 | open | open | Section 13, Q4 |

S2a can put the `reuse` reader of `evolve wave latency` into its own unit of the local landing, after the `base` frame of T0 S1 lands.

**The first slice (S1), a pure move.** S1 changes no verdict, no key and no argument list, so it needs no policy key.

- `go/internal/tierreuse/` (new, standard library only): today's split of flags and of package patterns, moved as they are from `scanshadow_tap.go:57-74` and `scanshadow_enforce.go:13-30`. `Tap`, moved from `scanshadow_tap.go:11-55`. `CIEnvAllowlist`, moved from `ciparity/cienv.go:5-8`. The rules of D3 and D4 come in S2a.
- `go/internal/tierkey/` (new): `GoEnv`, moved from `scanshadow_tree.go:89-103`.
- `go/internal/phases/ship/` and `go/internal/ciparity/`: they import the moved code. The rule, the keys and the stage key of the scan stay (D25).
- `go/internal/testverdict/types.go`: `Record.Cycle`, `Record.TreeID` and `Record.ElapsedMS`, each with `omitempty`. No writer sets them in S1, so each record keeps its checksum.
- `go/internal/guards/integrity_surface.go`: the four entries of D30.
- The tests: 9 test call sites of the moved functions move with them, unchanged (`scanshadow_store_test.go:186`, `:211`, `:372`, `:386`; `scanshadow_unit_test.go:224`, `:240`, `:285`, `:477`, `:491`). S1 reports them as N/N PASS, keeps no shim in `ship`, and runs each other scan test with no change. AT18 and AT27 are new. The package notes of `tierreuse`, `tierkey` and `testverdict` follow the move.

**S2a, S2b and S2c.** S2a lands the stage key with its decider, because the conformance tests refuse a key with no decision code (F16). At `off`, S2a changes nothing (D21). S2b adds the floor producer behind that key: the `-json` path through `Tap.Text()` on the cover-changed pass, the recorder under D10 and D11, and `BUILD_FLOOR_REUSE_RECORDED`. The recorder writes `Cycle`, `TreeID` and `ElapsedMS`. S2c needs `go/internal/rusage` of T0 D10.

### 9.1 The protected surface and the route

Each slice edits a protected file (F21), so each slice is a console build. The console builds it in a console worktree. The review fleet runs, and the console attests the run. No slice is a lane item.

Each slice lands only through the local console landing of ADR-0177, decision 18. The operator rule of 2026-11-30 applies with no exception: GitHub receives only official releases (ADR-0177, decisions 1 and 2).

1. The console commits the slice on a console branch with `evolve ship --class manual`. At `local`, this ship pushes nothing (local-first design, section 8, step 1).
2. The console records the slice with `evolve integration record --branch B` (local-first design, section 8, step 2).
3. The local landing composes the slice, verifies it on the local floor and moves the integration main.

Slice S1 of ADR-0177 builds the two verbs of steps 1 and 2 (local-first design, status line). Until both verbs are on the integration main, a built slice waits in the landable queue of the console. No slice opens a GitHub PR, pushes a branch, writes to a PR with `gh`, or runs `evolve integration batch`. No wave pushes. GitHub gets the T3b slices only in an official release.

| Slice | Protected files that it edits | Entry in `integrity_surface.go` |
|---|---|---|
| S1 | `go/internal/guards/integrity_surface.go` | `:228` |
| S2a | `go/internal/phases/audit/ciparitygate/`; `go/internal/gateregistry/`; `go/internal/stageevidence/` for the scorer of D28; `go/internal/policy/stage_keys.go`; `go/internal/tierreuse/` and `go/internal/testverdict/` | `:137`, `:270`, `:271`, `:274`, the entries of S1 |
| S2a, the port of D26 | `go/internal/phases/audit/audit.go` for the option; `go/cmd/evolve/cmd_stage_chain.go` for the opener; `go/internal/phases/audit/ciparity.go` if the port passes through it | `:170`, `:275`, `:138` |
| S2b | `go/internal/core/build_floor_reviewer.go`, `go/internal/core/cover_changed_floor.go` | `:109`, `:114` |
| S2c | `go/internal/phases/audit/ciparitygate/` | `:137` |
| S3 | `build_floor_reviewer.go`, `ciparitygate/`, `tierreuse/` | `:109`, `:137`, the entry of S1 |
| S4 | `ciparitygate/`; `tierreuse/`; `gateregistry/` for the `Enforce` value | `:137`, the entry of S1, `:270` |
| S5 | `go/internal/phases/ship/repocontract.go` | `:293` |

## 10. Relations to the sibling components

| Component | Relation | What T3b needs |
|---|---|---|
| T0 | T3b reads `HOST_VERIFY_LOCK_WAIT` and the floor `HOST_TEST_RUSAGE` (T0 D9), and adds a `reuse` measure to the `base` object (T0 D15, D16). | **T0-R1, owned by T3b:** the audit tier emits `HOST_TEST_RUSAGE` with `source=audit-tier` for each try (D29, S2c). It needs `go/internal/rusage` of T0 D10, in T0 S3. |
| T0 | T0 D11 and Q3 leave the `GODEBUG=gocachetest=1` parser to "the first tier without `-count=1`". | Nothing. T3b keeps `-count=1` in each real run (D1), so that parser stays with T3a. |
| T1 | The plan lists T1 as a dependency of T3b (plan, section 6.1). After S3 the floor runs `-race` under the verify lock (F17). | **S3 needs T1 at `enforce`:** FIFO tokens and no bypass on a timeout. T1 also reads the floor CPU of T0 again after S3, to size its tokens. |
| T2a | T2a skips the composed re-check on a byte-identical rebase. T3b does not change the composed verify (plan D6). | Nothing. |
| T3a | The tree id hashes each file of the repository, so the T3b key holds the docs tree without the `TESTINPUT_` values. T3a D18 passes those values to each tier, and D13 keeps them. | **S2a needs** the walk in `treeunits` (T3a D8, D9, D16). The second walk of D10 needs the agreement of the T3a owner (Q8). T3a hands T3b the drop of `-count=1` and the hit-rate target (T3a section 6.3, Q1); section 13, Q1 and Q7 answer both. |
| T3c | T3c removes the packages that a change does not reach. T3b removes repeats. Both act for each package, so they compose. | Nothing. |
| T4a | The floor pack records depend on a pack that finishes (F7). | Nothing for S1 to S4. S5 needs T4a. |
| Local-first integration (ADR-0177) | The `batch` profile of the local floor runs `make test-integration`, which has the canonical flags (F20). T3b reads only local evidence (section 6.4). | Nothing. If the tier table of ADR-0177 decision 8 changes the flags of `make test-integration`, D12 follows it. |

## 11. Guards

| Rule | Guard | State |
|---|---|---|
| The key holds no time | AT2, AT3; the fields of `testkey.Key` (`go/internal/testkey/input.go:23-29`) | New in S2a |
| Each real run keeps `-count=1` | AT7 | New in S3 |
| The boundary run never reads the store | AT7 | New in S3 |
| One command for the floor and the tier | AT4 | New in S3 |
| One parser of the `go test` stream | D8, D15; AT13 | New in S1 and S2a |
| `off` changes nothing | AT10, AT21 | New in S2a and S2b |
| The chain scores each escape | AT20 | New in S2a |
| The decision version binds each input of the decider | AT22, AT24; AT27 keeps the closure a leaf | New in S1 and S2a |
| The pairing reads only a floor record of the same cycle and tree | AT25 | New in S2a |
| The audit tier writes its decision records in production | AT26 | New in S2a |
| The stage has its seed, signal and scorer | AT16 and the conformance tests of `gateregistry` | New in S2a |
| No automatic deny entry | D23; a test that the scorer writes no policy | New in S2a |
| One host `GOCACHE` | AT6 | New in S3 |

## 12. Limits

- The key does not hold what a test reads outside the tree: the clock, the network, the `.git` refs, `HOME`, or a child process. The same-cycle rule bounds this drift to the time between two tiers. Synthesis.
- A shadow of three waves shows the escape rate on that sample only. It cannot prove that a rare escape never occurs. The sample of D18 and the boundary run stay as the backstop.
- A package of `go/.cover-split` runs in the floor with `-coverpkg`. Its key then differs from the tier key, and it always misses.
- T3b leaves the floor selfcheck pass and the `apicover` pass as they are. They test some changed packages a second time inside the floor, with other flags (`phase_bindings_selfcheck.go:92-98`; `build_floor_reviewer.go:251-285`).
- T3b gives no reuse across cycles or across worktrees. The scan rule of F5 keeps that scope.
- T3b does not add `-trimpath` (F9). The compile results of two worktrees stay apart.
- The index of the store holds the last `Put` of each package, from any lane and gate (F23). A later floor or scan of the same package hides the pair, so h̄, X̄ and R̄ count fewer packages. A lower h̄ makes the rule of section 6.2 stricter, not weaker. Synthesis.
- D32 binds the key encoding and the walk through two golden values, not through the closure. A change that keeps both golden values and still changes a key escapes the binding. Each such package is on the protected surface (D30), so only the console can make that change.
- `peak_rss_mb` is the peak of the largest single process, not the sum of the tree (T0 limits). Condition 4 of section 6.2 thus bounds one binary, and the tokens of T1 bound the sum.
- No local tier runs a Go test on Linux (ADR-0177, decision 10). The floor, the tier and the boundary run all run on darwin, so T3b sees no red that only Linux shows.

## 13. Open questions

These points depart from the inbox item or the plan. Each has a recommendation. The operator or the owner of the named component decides.

| Id | Question | Recommendation |
|---|---|---|
| Q1 | The plan, the item and T3a (section 6.3) expect T3b to drop `-count=1` in a re-test. Does T3b use the verdict store and keep `-count=1` instead? | Yes (D1). The Go key holds the mtime (F8), and ADR-0134 rejects it as the landing cache. No new ADR is needed. The list G of T3a then gets no data from T3b. |
| Q2 | The item asks for `-trimpath`. Does T3b leave it out? | Yes (F9). A separate item moves the 48 users of `runtime.Caller` outside `vendor/` to paths from the package directory, under a ratchet. T0 then measures the compile share. |
| Q3 | The plan lists `gatesteps.go`, `composedgates.go`, `repo_contract_floor.go` and `go/Makefile` for T3b. Does the file list change? | Yes (F14). The files are those of section 9. T3b does not change the Makefile, because the `batch` profile of the local floor runs `make test-integration`, which already has the canonical flags (F20). |
| Q4 | Does the scan become a consumer of D5 (S5)? | Decide after S4 enforces. S5 needs the pack and the backstops in the canonical environment, and T4a. |
| Q5 | The plan lists T1 and T3a as dependencies, and the item lists T3a. Can T3b start before them? | S1 can start now, because it is a pure move. S2a and S2b need the walk of T3a D9 and D16. S3 needs T1 at `enforce` (F17). |
| Q6 | Does `same_tree_reuse.audit.deny` start with `bridge/phaseidentity`? | Yes, with the reason "SHIP_SCAN_SHADOW_ESCAPE, cycle 2721" (F6). The console decides (D23). |
| Q7 | T3a Q1 moves the hit-rate target of the plan to T3b. Which rate does T3b report? | h of the audit tier, in the `reuse` measure (section 6.1). The plan revisits its own design C, Bazel, when T3a to T3c stay under 40% hits (plan, section 4). |
| Q8 | T3a D17 computes the units once for each gate run. D10 adds a second walk after each floor pass, at `shadow` and `enforce`. Does the T3a owner accept it? | Yes. The walk costs about 3.21 s (F13), and it is the only check that a test did not write into the tree. If the T3a owner refuses, the floor records nothing, and T3b stops at S1. |

**The acceptance of the item, against this spec:**

| Item acceptance | This spec |
|---|---|
| 1. The audit tier takes the floor result for an unchanged tree | AT1 |
| 2. The floor, the audit tier and the scan pass the same `-race`, `-tags` and `-cover` | AT4 for the floor and the audit tier. The scan waits on Q4. |
| 3. One host `GOCACHE` and `-trimpath` | AT6 for `GOCACHE`. `-trimpath` waits on Q2. |
| 4. A re-test runs without `-count=1`; the boundary run keeps it | Q1: a re-test is a skip, not a cached run (AT1). AT7 keeps the boundary run. |
| 5. Shadow against a `-count=1` run; stale passes in the wave record; enforce after waves of zero disagreement | Sections 6.1, 6.3 and 6.4; AT8, AT9, AT20 |
| 6. A rollback value restores the tier; 100% coverage of changed functions | Section 7, AT10, AT21; section 8 |

## 14. Changes after the reviews of 2026-12-01

### 14.1 The first review

An independent critic failed the first version of this spec with 4 HIGH, 7 MEDIUM and 3 LOW findings. Each row gives the change, or the reason for a part that this spec rejects.

| # | Severity | Finding | Change |
|---|---|---|---|
| 1 | HIGH | `stage verify` reads a chain that T3b never wrote, and the default scorer cannot see a T3b escape. | F15; D26 to D28; AT20. Rejected part: one record for each planned package. A miss always runs, so its record proves nothing (D27). |
| 2 | HIGH | S3 drops the T1 dependency, and its rule ignores the lock and the memory. | F17; section 6.2, conditions 2 to 4; section 10, T1; Q5. |
| 3 | HIGH | S1 records at each stage with no key. | D21 rewritten; the key lands in S2a (F16); AT21; section 7, item 2. |
| 4 | HIGH | R̄ and the coverage have no source, and X and R are not comparable. | D29 and S2c own T0-R1; X̄ and R̄ sum `Elapsed` over paired packages (section 6.2); the full S2 wave is defined. |
| 5 | MEDIUM | The protected surface is not named. | F21; D30; section 9.1. |
| 6 | MEDIUM | S1 is too broad and can build the move of T3a. | S1 is a pure move; S2a, S2b and S2c follow; D8 waits for T3a. |
| 7 | MEDIUM | `CommandKey` has no rule for other flags. | D3, D4 and the parse table; AT5 extended. |
| 8 | MEDIUM | `LookupWhere` and AT17 conflict with the store layout. | D7 uses `Lookup` and a cycle check; AT17 rewritten. |
| 9 | MEDIUM | The decision version misses the deny list, `ciparity` and `testinput`. | D23 moves the deny list into the subtree; D24 widens the closure; AT22; F19 names the cost. The second review replaced the wide closure (section 14.2, row 2). |
| 10 | MEDIUM | The full wave of the bar starts before S4, and AT2 and AT3 come late. | Section 6.3 starts after S4; AT2 and AT3 have shadow forms in S2a. |
| 11 | MEDIUM | D21 and AT10 contradict the walk of T3a. | D21 and AT10 allow the walk of T3a; D10 names its second walk; Q8. |
| 12 | LOW | The seed names the escape code, and `Promotion` cannot hold waves. | D24 names `AUDIT_TIER_REUSE`; section 6.3 gives the numbers. |
| 13 | LOW | `Tap` drops lines that are not JSON, and the recorder sees the apicover pass. | D15; AT13; F18; D9. |
| 14 | LOW | Counts, a citation, G5, two waves and the typed key. | F9; F4; G5; section 6.3, "Why three waves"; D20. Rejected part: `config.Stage` has no JSON decoder, so D20 uses a named string type. |

### 14.2 The second review

The second review failed the revised spec with 3 HIGH, 7 MEDIUM and 4 LOW findings. This revision fixes each HIGH finding. It fixes a MEDIUM or LOW finding only when a short change fixes it. Each row gives the change, or "Open" for a part that this revision does not change.

| # | Severity | Finding | Change |
|---|---|---|---|
| 1 | HIGH | Section 9.1 lands a slice through the console train, which pushes to GitHub. | Section 9.1 rewritten: only the local console landing of ADR-0177, decision 18, through the two bootstrap verbs. A built slice waits in the landable queue. No PR, no branch push, no batch. Section 7, item 3 and section 9 name no PR. |
| 2 | HIGH | The closure reaches 45 packages, so the enforce bar is out of reach. | F19 measured again; F22. D8, D24, D31 and D32: the closure is the leaf `tierreuse`, and two golden values bind `testkey` and the walk. AT24 and AT27. Section 6.3 states the bar as decisions at one version. |
| 3 | HIGH | The S3 rule has no source for X̄, R̄ and h̄. | F23; D6 adds `TreeID` and `ElapsedMS`; D33 pairs through the store index; D34 adds `Elapsed` to `Tap`; the fields `paired_floor_ms` and `paired_tier_ms`; section 6.2; AT25. |
| 4 | MEDIUM | The walk is in `treeunits`, not in `testinput`. | The terms, D8, D13 and section 10 name `treeunits`. D32 binds the walk. |
| 5 | MEDIUM | The settle step and the escape rule are outside the closure. | D31 puts them in `tierreuse`. Section 6.3 starts the full wave at the first version with the S4 decider. |
| 6 | MEDIUM | `testkey`, `testverdict` and `ciparity` are not protected. | D30 adds `tierkey`, `testkey` and `testverdict`. The command and the allowlist move to the protected `tierreuse` (D8, D12). |
| 7 | MEDIUM | The audit port has no wiring proof, and section 9.1 misses files. | AT26. Section 9.1 adds `audit.go` and `cmd_stage_chain.go`. |
| 8 | MEDIUM | The cost model of S3 leaves out the cover cost and the sample. | Condition 4 compares the floor and the tier of one wave. Condition 5 watches the deadline WARN. Open: the cost R' of a tier with cover in the rule. |
| 9 | MEDIUM | The flip does not follow contract §6.1, and the seed has no `Promotion` field. | Section 6.3: S2a adds the `promotion` seed field, and the flip is `evolve stage flip`. S4 adds the `Enforce` value. |
| 10 | MEDIUM | AT6, AT7 and AT18 have no mutation probe. | Open. |
| 11 | LOW | 9 ship test call sites use the moved functions. | Section 9, S1: they move unchanged, and S1 reports them as N/N PASS. |
| 12 | LOW | F3 is false for a whole-module change. | F3 now names that case. |
| 13 | LOW | `failed` has no value for each path of `decideTier`. | Open. |
| 14 | LOW | D2 and D22 have no test, and S2a is large. | AT14 and AT17 extended. Open: the split of S2a. |
