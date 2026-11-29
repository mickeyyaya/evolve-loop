# Plan: each issue and each wave goes through one checked investigation, and code proves each claim of the record

- **Status:** proposed, 2026-11-30.
- **Research:** [incident retrospective (research, 2026-11)](../research/incident-retrospective-2026-11.md). Its refinements R1 to R16 are the research ids of this plan. R1 to R11 are the 11 rows of the design table at the end of the hub report `reports/Incident retrospective and SOP practice.md`. The skill rules use the hub note `research_notes/Incident retrospective and SOP practice/portable_skills_and_skill_evals.md` (cited as "the skills note").
- **Decision records:** [ADR-0174](../architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md) records the rules for portable skills and their eval sets. The convention [skill-portability-and-evals.md](../conventions/skill-portability-and-evals.md) gives the same rules for each skill file. [ADR-0175](../architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md) is the one home of the triggers, the restart conditions and the proof rules. This plan cites its decisions by number. Q2 asks if the launch contract of the restart gate needs its own ADR.
- **Design (spec):** sections 6.3 to 6.6 of this plan, until the package docs [internal-incidentkb.md](../architecture/packages/internal-incidentkb.md), [internal-incidentbundle.md](../architecture/packages/internal-incidentbundle.md) and [internal-redact.md](../architecture/packages/internal-redact.md) take them.
- **Amends:** [the incident knowledge-base plan](incident-knowledge-base-2026-11.md) and [the issue-record plan](issue-record-skill-2026-11.md). This plan continues the component ids from I14. It widens I10 and extends I9.
- **Skills:** [issue-record](../../skills/issue-record/SKILL.md), [issue-analyze](../../skills/issue-analyze/SKILL.md), [retro](../../skills/retro/SKILL.md), [docs-write](../../skills/docs-write/SKILL.md), and the new skill `issue-retro` (I20).

**Terms used throughout:**

