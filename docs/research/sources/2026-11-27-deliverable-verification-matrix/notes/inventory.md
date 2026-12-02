# Deliverable verification matrix: inventory

- **Date:** 2026-11-27.
- **Tree:** `origin/main` = HEAD = `385a332d8b44739b65e14088b540a2b68988014f`. I ran `git fetch -q origin main`, then `git rev-parse HEAD origin/main`.
- **Method:** read-only. I used `git grep`, read files, and ran perl/awk counts. I ran no `evolve` verb and no `go test`.
- **Operator rule (2026-11-27):** "all deliverables are required to be properly tested and examined with a static and authentic method."
- **Static** means a deterministic check that code runs: a Go test, a lint, a gate verb or a CI step. An LLM self-report does not count.
- **Authentic** means the check really exercises the deliverable:
  - red on the base and green after (FAIL_TO_PASS);
  - a mutant is killed;
  - the production entry point is driven;
  - the check is not tautological;
  - each cited thing exists and matches.

All file:line paths are relative to the runtime worktree (`/Users/danleemh/ai/claude/evolve-loop/runtime`). "RW" means `.github/workflows/required.yml`. I mark my own inferences as *inference*. Three read-only explore passes helped with the inventory. I spot-checked their key citations, and each one held:

- `phases/tdd/tdd.go:72`
- `phases/ship/audit.go:40-63`
- `phases/ship/manifest.go:45-57`
- `.golangci.yml:21-34`
- `commitgate/lanes.go:203`
- `stelint/stelint.go:47-50`
- `skills/docs-review/SKILL.md:22-56`
- `docstests/docstests.go:106-108`
- `commitgate/commitgate.go:206-228`

## 0. Where the checks run (the routing that decides coverage)

| Path class changed | CI jobs that run | Source |
|---|---|---|
| `go/*`, `skills/*`, `agents/*` | `go` (go.yml), golangci-lint, validate + acs-durable (ci.yml) | RW:81, 96-122 |
| `docs/**/*.md` + root docs only (docs-only PR) | `ste-lint` (index check, guidance check, yaml check, STE on **added** lines), `docs-tests` (selected doc-reading tests). **No go job, no validate.** | RW:76-77, 88-94, 157-187, 212-258 |
| `docs/research/*.md`, `docs/reports/*.md`, `docs/private/*.md` | They select no Go suite (RW:83). | RW:83 |
| `.evolve/inbox/*` | `inbox lint` + `go test ./internal/phasecoherence/` | RW:129-155 |
| any PR | `inbox trailer-check` | RW:189-210 |
| push event | `ste-lint` never runs on a push (docs=false) | RW:88-89 |

The go.yml `build-test` job runs these steps:

- `make build`
- `make test-integration` (race + cover + integration tier)
- `make cover-changed` (hard fail) (go.yml:54-63)
- `make test-notmux`
- the testlatency ratchet (go.yml:71-75)
- `make test-e2e`
- an advisory coverage warning below 85% (go.yml:93-107)
- apicover, warning-only (go.yml:108-123)
- `make apicover-check`, the enforce step (go.yml:124-130)
- `make cover-strict` (go.yml:143-149)

The macOS job runs the same steps on the `.darwin-set` packages. The 1.27 job only tests and has no gates. vet + gofmt run at go.yml:277-302. govulncheck runs at go.yml:320-333.

The commit gate (`evolve commit-gate run`) starts language lanes only for go/py/ts/js/rs (`commitgate/commitgate.go:206-228`). For a `.md`-only diff it only requires a docs-review run record (`commitgate/docs_review.go:10-33`).

## 1. Deliverable classes

| # | Class | Producer | Examples |
|---|---|---|---|
| D1 | Go production code | builder, console | `go/internal/**`, `go/cmd/**`, `go/pkg/**` |
| D2 | Go tests | tdd, builder, console | `*_test.go` (37,879 distinct `Test/Fuzz/Benchmark/Example` funcs, `git grep -o '^func (Test\|Fuzz\|Benchmark\|Example)…' \| sort -u`) |
| D3 | ACS predicate packages | tdd phase | `go/acs/cycleNNNN` (957 packages), `go/acs/regression` (44 dirs), `go/acs/redteam` |
| D4 | Docs of record | console, doc cycles | package notes `docs/architecture/packages` (379), architecture specs `docs/architecture/*` (~155), ADRs `docs/architecture/adr` (168) + `docs/adr` (9), incidents (134), conventions (9), operations (31) |
| D5 | Plans and research dossiers | console, research | `docs/plans` (104), `docs/research` (208), `docs/research-index/*` (109 shards) |
| D6 | Skills | console | `skills/*/SKILL.md`, `skills/*/references/*`, generated `commands/*.md`, Codex manifests |
| D7 | Agent personas | console | `agents/*.md`; rendered `.claude/agents/*.md` |
| D8 | Data files and registries | console, cycles | JSON under `go/internal/**` (e.g. `testaudit/*.json`, `sizeratchet/offenders.json`, `rawgitratchet/baseline.json`), 196 `testaudit-baseline.json` shards, gateregistry seeds, `guidance/` registry, `.evolve/commit-prefix-scope.json`, profiles |
| D9 | Generated files | `evolve skills generate`, `docs index`, `signals`, `darwin-set` | `signal-codes.md`, `docs/research-index.md`, `go/.darwin-set`, `CLAUDE.md`/`GEMINI.md`/`.claude/agents`, `guidance/index.{md,json}`, `.apicover-enforce`, `.cover-strict`, `control-flags.md` |
| D10 | Inbox items | console, ciwatch, cycles | `.evolve/inbox/*.json` |
| D11 | Cycle artifacts | phase agents + host | scout report, triage decision, tdd report, build report, audit report + `acs-verdict.json` (EGPS), code-review report, ship ledger / journal, retro / memo |
| D12 | Console PRs and commit messages | console | PR records, commit bodies, trailers (`Closes-Inbox`, `Source-PR`, `Cycle:`), commit-gate attestation |
| D13 | Release artifacts | `evolve release` | `CHANGELOG.md`, version markers (plugin/marketplace/codex JSON, SKILL heading, README, site), tags, GitHub release binaries |
| D14 | Test-infrastructure ratchet files *(added class)* | builders | `.test-latency.json`, `.cover-split`, `.apicover-enforce`, `.cover-strict`, `sizeratchet/offenders.json`, testaudit baselines. A change to one of these can weaken a gate, so I list them apart from D8. |
| D15 | Eval definitions *(added class)* | scout | `.evolve/evals/*.md` ([code] graders + [model] rubrics) |

