# Plan: a verifier check confirms each blocking audit finding before it drives a repair round

- **Status:** proposed, 2026-11-29.
- **Item:** `review-finding-verifier-vote` (priority high, console-owned). **Research:** [code-review-at-anthropic-2026-10](../research/code-review-at-anthropic-2026-10.md), section 5, rank 2. **Case:** [cycle 2035](../incidents/2026-10-27-cycle-2035-repair-loop.md). **Sibling plan:** [review-diff-only-audit-rereview-2026-11](review-diff-only-audit-rereview-2026-11.md) (section 11 names this work as its follow-up). **Policy:** [ADR-0126](../architecture/adr/0126-every-iterative-loop-converges-or-escalates.md) decisions 6, 8 and 9, as amended by [ADR-0168](../architecture/adr/0168-from-round-2-the-audit-re-reviews-the-repair-diff-and-a-late-finding-is-filed.md). **Stage contract:** [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md).
- **Decision record:** none. Every decision here is reversible by one policy key (D9). The spec of record lands with the build (K9).

## 1. Request

The inbox item says: "Separate verifier agents vote on each blocking finding. The finding blocks only if enough verifiers agree it is real." Its fix field says: "Design first. Choose the vote size, the tier of the verifiers and the threshold, and measure the cost against saved repair rounds. Reuse the falsification check of ADR-0126 decision 6."

The acceptance criteria of the item:

1. This plan scores at least two vote designs on cost and recall.
2. On the cycle 2035 findings M3 and H1, the vote result is recorded in shadow.
3. The stage is shadow first. Enforce comes only after a soak shows no lost true defect.

The operator ruled on 2026-10-27 that the build waits for the LLM isolation work (the item deps). This plan is the design step only.

**Terms used throughout:**

- **Blocking finding:** a finding that drives a repair round. ADR-0158 decision 4 says it is HIGH or above, or a gate fails on it, or the audit proves it red.
- **Vote candidate:** a blocking finding that no deterministic gate proves. Only a candidate is voted.
- **Verifier seat:** one fresh LLM seat that judges one finding and nothing else.
- **Vote:** the answer of one verifier seat: `CONFIRM`, `REFUTE` or `UNSURE`.
- **Outcome:** the host result of the votes on one finding: `confirmed` or `refuted`.
- **Lost true defect:** a finding that the vote drops and that later proves real (section 9).

## 2. Facts

**F2.1** Nothing votes on a finding today. The research found no vote and no filter of a noisy finding, and it ranks the vote second by expected saving (`docs/research/code-review-at-anthropic-2026-10.md:117`, `:176`).
*Implication:* the build has no existing vote code to extend.

**F2.2** ADR-0126 decision 6 says "Every blocking finding passes that check" and "A dispute goes to an adjudicator, never to another round" (`docs/architecture/adr/0126-every-iterative-loop-converges-or-escalates.md:65-66`). The falsification check has a type, `Falsification`, with the values `survived` and `refuted` (`go/internal/convergence/convergence.go:35-39`), and a field `Finding.Falsification` (`:77`). The late rule reads it: a finding below the bar, or a refuted finding, is filed (`go/internal/convergence/findings.go:73`).
*Implication:* the vote is the producer that the type waits for. No production code writes the field today (sibling plan F2.9).

**F2.3** ADR-0126 decision 9 says "CRITICAL is never deferred, and no audit FAIL becomes a PASS" (`:73`). The auditor sentinel owns the verdict, and a host gate can only force FAIL (sibling plan F2.5, `go/internal/phases/audit/classification.go:59-67`).
*Implication:* the vote cannot change the verdict. A design that drops a finding and lifts a FAIL breaks decision 9.

**F2.4** A finding drives a repair round through `fixability.Classify`. It sorts each defect into lane or hand-off, and it marks a blocker with `isBlockerFinding` (`go/internal/fixability/fixability.go:43`, `:53`, `:152-155`). A HIGH or CRITICAL finding is a blocker. A finding with a path in `RedPaths` is also a blocker.
*Implication:* one input to `Classify` can remove a refuted finding from the repair set. The verdict path is not touched.

