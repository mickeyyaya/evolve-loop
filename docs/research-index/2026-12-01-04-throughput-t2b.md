## 2026-12-01 — Throughput T2b: lanes land by batch-and-promote through the integration queue

| Document | What it records |
|---|---|
| [architecture/throughput-t2b.md](architecture/throughput-t2b.md) | The spec of component T2b of the 10x throughput plan, with 14 measured findings. The enforce gate reads `3/2` on textual composes only. Revision 4 moves each verify onto the local floor of ADR-0177: a detached checkout of the composed tree, with no PR and no `gh` call. It scores four options and picks a persisted queue with one pure decider. It gives 23 decisions (BP1 to BP23) and the split rules of three merge modes. It also gives the enforce bar, the rollback, 28 red-first tests (AT1 to AT28) and eight build slices. |