## 2. Static checks per class

### D1 Go production code

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| gofmt -s, go vet (linux + darwin) | go.yml:291-302; Makefile:312 | format, vet | CI |
| golangci-lint `standard` (errcheck, govet, ineffassign, staticcheck, unused) | `go/.golangci.yml:14`; RW:107-122 | real-bug linters | CI; commit-gate (only if installed, `commitgate/lanes.go:138`) |
| commit-gate Go lane | `commitgate/lanes.go:107-155` | gofmt, vet, golangci, `go test` of the changed packages, repo-contract | `evolve commit-gate run` |
| repo-contract pack | `repocontract/repocontract.go:21-38, 47-266`; `phases/ship/repocontract.go:133,445` | standing guard tests (guards, policy, sizeratchet, rawgitratchet, emptytests, acssuite …) | ship; commit-gate (`lanes.go:154-171`); build floor |
| cover-changed 100% | `covchanged/`; Makefile:274; go.yml:54-63; `core/cover_changed_floor.go:69-90` | each touched function is at 100% coverage | CI (hard fail); build floor |
| cover-strict | Makefile:268; go.yml:143-149 | per-package line-coverage floors (`go/.cover-strict`) | CI; build floor |
| apicover enforce | `apicover/classify.go:28-37`; Makefile:297-310; go.yml:124-130 | each export is named in a test AST **and** is >0% covered (catches "named but 0%") | CI (packages in `.apicover-enforce` only; warning elsewhere, go.yml:108-123); build floor; audit ciparity |
| sizeratchet | `sizeratchet/sizeratchet.go`; `sizeratchet/gate_realtree_test.go:31` | a function over 50 lines must be a listed offender whose allowance only shrinks | make test; build floor |
| rawgitratchet | `rawgitratchet/gate_realtree_test.go`; `gateregistry/seed_rawgitratchet.go:13` | no new raw git use | make test; repo-contract |
| comment ban | `commitgate/comments_added.go:55`; `core/comment_floor.go:27` | no added comments | commit-gate; build floor |
| protected surface | `guards/integrity_surface.go:317`; `core/build_floor_reviewer.go:55-75` | a cycle may not edit gate, guard or contract paths | build floor; ship |
| audit CI-parity | `phases/audit/ciparitygate/command.go:14,21`; `phases/audit/gates.go:11-37` | vet, acs-durable, integration tier, apicover, gofmt, skills drift | audit phase (forces FAIL) |
| base-red attribution | `core/base_red_floor.go:25,77-80`; `phases/ship/base_red.go:52-111` | re-runs reds on the lane base and **excuses** reds that are already red there | build floor; ship |
| testlatency ratchet | go.yml:71-75 | package wall time and CPU | CI |
| govulncheck | go.yml:320-333 | reachable vulnerabilities | CI |

### D2 Go tests

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| testaudit (13 rules) | `testaudit/rules.go:12-46` | no-assertion, log-only, asserts-own-setup, both-branches-pass, skip-hides-error, literal-field-count, single-file source/AST pin, unverified-fake, mock-call-order, golden-update-flag, error-text-match, sleep-sync | `TestTreeRatchet` (`testaudit/ratchet_tree_test.go:8`, make test); build floor (`core/build_testaudit_check.go:43`); `evolve test-audit` (`cmd/evolve/cmd_test_audit.go:104`) |
| testaudit is a **ratchet** | `testaudit/tree.go:126-140`; `testaudit/ratchet.go:112` | an existing finding is tolerated; a new row is refused | same |
| emptytests | `emptytests/gate_realtree_test.go:31` | no empty Test/Fuzz/Benchmark body | make test; repo-contract |
| testdup | `testdup/testdup.go`; `gateregistry/seed_testdup.go:15-27` | copied helper bodies | repo-contract; TDD floor |
| paralleltest (parallel default) | `paralleltest/`; `core/parallel_default_test.go:9` | each top-level test calls `t.Parallel` or is listed as serial | make test |
| added tests run with their tags | `addedtests/addedtests.go`; `core/build_floor_newtests.go:26-55`; `phases/ship/repocontract.go:515-543` | the tests added in the git diff run under their build tags | build floor; ship |
| a new-test red cannot be retaken green | `core/build_floor_retake.go:60,86` | a flaky retake cannot clear a red in an added test | build floor |
| treewalk | Makefile:108-116 | tests leave no file in `go/` | make test |
| golangci on tests | `.golangci.yml:29-34` | tests get only govet and ineffassign. **thelper, tparallel, testifylint, usetesting and paralleltest are not enabled** | CI |

