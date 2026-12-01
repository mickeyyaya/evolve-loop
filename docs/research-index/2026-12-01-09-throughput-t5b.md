## 2026-12-01 — Throughput T5b: Linux runners for the portable packages

| Document | What it records |
|---|---|
| [architecture/throughput-t5b.md](architecture/throughput-t5b.md) | The spec of record for component T5b of the 10x throughput plan. It measures the Linux-portable share at commit `8c239d5e60`: 387 of 409 tested packages, and 64.6% of the Linux CPU of both tiers. It scores four runner hosts and picks one Linux host that an evolve verb reaches over ssh, under ADR-0177. It is the one home of the spend figure for operator decision Q2: the host cost, and the seats of each LLM family. It gives 22 decisions, the shadow and enforce bar, the rollback, 26 red-first tests and a first slice that needs no spend. |
