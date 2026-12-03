# Plan: the pipeline is the only controller, and each LLM agent runs in an isolated cell

- **Status:** partly built, 2026-11-21 (28 of 34 components on main, 1 partial, 1 in review, 4 not started). Earlier status: proposed, 2026-10-25. The operator approved §1 to §11 on 2026-10-25. The components are built or merged as §6.1 shows.
- **Design:** [llm-isolation](../architecture/llm-isolation.md). **Decisions:** [ADR-0154](../architecture/adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md), for §11 [ADR-0155](../architecture/adr/0155-the-loop-heals-itself-inside-its-boundaries-an-agent-proposes-and-the-pipeline-disposes.md), and for §12 [ADR-0156](../architecture/adr/0156-the-cli-is-the-service-interface-and-the-pipeline-reads-no-ambient-control-flags.md). **CLI contract:** [cli-contract](../architecture/cli-contract.md). **Research:** [llm-isolation-2026-10](../research/llm-isolation-2026-10.md).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Verification](#8-verification)
9. [Risks](#9-risks)
10. [Open questions](#10-open-questions)
11. [Part II: self-healing within boundaries](#11-part-ii-self-healing-within-boundaries)
12. [Part III: the CLI service contract and no ambient control flags](#12-part-iii-the-cli-service-contract-and-no-ambient-control-flags)

## 1. Request

The operator, 2026-10-25:

> "the pipeline evo loop itself should the center of invoking all LLM cli by design... evo loop itself control all the interactions... There is no dependency between a LLM to control over another LLM directly."

> "the agent should be isolated and let the pipeline to handle the flow and communication. Isolation is the key... start with the full docs writing first."

> "Make sure everything is well documented and explained."

Later on the same day, the operator set the limit of read isolation:

> "phase agent can read the output / deliverables from previous phases and also when retry and failed recover cycle, those suggestions and improvement recommendations should be accessible when needed (not necessary to be loaded at the beginning)."

The request has three parts. They are an architecture review, a refactor that removes each LLM dependency with no break of the pipeline structure, and the full documents first. This plan covers the refactor. The research holds the review. The operator also wants the rule because it keeps the system clear of one vendor's agent that drives another vendor's agent.

## 2. Facts

The research ids are in [llm-isolation-2026-10](../research/llm-isolation-2026-10.md). F1.1 to F1.11 are the gaps G1 to G11.

| Fact | Research id |
|---|---|
| The phase order, the state machine and the typed phase contracts already obey the rule. | F1.0 |
| Each LLM child gets the full environment of the launcher, and a test pins this. | F1.1 |
| Seven launch paths start an LLM binary outside the bridge launch path. | F1.2 |
| A phase pane has no depth marker, so the refusals of nested dispatch do not fire. | F1.3 |
| An agent can read the raw logs of other agents and the runs of other cycles. | F1.4 |
| The Claude floor and about 15 flow defaults are Go constants. | F1.5 |
| The kernel guards exist only as Claude Code hooks. | F1.6 |
| Five flow-steering outputs are parsed from stdout spans or prose headers. | F1.7 |
| Output parsers and collectors are Go switches on the family name. | F1.8 |
| The instruction files are written for Claude Code, and `GEMINI.md` is stale. | F1.9 |
| The console runs builds and reviews as in-process Claude Code subagents. | F1.10 |
| No test proves that another family can fill a seat. | F1.11 |
| A strict action environment and a pure shell clear the inherited environment by default. | P2.1 |
| Vendors and OWASP advise least privilege and a sandbox for each coding agent. | P2.2 |
| An orchestrator that alone routes work and messages is the common multi-agent shape. | P2.3 |
| `sandbox-exec` and `bwrap` can deny the exec of named binaries and reads of paths. | P2.4 |
| The vendors each offer schema-checked structured output. | P2.5 |
| `AGENTS.md` is a cross-vendor instruction file. | P2.6 |

## 3. Goals and non-goals

Goals:

1. **G-A One controller.** The pipeline is the only launcher, router and carrier of messages.
2. **G-B Isolated cells.** Each agent runs in a cell with a hermetic environment, limited reads and no LLM exec.
3. **G-B2 Knowledge on demand.** A phase reads the deliverables of earlier phases. A retry reads the lessons of its lineage when it needs them.
4. **G-C Family-neutral flow.** No family name in flow logic. Floors and defaults are routing data.
5. **G-D Proven substitution.** A test runs a full cycle with each family as the only route.
6. **G-E Visible state.** Each invariant shows its stage and its violations in the Signal Center.

Non-goals:

- A change to the phase order, the transitions, the phase contracts or the gates.
- A change of today's routing values. The Claude floor stays, as data.
- A container runtime for each cell. Approach C is out of scope (§4).
- A new transport for ADR-0129 messages. The cycle broker already carries them through the pipeline.

## 4. Candidate designs

Five designs. C1 is a gate: a design that fails it is out, whatever its score. The other criteria have a weight. Each score is 1 (poor) to 5 (strong). The maximum total is 70.

| Criterion | Weight | Why it matters |
|---|---|---|
| C1 Obeys the rule: no LLM controls another LLM | gate | The operator's rule. |
| C2 Closes the gaps G1 to G11 | 3 | The audit found 11 gaps. A design that leaves some open is not done. |
| C3 Strength of the isolation | 2 | A prompt injection must not cross a cell. |
| C4 Keeps the phase order, the contracts and the gates | 3 | The operator asked for no break of the pipeline structure. |
| C5 Delivery risk and size | 2 | Each component lands in one PR, at a boundary, with the floor green. |
| C6 Runs on the macOS host of the loop | 2 | The loop runs on macOS today, with `sandbox-exec` (F1.4, P2.4). |
| C7 One rule for every family | 2 | A guarantee that holds only for one vendor is not neutral. |

The designs:

- **A. Harden in place.** An allowlisted environment, one launch API and OS sandbox denies. An artifact index with read grants, a floor in data, typed flow files and a substitution matrix.
- **B. Out-of-process phase workers.** Each phase runs as a subprocess over `pkg/phaseproto` (`ServeStdio` at `go/pkg/phaseproto/serve.go:16`, `SubprocessRunner` at `go/pkg/phaseproto/subprocess_runner.go:24`). The cell gets an input envelope and returns an output envelope.
- **C. A container for each cell.** `bwrap` on Linux or a container runtime. Each cell has its own file system view and network.
- **D. A privileged controller LLM.** One LLM directs the other agents and carries their messages.
- **E. Vendor-native sandboxes only.** Each CLI turns on its own sandbox and hooks. The pipeline adds nothing.

| Design | C1 | C2 ×3 | C3 ×2 | C4 ×3 | C5 ×2 | C6 ×2 | C7 ×2 | Total |
|---|---|---|---|---|---|---|---|---|
| A Harden in place | pass | 5 | 3 | 5 | 4 | 5 | 5 | **64** |
| B Phase workers over `phaseproto` | pass | 5 | 4 | 4 | 2 | 5 | 5 | 59 |
| C Container for each cell | pass | 3 | 5 | 4 | 1 | 2 | 5 | 47 |
| E Vendor-native sandboxes only | pass | 2 | 3 | 5 | 4 | 4 | 1 | 45 |
| D Privileged controller LLM | **fail** | 1 | 1 | 3 | 3 | 5 | 1 | 32 (out) |

The reasons for each score:

- **A** closes all 11 gaps with code that exists: `ipcenv.Scrub` (`go/internal/ipcenv/scrub.go:10`), the SBPL and `bwrap` generators, `cliroute`, `phasecontract` and `fakeclitest`. Its isolation is as strong as the OS sandbox, so C3 is 3. Each component is one PR.
- **B** gives a stronger seam, because a cell sees only its envelope. It moves every phase to a new runner at once, so C4 is 4 and C5 is 2. A is a step on the path to B: the artifact index of A becomes the envelope of B.
- **C** gives the strongest cell. Apple's `container` tool runs Linux containers in lightweight VMs, but only on macOS 26 with Apple Silicon (P2.4). The CLIs then run as Linux builds, with no Keychain login and no host tmux pane, so C6 is 2. It does not close the floor, the parsers, the typed outputs or the instruction files, so C2 is 3.
- **E** costs least. agy and codex panes get no hooks today (F1.6), and ollama has no sandbox of its own. Each vendor has a different rule, so C7 is 1.
- **D** fails the gate. It puts one LLM over the others, which is the dependency that the operator forbids.

**Why A wins.** A has the highest total. It is the only design that closes all gaps with no change to the phase structure. B stays the next step. When A is at `enforce`, the artifact index and the declared artifacts are the envelope that B needs.

**What changes our mind:** a supported host where the OS sandbox cannot deny reads or exec. On that host, B or C becomes the cell.

## 5. Decisions

| Id | Decision | Because (research id) |
|---|---|---|
| D1 | Choose design A. Keep B as the next step after A reaches `enforce`. | §4, F1.0 |
| D2 | Build the substitution matrix first. Each open gap is an expected failure row. | F1.11 |
| D3 | A child environment is an allowlist plus the manifest `env_passthrough` and `default_env`. | F1.1, P2.1 |
| D4 | One bridge launch API starts each LLM binary. An AST guard pins it. | F1.2 |
| D5 | Each phase pane carries a depth marker. The sandbox denies the exec of LLM binaries. | F1.3, P2.4 |
| D6 | The pipeline writes an index of readable artifacts (`inputs/index.json`): earlier deliverables and the item lineage. The sandbox grants exactly those paths. | F1.4, P2.3, operator refinement §1 |
| D6b | The agent opens an indexed artifact only when it needs it. Nothing is preloaded into the prompt. | operator refinement §1 |
| D7 | The family floor moves into `cli_routing.floors`, with today's Claude floor as its value. | F1.5 |
| D8 | The OS sandbox, the fence and the gates hold each guarantee. Hooks are defence in depth. | F1.6, P2.2 |
| D9 | Each flow-steering output is a declared JSON file that a `phasecontract` schema checks. | F1.7, P2.5 |
| D10 | Parsers, collectors and transcripts are manifest capabilities. Go keeps one parser for each format. | F1.8 |
| D11 | One neutral source renders the instruction file of each CLI. | F1.9, P2.6 |
| D12 | The console runs builds and reviews through `evolve agent run`. | F1.10 |
| D13 | Each invariant starts at `shadow` and emits `ISOLATION_I<n>_VIOLATION` through the Signal Center. | ADR-0153 pattern |

## 6. Components

Each component is one PR, with a red test first. The spec section is the acceptance source. Each component adds its guard rows to the X1 matrix.

| Id | Component | Closes | Invariants | Red test first | Depends on | Stage when it lands |
|---|---|---|---|---|---|---|
| X1 | Substitution harness | G11 | I-9 | The matrix row "agy is the only route" fails on the `cli:"claude"` pin. | none | `shadow`: open rows are expected failures |
| X2 | Hermetic driver environment | G1 | I-2 | `CLAUDECODE=1` on the parent reaches the child. | X1 | `shadow` one wave, then `enforce` |
| X3 | Single launcher | G2 | I-1 | The AST guard lists the launch paths outside the bridge launch API: 3 outside `internal/bridge`, and the others inside it. | X2 | `enforce` (a static guard) |
| X4 | No nested agency | G3 | I-3 | A phase pane runs `claude --version` with exit 0. | X2 | `shadow`, then `enforce` |
| X5 | Artifact index and read isolation | G4 | I-4, I-5 | A retry opens its predecessor's retrospective, and cannot open an unrelated cycle's report. Today both reads pass. | X1, X4 | `shadow` (log denials), then `enforce` |
| X6 | Floors and defaults as routing data | G5 | I-6 | A grep guard finds `claude-tmux` in flow code. | X1 | `enforce` with the same values |
| X7 | CLI-neutral guarantees | G6 | I-7 | An agy pane writes to a protected path with exit 0. | X4, X5 | `enforce` |
| X8 | Typed flow outputs | G7 | I-8 | The advisor parse accepts a JSON span in prose. | X1, X5 | `legacy` fallback, then `enforce` |
| X9 | Manifest parsers and collectors | G8 | I-6 | A new family manifest with no Go switch has no usage parser. | X3, X6 | `enforce` |
| X10 | Neutral instruction source | G9 | I-6, I-7 | A generated `GEMINI.md` differs from the checked-in file. | X1 | `enforce` (a generator check) |
| X11 | Console through the bridge | G10 | I-1, I-9 | A console review runs with no bridge launch record. | X3, X6, X10 | `enforce` for the console briefs |

### 6.1 Component state

The state on 2026-10-27. Each component re-reads this table before it starts.

| Id | State | PR | Note |
|---|---|---|---|
| X1 | merged | #1121 | The matrix is `isolation.Rows` (`go/internal/isolation/matrix.go`). Rows M1 and N9 are green, and each other row is an expected failure with its owner. |
| X2 | merged, stage `enforce` | #1122, #1159 | The stage key is `isolation.i2.stage`. PR #1159 set it to `enforce` on 2026-10-26. X2 closed review finding H2 in the bridge with the explicit list `pipelineEnvMarkers`. X18b moved that list into `ipcenv`. |
| X1b | merged | #1128 | Follow-up of X1: a fake `tmux` (`go/internal/faketmux`), so the rows M2 to M4 run a full cycle and are green. |
| X6 | merged | #1123 | `cli_routing.floors` holds the Claude floor, and its compiled default is `go/internal/policy/routing_defaults.json`. The flow seat defaults are routing data. |
| X6b | built | none | Item `isolation-floor-profiles-allowed-clis-as-routing-data`. The six floor profiles hold no `allowed_clis`. An agy-only table refuses only the router (§6.2). |
| X3 | merged | #1127 | One launch API (`bridge.LaunchLLM`, `launchPane`, `newRecipeDriver`) starts each LLM binary. The guard `TestOnlyTheBridgeStartsAnLLMBinary` found 9 spawns on 7 paths before the change and 0 after it. Row N2 is green. The probe purpose keeps its bypass grant until item `isolation-probe-bypass-plan-mode-proof` proves a plan-mode control capture. |
| X18a | merged | #1129 | `policy.Parse` refuses an unknown key at any level and names its path. The spec §27 has the design and the rollout step. |
| X7 | merged, stage `shadow` | #1135 | The sandbox denies each write of a protected path of `guards.ProtectedSurfaceManifest` for each family (policy `isolation.i7.stage`). `guard phase` allows an in-cell `Agent` or `Task` and denies an out-of-cell phase persona. Rows N10 and N11 are green. The spec §9.1 has the map of each hook to its CLI-neutral layer. |
| X4 | merged | #1126 | A phase cell carries the depth and phase markers, and the sandbox denies the exec of an LLM binary. The dispatch credential of I-3 merged in #1132: the dispatch verbs need a credential that no cell can read. The item `isolation-no-nested-agency` stays open: at stage `shadow`, an exec deny report does not emit `ISOLATION_I3_VIOLATION` yet. |
| X5 | merged, stage `shadow` | #1133 | Each phase cell reads `inputs/index.json` with exact read grants (policy `isolation.i5.stage`). |
| X8 | merged | #1131 | Each flow decision is a declared JSON file that a `phasecontract` schema checks. |
| X10 | merged | #1136 | `AGENTS.md` is the one source. `evolve skills generate` renders its digest into `CLAUDE.md` and `GEMINI.md`, and the four review-fleet personas into `.claude/agents`. |
| X17a | merged | #1125 | `evolve loop status` with any extra word never starts a loop. |
| X17e | merged | #1130 | Each `evolve` verb has an agent class (docs). |
| X17e (code) | built, stage `shadow` | `feat/x17e-agent-classes` | `go/internal/agentclass` is the one class table. One gate checks the dispatch credential for each verb that is not class A. `evolve agent capabilities` prints the table. The bridge points each phase cell to the verb. Item `isolation-dispatch-request-channel` built the request channel and its signals for the kind `dispatch`. The other kinds wait for item `cli-agent-tool-surface`, so that item stays open. |
| X9 | built | #1174 | The manifest fields `parsers`, `collectors`, `transcript`, `capabilities`, `context_window` and `home_reads` pick one Go implementation for each format id (spec §11.1). Row N14 is green. Row M5 moves to X19c. Item `isolation-x9b-route-and-model-tables-from-manifests` owns the `llmroute` and `modelquery` tables. |
| X18b | built | #1175 | `ipcenv.Markers()` is the one marker list, and the bridge reads its cell part. A cycle gets only a marker or a control not yet moved. The guard `TestNoControlFlagReadOutsideTheMarkerList` fails on any other `EVOLVE_*` or `BRIDGE_*` read. Row N1 also covers `EVOLVE_SANDBOX` and `EVOLVE_BYPASS_SHIP_GATE`. |
| X18e | built | #1177 | Deleted names: `EVOLVE_REFLECTION_JOURNAL`, `EVOLVE_RESUME`, `EVOLVE_RESUME_MODE`, `EVOLVE_SANDBOX_FALLBACK_ON_EPERM` and `EVOLVE_RELEASE_STRICT_PASS`, with 5 registry rows. The test seams `EVOLVE_PROFILES_DIR_OVERRIDE`, `EVOLVE_ADAPTERS_DIR_OVERRIDE`, `EVOLVE_LEDGER_OVERRIDE`, `EVOLVE_PROMPTS_DIR`, `BRIDGE_TESTING`, `BRIDGE_<X>_BINARY`, `CG_TEST_INSTALL` and `CG_TEST_FORCE_MISSING` have no production read. Tests set `bridge.Deps.Binaries`, the `commitgate.Options` fields, or the real project roots. |
| X17b | built | #1178 | With `--json`, each core verb of [cli-contract.md](../architecture/cli-contract.md) §5 prints one envelope on each exit and exits with a code of the one exit table. Each core verb takes `--project-root`. `TestCLIContract_DocMatchesTheRegistry` and the integration table test guard both. |
| X17c | built, stage `shadow` | #1180 | The inbox curation verbs and the `cli-routing` writers queue during a wave (policy `isolation.i15.stage`). The boundary step `queue-apply` applies the queue after `sync-main`. `gc` takes a lease and skips the process sweeps while a run is live. |
| X11 | built | #1182 | `evolve agent run` writes a launch record for each run, and `commit-gate run --reviewers run:<label>` attests a review from it. `console-builder` is the build seat in a linked worktree, and `docs-review` is a profile. The spec is [agent-run.md](../architecture/agent-run.md) §7 and §8. |
| X12 | built, stage `shadow` | branch `feat/selfheal-x12` | `go/internal/selfheal` turns signals, cycle state, CI runs and usage readings into records under `.evolve/incidents/`. The verb is `evolve selfheal incidents`. A pass over the data of 2026-10-27 opened 8 records. They include the repair loop of cycle 2035 (T0), the ten claims of cycles 1983 to 2035 and the CI hang of run 40265789886. Spec §18.5. |
| X13 | built, stage `shadow` | branch `feat/selfheal-x13` | The seat `selfheal-orchestrator` reads the evidence index of an open incident and writes `diagnosis.json`. `phasecontract.ParseDiagnosis` refuses an action outside the closed catalog and an evidence id outside the index. The verb `evolve selfheal propose` records one proposal for each incident under `.evolve/incidents/proposals/`. Spec §18.6. |
| X15 | built, the classifier at `enforce` | this PR | `go/internal/gateclass` names the tiers T0, T1 and T2 and flags the seven patterns of spec §20.3. The build floor fails a flagged build, and ship refuses a flagged cycle diff with `GATE_WEAKENED` and `HEALING_I10_VIOLATION`. A diff that adds `t.Skip` to a guard test outside the protected list shipped before; it is refused now. `cliroute.Decision.IndependentOf` is the T1 judge rule that X16 calls. Spec §20.4. |
| X17d | built | #1190 | `inbox claim`, `dossier show`, `cycle resume`, `wave stop` and `quality show` are core verbs with the envelope, the exit table and `--project-root`. `quality show` publishes nothing. The dispatch gate refuses `cycle resume` in a cell. |
| X18c | built | #1187 | The class (b) knobs read `.evolve/policy.json` keys or CLI parameters, and no code reads their former names. A former name that is set prints one `[policy] WARN`; the plan shadow wave became this WARN. `ipcenv.UnmovedControls()` went from 29 to 10 names. |
| X18d | built | this PR | Each class (c) bypass is an audited parameter (`--sandbox-off`, `ship --auto-confirm`, `bridge launch --human-input`), a policy key (`sandbox.mode`, `bridge.allow_*`) or removed. The package `adapters/runner` had no production caller, and the batch PR deleted it. Each audited use writes one `control_bypass` ledger entry and one `CONTROL_BYPASS_USED` signal. `ipcenv.UnmovedControls()` went from 10 names to none, and X18d deleted it. |
| X14 | built, stage `shadow` | #1211 | `selfheal.Validator` checks each proposal against the closed catalog, the pending inbox ids, the installed CLI families, the loop landings, the files and the tier. It applies the T1 and T2 budgets of each window, the breaker of each class with its half-open state, and converge-or-escalate. The policy block is `healing.validator`. Each refusal emits `HEALING_PROPOSAL_REFUSED` with its precondition. In `shadow` the verb records the decisions in `.evolve/incidents/decisions.jsonl` and applies nothing. Spec §19.2. |
| X4 (request channel) | built, stage `shadow` | #1222 | A phase agent writes `requests/dispatch-<n>.json`. At the end of the phase, `agentrequest.Channel` checks the schema, the role, the cycle cap, the depth cap and the inputs (policy `isolation.dispatch_requests`). The seat `selfheal-orchestrator` judges the request, and the catalog action `dispatch-phase-agent` disposes. At `enforce` the pipeline runs the role through `evolve agent run`, and the record under `.evolve/lineage/requests/` goes into the index of the requester. The manifests `claude-p` and `claude-tmux` declare `inprocess_subagents`. Spec §7.2.1. |
| X19a | built | #1219 | Item `cli-neutral-task-assignment-and-guard`. `PhaseRequest` carries the neutral `TaskAssignment` and an opaque `llmroute.Binding`, with no CLI field. The advisor plan has no `cli` field. `TestNoCLISpecificsAboveTheDriver` went from 10 allowlisted sites to 5 (spec §28). |
| X16, X19b, X19c | not started | none | |

### 6.2 The X6 follow-up (X6b)

X6 moves the Claude floor into routing data, but 7 tracked profiles keep their own pin in `allowed_clis`:

| Profile | `allowed_clis` |
|---|---|
| `auditor`, `adversarial-review`, `tdd-engineer`, `spec-verifier`, `spec-verify`, `code-reviewer` | `["claude"]` |
| `router` | `["agy-claude", "claude"]` |

A policy that routes every seat to `agy` and sets `floors` to `{}` still cannot compile, because these profiles refuse the family. So the matrix rows M2 to M5 stay red after X6. X6b (item `isolation-floor-profiles-allowed-clis-as-routing-data`, filed by #1123) drops the six floor ceilings and clamps each floor agent to the floor family at read time ([design](../architecture/llm-isolation-x6b-floor-profiles-2026-11.md)). The `router` ceiling stays until the operator answers Q1 of that design. It depends on X6.

The operator refinement of 2026-10-25 (the lineage index) is in D6 and D6b, in the spec §8 and in ADR-0154 rules 10 to 15. No change is needed for it.

## 7. Order

1. **X1** first. The matrix shows each gap as a red row. Each later PR turns its rows green, so progress is measured, not claimed.
2. **X2**, then **X3**. The single launch API uses the hermetic environment, so X2 comes first.
3. **X4** next. It needs the X2 environment to carry the depth marker.
4. **X5** and **X6** in parallel. They touch different packages (`sandbox`, `cliroute`).
5. **X7** after X4 and X5, because it adds write rules to the same sandbox profile.
6. **X8** after X5, because the typed outputs are files in the declared artifact set.
7. **X9** after X3 and X6, because the manifest is the single source of each capability.
8. **X10**, then **X11**. The console seat needs the neutral reviewer profiles.

The order puts the proof first and the visible changes to the agents last. One live wave runs after X2 to X4 land, before X5 starts.

## 8. Verification

| Goal | Measure | Before (2026-10-25) | After |
|---|---|---|---|
| G-A One controller | spawns of an LLM binary outside the bridge launch API (AST guard) | 7 paths (F1.2) | 0 |
| G-B Isolated cells | sandbox-contract rows for exec, network and cross-cycle reads | 0 rows (F1.11) | each row green |
| G-B Isolated cells | env-leak test: a parent variable reaches a seat | yes (F1.1) | no |
| G-B2 Knowledge on demand | a retry opens its predecessor's retrospective; an unrelated cycle's report is denied | both open (F1.4) | the first opens, the second is denied |
| G-C Family-neutral flow | family names in flow logic (grep guard) | about 15 sites (F1.5) | 0 outside routing data and manifests |
| G-D Proven substitution | matrix rows: a full scout-to-ship cycle with one family as the only route | 0 of 5 (F1.11) | 5 of 5; the ollama row covers only the seats that its capabilities allow |
| G-E Visible state | invariants with a guard test and a signal code | 0 of 9 | 9 of 9 |

Each component also runs the TDD floor, measured 100% coverage on changed functions, an independent review, the whole-tree guard packages and the composed full floor. The live check: one real wave after X2 to X4, read through `evolve signals tail`. The ship rate PQ1 must stay inside its interval, with no new system-fail codes.

## 9. Risks

| Risk | Control |
|---|---|
| An allowlist drops a variable that a CLI needs (for example, a keychain or proxy variable). | X2 starts in `shadow`: it logs each dropped name for one wave. The manifest `env_passthrough` adds the needed names. |
| A sandbox deny stops a legal phase action. | Each deny rule starts in `shadow` with a logged denial. A rule goes to `enforce` after a clean wave. |
| The index misses a file that a persona or a retry needs. | The phase contract declares the inputs, and the lineage rule is data. In `shadow`, each denied read is a signal, so a missed lesson shows up before `enforce`. |
| A wrong lineage link lets a retry read an unrelated cycle. | The lineage comes only from pipeline records (`lane-scope.json` todo ids and the continuation chain), never from agent text. A test pins an unrelated cycle as denied. |
| The floor move changes a routing value. | X6 asserts that `evolve cli-routing explain` prints the same chain for each agent before and after. |
| The typed output change breaks the advisor during a wave. | X8 keeps the stdout parser as `legacy` for one wave, and emits a signal on each fallback. |
| The work spans many waves and the plan goes stale. | Each component re-reads the spec and re-verifies its file:line citations before it starts. |

## 10. Open questions

1. Q1. Which `$HOME` paths are secret? The spec gives a starting list. The operator confirms it at X5.
2. Q2. Does agy honour an allowlisted environment with its keychain login? X2 `shadow` answers it.
3. Q3. Does the console seat move to another family by default, or stay Claude with the option? X11 keeps Claude and adds the option.
4. Q4. When does design B start? This plan proposes the first wave after X8 reaches `enforce`.

## 11. Part II: self-healing within boundaries

### 11.1 Request

The operator set the north star on 2026-10-25:

> "build the pipeline that auto agile loop which is driven by LLM agents, the pipeline defines the clear and clean boundary to make each agent and do it works within the given scope without gaming the system. Even error or accident happened, the loop itself can detect the issue and fix the pipeline issues with orchestrator agent analysis and actions to trigger phase agents to fix."

The research is in [§5 of the dossier](../research/llm-isolation-2026-10.md#5-self-healing-within-boundaries). The design is [Part II of the spec](../architecture/llm-isolation.md#17-self-healing-within-boundaries).

### 11.2 Candidate designs

The criteria are C1 to C7 of §4, with C2 read as "closes the self-healing goals": detect, diagnose, repair, verify, with no gaming. The maximum total is 70.

| Design | C1 | C2 ×3 | C3 ×2 | C4 ×3 | C5 ×2 | C6 ×2 | C7 ×2 | Total |
|---|---|---|---|---|---|---|---|---|
| H1 Agent proposes from a closed catalog, Go disposes | pass | 5 | 4 | 5 | 3 | 5 | 5 | **64** |
| H2 Deterministic playbooks only, no LLM diagnosis | pass | 2 | 5 | 5 | 4 | 5 | 5 | 59 |
| H3 The console repairs each pipeline defect (today) | pass | 2 | 5 | 5 | 5 | 5 | 1 | 53 |
| H4 An orchestrator agent with dispatch tools | **fail** | 4 | 1 | 3 | 3 | 5 | 3 | 45 (out) |

- **H1** reuses the advisor clamp and the `failure-decision.json` enums (F3.1, F3.2). Its isolation is 4 because the agent proposes and cannot act. The delivery is five components, so C5 is 3.
- **H2** cannot diagnose a new failure class, so C2 is 2. It is the fallback: the detector and the catalog of H1 work with no agent, and a `low` diagnosis escalates.
- **H3** is safe and slow. Each repair waits for a person, and only a Claude Code session can hold the seat today (F1.10), so C7 is 1.
- **H4** fails the gate. It is an LLM that controls LLMs.

**Why H1 wins.** It is the only design that meets the north star and keeps ADR-0154. **What changes our mind:** a false-diagnosis rate above 30% in `shadow` for two windows. Then T1 stays with H3 and H2.

### 11.3 Decisions

| Id | Decision | Because |
|---|---|---|
| D14 | The orchestrator agent writes `diagnosis.json`. It has no dispatch tool. | F3.2, P3.4, ADR-0154 I-1, I-3 |
| D15 | The action catalog is closed Go with preconditions, tier limits and budgets. It extends the `failure-decision.json` enums. | F3.1, P3.2 |
| D16 | The constitution is T0. Only the operator changes it. A diff classifier flags a weaker gate. | F3.3, F3.5, P3.3 |
| D17 | Checks freeze at handoff. A T1 judge is from another family. No index is an agent target. | F3.6, P3.3, ADR-0153 rule 8 |
| D18 | Budgets for each window, breakers for each incident class, and escalation after two failed repairs. | P3.2, ADR-0126 |
| D19 | An incident closes on four conditions: a green reproduction, a clear signal, no index regression, a retrospective. | P3.5, ADR-0151, ADR-0153 |
| D20 | Self-healing starts at `shadow`. Each tier flips on measured evidence and an operator change. | F3.5, P3.5 |

### 11.4 Invariants

| Id | Invariant | Guard | Signal |
|---|---|---|---|
| I-10 | Constitution: no agent changes a kernel surface or weakens a gate. | the gate classifier and the ADR-0064 P2 check | `HEALING_I10_VIOLATION` |
| I-11 | No agent writes its own oracle. | the TDD digest; a T1 judge from another family | `HEALING_I11_VIOLATION` |
| I-12 | The orchestrator agent proposes; the pipeline disposes. | the catalog validator; no dispatch without an accepted proposal | `HEALING_I12_VIOLATION` |
| I-13 | Bounded autonomy. | budgets, breakers, converge-or-escalate | `HEALING_I13_VIOLATION` |
| I-14 | An incident closes only with evidence. | the four close conditions | `HEALING_I14_VIOLATION` |

### 11.5 Components

| Id | Component | Invariants | Red test first | Depends on | Stage when it lands |
|---|---|---|---|---|---|
| X12 | Incident detector and incident records | I-14 | A red `main` and a `QUALITY_PQ1_BREACH` open no incident record. | X1, X5 | `shadow` |
| X13 | Orchestrator-agent profile, evidence index, diagnosis schema | I-12 | A diagnosis with an action outside the catalog passes the parse. | X5, X8, X12 | `shadow` |
| X14 | Action catalog, validator, budgets and breakers in Go | I-12, I-13 | A fourth T1 repair in one window runs. | X12, X13 | `shadow` |
| X15 | Surface tiers and the gate classifier | I-10, I-11 | A cycle diff that adds `t.Skip` to a guard test ships. | X5 | `enforce` for the classifier |
| X16 | Repair-cycle path: the loop builds T1 repairs, and T0 goes to the operator | I-11, I-14 | A T0 `pipeline-repair` item reaches a loop lane. | X14, X15 | `shadow`, then `enforce` for each tier |

### 11.6 Order

X12 to X16 start after X1 to X5, because isolation comes first. X13 also needs X8, because the diagnosis is a typed flow output. The orchestrator agent must run in a cell with an index before it reads any evidence. The order is X12, then X13 and X15 in parallel, then X14, then X16.

### 11.7 Verification

| Goal | Measure | Before (2026-10-25) | After |
|---|---|---|---|
| Detection | incidents that the detector opens for a red `main`, a breach or a stall | no incident record | one record for each |
| No gaming | classifier cases for each weakening pattern of the spec §20.3 | 0 | 7 of 7 |
| Bounded | a repair past a budget or an open breaker | not measured | 0 |
| Repair quality | repair success rate and false-diagnosis rate, as Wilson intervals | no data | recorded in `shadow` |
| Time to green | OQ4 (ADR-0153) | no data (ADR-0153 component Q4) | does not regress at the T1 flip |

### 11.8 Risks

| Risk | Control |
|---|---|
| A wrong diagnosis starts a useless repair. | Budgets and breakers. The verify step reopens the incident. Two failures escalate. |
| The classifier misses a new form of weakening. | Each escaped form becomes a new classifier case. A weakened gate on `main` sends T1 back to `shadow`. |
| A repair cycle repairs the code that runs it. | T1 repairs run in a lane worktree and land at a boundary, like any change. T0 never runs in the loop. |
| The orchestrator agent games its false-diagnosis rate. | The rate comes from verify outcomes that the pipeline writes. The agent never sees it. |

### 11.9 Open questions

1. Q5. Which family holds the orchestrator seat? The proposal: the deep chain of today's advisor, as routing data.
2. Q6. The flip thresholds of the spec §20.2 have no baseline. The operator confirms them after two `shadow` windows.

## 12. Part III: the CLI service contract and no ambient control flags

### 12.1 Request

The operator, 2026-10-25:

> "Make sure evo loop cli can be invoked for most of the core functions all the time. It's the interfaces for other services to use it's functions anytime."

> "this refactory is also the good timing to remove the global flag that should be removed and replaced with dynamic configuration long time ago"

Later the same day the operator added a third point, which became X19 and the invariant I-17 of ADR-0154:

> "The Pipeline itself must be agnostic for the assignment and configurations, LLM specification can only be appended under the driver layer."

The research is in [§6 of the dossier](../research/llm-isolation-2026-10.md#6-the-cli-service-contract-and-the-control-flags). The decision is [ADR-0156](../architecture/adr/0156-the-cli-is-the-service-interface-and-the-pipeline-reads-no-ambient-control-flags.md). The design is [Part III of the spec](../architecture/llm-isolation.md#26-the-cli-service-contract-x17) and [cli-contract.md](../architecture/cli-contract.md).

### 12.2 Facts

| Fact | Research id |
|---|---|
| 112 verbs, with no contract document | F4.1 |
| No JSON output has a schema version, and many core verbs print prose only | F4.2 |
| No shared exit-code table: a usage error is 1 in some verbs and 10 in others | F4.3 |
| `evolve loop status foo` starts a real loop | F4.4 |
| Five inbox verbs and the `cli-routing` writers refuse during a wave | F4.5 |
| `gc` takes no lease | F4.7 |
| Some verbs read the root only from the environment or the current directory | F4.8 |
| `inbox claim`, a dossier read, `cycle resume`, a wave stop and `events` are absent | F4.10 |
| `policy.Parse` ignores an unknown key | F5.4 |
| Each knob and bypass in the environment reaches the LLM children | F5.5 |
| The readers fall into five classes: 32 markers, 18 knobs, 10 bypasses, 6 dead, 8 test seams | F5.6 |

### 12.3 Candidate designs

The criteria are C1 to C7 of §4. C2 is read as "closes F4.1 to F5.6". The maximum total is 70.

| Design | C1 | C2 ×3 | C3 ×2 | C4 ×3 | C5 ×2 | C6 ×2 | C7 ×2 | Total |
|---|---|---|---|---|---|---|---|---|
| K1 A contract for the CLI, and the control flags into policy, parameters or deletion | pass | 5 | 4 | 5 | 3 | 5 | 5 | **64** |
| K2 A local daemon with an RPC API; the flags stay | pass | 2 | 2 | 4 | 1 | 4 | 5 | 42 |
| K3 Document the CLI as it is; strip the flags only at the bridge | pass | 2 | 3 | 5 | 5 | 5 | 5 | 57 |

- **K1** closes each fact. The flag move removes the knobs and bypasses from each cell, so C3 is 4. It touches many verbs, so C5 is 3.
- **K2** adds a server, authentication and a lifecycle. It does not fix the exit codes of the CLI or the flags, so C2 is 2 and C5 is 1.
- **K3** is cheap. It leaves the prose outputs, the refusals during a wave and the knobs in the environment. A deny list at the bridge misses each new name, so C3 is 3.

X19 has no scored designs. It is an operator directive of 2026-10-25, and §12.4 records it as D29 to D31.

**Why K1 wins.** K1 leads K3 by 7 points, and K3 wins only on delivery size. K1 is the only design that gives a caller a typed result at any time and removes the ambient control. **What changes our mind:** a service that needs more calls a second than a process start allows. Then K2 becomes a separate decision on top of K1.

### 12.4 Decisions

| Id | Decision | Because |
|---|---|---|
| D21 | One CLI contract file lists the core verbs, the envelope, the exit table and the classes. | F4.1 to F4.3, P4.1, P4.2 |
| D22 | Fix `loop status <word>` before any other X17 work. | F4.4 |
| D23 | The inbox and `cli-routing` writers queue during a wave. `gc` takes a lease. The boundary verbs keep their refusal. | F4.5 to F4.7 |
| D24 | Add `inbox claim`, `dossier show`, `cycle resume`, `wave stop` and `quality show`. The `events` verbs are E9. | F4.10 |
| D25 | Make `policy.Parse` strict before any knob moves in. | F5.4, P4.5 |
| D26 | One named marker list is the only source of `EVOLVE_*` and `BRIDGE_*` names in a cell. | F5.5, X2 review H2 |
| D27 | Knobs go into the policy file, bypasses become audited parameters, dead names go, test seams are injected. | F5.6, P4.3, P4.6 |
| D28 | A guard test refuses a new environment read outside the marker list. | F5.3 |
| D29 | The task assignment holds only neutral fields: role, input index, output contract, tier, effort, budgets, sandbox intents and persona text. | F6.1, F6.2 |
| D30 | Model names, CLI flags, tool syntax, prompt delivery, environment, dialogs and parsers live only in the drivers and manifests. | F6.3, F6.5 |
| D31 | The pipeline asks for capabilities. A seat with no capable driver gets a routing refusal. | F6.1, P4.7, spec §11 |

### 12.5 Invariants

| Id | Invariant | Guard | Signal |
|---|---|---|---|
| I-15 | The CLI is the service contract. | `TestCLIContract_DocMatchesTheRegistry`, the envelope table test | none (a test guard) |
| I-17 | The assignment is CLI-neutral (ADR-0154 rules 20 to 24). | `TestNoCLISpecificsAboveTheDriver` | none (a test guard) |
| I-16 | No ambient control. | `TestNoControlFlagReadOutsideTheMarkerList`, `TestPolicyParse_RefusesAnUnknownKey` | `CONTROL_BYPASS_USED` |

### 12.6 Components

| Id | Component | Invariant | Red test first | Depends on | Stage when it lands |
|---|---|---|---|---|---|
| X17a | `loop status <word>` never starts a loop | I-15 | `evolve loop status foo` records a launch on a fake runner | none | `enforce` |
| X17b | The envelope, the exit table, `--json` and `--project-root` on each core verb, and the contract guard | I-15 | `TestCLIContract_DocMatchesTheRegistry` fails on `inbox list` with no `--project-root` | X17a | `enforce` |
| X17c | The queue for the inbox and `cli-routing` writers, and the `gc` lease | I-15 | `inbox edit` during a live lease exits 1 | X17b | `shadow` one wave, then `enforce` |
| X17d | The new verbs: `inbox claim`, `dossier show`, `cycle resume`, `wave stop`, `quality show` | I-15 | the contract guard lists the five verbs as absent | X17b | `enforce` |
| E9 | The `events` verbs (the events plan) on the X17b envelope | I-15 | the E9 tests of the events plan | X17b | as the events plan says |
| X17e | The agent class of each verb, `agent capabilities --json`, the request kinds and the credential check (operator, 2026-10-26; [cli-contract.md](../architecture/cli-contract.md) §4.1 to §4.5) | I-15, I-3 | `TestAgentClasses_MatchTheContract` fails, because `agent capabilities` does not exist | X4 items `isolation-dispatch-capability-token` and `isolation-dispatch-request-channel` | `shadow` one wave, then `enforce` |
| X18a | Strict `policy.Parse` | I-16 | a policy with `fleet.cuont` parses with no error | none | `enforce` |
| X18b | The named marker list, the `buildCycleEnv` fix and the AST guard | I-16, I-2 | `EVOLVE_BYPASS_SHIP_GATE` on the parent reaches the cycle env | X2 | `enforce` |
| X18c | The 18 knobs move into the policy file | I-16 | `EVOLVE_ROUTING_MODE=static` changes the routing with no policy key | X18a, X18b | one wave `shadow` (WARN on a differing env value), then `enforce` |
| X18d | The 10 bypasses become audited parameters or go | I-16, I-10 | `EVOLVE_SANDBOX=off` turns the sandbox off with no record | X18b | `enforce` |
| X18e | Delete the 6 dead names; inject the 8 test seams | I-16 | the flag registry lists `EVOLVE_REFLECTION_JOURNAL` with no reader (the row of `EVOLVE_WORKTREE_PATH` went on 2026-10-26) | X18b | `enforce` |
| X19a | The neutral `TaskAssignment`; no CLI in `PhaseRequest` or in the advisor plan; the guard with a shrinking allowlist | I-17 | `TestNoCLISpecificsAboveTheDriver` lists `ModelRoutingCLI` and the advisor `"cli"` field | X6 | `enforce` |
| X19b | Neutral sandbox intents in the profiles; `extra_flags_by_cli` into the manifests; neutral personas | I-17 | the guard lists `Bash(evolve phase verify:*)` in 93 profiles | X19a, X6b | `enforce` |
| X19c | Capability negotiation in the router | I-17 | a seat that needs `edit` routes to a driver with no `edit` capability; matrix row M5 | X9, X19a, X6b | `enforce` |

### 12.7 Order

1. X17a first. A wrong read can start a batch today.
2. X18a and X17b in parallel. They touch different packages (`policy`, `cmd/evolve`).
3. X18b after X2, which is merged. X18b grows the bridge list of X2 into the one list of the pipeline, `ipcenv.Markers()`.
4. X17c and X17d after X17b, because they use its envelope and exit table.
5. X18c, X18d and X18e after X18b. The guard of X18b then stops a new reader while the knobs move.
6. X19a after X6, because X6 removes the family literals of the flow seats first. X19b follows X19a and X6b, because they edit the same profiles. X19c waits for X6b and for the manifest `capabilities` field of X9. The spec §28 has the map of what X19 leaves to X6, X6b, X7, X9, X10 and X18.

### 12.8 Verification

| Goal | Measure | Before (2026-10-25) | After |
|---|---|---|---|
| A read never starts work | read forms that start a loop | 1 | 0 |
| Typed results | core verbs with a versioned envelope | 0 | each verb of cli-contract.md §5 |
| One exit table | core verbs whose usage error is 10 | some (F4.3) | each core verb |
| Work during a wave | core writers that refuse only because a lease is live | 9 (5 inbox, 4 `cli-routing`) | 0 |
| No ambient control | environment reads outside the marker list, by AST guard | 42 names in classes b to e (F5.6) | 0 |
| No knob in a cell | matrix row N1 with `EVOLVE_SANDBOX` and `EVOLVE_BYPASS_SHIP_GATE` on the parent | they reach the child | they do not |

### 12.9 Risks

| Risk | Control |
|---|---|
| A script that sets a knob in the environment breaks. | One wave of `shadow`: the pipeline warns when an environment value differs from the policy value. The CHANGELOG lists each moved knob. |
| The strict decode refuses the tracked policy file. | X18a lists the unknown keys of the tracked file and the fixtures first, and removes them in the same PR. |
| A queued change applies in the wrong order. | One file for each request, applied in time order at the boundary, with one signal each. |
| A new exit code breaks a caller that checks `1`. | A verb keeps its old code for one release with a WARN line. |

### 12.10 Open questions

1. Q7. Which verbs outside cli-contract.md §5 are core? The proposal is the table of §5. The operator confirms it at X17b.
2. Q8. Does `loop-stop` stay a verb, or does `wave stop` replace it? The proposal keeps both for one release.

## Delivery status (2026-11-21)

| Component | Status | Change lists | Open item |
|---|---|---|---|
| X1 Substitution harness | done | [#1121](https://github.com/mickeyyaya/evolve-loop/pull/1121), [`1609a21`](https://github.com/mickeyyaya/evolve-loop/commit/1609a21417664682240763b920508645e4c7c73d) | none |
| X1b Fake tmux for rows M2 to M4 | done | [#1128](https://github.com/mickeyyaya/evolve-loop/pull/1128), [`e9e81ad`](https://github.com/mickeyyaya/evolve-loop/commit/e9e81ad791b9627e049b1f4dee322dc35ef4c265) | none |
| X2 Hermetic driver environment | done, at `enforce` | [#1122](https://github.com/mickeyyaya/evolve-loop/pull/1122), [#1159](https://github.com/mickeyyaya/evolve-loop/pull/1159), [`e36052a`](https://github.com/mickeyyaya/evolve-loop/commit/e36052a344de1552f3f641edf17d4d63deedffc8) | none |
| X3 Single launcher | done | [#1127](https://github.com/mickeyyaya/evolve-loop/pull/1127), [`083ab5b`](https://github.com/mickeyyaya/evolve-loop/commit/083ab5b9a68b3be132466d58aad58bdd534f5633) | none |
| X4 No nested agency (exec deny and dispatch credential) | partial | [#1126](https://github.com/mickeyyaya/evolve-loop/pull/1126), [#1132](https://github.com/mickeyyaya/evolve-loop/pull/1132), [`04b8d7e`](https://github.com/mickeyyaya/evolve-loop/commit/04b8d7e406f80b5490274b00fae18c7d4ac6c06b). The plan says that the shadow report of an exec deny does not emit `ISOLATION_I3_VIOLATION` yet. The state on main is unverified. | none; `isolation-no-nested-agency` left the inbox in [#1443](https://github.com/mickeyyaya/evolve-loop/pull/1443) |
| X4 request channel (`isolation-dispatch-request-channel`) | done, at `shadow` | [#1222](https://github.com/mickeyyaya/evolve-loop/pull/1222), [`8db9ecb`](https://github.com/mickeyyaya/evolve-loop/commit/8db9ecb48fa77d4b462f07b7b551b35e1bdd48f8) | none |
| X5 Artifact index and read isolation | done, at `shadow` | [#1133](https://github.com/mickeyyaya/evolve-loop/pull/1133), [`853aea4`](https://github.com/mickeyyaya/evolve-loop/commit/853aea49d9d4bd3e19fa8ce5f0ccc2d93c452bfd) | none |
| X6 Floors and defaults as routing data | done | [#1123](https://github.com/mickeyyaya/evolve-loop/pull/1123), [`9c08de8`](https://github.com/mickeyyaya/evolve-loop/commit/9c08de8c9861f4c644c394fab18238df1422af78) | none |
| X6b Floor profiles as routing data | in review | A build is in review and has no PR yet. | `isolation-floor-profiles-allowed-clis-as-routing-data` |
| X7 CLI-neutral guarantees | done, at `shadow` | [#1135](https://github.com/mickeyyaya/evolve-loop/pull/1135), [`c2421f8`](https://github.com/mickeyyaya/evolve-loop/commit/c2421f877bdd60936c86a68f2bfbc472c0a415b6) | none |
| X8 Typed flow outputs | done | [#1131](https://github.com/mickeyyaya/evolve-loop/pull/1131), [`f990529`](https://github.com/mickeyyaya/evolve-loop/commit/f990529c4e2312704eaa442c19694fd5f324fce9) | none |
| X9 Manifest parsers and collectors | done | [#1174](https://github.com/mickeyyaya/evolve-loop/pull/1174), [#1328](https://github.com/mickeyyaya/evolve-loop/pull/1328), [`318e97f`](https://github.com/mickeyyaya/evolve-loop/commit/318e97fcb5a8d3b5ef12d933793bd550fcef07f3) | none |
| X9b `llmroute` and `modelquery` tables from manifests | not started | No change on main. | `isolation-x9b-route-and-model-tables-from-manifests` |
| X10 Neutral instruction source | done | [#1136](https://github.com/mickeyyaya/evolve-loop/pull/1136), [`d53ed7b`](https://github.com/mickeyyaya/evolve-loop/commit/d53ed7b295372d58f670b5e75bac070bc06bc420) | none |
| X11 Console through the bridge | done | [#1182](https://github.com/mickeyyaya/evolve-loop/pull/1182), [`f0f1a5a`](https://github.com/mickeyyaya/evolve-loop/commit/f0f1a5aab238212578f1ce76c837b662f9ec1844) | none |
| X12 Incident detector and records | done, at `shadow` | [#1186](https://github.com/mickeyyaya/evolve-loop/pull/1186), [`51215dd`](https://github.com/mickeyyaya/evolve-loop/commit/51215dd459e06a1d32f395c9849ebaca62760daf) | none |
| X13 Orchestrator-agent profile and diagnosis schema | done, at `shadow` | [#1194](https://github.com/mickeyyaya/evolve-loop/pull/1194), [`3632134`](https://github.com/mickeyyaya/evolve-loop/commit/363213413feff8f1d1c98425815bf4dcf4c2362d) | none |
| X14 Action catalog, validator, budgets, breakers | done, at `shadow` | [#1211](https://github.com/mickeyyaya/evolve-loop/pull/1211), [`e054632`](https://github.com/mickeyyaya/evolve-loop/commit/e0546323c5f0d2d6c4ea987e71f7448b3737cd14) | none |
| X15 Surface tiers and gate classifier | done, classifier at `enforce` | [#1210](https://github.com/mickeyyaya/evolve-loop/pull/1210), [`c7023df`](https://github.com/mickeyyaya/evolve-loop/commit/c7023df8186884d13ff92feb53c451b3d4fba32e) | none |
| X16 Repair-cycle path | not started | No change on main. | `selfheal-repair-cycle-path` |
| X17a `loop status <word>` never starts a loop | done | [#1125](https://github.com/mickeyyaya/evolve-loop/pull/1125), [`86933c9`](https://github.com/mickeyyaya/evolve-loop/commit/86933c90c4bd6d02f5692c16a9b1d02ce23c80da) | none |
| X17b Envelope, exit table, `--json`, `--project-root` | done | [#1178](https://github.com/mickeyyaya/evolve-loop/pull/1178), [`fcdd5a7`](https://github.com/mickeyyaya/evolve-loop/commit/fcdd5a75e45fb511db4abe2dbcc789a80f678fb2) | none |
| X17c Queue for inbox and routing writers, `gc` lease | done, at `shadow` | [#1180](https://github.com/mickeyyaya/evolve-loop/pull/1180), [`e4d08c0`](https://github.com/mickeyyaya/evolve-loop/commit/e4d08c06026c9c6450b5d06dce8957103350e08b) | none |
| X17d New verbs `inbox claim`, `dossier show`, `cycle resume`, `wave stop`, `quality show` | done | [#1190](https://github.com/mickeyyaya/evolve-loop/pull/1190), [`9f3f1f6`](https://github.com/mickeyyaya/evolve-loop/commit/9f3f1f650a29c0958d7f2919aa9c5b9df7ead1d2) | none |
| E9 `events` verbs | done | [#1328](https://github.com/mickeyyaya/evolve-loop/pull/1328), [`318e97f`](https://github.com/mickeyyaya/evolve-loop/commit/318e97fcb5a8d3b5ef12d933793bd550fcef07f3) (item `events-cli-verbs-e9`) | none |
| X17e Agent class of each verb | done, at `shadow` | [#1130](https://github.com/mickeyyaya/evolve-loop/pull/1130) (docs), [`f7a341c`](https://github.com/mickeyyaya/evolve-loop/commit/f7a341c42ffe2c45125fe759cc474c9962c1079d) (code, `go/internal/agentclass`) | none |
| X18a Strict `policy.Parse` | done | [#1129](https://github.com/mickeyyaya/evolve-loop/pull/1129), [`1b2df04`](https://github.com/mickeyyaya/evolve-loop/commit/1b2df04e9adb6900d05e9cb6fe8a1d82c52d8e3c) | none |
| X18b Marker list and AST guard | done | [#1175](https://github.com/mickeyyaya/evolve-loop/pull/1175), [`9825ce5`](https://github.com/mickeyyaya/evolve-loop/commit/9825ce5369ab06edc8b7cc6ba31dd9171154dc6f) | none |
| X18c Knobs into the policy file | done | [#1187](https://github.com/mickeyyaya/evolve-loop/pull/1187), [`0d3d398`](https://github.com/mickeyyaya/evolve-loop/commit/0d3d398eee46bac2bbb8f598902612e270508037) | none |
| X18d Bypasses as audited parameters | done | [#1195](https://github.com/mickeyyaya/evolve-loop/pull/1195), [`34dd8d5`](https://github.com/mickeyyaya/evolve-loop/commit/34dd8d5bb199df32186623e841c49c9d1c502a04) | none |
| X18e Dead names and test seams | done | [#1177](https://github.com/mickeyyaya/evolve-loop/pull/1177), [`c387d48`](https://github.com/mickeyyaya/evolve-loop/commit/c387d482d4e4ef32d1ee791e881cec5f7a6d0d65) | none |
| X19a Neutral `TaskAssignment` | done | [#1219](https://github.com/mickeyyaya/evolve-loop/pull/1219), [`ff540a9`](https://github.com/mickeyyaya/evolve-loop/commit/ff540a9a6467e7c5ede4577f0f55c2cb35098b74) | none |
| X19b Neutral sandbox intents and personas | not started | No change on main. | `cli-neutral-profiles-and-personas` |
| X19c Capability negotiation in the router | not started | No change on main. | `cli-capability-negotiation` |

Of 34 rows, 28 are done, 1 is partial, 1 is in review and 4 are not started. The open items are `isolation-floor-profiles-allowed-clis-as-routing-data` (X6b), `isolation-x9b-route-and-model-tables-from-manifests`, `selfheal-repair-cycle-path` (X16), `cli-neutral-profiles-and-personas` (X19b) and `cli-capability-negotiation` (X19c). The X4 residual (the signal for an exec deny) has no open item, because [#1443](https://github.com/mickeyyaya/evolve-loop/pull/1443) removed `isolation-no-nested-agency`. A follow-up draft restores it. The `shadow` to `enforce` flips of X5, X7, X12 to X14, X17c and X17e are unverified. Two ADR status lines look stale: ADR-0155 and ADR-0156 say "Proposed", and most of their components are on main.

## Addendum 2026-11-29: X16d, the red-reproduction gate of a repair cycle

> Inbox item `selfheal-repair-red-repro-gate` (deferred from X16, [llm-isolation.md](../architecture/llm-isolation.md) section 20.5 line 1776). This addendum adds a design. It does not change the text above.

### A.1 Request and facts

Spec section 18, step 4, says that TDD writes a red test that reproduces the incident before build ([llm-isolation.md:1487](../architecture/llm-isolation.md)). The repair item asks for it in words only: `acceptance` is "a red test reproduces the incident" (`go/internal/selfheal/repair_item.go:111`). No gate checks it.

| Id | Fact | Source |
|---|---|---|
| A.F1 | The repair item id is `repair-` plus the incident id, and its kind is `pipeline-repair`. | `go/internal/selfheal/repair_item.go:19`, `:104`, `:106` |
| A.F2 | A cycle reads its committed task ids from the workspace, and it finds each item file under `inbox/consumed`. | `go/internal/core/task_contract.go:117`, `:301` |
| A.F3 | TDD writes its predicates in the package `go/acs/cycle<N>`, and the pipeline can list them. | `go/internal/acssuite/acssuite.go:300`, `go/internal/core/task_contract.go:325` |
| A.F4 | A run of named tests that returns the red ones already exists. It fails closed when `go test` exits non-zero with no named failure (a compile error). | `go/internal/baseattr/baseattr.go:36`, `go/internal/baseattr/runner.go:29`, `:31` |
| A.F5 | The review input has a runner seam, the base sha and a worktree. | `go/internal/core/reviewer.go:12`, `go/internal/core/base_red_floor.go:82` |
| A.F6 | The pipeline can review the end of the TDD phase. `HandoffReviewer.Review` takes the phase from `ReviewInput`, and the state machine lets a cycle go from scout or triage straight to build. | `go/internal/core/handoff_reviewer.go:64`, `go/internal/core/statemachine.go:98`, `:99` |
| A.F7 | The incident field `repro_test` has no writer except the detector, so an incident with no `repro_test` cannot close. | `go/internal/selfheal/detect.go:98`, `go/internal/selfheal/verifier.go:19`, [llm-isolation.md:1560](../architecture/llm-isolation.md) |
| A.F8 | The production floor is a list of check functions. `build_floor_reviewer.go` is claimed by other work, so this design does not edit it. | `go/cmd/evolve/cmd_cycle_config.go:45`, `go/internal/core/build_floor_reviewer.go:35` |
| A.F9 | `healing.repair_cycle.stage` accepts only `off` and `shadow` until the lane route ships. | `go/internal/policy/healing.go:209`, `:236` |

Outside practice (searched 2026-11-29). A reproduction test is a test that fails on the code before the fix and passes after it ([SWT-Bench, arXiv 2406.12952, 2024-06](https://arxiv.org/html/2406.12952v3)). Such tests are a good filter for a proposed fix, and they usually do not exist before the fix. A generated test must fail for the right reason, not only fail ([reproduction tests for Java issues, arXiv 2605.04320, 2026-05](https://arxiv.org/pdf/2605.04320)). Google runs an agent that makes a reproduction test before it repairs ([BRT Agent, arXiv 2502.01821, 2025-02](https://arxiv.org/html/2502.01821)).

### A.2 Candidate designs

Scores are 1 to 5. Weights: honest evidence 3, fit with existing seams 2, stops early 2, low cost 1. The maximum is 40.

| Design | Honest evidence (x3) | Fit (x2) | Stops early (x2) | Cost (x1) | Total |
|---|---|---|---|---|---|
| A. The pipeline runs the test at the end of TDD, and writes the record. A build floor check re-reads the record. | 5 = 15 | 4 = 8 | 5 = 10 | 3 = 3 | 36 |
| B. Build floor only: after build, run the new test files on the base tree. | 4 = 12 | 2 = 4 | 1 = 2 | 2 = 2 | 20 |
| C. The TDD agent reports "red" in its report, and a check reads the claim. | 1 = 3 | 4 = 8 | 4 = 8 | 5 = 5 | 24 |
| D. A new phase "repro" between TDD and build. | 5 = 15 | 1 = 2 | 5 = 10 | 1 = 1 | 28 |

**Decision: A.** Facts: the pipeline can run named tests (A.F4) and review the end of TDD (A.F6). Implication: the pipeline can see the red itself, and it does not need a claim from an agent. Decision: run the test in the TDD review, and write the record there. Consequence: build never starts on a green or missing reproduction, and no phase writes its own oracle (I-11, section 21).

**Why not the others.** B finds the problem after the build cost, and the build tree holds the fix, so the test is green there. It also needs the `build_floor_reviewer.go` file (A.F8). C trusts the agent that benefits from the claim, which breaks I-11. D needs a new phase, a state machine edge and a persona for one check.

**The skip path.** The state machine lets scout or triage go to build (A.F6). A review at the end of TDD never runs on that path. So design A adds one re-read of the record in the build floor. It costs one file read.

### A.3 The design

1. **The marker.** A cycle is a repair cycle when one of its committed task ids has the kind `pipeline-repair` (A.F1, A.F2). The incident id is the item id without the `repair-` prefix. The pipeline derives it. The agent does not write it, so the record always names the incident.
2. **The red run.** At the end of TDD, for a repair cycle, the reviewer does four steps:
   - It lists the predicates of `go/acs/cycle<N>` (A.F3).
   - It checks that the diff against the base sha holds only test files and `go/acs` files. A production change in TDD is refused, because the red must come from the base code.
   - It runs the listed tests with the runner seam (A.F4, A.F5).
   - It accepts when at least one test is red. A compile error is not red (A.F4). The reviewer refuses with the failing output as data.
3. **The record.** The reviewer writes `repair-red-repro.json` in the cycle workspace. Its schema is `evolve.healing.repro/1`. Only Go code writes it. The fields are:
   - `incident`, `item`, `base_sha` and `recorded_at`;
   - `tests`: the package and name of each red test;
   - `digest`: the content hash of the `go/acs/cycle<N>` files.
4. **The build floor.** A new check function reads the record. It refuses in three cases:
   - the record is missing;
   - `incident` does not match the marker;
   - the digest of the predicates changed, which means that build edited the oracle.
5. **The stage.** A new key beside the landing-gate stages in `go/internal/policy/routing_gates.go:63` holds `off`, `shadow` or `enforce`, and the default is `shadow`. The key does not depend on the lane route, so A.F9 does not block it. In `shadow` the reviewer records the decision and the signal `HEALING_REPAIR_REPRO_GATE` with `would_refuse`. In `enforce` it refuses.
6. **The incident link.** On accept, the reviewer sets `repro_test` on the incident with `selfheal.UpdateIncidents` (A.F7). This feeds condition 1 of section 22.

### A.4 Components

| Id | Component | Red test first | Acceptance |
|---|---|---|---|
| X16d-1 | `core.RepairCycleIncident(workspace, projectRoot)`: returns the incident id of a repair cycle, or none. | `TestRepairCycleIncident_NamesTheIncidentFromTheItemID`, `TestRepairCycleIncident_IgnoresAFeatureItem` | The id equals the item id minus `repair-`. A cycle with no repair item returns none. |
| X16d-2 | `core.RepairReproReviewer` (a `DeliverableReviewer` for the phase `tdd`), with the record writer. | `TestRepairReproReviewer_RefusesAGreenTest`, `TestRepairReproReviewer_RefusesACompileError`, `TestRepairReproReviewer_RefusesAProductionChange`, `TestRepairReproReviewer_RecordsARedTest`, `TestRepairReproReviewer_LeavesANonRepairCycleAlone` | A repair cycle with no red test is refused. A red test gives a record that names the incident. |
| X16d-3 | `core.RepairReproFloorChecks`, a `BuildFloorCheckFn`, wired in `productionStaticFloorChecks` (`go/cmd/evolve/cmd_cycle_config.go:45`). | `TestRepairReproFloor_RefusesAMissingRecord`, `TestRepairReproFloor_RefusesAChangedDigest`, `TestRepairReproFloor_AcceptsAMatchingRecord` | A repair cycle that skips TDD is refused at the floor (red first). A matching record lets build start. |
| X16d-4 | The stage key and the signal code `HEALING_REPAIR_REPRO_GATE`. | `TestPolicyParse_RepairReproGateStageValues`, `TestRepairReproReviewer_ShadowRecordsWouldRefuse` | `shadow` never refuses and always records. `enforce` refuses. A bad value fails at parse. |
| X16d-5 | The incident link: `repro_test` set on accept. | `TestRepairReproReviewer_SetsTheIncidentReproTest` | After accept, `LoadIncidents` returns `repro_test` as `path:Name` of the first red test. |

Every changed function reaches 100% coverage. The builder runs the whole-tree ratchets of the console ship floor first.

**Order.** X16d-1, then X16d-2 and X16d-4 together, then X16d-3 and X16d-5. X16d-3 touches `cmd_cycle_config.go`, so it waits for the work that claims `build_floor_reviewer.go` only if that work edits the same list. Check with `git diff origin/main` before the start.

**Dependency.** The item depends on `selfheal-repair-cycle-path`. Its dependent tier rows (T1 lane route) stay in that item. This design needs only the filed item shape that main holds today (A.F1).

### A.5 Risks and open questions

- **A red for the wrong reason.** A test that fails on an unrelated base defect passes the gate. The gate checks red, not cause. The audit seat still judges the cause, and the reviewer records the failing output so the audit can read it. This risk is open. A later slice can check that the failing message names a symbol from the incident.
- **A flaky red.** One run can give a false red. The reviewer runs the test twice and requires red on both. That cost is small, because the run is one package.
- **A non-Go repair.** A repair of a document or a script has no Go test. The reviewer refuses a repair item whose files hold no Go path, and it says so. That case goes to the console. This is open question Q-A1, and the default is to refuse.
- **Q-A2.** The `enforce` flip needs a verified shadow record first (standing rule: shadow evidence, then flip). The record is the `HEALING_REPAIR_REPRO_GATE` event with `would_refuse`.
