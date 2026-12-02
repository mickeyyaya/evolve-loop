## 2026-12-01 — Throughput T3c: test selection at the build and audit tiers

| Document | What it records |
|---|---|
| [architecture/throughput-t3c.md](architecture/throughput-t3c.md) | The spec of record for component T3c of the 10x plan, revision 3, with 32 findings from `go list -test`, the last 200 commits and scratch repositories. The importer rule of today misses 13.0% of the test-binary links. The audit tier spends 29.4% of its package runs on packages that the change cannot reach. One exact selection wins over four other designs: test-binary and package deps, embed patterns, declared reads, the pack and a reason for each package. The spec holds 44 decisions, the shadow, an enforce bar of three full waves for each tier, the rollback, 24 acceptance tests and five slices. The first slice records the selection beside the composed re-check, changes no gate input, needs no code of T3b and lands after T3b S1. |
