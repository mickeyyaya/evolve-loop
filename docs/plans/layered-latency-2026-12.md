# Plan: measure latency layer by layer, lock each layer, and prove each change with wave data

- **Status:** proposed, 2026-12-02.
- **Design:** [layered-latency](../architecture/layered-latency.md). **Decision:** [ADR-0178](../architecture/adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md). **Research:** [layered-latency-2026-12](../research/layered-latency-2026-12.md).
- **Rules:** M1 to M8 of [operating-policy section 0.1](../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change), and the L0 guidance rule `latency-measured-layer-by-layer`.
- **Related:** [wave-latency-2026-10](wave-latency-2026-10.md) (the fixes of October), [latency-gates-2026-10](latency-gates-2026-10.md) and [ADR-0144](../architecture/adr/0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md) (hard gates and trend gates), [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md) (shadow before enforce).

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

The operator gave the mandate on 2026-12-02:

> "You must create the hard rule that lock the latency from the smallest module by calculating the time for the api to generate the result. Then measuring the time takes across multiple modules and then the full functions from the system level. It must measure layer by layer to identify the critical path latency, you must strictly obey this rule and research to perfect this policy, this is the mandatory requirement, how we measure the time must be strictly static tests to cover the critical user journey from the high level view."
>
> "Write it down as the major required policy with detailed writing and research."
>
> "It's not just LLM api call, all the module / class api must have the static latency measurement as part of testing flow and including in the test coverage."
>
> "You must know how much time reduced with real data generated from the loop for each of your changes."
>
> "You must measure the loop time after the major changes by actually running the loop."
>
> "Make sure all docs are properly reviewed and written placed under docs/"

The console wrote the MUST rules M1 to M8 into section 0.1 of the operating policy the same day. This plan adopts them and gives the design and the slices that build them.

## 2. Facts

