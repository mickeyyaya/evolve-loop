## 2026-12-01 — Throughput T2a: one verify for a byte-identical rebase

| Document | What it records |
|---|---|
| [architecture/throughput-t2a.md](architecture/throughput-t2a.md) | The spec of record for component T2a of the 10x throughput plan. Wave 194 ran 17 composed re-checks on byte-identical carries, not 13, and 4 were red. A tree-hash proof agrees with the text proof on all 13 green records. A scope rule keeps the re-check for a path that the scan tests less, 2 of the 13. The skip on the tree proof wins, starts in shadow, and needs 70 decisions with no escape. Two unresolved reds keep wave 194 at `not ready`. |
