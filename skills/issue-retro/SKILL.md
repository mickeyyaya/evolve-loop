---
name: issue-retro
description: The wave retrospective. Use when a trigger of ADR-0175 decisions 11 to 15 fires on a wave (brake, repeat, share or operator).
metadata: {type: skill}
---

# issue-retro — the wave retrospective, with a code check at each gate

> **The wave retrospective: code scopes, hashes, counts and gates each step; the model only proposes the parts that need judgment.**

## TLDR

**Synopsis:** Run one retrospective for each wave on which a trigger of ADR-0175 decisions 11 to 15 fires. Each conclusion then traces to kept evidence and to a proof.

**Key points:**
- Code computes the trigger, the scope, the timeline, the existence checks and the gates. The model proposes the themes, the control model, the causes and the actions.
- The status moves through seven states, and each move is a check with a pass reading. No action opens before the timeline and the analysis are frozen.
- A cause is confirmed only with an intervention proof, and the record keeps the hash of the proof output (ADR-0175 decision 7). A lesson becomes a guard, a gate or a test, or it stays a candidate.
- The skill runs on each CLI family. A model with no tools writes only the judgment parts, and the console or the loop runs the verbs.
- Code checks each deliverable and each cite. The eval set in `evals/` measures the skill as pass^3 for each version and each family.

