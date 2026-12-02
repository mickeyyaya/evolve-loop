---
id: latency-measured-layer-by-layer
statement: "MUST: measure latency per layer, from each LLM call and API to each CUJ, with static tests and critical paths; measure changes in real waves."
layer: L0
order: 25
audience: [all]
enforced_by: []
source: "operator, 2026-12-02; docs/operations/operating-policy.md section 0.1"
status: active
added: 2026-12-02
evidence: "the baseline of waves 194 and 195: docs/architecture/layered-latency.md section 2; the branches that landed before any wave measured them: docs/research/layered-latency-2026-12.md F2.15"
---
Why: A latency gain that no wave measured is a guess. Each exported API of each module and class gets a static latency test with a budget, and latency coverage is gated as apicover gates test coverage. Each layer has a critical path that code calculates, and a ratchet that lets the latency go only down. Each change gets its measured delta from real loop data. The rules M1 to M8 are in section 0.1 of docs/operations/operating-policy.md.
