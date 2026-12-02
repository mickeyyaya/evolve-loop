## 2026-12-01 — Throughput T4b: the spec gate and the size gate at triage

| Document | What it records |
|---|---|
| [architecture/throughput-t4b.md](architecture/throughput-t4b.md) | The spec of record for component T4b of the 10x plan. In 132 audited cycles (2560 to 2741), the first-round pass rate is 0.788, and the median card declares 3 files. The rate falls only above 5 declared files, so the first cap is 5, not 3. Five designs are scored, and a judge after triage wins, with a new `interface` field for the spec rule. Each rule has its own stage key, a decider in a leaf package and a shadow run until its `Promotion` bar holds. It gives 20 decisions, 19 red-first tests and four build slices, and slice 1 names its five protected files. |