### D3 ACS predicate packages

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| TDD predicate floor | `core/tdd_predicate_floor.go:31-47`; `core/build_testaudit_check.go:28-40` | testaudit on `acs/cycleN` + helper copies | TDD handoff |
| `evolve phase verify tdd` | `cli/phasecmd/phase_verify.go:132,148,167` | testaudit, comments, frozen pins | TDD self-check |
| eval gate | `evalgate/reviewer.go:42-58`; `materialization.go:17-34`; `quality.go`; `unsatisfiable.go`; `sourcetext.go:24`; `floorbinding.go:23-48`; `protectedac.go`; `acceptancerows.go` | each eval has a [code] grader; no trivial bash grader (`:`/`true`/`exit 0`, `evalqualitycheck/evalqualitycheck.go:119-131`); no never-green shape; no source-grep-only predicate; one row per acceptance criterion | scout/TDD reviewers. They **block only when stage == enforce** (`reviewer.go:56-57`). flakyshape is advisory |
| EGPS host run | `phases/audit/audit.go:380-392` → `acssuite/acssuite.go:104-129`, patterns `:307-323` | `go test -json -tags acs` over `./acs/cycleN` + `./acs/regression/*` + `./acs/redteam`; PASS iff RedCount==0 | audit (host, not LLM) |
| EGPS evidence and seal | `acssuite/evidence.go:34-81,118-170`; `phases/audit/predicate_authority.go:33-93` | recounts red/green from per-result exit codes; tree before = after = ship tree | audit → ship |
| acs-durable | ci.yml:56-69; Makefile:238-239 | `go test -tags acs ./acs/regression/...` | CI; audit |
| regression dir protected | `guards/integrity_surface.go:38` | a cycle cannot edit `go/acs/regression/` | build floor / ship |
| **Exclusions** | `.golangci.yml:23` (`acs/` not linted); `commitgate/lanes.go:203` (commit-gate skips `./acs/`); Makefile:59 (`FAST_PKGS` drops `/acs/`) | — | — |

### D4 Docs of record, D5 plans and research

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| `docs ste-lint --strict --changed --added` | RW:180-187; `stelint/stelint.go:47-50` | STE rules on **added lines only**. Scope is root docs + `docs/**.md` (`skills/`, `agents/` are out of scope) | ste-lint job (PRs only) |
| `docs index check` | `researchindex/researchindex.go:41-56,99`; RW:174-175 | the generated region of `docs/research-index.md` equals the render of its shards | ste-lint job |
| docsfloor / `missing_architecture_docs` | `docsfloor/docsfloor.go:33-40`; `deliverable/architecture_docs.go:14-37` | an architecture-surface change has a `docs/` delta (docsfloor gives WARN) | build floor / build verify |
| docgo | `go/acs/regression/docgo/predicates_test.go:21` | each package has a package doc. The "See docs/architecture/packages/…" target is **not** checked | acs-durable |
| incidentkb | `incidentkb/check.go:104-111,159-250`; `kbfiles_test.go:107` | incident schema, sections and frontmatter. It does **not** check that the regression test exists | go job; docs-tests |
| gate inventory doc | `gateregistry/realtree_test.go:76` | `gate-input-inventory.md` rows = `Entries()` | go job |
| single-document pins | e.g. `cliroute/model_routing_doc_test.go:216`, `cmd/evolve/docs_contract_test.go:52` | the content of one named doc | go job; docs-tests (only when the path is a string literal, `docstests/docstests.go:299-323`) |
| docs-tests selection | `cli/landcmd/cmd_ci_docstests.go:46`; `docstests/docstests.go:106-115` | runs the doc-reading tests on a docs-only PR. **Skips WholeRepository rows** (`docstests.go:108`) | docs-tests job |
| link check | only two docs (`cmd/evolve/cmd_docs_removal_design_amp_test.go:53`) | — | go job |

### D6 Skills, D7 personas

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| `skills check` | `skillcheck/skillcheck.go:232-298`; `skillcheck_test.go:24`; `phases/audit/gates.go:22` | phase-facts regions, command stubs, Codex manifests, `name` = directory name | go job; audit; derived |
| plugin manifest | `skillcheck/manifest.go:12-83` | `skills[]`/`agents[]` entries exist, with no duplicates | go job |
| `install --ci` | `installer/installer.go:24-101,157-180`; ci.yml:37-38 | plugin.json, marketplace, loop skill files, persona frontmatter `name`/`description` | ci validate |
| rendered reviewer bodies | `skillcheck/instructions.go:29-41` | `.claude/agents/{4}.md` = `agents/evolve-diff-*.md` | go job |
| persona coherence | `phases/ship/commitgate.go:100-146`; `phasecoherence` tests RW:153-155 | personas agree with `.evolve/profiles` | cycle ship; inbox job |
| skilloverlay | `skilloverlay/compact_docs_write_test.go:9` | the overlay is a projection of the skill | go job, docs-tests |

