## 2026-12-01 — Throughput T3d: the test shards of cmd/evolve

| Document | What it records |
|---|---|
| [architecture/throughput-t3d.md](architecture/throughput-t3d.md) | Spec of plan component T3d, re-scoped under ADR-0177: GitHub CI runs only for a release, and the local floor is the everyday verify. Host logs show `cmd/evolve` at 420.9 s to 995.3 s in the lane tiers, the longest wall of each log. Declared `go test` shards win. Slice 1 keeps the release macOS margin with a chain. Slice 2a measures the host walls for the go/no-go, and slice 2 runs a fan on the local floor. |