**F2.5** A repair round is the cost to avoid. In cycle 2035, repair round 2 cost about 51.6 LLM minutes of tdd and build (`docs/architecture/packages/internal-cyclespend.md:26`). The four audit rounds cost 19.0 LLM minutes, which is 4.75 minutes for each round (`docs/incidents/2026-10-27-cycle-2035-repair-loop.md:68`, synthesis for the mean).
*Implication:* one avoided repair round pays for about 10 audit rounds of work. A vote costs less than a round when it needs few LLM calls.

**F2.6** Cycle 2035 has no false finding in its table. M1, M3, H1, F1 and F2 were real defects (`docs/incidents/2026-10-27-cycle-2035-repair-loop.md:120-126`). The research gives no precision measure either (research `:Limits`).
*Implication:* the case cannot show a saving. It can show only that the vote loses no true defect. The saving needs shadow data (section 9).

**F2.7** The code has a pattern for a second seat that judges one artifact. `auditfix.Reviewer` has `ReviewSeat(ctx, avoid Seat)`, which picks a fresh seat that is not the auditor seat, and `Review`, which judges one patch (`go/internal/auditfix/auditfix.go:90-93`). The handler returns `no_review_seat` when no independent seat exists (`:27`, `:177-182`).
*Implication:* the verifier port copies this shape, so the vote reuses the bridge dispatch and the seat rule.

**F2.8** The routing data has four canonical tiers: `fast`, `balanced`, `deep`, `top` (`go/internal/modelcatalog/refresh.go:8`). Today every non-floor phase runs agy first and Claude second, and the deep tier runs on Claude only (`docs/plans/cli-routing-table-2026-10.md:46-47`). ADR-0126 decision 8 says that two efforts of one model have correlated errors, and a deterministic fact must settle a dispute (`:72`).
*Implication:* a verifier on the `balanced` tier runs on another model family than a Claude auditor. That gives the first vote an uncorrelated error for free.

**F2.9** The sibling plan already wires a stage key, a shadow signal and a one-way check for the audit (`go/internal/policy/convergence.go:26-35`, sibling plan D6 and D8). Its section 11 says: "Falsification run. A fresh read of the cited location and the certificate, with its own persona, `cli_routing` row, cell read grants and an isolation test."
*Implication:* this plan builds that follow-up. The vote outcome is the falsification result.

**F2.10** Outside practice. The Claude Code team posts a finding only after "a separate group votes on each finding, and it only gets posted if enough of them agree it's real" (research `:49`, article of 2026-10-15). It gives no precision, recall or cost.