### D8 Data files, D9 generated files, D14 ratchet files

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| `guidance check` | `guidance/check.go:18-43,114-131`; ci.yml:40-41; RW:176-177 | registry decodes, outputs not stale, no duplicates, L0 budget, **each `enforced_by` path exists** | ci validate; ste-lint |
| data-file read rows | `repocontract/datafiles_rows_test.go:139` (`TestDataFileReads_EveryNamedTestExists`), `:146` (`EveryPathExists`) | each test the registry names exists; each path exists | go job |
| gateregistry conformance | `gateregistry/stage_conformance_test.go:238-321`; `realtree_test.go:33-120` | stage keys, signal emitters, a baseline that only shrinks | go job |
| policy / profiles | `policy/catalog_tier_pins_test.go:47`; `repocontract/datafiles.go:806` | the tracked policy and profiles load and are valid | go job |
| `yaml check` + workflowlint | `cmd/evolve/cmd_yaml.go:20-81`; `workflowlint/workflowlint.go:30`; RW:178-179 | YAML parses; workflow shape | ste-lint |
| signal-codes.md | `cmd/evolve/cmd_signals.go:53-60`; `cmd_signals_test.go:14` | file = render | go job, docs-tests |
| research-index.md | `cmd/evolve/cmd_derived_sync.go:26-33` | file = render | ste-lint, derived |
| `.darwin-set` | `ciparity/darwin_set.go:220-238`; `darwin_set_test.go:115` | file = computed set | go job |
| CLAUDE.md / GEMINI.md / `.claude/agents` | `skillcheck/instructions.go:13-41` | render equals AGENTS.md digest + byte budget | go job, ship pack |
| derived catalog | `derived/derived.go:42-86`; `core/derived_floor.go:29,62-67`; `phases/ship/verify.go:139` | generated outputs in sync with inputs | build floor; cycle ship (not manual ship, `verify.go:151-158`) |
| ratchet growth (D14) | testaudit `tree.go:126-140`; sizeratchet tighten; gateregistry "only shrinks" | a baseline may only shrink | go job |
| golden parity (repocontract) | `repocontract/golden_parity_acs_test.go:20` (tag `acs`) | streamed scanner = whole-tree scan | **per-cycle ACS only**, not ci.yml |

### D10 Inbox items

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| `inbox lint` | `cli/inboxcmd/cmd_inbox.go:247-293`; RW:143-152 | an undeclared surface fails; dead paths and a missing title only WARN (`:332-350`); an unreadable item fails | inbox job |
| `inbox trailer-check` | `cli/inboxcmd/cmd_inbox_trailercheck.go:41-55`; RW:204-210 | a Closes-/Refs-Inbox trailer names a pending or processing id | trailer-check job |
| inboxfile validation | `inboxfile/inboxfile.go:84-107,198` | decode, priority, unique id | write time |
| landed-claim proof | `landedclaim/landedclaim.go:18-31` | the closing sha is an ancestor of main and touches the declared paths | inbox curator |

### D11 Cycle artifacts

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| report heading contract | `phasecontract/contract.go:30-99` | required `##` headings only (no retro/memo contract) | phase classify |
| TDD classify | `phases/tdd/tdd.go:67-76`; `contract.go:68` | **PASS if the `## RED Run Output` heading exists.** It runs no test | after tdd |
| top-N gate | `topngate/reviewer.go:20-37`; `gate.go:49,94-124,204` | TDD/build scope = triage commitment; label and file drift are advisory | TDD→build (enforce only) |
| build handoff floor | `core/build_floor_reviewer.go:35-157`; gated by `BuildFloorEnforced` (`cmd/evolve/cmd_cycle_config.go:74-76`; default true, `policy/workflow.go:102`) | removal claims, placeholders, testaudit, docs, comments, size, unit tests, cover-changed, apicover | build close |
| EGPS override | `phases/audit/classification.go:77-133` | retires the agent-written acs-verdict.json, regenerates it on the host, and forces FAIL on red>0 | audit |
| handoff-ledger chain | `phases/audit/chain_ledgers.go:46-64`; `auditchain/ledgers.go:55-110` | each acceptance criterion maps to a met predicate entry | audit (FAIL only at enforce) |
| closure-claim lint | `phases/audit/closure_claim.go:32-55` | a "closed cycle-N" claim cites the defect ledger | audit |
| code-review verdict | `codereview/codereview.go:69-79` | the verdict is computed from severities; the findings themselves are LLM-written | code-review |
| ship audit binding | `phases/ship/audit.go:28-149,258-327` | ledger entry, artifact SHA, HEAD/tree/execution-tree binding, age ≤7d, EGPS red==0 + seal | ship |
| manifest gate | `phases/ship/manifest.go:45-57` | changed paths ⊆ paths the reports declare. **SHADOW unless `manifest_gate: enforce`** (no such key in the local `.evolve/policy.json`: `grep -o '"manifest_gate"' .evolve/policy.json` → empty) | ship |
| ledger roles | `ledgerverify/verify.go:22,65-80` | scout/triage/builder/auditor/memo entries exist | loop verify |
| shadow-only | `core/orchestrator.go:602-618` (verdictcache, phaseoutputs), `stageevidence/score.go` | — | none blocking |

### D12 Console PRs and commit messages

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| commit-gate | `commitgate/commitgate.go:71-116,288-321` | binaries, comments, history, journey rows; lanes; review-run proof bound to the staged tree (`review_runs.go:56-72`); writes the attestation | `evolve commit-gate run` |
| ship attestation verify | `phases/ship/commitgate.go:45-98` | **only `tree_state_sha` = current tree**; `checks_passed` is not re-checked; `--bypass-commit-gate` skips it (`:50`) | manual ship |
| commit prefix scope | `commitprefixgate/commitprefixgate.go:68,78`; `phases/ship/gitops.go:243,357` | the conventional prefix matches the path scope | ship |
| integration batch | `integration/deliverable.go:66-130,336,355`; `consolepr.go:54-91`; `batchtest.go:120-149,252-286` | PR record digest + attested tree; review records; trailers; re-runs cycle predicates and packages on the composed tip and ejects reds | boundary batch |
| merge window | `mergewindow/mergewindow.go:134` | path class decides merge-now or wait for a boundary | merge |

