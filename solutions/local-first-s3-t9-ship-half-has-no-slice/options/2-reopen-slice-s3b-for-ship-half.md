# Option 2 — Reopen slice `S3b` to own the S3-T9 ship half

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes

- Add `S3-T9` to `S3b` in section 9 of `docs/architecture/local-first-s3.md`. Mark the `S3b` ship-half test open for the console (E1, E5, E6).
- Change the Slice cell of `S3-T9` in section 8 from `S3c` to `S3b, S3c` while keeping `S3-T9` in `S3c` for the proof half (E2, E6).
- Update lines 7-11 and line 668 to note that `S3b` (`HubTarget` and `landing/push.go`) owns the ship half of `S3-T9` (E1, E5).

## Causal chain to the goal

Line 9 notes that `S3b` landed without the ship half of `S3-T9`, and section 5.5 already lists `landing/push.go` under `S3b` (E1, E5).
Reattributing `S3-T9` to `S3b` links the missing test directly to the slice that replaced `Landing.Push` with `HubTarget` (E5).
Because `S3b` is marked built on 2026-12-02, reopening it shows that one test from `S3b` remains open for the console (A1, E3).

## Expected effect

- All 3 eval checks in `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md` pass (`3/3`) because `S3b` matches `S3[abdefg-z]` (E6).
- Slice count stays at 6 (`S3a`–`S3f`), while 1 built slice (`S3b`) shifts to partially open (A2, E3).

## Cost and time to effect

One cycle edit to `docs/architecture/local-first-s3.md` plus this solution directory (A3).
Requires revising `S3b`'s `Built 2026-12-02` claim in line 7 and section 9 to clarify the open test (A2, E3).

## Risks and early detection

1. **Contradicts readiness statements (`A2`, `E3`).** Detection: audit and T2b reviews check if `S3b` is closed before `S3f` and T2b slice S2 run.
2. **Mismatches the real-git note in line 668 (`E3`).** Detection: line 668 explicitly expected a slice later than `S3c` (`S3e` or `S3f`), whereas `S3b` ran before `S3c` (`E3`).