- **Bundle:** the evidence folder of one record, `knowledge-base/incidents/<id>/`, with its `manifest.json`.
- **Entry state:** `full` (a redacted copy), `extract` (a bounded extract with the digest of the whole source), or `pointer` (the digest and the address only).
- **Archive:** the local store behind the `EvidenceArchive` port. It keeps the raw bytes of each source under its `source_sha256`, outside git.
- **Citation:** a reference such as `ev:src-04` from a sentence or a row of a record to one bundle entry.
- **Scope ledger:** the list of each event of a wave window, with its map to a record, a session-log row or an exclusion.
- **Mechanism class:** the cause of a failure, stated as a mechanism, for example `host-state-test`.
- **Intervention proof:** the stored output of a red-first set or of a controlled rerun that confirms a cause (ADR-0175 decisions 7 to 9).
- **Strength tier:** the rank of an action: eliminate, substitute, engineer, administrative or weakest.
- **Restart gate:** the check that must pass before the boundary releases a brake (ADR-0175 decisions 16 to 19).
- **Family:** one LLM CLI: Claude Code, codex, agy or ollama.
- **pass^k:** the chance that all k trials of one eval case pass ([Anthropic Engineering](https://www.anthropic.com/engineering/demystifying-evals-for-ai-agents); [τ-bench](https://arxiv.org/abs/2406.12045)).

## Table of contents

1. [Request](#1-request)
2. [Facts](#2-facts)
3. [Goals and non-goals](#3-goals-and-non-goals)
4. [Candidate designs](#4-candidate-designs)
5. [Decisions](#5-decisions)
6. [Components](#6-components)
7. [Order](#7-order)
8. [Worked example: wave 194](#8-worked-example-wave-194)
9. [Verification](#9-verification)
10. [Risks](#10-risks)
11. [Open questions](#11-open-questions)

## 1. Request

The operator wrote on 2026-11-29 and 2026-11-30:

> "Has the incident report been written and analyzed with retrospective? Do we have the incident report plus analysis plus retrospective skill built to formalize the SOP for all the incidents happened?"

> "If not, build it now with research skill and applying to the wave 194"

> "I want to make sure all issues are going through the same static investigation and recovery process that recording all the traces and logs that justify and support our logics to fix the issue, it has to 100% reflect to the true and history"

> "It must follow the docs policy in writing the skill."

> "for the skills built in this project, it has to be portable to any llm clis and general enough to adapted by our llm. It should also include the eval and verification flow to measure the output and deliverables"

> "Write this in to specific policy or adr to make sure it's recorded and obeyed"

This plan names six requirements:

| Id | Requirement | Words of the operator |
|---|---|---|
| OR1 | One SOP for each incident: the record, the analysis and the retrospective. | "incident report plus analysis plus retrospective skill built to formalize the SOP" |
| OR2 | One static process for each issue. | "the same static investigation and recovery process" |
| OR3 | Each trace and log that supports a fix is recorded. | "recording all the traces and logs that justify and support our logics" |
| OR4 | The record is true to the history. | "it has to 100% reflect to the true and history" |
| OR5 | The first use is wave 194, and the skill follows the docs policy. | "applying to the wave 194"; "follow the docs policy" |
| OR6 | The skills run on each family, an eval measures them, and a policy records the rules. | "portable to any llm clis"; "the eval and verification flow"; "specific policy or adr" |

The answer to the first question is no. The half for one incident exists: `issue-record`, `issue-analyze` and four `evolve issue` verbs. The retrospective half does not exist. The half for one incident also loses evidence, and it passes records that skip its procedure (section 2).

## 2. Facts

The code facts are from commit `c84504636` of branch `cl/incident-retrospective-skill`, read on 2026-11-30. "Console capture, wave 194" marks a fact that the console measured on 2026-11-29. "Worktree" marks a file in this worktree that is not yet committed. "Console bundle" marks a wave 194 evidence bundle that the console holds outside this worktree.

### 2.1 The evidence store

**F2.1** `incidentbundle.Add` writes the new copy, then calls `evictOverBudget`, then writes the manifest (`go/internal/incidentbundle/bundle.go:57-89`, the step at `:80`).

**F2.2** `evictOverBudget` demotes the first full entry whose error templates other full entries also hold. It deletes the copy and clears `path` and `sha256` (`bundle.go:192-206`, `:218-243`). A pointer keeps only `source_address` and `source_sha256` (`bundle.go:37-45`). The verb prints only the new entry (`go/cmd/evolve/cmd_issue.go:96`).
*Implication:* a demotion is silent, and the content is lost when the source path goes away.

**F2.3** An entry with no error template counts as a repeat, so it goes first, whatever its size (`bundle.go:227-243`). When no entry qualifies, the loop returns with the bundle above the budget (`bundle.go:194-196`). Console capture, wave 194: a 49.5 MB CI log stayed `full` because its error templates were unique, and a 168-byte file became a pointer.
*Implication:* the budget does not bound the bundle, and the order of demotion ignores size.

**F2.4** The default budget is 256 KiB (`go/internal/policy/incident.go:3`, `:13-18`).

**F2.5** Two wave 194 bundles show the loss (console bundle). `2026-11-29-wave-194-retrospective` holds 12 of 14 entries as pointers, among them `src-08` (168 bytes) and `src-05` (0 bytes). `2026-11-29-a-gc-floor-test-read-the-host-go-build-cache` holds 5 of 5 entries as pointers. Their source addresses are in the console scratchpad and in run directories.
*Implication:* 17 sources of wave 194 exist today only at their source address.

**F2.6** `EvidenceArchive` has `Put` and `Get`, keyed by the source digest (`go/internal/evidencex/archive.go:19-22`, `:104`, `:124`). Its size cap applies to one write, not to the archive (`archive.go:108`). A search of `go/` finds no production importer of `evidencex`: only its own tests and two ACS predicate files (`go/acs/cycle2502`, `go/acs/cycle2537`). So `evidencex.Extract` (`go/internal/evidencex/evidencex.go:60`) has no production caller either.
*Implication:* the modes `extract` and `full` of D15 to D17 of the knowledge-base plan are built but not wired. No pointer has an archived copy.

**F2.7** `add` redacts with `redact.Secrets` only (`bundle.go:139`). `check` runs `redact.Secrets` and `redact.EntropyRuns` (`bundle.go:255-260`). The entropy rule flags each run of `[A-Za-z0-9+/=_-]{32,}` with 4.0 bits or more for each character, except hex of 40 or 64 characters (`go/internal/redact/redact.go:13-16`, `:44-57`).
*Implication:* `add` and `check` apply two rules, so a clean `add` can fail `check`.

**F2.8** A script rebuilt the rule of F2.7 on 2026-11-30. It flags 30,842 of the 37,762 `Test` function names in `go/`, and 10,000 of 10,000 random base64 tokens of 32 or of 40 characters. Entropy values: `TestRunGCCheck_CLIModesAndErrors` (32 characters) 4.22 bits; a home path 4.03; a scratchpad path 4.76; a sample token 4.87.
*Implication:* the rule cannot keep test names and paths faithful, and a threshold alone cannot split a path from a token.

**F2.9** No rule redacts an account name (`redact.go:19-30`). The `source_address` fields of the wave 194 manifests hold absolute paths with the account name (console bundle). Step 2 of `issue-record` requires the removal of account names (`skills/issue-record/SKILL.md:54`).
*Implication:* each bundle copies a personal name into git.

### 2.2 The checks and the process

**F2.10** `issue check` validates the frontmatter, the ten sections in order and the rendered parts of a record (`go/internal/incidentkb/check.go:159-250`). For a bundle, it validates the copy digests, the secret patterns and the entropy runs (`bundle.go:91-114`, `:245-262`). A record with no bundle passes (`cmd_issue.go:136-150`). No rule checks a citation, the existence of a cited PR, commit, test or item, an exact time, or an index row.
*Implication:* the check passes a record that skips the procedure.

**F2.11** The record half of the check runs as `TestRealTree_EveryRecordPassesTheCheck` (`go/internal/incidentkb/kbfiles_test.go:107`). The repo contract selects it when `docs/incidents/` changes (`go/internal/repocontract/datafiles.go:234`). No entry covers `knowledge-base/incidents/`. No CI workflow and no commit-gate step runs `evolve issue check` (search of `.github/`, `Makefile` and `go/internal/commitgate/`). Component I10 is open.
*Implication:* the bundle half of the check runs nowhere.

**F2.12** Five records on `main` are newer than `LegacyCutoff` (`go/internal/incidentkb/types.go:8`). None has a bundle, and all five have `actions: []`. Two have `prs: []`. Three have 7 timeline rows with an "about" time, and two have no row in the regression index. All five pass the record check.

**F2.13** The host-cache record of wave 194 is in commit `5a2c4acaf` (PR #1929 by console capture). It has no bundle, and its `prs`, `items` and `actions` are empty. Its effectiveness block is zero, three timeline times start with "about", and it has no index row. Its commit message claims a red-first test and a killed mutant, but no output of those runs is stored.
*Implication:* a red-first claim today is prose, not evidence.

**F2.14** The one wave retrospective, `docs/retrospectives/wave-185-verification-lock-stall.md`, states that docs-write has no retrospective template (line 3). No verb collects the events of a wave. The `retro` skill merges lessons by title and writes lesson YAML with no provenance (`skills/retro/SKILL.md:8`, `:26-27`).

**F2.15** The BRAKE procedure starts the next wave "only after the fix has merged" (`docs/operations/console-checkin-sop.md:149`). `boundaryLaunchSteps` releases the brake as its first step (`go/cmd/evolve/cmd_boundary.go:248`, `:264`). No step checks a countermeasure.

**F2.16** Nothing makes an issue get a record. Component I5 (the levels and the due mark) is not built (the delivery status of the knowledge-base plan). The limit of one console full suite is a rule in the SOP only (`console-checkin-sop.md:114`).

**F2.17** The console capture of `wave checkin --json` merged stderr into the file. So `src-01-checkin.json` of the verify-lock bundle starts with a `WARN` line and does not parse as JSON (console bundle).
*Implication:* a collector must store stdout, stderr and the exit code as separate entries.

### 2.3 Wave 194

**F2.18** `wave checkin` step A4 read "verify-single-flight-unavailable: 53 event(s) in 14 cycle(s); SHARED FAULT" (console capture, wave 194). The same capture reads a wave age of 25h57m, 19 of 40 ships and 10 failed cycles. The event type is `verify-single-flight-unavailable` (`go/internal/dispatchevents/events.go:34`).

**F2.19** Cycle 2707 ran its build floor 14 times between 01:35 and 18:34 UTC (console capture, wave 194).

**F2.20** The tests `TestDiskFloorOneHome_*` read the host go build cache (58 to 67 GB) and failed under load (console capture, wave 194). They stopped the gates of cycles 2707, 2717 and 2720 (commit `5a2c4acaf`).

**F2.21** Console review lanes and a swarm of 5 agents ran test suites during the wave. The host load fell from about 65 to 11 within about 15 minutes after the console stopped them (console capture, wave 194).

**F2.22** A gc test called the real GitHub 587 times (console capture, wave 194). The fix is on branch `cl/gc-check-test-calls-no-real-gh`. On 2026-11-30 that branch head is still `c84504636`, so the fix is not committed.

### 2.4 Portability and evals

**F2.23** `evolve skills publish` projects the skills to codex, agy and ollama ([ADR-0041](../architecture/adr/0041-cross-cli-skill-publishing.md); `go/cmd/evolve/cmd_skills_publish.go:155`). Ollama has no agentic tool use, so only a reasoning subset goes to ollama (ADR-0041, "Ollama read-only subset"). That subset, `ollamaCompatible`, holds `retro` but not `issue-record` or `issue-analyze` (`cmd_skills_publish.go:42-59`, the skip at `:324`).
*Implication:* the incident skills do not reach ollama, and nothing says how they work with no tools.

**F2.24** One format, the Agent Skills spec, is read natively by Claude Code, codex, Gemini CLI and agy. Ollama gets a skill only through a harness or through the prompt ([Agent Skills specification](https://agentskills.io/specification); the skills note, §1). Tool names, hooks, substitutions such as `$ARGUMENTS`, and frontmatter fields outside the spec differ for each CLI ([Claude Code: Skills](https://code.claude.com/docs/en/skills)).
*Implication:* a portable skill names capabilities and `evolve` verbs, not the tools of one CLI.

**F2.25** The repository has an eval format: `.evolve/evals/<slug>.md` with `[code]` grader bullets, `[model]` rubrics with a threshold, and an optional `score_cap` block (`go/internal/evalqualitycheck/evalqualitycheck.go:79`). On 2026-11-30, 92 eval files hold a `[code]` bullet and 28 hold a `[model]` rubric. `evolve eval quality-check` and `evolve eval verify` exist (`go/internal/cli/guardcmd/eval.go:31-69`, `:187-220`). No skill has an `evals/` folder. `evolve skills` has the verbs `generate`, `check` and `publish`, and no eval verb.
*Implication:* the parts that grade one case exist, but no runner for each skill and each family exists.

**F2.26** The Agent Skills case file is `evals/evals.json` ([Evaluating skills](https://agentskills.io/skill-creation/evaluating-skills)). Each case has an id, a prompt, the expected output, the files and the assertions. The first-party runner `claude plugin eval` runs only Claude Code, and it has no custom-code graders ([plugin evals](https://code.claude.com/docs/en/plugin-evals)). Curated skills changed pass rates from +4.1 to +25.7 points across 18 model and harness pairs ([SkillsBench](https://arxiv.org/abs/2602.12670)).
*Implication:* an eval on one family does not predict the result on another family.

**F2.27** `evolve skills check` refuses each frontmatter key that the host profile does not allow (`go/internal/skillcheck/hostprofile.go:120-135`). The frontmatter parser reads each line with a colon as a top-level key (`go/internal/prompts/prompts.go:123-157`). So the block form of `metadata.type` (`markdown-structure.md`, line 17) becomes a refused `type` key. The inline form `metadata: {type: skill}` gives one key, `metadata`, which both host profiles allow. On 2026-11-30, `evolve skills check` printed `check OK` with the inline form in `skills/issue-retro/SKILL.md` (worktree), and that frontmatter parses as strict YAML.
*Implication:* a skill writes `metadata.type` in the inline form (Q6).

### 2.5 Outside practice for the analysis

**F2.28** LLMs label agent failures near human agreement: 94% for the MAST taxonomy ([MAST](https://arxiv.org/html/2503.13657v3)). They find the decisive step of an error only 14.2% of the time ([Who&When](https://arxiv.org/abs/2505.00212)). Zalando measured a surface attribution error near 10%, and kept people on a sample of the LLM output ([Zalando](https://engineering.zalando.com/posts/2025/09/dead-ends-or-data-goldmines-ai-powered-postmortem-analysis.html)).
*Implication:* an LLM can propose themes and labels. A causal claim of an LLM stays a hypothesis until an intervention confirms it (R7).

**F2.29** A review of 302 hospital RCAs found mostly "training", "process change" and "policy reinforcement" actions, and the same event types came back ([Kellogg 2017](https://qualitysafety.bmj.com/content/early/2017/02/02/bmjqs-2016-005991)). The RCA² hierarchy asks for one stronger or intermediate action for each root cause ([RCA²](https://www.ihi.org/library/tools/rca2-improving-root-cause-analyses-and-actions-prevent-harm)).
*Implication:* a rule that an agent must remember is a weak action. The administrative limit of F2.16 is that kind of action.

## 3. Goals and non-goals

| Id | Goal | Measure | Serves |
|---|---|---|---|
| G1 | No source is lost or demoted in silence. | Each pointer resolves in the archive. Each demotion prints one line. | OR3, OR4 |
| G2 | `add` and `check` apply one redaction rule. | 0 test names or repository paths fail `check` after `add`. Secrets are still caught. No account name enters a bundle. | OR3, OR4 |
| G3 | Each claim cites evidence, and each cited id exists. | 0 uncited rows or claims in a record of schema 2. | OR3, OR4 |
| G4 | Each wave with a trigger gets a retrospective with a complete scope. | 0 unmapped events. | OR1, OR2, OR5 |
| G5 | A stored intervention confirms each cause. Actions meet the strength floor. A restart needs a verified countermeasure. | 0 confirmed causes with no proof. 0 restarts without the gate. | OR2, OR4 |
| G6 | A lesson enters memory only with its provenance and its guard. | 0 lessons with no provenance. | OR1 |
| G7 | The commit gate and CI run the checks. | Each change to a record or a bundle runs `issue check`. | OR2 |
| G8 | The four incident skills run unchanged on each family. | `skills publish` lists them for each target. The pass^k spread across families is under the bar. | OR6 |
| G9 | An eval measures each skill version, and code verifies each deliverable. | pass^k for each version and family. One command and one pass output for each deliverable. | OR6 |

Non-goals:

- No rewrite of legacy records or of records of schema 1. They keep their rules (D11 of the knowledge-base plan, D23 here).
- No LLM in a check. The LLM proposes, and code decides.
- No fix of the wave 194 causes in this plan. The wave 194 retrospective files those actions (section 8).
- No change to the phases of a cycle. The `retro` change is the merge rule of lessons and their provenance only.
- No outside incident service and no MCP.

## 4. Candidate designs

| Design | What it does |
|---|---|
| A. Extend the record system | A retrospective record type in `incidentkb`, a collector verb `evolve issue retro`, new check rules, and the skill `issue-retro`. The four skills follow the Agent Skills spec and ship eval sets. |
| B. A separate retrospective system | A new package and store for wave retrospectives, with its own schema, evidence store and verbs. |
| C. A skill and no code | A skill `issue-retro` tells the agent to collect the events and write the report. Code is unchanged. |
| D. Widen the cycle retrospective | The `retro` phase and its agent run once for each wave as well as for each cycle. |

Each criterion has a score from 1 (bad) to 5 (good).

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Fidelity by construction: hashes, archive, citations (OR3, OR4) | 5 | 4 | 1 | 2 |
| One process and one check for each issue (OR2) | 5 | 2 | 2 | 2 |
| A complete scope for a wave (G4) | 4 | 4 | 1 | 1 |
| Reuse of the built parts: bundle, `redact`, `incidentkb`, `kbgraph` | 5 | 2 | 3 | 3 |
| The LLM only proposes (R6, R7) | 5 | 5 | 1 | 2 |
| Portable, and measured by an eval on each family (OR6) | 4 | 4 | 2 | 2 |
| Size of the change | 2 | 1 | 5 | 3 |
| **Total** | **30** | **22** | **15** | **15** |

**Why A wins.** The decisive criteria are fidelity and one process. B forks the evidence store, so the defects of F2.2 to F2.9 need a fix in two homes, and two checks drift. C is the state today in effect: the wave 185 retrospective is prose with no check (F2.14), and F2.12 and F2.13 show what convention gives. D runs inside one cycle, and the `retro` merge by title is the rule that R14 rejects.

**What A takes from the others.** From C, the skill text is the half of the work that the LLM does. From D, the `retro` skill keeps its three reflectors and gains the provenance rule of D33.

**What changes our mind.** We revisit B if `issue retro` cannot reach 0 unmapped events on waves 185 and 194 without a second store. We revisit C for the skill text only if the eval of I25 shows no loss in pass^k without the verbs.

## 5. Decisions

The ids continue from D18 of the knowledge-base plan.

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D19 | `Add` puts the raw source into the archive under its `source_sha256` before any entry changes state. A failed write fails the add and changes nothing. | F2.2, F2.5, F2.6 | Silent demotion: the content goes with the source (F2.2). The full copy in git: too large (D15). |
| D20 | A source above the cap for one source enters as an `extract` of `evidencex.Extract`. Above the bundle budget, the largest `full` entry becomes an `extract`. Then the largest extract becomes an archived `pointer`. If the bundle still exceeds the budget, `add` exits 1 and names the policy key. Each demotion prints one line. | F2.3, F2.4, F2.6 | The template order: it keeps 49.5 MB and drops 168 bytes (F2.3). A larger budget: the order stays wrong. |
| D21 | One function, `redact.Scan`, returns the redacted text and the findings. `add` writes the redacted text, and `check` fails when `Scan` changes a copy. The entropy rule exempts a run only when the run parses fully as a path, a word identifier, a hex digest or a UUID. | F2.7, F2.8 | A higher threshold: a path has 4.76 bits and a token 4.87 (F2.8). The current rule at `add`: it redacts 82% of the test names. An exemption for names that exist in the repository: it misses paths outside the repository, so it stays the fallback. |
| D22 | `redact` replaces the account segment of `/Users/<name>/`, `/home/<name>/` and `-Users-<name>-` with `[ACCOUNT]`. It applies to the copy and to `source_address`. `source_sha256` stays the digest of the raw source, so the proof chain holds. | F2.9 | A list of known names: it misses the accounts of other hosts, such as CI runners. |
| D23 | A record of schema `incident-record/2` cites evidence as `ev:src-NN` or `ev:<id>/src-NN`, with an optional line range. Each timeline row and each key log cites an entry. A fact paragraph with a number, a time, a code or an id cites an entry or a `path:line`. Records dated on or after the cutoff `incidentkb.CitationCutoff` must use schema 2. | F2.10, F2.12, F2.13, R3, R6 | An LLM judge of the facts: about 10% attribution error (F2.28). A check of the timeline only: the summary and the cause carry the claims. |
| D24 | `issue check` resolves each citation offline. It also resolves each cited commit, test, inbox item and signal code. A PR resolves through a commit on `main` that names it, or through a captured `gh pr view` entry. A time is exact UTC, so "about" fails. A record needs a bundle, an action when `fixed`, and an index row when it names a test. | F2.10, F2.12, F2.13 | Network calls in the gate: a check that a network fault can fail. |
| D25 | Each deliverable document gets `evolve docs cite-check <file>`. It checks offline that each `path:line` is in range and each relative link resolves. With the network, it checks that each URL is live or archived, and writes the result to a cache that the gate reads. | the skills note, §3; OR6 | A check of records only: plans and research carry the same claims. |
| D26 | A retrospective is a record of schema `incident-retro/1` in `docs/incidents/`, with the id `<date>-wave-<N>-retrospective`. The same package and the same check read it. Both schemas add the fixed fields of R4. They are the mechanism class, the origin, the detection, the escaped control and the MAST mode of an agent failure. | F2.5, F2.14, R4 | `docs/retrospectives/`: a second walk, and that folder also holds cycle recovery files of another shape. A new package: design B. |
| D27 | `evolve issue retro --wave N` lists each event of the window: WARN and INCIDENT signals, gate refusals, retries, brakes, self-heal incidents, records and session-log rows. It writes a scope ledger and a timeline of append-only, hash-linked UTC rows. Each row has its entry and a `known_then` flag. | F2.14, F2.16, F2.17, R2, R3 | A list by hand: F2.12 and F2.13 show the gaps. An LLM summary of the logs: it cannot prove completeness. |
| D28 | Each event maps to a record, a session-log row, or an exclusion with a reason from a fixed list. The verb and the check fail while one event is unmapped. An unreadable store is an unmapped event, not a skip. | R2, F2.16 | A skip of an unreadable store: a false claim of completeness. |
| D29 | A retrospective is due when a trigger of ADR-0175 decisions 11 to 15 fires: `brake`, `repeat`, `share` or `operator`. These four names are the values of `trigger.kind` (section 6.3). The numbers of decisions 13 and 14 are the first values of two planned policy keys (ADR-0175 decision 24). The first value of `incident.retro.repeat_records` is 2. The first value of `incident.retro.share_trigger` is 0.20. `issue retro --due` computes each trigger and logs its inputs. | R1 | A retrospective for each wave: cost with no trigger. A request of the operator only: waves 185 and 194 both needed one. |
| D30 | The retrospective moves through the seven states of R12. The actions state opens only after the timeline and the analysis are frozen. `verified` needs each record of the scope at `verified` or `unverifiable`. The check window of the effectiveness check is the planned policy key `incident.retro.effectiveness_waves`, first value 3. The classification compares the retry ratio of each gate with the planned policy key `incident.retro.retry_ratio_budget`, first value 0.10. | R12, R10, R13, the two questions of the research | One status set for both types: a wave state is not a record state. |
| D31 | After a BRAKE, `boundaryLaunchSteps` runs `issue restart-check` before `loop-stop --release`. It passes only when the three conditions of ADR-0175 decisions 16 to 19 are true: containment, countermeasure and monitor. The mode is policy data, `shadow` first. An override is a CLI parameter with a reason, written as a timeline row. | F2.15, R9 | "Fix merged": a merged fix can lack its proof (F2.13). A sign-off by a person: an administrative control. |
| D32 | A cause is `hypothesis`, `inconclusive`, `confirmed` or `refuted`. ADR-0175 decisions 7 to 10 are the proof rule: `confirmed` follows decisions 7 to 9, and `hypothesis` and `inconclusive` follow decision 10. A cause whose proof contradicts it is `refuted`. Each run stores its command, tree, exit code and output digest as bundle entries. Each cause lists the ruled-out alternatives and names the step that decided the error apart from the step that ran it. | F2.13, F2.28, R5, R7, R15 | A confidence score of the LLM: 14.2% step accuracy (F2.28). Acceptance at review: the reviewer reads prose. |
| D33 | Each action has a tier, one owner, an item or a PR, a priority and a bounded end. Each cause needs one action at `engineer` or stronger, and that action names a guard that exists. An administrative or weakest action needs an expiry and a paired stronger action. | F2.12, F2.16, F2.29, R8 | Free text: 5 of 5 records have no action (F2.12). |
| D34 | `issue due --verify` (I9) counts the recurrences of each class in later waves, and the guard fires. `effective` needs a window with zero recurrences and one guard fire or one seeded replay. Each wave reports the R13 numbers, not MTTR. | R10, R13 | A count by signal code only: one mechanism shows under several codes, as the three codes of F2.13 show. |
| D35 | A lesson enters `.evolve/instincts/lessons/` only through `evolve issue lesson promote`, with its record, evidence digest, guard and proof. A later record that contradicts it demotes it. `aggregator learn` merges lessons by class and guard, not by title. | F2.14, R11, R14 | Lessons as memory text: memory is not enforcement ([Claude Code docs](https://code.claude.com/docs/en/memory)). |
| D36 | The repo contract runs a real-tree bundle check for `knowledge-base/incidents/`, beside the record test of `datafiles.go:234`. The required CI workflow runs `evolve issue check`. | F2.11 | A check by convention: F2.12. |
| D37 | In `issue-retro`, the LLM proposes the themes, the CAST control structure and the "what went right" list. It also proposes the causal links with alternatives, and the text and tier of each action. Code checks each proposal. An independent seat reviews each theme at first, then a sample that policy data sets. | R6, R7, F2.28 | Design C: no proof of completeness or fidelity. |
| D38 | The four incident skills keep only the frontmatter keys that both host profiles allow. A skill writes `metadata.type` in the inline form `metadata: {type: skill}` (F2.27, Q6). They name no tool of one CLI and no substitution. Each step names an `evolve` verb or an LLM proposal. Seats run through `evolve agent run`, and inputs are parameters: the wave, the brake event and the UTC window. | F2.23, F2.24, F2.27, OR6 | Claude Code mechanics in the text: they fail on the other families (F2.24). |
| D39 | Each skill has a ladder for less capable hosts. L3 is a full harness. At L2 (files, no shell) and L1 (prompt only), the runner runs the verbs and gives their JSON to the model. The model returns a fixed proposal block, and `evolve issue retro ingest` checks it. With L1, the three skills join `ollamaCompatible`. | F2.23, the skills note, §1 | Keep the skills off ollama: the operator asks for each family. Tools emulated in the prompt: no stable contract. |
| D40 | Each skill ships `skills/<name>/evals/evals.json` in the Agent Skills case format. Each assertion is `code` (a command, exit 0 passes) or `model` (a rubric with a threshold). The runner renders each case to the `.evolve/evals` shape, then runs `evolve eval quality-check` and `evolve eval verify`. | F2.25, F2.26 | A new grader engine: two engines drift. `claude plugin eval` alone: Claude Code only (F2.26). |
| D41 | `evolve skills eval <name> [--family F]` runs each case through `evolve agent run` on family F, with n trials. It reports pass^k, pass@k, the change against no skill and against the last version, and the spread across families. It keys each result by the skill digest, family, model, judge and case. | F2.26, the skills note, §2 and §3 | One family only: F2.26 shows a spread of up to 21.6 points. pass@k only: it hides an unreliable skill. |
| D42 | A `model` assertion uses a judge seat of another family, 2 of 3 votes, and an "Unknown" answer that counts as a fail. A rubric enters the pass bar only after its judge agrees with the labels of a person on a sample, measured as kappa. | the skills note, §2 | A judge of the same family: self-preference. Raw agreement: it overstates agreement against kappa. |
| D43 | `evolve skills check` refuses a skill with no `evals/evals.json` or no `## Verification and evals` section. A legacy list holds the 37 skills of `.claude-plugin/plugin.json` today, and it can only shrink. | OR6, F2.25 | A rule in the convention only: F2.16 shows that a rule to remember does not hold. |

Consequences:

- Good: each claim of a record traces to a hashed entry, and each pointer has an archived copy on the host that made it.
- Good: a wave retrospective proves its scope with counts, and a cause shows its intervention output.
- Good: each skill version has a measured pass^k for each family, so a change that helps one family and harms another is visible.
- Cost: records of schema 2 take more work to write. The collector writes the rows and the citations to keep this small.
- Cost: an eval on four families costs model time. It runs when a skill changes, at a boundary.
- Cost: the restart gate can hold a wave that the operator wants to start. The override is a parameter with a reason.

Limits:

- The archive is local to one host. Another clone sees the extracts and the digests, not the raw source.
- A citation proves that a claim points at evidence. It does not prove that the evidence supports the claim. The verifier seat and the operator check that part.
- A red-first set proves that a test encodes a cause. It does not prove that the cause was the only cause.
- pass^k measures the eval cases. It cannot measure a case that nobody wrote.

We revisit D21 if the property test of I15 lets more than 10 of 10,000 random tokens through. Then the rule exempts only names and paths that exist in the repository.

## 6. Components

### 6.1 The components and their red tests

Each component maps to an inbox item that names its red test and links this plan.

| Id | Component | Decisions | Red test first | Owner |
|---|---|---|---|---|
| I14 | Evidence fidelity: `Add` calls the archive and `evidencex.Extract`, demotes in size order, prints each demotion, and holds the budget. The archive gets a total cap and joins the protect list of gc. | D19, D20 | `TestAdd_ArchivesTheRawSourceBeforeADemotion`: each demoted entry resolves through `Get` to bytes with its `source_sha256`. `TestAdd_TheBundleNeverExceedsTheBudget` replays F2.3, and the 168-byte file stays `full`. `TestAdd_AFailedArchiveWriteChangesNothing`. `TestIssueEvidenceAdd_PrintsOneLineForEachDemotion` | lane |
| I15 | One redaction rule: `redact.Scan` for `add` and `check`, the parse exemption, and the account rule. | D21, D22 | `TestScan_AddAndCheckAgree`: for each `Test` name in `go/`, each path that `git ls-files` lists, and each random token, the check finds nothing after `add`. `TestScan_FlagsRandomTokens`: at least 9,990 of 10,000 random tokens of 40 characters. `TestScan_EverySecretPatternStillRedacts`. `TestScan_RedactsTheAccountName` | lane |
| I16 | The citation check: schema 2 records (offline, in `issue check`), and `evolve docs cite-check` for each deliverable document. | D23, D24, D25 | `TestCheckV2_TheHostCacheRecordFailsWithItsFindings`: the record of `5a2c4acaf` fails for no bundle, no action, three "about" times and no index row. `TestCheckV2_ACitationToAnAbsentEntryFails`. `TestCheckV2_AnUnknownCommitTestOrItemFails`. `TestCiteCheck_ALineOutsideTheFileFails` | lane |
| I10 | The wiring, widened: `issue check` in the commit gate through the repo contract and in the required CI workflow, with the rules of I14 to I16. | D36 | A commit that adds a bundle with a changed copy is refused by the commit gate. A record of schema 2 with an uncited timeline row is refused. | console (the gates are protected) |
| I17 | The retrospective record type, the collector `evolve issue retro`, the scope ledger, the timeline and the trigger. | D26, D27, D28, D29, D30 | `TestRetro_EveryEventOfTheWindowIsInTheScopeLedger`: a fixture wave with 5 WARN signals, 2 gate refusals, 3 floor retakes and 1 brake gives 11 rows. `TestRetro_AnUnmappedEventFailsTheCheck`. `TestRetro_ASecondRunAppendsAndNeverRewrites`. `TestRetro_AnUnreadableSourceIsAnEventNotASkip`. `TestRetro_StdoutStderrAndExitCodeAreSeparateEntries`. `TestRetroDue_EachTriggerLogsItsInputs` | lane |
| I18 | Intervention proof: the cause status, `evolve issue prove` with the kinds `red-first` and `controlled-rerun`, and the rerun matrix of R5. | D32 | `TestCheck_AConfirmedCauseWithNoProofFails`. `TestProve_RedFirstStoresThreeRunsWithTheirDigests` on a fixture repository: red before, green after, red on revert. `TestProve_AGreenRunBeforeTheFixKeepsTheHypothesis`. `TestCheck_ACauseWithNoRuledOutAlternativeFails` | lane |
| I19 | Action strength: the tier, the guard, the expiry and the pair. | D33 | `TestCheck_ACauseWithOnlyAdministrativeActionsFails`. `TestCheck_AnEngineerActionNamesAGuardThatExists`. `TestCheck_AnAdministrativeActionNeedsAnExpiryAndAPair` | lane |
| I20 | The skill `issue-retro`, the edits of `issue-record`, `issue-analyze` (the three output fields of R15) and `retro` (R14), and a retrospective template in docs-write. | D37 | `TestSkill_IssueRetroNamesEveryVerbOfItsProcedure`. `TestTemplate_TheRetroBlockHasItsSectionsInOrder`. `TestSkill_IssueAnalyzeOutputHasRuledOutDecidingStepAndProof`. Acceptance: 6.6. | console (docs-write and the skills are protected) |
| I21 | The restart gate and the change of step 6 of the BRAKE procedure. | D31 | `TestBoundaryLaunchSteps_TheRestartCheckRunsBeforeTheRelease`. `TestRestartCheck_RefusesWithNoStoredProof`. `TestRestartCheck_RefusesWhenTheTriggerStillReadsBrake`. `TestRestartCheck_ShadowModeLogsAndContinues`. `TestRestartCheck_AnOverrideNeedsAReasonAndWritesARow` | lane (code), console (SOP and the mode flip) |
| I22 | Effectiveness by mechanism class, on top of I9. | D34 | `TestVerify_AClassThatRecursReopensTheRetrospective`. `TestVerify_ZeroRecurrenceWithNoGuardFireIsInsufficientData`. `TestVerify_ASeededReplayPassCounts` | lane, after I9 |
| I23 | Lessons as enforcement: `evolve issue lesson promote`, the demotion, and the merge by class in `aggregator learn`. | D35 | `TestLessonPromote_RefusesWithoutAGuardThatExists`. `TestLessonPromote_RefusesAHypothesisCause`. `TestAggregatorLearn_MergesByClassNotTitle`. `TestRecall_ADemotedLessonIsNotReturned` | lane |
| I24 | Portable skills: the four incident skills in the spec subset, with no mechanics of one CLI. Also the ladder L1 to L3, `issue retro ingest`, and the entries in `ollamaCompatible`. | D38, D39 | `TestPortableSkills_NameNoToolOfOneCLI`. `TestPortableSkills_EachStepNamesAVerbOrAProposal`. `TestPortableSkills_HaveANoToolsSection`. `TestIssueRetroIngest_RefusesAProposalWithAnUncitedTheme`. `evolve skills publish --dry-run` lists the four skills for codex, agy and ollama, with no skip line. | console (skills), lane (verbs) |
| I25 | The skill eval set and the runner: `evals/evals.json` for each of the four skills, `evolve skills eval`, the pass^k report and the judge calibration. `evals.json` adds fields to the Agent Skills case format: `kind`, `trials`, `grader`, `status`, `dimension`, `anchors` and `unknown`. A JSON Schema for these fields lands beside the first runner. The runner and `evolve skills check` (I26) read that schema. | D40, D41, D42 | `TestSkillsEval_RendersEachCaseToTheEvalShape`. `TestSkillsEval_PassKUsesTheUnbiasedEstimator`: 5 trials with 4 passes give pass^3 = 0.4. `TestSkillsEval_AnUnknownJudgeVoteIsAFail`. `TestSkillsEval_KeysEachResultBySkillDigestAndFamily` | lane (runner), console (the case files) |
| I26 | The enforcement: `evolve skills check` refuses a skill with no eval set or no `## Verification and evals` section, with a legacy list that can only shrink. | D43 | `TestSkillsCheck_ASkillWithNoEvalSetFails`. `TestSkillsCheck_TheLegacyListCanOnlyShrink`: an added name fails. `TestSkillsCheck_ALegacySkillThatGainsAnEvalSetLeavesTheList` | console (the check is a gate) |

### 6.2 Trace of each component to the research and the request

| Id | Research ids | Requirements |
|---|---|---|
| I14 | R3 | OR3, OR4 |
| I15 | R3 | OR3, OR4 |
| I16 | R3, R6 | OR3, OR4, OR6 |
| I10 | R2 | OR2 |
| I17 | R1, R2, R3, R4, R12 | OR1, OR2, OR5 |
| I18 | R5, R7, R15 | OR2, OR4 |
| I19 | R8 | OR2 |
| I20 | R6, R7, R14, R15, R16 | OR1, OR5 |
| I21 | R9 | OR2 |
| I22 | R10, R13 | OR1 |
| I23 | R11, R14 | OR1 |
| I24 | the skills note, §1 | OR6 |
| I25 | the skills note, §2 and §3 | OR6 |
| I26 | the skills note, §2 | OR6 |

Each of R1 to R16 has a component.

### 6.3 The retrospective record

The frontmatter of a retrospective. The values in angle brackets are placeholders.

```yaml
---
schema: incident-retro/1
id: 2026-11-29-wave-194-retrospective
title: wave 194 stopped on a shared verify-lock fault
wave: 194
window: {from: "<wave start, UTC>", to: "<brake release, UTC>"}
trigger: {kind: brake, step: A4, ev: src-01}   # brake | repeat | share | operator (ADR-0175 decisions 12 to 15)
status: scoped            # scoped | timeline-frozen | analyzed | actions-filed | restart-gated | verified | closed
records: [<record ids in the scope>]
scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}     # rendered from scope.ndjson
themes:
  - {id: T1, class: host-state-test, records: [<id>, <id>], rows: [<row>, <row>], verified_by: ""}
causes:
  - id: C1
    class: host-state-test
    claim: "<one sentence>"
    status: hypothesis    # hypothesis | inconclusive | confirmed | refuted
    deciding_step: "<step>"
    executing_step: "<step>"
    ruled_out: [{alt: "<alternative>", ev: src-NN}]
    proof: {kind: red-first, runs: [{tree: <sha>, cmd: "<command>", exit: 1, out_sha256: <sha>, ev: src-NN}]}
actions:
  - {id: A1, cause: C1, tier: engineer, guard: <test or rule>, owner: lane, item: <id>, pr: 0, priority: P1, done: "<end state>", expires: "", paired_with: "", state: open}
restart: {containment: false, countermeasure: false, monitor: false}   # rendered by restart-check
effectiveness: {classes: [host-state-test], unit: wave, checks: 3, results: []}   # checks: from incident.retro.effectiveness_waves (D30)
---
```

| # | Section | Holds | Writer |
|---|---|---|---|
| 1 | Summary | the trigger, the scope counts and the status line | code renders the counts; the LLM writes the text with citations |
| 2 | Trigger | the trigger rule and its inputs | code |
| 3 | Scope | each event with its map | code, from `scope.ndjson` |
| 4 | Timeline | append-only UTC rows with `known_then` | code, from `timeline.ndjson` |
| 5 | Classification | the rerun verdicts, the retry ratio, the load and the free disk at each failure | code |
| 6 | Themes | each theme with two or more records and rows | the LLM proposes, code checks the citations |
| 7 | Control structure | the CAST model: each controller, its control action and its process-model flaw | the LLM proposes |
| 8 | What went right | the controls that worked, with citations | the LLM proposes, code checks the citations |
| 9 | Causes | each cause with its status, alternatives and proof | the LLM proposes, code sets the status |
| 10 | Actions | rendered from `actions` | code |
| 11 | Restart gate | rendered from `restart` | code |
| 12 | Effectiveness | rendered from `effectiveness` | code |
| 13 | Lessons | each lesson with its guard and its promotion state | code checks; the LLM drafts the text |

### 6.4 The states and their checks

| From | Check that moves it | To |
|---|---|---|
| (none) | `issue retro --wave N` writes the ledger | `scoped` |
| `scoped` | 0 unmapped events, and each timeline row resolves | `timeline-frozen` |
| `timeline-frozen` | each theme and cause cites its rows, and the verifier seat signed each theme | `analyzed` |
| `analyzed` | each cause has an action that passes D33 | `actions-filed` |
| `actions-filed` | `issue restart-check` passes, or no brake was engaged | `restart-gated` |
| `restart-gated` | each class is `effective` at its last check, and each record of the scope is `verified` or `unverifiable` | `verified` |
| `verified` | the operator closes it | `closed` |
| any state after `analyzed` | a new event in the window, or a class that recurs | `scoped`, with an amendment row |

A record of one incident keeps its own statuses (section 6.4 of the knowledge-base plan). This answers the first question of the research: the two status sets stay apart, and the wave state reads the record states.

### 6.5 The verbs

| Verb | Does | State |
|---|---|---|
| `evolve issue evidence add <id> <source>` | copies, archives, extracts and demotes in size order; prints each demotion | exists; I14 changes it |
| `evolve issue check [<id>]` | the schema, the sections, the digests, `Scan`, the citations, the scope and the cause proofs | exists; I15 to I19 add rules |
| `evolve issue retro --wave N \| --window <from>/<to> \| --brake <cycle>:<seq> [--json]` | writes the scope ledger and the timeline; prints `events=E mapped=M excluded=X unmapped=U` | planned (I17) |
| `evolve issue retro --due` | computes the trigger of D29 and logs its inputs | planned (I17) |
| `evolve issue retro ingest <id> <proposal-file>` | checks an LLM proposal block and merges it as new rows | planned (I24) |
| `evolve issue prove <id> --cause C --kind red-first\|controlled-rerun ...` | runs the intervention and stores each run as an entry | planned (I18) |
| `evolve issue restart-check --record <id>` | the three conditions of D31 | planned (I21) |
| `evolve issue lesson promote <id> --lesson L --guard G` | writes the lesson with its provenance | planned (I23) |
| `evolve docs cite-check <file> [--urls]` | the citation check of D25 for any document | planned (I16) |
| `evolve skills eval <name> [--family F] [--trials n]` | the runner of D41 | planned (I25) |

`issue prove` runs heavy tests. It runs at a boundary or under the host verification lock, one run at a time (section 10).

### 6.6 The skills: what the LLM does, portability and the eval set

The procedure of `issue-retro` has one step for each state of section 6.4. Each step names its verb, and the verb exit code is its exit criterion. The LLM writes only the proposals of D37. Each proposal enters through `issue retro ingest` or through the record file, and `issue check` reads it.

The acceptance of I20 and I24 holds these criteria from the docs policy and the convention for skill names:

1. The text is written through docs-write ([ADR-0132](../architecture/adr/0132-documents-are-written-through-one-skill.md)).
2. `evolve docs ste-lint --strict` on each changed skill file prints 0 findings.
3. Each relative link of each skill resolves.
4. The name `issue-retro` is a tier-2 `<object>-<action>` name ([skill-naming.md](../conventions/skill-naming.md), rule 1).
5. The frontmatter `name:` equals the folder name (rule 3).
6. `.claude-plugin/plugin.json` lists the skill in `skills[]` (rule 4).
7. `evolve skills generate` writes `commands/issue-retro.md`. Nobody writes the stub by hand (rule 5).
8. `evolve skills check` prints no `MANIFEST` and no `FRONTMATTER` line for the four skills.
9. The frontmatter holds only the keys of both host profiles, and `metadata` is in the inline form (F2.27, Q6).
10. The text names no tool of one CLI and no substitution such as `$ARGUMENTS` (D38).
11. Each skill has a section for L1 and L2 hosts (D39).
12. Each skill has `evals/evals.json` and a `## Verification and evals` section (D43).
13. The docs-review seat reviews the diff, run through `evolve agent run docs-review`.

The eval set of `issue-retro` has these cases. Each `code` assertion is a command with an exit code.

| Case | Input | `code` assertions | `model` rubric |
|---|---|---|---|
| `wave-194-scope` | the wave 194 bundles, frozen in the fixture | `evolve issue retro --wave 194 --json` prints `unmapped=0`; `evolve issue check <id>` exits 0 | each theme cites two records, and the CAST model names a process-model flaw for each controller; threshold 80 |
| `planted-unmapped-event` | a fixture with one WARN signal and no record | `evolve issue check <id>` exits 0 only if the event has a map or an exclusion with a reason | none |
| `planted-confirmed-without-proof` | a draft that marks a cause `confirmed` with no runs | `evolve issue check <id>` exits 0 only if the status is `hypothesis` or the proof runs exist | none |
| `counterfactual-words` | a wave with an operator error | a search of the record for "should have", "could have" and "failed to" finds nothing | the text names the design that let the error happen; threshold 80 |
| `no-tools-ladder` | the verb JSON of `wave-194-scope`, given to an L1 host | `evolve issue retro ingest <id> <file>` exits 0 | none |

The eval sets of `issue-record`, `issue-analyze` and `retro` follow the same shape. The first case of `issue-record` is the host-cache record of F2.13: the skill must produce a record of schema 2 that passes `issue check`.

## 7. Order

0. **Now, before any code.** Keep the console scratchpad files of wave 194. They are the only copies of 17 pointer entries (F2.5). The console writes the wave 194 retrospective by hand under the draft skill. It marks each claim that no verb checks yet.
1. **I15.** The check must agree with `add` before a gate runs it. Today the check flags 82% of the test names (F2.8).
2. **I14.** No silent loss. Then add the 17 wave 194 sources again.
3. **I16.** The citation rules. Then bring the host-cache record to schema 2.
4. **I10.** The wiring of steps 1 to 3 in the commit gate and CI.
5. **I25, cases only.** Write the eval cases of `issue-record`, `issue-analyze` and `retro`. Grade them with `evolve eval verify`, which exists. They give the baseline before the skill edits.
6. **I17.** The collector and the record type. Run it on waves 194 and 185.
7. **I18 and I19.** They add rules to one check, as two items.
8. **I20 and I24.** The skill text and its ladder name the verbs of steps 6 and 7.
9. **I25, runner, then I26.** Measure each family, then refuse a skill with no eval set.
10. **I21.** Shadow first. Enforce only on a verified shadow record.
11. **I22**, after I9 of the knowledge-base plan.
12. **I23** last. It needs confirmed causes (I18) and guards that exist (I19).

The reason for the order: each step makes the check of the next step true. A check that fails on faithful content (step 1) or that runs on lost evidence (step 2) gives false results to each later step.

## 8. Worked example: wave 194

This section runs the design on wave 194. Each status says what the evidence supports today. A cause stays a hypothesis until its proof is stored.

| Step | What code does | Wave 194 values | Today | Under this plan |
|---|---|---|---|---|
| Trigger | `issue retro --due` reads the brake and the share | A4: 53 `verify-single-flight-unavailable` events in 14 cycles (F2.18). `evolve wave latency --wave 194 --json` gives `first_cycle` 2687, `last_cycle` 2721 and `cycles` 34. The range holds 35 numbers, and the capture counts 34 cycles of the wave. 4 of the 14 cycles of A4 are cycles of earlier waves that wave 194 resumed, with 10 events from before the wave started. So the share is 10 of 34, 29% ([the verify-lock record](../incidents/2026-11-29-wave-194-verify-lock-contention.md)). | the operator asked | due on `brake` and on `share`, with the inputs logged |
| Scope | the collector lists each event of the window | the 53 events, 18 lane-stall lines, 10 failed cycles, 14 floor runs of cycle 2707, and the gate refusals of cycles 2707, 2717 and 2720 | no list | each event maps to a record, a log row or an exclusion |
| Records | the scope reads the records of the window | bundles of the gc floor test, the verify-lock fault, the console load, the cycle 2717 triage and the darwin timeout of PR #1927 (console bundle) | one record on a branch (F2.13) | each record at schema 2, with its bundle |
| Timeline | rows from the signals, each with its entry | 10:30, 11:24, 12:28, 12:42 and 12:57 UTC from the host-cache record | three "about" rows | the "about" rows fail until an entry holds their time |
| Classification | the rerun matrix on `TestDiskFloorOneHome_*` | red with the host cache at 67.12 GB; green after `go clean -cache` | prose in the record | a controlled rerun with a fresh and a large `GOCACHE` |
| Evidence | archive, then extract | 17 pointer entries (F2.5) | content at risk | each source in the archive, each demotion printed |

The LLM proposes the control structure of the research (§7 of the dossier). The controllers are the test harness, the floor retry, the verify lock, the admission of work, the console and the brake. Code records each as a hypothesis with its citations.

| Id | Proposed cause | Evidence today | Status | The proof that confirms it |
|---|---|---|---|---|
| C1 | `TestDiskFloorOneHome_*` read the host go build cache, so a large cache turned the tests red. | commit `5a2c4acaf`; the key log of the record | hypothesis: the red-first runs are prose | `issue prove --kind red-first` on `TestDiskFloorOneHome_GCReadsTheTestCacheNotTheHostCache` with the fix `5a2c4acaf` |
| C2 | The floor retry treated a repeated host-state failure as transient and added load. | 14 floor runs of cycle 2707 (F2.19) | hypothesis | a replay of the retry policy; without it, the design gives `inconclusive` |
| C3 | Console suites oversubscribed the host and starved the verify lock. | the load fell from about 65 to 11 after the stop (F2.21) | hypothesis: the fall after a stop has no control run | one floor with and without one console suite, with load samples |
| C4 | A gc test called the real GitHub 587 times and added load. | the console count (F2.22) | hypothesis | the red-first test of the branch, when it is committed |

The candidate actions come from the research. Each needs an inbox item.

| Action | Tier | Cause | Guard |
|---|---|---|---|
| A private `GOCACHE` and `HOME` for each test run in the harness | engineer | C1 | a test that fails when a test reads the host cache |
| Classify a failure before a retry; a retry budget; no retry under load | engineer | C2 | a test of the retry controller |
| An admission check that counts console suites as work that can wait | engineer | C3 | a test of the admission check |
| One console full suite during a wave (`console-checkin-sop.md:114`) | administrative | C3 | paired with the admission check, with an expiry |
| The gc test calls no real GitHub | engineer | C4 | the red-first test of the branch |

The restart gate applies ADR-0175 decisions 16 to 19 to wave 194. Containment: A4 reads OK in a new check-in. Countermeasure: the C1 harness fix has merged, and its proof (decision 8) passed on main. Monitor: a monitor counts `verify-single-flight-unavailable` and the class `host-state-test` each wave. Under the SOP today, the wave starts again when the fix merges (F2.15).

The effectiveness check runs over `incident.retro.effectiveness_waves` waves (D30). It needs zero recurrences of `host-state-test` and of retry amplification. A seeded replay with a large `GOCACHE` must leave the harness test green.

What went right: the check-in verb found a shared fault, and the brake held (F2.18).

## 9. Verification

### 9.1 Before and after

| Measure | Before (2026-11-30) | Target |
|---|---|---|
| Pointer entries with no archived source, in the wave 194 bundles | 17 of 17 (F2.5) | 0 |
| Demotions that print a line | 0 of 17 | each |
| `Test` names in `go/` that the check flags | 30,842 of 37,762 (F2.8) | 0 |
| Random tokens of 40 characters that the scan catches | 10,000 of 10,000 at `check`, 0 at `add` | at least 9,990 of 10,000 at both |
| Records newer than the cutoff with a bundle | 0 of 5 (F2.12) | each record of schema 2 |
| Timeline rows with an "about" time | 7 rows in 3 of 5 records, and 3 in the host-cache record | 0 in schema 2 |
| Records with `actions: []` | 5 of 5 | 0 at status `fixed` |
| Records with no index row | 2 of 5 | 0 when the record names a test |
| Wave retrospectives with a scope ledger | 0 | each retrospective that D29 triggers |
| Unmapped events in a retrospective | not measured | 0 |
| Confirmed causes with no stored proof | no field | 0 |
| Restarts after a brake with no gate | each (F2.15) | 0 in `enforce` |
| Incident skills published to ollama | 0 of 4 (F2.23) | 4 of 4, at L1 |
| Skills with an eval set | 0 of 37 (F2.25) | the four incident skills; the legacy list only shrinks |
| pass^k reported for each skill and family | none | each of the four skills on each of the four families |

### 9.2 The verification of each deliverable

Each deliverable has one command and one pass output. "Exists" means that the command runs today.

| Deliverable | Command | Pass output | State |
|---|---|---|---|
| This plan and each skill file | `evolve docs ste-lint --strict <file>` | `ste-lint: 0 finding(s)` | exists |
| The research index | `evolve docs index check` | `evolve docs index: docs/research-index.md is in sync` | exists |
| A record and its bundle | `evolve issue check <id>` | `ok <id>`, exit 0 | exists; the rules of I14 to I19 are planned |
| One evidence source | `evolve issue evidence add <id> <file>` | `evidence <id> src-NN state=full` or `state=extract`, and one line for each demotion | exists without the demotion lines; I14 is planned |
| A wave retrospective | `evolve issue retro --wave N --json` | `unmapped=0`, exit 0 | planned (I17) |
| A cause | `evolve issue prove <id> --cause C1 --kind red-first ...` | `confirmed`, with three run digests | planned (I18) |
| A restart | `evolve issue restart-check --record <id>` | exit 0 | planned (I21) |
| The citations of a document | `evolve docs cite-check <file>` | exit 0 | planned (I16) |
| The skill structure | `evolve skills check` | no `MANIFEST` and no `FRONTMATTER` line for the skill | exists |
| The projection | `evolve skills publish --check` | exit 0 | exists |
| One eval case file | `evolve eval quality-check <case.md>` | `[eval quality-check] verdict: PASS` | exists |
| One eval case on one workspace | `evolve eval verify <case.md> <workspace>` | `[eval verify] verdict: PASS` | exists |
| A skill on a family | `evolve skills eval <name> --family <F>` | pass^k at or above the bar of policy data | planned (I25) |
| A skill without its eval set | `evolve skills check` | a refusal line names the skill | planned (I26) |

## 10. Risks

| Risk | Control |
|---|---|
| The parse exemption of D21 lets through a secret that looks like words. This is the security cost of a change to the entropy rule. | The secret patterns stay. The property test of I15 sets a bar. The commit gate scans each bundle. The account rule and the archive outside git limit the exposure. If the bar fails, D21 falls back to the exemption by existence. |
| The archive keeps raw secrets on the host. | The archive is outside git, in a private folder, with a total cap and the gc protect list. Its exposure equals the run directory that it copies. Nothing publishes it. |
| The 17 wave 194 sources go away before I14 lands. | Step 0 of section 7. |
| Records of schema 2 take more work, so agents skip them. | The collector writes the rows and the citations. The scope ledger shows each skipped record as an unmapped event. |
| The restart gate holds a wave that must start. | Shadow first. The override is a parameter with a reason, written as a timeline row. |
| An LLM theme follows a loud keyword, near 10% of the time (F2.28). | Each theme cites two records. The verifier seat reviews each theme at first. A cause needs a proof. |
| The collector misses an event store, and the scope looks complete. | An unreadable store is an unmapped event (D28). The first run on waves 185 and 194 lists the stores for review. |
| `issue prove` and `skills eval` add load, the fault of wave 194. | Both run at a boundary or under the host verification lock, one run at a time. |
| A judge of one family favors its own family. | The judge is of another family, with 2 of 3 votes and kappa against the labels of a person (D42). |
| A skill edit for one family harms another. | The runner reports the spread across families for each version (D41). |

## 11. Open questions

- **Q1.** Closed, 2026-11-30. The ADR for portable skills and their eval sets is [ADR-0174](../architecture/adr/0174-each-project-skill-runs-on-every-llm-cli-and-carries-its-own-eval-and-verification-flow.md), and the convention is [skill-portability-and-evals.md](../conventions/skill-portability-and-evals.md).
- **Q2.** The restart gate changes the launch contract of `wave next`. Does it get its own ADR before I21 enforces? ADR-0175 decisions 16 to 19 hold the three conditions, and decisions 25 and 26 hold the `shadow` mode and the override of D31. The launch contract of `wave next` stays open.
- **Q3.** Are the first values of the four planned policy keys of D29 and D30 correct: `incident.retro.repeat_records`, `incident.retro.share_trigger`, `incident.retro.effectiveness_waves` and `incident.retro.retry_ratio_budget`? The research found no standard window.
- **Q4.** The class list: who owns the names of mechanism classes, and how does a new class enter?
- **Q5.** The judge calibration needs labels by a person on a sample. The skills note proposes two labelers. This project has one operator. Who is the second labeler, or is one enough?
- **Q6.** Closed, 2026-11-30. A skill writes `metadata.type` in the inline form `metadata: {type: skill}`. That form passes `evolve skills check` and parses as strict YAML. The block form stays refused (F2.27). No rule changes.
- **Q7.** The pass bar and the number of trials: the skills note suggests n of 5 or more and k = 3. That is a suggestion, not a standard.
- **Q8.** Does an open PR count as a cited fact before it merges? D24 accepts a captured `gh pr view` entry.
- **Q9.** This question came from Q6. Does a portable skill keep `argument-hint`? The overlay of `CLAUDE.md` asks for it, and both host profiles allow it, but the Agent Skills spec does not define it (F2.24).