### D13 Release artifacts

| Check | Location | What it checks | Where it runs |
|---|---|---|---|
| semver | `semvercheck/semvercheck.go:7` | strict semver | release |
| preflight | `releasepreflight/preflight_run.go:131-279`; `content_review.go:17,32-83` | clean tree, branch, bump, recent audit, gate suites, release-commit CI, a docs-review PASS run exists | release step 1 |
| preflight audit | `releasepreflight/releasepreflight.go:312-344,432-450` | **regex on the audit verdict text**; advisory if the audit is missing (`preflight_run.go:211-216`) | release |
| changelog | `changeloggen/changeloggen.go:39-70,161`; `releasepipeline/bridges.go:35-61` | the entry is generated from `git log`; **skipped if an entry exists** (`bridges.go:40`) | release |
| consistency | `releaseconsistency/releaseconsistency.go:122-152` | all version markers = target; CHANGELOG contains `[target]` | release |
| release CI | `.github/workflows/release.yml:27-100` | full suite + ACS on the tag, binary and CLI verification, demotes to prerelease on failure | tag push |
| marketplace poll | `marketplacepoll/marketplacepoll.go:169-190` | published version = target | post-publish |

## 3. Authenticity per class

Legend: ✅ static, ◐ partial / proxy / shadow, ❌ absent, 🤖 LLM-only (claimed by a persona or a skill, not computed).

| Class | Red-on-base (FAIL_TO_PASS) | Mutation kill | Entry-point wiring | Anti-tautology | Cited things exist |
|---|---|---|---|---|---|
| D1 Go code | n/a | ❌ (no production caller of `qualitypanel.MeasureMutation`, `mutation.go:78`; `git grep MeasureMutation` hits only `go/acs/cycle2067`) 🤖 diff-architecture-reviewer up to 10 overlay mutants (`agents/evolve-diff-architecture-reviewer.md:57-69,120-123`) | ◐ apicover (named + >0%) and cover-changed (100%) are proxies; coverage can come from a unit test alone. No "new func has a production caller" check. 🤖 "Wiring proofs are mandatory" (CLAUDE.md), auditor (`agents/evolve-auditor.md:87,146`) | n/a | n/a |
| D2 Go tests | ❌. `base_red_floor.go:25` is the **inverse**: it excuses base reds. 🤖 `agents/evolve-tdd-engineer.md:98,134`, `skills/tdd/SKILL.md:27,35` | ❌ (`MeasureRevertSensitivity`, `revert_sensitivity.go:53`, has no production caller; only `go/acs/cycle2074`) | ◐ testaudit flags single-file source/AST pins (`rules.go:39-40`) | ✅ testaudit no-assertion/log-only/both-branches/asserts-own-setup (`rules.go:33-36`), emptytests. ◐ a ratchet: 1,735 tolerated baseline rows, see §4.4 | ◐ `acsassert.GoTests` (`pkg/acsassert/go_tests.go:32-34,130-167`) and `verifyeval/go_test_evidence.go:12-27` refuse a `-run` that matched no test, but only inside predicates or evals |
| D3 ACS predicates | ❌ (TDD PASS = heading, `tdd.go:72`). An already-green predicate passes EGPS | ❌ | ◐ the source-text lint blocks grep-only predicates (`evalgate/sourcetext.go:24`), at enforce only. 26/957 packages import no `go/internal`/`go/cmd` and exec nothing (§4.3) | ✅ trivial bash graders HALT (`evalqualitycheck.go:119-131`); unsatisfiable lint. ❌ no proof that a Go predicate **can** be red | ◐ GoTests named-test check (as D2) |
| D4 Docs of record | n/a | n/a | n/a | n/a | ❌ `TestX` names, `path:line`, links, numbers: all 🤖 `skills/docs-review/SKILL.md:22-25,50-56,66,76-79`. ✅ only `guidance` `enforced_by` paths (`guidance/check.go`) and data-file rows (`datafiles_rows_test.go:139,146`) |
| D5 Plans / research | n/a | n/a | n/a | n/a | ❌ (as D4). ◐ the index matches its shards; a dossier with no shard passes. `skills/docs-write/SKILL.md:88-89` tells the author to run a link check that has no tool |
| D6 Skills / D7 personas | n/a | n/a | n/a | n/a | ◐ manifest entries exist; name = directory; rendered bodies equal. ❌ STE lint and links/citations (`stelint.go:47-50` excludes `skills/`, `agents/`) |
| D8 Data / D14 ratchets | n/a | n/a | ◐ data-file rows name their reader tests (`datafiles_rows_test.go:139`) | ✅ shrink-only ratchets (testaudit, sizeratchet, gateregistry) | ✅ named tests and paths exist (rows only) |
| D9 Generated | n/a | n/a | n/a | n/a | ✅ render-equals-file for signal-codes, research-index, darwin-set, CLAUDE/GEMINI, guidance, commands. ◐ `derived/derived.go:72-82` does not list AGENTS.md as an input of the CLAUDE.md render (*inference*: an AGENTS.md-only change skips the derived check); docs-only PRs skip WholeRepository rows (`docstests.go:108`) |
| D10 Inbox | n/a | n/a | n/a | n/a | ◐ dead paths only WARN (`cmd_inbox.go:332-350`); a landed claim needs an ancestor sha that touches the paths (`landedclaim.go:18-31`) |
| D11 Cycle artifacts | ❌ (TDD heading only) 🤖 "red first" in builder/tdd reports | ❌ | ✅ EGPS recomputed on the host and sealed to the tree (`evidence.go:34-81,146-170`; `phases/ship/audit.go:298-306`) | ◐ the ship path still needs the LLM `Verdict:` text (`phases/ship/audit.go:200-235`); exit_code=1 + narrative PASS → WARN, which ships unless `strict_audit` (`audit.go:40-42,53-63`) | ◐ build-report claims: only removal claims (`core/build_removal_check.go:18-46`) and the derived added-tests list are checked; the manifest gate is SHADOW (`manifest.go:51-57`) |
| D12 Console PRs / commits | n/a (inherits D2) | ❌ | — | — | ❌ no check of "N/N PASS" claims in commit bodies (only 4/1,442 commits since 2026-11-01 carry one: `git log --since=2026-11-01 --format=%B \| grep -cE '[0-9]+/[0-9]+ PASS'` → 4). Ship trusts attestation `tree_state_sha` only (`phases/ship/commitgate.go:85-92`); *inference*: a hand-written attestation.json with a matching tree passes |
| D13 Release | n/a | n/a | ✅ release.yml re-runs the suite on the tag | — | ◐ a hand-written CHANGELOG entry is never diffed against commits (`bridges.go:40`; consistency checks only `[target]`, `releaseconsistency.go:143-145`); preflight trusts the audit verdict text (`releasepreflight.go:432`) |

