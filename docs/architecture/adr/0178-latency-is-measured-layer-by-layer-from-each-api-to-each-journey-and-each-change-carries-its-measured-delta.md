# ADR-0178: Latency is measured layer by layer, from each API to each journey, and each change carries its measured delta

- **Status:** Proposed (2026-12-02). The operator set the rules M1 to M8 on 2026-12-02. This record makes them a hard rule and proposes the design for review.
- **Plan:** [layered-latency-2026-12](../../plans/layered-latency-2026-12.md). **Research:** [layered-latency-2026-12](../../research/layered-latency-2026-12.md). **Design:** [layered-latency](../layered-latency.md).
- **Rules:** M1 to M8 of [operating-policy section 0.1](../../operations/operating-policy.md#01-latency-measurement-a-must-policy-for-each-llm-and-each-change). The L0 guidance rule `latency-measured-layer-by-layer` carries them into each CLI digest.
- **Relates to:**
  - [ADR-0144](0144-latency-is-gated-by-invariants-at-merge-and-by-trends-on-main.md): this record keeps its decision 1, "A hard gate never reads the wall clock", and its decision 5, one item for each measure. For a Track M verdict, one DIFFERENT regression takes the place of the two breaches in a row of its decision 3 ([the regression rule](../layered-latency.md#the-regression-rule)). The soft gates of ADR-0144 keep decision 3.
  - [ADR-0167](0167-shadow-stages-prove-themselves-on-chained-evidence.md): each new latency gate starts at stage `shadow` and moves to `enforce` on chained evidence.
  - [ADR-0172](0172-every-deliverable-has-a-registered-static-check-and-an-authentic-check.md): the latency test is the static check, and the measured wave is the authentic check.
  - [ADR-0135](0135-ci-measures-itself-before-it-changes-its-shape.md): its design names CI units with the CI levels L1 to L5. The layers L0 to L4 of this record name loop units. The terms of the spec keep the two apart.
  - [ADR-0177](0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md): the latency pass runs in the local floor of a landing.
- **Evidence:**
  - Ship is the largest host phase of wave 195 and has no timed part (spec section 2; research F1.2, F2.6).
  - One `llm-calls` row times a whole bridge try, and no lane driver records the first or the last output of one request (F2.1, F2.3, F2.3a).
  - None of 4,777 exported APIs has a latency test with a budget (F3.1, F3.2).
  - On this host, allocations are exact and wall time spreads 1.7 to 2.1 times (F3.6).
  - 19 branches landed on the local main on 2026-12-01, seven of them from the 10x plan, and no wave started after them (F2.15).

## Context

The loop runs five lanes on one shared host. The operator asked for a hard rule that locks the latency from the smallest API up to the journey of the system, by static tests. The operator also asked that each change carries its measured gain from real waves. Today the records have no span identity, the only critical path is the CI one, and no exported API has a latency budget. A wall-time gate on this host gives false reds, so the rule needs exact values for its hard gates and statistics for its wall time.

## Decision

1. The rules M1 to M8 of operating-policy section 0.1 are the decision rules of this record.
2. The guidance rule `latency-measured-layer-by-layer` is a hard rule in the L0 digest of each CLI.
3. Latency has two tracks: hard gates on exact values, and measured waves with statistics.
4. A hard gate never reads the wall clock, as ADR-0144 decision 1 says.
5. Each timed unit closes with one span signal: id, parent, layer, class, mode, clock and source.
6. Code calculates each critical path with the last-finishing-child walk, on blocking spans only.
7. Spans nest by calls. Each path holds the paths below it, and L1 groups its L0 spans by API.
8. Each exported function and method has a latency test with exact values and a budget.
9. `latencycover` gates latency coverage. New code is at 100%, and the floor of the tree only rises.
10. A budget goes down only on a measured gain. A raise needs an operator change of its own.
11. A percentile is printed only with its sample count and its interval.
12. A wave verdict is SAME, DIFFERENT or UNKNOWN, against waves 194 and 195.
13. Static journey tests go from the journey down, on recorded spans and injected clocks.
14. Each change on a timed path gets a ledger row from real waves. No row means "not measured".
15. One timed-path change lands or flips in each measured wave. The batch holds a second, unless an A/B measures it.
16. After a major change, feature work waits for a measured wave that reports each layer.
17. The spec `layered-latency.md` is the spec of record and the one home of the baseline.
18. One DIFFERENT regression is a red boundary step with its reason: one item, and feature work waits.
19. A snapshot in the repository keeps the reference samples of waves 194 and 195 from gc.

## Consequences

- **Good:** each layer names where its time goes, and code, not an estimate, gives each number.
- **Good:** a slow change to an API fails its gate on exact values, with no false red from host load.
- **Good:** each gain of the 10x plan has a measured delta with its sample count, or it says "not measured".
- **Bad:** 13 slices of work, and about 4,800 latency tests over time. Table tests keep the cost of leaf APIs low.
- **Bad:** one change for each measured wave slows the landing of changes on a timed path. A flip by configuration data lets many landings share a wave, and an interleaved A/B gives two arms in one wave.
- **Bad:** until slice S6, no lane driver gives the TTFT and the TTLT of one request. So the L0 call of each lane is the bridge try.
- **Bad:** a Track M verdict needs several waves for a p90. A small gain stays UNKNOWN for a while.
- **Risk:** a wrong `mode` label gives a wrong critical path. The emission tests check each label.

We revisit decision 3 if a supported instruction counter comes to the host. We revisit decision 15 if the A/A noise floor is below 5%, because then two changes in one wave can be told apart by segment.

## Rejected

- **Wall-time budgets on each API and each phase.** A per-API wall gate gives a false red on about 38% of runs (research P8.6). Wall time spreads 1.7 to 2.1 times on this host (F3.6).
- **An OpenTelemetry SDK, a collector and an outside trace UI.** It adds a dependency and a service, and agy has no exporter (P6.5). It gives no per-API test and no ledger.
- **Replay only.** It is deterministic, but it misses M3 (a test for each API) and M7 (the delta of each change from real waves).
- **An LLM that runs benchmarks and reports a verdict.** M2 says that an estimate of an LLM is not a measurement.

The plan scores the four designs: [plan section 4](../../plans/layered-latency-2026-12.md#4-candidate-designs).