- A study of LLM adjudication of static-analysis alerts reports that majority voting raised recall from 98.3% to 99.4% for one model. Specificity rose from 94.4% to 97.4%. A tuned threshold matched or beat plain majority ([arXiv 2607.09979](https://arxiv.org/html/2607.09979), July 2026).
- Another study finds that majority voting over imperfect judges can amplify error, and that more calls can lower the precision ceiling ([arXiv 2610.23255](https://arxiv.org/pdf/2610.23255), October 2026).
- A study of code feedback finds that an ensemble beats one validator. The true-negative rate stays poor, because the judges agree too readily ([arXiv 2510.11822](https://arxiv.org/pdf/2510.11822), October 2025).
- A study of policy audits finds that an LLM judge over-flags: 24% precision and 90% recall ([arXiv 2610.22124](https://arxiv.org/pdf/2610.22124), October 2026).
- A study of patch judging proposes the fraction of REJECT votes as a rejection score. Its first goal is a low false-rejection rate ([arXiv 2610.18089](https://arxiv.org/pdf/2610.18089), October 2026).
- A study of vulnerability detection reports that a verifier of agent reports adds about 8.3% F1. A serial check adds about 1.5 times the latency ([arXiv 2604.21282](https://arxiv.org/html/2604.21282), April 2026).

Searches ran on 2026-11-29. The results are preprints on other tasks. No source measures a vote on audit findings of a coding agent.

*Implication (synthesis):* judges agree too readily, so a REFUTE is the rare and informative vote. A rule that drops a finding only on strong agreement to refute fits the data. A plain majority treats the two errors as equal, and they are not. A wrongly dropped defect costs more than a wrongly kept false finding.

## 3. Goals and non-goals

| Goal | Measure | Target |
|---|---|---|
| The vote never drops a true defect | lost true defects in the fixtures and in the shadow soak | 0 |
| The vote never changes a verdict | fixtures where the host turns FAIL into PASS or WARN | 0 |
| A refuted HIGH does not start a repair round | repair rounds started for a refuted-only set, at enforce | 0 |
| The vote costs less than the rounds it saves | verifier LLM minutes against avoided repair minutes, per wave | cost below saving, measured in shadow |

Non-goals:

- The vote does not change the verdict (F2.3).
- The vote does not act on a CRITICAL finding. It records the vote only (D4).
- The vote does not act on a finding that a deterministic gate proves (D3).
- The plan does not change round 1 of the audit or the round budget.

## 4. Candidate designs

Criteria: **C1** keeps recall: a true defect is dropped only on strong, independent agreement. **C2** cost: LLM calls for each blocking finding, and the break-even rate. **C3** uncorrelated error between voters. **C4** keeps decision 9: the host never lifts a verdict. **C5** one home and no new ambient flag. **C6** reuses the bridge, seat and stage patterns of the repo.

For the cost, one audit round is 4.75 LLM minutes (F2.5). One verifier call is an estimate: 1.0 minute on `balanced` and 2.0 minutes on `deep`. The shadow signal measures the real numbers. A round has n = 2 vote candidates. Section 8 shows the break-even.

| Design | Idea | C1 | C2 calls per candidate, minutes per round | C3 | C4 | C5 | C6 |
|---|---|---|---|---|---|---|---|
| A. Three same-tier verifiers, majority | 3 `deep` verifiers. The finding blocks if at least 2 confirm. | drops on 2 wrong votes of 3 | 3 calls, 12.0 minutes | no: one family, correlated | yes, if the vote never lifts | yes | yes |
| B. Cascade, refute needs two | 1 `balanced` verifier from another family. A `CONFIRM` ends the vote. A `REFUTE` goes to 1 `deep` verifier. The finding drops only if both refute and each refute cites resolvable evidence. | drops on 2 wrong votes of 2 | 1 call when confirmed, 2 when refuted, about 2.8 minutes | yes: the first verifier is another family | yes | yes | yes |
| C. Deterministic check only | The host checks that the cited path and line exist and that the quote is present. No LLM. | cannot refute a reasoning claim | 0 calls | n/a | yes | yes | yes |
| D. Auditor self-check | The auditor seat re-reads its own finding. | drops on 1 wrong vote | 1 call, in the loaded session | no: same seat | yes | yes | no: ADR-0154 isolation says one seat does not judge itself |
| E. Three verifiers, drop on unanimous refute | As A, but the finding drops only if all 3 refute. | drops on 3 wrong votes of 3 | 3 calls, 12.0 minutes | no | yes | yes | yes |

**Scores for recall, under an assumption.** Let p be the chance that a verifier wrongly refutes a true defect, and assume the verifiers err alone. This is an optimistic assumption (F2.8, F2.10), so the figures give an order only.

| Design | Chance of a lost true defect | At p = 0.10 |
|---|---|---|
| A | 3p²(1−p) + p³ | 0.028 |
| B | p² | 0.010 |
| D | p | 0.100 |
| E | p³ | 0.001 |

Why B wins:

- B has the lowest cost of the LLM designs, because most findings are true and end at one cheap call (F2.6).
- B loses fewer true defects than A at equal p, and its first voter is of another family. This removes part of the correlation that makes a majority of one family weak (F2.8, F2.10).
- B uses the asymmetric rule that the research on judges supports: a REFUTE must earn its place (F2.10).
- E loses fewer defects than B, but it costs 4 times as much. Section 11 lists E as the fallback if the shadow soak finds a lost true defect.

Why not C alone: a deterministic check cannot refute a claim like "the test does not probe the change". B keeps C as a step: the host checks the evidence quote of each REFUTE (D5).

Why not A: it costs 3 calls for every finding, including the true ones. Its break-even is about 23% (section 8). The study of majority voting also finds that more calls can lower the precision ceiling (F2.10).

Why not D: it fails the isolation rule, and a seat that wrote a claim does not refute it.

## 5. Decisions

| Id | Decision | Because | Rejected |
|---|---|---|---|
| D1 | Design B: a cascade of two verifier seats. The first runs at tier `balanced`, on a family other than the auditor family when the routing table allows it. The second runs at tier `deep`. | F2.5, F2.8, F2.10, section 4 | A and E: they cost 3 calls for each finding |
| D2 | The rule is one-sided. The outcome is `refuted` only if both verifiers answer `REFUTE` with evidence that the host resolves. Any `CONFIRM`, `UNSURE`, timeout, error, malformed answer or missing seat gives `confirmed`. | F2.3, F2.10 | a majority rule: it treats a lost defect and a kept false finding as equal |
| D3 | The host votes only a vote candidate. A finding that a gate proves, or that the audit proves red, is never voted. | ADR-0158 decision 4 (`docs/architecture/adr/0158-*.md:31`), F2.4 | a vote on every finding: a deterministic proof is stronger than a vote |
| D4 | A CRITICAL finding is voted and recorded. It is never dropped, at any stage. | F2.3 | drop a refuted CRITICAL: breaks decision 9 |
| D5 | A `REFUTE` carries a quote and a `path:line`. The host reads the audited tree and counts the vote only if the quote is present at that place. The tree is the one that the audit bound (sibling plan D2b). | F2.8: a deterministic fact settles a dispute | trust the verifier text: an LLM claim is not evidence |
| D6 | The verifier sees one finding: its id, severity, title, certificate, the cited files, and the repair hunks when the sibling scope exists. It never sees the other findings, the audit verdict, or the other vote. | ADR-0154 isolation (`docs/architecture/llm-isolation.md`), correlation control | show the full audit report: it anchors the verifier on the claim |
| D7 | The vote changes only repair routing. A `refuted` finding leaves the `Defects` input of `fixability.Classify`, is filed as a follow-up with both votes. `Falsification` becomes `refuted` in the convergence input. The auditor and the gates keep the verdict. | F2.2, F2.3, F2.4 | lift the verdict: breaks decision 9 |
| D8 | When every blocking finding of a FAIL is refuted, the cycle does not start a repair round. It goes to the existing decision path with the reason `refuted_only`, which stops and hands off. The cycle never gets a PASS. | F2.3, ADR-0126 decision 6: a dispute goes to an adjudicator | route to repair: it spends the minutes that the vote saves |
| D9 | One stage key: `workflow.convergence.finding_vote.stage`, default `shadow`, next to `audit_rereview` in `ConvergencePolicy`. | ADR-0167 decisions 2 and 9; the pattern at `go/internal/policy/convergence.go:26-35` | a flag in the environment: ADR-0156 refuses it. The key `workflow.convergence.stage`: its flip changes every loop |
| D10 | A cap bounds the cost. The host votes at most 6 candidates for each audit round, highest severity first. It confirms the rest without a vote. The verifier calls count in the cycle spend ledger. | F2.5, ADR-0126 convergence rule | no cap: a long report can cost more than a repair round |
| D11 | A vote that fails in `shadow` changes nothing. At `shadow` the host runs the votes and writes the record, and it still sends every blocking finding to repair. | ADR-0167 | enforce at once |

**Worked example (a synthetic fixture, built from the incident table).** The audit of repair round 2 reports H1 (HIGH, "test helper counts `.bump.lock`"). The finding is a vote candidate, because no gate named it before the audit.

1. The `balanced` verifier reads H1 and the cited helper. It answers `CONFIRM`. The vote ends with one call. Outcome: `confirmed`. H1 drives repair round 2 as it did in cycle 2035.
2. Now plant a false finding: copy H1 and cite a helper line that does not contain the claim. The `balanced` verifier answers `REFUTE` with a quote. The host reads the tree, and the quote is present.
3. The `deep` verifier answers `REFUTE` with its own quote. The host resolves it. Outcome: `refuted`. At `enforce`, H1 leaves the repair set and a follow-up item holds both votes.
4. If the `deep` verifier answers `CONFIRM`, the outcome is `confirmed`. The cost was 2 calls and the result was safe.

## 6. Components

Each new code name is a proposal. The builder reads each module and lists its real exports before it calls them. The code index can be one commit behind `origin/main`, so refresh it first.

| Id | Component | Home | Red test first |
|---|---|---|---|
| K1 | Pure rule `Decide(votes []Vote) Outcome`. `refuted` only for two `REFUTE` votes with resolved evidence (D2). Pure, so it holds the whole truth table. | new leaf package `go/internal/findingvote` | T1, T2 |
| K2 | Candidate selection: from the parsed findings, drop the gate-proven and red-path findings, order by severity, cap at 6 (D3, D10). It reuses the finding parser and the red-path rule of `fixability`. | `go/internal/findingvote`, with one export from `go/internal/fixability` | T3 |
| K3 | Evidence check: a `REFUTE` counts only if its quote is at its `path:line` of the audited tree (D5). | `go/internal/findingvote` | T4 |
| K4 | Port `Verifier` with `Seat(ctx, tier, avoid)` and `Vote(ctx, Request)`, copied from `auditfix.Reviewer` (F2.7). The adapter runs a fresh bridge dispatch in a read-only cell. It passes only the D6 inputs. | port in `go/internal/findingvote`, adapter in `go/cmd/evolve/` | T5, T6 |
| K5 | Persona `agents/evolve-finding-verifier.md`, a `cli_routing` row for the role with tiers `balanced` then `deep`, and the floor profile entry. The answer format is one block: `vote`, `quote`, `path:line`, one reason. | `agents/`, routing data (`go/internal/policy/routing_defaults.json`), profiles | T7 |
| K6 | Host step after audit classification: select, dispatch in parallel through the bridge fan-out cap, decide, write `finding-votes.json`. Emits the signal `FINDING_VOTE`. It runs at `shadow` and `enforce` and never changes a verdict. | new `go/internal/core/audit_finding_vote.go`, called from the audit-fail path (`go/internal/core/audit_fail_decision.go:27`) | T8, T9 |
| K7 | Enforce effect: `Classify` takes a set of refuted ids and omits them from lane and blocker lists. The convergence input sets `Falsification` to `refuted`. A FAIL with only refuted blockers gets the reason `refuted_only` (D7, D8). | `go/internal/fixability/fixability.go:43`, `go/internal/core/audit_repair_convergence.go` | T10, T11 |
| K8 | Stage key `finding_vote.stage`, its closure and scorer, and the label store for lost true defects (section 9). | `go/internal/policy/convergence.go`, `go/internal/gateregistry/seed_stages.go`, `core/` | T12, T13 |
| K9 | Docs: the spec of record `docs/architecture/finding-verifier-vote.md`. Also the amendment line in ADR-0126 decision 6, convergence-policy section 4 and the package notes. Run `evolve signals codes generate` for the signal code table. | `docs/` | `evolve docs ste-lint --strict`, T14 |

The protected surface is the manifest in `go/internal/guards/integrity_surface.go`. The builder checks each path with `guards.IsProtectedSurface` before it edits. The sibling plan lists these fenced files: `classification.go`, `audit.go`, `agents/evolve-auditor.md`, `reportdoc/`, `core/defectledger/` and `gateregistry/`. K5 adds a new persona and K8 edits `gateregistry/`, so the console builds K5 and K8 and the integration batch merges them. K6 adds a call in `core`. If that file is fenced, the console builds K6 as well.

## 7. Order

1. K9 first for the spec draft, so that the review sees the contract before code.
2. K1, K2, K3. They are pure, have no live effect, and hold the recall guarantee.
3. K4 and K5. The port, the persona and the routing row. Add the isolation test with them.
4. K6 and K8 at `shadow`. The votes run and the record is written. Nothing else changes.
5. K7 last. The enforce effect needs the sibling scope (T10) and the stage actor port.

Each step is inert until the next one wires it. The verdict and the repair path stay as today until step 5.

## 8. Cost against saving

The model uses the estimates of section 4. It is a plan input, not a result.

| Quantity | Value | Source |
|---|---|---|
| Repair round avoided | 51.6 LLM minutes | F2.5 |
| Candidates per audit round (n) | 2 | assumption; the signal measures it |
| Design B, all confirmed | n × 1.0 = 2.0 minutes | estimate |
| Design B, a share r = 0.2 escalates | 2.0 + 0.2 × n × 2.0 = 2.8 minutes | estimate |
| Design A | n × 3 × 2.0 = 12.0 minutes | estimate |
| Break-even for B | 2.8 ÷ 51.6 = 5.4% of audit rounds | synthesis |
| Break-even for A | 12.0 ÷ 51.6 = 23% of audit rounds | synthesis |

The break-even is the share of audit rounds in which a repair round starts only for a refuted finding. B pays for itself if one audit round in 19 avoids a repair round. A needs one in 4. Parallel dispatch keeps the added time near one verifier call, not the sum. F2.10 reports about 1.5 times the latency for a serial check.

**What changes our mind:** if the shadow data shows a refute-candidate rate below 5% of voted HIGH findings, the saving is near zero. Then keep K1 to K6 as a record, and use the vote only for the late-HIGH check of the sibling plan.

## 9. Rollout and the proof of recall

- **Stage:** `workflow.convergence.finding_vote.stage`, default `shadow` (D9). It has its own signal, closure and scorer (ADR-0167).
- **Shadow record:** each voted candidate writes one record: finding id, severity, both votes with quotes, the outcome, the minutes of each call, and `would_drop`. The `FINDING_VOTE` signal carries the counts and the verifier minutes.
- **Replay of M3 and H1 (acceptance 2).** The real reports of cycle 2035 are gone from the runtime plane (sibling plan F2.10). So the replay has two parts:
  - a fixture test with a scripted verifier port, shaped from the incident table (`:122`, `:124`). It proves that a vote record exists for M3 and H1, and that both outcomes are `confirmed`;
  - the live shadow records of the first repaired cycles. They replace the replay of real reports.
- **Label of a lost true defect.** A `would_drop` finding is a lost true defect when one of these facts holds later:
  - the repair diff changes the cited location, and the next audit marks the finding FIXED with evidence;
  - a later audit round or a console review reports the same finding again;
  - a gate fails on the cited path.

  The label comes from code, never from an LLM statement.
- **Flip rule:** flip to `enforce` with `evolve stage verify` after three facts hold.
  - 2 shadow waves have a verified chain.
  - At least 5 `would_drop` decisions have a label.
  - 0 lost true defects.

  With fewer than 5 labeled decisions the stage stays at `shadow`, because silence is not proof (ADR-0167 decision 17). The enforce path (K7) must exist. Its wiring test must drive the stage at `enforce` through the production entry point.
- **Rollback:** one lost true defect after the flip returns the key to `shadow` and starts the design E fallback (section 11).
- **CI parity:** `go test -count=1` on Linux and macOS with Go 1.23. The tests use a scripted verifier and a temp repository. No test calls an LLM.

## 10. Tests (red first)

| Test | Package | What it proves | Acceptance |
|---|---|---|---|
| T1 `TestDecideRefutesOnlyOnTwoResolvedRefutes` | `findingvote` | A table of all vote pairs. Only `REFUTE` plus `REFUTE` with resolved evidence gives `refuted`. | 3 |
| T2 `TestDecideFailsSafeOnEveryOddInput` | `findingvote` | `UNSURE`, timeout, error, malformed answer, a missing second seat and an empty vote list each give `confirmed`. A mutant that uses a majority rule fails it. | 3 |
| T3 `TestCandidatesSkipGateProvenAndCap` | `findingvote` | A red-path finding is not a candidate. Eight HIGH findings give 6 candidates, ordered by severity. A CRITICAL is a candidate and is marked record-only. | 3 |
| T4 `TestRefuteQuoteMustBeInTheAuditedTree` | `findingvote` | A `REFUTE` with a quote that is absent at its line counts as `UNSURE`. A quote at the right line counts. | 3 |
| T5 `TestVerifierSeesOnlyItsFinding` | `findingvote` | The request holds the finding, its cited files and the hunks. It holds no other finding, no verdict and no other vote. | 2 |
| T6 `TestSecondSeatDiffersFromFirstAndAuditor` | `findingvote` | Seat selection avoids the auditor seat and the first verifier seat. With no independent seat the result is `confirmed`. | 3 |
| T7 `TestVerifierRoleRoutedAndFloorProfiled` | `policy` | The routing table has the role, and the floor profile lists it. The persona exists and the answer format is parseable. | 2 |
| T8 `TestReplayCycle2035M3AndH1RecordedAndConfirmed` | `core` | The fixture of M3 and H1 gives one record for each, with both outcomes `confirmed`, and no lost true defect. | 2, 3 |
| T9 `TestShadowChangesNothing` | `core` | At `shadow`, the repair set, the verdict and the convergence input are byte-equal to today, and the record and the signal exist. | 3 |
| T10 `TestPlantedFalseFindingIsRefutedAtEnforce` | `core` | A planted false HIGH, with two scripted `REFUTE` votes that resolve, leaves the repair set and becomes one follow-up. A true HIGH with one `CONFIRM` stays. | 3 |
| T11 `TestRefutedOnlyFailStopsAndNeverPasses` | `core` | A FAIL with only refuted blockers gets `refuted_only`, starts no repair round and keeps the verdict FAIL. A table of 8 FAIL fixtures all stay FAIL. | 3 |
| T12 `TestStageActorAtEnforce` | `core` | A `StageActor` spy fires at `enforce` through the production entry point. | 3 |
| T13 `TestLostTrueDefectLabelFromCode` | `core` | A `would_drop` finding that the repair diff fixes is labeled lost. The label reads no LLM text. | 3 |
| T14 docs check | `docs` | ADR-0126 decision 6 links the spec, and convergence-policy states the one-sided rule. | 1 |

T9 is a guard that passes today. The other tests are red before the build. Each test names a behavior, so a builder cannot satisfy it with an empty function (see the gamed guard in the cycle 2035 record).

## 11. Risks

| Risk | Control |
|---|---|
| A true defect is dropped | The rule needs two resolved REFUTE votes (D2, D5). The flip needs 0 lost true defects (section 9). Fallback: design E, which needs 3 refutes. |
| The verifiers err together (one family, the same prompt) | The first seat is another family when the table allows it (D1). A deterministic quote check backs each refute (D5). |
| The vote costs more than it saves | The cap (D10), the one-call path for a confirm, and the shadow measure of minutes against section 8. If the refute rate is below 5%, stop at record-only. |
| The vote lifts a FAIL through a bug | The host calls no verdict path. T11 holds 8 FAIL fixtures. |
| The verifier reads more than its finding | D6 and T5. The isolation test runs in the cell, not in the prompt. |
| The planted-false fixtures do not look like real false findings | The shadow record is the real proof. The fixtures prove only the mechanism. |
| Dependencies are open | The build waits for `cli-capability-negotiation`, `cli-neutral-profiles-and-personas` and `selfheal-repair-cycle-path`, and for the core `StageActor` port. The sibling plan notes that three other deps are already consumed. |

## 12. Follow-up (not in this item)

- **Design E.** Three verifiers with a unanimous refute, if a true defect is ever lost.
- **A vote on a CRITICAL.** It needs its own decision, because decision 9 forbids a deferral today.
- **Verifier tuning.** A past-bug corpus (research rank 6) can score the verifier prompt on each prompt or model change.

## 13. Open questions

- **Q1:** which model family does the auditor use at the deep tier on a given day? The first verifier avoids that family. The builder reads the routing table at dispatch time and does not hard-code a family.
- **Q2:** who adjudicates a `refuted_only` stop? D8 uses the existing stop and hand-off path. If the console wants a live adjudicator seat, that is a separate decision under ADR-0126 decision 6.
- **Q3:** is `core/audit_fail_decision.go` inside the fence? The builder checks with `guards.IsProtectedSurface` and routes K6 to the console if it is.