### What depends only on an LLM today (not static)

| "Authentic" property | Who claims it | Source |
|---|---|---|
| New test is red first | TDD engineer, builder report, `## RED Run Output` heading | `agents/evolve-tdd-engineer.md:98,134`; `skills/tdd/SKILL.md:27,35`; `phasecontract/contract.go:68` |
| Mutants killed | diff architecture reviewer (`go test -overlay` probes), code reviewer | `agents/evolve-diff-architecture-reviewer.md:57-69,120-123`; `agents/evolve-code-reviewer.md:68` |
| Wiring to the production entry point | auditor; operating policy "wiring proofs are mandatory" | `agents/evolve-auditor.md:87,146`; `CLAUDE.md` header |
| Doc citations (links, `path:line`, symbols, numbers, ids) are true | docs-review seat | `skills/docs-review/SKILL.md:22-25,50-56,66,76-79` |
| Release content is reviewed | docs-review PASS run must exist; its content is LLM | `releasepreflight/content_review.go:17,43` |
| Audit narrative verdict | auditor | `agents/evolve-auditor.md:10`; ship regex `phases/ship/audit.go:200-235` |

## 4. Measurements (read-only, 2026-11-27, HEAD 385a332d)

The scripts are in `measure/` beside this file (`cited.pl`, `pathline.pl`, `links.pl`). Each count below comes from a command and its output.

### 4.1 Backticked test names in docs that no Go declaration defines

- **Method:** `perl measure/cited.pl $(git ls-files '*.md')` collects every `Test*|Fuzz*|Benchmark*` token inside a backtick span: 21,136 citations.
- **Defined set:** 37,887 names from `func Test…`, `type Test…` and method declarations.
- **"Hard-missing" filter.** A name is hard-missing when all of these hold:
  - it is not defined exactly;
  - it is not a prefix of a defined name (≥8 characters, so `TestFoo_` run patterns pass);
  - it is longer than 8 characters;
  - it is not a placeholder (`TestFoo`, `TestX`, `TestC…`).
- **Output:** the per-row list is `measure/hardmissing.tsv`.

| Doc class | Citations | Hard-missing cites | Unique hard-missing names | Files |
|---|---|---|---|---|
| package notes `docs/architecture/packages` | 7,433 | 62 | 56 | 28 |
| architecture specs `docs/architecture/*` | 2,359 | 212 | 161 | 29 |
| ADRs | 387 | 25 | 24 | 15 |
| incidents | 1,125 | 16 | 15 | 10 |
| operations | 73 | 9 | 9 | 3 |
| conventions | 9 | 0 | 0 | 0 |
| plans | 1,619 | 483 | 424 | 35 |
| research | 264 | 32 | 32 | 17 |
| reports | 294 | 105 | 105 | 11 |
| explain | 488 | 19 | 18 | 8 |
| skills | 8 | 1 (placeholder `TestFooWorks`) | 1 | 1 |
| agents | 15 | 2 (`TestIsCanonicalTier_*`, `agents/evolve-tdd-engineer.md:264-265`, likely an example) | 2 | 1 |
| history (archive, expected) | 1,741 | 38 | 34 | 20 |

**Most serious subset.** These are package-note lines that say a behavior is "pinned by / proved by / covered by" a test that does not exist: **36 lines** (`measure/pinned_missing.txt`).

- **Example:** `docs/architecture/packages/cmd-evolve-cmdutil.md:19` says "Pinned by `TestNewPromptsLoader_HonorsEnvOverride`".
- **What the code holds:** the package has `TestNewPromptsLoader_RootsAtProjectRoot` and `TestNewPromptsLoader_TheEnvironmentNamesNoPromptDir` (`go/cmd/evolve/cmdutil/filterenv_promptsloader_test.go:55,69`). No `HonorsEnvOverride` exists.
- **Effect:** a documented guarantee points at a test that was renamed or removed.

Plans name tests that are still to be written, so plan misses are expected. Notes and specs are documents of record, so their misses are drift.

### 4.2 `path:line` citations whose file is absent or shorter than the line

`perl measure/pathline.pl` over all tracked `.md`: 1,460 citations.

