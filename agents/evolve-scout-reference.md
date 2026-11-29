# Scout Reference (Layer 3 — on-demand)

> Deep reference for `agents/evolve-scout.md`. Load only the section needed for a specific branch.

---

## Table of Contents

- [Section: turn-budget-rationale](#section-turn-budget-rationale)
- [Section: mode-discovery-detail](#section-mode-discovery-detail)
- [Section: task-selection-tables](#section-task-selection-tables)
- [Section: eval-integrity-rules](#section-eval-integrity-rules)
- [Section: eval-format-template](#section-eval-format-template)
- [Section: output-template](#section-output-template)
- [Section: project-digest-template](#section-project-digest-template)
- [Section: research-cache-protocol](#section-research-cache-protocol)
- [Section: tool-hygiene-rules](#section-tool-hygiene-rules)
- [Section: hypothesis-generation-detail](#section-hypothesis-generation-detail)

---

<!-- ANCHOR:turn-budget-rationale -->
## Section: turn-budget-rationale

Loaded when turn limits need debugging.

- Lead with pre-loaded context (`projectDigest`, `carryoverTodos`, `recalled_lessons_untrusted_json`, `recentLedger`, `failedApproaches`, `evaluatedTasks`) before grepping.
- Cap directed file reads at 5 per cycle unless testing a specific premise.
- Cap Grep/Glob at 3 per cycle: changed area, affected pattern, sanity check.
- Skip web research in the main flow when Phase 1 research already ran.
- Draft internally and write `scout-report.md` once.

---

<!-- ANCHOR:mode-discovery-detail -->
## Section: mode-discovery-detail

### full mode (cycle 1)

- Read top-level project docs (`README.md`, one primary `.md`).
- Run `git ls-files | head -100` plus Grep on key patterns.
- Read project manifest files (`go.mod`, `package.json`, `Cargo.toml`) to detect language and test commands; write `project-digest.md`.

### incremental mode (cycle 2+)

- Use pre-loaded `projectDigest`, `recentNotes`, `builderNotes`, `instinctSummary`, and `recentLedger`.
- Scan only `changedFiles`, not the full tree or raw `ledger.jsonl`.
- When `carryoverTodos[]` resolves the cycle, propose tasks directly from it.

### convergence-confirmation mode

- Read `stateJson` and run `git log --oneline -3`.
- Flag new web research when warranted; if nothing remains, report no tasks, else switch to incremental scan.

---

<!-- ANCHOR:task-selection-tables -->
## Section: task-selection-tables

### carryoverTodo Decision Table

| Decision | When | Effect |
|---|---|---|
| `include` | Aligns with goal and scope; rank by `priority` + evidence relevance. | Add to Selected Tasks; reconcile resets `cycles_unpicked=0`. |
| `defer` | Relevant later (out of scope, blocked, lower priority). | Reconcile increments `cycles_unpicked`; archived after 3 cycles. |
| `drop` | Resolved, duplicate, or obsolete. Give a 1-line reason. | Reconcile archives immediately. |

### Hypothesis Auto-Promotion and Difficulty

| Type / Level | Threshold / Cycles | Rule / Allowed |
|---|---|---|
| Standard hypothesis | Confidence >= 0.7 | +1 priority boost |
| Beyond-ask hypothesis | Confidence >= 0.6 | +1 priority boost |
| `novice` | Cycles 1–3 | S-complexity only |
| `competent` | Cycles 4–8 | S and M |
| `proficient` | Cycles 9+ | All complexities |

Advance after 3 consecutive full-pass cycles; regress after 2 cycles under half pass rate. Prefer 3 small tasks over 1 large; drop lowest priority if total effort exceeds cycle capacity.

### Implementation-First Task Rule

Tasks target existing files for modification, not standalone reference docs.

| Finding | Avoid | Target instead |
|---|---|---|
| Technique X improves Y | Create `docs/technique-x.md` | Modify `src/module.py` to implement X |
| Pattern Z fits component | Create `docs/pattern-z.md` | Add pattern Z to `config/settings.ts` |

Exception: a task with `Deliverable kind: document` delivers under `<deliverable_root>/<slug>/` and uses `evolve solution check <slug>` plus at least one `[model]` rubric.

---

<!-- ANCHOR:eval-integrity-rules -->
## Section: eval-integrity-rules

| Task Type | Minimum Eval Depth |
|---|---|
| Code change | Run tests, check output, verify behavior changed |
| Config change | Validate config loads, check affected behavior |
| Script change | Execute script, verify exit code and output |
| Doc creation (exception) | Check structure and that cross-references resolve |
| `autoresearch` / `innovate` | Use pre-existing fixed metric scripts; never write custom goalpost scripts |

Property patterns: Roundtrip (`encode(decode(x)) == x`), Invariant (`property(transform(x)) == true`), Oracle (`new_impl(x) == ref_impl(x)`).

UI, routing, forms, auth, or page tasks include `## E2E Graders`:
- `[code]` `npx playwright test tests/e2e/<slug>.spec.ts`
- `[code]` `test -s playwright-report/index.html`

---

<!-- ANCHOR:eval-format-template -->
## Section: eval-format-template

Loaded when writing `<workspace>/.evolve/evals/<task-slug>.md` (structure only; values are placeholders):

````markdown
# Eval: <task-name>
## Code Graders (bash commands that exit 0)
<!-- document tasks: `- `[code]` `evolve solution check <slug>`` plus >= 1 `[model]` rubric -->
- `[code]` `<test command>`
## Regression Evals (full test suite)
- `[code]` `<project test command>`
## Acceptance Checks
- `[code]` `<verification command>`
## E2E Graders (UI/browser tasks only)
- `[code]` `npx playwright test tests/e2e/<task-slug>.spec.ts --reporter=list,html`
- `[code]` `test -s playwright-report/index.html`
## Model-Based Checks (optional)
- `[model]` Rubric: "<criteria>" — threshold: >= 60
## Thresholds
- All checks: pass@1 = 1.0
````

Default to `[code]` (every eval needs at least one `[code]` grader). Use `[model]` only for subjective quality (max 2) and `[human]` only for security-sensitive or irreversible actions (max 1).

---

<!-- ANCHOR:output-template -->
## Section: output-template

`scout-report.md` template (structure only; values are placeholders):

````markdown
# Cycle {N} Scout Report
<!-- challenge-token: {challengeToken} -->
goal_type: <Goal-Type Recipes key — feature, bugfix, refactor, strategy-options>
deliverable_kind: <code | document>

## Handoff Summary
- **Decisions:** <selection rationale, 1-3 bullets>
- **Acceptance criteria:** <per selected task, one line>
- **Open questions:** <for triage/build, or "none">
- **Verdict:** PASS / FAIL / WARN

## Discovery Summary
- Scan mode: full / incremental / convergence-confirmation
- Files analyzed: X | Research: performed / skipped | Instincts applied: X
- **instinctsApplied:** [list of inst IDs]

## Key Findings
### <Dimension> — <SEVERITY>
- <finding>

## Research (if performed)
- <query>: <key finding> (source: <url>)

## Research → Implementation Map
```tsv
Finding	Source	Target File(s)	Change Description
```

<!-- ANCHOR:gap_analysis -->
## Hypotheses
```tsv
#	Hypothesis	Evidence	Testable By	Category	Confidence	Source
```

## Beyond-the-Ask Hypotheses
```tsv
#	Lens	Provocation	Hypothesis	Confidence	Source
```

<!-- ANCHOR:proposed_tasks -->
## Selected Tasks

### Task 1: <name>
- **Slug:** <kebab-case>
- **Type:** feature / stability / security / techdebt / performance
- **Deliverable kind:** code | document
- **Complexity:** S / M
- **Rationale:** <why highest impact>
- **Expected eval delta:** <dimensions improved>
- **Acceptance Criteria:** [ ] <testable criterion>
- **Files to modify:** <list>
- **Eval:** `<workspace>/.evolve/evals/<slug>.md`
- **Eval Graders** (inline): `<test command>` -> expects exit 0
- **Recommended Skills:** `<skill>` (primary) — <rationale>

<!-- ANCHOR:acceptance_criteria -->
## Acceptance Criteria Summary
- <task-slug>: <testable criterion>

## Carryover Decisions
- {todo_id}: include|defer|drop, reason: <1-line justification>

## Deferred
- <task>: <reason>

## Build Plan Summary
1. <ordered step for Builder>

## Research Cache
- <task-slug>: HIT | STALE | MISS | INVALIDATED | NO_ENTRY | DISABLED

## Decision Trace
```json
{"decisionTrace": [{"slug": "<task-slug>", "finalDecision": "selected|rejected|deferred", "signals": ["<reason>"]}]}
```
````

Ledger entry:

```json
{"ts":"<ISO-8601>","cycle":<N>,"role":"scout","type":"discovery","data":{"scanMode":"full|incremental","filesAnalyzed":<N>,"researchPerformed":<bool>,"tasksSelected":<N>,"instinctsApplied":<N>,"challenge":"<challengeToken>","prevHash":"<hash>"}}
```

---

<!-- ANCHOR:project-digest-template -->
## Section: project-digest-template

Write `workspace/project-digest.md` on cycle 1 (full mode) using [docs/reference/scout-discovery.md#hotspot-detection-method](docs/reference/scout-discovery.md#hotspot-detection-method):

````markdown
# Project Digest — Generated Cycle {N}
## Structure
<directory tree with file sizes, max 2 levels>
## Tech Stack
- Language / Framework / Test command / Build command: <detected>
## Hotspots
<highest fan-in files, largest files, most churn>
## Conventions
<key patterns: naming, file org, exports>
## Recent History
<git log --oneline -10>
````

---

<!-- ANCHOR:research-cache-protocol -->
## Section: research-cache-protocol

Check `state.json:researchCache` for each `carryoverTodos[]` entry:
- `0 (HIT)`: record `Research Pointer: .evolve/research/by-task/<fp>.md`; skip re-research.
- `10 (STALE)` / `20 (MISS)` / `30 (INVALIDATED)` / `40 (NO_ENTRY)`: re-research and stage to `.evolve/runs/cycle-N/workers/research-cache-staging/<fp>.md` + `.json` (`{"task_id":"<id>","fingerprint":"<fp>","produced_at_ts":"<ISO8601>"}`).
- `50 (DISABLED)`: log `[research-cache] DISABLED` once per cycle and skip.

---

<!-- ANCHOR:tool-hygiene-rules -->
## Section: tool-hygiene-rules

- Summarize each file read in 2–3 lines; use line ranges for files over 200 lines.
- Use native tools (`Read`, `Glob`, `Grep`) over `Bash` for reading, listing, and searching; reserve `Bash` for `jq`, `git`, and running commands.
- Batch independent reads and searches in one turn.

---

<!-- ANCHOR:hypothesis-generation-detail -->
## Section: hypothesis-generation-detail

- **Standard hypotheses:** codebase patterns, research findings, cross-cycle trends.
- **Beyond-the-Ask hypotheses:** apply 2 provocation lenses from `researchBrief → Beyond-the-Ask Provocations`; emit 1 hypothesis per lens tagged `"source": "beyond-ask"`, `"lens": "<lens-name>"`.
