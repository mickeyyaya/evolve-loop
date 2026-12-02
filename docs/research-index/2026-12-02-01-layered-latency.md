## 2026-12-02 — Layered latency: the MUST policy measured layer by layer

| Document | What it records |
|---|---|
| [research/layered-latency-2026-12.md](research/layered-latency-2026-12.md) | The evidence for rules M1 to M8 of operating-policy section 0.1. It reads waves 194 and 195 and the time records of each layer in the code. It surveys the critical path (CRISP), percentile sample counts, LLM call latency, static latency tests, per-API latency coverage and the measured delta of one change. |
| [plans/layered-latency-2026-12.md](plans/layered-latency-2026-12.md) | Four scored designs, 24 decisions and 13 build slices with red-first tests. The snapshot of the reference samples comes first. The span slices then go in the order of the time that no span names: ship, build, then audit. |
| [architecture/adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md](architecture/adr/0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md) | ADR-0178, Proposed. It adopts M1 to M8 as its decision rules and makes them a hard rule, with 19 numbered decisions. |
| [architecture/layered-latency.md](architecture/layered-latency.md) | The spec of record for the layers L0 to L4, the span model, the critical-path walk, and the budgets and ratchets. It also defines latency coverage, the static journey tests, the report and the ledger of changes. It is the one home of the baseline. |