| Class | Cites | File absent | Line beyond EOF |
|---|---|---|---|
| package notes | 7 | 1 (`go/acs/cycle1933/predicates_test.go:57` in `internal-cycleoutcome.md:57`) | 0 |
| architecture specs | 53 | 2 | 7 (e.g. `continuation-defect-ledger.md:94` → `go/internal/phases/audit/defect_ledger.go:267`) |
| ADRs | 14 | 0 | 1 (`adr/0039…:98` → `releasepreflight.go:588`) |
| incidents | 75 | 2 | 1 |
| research | 143 | 12 | 3 |
| plans | 130 | 0 | 2 |
| agents | 4 | 3 (examples such as `go/internal/core/x.go:42`) | 1 (`agents/evolve-auditor.md:160` → `defect_ledger.go:267`) |
| history | 745 | 19 | 18 |

Docs of record cite `path:line` rarely: 7 times in 379 package notes. Even so, about 1 in 5 of those citations in specs, incidents and research does not resolve. This count does not check whether a line that does exist still holds the cited content.

### 4.3 ACS predicate packages

| Measure | Value | Command |
|---|---|---|
| cycle packages | 957 | `ls -d go/acs/cycle* \| wc -l` |
| tagged `//go:build acs` | 957 / 957 | `head -3 $d*_test.go \| grep 'go:build acs'` loop |
| packages with no `t.Error/Fatal/Fail`, `acsassert.`, `require.`/`assert.` at all | 0 / 957 | grep loop |
| packages with a top-level `t.Skip` | 45 / 957 | grep `^\s*t\.Skip` loop |
| import `go/internal` or `go/cmd` | 666 | grep import loop |
| exec only (`exec.Command`, `SubprocessOutput`, `go test/run`) | 265 | same loop |
| **text only** (no production import, no exec) | **26** | same loop |
| testaudit baseline rows under `acs/` | 0 of 196 shard files | `git ls-files \| grep testaudit-baseline.json \| grep ^acs/` |

- **Where the predicates run.** EGPS runs only the current cycle package + `acs/regression/*` + `acs/redteam` (`acssuite/acssuite.go:307-323`). CI runs only `./acs/regression/...` (ci.yml:69). `FAST_PKGS` excludes `/acs/` (Makefile:59). golangci excludes `acs/` (`.golangci.yml:23`).
- **What follows** (*inference*, no other caller found by `git grep -- '-tags acs'`): after a cycle ships, its `acs/cycleN` package is never compiled or run again. **About 956 packages are dead regression weight.** They can rot, and they protect nothing after their own cycle.

### 4.4 testaudit baseline (tolerated findings in Go tests)

`git ls-files | grep 'testaudit-baseline.json$' | xargs cat | grep -o '"rule": "[a-z-]*"' | sort | uniq -c` gives:

| Rule | Tolerated rows |
|---|---|
| error-text-match | 1,430 |
| skip-hides-error | 122 |
| sleep-sync | 65 |
| single-file-source-pin | 33 |
| unverified-fake | 30 |
| mock-call-order | 30 |
| single-file-ast-pin | 19 |
| no-assertion | 4 |
| literal-field-count | 1 |
| asserts-own-setup | 1 |

The ratchet blocks a new row but leaves these 1,735 rows (196 shards) in place. `testaudit/fakes.json` lists all 5 fakes (git, tmux, gh, …) with `real_side: "none"`, so no fake is contract-tested against the real binary.

### 4.5 Relative markdown links that do not resolve

`perl measure/links.pl` resolves each link relative to its file, then retries from the repo root. Excluded:

- `docs/research-index/*` shards (302 links), which resolve only after concatenation into `docs/research-index.md`;
- `docs/private` (41).

| Class | Links | Broken |
|---|---|---|
| package notes | 1,962 | 3 (e.g. `internal-core.md:2285` `../conventions/hermetic-driver-tests.md` should be `../../conventions/…`; `internal-agentclass.md:3` links ADR-0156 by an old slug) |
| ADRs | 735 | 4 (links to untracked `.evolve/instincts/lessons/*`) |
| specs | 825 | ~5 |
| incidents | 334 | 6 |
| operations | 273 | 4 |
| skills | 193 | ~9 (some are placeholders such as `(path)`) |
| agents | 120 | 3 (links to `legacy/scripts/*`) |

The rate is low: about 1 in 300 links in docs of record is broken. No general tool checks links (only `cmd_docs_removal_design_amp_test.go:53` for two docs).

### 4.6 Other counts

- **Package notes.** 12 of 300 top-level `go/internal` packages have no `docs/architecture/packages/internal-<pkg>.md`. Command: an `ls` loop.
- **Commit bodies.** 1,442 commits on main since 2026-11-01. Trailers: `Source-PR:` 320, `Closes-Inbox:` 63, `Reviewed-by:` 21, `Proof:` 12.

## 5. Gaps ranked by risk and by cost

- **Risk** is the chance that a false "done" reaches main undetected.
- **Cost** is the work to add a static check.

