## 2026-12-01 — Throughput T5c: a new slot opens only while the fitted X(N) curve still rises

| Document | What it records |
|---|---|
| [architecture/throughput-t5c.md](architecture/throughput-t5c.md) | The spec of component T5c of the 10x throughput plan, with 19 measured findings. X did not rise over the widths 4, 8 and 5, and 74.2% of the low-width hours followed a quota hold. The spec scores five options and picks a Poisson fit of the USL over full-width points, with checks of quota, floor time and lock timeouts. It gives 19 decisions, 28 red-first tests and five build slices. The spend figure for operator decision Q2 has one home in the T5b spec, and this spec gives it only the inputs of the ramp. The first slice records a decision, needs no spend and changes no protected file. |