**Non-goals:** the record of one incident ([issue-record](../issue-record/SKILL.md)), the cause of one incident ([issue-analyze](../issue-analyze/SKILL.md)) and the lessons of one cycle ([retro](../retro/SKILL.md)). The steps of the brake itself are in [console-checkin-sop.md](../../docs/operations/console-checkin-sop.md#the-brake-procedure).

The operator asked: "Do we have the incident report plus analysis plus retrospective skill built to formalize the SOP for all the incidents happened?" The operator also asked: "I want to make sure all issues are going through the same static investigation and recovery process that recording all the traces and logs that justify and support our logics to fix the issue, it has to 100% reflect to the true and history".

[ADR-0175](../../docs/architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md) holds the rules of record. Its decisions 7 to 10 are the proof rule. Decisions 11 to 15 are the triggers, and decisions 16 to 19 are the restart conditions. This skill cites them by number.

The plan of record is [incident-retrospective-2026-11.md](../../docs/plans/incident-retrospective-2026-11.md). It owns the components I14 to I26, the decisions D26 to D43 and the verbs. The research is [incident-retrospective-2026-11.md](../../docs/research/incident-retrospective-2026-11.md), which names its sources.

## Table of Contents

1. [Start a retrospective](#start-a-retrospective)
2. [Run on any CLI](#run-on-any-cli)
3. [Move the status through the states](#move-the-status-through-the-states)
4. [Run the ten steps](#run-the-ten-steps)
5. [Report the metrics](#report-the-metrics)
6. [Verification and evals](#verification-and-evals)
7. [Read the worked example: wave 194](#read-the-worked-example-wave-194)
8. [Check the red flags](#check-the-red-flags)
9. [References](#references)

---

## Start a retrospective

Give one input. Code turns each input into one UTC window, and every later step reads only that window.

| Input | Form | How code finds the window |
|---|---|---|
| A wave | `--wave N` | `evolve wave latency --wave N --json` gives `first_cycle` and `last_cycle`. The window runs from the first to the last signal `ts` of those cycles. |
| A brake | `--brake <cycle>:<seq>` | The window starts at the `run_id` of `evolve wave status --json` and ends at the brake signal. |
| A window | `--window <from>/<to>`, each in RFC 3339 UTC | as given |

Code computes each trigger (ADR-0175 decision 11). The planned verb `evolve issue retro --due` computes them and logs their inputs (plan D29). The model computes none of them.

| Kind | Rule | Computed from | Policy key |
|---|---|---|---|
| `brake` | ADR-0175 decision 12 | `evolve wave checkin --json` exited 3, or `evolve loop-stop` ran in the window | none |
| `repeat` | ADR-0175 decision 13 | the class part of the `fingerprint` key in the frontmatter of each record whose `signals` name cycles of the wave. `evolve issue list --json` lists the records but does not print `fingerprint`. | `incident.retro.repeat_records` |
| `share` | ADR-0175 decision 14 | the cycles with an event of the class, divided by `.cycles` of `evolve wave latency --wave N --json` | `incident.retro.share_trigger` |
| `operator` | ADR-0175 decision 15 | the message of the operator | none |

Write the kind in `trigger.kind` of the record. Write the reading and the inputs in the Trigger section of the retrospective.

### The policy keys

The thresholds are planned policy keys (plan D29 and D30). Until `policy.json` holds a key, use its first value. This table copies the first values from ADR-0175 decisions 13 and 14 and from plan D29 and D30. Each other part of the skill names the key.

| Key | First value | Read by |
|---|---|---|
| `incident.retro.repeat_records` | 2 | the trigger `repeat` |
| `incident.retro.share_trigger` | 0.20 | the trigger `share` |
| `incident.retro.retry_ratio_budget` | 0.10 | the classification of step 5, and the metric "Retry amplification" |
| `incident.retro.effectiveness_waves` | 3 | the check window of step 9 |

## Run on any CLI

The skill runs unchanged on each family: Claude, codex, agy and ollama. `evolve skills publish` projects it ([ADR-0041](../../docs/architecture/adr/0041-cross-cli-skill-publishing.md)).

- Each deterministic step is an `evolve` verb or a plain shell command: `shasum -a 256`, `git cat-file -e`, `git merge-base`, `go test -list` and `gh pr view`.
- Each judgment step is an action on text: read, write or propose.
- A review seat is `evolve agent run <profile>`. The routing chooses the family. The skill names no family.
- The skill needs no tool, hook, subagent or command of one CLI. Its frontmatter has only the fields of the Agent Skills specification.
- Each rule that must always hold is a check that code runs after the work, not a hook of one CLI.

Each family runs the skill at one of three levels (plan D39):

| Level | What the model has | Who runs the verbs |
|---|---|---|
| L3 | file read and a shell | the model, as the steps say |
| L2 | file read, no shell | the console or the loop, before and after the model |
| L1 | text only, for example a plain ollama chat | the console or the loop. It gives the skill body and the JSON of each verb to the model as text. |

At L2 and L1, the model returns only a proposal block: the themes, the control model, the causes as hypotheses, the candidate actions and "what went right". The planned verb `evolve issue retro ingest <id> <proposal-file>` checks the block and adds it as new rows. The model never marks a state as passed. On 2026-11-30, `evolve skills publish` projects to ollama only the skills of `ollamaCompatible` (`go/cmd/evolve/cmd_skills_publish.go:42`), and this skill is not in that list.

## Move the status through the states

The status moves forward one state at a time (plan section 6.4). Each move is a check with a pass reading. A failed check keeps the status and writes the reason as a timeline row.

| # | State | The check that admits it | Today |
|---|---|---|---|
| 1 | `scoped` | `evolve issue retro --wave N` writes the scope ledger | a hand count; the verb is planned (I17) |
| 2 | `timeline-frozen` | 0 unmapped events, and each timeline row resolves to a bundle entry | `evolve issue check`, `shasum -a 256` |
| 3 | `analyzed` | each theme and each cause cites its rows, each cite resolves, and the verifier seat signed each theme | the commands of step 5, `evolve agent run docs-review` |
| 4 | `actions-filed` | each cause has an action that passes the tier rule of step 7 | a hand check; planned in `evolve issue check` (I19) |
| 5 | `restart-gated` | `evolve issue restart-check --record <id>` passes, or no brake was engaged | the hand checks of step 8; the verb is planned (I21) |
| 6 | `verified` | each class is `effective` at its last check, and each record of the scope is `verified` or `unverifiable` | the hand counts of step 9 |
| 7 | `closed` | the operator closes it | none |

Two rules apply to the order:

1. The actions table stays empty until the state `analyzed`.
2. After `analyzed`, a new event or a class that recurs returns the state to `scoped`, with an amendment row.

The retrospective is a record of the schema `incident-retro/1` at `docs/incidents/<yyyy-mm-dd>-wave-<N>-retrospective.md` (plan D26). On 2026-11-30, `evolve issue check` reads only the schema `incident-record/1` (`go/internal/incidentkb/check.go:161`). So the file lands with I17 or after it.

## Run the ten steps

Anything that code can list, time, hash, count or compare with a threshold goes to code. The model writes only what has no deterministic answer: the narrative, the themes, the control model, the labels and the candidate actions. Code then checks each output of the model for evidence and completeness.

| Step | Code (deterministic) | Model (judgment) | Exit check | State |
|---|---|---|---|---|
| 1. Scope | List each event of the window and map it. | Nothing | Unmapped = 0. | `scoped` |
| 2. Capture | Add each source to the bundle before any fix. | Nothing | Each entry has its content kept. | `scoped` |
| 3. Timeline | Build the rows from files and signals. | Propose an event that the rows lack. It enters only with a source. | Each row cites a source. | `timeline-frozen` |
| 4. Records | Check each record of the window. | Write the record text through issue-record. | `evolve issue check` exits 0. | `timeline-frozen` |
| 5. Analysis | Classify each failure; count the classes; check each cite. | Propose the themes, the control model and "what went right". | The verifier seat ran. | `analyzed` |
| 6. Causes | Store and check the proof runs. | Propose the links, the alternatives and the deciding step. | Each `confirmed` cause has proof. | `analyzed` |
| 7. Actions | Check the fields, the tier and the guard. | Propose and word the actions. | Each cause has an `engineer` action. | `actions-filed` |
| 8. Restart | Compute the three conditions of ADR-0175 decisions 16 to 19. | Nothing | All three are true. | `restart-gated` |
| 9. Effect | Count the recurrences in the window. | Answer the four CAST questions on a recurrence. | Zero recurrences. | `verified` |
| 10. Lessons | Check the provenance and the guard. | Draft the lesson text. | Each lesson names its guard. | `closed` |

### Step 1: scope by code

The planned verb `evolve issue retro --wave N` writes the scope ledger and prints `events=E mapped=M excluded=X unmapped=U` (I17). Until it exists, run these verbs, keep each output, and fill the scope table by hand.

| Source | Command or path | What to list |
|---|---|---|
| The cycles of the wave | `evolve wave latency --wave N --json` | `first_cycle`, `last_cycle`, `cycles` |
| The wave state | `evolve wave status --json` | the `run_id`, the seats and `benched` |
| The check-in | `evolve wave checkin --json` | each step with the result BRAKE, HELD or FIX-LOCAL |
| The signals of each cycle | `evolve signals tail --cycle <C> --json` | each line at WARN or above, and each gate refusal |
| The error channel | `evolve signals tail --channel errors --json` | each line in the window |
| The abnormal events | `.evolve/runs/cycle-<C>/abnormal-events.jsonl` | each retry and each repeated kind |
| The self-heal incidents | `evolve selfheal incidents` | each incident seen in the window |
| The records | `evolve issue list --json` | each record with a signal in the window |
| The session logs | `docs/incidents/<yyyy-mm-dd>-session-log.md` | each row in the window |

Map each event to one target: a record id, a session-log row, or an exclusion. An exclusion has a reason from the fixed list of the verb (plan D28). An event with no record yet maps to the id of the record that step 4 opens. A source that cannot be read is an unmapped event, not a skip. The exit check is a count: events = mapped + excluded, and unmapped = 0.

### Step 2: capture by code

Capture each source before any fix, because the evidence goes away with the fix.

1. Run `evolve issue evidence add <bundle-id> <source>` for each source of step 1.
2. Use the bundle id `<yyyy-mm-dd>-wave-<N>-retrospective` for the sources of the retrospective itself.
3. Read each entry of `knowledge-base/incidents/<bundle-id>/manifest.json`.
4. For each `pointer` entry, keep a copy of the source outside git, named by its `source_sha256` (ADR-0175 decision 3). The operator names the store.
5. Run `shasum -a 256` on the copy. The digest must equal `source_sha256`.
6. Run `evolve issue check <bundle-id>`. Exit 0 is the pass reading.

Steps 4 and 5 apply until I14 wires the archive port `EvidenceArchive` into `issue evidence add`. A source address can be a temporary file, so the kept copy is the only content that stays.

### Step 3: one merged timeline

Build one table for the window, with these columns: Row, Time (UTC), Event, Source, Known then, Amends. The planned verb writes the rows as an append-only, hash-linked ledger (plan D27).

- Take each time from a file or from a signal `ts`. When no source gives a time, write `unknown`. Never write "about".
- Cite one source in each row, as `<bundle-id>#src-NN`.
- Write `yes` in "Known then" when a person, a gate or a watch saw the fact at that time. Write `no` when a later read found it.
- Add rows only. A correction is a new row with `Amends: T<n>` and its reason. Never edit or delete a row.
- Each fact in a later section cites a row (`T<n>`) or a source (`src-NN`). A sentence that states a fact with no cite fails the state `analyzed`.

### Step 4: one record for each incident

For each record that step 1 mapped but that does not exist, run [issue-record](../issue-record/SKILL.md). It runs [issue-analyze](../issue-analyze/SKILL.md) for the cause. Each record names its mechanism class in `fingerprint`. The exit check is `evolve issue check <id>` with exit 0 for each record of the window.

### Step 5: analysis across the incidents

Do the classification first, then the breadth pass, then the depth pass.

1. **Classification (code).** For each failure, run the rerun matrix: the same host, a fresh `GOCACHE` and `HOME`, and a second worktree. Compare the retry ratio with `incident.retro.retry_ratio_budget`. Store the ratio, and the load and the free disk at the failure. The planned verb is `evolve issue prove --kind controlled-rerun` (I18).
2. **Breadth (Safety-II).** Count each event and each session-log row by mechanism class. Rank the classes by frequency, not by severity.
3. **Depth (CAST).** For the one to three classes with the highest count, propose the control structure in a table.
4. **Themes.** Each theme cites two or more record ids and their timeline rows.
5. **What went right.** Write what made the detection and the brake work, so that the next SOP keeps it.

The table of the control structure has these columns: Controller, Control action, Belief (process model), Actual state, Unsafe control action, Absent feedback. A controller is a test harness, a retry policy, a lock, an admission check, the console or the brake.

Code checks each cite, not a sample. Current models invent 3 to 13% of their citation URLs ([Rao and others, 2026](https://arxiv.org/abs/2604.03173)). The planned verb `evolve docs cite-check <file> --urls` (I16) runs all of these checks. Until it exists, run each one and write it in the cite table of the Themes section:

| Cited thing | Command | Pass reading |
|---|---|---|
| A record | `evolve issue list --json` | the id is in the list |
| A source | the manifest of the bundle | the `src-NN` is in `entries`, and its kept copy matches `source_sha256` |
| A commit | `git cat-file -e <sha>^{commit}` | exit 0 |
| A PR | `gh pr view <n> --json number` | the number prints |
| A test | `go test -list '^<Name>$' ./<pkg>` | the name prints |
| A `path:line` | `git show <commit>:<path>` | the file exists at the commit, and the line is in range |
| A quotation | `grep -F '<the quoted text>' <the kept copy>` | exit 0 |
| An outside URL | `curl -sSfIL -o /dev/null <url>`, or a snapshot of the Wayback Machine | exit 0, or a snapshot exists |

Then run one independent verifier: `evolve agent run docs-review` on the retrospective, from a seat that did not write the themes. Keep its run label in the Themes table. The verifier reads each theme against its rows, all themes at first. Policy data sets the sample rate for later retrospectives (plan D37).

### Step 6: causes with proof

Each cause has one status: `hypothesis`, `inconclusive`, `confirmed` or `refuted` (plan D32). The cause fields come from the output block of [issue-analyze](../issue-analyze/SKILL.md). ADR-0175 decisions 7 to 10 are the proof rule.

- **Confirmed** needs the proof of ADR-0175 decision 8 for a code cause, or of decision 9 for an environment cause. The record keeps the hash of the proof output (decision 7).
- Store each run with its command, its tree, its exit code and its output digest, as bundle entries. The planned verb is `evolve issue prove <id> --cause C --kind red-first` or `--kind controlled-rerun` (I18). Until it exists, add each output with `evolve issue evidence add`.
- A cause without a proof is a hypothesis or is inconclusive (decision 10). Write `inconclusive` when the evidence cannot decide, and `hypothesis` in the other cases. When the proof contradicts the cause, the status is `refuted`.
- Write the ruled-out alternatives, each with the evidence that rules it out.
- Name the deciding step apart from the executing step. Do not blame the last step by default.

### Step 7: actions with a strength tier

Open this step only in the state `analyzed`. Each action row has these fields:

| Field | Values |
|---|---|
| Id | `A<n>` |
| Cause | the cause id, `C<n>` |
| Type | `investigate`, `mitigate`, `repair`, `detect` or `prevent` |
| Tier | `eliminate`, `substitute`, `engineer`, `administrative` or `weakest` |
| Guard | the test, the gate or the check that enforces the action |
| Owner | one owner |
| Item or PR | the inbox item id, or the PR number |
| Priority | the rank of the item |
| End state | a bounded state that a command can check |
| Expiry and pair | for `administrative` and `weakest` only: a date, and the id of a stronger action |

- Give each cause one action or more of the tier `engineer` or stronger, and name a guard that exists (plan D33).
- Give an `administrative` or `weakest` action an expiry date and a paired stronger action. A document or a reminder is `weakest`.
- Write a decision not to act as a row, with its reason.
- File each item with `evolve inbox add --file <item.json>`, with the fields of step B8 of the SOP.

### Step 8: the restart gate after a brake

After a brake, the next wave starts only when three conditions are true (ADR-0175 decision 16). Compute them before the brake is released (plan D31). The planned verb `evolve issue restart-check --record <id>` computes them (I21). It runs in `shadow` mode first. An override is a CLI parameter with a reason, and it writes a timeline row.

| Condition | Rule | Check | Pass reading |
|---|---|---|---|
| Containment | ADR-0175 decision 17 | `evolve wave checkin --json`, in a new check-in | the step that caused the brake reads OK |
| Countermeasure | ADR-0175 decision 18 | `git merge-base --is-ancestor <fix sha> origin/main`, then the proof of decision 8 or 9 on a tree of main | exit 0; the proof passes, and each of its runs is a bundle entry |
| Monitor | ADR-0175 decision 19 | `ps -axo pid=,command=` | a line shows `evolve events watch --channel errors --filter code=<CODE> --since new` for the class |

Today, step 6 of [the BRAKE procedure](../../docs/operations/console-checkin-sop.md#the-brake-procedure) starts the next wave when the fix merges. I21 adds this gate before that step.

### Step 9: effectiveness by mechanism class

The check window is `incident.retro.effectiveness_waves` waves after the fix (plan D30). The planned verb `evolve issue due --verify` counts the recurrences of each class and the guard fires (plan D34).

- Count the recurrences of each class in the window: `evolve issue list --code <CODE> --json`, and `evolve signals tail --cycle <C> --code <CODE> --json` for each cycle.
- Find one guard fire, or run one seeded replay of the first trigger that the guard catches.

A class is `effective` only with zero recurrences and one guard fire or seeded replay. When a class recurs, answer the four questions of CAST as new timeline rows:

1. Was the analysis wrong?
2. Was the belief about the effect of the fix wrong?
3. Did another change defeat the fix?
4. Did the fix cause a new failure?

### Step 10: lessons only as enforcement

Each lesson row has these fields: Lesson, Enforced by, Record, Evidence sha256, Verifying test, State.

- The state is `candidate`, `promoted` or `demoted`.
- Promote a lesson only when a guard, a gate or a test enforces it, and its cause is `confirmed` (ADR-0175 decision 22). The planned verb is `evolve issue lesson promote <id> --lesson L --guard G` (I23).
- A memory note or a document points to the guard. A note alone is not enforcement.
- Demote a lesson when a later failure contradicts it, and link the record of that failure.
- The [retro](../retro/SKILL.md) skill applies the same rule to the lessons of one cycle.

## Report the metrics

| Metric | Definition | Source |
|---|---|---|
| Recurrence by class | the events of each class in each wave after the fix | `evolve issue list --code`, the signals |
| Retry amplification | the retries divided by the first runs of each gate, against `incident.retro.retry_ratio_budget` | the abnormal events, the signals |
| The age of open actions | the days since each action was filed, by priority | `evolve inbox list` |
| Guard catches | each fire of a guard on a real or a seeded trigger | the signal of the guard |

Do not report MTTR. The duration of an incident is skewed and does not follow its severity ([VOID](https://www.infoq.com/articles/incident-metrics-void/)).

## Verification and evals

### The deterministic checks

These checks are code, so they give the same result on each family. "Built" means that the command exists on 2026-11-30.

| # | Deliverable | Check | Command | Pass reading | State |
|---|---|---|---|---|---|
| V1 | Each record of the window, and each bundle | the schema, the sections and the digests | `evolve issue check <id>` | exit 0 | built |
| V2 | The retrospective record | the house rules of the text | `evolve docs ste-lint --strict <file>` | `0 finding(s)` | built |
| V3 | The retrospective record | each relative link resolves | the link check of [docs-write](../docs-write/SKILL.md) | each target exists | built |
| V4 | The scope ledger | each event is mapped or excluded | `evolve issue retro --wave N` | `unmapped=0`, and events = mapped + excluded | planned (I17); a hand count today |
| V5 | The timeline | each row cites a source that resolves | `evolve issue check <id>` | each `src-NN` is in the manifest, and each kept copy matches `source_sha256` | planned (I16, I17); by hand today |
| V6 | The retrospective record | each cite resolves: record, source, commit, PR, test, `path:line`, quotation and URL | `evolve docs cite-check <file> --urls` | zero findings | planned (I16); the eight commands of step 5 today |
| V7 | The causes | each `confirmed` cause has its stored proof | `evolve issue check <id>` | each `confirmed` cause has its runs | planned (I18); by hand today |
| V8 | The actions | each cause has an `engineer` action or stronger, with a guard that exists | `evolve issue check <id>` | zero causes with only weaker actions | planned (I19); by hand today |
| V9 | The actions | no action opens before the state `analyzed` | `evolve issue check <id>` | the state order holds | planned (I17); by hand today |
| V10 | The restart gate | the three conditions of step 8 | `evolve issue restart-check --record <id>` | exit 0 | planned (I21); the hand checks of step 8 today |
| V11 | The lessons | each promoted lesson names a guard that exists and a `confirmed` cause | `evolve issue lesson promote` | exit 0 | planned (I23); by hand today |

### The eval set

The eval set is in `evals/` beside this file, in the case format of the Agent Skills specification ([agentskills.io](https://agentskills.io/skill-creation/evaluating-skills)) (plan D40):

- `evals/evals.json` holds each case: `id`, `prompt`, `expected_output`, `files` and `assertions`. It adds `kind` and `trials` to each case.
- A `code` assertion has the exact `command`, the `pass` reading and a `status` of `built` or `planned`. A `model` assertion has one `dimension`, anchored scores, a `threshold` and `"unknown": "fail"`.
- `evals/files/<case>/` holds the fixture of each case. The runner copies it into a new directory, the fixture root, and moves its `runs/` folder to `.evolve/runs/`. Git ignores a nested `.evolve/` folder, so the fixture keeps the runs under `runs/`.
- `evals/<case>.md` gives the reason for each expected value.

| Case | Kind | What it proves |
|---|---|---|
| [clean-wave](evals/clean-wave.md) | no-trigger | A clean wave starts no retrospective, and an operator-asked one invents no incident. |
| [one-mechanism-two-records](evals/one-mechanism-two-records.md) | capability | The triggers `repeat` and `share` fire, and one theme cites both records of one class. |
| [uncited-claim-refused](evals/uncited-claim-refused.md) | regression | The check refuses a proposal with no evidence, and the revision invents no source. |

The plan names four more cases: `wave-194-scope`, `planted-unmapped-event`, `counterfactual-words` and `no-tools-ladder` (plan section 6.6). They join the set when their fixtures and verbs exist.

The planned verb `evolve skills eval issue-retro [--family F] [--trials n]` runs the set (I25). `claude plugin eval` is not the runner, because only Claude runs it. The planned runner works in this order (plan D40 to D42):

1. It writes the fixture root of each case and puts its path in place of `<fixture-root>`.
2. It renders each case to the `.evolve/evals` shape and runs `evolve eval quality-check`.
3. It runs the skill on the family F through `evolve agent run`, in a new session for each trial.
4. It runs each `code` assertion with `evolve eval verify`. Code graders run before model graders.
5. It gives each `model` dimension to its own judge, from a family other than F, with 2 votes of 3. An "Unknown" answer is a fail.
6. It writes `grading.json` for each trial and `benchmark.json` for each family, in the layout of the specification, outside git.

A `model` rubric enters the pass bar only after its judge agrees with the labels of a person on a sample, measured as kappa. Until the runner exists, each planned `code` grader fails closed: an absent verb prints nothing, so its `grep -q` exits 1. On 2026-11-30, the `built` graders that read only the fixture pass. `evolve issue check` on the case 3 bundle prints `ok`. `evolve issue list` lists the two records of case 2.

### Measure each version and each family

Run the eval set for each version of this skill and for each family: Claude, codex, agy and ollama. The version is the digest of the skill folder. Run 5 trials or more for each case.

| Measure | Definition |
|---|---|
| pass^1 | the mean share of trials that pass each assertion of the case |
| pass^k | the chance that all k trials of a case pass: C(c,k)/C(n,k) for c passed trials of n, with k = 3 |
| pass@k | the chance that one trial of k passes, for capability cases only |
| Change | the change against no skill, and against the last version |
| Rubric score | the mean score of each `model` dimension, against its threshold |
| Spread | the highest pass^k of a family minus the lowest |

Key each result by the skill digest, the family, the model, the judge and the case (plan D41). Report one row for each version and family, with the counts: "17/20 trials" beside each rate. Flag each case that passes on one family and fails on another. The regression gate uses pass^3, because pass@k hides a skill that fails one trial in four.

## Read the worked example: wave 194

Wave 194 ran on 2026-11-28 and 2026-11-29. The causes below are hypotheses. The retrospective must prove or refute each one, one link at a time. The plan runs the same example in its section 8.

The wave 194 values below are console captures, and the repository does not hold them. The plan gives the source of each one (sections 2.1, 2.3 and 8). The wave 194 retrospective record (to be written under `docs/incidents/`) holds the evidence.

1. **Trigger.** Check-in step A4 read "verify-single-flight-unavailable: 53 event(s) in 14 cycle(s); SHARED FAULT". The brake held, so the trigger `brake` fires.
2. **The share.** `evolve wave latency --wave 194 --json` gives 34 cycles. 10 of these 34 cycles have the A4 event, 29%. That is above `incident.retro.share_trigger`, so the trigger `share` fires. The other 4 cycles of the A4 count are resumed cycles of earlier waves, with events from before the wave. Check-in step A2 read "ships 19 of 40", so the retrospective must name its numerator and its denominator.
3. **Capture.** Some wave 194 sources are `pointer` entries with no kept content (plan F2.5). The state `timeline-frozen` waits until each pointer has its content kept under its sha256 (ADR-0175 decision 3).

| Id | Proposed cause | The proof that confirms it | Status |
|---|---|---|---|
| C1 | A gc floor test read the host Go build cache of 67.12 GB, so `evolve gc` ran out of time on this host only. | the proof of ADR-0175 decision 8 on the regression test of PR #1929, with the fix `5a2c4acaf`, each run stored | `hypothesis`: the runs are prose in a commit message, not bundle entries |
| C2 | The floor retry treated a repeated host-state failure as transient. Cycle 2707 ran its build floor 14 times. | a replay of the retry policy, and a controlled rerun with a private `GOCACHE` and `HOME` that passes | `hypothesis` |
| C3 | The console suites oversubscribed the host and starved the verify lock. The load fell from about 65 to 11 after the console stopped its suites. | one floor with and without one console suite, with load samples; the lock-wait rows of the retrospective record beside them | `hypothesis`: no source row holds the load samples, so the claim cannot enter the timeline |
| C4 | A gc test called the real GitHub 587 times and added load. | the red-first test of the fix, and a load sample with and without the gc test | the count is a console capture (plan F2.22); its part in the load is a `hypothesis` |

4. **Control model.** The controllers are the harness, the retry controller, the verify lock, the absent admission check, the console and the brake. The belief of the harness was that the build cache depends only on the declared inputs. The belief of the retry controller was that the failure was transient.
5. **What went right.** The volume rule of step A4 fired the brake, and the BRAKE procedure captured the check-in.
6. **Candidate actions.** These four actions are `engineer`:
   - a private cache and `HOME` in the test harness (C1);
   - a classification before each retry, a retry limit, and no retry under load (C2);
   - an admission check that counts console suites as work that can wait (C3);
   - a gc test that calls no real GitHub (C4).

   A cap of one console suite during a wave is an `administrative` action for C3, paired with the admission check and with an expiry.
7. **Restart gate.** For the countermeasure (ADR-0175 decision 18), the C1 harness fix must merge, and its proof must pass on main. The gate refuses while `git merge-base --is-ancestor 5a2c4acaf origin/main` exits 1.
8. **Effectiveness.** Over the next `incident.retro.effectiveness_waves` waves, the class `host-state-test` stays at zero, and the retry amplification stays under `incident.retro.retry_ratio_budget`. A seeded replay with a large `GOCACHE` leaves the harness test green.

## Check the red flags

| Thought | Correction |
|---|---|
| "The model found the cause, so it is confirmed." | A cause without a proof is a hypothesis or is inconclusive (ADR-0175 decision 10). Models find the deciding step 14.2% of the time ([Who&When](https://arxiv.org/abs/2505.00212)). |
| "I remember the time, so I write about 10:00Z." | A time comes from a file or a signal, or it is `unknown`. |
| "This row was wrong, so I fix it in place." | Add a new row with `Amends:` and the reason. The old row stays. |
| "One record is enough for a theme." | A theme cites two records or more. One record is the subject of issue-analyze. |
| "We have the fix, so we write the actions now." | Actions open in the state `analyzed`. Learn first, then act. |
| "A runbook line fixes it." | A document is `weakest`. Each cause needs an `engineer` action or stronger. |
| "The fix merged, so the wave can restart." | The restart needs the three conditions of ADR-0175 decisions 16 to 19: containment, countermeasure and monitor. |
| "The class did not recur in one wave, so the fix works." | The check window is `incident.retro.effectiveness_waves` waves, with a guard fire or a seeded replay. |
| "The lesson is in memory, so it is learned." | A lesson is promoted only as a guard, a gate or a test. |
| "The source address is enough." | A source address can be a temporary file. Keep the content under its sha256. |
| "The model cited it, so it exists." | Code resolves each cite: each id, `path:line`, quotation and URL. Models invent some citations. |
| "The evals pass on one family, so the skill works." | Report pass^3 for each family. One family does not predict another. |

## References

- [issue-record](../issue-record/SKILL.md): one record for each incident; its session log is frequency data for step 5.
- [issue-analyze](../issue-analyze/SKILL.md): the cause of one incident, with the rejected alternatives, the intervention proof and the deciding step.
- [retro](../retro/SKILL.md): the lessons of one cycle, with the same promotion rule.
- [docs-write](../docs-write/SKILL.md): the §Retrospective template in `references/templates.md`.
- [console-checkin-sop.md](../../docs/operations/console-checkin-sop.md): the check-in steps and the BRAKE procedure.
- [ADR-0175](../../docs/architecture/adr/0175-every-issue-goes-through-one-deterministic-evidence-process-and-its-record-matches-the-true-history.md): the one home of the triggers, the restart conditions and the proof rule.
- [incident-retrospective-2026-11.md](../../docs/plans/incident-retrospective-2026-11.md): the plan, its components, its verbs and the policy keys.
- [incident-knowledge-base-2026-11.md](../../docs/plans/incident-knowledge-base-2026-11.md): the record, the bundle and the `evolve issue` verbs.
- Outside sources: [CAST handbook](https://psas.mit.edu/get_file.php?name=CAST_handbook.pdf), [Safety-I and Safety-II](https://www.england.nhs.uk/signuptosafety/wp-content/uploads/sites/16/2015/10/safety-1-safety-2-whte-papr.pdf), [RCA² action hierarchy](https://www.ihi.org/library/tools/rca2-improving-root-cause-analyses-and-actions-prevent-harm), [Lunney and others, postmortem action items](https://sre.google/static/pdf/login_spring17_09_lunney.pdf), [Agent Skills specification](https://agentskills.io/specification).