| # | Gap | Classes | Risk | Cost | Static closure (sketch) |
|---|---|---|---|---|---|
| G1 | **No FAIL_TO_PASS.** TDD PASS = a heading (`tdd.go:72`). Nothing runs the new predicates or tests on the base SHA and requires red. An already-green predicate certifies nothing and still passes EGPS. | D2, D3, D11 | **High**: the root of "green but proves nothing" | Medium. EGPS already runs `go test -json` per package (`acssuite.go:104`), and `base_red.go` already re-runs on the base. Add a base run of `acs/cycleN` + added tests, and require each named predicate to be red there (allow-list for pure-refactor cycles). | `acssuite` base lane + verdict field `red_on_base` |
| G2 | **No revert sensitivity or mutation in any gate.** `MeasureRevertSensitivity` / `MeasureMutation` exist, but only ACS predicates call them. Mutation is an LLM reviewer probe. | D1, D2, D3 | High | Low to medium: the library and `GitRevertRunner` exist (`acs/cycle2074/predicates_test.go:70`). Wire them into the build floor in shadow, then enforce (K5 pattern). | build floor check + Signal Center reading |
| G3 | **Historical ACS packages never re-run.** 956 packages are excluded from every CI, lint and EGPS run after their cycle (§4.3). | D3 | Medium-high: regressions of earlier acceptance criteria go unseen; the packages also rot | Low to measure (a nightly `go test -tags acs ./acs/...` job); medium to triage, then promote or retire | nightly or weekly job + promote-to-regression verb |
| G4 | **Manifest gate is SHADOW.** Ship binds paths that no report declared (`manifest.go:51-57`); build-report claims are mostly unchecked | D11 | Medium-high | Low: config flip after a verified shadow record | `manifest_gate: enforce` |
| G5 | **Audit narrative still decides PASS vs WARN.** exit_code=1 + "PASS" → WARN ships (`ship/audit.go:40-63`); release preflight trusts verdict text (`releasepreflight.go:432`) | D11, D13 | Medium | Low: require the sealed EGPS verdict and the gate results, not text; set `strict_audit` | ship / preflight read `acs-verdict.json` |
| G6 | **Doc citations unchecked.** 36 package-note "pinned by" lines and ~260 names in notes/specs/ADRs/incidents cite tests that do not exist; ~20% of `path:line` cites in specs/research do not resolve; links are unchecked. Only the docs-review LLM claims to check these (`skills/docs-review/SKILL.md:22-25,50-56`). | D4, D5, D6, D7 | Medium: a false guarantee in a doc of record misleads later cycles | **Low**: the §4.1–4.5 scripts are close to a Go check. Add `evolve docs cite-check --changed` to the ste-lint job (added lines first, then ratchet the backlog). | stelint-like verb on added lines |
| G7 | **Ship trusts attestation `tree_state_sha` only.** `checks_passed` and the review run are not re-verified at ship; `--bypass-commit-gate` exists (`ship/commitgate.go:45-98`). *Inference:* a hand-made attestation with the right tree passes. | D12 | Medium | Low: sign or bind the attestation to the commit-gate run record (review_runs already bind to the tree) and re-verify `checks_passed` | ship verifies the run record |
| G8 | **Entry-point wiring is a coverage proxy.** apicover (>0%) and cover-changed (100%) pass on unit tests alone; nothing checks that a new exported func or verb has a production caller | D1 | Medium | Medium: a call-graph "reachable from `cmd/evolve` main" check (the `codeindex` / gotypes adapter exists) for new exports | reachability check on added exports |
| G9 | **Gates that are stage-gated or advisory.** evalgate blocks only at `enforce` (`reviewer.go:56-57`); topngate drift advisory; flakyshape advisory; docsfloor WARN; inbox dead paths WARN; coverage <85% and apicover outside the enforce list are warnings (go.yml:93-123) | D3, D4, D10, D11 | Medium (depends on stage config: local policy has 8 `enforce` / 4 `shadow` stages) | Low per gate: flip after shadow evidence | K5 auto-flip on a verified record |
| G10 | **Uneven coverage by path class.** `skills/` and `agents/` get no STE lint (`stelint.go:47-50`); `acs/` gets no golangci and no commit-gate tests (`.golangci.yml:23`, `lanes.go:203`); tests get no test-specific linters (`.golangci.yml:29-34`); docs-only PRs skip WholeRepository doc tests (`docstests.go:108`) and miss tests that build paths with `filepath.Join` (*inference*); AGENTS.md is not an input of the derived CLAUDE.md check (`derived.go:72-82`, *inference*) | D2, D3, D6, D7, D9 | Low-medium | Low: extend scopes and enable `thelper`/`tparallel`/`usetesting` | config changes |
| G11 | **1,735 tolerated testaudit rows**, including 4 no-assertion and 122 skip-hides-error (§4.4); all 5 fakes have no real-side contract (`fakes.json`) | D2 | Low-medium (legacy) | Medium: burn-down campaign; fakecontract suites | ratchet shrink plan |
| G12 | **CHANGELOG and commit-body claims unchecked.** A hand-written CHANGELOG entry skips generation (`bridges.go:40`); no parser for "N/N PASS" in commit bodies | D12, D13 | Low | Low | diff the entry against `git log`; reject test counts with no gate record |

### Order

1. **Do first** (high risk, low or medium cost): G1, G2 (wire the existing library), G4, G5, G6.
2. **Then:** G7, G3, G9.
3. **Later:** G8, G10, G11, G12.

## 6. Limits of this inventory

- The §4.1 filter keeps some false positives and misses some cases. A name used in a doc as a *proposed* test counts as missing. A deleted test whose prefix matches a live test counts as present.
- §4.2 checks that the file exists and the line count. It does not check the content of the line.
- §4.3 "text only" is a heuristic on imports and exec calls. A text-only package can be a legitimate document predicate.
- Stage settings (`enforce`/`shadow`) come from the local untracked `.evolve/policy.json`. They can differ on other hosts.
- I did not read the `.evolve/runs/*` cycle artifacts, so I made no measurement of how often build reports claim red-first.
