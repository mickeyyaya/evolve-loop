# Recommendation — S3-T9 ship half slice owner

Citations: [assumptions-and-evidence.md](assumptions-and-evidence.md).

## Options Compared

| Criterion | 1 — Add new slice `S3g` | 2 — Reopen slice `S3b` | 3 — Reopen slice `S3f` |
|---|---|---|---|
| Passes all 3 eval checks in `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md` (E6) | yes (`3/3`) | yes (`3/3`) | yes (`3/3`) |
| Preserves `2026-12-01` / `2026-12-02` built status of `S3a`–`S3f` (A2, E3) | yes (0 built slices reopened) | no (`S3b` reopened) | no (`S3f` reopened) |
| Matches eval framing that S3d–S3f are built so the owner is unnamed today (E3, E6) | yes (`S3g` is new) | no (`S3b` already exists) | no (`S3f` already exists) |
| Isolates console-only protected work on `landing/push.go` (A1, E5) | yes (`S3g` tracks console work) | mixed with built `HubTarget` | mixed with built wave journey |
| Cost and time to effect (A3) | 1 doc cycle, 0 Go edits | 1 doc cycle, 0 Go edits | 1 doc cycle, 0 Go edits |

## Recommendation

**Winner: Option 1 (`S3g`)**, implemented in `docs/architecture/local-first-s3.md`. Slice `S3g` owns the ship half of `S3-T9` in section 8 (`S3c, S3g`) and section 9, while `S3c` keeps the proof half (E2, E6). This keeps all six built slices (`S3a`–`S3f`) intact and tracks console work on the protected `landing/push.go` path (A1, A2, E3).

**Runner-up: Option 3 (`S3f`)**, which matches line 668 (`S3e or S3f` for the real-git check). However, it reopens `S3f`'s built status (A2, E3).

**Evidence that flips the choice:**

- If the console already landed `TestMovedMainAtLocalRebasesWithoutFetch` on `S3b` or `S3f` (E3, E5), move `S3-T9` to that slice and delete `S3g`.
- If policy requires `S3g` to close before waves start (A2), fold `S3g` into `S3b` or `S3f` after the console adds the test.
