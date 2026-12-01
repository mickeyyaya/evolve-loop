## 2026-12-01 — Throughput T1: a FIFO pool of CPU tokens bounds each host test run

| Document | What it records |
|---|---|
| [architecture/throughput-t1.md](architecture/throughput-t1.md) | The spec of record for the second half of component T1 of the 10x throughput plan, on top of the verify-lock FIFO slice. Revision 2 answers review round 1. It holds 21 findings from the code, the host and the local verdict record of 2026-12-01, and five designs, scored. A pool of 12 `flock` slot files grants k tokens in FIFO order, and each floor run uses `GOMAXPROCS=k`. It gives 28 decisions, the shadow and enforce bar, the rollback, 30 red-first tests and four build slices. Slice 1 is a cap only: the local floor and the console suite run at 6 tokens, with no ask and no wait. |
