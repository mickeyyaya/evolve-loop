## 2026-12-01 — Throughput T3b: same-tree reuse across tiers

| Document | What it records |
|---|---|
| [architecture/throughput-t3b.md](architecture/throughput-t3b.md) | The spec of record for component T3b of the 10x plan. Four designs are scored, and the content-keyed verdict store wins over the Go test cache, whose file key is the mtime. The floor records each green package under the tree id, the command key and the cycle. The audit tier skips a package that a record of the same cycle admits, and it writes a chain record for each admitted package. The stage `same_tree_reuse.audit.stage` runs in shadow for three full waves with zero escapes in the chain before it enforces. |
