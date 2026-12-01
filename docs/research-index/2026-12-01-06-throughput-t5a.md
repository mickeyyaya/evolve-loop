## 2026-12-01 — Throughput T5a: the next pool admits while the last pool ends, so the pool does not drain

| Document | What it records |
|---|---|
| [architecture/throughput-t5a.md](architecture/throughput-t5a.md) | The spec of component T5a of the 10x throughput plan, with 24 measured findings. A replay of wave 194 puts all 30.67 idle slot-hours in two drains, and the run cap began both. It scores four options and picks a rotation with no drain. At a run-cap close, the next pool admits into each slot that the closed pool frees. The spec gives one pure decider in a leaf package, 15 decisions, the enforce bar after T2b, 29 red-first tests and six build slices. Revision 2 answers the critic review: the loader no longer reads the T2b stage, and the first slice lists its five protected files. |
