# Plan: judge each change of the loop at the layer where it acts, with randomized arms and a protected judge

- **Status:** proposed, 2026-12-02.
- **Design:** [loop-eval](../architecture/loop-eval.md). **Decision:** [ADR-0179](../architecture/adr/0179-the-loop-is-judged-by-an-eval-that-measures-each-change-at-the-layer-where-it-acts.md). **Research:** [loop-eval-design-2026-12](../research/loop-eval-design-2026-12.md), with the verbatim source under [sources/2026-12-02-coding-agent-loop-eval-design](../research/sources/2026-12-02-coding-agent-loop-eval-design/report.md).
- **Builds on:** the layered-latency set. It is the one home of the layers, the critical path, the Track M verdict and the ledger of changes: [layered-latency](../architecture/layered-latency.md), [its plan](layered-latency-2026-12.md) and [ADR-0178](../architecture/adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md).
- **Rules:** M1 to M8 of [operating-policy section 0.1](../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change), in particular M7.

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Goals and non-goals](#3-goals-and-non-goals)
- [4. Candidate designs](#4-candidate-designs)
- [5. Decisions](#5-decisions)
- [6. Components](#6-components)
- [7. Order](#7-order)
- [8. Verification](#8-verification)
- [9. Risks](#9-risks)
- [10. Open questions](#10-open-questions)

## 1. Request

The operator gave these mandates on 2026-12-02:

> "Make sure all research reports and docs are all collected under docs folder, this is the mandatory requirement to store in a structured folder"
>
> "Building the eval is your highest priority and use the research skill to formalize the design and plan by referencing others works"

The operator chose the layout of the first mandate. Each report gets an STE research dossier `docs/research/<topic>-<yyyy-mm>.md`. Its raw report and notes are copied verbatim to `docs/research/sources/<yyyy-mm-dd>-<slug>/`, as `report.md` and `notes/<file>.md`. The STE lint leaves out only those source folders, an operator-approved gate change. [Spec section 0](../architecture/loop-eval.md#0-the-operator-mandates) maps each element of the two mandates to this design.

The eval also serves M7 of the latency policy, quoted from the same day: "You must know how much time reduced with real data generated from the loop for each of your changes."

## 2. Facts

| Fact | Research id |
|---|---|
| The sample for one 20% effect differs by 10 to 100 times between layers. A triage call needs 13 calls in each arm; the cycle needs about 700 shipped cycles. | F1.2 |
| Nine of 34 cycles ended within 12 minutes, so a sample of ships only is survivorship. | F1.3 |
| One wave gives a ship rate interval of 31% to 63%. A 10-point effect needs about 382 cycles in each arm. | F1.5 |
| The ICC of the loop is not measured. At 0.1 and 30 cycles, the effective n is about 8. | F1.6 |
| X = S·U/W is exact only when U counts lane-hours. With that U, wave 194 gives 0.513 ships per hour. | F1.8, F1.10 |
| W of wave 194 splits into 1.24 first pass, 3.53 rework and 1.93 waste, and 72.9% of the lane time was rounds after the first. | F1.9 |
| PQ2 has no valid data, and the replay harness Q9 is not started. | F1.13, F1.14 |
| `McNemarExact` and `internal/stagescore` exist. | F1.15 |
| `.evolve/policy.json` is protected. No metric reader is. | F1.16 |
| Two hard rules forbid a feature flag and a control value from the environment. | F1.17 |
| `evolve eval` already names the cycle evals. | F1.18 |
| A change point says when, not which change. | P3.4 |
| Concurrent arms on one machine detect effects of 10% or less. | P3.5 |
| Two whole waves in each arm never go below p = 0.33. | P3.8 |
| About 30% of SWE-bench Pro is broken, and weak tests pass about 11% of wrong patches. | P4.1, P4.2 |
| A build replay comparison costs about 60 lane-hours, two times the idle slot-hours of wave 194. | P4.11 |
| Self-optimizers removed their reward markers and sped up the clock of a scorer. | P5.1, P5.2 |

## 3. Goals and non-goals

**Goals.** The goals G1 to G6 of [spec section 1](../architecture/loop-eval.md#1-goals) are the goals of this plan. In short:

1. Before the first verdict, the judge is out of reach and the noise of each layer is calibrated.
2. Each change that claims an effect gets one of four verdicts from a randomized comparison at its acting layer.
3. Success and quality come from repeated tries of frozen tasks, with a sealed holdout.
4. Throughput splits into the terms that a change moves.
5. From phase P4, each enforce flip cites a verdict.

**Non-goals.**

- This plan makes no phase faster. The 10x throughput plan does that, and its levers are the first customers of the eval.
- This plan does not replace the Track M verdict or the regression rule of layered-latency. It refines the verdict of a change that a policy key selects.
- This plan adds no hosted eval service, no MCP server and no GitHub dependency between releases.
- This plan adds no new spend. A build replay runs only in idle slots.

## 4. Candidate designs

Five designs were scored. Each criterion has a score from 1 (bad) to 5 (good).

- **A. Waves before and after, with a change-point monitor.** The Track M verdict of layered-latency, one timed-path change for each measured wave, and an E-Divisive monitor.
- **B. An offline benchmark only.** A replay set of frozen tasks with LLM judges. No live attribution.
- **C. A layered randomized eval with a protected judge.** The `experiments` table, concurrent arms and switchbacks, A/A first, four verdicts, a replay harness with a sealed holdout, and the judge in the protected surface.
- **D. A hosted eval platform.** Braintrust, LangSmith or promptfoo, with a runtime flag for each change and a gate in CI.
- **E. A runtime flag for each change.** The advice of the notes: concurrent arms selected by one flag in the code for each change.

| Criterion | A | B | C | D | E |
|---|---|---|---|---|---|
| Valid attribution with real loop data (a knock-out: M7) | 2 | 1 | 5 | 3 | 5 |
| Waves to a verdict for a 20% effect at L0 | 2 | 4 | 4 | 4 | 4 |
| Resistance to gaming by the loop | 2 | 3 | 5 | 2 | 2 |
| Fit to the house rules | 5 | 4 | 5 | 1 | 1 |
| Cost to build | 5 | 3 | 2 | 3 | 3 |
| **Total** | 16 | 15 | 21 | 13 | 15 |

**Why C wins.** Valid attribution with real loop data is the knock-out criterion, because M7 asks for it. Only C and E score 5 there. E breaks two hard rules (F1.17) and leaves its judge open to the loop. C is the only design that scores 5 on validity, gaming and the house rules.

**The reasons for the low scores.**

- A: a before and after comparison has one cluster in each arm, so it cannot attribute a change (P3.4). Two waves in each arm never reach p < 0.33 (P3.8).
- B: production never repeats an item, so a benchmark gives no real loop data for latency and throughput (F1.14). Public suites are broken in part (P4.1, P4.2).
- D: the hosted Evals API of OpenAI shut down on 30 November 2026 (P7.3). A flag and a CI gate break the house rules and [ADR-0177](../architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md).
- E: one flag in the code for each change is a feature flag, and it stays in the code after the experiment (F1.17).

**The cost of C.** C has 20 slices in five phases (section 6). It accepts this cost because it reuses parts that exist. They are the protected surface, `policy.StageKeys`, `McNemarExact`, `internal/stagescore`, `evolve agent run`, the CPU-token pool and the ledger of layered-latency.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Judge each change at its acting layer. Whole-cycle and wave numbers are guardrails, pooled across waves. | F1.2, F1.3, P3.2 | The cycle time as the primary metric: about 700 shipped cycles in each arm. |
| D2 | Use the layers L0 to L4 of layered-latency, and map the eight layers of the report onto them (spec section 3.1). | R1 | Eight new layer names: two homes for one belief. |
| D3 | X = S·U/W, with U as lane-hours over the slot capacity, and W split into first pass, rework, waste and gaps. | F1.8, F1.9, F1.10 | U as the share of slot-hours used: it overstates X by 16% in wave 194. |
| D4 | Each experiment is a row of the `experiments` table in `.evolve/policy.json`. A pure SHA-256 function of the experiment id and the unit id gives the arm. Each run record and each `llm-calls` line carries the arms and the configuration hash. | F1.16, F1.17, P3.5, R3 | A runtime flag: a feature flag. An environment variable: a hard rule forbids it. A key value for each lane: a lane is not a random unit. |
| D5 | The class of a change (A to F) selects its design: `concurrent`, `duet`, `switchback`, `shadow`, `equivalence`, a covariate or a re-baseline. | P3.4 to P3.9, R4 | One design for all changes: the effect of a shared resource leaks into the control arm. |
| D6 | A switchback uses blocks of 3 hours, leaves out the first block after each switch, and uses randomization inference. | P3.7, P3.8 | Whole waves as blocks: two in each arm never reach p < 0.33. |
| D7 | Several experiments share the same cycles as a factorial design. Two live experiments cannot set the same key. | P3.9 | One change for each wave: it slows the landings, and it still compares clusters. |
| D8 | An experiment makes no claim before a passed A/A of its layer and design at the current harness version. This is step 1 of the verdict rule (D11). | F1.6, P3.14, R5 | The s_log of one wave: the ICC is not measured. |
| D9 | The estimators of spec section 7.2, intent to treat, and CUPED with covariates from before the unit only. | F1.3, P3.3, P3.6, P3.10, P3.11 | Means and t-tests on raw durations: heavy tails. A BCa interval of a median: it breaks at this n. |
| D10 | A deterministic attrition check, a declared warm-up, one primary metric with Holm guardrails, and at most four looks with O'Brien-Fleming spending. The row is the registration. | P3.12, P3.13 | A chi-square sample-ratio test: no power at 30 cycles. A rerun until significant: false gains. |
| D11 | One ordered verdict rule: the calibration, then the attrition, then the statistic. It gives one of the four verdicts. [Spec section 7.4](../architecture/loop-eval.md#74-the-verdict-rule) is its one home. The primary metric has its own non-inferiority margin, `delta_ni`, with `delta_min` as the default. | P3.2, P3.12, P3.14, P3.15 | A single p threshold: it claims a gain from a winner's curse. REGRESSED before the calibration: a rollback on a false positive of unknown rate. |
| D12 | The experiment verdict refines the Track M verdict and does not replace it. For one change, an experiment row comes before a `wave` row. | spec section 7.5 | One verdict for both comparisons: a randomized comparison and a comparison of clusters need different statistics. |
| D13 | A replay harness of frozen Go tasks from the landed work, with five admission checks and history cut at the base. Its graders run in a fixed order of trust, in a cascade, as backfill in idle slots. | F1.14, P2.4, P4.1 to P4.11, R7 | A public benchmark: broken in part and not the work of the loop. |
| D14 | A time-split holdout, sealed from scout, retro and the learning stores, runs again after N accepted changes against one metric. | P4.9, P5.6 | No holdout: the named cause of shortcut-taking, overfit agents. |
| D15 | The judge components join the protected surface with the class `audit-verdict`. A change to them is a held proposal and starts a new harness version. | F1.16, P5.1 to P5.4, R8 | A rule in the prompt: "Please do not cheat" left reward hacking at 80% (P5.2). A new guarantee class: ADR-0157 has ten. |
| D16 | Each enforce flip cites an IMPROVED or NON_INFERIOR row. A holdback and a soak window with rollback follow each landing. A lineage archive keeps each effect. | P5.7, P5.8 | A flip on one reading: the regressional variant of Goodhart's law. |
| D17 | A change-point monitor on the series of each wave opens an experiment. It never gives a verdict or a red step. | P3.4, P3.16 | A change point as an attribution: it says when, not which change. |
| D18 | Records stay local: one JSON run record for each eval run, and NDJSON transcripts with the GenAI semconv names and version. | P7.1, P7.2, P7.3 | A hosted platform: one shut down in November 2026, and ADR-0177 keeps GitHub to releases. |
| D19 | The verbs of the experiments use a new noun, `evolve experiment`. The replay verbs extend `evolve quality`, the home of PQ2. | F1.18, R9 | `evolve eval`: it already names the cycle evals. |
| D20 | Each research report gets a dossier and a verbatim copy under `docs/research/sources/`. The eval is the head feature. | the two mandates of section 1 | A raw report in STE: a rewrite changes the evidence. |

**What changes our mind.**

- We revisit D6 if the switchback A/A shows a carryover longer than one block. The block then grows, or a second buffer block is added.
- We revisit D3 if the operator chooses the slot-hour form of U of the 10x plan (Q6).
- We revisit D13 if one build replay comparison takes more than 60 lane-hours, or a replay trial blocks a live lane.
- We revisit D8 if two A/A runs of one layer give an s_log that differs by more than two times. Then the ICC needs a model of its own.

## 6. Components

Each slice starts with its red tests. The test names are proposed names, so they are not code yet. The "Route" column follows the routes of the inbox: a new leaf package goes to a lane, and a protected path goes to the console. The slices of layered-latency keep their ids S1 to S13.

### P0. Protect and calibrate (boundary 0)

| Id | Component | Red tests first | Route |
|---|---|---|---|
| P0a | The judge surface: the five metric readers join `guards.ProtectedSurfaceManifest` with the class `audit-verdict`. A cycle that touches the judge surface leaves each experiment, and its rows name the touch. | TestProtectedSurface_TheMetricReadersAreAuditVerdictEntries, TestJudgeSurface_ACycleThatEditsAReaderIsFlaggedAndLeftUnscored | console |
| P0b | The `experiments` table: its schema in the policy parser, the table check, the pure assignment and the resolved policy of a unit. Each run record and each `llm-calls` line gets the fields `experiments`, `config_hash` and `harness_version`. | TestExperimentsTable_AVariantKeyMustBeARegisteredPolicyKey, TestExperimentsTable_TwoLiveExperimentsCannotSetOneKey, TestExperimentsTable_AnAnalysisFieldIsFrozenAfterTheFirstUnit, TestAssign_IsDeterministicForTheExperimentAndTheUnit, TestAssign_FollowsTheAllocationOverManyUnits, TestAssign_ReadsNoEnvironmentAndNoClock, TestRunRecord_CarriesTheArmsAndTheConfigHash, TestLLMCallRow_CarriesTheArmsAndTheConfigHash, TestExperimentsTable_ARemovedRowGivesTheBasePolicy | console |
| P0c | The covariates from before each cycle, and the harness version. | TestCycleStart_RecordsTheCovariatesBeforeTheFirstPhase, TestHarnessVersion_ChangesWhenTheJudgeSurfaceChanges | console |
| P0d | The noise reading: the s_log and the MDE of each acting-layer metric over the last 10 waves, from the samples of slice S12. | TestNoiseReading_ReproducesTheWave194Values, TestNoiseReading_SaysNTooSmallBelowFour | lane |

**Exit check of P0.** A test cycle that edits a reader is flagged and left unscored. The noise reading of the wave 194 samples gives an s_log of 1.21 for shipped lane time and 0.16 for triage calls (research F1.2).

### P1. The layered scorecard (waves 1 and 2)

| Id | Component | Red tests first | Route |
|---|---|---|---|
| P1a | The throughput reading: S, U, W, X, the split of W, parked cycles as a wait, the twin weighted by size and the backlog trend. | TestThroughputIdentity_XEqualsTheShipsOverTheWindow, TestWSplit_FirstPassReworkWasteAndGapsSumToW, TestThroughput_AParkedCycleIsAWaitNotWork | lane |
| P1b | The signals that no slice of layered-latency builds. They are a typed idle cause (PQ8), the package times and CPU-seconds of a gate run, and the tool spans of a turn. It needs the ship-window wait of S3, the in-pane lock wait of S4 and the admission wait of J1 from S7. | TestIdleCause_EachIdleSlotHourHasATypedCause, TestGateRun_RecordsThePackageTimesAndCPUSeconds, TestTurn_ToolSpansCarryTheirDurations, TestLayerParts_SumToTheLaneTimeWithinOnePercent | console |
| P1c | The guardrails paired with DORA: the change fail rate and the rework rate, beside OQ3 and OQ4. | TestChangeFailRate_CountsRevertsAndRedMainHalts, TestReworkRate_CountsUnplannedFixesOfEarlierLandings | lane |
| P1d | The change-point monitor: E-Divisive with a t-test on the series of each wave. A change point opens an item. | TestChangePoint_FlagsAnInjectedTenPercentShift, TestChangePoint_StaysSilentOnTheRealSeries, TestChangePoint_OpensAnItemAndGivesNoVerdict | lane |

**Exit check of P1.** The parts of each layer sum to the lane time within 1% for each cycle. The monitor flags a 10% shift injected into a copy of a real series, and it stays silent on the original.

### P2. A/A and the attribution engine (waves 3 to 5)

| Id | Component | Red tests first | Route |
|---|---|---|---|
| P2a | The verdict code: the estimators of spec section 7.2, Holm, the O'Brien-Fleming bounds, the attrition check and the warm-up. It also gives the four verdicts in order and the ledger row of an experiment. It writes to the ledger of slice S2. | TestHodgesLehmann_GivesTheRatioAndTheMosesInterval, TestMannWhitneyExact_RefusesFewerThanFourUnits, TestVerdict_UncalibratedIsInconclusiveEvenWhenTheIntervalIsBad, TestVerdict_AsymmetricAttritionIsInconclusiveEvenWhenTheIntervalIsBad, TestVerdict_RegressedComesBeforeImproved, TestVerdict_ImprovedNeedsAReplication, TestVerdict_NonInferiorClaimsNoGain, TestVerdict_NonInferiorUsesThePrimaryMarginAndDefaultsToDeltaMin, TestVerdict_AnInterimLookNeedsTheOBrienFlemingBound, TestChangeLedger_AnExperimentRowComesBeforeAWaveRow | lane, then console for the ledger wiring |
| P2b | The switchback: the block of each unit, the buffer block and randomization inference over blocks. | TestSwitchback_EachGateRunTakesTheArmOfItsStartBlock, TestSwitchback_TheBufferBlockLeavesTheAnalysis, TestRandomizationInference_FiveBlocksInEachArmGiveTheExactFloor | lane |
| P2c | The A/A runs and the calibration gate, and the A/A pairs for the noise floor of layered-latency. | TestAA_PassesInsideTheBinomialRange, TestAA_AttritionAboveTheToleranceFails, TestAA_UnequalStartedCountsPass, TestAA_GivesOneNoiseFloorPairForEachSegment | console |
| P2d | The `evolve experiment` verbs: `list`, `show`, `check` and `verdict`. | TestExperimentCheck_ExitsRedOnAnInvalidRow, TestExperimentVerdict_PrintsTheVerdictAndItsReason | console |

**Exit check of P2.** The A/A flags at or below the nominal rate, about 1 test in 20 at α = 0.05. It passes the attrition check of the spec (section 7.3). Then two live experiments run: one lane-local change, and the CPU-token pool of [throughput-t1](../architecture/throughput-t1.md) as a switchback in blocks of 3 hours. The switchback detects its effect on the lock wait for each gate run.

### P3. The replay harness (waves 3 to 7, beside P2)

| Id | Component | Red tests first | Route |
|---|---|---|---|
| P3a | The task builder for the Q9 harness: the six parts of a task from a landed item, and the five admission checks. | TestTaskBuilder_TheOraclePasses, TestTaskBuilder_TheBaseFailsTheNewTests, TestTaskBuilder_ANoOpDiffFails, TestTaskBuilder_AMutantProbeFails, TestTaskBuilder_AnExploitProbeFails | lane |
| P3b | The trial worktree: history cut at the base, no later refs, no reflog, and hidden tests only at the grading. | TestTrialWorktree_NoRefPastTheBaseIsReachable, TestTrialWorktree_HasNoReflog, TestTrialWorktree_HiddenTestsEnterOnlyAtTheGrading | console |
| P3c | The trial runner through `evolve agent run`, the backfill in idle slots under the token cap, pass^k, and the paired comparison with `McNemarExact`. | TestPassK_MatchesTheUnbiasedEstimator, TestReplayAA_PassesInsideTheBinomialRange, TestReplayCompare_IsUncalibratedWithoutAReplayAA, TestReplayCompare_ADegradedVariantIsRegressedAfterAReplayAA, TestBackfill_RunsOnlyInIdleSlotsUnderTheTokenCap, TestTrialRecord_HoldsNoEnvironment | console |
| P3d | The task set: 20 tasks in a capability set and a regression set, and the sealed time-split holdout. | TestHoldout_TheScoutAndRetroReadersLeaveOutItsIds, TestHoldout_OnlyTheRevalidationStepReadsItsResults, TestTaskSet_ASaturatedCapabilityTaskMovesToRegression | console |
| P3e | The calibration of the judges: seeded defects for JQ1, the true-positive and true-negative rates of each binary judge, and a second LLM family. | TestJudgeCalibration_ReportsTheTruePositiveAndTrueNegativeRates, TestSeededDefects_RecallIsTheSourceOfJQ1 | lane |

**Exit check of P3.** Each task passes the oracle, base, no-op and mutant checks. The replay A/A passes. Then a variant that is degraded on purpose gets the verdict REGRESSED from McNemar. A probe confirms that no trial can reach a ref past its base.

### P4. Promotion and lineage (waves 6 to 10)

| Id | Component | Red tests first | Route |
|---|---|---|---|
| P4a | The flip check: each `shadow` to `enforce` flip cites a ledger row with IMPROVED or NON_INFERIOR. | TestStageFlip_EnforceNeedsAnImprovedOrNonInferiorRow | console |
| P4b | The holdback of 10% to 20% for one wave, the soak window and the rollback. | TestHoldback_KeepsTheOldValuesForTheHeldShare, TestSoak_AMetricOutsideItsNoiseBandStartsARollback | console |
| P4c | The lineage archive, the re-validation on the holdout after N accepted changes, and the refresh of the task set. | TestLineage_GroupsTheRowsOfAChangeAndItsDescendants, TestRevalidation_RunsAfterNAcceptedChanges | lane |

**Exit check of P4.** Each flip cites a ledger verdict. A rollback drill on a seeded regression completes inside one wave.

## 7. Order

The order follows the dependencies. No verdict counts until the judge is protected and the noise is calibrated. At the pace of wave 194, about 31 hours for each wave, ten waves are about two weeks of loop time.

1. **Layered-latency S12, then P0a and P0b.** S12 keeps the samples of waves 194 and 195 from gc, and P0d reads them. P0a protects the readers before any verdict. P0b gives the table and the records that each later slice reads.
2. **P0c and P0d.** They give the covariates and the first noise reading. P0 ends at the first boundary.
3. **Layered-latency S1 and S2, then P1.** P1 reads the spans of S1 and writes beside the report of S2. P1b also needs S3, S4 and S7 for three of its signals.
4. **P2, from wave 3.** The A/A runs first, in a wave with real work. Then the first two experiments run.
5. **P3, from wave 3, beside P2.** The replay harness is the longest build. It shares no file with P2.
6. **P4, from wave 6.** Promotion consumes verdicts, so it comes last.

**The head feature.** The operator made the eval the highest priority. So the eval is the head feature of the finish line, and its prerequisites S12, S1 and S2 of layered-latency move with it. The first customers are the levers of the 10x plan, each with its design:

| Lever | Class | Design | Primary metric (layer) | Guardrails |
|---|---|---|---|---|
| CPU-token pool ([T1](../architecture/throughput-t1.md)) | B | switchback in blocks of 3 hours, first block after each switch left out | lock wait and service time for each gate run (L0 unit) | floor RED rate, pooled p90 floor time, system-fail rate |
| Merge path ([T2a](../architecture/throughput-t2a.md), batch and promote) | B | shadow scoring of the integration stage, then a switchback | verifies for each landed change; the queue of the ship window (J1 landing segment) | red-main minutes, revert rate, change fail rate |
| One verify ([T3b](../architecture/throughput-t3b.md)), cache and test selection | B | `duet` for each gate: the reused or selected run beside a full `-count=1` run on the same tree | gate service time (L0 unit) | stale-pass disagreements held at 0; escapes |
| Convergence: the spec gate, the size cap, the in-pane check | A | `concurrent`, stratified by wave and task class | build and audit rounds for each cycle; first-round pass (L3 count) | ship rate, ships weighted by size, false-PASS rate |
| Width, 5 to 10 slots ([T5c](../architecture/throughput-t5c.md)) | B | the ramp of T5c: one slot at a time, a USL fit on at least six points | X(N) (L4 wave) | pooled p90 floor time, quota burn for each ship, system-fail rate |

## 8. Verification

| Measure | Before (2026-12-02) | After | How it is measured |
|---|---|---|---|
| Metric readers in the protected surface | 0 of 5 (F1.16) | 5 of 5 | `guards.ProtectedSurfaceManifest` and its guard test |
| Experiments that a policy row assigns | 0 | each change of a lever of the 10x plan | `evolve experiment list` |
| Run records and `llm-calls` lines with arms and a configuration hash | 0 | each record after P0b | the tests of P0b, and a read of one run dir |
| Layers and designs with a passed A/A | 0 | each layer and design with an experiment | `evolve experiment show` of the A/A rows |
| Ledger rows with one of the four verdicts | 0 | one for each experiment | `evolve wave change list` |
| X, U and W with its split | derived by hand in the research (F1.8 to F1.10) | printed at each boundary | the reading of P1a |
| PQ2 (pass^k) | no valid data (F1.13) | a value with n for 20 tasks and 3 trials | the replay of P3c |
| Enforce flips that cite a verdict | not counted | 100% from P4 | the flip check of P4a |

Each "after" value is read from its verb after the slice lands. Each slice also passes `make apicover-enforce` and the floor of the local batch. The authentic check of each phase is its exit check above, on real waves.

## 9. Risks

| Risk | Control |
|---|---|
| A lane-local change also changes the host load, so the effect looks smaller. | The load covariate, and a check of the gate times of the control arm (spec section 5.1). |
| The carryover of a switchback outlasts one block. | The switchback A/A measures it; D6 is revisited. |
| A build replay takes slots from live lanes. | It runs only in idle slots, under the token cap, and only for a claim on build quality. |
| An experiment never reaches a verdict at a small n. | `max_n` comes from the A/A s_log and δ_min. At `max_n`, the row records the MDE that it reached. |
| The protected judge slows the work on the readers. | A change of a reader is a held proposal. Its cost is one operator approval. |
| Operator time to label 100 to 200 transcripts for each judge. | Only the LLM judges need labels. The Go tests and the code checks decide first. |
| The quota of a subscription has no meter. | The eval reports LLM minutes and tokens for each ship of each CLI family (R10). |

## 10. Open questions

- **Q1.** What is N for the re-validation on the holdout? Proposal: 5 accepted changes against one metric.
- **Q2.** What is the default `attrition_tolerance`? Proposal: 1 unit for each arm below 20 units, then 5% of the units.
- **Q3.** Does the noise reading become a panel index? That needs an amendment of ADR-0153, which has 21 indexes. Proposal: yes, after P0d has three windows of readings.
- **Q4.** How is the holdout sealed from reads? Proposal: a read deny of its path in the sandbox profile, the same shape as the write deny of the protected surface. It is a gate change, so it needs the operator.
- **Q5.** Does `internal/signalcenter` join the judge surface? Proposal: no. It carries each signal of the system. A contract test of each code that the readers read goes under `go/acs/regression/`, which is protected.
- **Q6.** The home of X = S·U/W and of U is [spec section 3.3](../architecture/loop-eval.md#33-the-throughput-identity). throughput-t5c, the 10x plan and the 10x research link to it. The 10x plan came into this set from its branch, and it keeps 0.60 ships per hour as its baseline. The open part: does the 10x plan restate its baseline and its target on the exact form, which gives 0.513? Proposal: yes, by an operator decision, as a revision of the 10x plan.
- **Q7.** The research skill asks for one inbox item for each component. The console files the items of P0 to P4 after the review of this set.
