## 2026-12-01 — Throughput T4d: a retry cycle starts from the prior diff, and the spend limit defers and re-plans

| Document | What it records |
|---|---|
| [architecture/throughput-t4d.md](architecture/throughput-t4d.md) | The spec of record for component T4d of the 10x throughput plan. It holds 13 findings from the run directories, the wave logs, the stage chain and the code. The spend shadow marks the over, not the stop point: 87 overs and 26 stop points, 12 of which shipped. Five designs are scored. The design gives 21 decisions, the bar of two full waves with 0 false stops, 17 acceptance tests and six build slices. The decider sits in `internal/cyclespend`, the closure of its registry row, and each slice lands as a console unit after local-first S1. |