The baseline numbers have one home, [spec section 2](../architecture/layered-latency.md#2-the-baseline). This table gives the findings that the plan uses, not the numbers.

| Fact | Research id |
|---|---|
| Build, ship and audit hold 94.9% of the lane time of wave 194. | F1.1 |
| The ship share grew by 12.1 points from wave 194 to wave 195, and ship has no timed part. | F1.2, F2.6 |
| In cycle 2710, ship took two thirds of the lane, in three spans with no named part. | F1.6, F1.7 |
| `gates` counts LLM calls, and the lock wait is a part of host time. | F1.3, F1.4 |
| "About 5 h for each PASS" is the rolling line of the agy family. | F1.5 |
| One `llm-calls` row times a whole bridge try, and no record gives a TTFT. | F2.1, F2.2 |
| The lanes run the tmux drivers. No lane driver records the first or the last output of one request. `claude-tmux` records one time stamp for each assistant message. | F2.3, F2.3a |
| `boot_ms` counts the sleeps of the boot loop, not wall time. | F2.3b |
| Signals have no span id and no parent. | F2.11 |
| The only critical path of the tree is the CI one, and its rule is wrong for units in series. | F2.13 |
| 19 branches landed on 2026-12-01, seven of them from the 10x plan, and no wave started after them. Each is "not measured". | F2.15 |
| The phase-latency ceiling reads the dispatch scope and only warns. | F2.16 |
| 4,777 exported functions and methods exist, and none has a latency test with a budget. | F3.1, F3.2 |
| Allocations are exact, and wall time spreads 1.7 to 2.1 times on this host. | F3.6 |
| The module targets `go 1.23`, so synctest needs a change of the `go` directive. | F3.8 |
| A per-API wall gate gives a false red on about 38% of runs. | P8.6 |
| A cycle p90 needs 48 samples, more than one wave of cycles holds. | P5.8 |
| The critical path moves after each fix. | P4.6 |

## 3. Goals and non-goals

**Goals.** The goals G1 to G7 of [spec section 1](../architecture/layered-latency.md#1-goals) are the goals of this plan. In short:

1. Each layer records its spans, and code calculates the critical path of each layer.
2. Each exported API has a static latency test, and latency coverage is a gate.
3. Each layer has a budget and a ratchet.
4. Static tests go from the journey down.
5. Each change has its measured delta in a ledger, and a measured wave comes before more feature work.

**Non-goals.**

- This plan does not make any phase faster. It makes each gain and each loss visible and locked. The 10x throughput plan makes the phases faster.
- This plan does not measure the speed of the providers. It records it at L0.
- This plan adds no new spend, no outside service and no MCP server.

## 4. Candidate designs

Four designs were scored. Each criterion has a score from 1 (bad) to 5 (good).

- **A. Wall-time budgets everywhere.** A `testing.B` benchmark with a wall budget for each API, and a wall-time gate for each phase.
- **B. Two tracks on the signal stream.** A span signal and a critical-path package. Exact values gate each API and the replay (Track S). Wall time of real waves gets statistics and a ledger (Track M).
- **C. OpenTelemetry end to end.** An OTel SDK in each emitter, a collector, and an outside trace UI that calculates the critical path.
- **D. Replay only.** Record waves, replay them in virtual time, and gate the replayed makespan. No per-API test and no ledger.

| Criterion | A | B | C | D |
|---|---|---|---|---|
| Fits M1 to M8 (a knock-out) | 3 | 5 | 3 | 1 |
| Determinism of the hard gates | 1 | 5 | 3 | 5 |
| Time added to a lane | 1 | 4 | 4 | 5 |
| Cost to build | 4 | 2 | 2 | 4 |
| Fits the house rules | 2 | 5 | 1 | 4 |
| **Total** | 11 | 21 | 13 | 19 |

**Why B wins.** The fit to the MUST rules is a knock-out criterion. D misses M3 and M7, and A breaks M6 and ADR-0144 decision 1. C covers no per-API test and no ledger. B is the only design that covers all eight rules.

**The reasons for the low scores.**

- A: one timed run of 4,777 APIs takes 2.9 to 8.0 h in series (P8.5a). Its gates go red on about 38% of runs (P8.6).
- C: it adds a dependency and a service. agy has no exporter (P6.5). The operator allows no new spend before data.
- D: its scores are high, but it does not measure a change in real waves, and it has no per-API test.

**The cost of B.** B has 13 slices (section 6). It accepts this cost because each slice reuses a part that exists. The parts are `apicover.Enumerate`, the lanetime spans, the clock seams, the wave record of the batch and the boundary steps.

## 5. Decisions

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Keep two tracks. Track S gates with exact values. Track M measures wall time with statistics. | F3.6, P7.1, P7.2, P8.6, ADR-0144 decision 1 | Wall-time hard gates (A): false reds on this host. |
| D2 | Each timed unit closes with one `LATENCY_SPAN` signal: id, parent, layer, class, mode, clock and source. | F2.11, P4.4 | An OTel SDK (C): a dependency, a collector, and agy has no exporter. |
| D3 | The critical path is the CRISP walk, after a sanitize step and an async prune. A tie sorts by span id. | P4.2, P4.4, P4.5 | The longest unit of each level: wrong for units in series (F2.13). |
| D4 | Spans nest by calls, so the children on a path can be at any lower layer. Each path comes from the paths below it. At run time, L1 is a view: the L0 spans of a path grouped by `api`. | M4, P4.6 | A separate path for each layer: the layers then disagree. A strict N−1 nesting: a phase holds lock waits (L0) directly, with no L1 span between. |
| D5 | Rank by exclusive time times the rate on the path. Print slack and potential improvement. | P4.3, P4.8, P4.9 | A rank by share of lane time: a large phase off the path gives no gain. |
| D6 | A lock wait counts toward a regression only on the path. The report prints the total and the holder. | P4.10, F1.7 | Total lock wait: idle time misleads. |
| D7 | The L0 TTFT and TTLT of each request need a source for each lane driver, with a timing contract and the source named (S6). Until then, the L0 call is the bridge try, marked with its scope. A driver with no source stops at the try. | F2.1, F2.2, F2.3, F2.3a, P6.1, P6.5 | A change of the tmux pane as the first output: the design of model telemetry forbids it. The stream-json `ttft_ms`: only `claude-p` gives it, and the lanes do not run `claude-p`. An OpenTelemetry exporter: it needs a collector (D2). |
| D8 | Each exported API gets a latency test through `latencytest.Measure`: exact values, no `-race`, no `t.Parallel`. `latencycover` runs its own `go test -json` pass, so that the record of a passing test reaches its store. | F3.6, F3.9, P8.1 | A `testing.Benchmark` for each API: 2.2 s for each call (P8.5). The record in the pass of `make apicover-enforce`: that pass has no `-v` and no `-json`, so Go drops the `t.Log` text of a passing test. |
| D9 | `latencycover` copies the two signals of `apicover` and adds UNBUDGETED and OVER-BUDGET. | F3.4, F3.5, P8.2 | A second classifier inside `apicover`: it gives one package two jobs. |
| D10 | Leaf APIs get a measured row in a table test. No AST proof replaces a measurement. | M3, F3.1, P8.1 | An AST proof "leaf body": it is not a measurement (M2). |
| D11 | A percentile is printed only with its n and its interval, above the minimum n of the spec. | P5.7, P5.8 | A percentile alone: wave 194 has no bounded cycle p90. |
| D12 | A Track M verdict is SAME, DIFFERENT or UNKNOWN. The noise floor comes from A/A waves, with a start value of 10%. | P5.10, P9.1, P9.2 | One threshold on one wave: false reds and missed gains. |
| D13 | A ratchet goes down only on a DIFFERENT gain, with a margin. A raise needs an operator change. | F3.5, P5.12, P5.13 | A ratchet against the last value only: it lets small regressions add up. |
| D14 | A static test checks each parent budget against its children with the Ursa rule. | P5.2 | A plain sum of child P99 values: it is not a valid P99. |
| D15 | Static tests T1 to T6 go from the journey down, on injected clocks now. | F2.14, F3.8, P7.5, P7.6, P10.3 | Real-time tests: slow and flaky (P7.1). |
| D16 | The ledger of changes has the path, verbs, schema and owner of spec section 9. A row with no data is "not measured". | M7, P9.1 to P9.6 | A modelled gain, or the data of one batch: M7 forbids both. |
| D17 | Measure one timed-path change in each wave. Use a flip by configuration data, an interleaved A/B, or one landing for each wave with a batch hold. The timed-path list is data (spec section 9). | M7, P9.1, P9.3 | Many changes in one wave: no change gets its own delta. A list of timed paths by judgment: no verb can check it. |
| D18 | Extend `evolve wave latency` with `--layers`, and add `evolve wave change`. | F2.12, CLI convention CD-05 and CD-07 | A new noun `latency`: it splits one subject into two groups. |
| D19 | Journey J1 starts at the filed time and ends at the landing. FAIL cycles stay in the data. | F2.10, P6.8, P10.2 | The ship verdict as the end: it is not the final result. |
| D20 | Instrument in the order of the time that no span names: ship, then build, then audit. | F1.1, F1.2, F1.6, F2.6 | An order by layer number: it measures the small phases first. |
| D21 | Use no instruction counts on this host, and no hedged LLM calls. | P7.4, P5.3 | Instruction counts: no supported counter. Hedges: new spend. |
| D22 | One DIFFERENT regression is red at the boundary, files one item and holds feature work ([the regression rule](../architecture/layered-latency.md#the-regression-rule)). | M5, M8, P5.10, ADR-0144 decisions 1 and 5 | Two breaches in a row (ADR-0144 decision 3): a DIFFERENT verdict already pools a wave of samples, and M5 asks for a red at once. A merge block on wall time: ADR-0144 decision 1. |
| D23 | The integration batch holds a second timed-path landing to the next wave, and the wave record names the wave of each landing. Today a hold lasts only inside the wave of one pool, so the hold across waves is new code of S13 (spec section 9). | M7, F2.15 | The console counts landings by hand: the batch lands many cycles in one wave. |
| D24 | A snapshot in the repository keeps the reference samples of waves 194 and 195. | spec section 2, research section 13 | The run dirs as the keeper: gc has no pin for them. |

**What changes our mind.**

- We revisit D12 if two A/A pairs give a noise floor above 10% or below 5%. The floor then takes the measured value.
- We revisit D8 if the latency pass adds more than 5% to the time of the non-race test pass of `make apicover-enforce`.
- We revisit D2 if the span signals add more than 1% to the lane time of a measured wave.
- We revisit D20 after each measured wave, because the critical path moves (P4.6).

## 6. Components

Each slice starts with its red tests. The test names are proposed names, so they are not code yet. The "Route" column follows the item routes of the inbox. A new leaf package goes to a lane, and wiring in a protected path goes to the console.

| Id | Component | Red tests first | Route |
|---|---|---|---|
| S1 | Span core: the package `internal/critpath` (stdlib only) and the signal code `LATENCY_SPAN`. | TestCriticalPath_SerialChildrenAreAllOnThePath, TestCriticalPath_FanOutKeepsTheLastFinishingChild, TestCriticalPath_AsyncChildLeavesThePath, TestCriticalPath_OverflowIsTruncatedAndCounted, TestCriticalPath_ExclusiveTimesSumToTheRootWall, TestCriticalPath_SlackAndPotentialImprovement | lane |
| S2 | The span adapter for the records of today, `evolve wave latency --layers`, and the ledger with `evolve wave change add`, `list` and `show`. The Track M verdict (spec section 6): Mann-Whitney U and Kolmogorov-Smirnov, the noise floor and the minimum n. S2 owns the verdict code, because its report and its ledger are the first readers. | TestVerdict_DifferentNeedsThePValueAndTheNoiseFloor, TestSpanAdapter_MapsTodaysRecordsToSpans, TestLayeredReport_PrintsThePathOfEachLayer, TestLayeredReport_SmallSampleSaysNTooSmall, TestChangeLedger_AChangeWithNoRowIsNotMeasured, TestChangeLedger_OnlyDifferentIsAGain | console |
| S3 | Ship spans: the ship lock, the rebase, the composed gates, the scanner pack and the landing. | TestShipSpans_LockWaitIsAWaitSpan, TestShipSpans_SubStepsNestInTheShipSpan, TestShipSpans_ResidualIsReported | console |
| S4 | Build spans: the boot, the session and the floor before close as parts of a bridge try. Also a writer of gate spans, and an injected clock for the floor step. | TestBridgeTry_FloorBeforeCloseIsNotModelTime, TestGateSpans_ProductionWriterRecordsEachGate, TestFloorStepTimed_ReadsTheInjectedClock | console |
| S5 | Audit spans: each CI-parity gate, the tier-lock wait and the test times of `acs-verdict.json`. | TestCIParityGate_RecordsElapsedOnTheInjectedClock, TestTierLockWait_IsAWaitSpan, TestACSVerdict_TestTimesBecomeSpans | console |
| S6 | L0 call: the send, the first output and the last output of each request, for each lane driver. The drivers are `claude-tmux`, `agy-tmux`, `agy-claude-tmux` and `codex-tmux`. Each value has a timing contract and a named source, or `none` with its reason. The first source is the transcript lines of `claude-tmux`, after a probe proves what their time stamp means. Also the advisor duration from the bridge row. | TestTimingContract_EachLaneDriverNamesItsSourceOrNone, TestClaudeTmuxTurns_SendAndReplyComeFromTheTranscriptLines, TestLLMCallRow_FirstOutputNamesItsSource, TestAdvisorSpan_DurationComesFromTheBridgeRow | console |
| S7 | L3 and L4: the lane pair, journey J1, the wave path and the marker contract. | TestLanePair_LaunchedAndExitedFormOneSpan, TestJourneyJ1_JoinsTheFiledItemAndTheLanding, TestWaveCriticalPath_TheLastSlotSetsThePath, TestMarkerContract_EachStartHasAnEndOrAnAbort | console |
| S8 | Static journey tests T1, T5 and T6 on recorded and redacted fixtures of wave 194. | TestJourneyReplay_Wave194CycleGivesTheGoldenPath, TestJourneyReplay_AnInjectedHourTurnsTheBudgetRed, TestOrchestrationReplay_MakespanIsDeterministic, TestLatencyMutation_ADroppedSpanFailsATest | lane |
| S9 | Track M budgets, the ratchet `go/.latency-layers.json` and the Ursa check. The exit code of `evolve wave latency --layers --check` for the regression rule, from the verdict of S2. `checkPhaseLatency` on the lanetime span. | TestBudgetArithmetic_SerialChildrenObeyTheUrsaBound, TestLayerRatchet_OnlyADifferentGainLowersIt, TestLayerRatchet_ARaiseIsRefused, TestLayeredCheck_OneDifferentRegressionExitsRedWithItsReason, TestLayeredCheck_UnknownIsNotRed, TestPhaseLatency_ReadsTheLanetimeSpan | console |
| S10 | L1 latency coverage: the helper, the tool with its own `go test -json` pass, the two files and the report. Then four enrolled packages, and then the rule for changed APIs. `floorListRegressions` extended to `go/.latency-cover`. | TestLatencyCover_UnclaimedExportIsUncovered, TestLatencyCover_ClaimWithoutRecordIsFalseGreen, TestLatencyCover_RecordWithoutBudgetIsUnbudgeted, TestLatencyCover_ValueOverBudgetIsRed, TestLatencyCover_PassingTestRecordReachesTheStore, TestLatencyBudgets_ARaisedBudgetIsRefusedAgainstTheBase, TestFloorListRegressions_LoweredLatencyCoverFloorIsRefused, TestFloorListRegressions_DroppedLatencyCoverPackageIsRefused | lane, then console for the tiers and `floorListRegressions` |
| S11 | The `go` directive at 1.25 or later, and synctest for T5. Only after operator decision Q1. | TestOrchestrationReplay_RunsInASynctestBubble | console |
| S12 | Keep the reference: the flag `--samples` of `evolve wave latency --json`, and the snapshot of waves 194 and 195 under `docs/research/pipeline-health-readings/<date>/` (spec section 2). | TestWaveLatencySamples_PrintsEachCycleAndEachPhase, TestWaveLatencySamples_NamesAMissingCycle | console |
| S13 | One timed-path change for each measured wave (spec section 9), after operator decision Q6. Its data parts are the `timed_paths` list against the base, `go/.latency-layers.json` as a ratchet file, and the field `latency_key` with its check. Its new hold code is the trigger `timed_path_hold`, the wave-end exception in `drain` and the carry into the record of the next pool. It also builds the held queue with its order, its limit and its stale rule, and the field `would_hold` for the stage `shadow`. Also the join of each landing with its wave. The arm of an A/B comes from the `experiments` table of the loop eval ([loop-eval plan](loop-eval-2026-12.md), slice P0b). | TestTimedPaths_ADiffInAListedPackageIsTimed, TestTimedPaths_ATestOnlyDiffIsNotTimed, TestTimedPaths_ADiffThatDropsItsPackageFromTheListIsStillTimed, TestLatencyKey_OnlyARegisteredKeyAtOffExemptsALanding, TestFlushHold_ASecondTimedPathLandingWaitsForTheNextWave, TestWaveRecord_TimedPathHoldIsARegisteredTrigger, TestDrain_ATimedPathHoldDoesNotFailTheWaveEnd, TestDrain_ATimedPathHoldCarriesToTheNextPool, TestHeldQueue_TheOldestHoldLandsFirst, TestHeldQueue_AtTheLimitTheRowsAreNotMeasured, TestHeldQueue_AStaleBranchIsEjected, TestFlushHold_ShadowRecordsWouldHoldAndLandsAsToday, TestChangeLedger_EachLandingNamesItsWave, TestChangeLedger_AnOverriddenHoldIsNotMeasured | console |

**The first enrolled packages of S10.** The research pass counted their exported functions and methods. Each package covers one class of value:

| Package | APIs | Value class | Why first |
|---|---|---|---|
| `pkg/phaseproto` | 12 | allocations of pure CPU code | It runs on each dispatch, and 4 of its APIs have a benchmark. It is not in `.apicover-enforce` yet. |
| `internal/covchanged` | 19 | subprocess runs through `sysexec.RunFunc` | It runs in each commit gate and in each local batch. |
| `internal/verifylock` | 7 | wait on an injected clock | Lock wait is a part of the build host time of wave 194 ([spec section 2](../architecture/layered-latency.md#2-the-baseline)). |
| `internal/phasetiming` | 6 | allocations | The upper layers read its schema. |

The mutation proof of S10: one more allocation in `phaseproto.EncodeRequest` must turn the gate red.

**Anti-gaming.** The budget files are registered as ratchet files in the lists that exist: `internal/inboxsplit/split.go:34`, `internal/scopedelta/gaming.go:60-61`, `internal/changedpkgs/gatescope.go:7` and `internal/repocontract/datafiles.go:324-326`. S10 registers its files. S13 registers `go/.latency-layers.json`, because its key `timed_paths` is the first gate list in that file, and S9 later keeps its ratchet in the same file. An edit to a budget file or to the timed-path list then cannot pass as a scope change.

## 7. Order

The time values of each phase are in [spec section 2](../architecture/layered-latency.md#2-the-baseline). This list gives the reason for each step:

1. **S12.** gc can remove the run dirs of the reference cycles at any boundary. Each Track M verdict needs their samples. S12 is one flag and one snapshot, so it lands first.
2. **S1.** Each other slice reads spans. S1 is a pure package with no wiring.
3. **S2 and S13.** M7 and M8 need the report, the verdict, the ledger and the hold before any other timed-path change. The adapter reads the records of today. Until S13 lands, the console keeps one timed-path change in each measured wave by hand (spec section 9).
4. **Measured wave W1.** After S2 and S13, the console runs one wave (M8). Its layered report is the first report of the new format against the reference.
5. **S3, ship.** Ship is the largest host phase of wave 195 and has no named part (F1.2, F2.6).
6. **S4, build.** Build has the largest share of wave 194, split between model and host time. The bridge try mixes the floor into the model time (F2.1).
7. **S5, audit.** Audit time is mostly host time in wave 194, and its gates have no time record (F2.6).
8. **S6, L0 call.** The TTFT and the tokens explain the model time that S4 separates.
9. **S7, L3 and L4.** The journey and the wave path need the spans of S3 to S6.
10. **S8.** The journey fixtures need the spans of S3 to S7.
11. **S9.** A cycle p90 needs at least two waves of span data (P5.8).

S10 runs beside steps 2 to 11. It changes other packages, so it shares no file with the span slices. The operator rule allows parts of one feature in parallel. S11 waits for operator decision Q1.

After each slice that changes a timed path, the console runs one measured wave and adds one ledger row (M7, M8). One timed-path slice lands in each measured wave, unless a flip by configuration data or an interleaved A/B measures it (spec section 9).

## 8. Verification

| Measure | Before (2026-12-02) | After | How it is measured |
|---|---|---|---|
| Share of ship time in a named span | 0% (F2.6) | 95% or more | `evolve wave latency --layers`, residual line |
| Share of build and audit time in a named span | not computed | 95% or more | the same |
| Critical path of the loop layers | none; CI only (F2.13) | L0 to L4, in each measured wave | the report |
| TTFT and TTLT for each request | none for each lane driver (F2.2, F2.3a) | each lane driver with a proved source; `none` with its reason for a driver with no source | the `llm-calls` row and its `first_output_source` |
| Reference samples kept from gc | run dirs only (spec section 2) | a snapshot of waves 194 and 195 in the repository | the two files of S12 |
| Measured waves with two timed-path changes | not counted | 0, or each such row says `confounded_with` | `evolve wave change list` |
| Exported APIs with a latency test and a budget | 0 of 4,777 (F3.2) | 44 after S10, then a floor that rises | `evolve latencycover` |
| Journey J1, filed to landed | not computed (F2.10) | p50 with n and an interval | the report |
| Ledger rows for changes on a timed path | 0 | one for each change | `evolve wave change list` |
| Static journey tests | none (F2.14) | T1 to T6 green, with a mutation proof | `go test -count=1` |

Each "after" value is read from its verb after the slice lands. Each slice also passes `make apicover-enforce` and the floor of the local batch.

## 9. Risks

| Risk | Control |
|---|---|
| The span signals add load to a lane. | One signal for each unit; D2 is revisited above 1% of lane time. |
| A wrong `mode` label gives a wrong path. | T4 tests the label of each emitter. |
| Noise hides a real gain. | The comparison uses the segment, not the lane. UNKNOWN asks for more waves. A/A waves give the floor. |
| One change for each wave slows the 10x plan. | A flip by configuration data lets many landings share a wave, and an interleaved A/B measures two arms in one wave (D17). |
| The hold of S13 delays a timed-path landing by up to two measured waves, the limit of the held queue. | Landings off the timed paths still land. The timed-path list keeps only the packages with 1% or more of the exclusive time on the path (spec section 9). |
| The latency pass adds time to the floor. | It runs only the claiming tests of the enrolled packages, with no `-race` and no `-cover`. D8 is revisited above 5%. |
| A Go upgrade changes allocations. | The tighten verb re-baselines at a toolchain change. A raise needs an operator change. |
| An agent raises a budget to pass. | The budget files are registered ratchet files (section 6). |
| A pinned test forbids `first_output_ms`. | S6 adds a timing contract for each source first, as the design of model telemetry asks. |

## 10. Open questions

- **Q1.** Does the operator approve a change of the `go` directive to 1.25 or later? It enables synctest for T5. Until then, T5 uses injected clocks (F3.8).
- **Q2.** Which targets does the operator set for each journey and each phase? Proposal: the measured p50 and p90 of the reference waves as the first targets, tightened by the ratchet (P10.4).
- **Q3.** How do the A/A pairs get their waves? Proposal: one wave with the A/B split and the change off in both arms gives one A/A pair at no extra cost.
- **Q4.** Does a Linux host of the T5b component allow instruction counts later? This plan does not depend on it (D21).
- **Q5.** Does the ledger need a hash chain, as the ship ledger has? Proposal: no. The verb computes each row from records, and the snapshot is in the repository.
- **Q6.** Does the operator approve the batch hold of S13? It changes the flush decision and the wave-end drain of the integration batch, a protected path. Proposal: yes, in stage `shadow` first (ADR-0167), with a held queue of at most 2 (spec section 9). In shadow, the batch writes each hold that the rule asks for to the field `would_hold` of the decision, and lands the member as today. The field `Hold` keeps its meaning.
