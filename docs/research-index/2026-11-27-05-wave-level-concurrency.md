## 2026-11-27 — Wave-level concurrency: scoped leases in place of the wave barrier

| Document | What it records |
|---|---|
| [research/wave-level-concurrency-2026-11.md](research/wave-level-concurrency-2026-11.md) | Why the wave boundary acts as one global lock, and how harnesses, merge queues and workflow engines split it. The run lease does three jobs: load ceiling, correctness lock and upgrade gate. It holds 8 local findings at base `3e48919e4`, 41 outside findings with links, a comparison table and 10 gaps (G1 to G10). It gives six ranked changes (R1 to R6) and six rejected ideas. The plan of [oss-harness-architectures-2026-11](plans/oss-harness-architectures-2026-11.md) uses the six changes as WC1 to WC6. |
| [research/sources/2026-11-27-wave-level-concurrency-in-harnesses/](research/sources/2026-11-27-wave-level-concurrency-in-harnesses/) | The source report and its four research notes, verbatim. |
