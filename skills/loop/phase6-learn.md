> Read this file when orchestrating Phase 6 (LEARN). Covers workspace archival, instinct extraction and graduation, memory consolidation, operator check, and context management.
>
> All command examples in this file use the native `evolve <subcommand>` CLI (v12.1+).

## Contents
- [Workspace Archival](#phase-6-learn-orchestrator-inline--operator) — copy workspace to history
- [Memory Consolidation Check](#memory-consolidation-check) — trigger conditions
- [Instinct Citation Collection](#instinct-citation-collection) — confidence updates from applied instincts
- [Instinct Extraction](#instinct-extraction) — pattern identification, YAML format, categories
- [Eval-Delta Prediction Tracking](#eval-delta-prediction-tracking) — Scout prediction calibration
- [Step-Level Process Reward Analysis](#step-level-process-reward-analysis) — Builder confidence cross-validation
- [Instinct Graduation](#instinct-graduation) — promotion to mandatory guidance
- [Counterfactual & Operator](#counterfactual--operator) — accuracy review, operator launch, notes
- [Meta-Cycle Dispatch](#meta-cycle-self-improvement-every-5-cycles) — conditional Phase 7
- [Context Checkpoint](#context-checkpoint-compaction-anchor) — handoff file, exit conditions

# Evolve Loop — Phase 6: LEARN

Orchestrator inline + operator. Meta-cycle self-improvement is in [phase7-meta.md](phase7-meta.md).

---

### Phase 6: LEARN (orchestrator inline + operator)

1. **Archive workspace:**
   ```bash
   mkdir -p .evolve/history/cycle-{N}
   cp $WORKSPACE_PATH/*.md .evolve/history/cycle-{N}/
   ```
   builder-notes.md persists across cycles (not cleared) so Phase 2 of the next cycle can read it.

2. **Memory Consolidation Check:**
   ```
   if (cycle % 3 === 0) OR (instinctCount > 20):
     run Memory Consolidation (see step below)
   ```

3. **Instinct Citation Collection:**
   - Read `instinctsApplied` from `scout-report.md` and `build-report.md`
   - Aggregate cited inst IDs into `citedInstincts` set
   - For each cited instinct, increase confidence by +0.05 (capped at 1.0)
   - Update `instinctSummary` in state.json

3b. **Mandatory Instinct Extraction:**
   Every cycle MUST produce at least 1 instinct. No exceptions.
   For each task shipped this cycle, identify:
   1. What approach was used
   2. What the audit found
   3. What a future agent should do differently
   Write at least one instinct before continuing to step 4.

4. **Instinct Extraction:**
   Read ALL workspace files from this cycle. Identify patterns:

   | Pattern Type | Question |
   |-------------|----------|
   | Successful patterns | What approach worked? Why? Would it work again? |
   | Failed patterns | What didn't work? Root cause? How to avoid? |
   | Domain knowledge | What did we learn about this codebase? |
   | Process insights | Was task sizing right? Were evals effective? |

   Write instinct files to `.evolve/instincts/personal/`:
   ```yaml
   - id: inst-<NNN>
     pattern: "<short-name>"
     description: "<what was learned>"
     confidence: <0.5-1.0>  # starts at 0.5, increases with confirmation
     source: "cycle-<N>/<task-slug>"
     type: "anti-pattern|successful-pattern|convention|architecture|domain|process|technique"
     category: "episodic|semantic|procedural"
   ```

   | Category | Instinct Types |
   |----------|---------------|
   | Episodic | anti-pattern, successful-pattern (things that happened) |
   | Semantic | convention, architecture, domain (knowledge about the codebase) |
   | Procedural | process, technique (how to do things) |

   Each instinct must be specific and actionable. "Code should be clean" is useless. "This codebase uses barrel exports in index.ts — always add new exports there" is useful.

4c. **Failure Recording** (for `FAIL` / `WARN` / `SHIP_GATE_DENIED` cycles — the "failed-path" branch):

   **Lightweight inline recording, NOT a per-cycle retrospective subagent.**

   The retrospective subagent (`agents/evolve-retrospective.md`) is **available but invoked separately**, on-demand or in batches — not on every failed cycle. Each per-cycle retrospective costs ~$0.50 of model time; with frequent failures during exploration, that adds up. Per the v8.12.3 design, the orchestrator's failed-path responsibility is just to **record the facts** so a later batch retrospective can synthesize lessons across multiple failures.

   ### The lightweight failed-path

   ```bash
   # Capture the failed code state for forensic review (before discarding worktree).
   git diff HEAD > "$WORKSPACE_PATH/failed.patch"

   # Failure recording is absorbed into the in-process retro phase
   # runner (internal/phases/retro/). When the previous phase emits
   # FAIL or WARN, retro.Run extracts the defect list from audit-report.md,
   # captures cycle/HEAD/tree-state, and appends to state.json.failedApproaches[].
   # No separate shell script is invoked.

   # Discard the failed worktree.
   git worktree remove --force "$WORKTREE_DIR"
   ```

   Total cost: 0 LLM calls, ~50ms of in-process Go. The retro runner extracts the audit's defect list (severity + title) from `audit-report.md`, captures the cycle number / git HEAD / tree state SHA / audit-report SHA256, and appends a structured entry to `state.json.failedApproaches[]` with `retrospected: false`.

   **Schema of each failedApproaches entry:**

   ```json
   {
     "ts": "2026-04-27T01:55:33Z",
     "cycle": 8126,
     "verdict": "FAIL|WARN|SHIP_GATE_DENIED",
     "auditReportPath": ".evolve/runs/cycle-N/audit-report.md",
     "auditReportSha256": "<sha256>",
     "gitHead": "<git-sha>",
     "treeStateSha": "<sha256-of-git-diff-HEAD>",
     "defects": [{"severity": "HIGH", "title": "..."}, ...],
     "retrospected": false
   }
   ```

   ### Batch retrospective (when, how — separately invoked)

   When you want to extract lessons from accumulated failures (e.g., once a week, after every N failures, or when you spot a recurring pattern), invoke the retrospective subagent **once** with a batch of recent failures as context. Pattern:

   ```bash
   # Find the un-retrospected failures (or any criterion you choose).
   UNRETRO_CYCLES=$(jq -r '.failedApproaches[] | select(.retrospected == false) | .cycle' .evolve/state.json)

   # Pass the batch to a single retrospective subagent invocation. Build the
   # prompt by reading agents/evolve-retrospective.md and appending the batch
   # context (multiple cycles' audit-report.md content + their failedApproaches
   # entries). The subagent synthesizes cross-cycle patterns into one or more
   # failure-lesson YAMLs — useful precisely BECAUSE patterns emerge across
   # multiple failures, not from a single cycle.
   evolve subagent run --role retrospective --cycle <next-cycle-id> --workspace <workspace>

   # After the subagent writes its lessons, mark the batch as retrospected.
   # (The orchestrator/operator does this; the subagent profile cannot mutate
   # state.json — see retrospective.json:disallowed_tools.)
   ```

   The batch retrospective produces the same artifacts as the original per-cycle design (retrospective-report.md + lesson YAMLs + handoff-retrospective.json) — just with richer cross-cycle context. The lessons feed into future cycles via `state.json.instinctSummary[]` once `merge-lesson-into-state.sh` runs.

   ### Lesson YAML schema (unchanged from v8.12.2)

   - `id`: `inst-LXXX` (the `L` prefix distinguishes lessons from technique-instincts)
   - `pattern`: kebab-case
   - `description`: imperative-voice failure pattern + corrective action
   - `confidence`: 0.5 first observation; higher only if multi-cycle pattern
   - `source`: `cycle-N/<task-slug>` (or comma-separated if batched)
   - `type`: `failure-lesson`
   - `category`: `episodic`
   - `failureContext`: `{ cycles[], errorCategory, failedStep, auditVerdicts[] }`
   - `preventiveAction`: concrete, testable instruction
   - `relatedInstincts[]`: cross-links
   - `contradicts[]`: prior instinct IDs this lesson invalidates

   ### Error-category and failed-step taxonomies (used by the batch retrospective subagent)

   | `errorCategory` | Meaning |
   |---|---|
   | `planning` | wrong task scope or approach selected |
   | `tool-use` | wrong tool invocation or misconfigured command |
   | `reasoning` | incorrect conclusion or logic error |
   | `context` | stale, missing, or wrong context provided |
   | `integration` | individually correct steps combine incorrectly |

   `failedStep` is one of `scout`, `build`, `audit`.

   ### Why deferred (rationale)

   - **Cost**: ~$0.50 saved per FAIL cycle (significant during exploratory rounds with many failures).
   - **Latency**: removes ~3-5 minutes of subagent work from the failed-path; cycle ends in <100ms.
   - **Quality**: cross-cycle patterns ("this is the 4th time we hit a parser bypass") are MORE useful than per-cycle "what failed in cycle N" — and only emerge from batch.
   - **Forensic preservation**: `failed.patch` + `audit-report.md` + `state.json.failedApproaches[]` together preserve all the raw material the retrospective will need later. No information is lost by deferring.

   Update state.json `instinctCount` and `instinctSummary`:
   ```json
   "instinctSummary": [
     {"id": "inst-004", "pattern": "grep-based-evals", "confidence": 0.95, "type": "technique"},
     {"id": "inst-007", "pattern": "inline-s-tasks", "confidence": 0.9, "type": "process", "graduated": true}
   ]
   ```
   Scout and Builder read `instinctSummary` instead of all instinct YAML files. Full files read only during consolidation or when `instinctCount` changed.

## Proposal Extraction

7.5. **Proposal Extraction** (after instinct extraction, before project digest):

Convert Builder Discoveries and Scout Hypotheses into next-cycle task candidates.

| Step | Action |
|------|--------|
| Read sources | Parse `## Discoveries` from `build-report.md` and `## Hypotheses` from `scout-report.md` |
| Filter | Include discoveries with severity medium/high and confidence >= 0.5; include hypotheses with confidence >= 0.5 |
| Convert | Transform each into a proposal object (schema below) |
| Write | Append to `state.json.proposals` array |
| Auto-archive | Remove proposals older than 5 cycles without selection (`originCycle + 5 < currentCycle`) |

**Proposal schema:**
```json
{
  "id": "prop-<NNN>",
  "title": "<title>",
  "source": "builder-discovery|hypothesis-validated|hypothesis-invalidated|audit-finding|cross-cycle-pattern",
  "rationale": "<why>",
  "proposedFiles": ["<files>"],
  "complexity": "S|M",
  "confidence": 0.0-1.0,
  "originCycle": N
}
```

**Source mapping:**
- Builder `## Discoveries` entries → `source: "builder-discovery"`
- Scout `## Hypotheses` with confidence >= 0.7 that were tested → `source: "hypothesis-validated"` or `"hypothesis-invalidated"`
- Auditor findings from `audit-report.md` → `source: "audit-finding"`
- Patterns seen across 3+ cycles → `source: "cross-cycle-pattern"`

Scout reads `state.json.proposals` during Task Selection (step 7) and applies a +1 priority boost to active proposals.

## Research Ledger Update

7.6. **Research Ledger Update** (after proposal extraction):

Score shipped tasks against the Research Ledger to determine what research-driven changes WORKED vs DIDN'T WORK. This creates the strict feedback loop for Phase 1's evaluation step.

| Step | Action |
|------|--------|
| Identify research-backed tasks | Check if shipped task has `agendaItemId` in metadata (set by Scout when selecting a concept candidate) |
| Snapshot benchmark before/after | Compare `projectBenchmark.dimensions` at cycle start vs after ship |
| Write verdict | Apply verdict rules (below) |
| Update ledger | Append to `state.json.researchLedger.triedConcepts[]` |
| Update diversity tracker | Increment `dimensionCoverage` for researched dimensions; append to `lastResearchedDimensions` (keep last 9 entries, trim older) |

**Verdict rules (strict, binary):**

| Condition | Verdict | keepOrDrop |
|-----------|---------|------------|
| Benchmark dimension improved >= 3 points | `WORKS` | `KEEP` — boost similar concepts in future |
| Benchmark dimension unchanged or declined | `DOESNT_WORK` | `DROP` — block similar concepts |
| Eval PASS on first attempt (non-benchmark task) | `WORKS` | `KEEP` |
| Eval FAIL after 2+ retries | `DOESNT_WORK` | `DROP` — record failure pattern |
| Shipped but no measurable improvement | `INCONCLUSIVE` | Keep for 1 more cycle; if still no signal next cycle → `DROP` |

**triedConcept entry:**
```json
{
  "id": "tc-<NNN>",
  "conceptTitle": "<from concept card>",
  "researchSource": "<agenda item id>",
  "capsuleRef": "<capsule slug>",
  "originCycle": "<cycle concept was created>",
  "implementedCycle": "<this cycle>",
  "taskSlug": "<shipped task slug>",
  "verdict": "WORKS|DOESNT_WORK|INCONCLUSIVE",
  "evidence": "<dimension: before → after (+/-delta)>",
  "benchmarkBefore": {"<dimension>": "<score>"},
  "benchmarkAfter": {"<dimension>": "<score>"},
  "keepOrDrop": "KEEP|DROP",
  "droppedReason": "<null or explanation>"
}
```

## Research Agenda Feedback

7.7. **Research Agenda Feedback** (after research ledger update):

Close the research loop by updating the Research Agenda based on cycle outcomes.

| Step | Action |
|------|--------|
| Resolve agenda items | For each shipped task with `agendaItemId`: if verdict is `WORKS`, set agenda item status → `"resolved"`, set `resolvedCycle` |
| Mark in-progress | For tasks selected but not yet shipped: set agenda item status → `"in-progress"` |
| Create new items | For each proposal needing research backing (no `capsuleRef`): create new agenda item with `source: "proposal-backing"` |
| Failure-driven items | If `failedApproaches` has 3+ entries with same `errorCategory`: create agenda item with `source: "failure-pattern"`, priority P0 |
| Archive stale | Agenda items with `status: "open"` and `originCycle + 10 < currentCycle` → status `"stale"`, log in notes |

---

## Instinct Graduation

Promotes high-confidence, repeatedly-confirmed instincts to mandatory guidance. Run after Citation Collection and before consolidation.

**Graduation threshold** — ALL three conditions:

| Condition | Requirement |
|-----------|-------------|
| Confidence | >= 0.75 |
| Confirmation | Cited in `instinctsApplied` across 3+ distinct cycles |
| No contradiction | Not contradicted by any `failedApproaches` entry |

**Operational effects:**

| Effect | Detail |
|--------|--------|
| Mark graduated | Set `"graduated": true` in `instinctSummary` |
| Builder treatment | Mandatory guidance — skip "should I apply?" evaluation |
| Scout priority | Listed first in context, attention priority over non-graduated |
| Confidence boost | +0.1 per subsequent citation (capped at 1.0) |
| Global promotion | Candidate for `~/.evolve/instincts/personal/` |

**Graduation reversal** — revert when quality evidence contradicts:
- If contradicted by 2+ consecutive build failures where instinct was applied → `graduated: false`, confidence -0.2
- If confidence drops below 0.5 → archive to `.evolve/instincts/archived/` with `archivedReason: "reversal"`
- Log in ledger as `type: "instinct-reversal"`

**Self-Evaluation (LLM-as-a-Judge):**
Model routing: tier-1 if audit retries > 1, eval failure, or calibration_error > 0.15 (richest learning signal). Otherwise inline with tier-2.

Score the cycle on 4 dimensions. For each, write a short justification that cites the evidence BEFORE scoring. Binary threshold: >= 0.7 = pass.

| Dimension | Guiding Questions | Threshold |
|-----------|------------------|-----------|
| **Correctness** | Did build produce intended behavior? Did evals pass? | >= 0.7 |
| **Completeness** | All acceptance criteria addressed? No missing edge cases? | >= 0.7 |
| **Novelty** | New patterns, techniques, or knowledge surfaced? | >= 0.7 |
| **Efficiency** | Tokens, attempts, file changes minimized? Scope right-sized? | >= 0.7 |

Scoring protocol:
1. **Stepwise Evidence Gathering (MANDATORY):** Enumerate 2-3 evidence items per dimension, assign mini-score (0.0-1.0) each.
2. Write a 1-2 sentence justification per dimension that cites the evidence items.
3. Final score = mean of evidence mini-scores.
4. If any dimension < 0.7: extract at least one instinct from that failure.

Record scores in `$WORKSPACE_PATH/build-report.md` under `## Self-Evaluation`.

**Gene Extraction:** If Builder fixed a recurring error pattern, extract as gene with selector, steps, validation. Write to `.evolve/genes/<gene-id>-<name>.yaml`. See [docs/reference/genes.md](../../docs/reference/genes.md).

**Instinct global promotion** (confidence >= 0.8, not project-specific):
1. Copy to `~/.evolve/instincts/personal/<instinct-id>.yaml`
2. Add `promotedFrom` field with project name and cycle
3. Log in ledger as `type: "instinct-promotion"`

**Memory Consolidation** (every 3 cycles or instinctCount > 20):

| Step | Action |
|------|--------|
| Cluster | Find instincts with semantic similarity > 0.85. Merge into higher-level abstraction. Confidence = max of originals. |
| Archive originals | Move merged instincts to `.evolve/instincts/archived/` with `supersededBy`. Never delete. |
| Temporal decay | Instincts not referenced in last 5 cycles: confidence -0.1 per pass. Below 0.3 → archive as stale. |
| Entropy gating | New instinct >90% similar to existing → update existing confidence instead of creating duplicate. |
| Write log | `$WORKSPACE_PATH/consolidation-log.md` with before/after counts. |

**Structured Distillation format** (arXiv:2603.13017 — 11x compression, 96% retrieval quality):
```json
{
  "exchange_core": "<key decisions and rationale>",
  "specific_context": "<concrete facts: files, errors, API shapes>",
  "thematic_assignments": "<which agents/phases this applies to>",
  "files_touched": ["<path/to/file1>"]
}
```

### Strategy Playbook Update

**Playbook file:** `$WORKSPACE_PATH/strategy-playbook.md` (persists across cycles like builder-notes.md)

| Section | Contents | Updated When |
|---------|----------|-------------|
| What Worked | Successful approaches, effective patterns, high-yield task types | Task passes audit first attempt |
| What Failed | Failed approaches, root causes, proven alternatives | Task fails audit or benchmark regression |

**Update rules:** Append only. Preserve specific references (file paths, error messages, cycle numbers). Never rewrite wholesale. Cap at 50 entries per section — consolidate oldest 3 into 1 summary when exceeded.

---

### Proposal Extraction

7.5. **Extract proposals from Builder findings:**
   - Read `build-report.md` and `builder-notes.md` for discoveries (fragility observations, approach surprises, improvement ideas)
   - For each finding, create a proposal entry:
     ```json
     {"title": "<short title>", "source": "builder-discovery", "confidence": 0.5, "category": "<category>", "cycle": N}
     ```
   - Proposals where the discovery was NOT related to the current task's acceptance criteria should be tagged `"unsolicited": true`
   - Write proposals to state.json `proposals` array

7.55. **Beyond-the-Ask Tracking:**
   Track outcomes of divergence trigger proposals to measure and improve proactive insight quality.

   1. Read proposals with `"source": "beyond-ask"` from `state.json.proposals`
   2. For shipped beyond-ask tasks: record lens used and benchmark delta
   3. Update `state.json.beyondAsk`:
      ```json
      {
        "beyondAsk": {
          "lensHistory": [{"cycle": N, "lenses": ["<lens1>", "<lens2>"], "conceptsGenerated": 2, "conceptsKept": 1}],
          "hitRate": "<% of beyond-ask proposals selected as tasks within 3 cycles>",
          "lensEffectiveness": {"<lens>": {"attempts": N, "hits": N, "avgBenchmarkDelta": N}}
        }
      }
      ```
   4. **Lens replacement:** If a lens has < 10% hit rate after 10+ attempts, flag for meta-cycle replacement
   5. Report in Discovery Briefing under `**Beyond-the-Ask:** <count> proactive insights generated (<count> kept)`

7.6. **Skill Effectiveness Update** (after beyond-ask tracking):

Track which external skills provided value to inform future routing.

| Step | Action |
|------|--------|
| Read | Parse `## Skills Invoked` from `build-report.md` |
| Score | For each invoked skill: `useful: true` + audit PASS → +1 hit; `useful: false` or audit FAIL → +1 miss; `skipped` → +1 skip |
| Update | Write to `state.json.skillEffectiveness` |
| Demote | Skills with `hitRate < 0.2` after 5+ invocations → flag as low-value (excluded from primary recommendations) |
| Report | In Discovery Briefing: `**Skills Used:** <count> invoked (<count> helpful)` |

**Schema (in state.json):**
```json
{
  "skillEffectiveness": {
    "<skill-name>": {
      "invocations": 0,
      "hits": 0,
      "misses": 0,
      "skips": 0,
      "hitRate": 0.0,
      "lastInvoked": "<ISO-8601>",
      "lastCategory": "<routing category that triggered it>"
    }
  }
}
```

**Feedback to Phase 0:** When building the skill inventory next session, sort skills within each category by `hitRate` descending. Skills with `hitRate < 0.2` after 5+ invocations are demoted — not recommended as primary unless explicitly matching.

7.7. **Discovery Velocity computation:**
   - Count proposals generated this cycle (`proposalsGenerated`)
   - Read `discoveryVelocity.history` from state.json and compute rolling 3-cycle average
   - Write to state.json:
     ```json
     "discoveryVelocity": {
       "current": <proposalsGenerated>,
       "history": [{"cycle": N, "proposalsGenerated": <count>}],
       "rolling3": <average of last 3 cycles>
     }
     ```
   - **Exit condition update:** Discovery velocity == 0 for 2 consecutive cycles AND `nothingToDoCount >= 2` → STOP (knowledge-complete convergence)

---

### Post-Cycle Health (inline orchestrator — no Operator agent needed)

5. **Fitness computation** (inline):
   ```
   fitnessScore = round(0.25*discover + 0.30*build + 0.20*audit + 0.15*ship + 0.10*learn, 2)
   ```
   - Read process reward scores from this cycle
   - If decreased 2 consecutive cycles → `fitnessRegression: true` → HALT
   - Store in `fitnessHistory` (last 3)

6. **Next-cycle brief** (inline, deterministic):
   ```json
   {
     "weakestDimension": "<argmin of projectBenchmark.dimensions>",
     "recommendedStrategy": "<lookup: if weakest is defensiveDesign→harden, featureCoverage→innovate, else balanced>",
     "taskTypeBoosts": ["<dimension-to-taskType mapping>"],
     "avoidAreas": ["<files from failedApproaches>"],
     "cycle": "<N>"
   }
   ```
   Write to `$WORKSPACE_PATH/next-cycle-brief.json` and `.evolve/latest-brief.json`.

7. **Convergence check:** If `nothingToDoCount >= 1`, check `git log --oneline -3` for external changes. New work → reset to 0.

8. **Session summary** (`isLastCycle` only):
   Generate inline (tier-3): Key Patterns, Surprising Failures, What to Watch, Instincts Worth Reviewing, **Compound Discoveries** (cross-cycle patterns that built on each other), **Unsolicited Insights — Things Found Beyond Your Goal** (aggregate all proposals with `"unsolicited": true` across cycles). Write to `$WORKSPACE_PATH/session-summary.md`. Archive to `.evolve/history/cycle-{N}/`.

6. **Update notes.md** (append under ship lock):
   ```markdown
   ## Cycle {N} ($RUN_ID) — {date}
   - **Tasks:** <list>
   - **Audit:** <verdict>
   - **Eval:** <passed/total>
   - **Shipped:** YES / NO
   - **Instincts:** <count> extracted
   - **Next cycle should consider:** <recommendations>
   ```

   **Notes Compression** (every 5 cycles, aligned with meta-cycle):
   1. Pre-compression flush: extract deferred tasks, unresolved blockers, recurring recommendations to state.json
   2. Compress entries older than 5 cycles into ~500-byte `## Summary` section
   3. Rewrite: `## Summary (cycles 1 through N-5)` + last 5 entries
   4. Full history preserved in `history/cycle-N/` archives
   5. Use tier-3 model for summarization

7. **Output Discovery Briefing:**
   ```
   ### Cycle {N} Discovery Briefing
   **Shipped:** <N> tasks (<slugs>)
   **Discoveries This Cycle:** <count> findings from Builder
     - <category>: <finding> → <proposed action>
   **Proposals Queued:** <count> proposals added to state.json
     - <title> (source: <source>, confidence: <score>)
   **Benchmark:** <score>/100 (delta: <+/-N>)
   **Discovery Velocity:** <proposals/cycle, 3-cycle rolling>
   ```

### Meta-Cycle Self-Improvement (every 5 cycles)

If `cycle % 5 === 0`, run full meta-cycle evaluation. See [phase7-meta.md](phase7-meta.md). Skip on non-meta-cycles (saves ~4-6K tokens).

8. **Project Digest Generation** (cycle 1, or every 10 cycles during meta-cycle):
   Generate `.evolve/project-digest.md` (~2-3KB): Structure, Tech Stack, Hotspots, Conventions, Recent History. Scout reads this on cycle 2+ instead of full codebase scan.

9. **Context Checkpoint (compaction anchor):**
   Write `$WORKSPACE_PATH/handoff.md` (also `.evolve/workspace/handoff.md`): Session State, This Cycle, Carry Forward, Cumulative Stats.

   Increment session cycle counter: `CYCLES_THIS_SESSION=$(( CYCLES_THIS_SESSION + 1 ))`

   **Do NOT stop. Do NOT output a resume command. Do NOT wait for user input.** Continue immediately to next cycle — unless context-budget.sh returns RED at the start of the next cycle.

   Under context pressure, reduce tokens by: using summaries from state.json, keeping workspace files concise, trimming agent context, activating lean mode early.

10. **Exit conditions:**
    - Cycle limit reached → STOP
    - Convergence (`stagnation.nothingToDoCount >= 3`) → STOP
    - Context budget RED on **two consecutive cycle starts** → STOP (session break, output resume command). A single RED writes a handoff checkpoint but does NOT stop — auto-compaction reclaims space between cycles.
    - Knowledge-complete convergence (discoveryVelocity == 0 for 2 consecutive cycles AND `nothingToDoCount >= 2`) → STOP
    - Otherwise → **continue immediately to next cycle. Never stop to ask. Never output a resume command unless the above conditions are met.**
