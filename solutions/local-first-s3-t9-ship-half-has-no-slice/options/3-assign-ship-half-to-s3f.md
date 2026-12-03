# Option 3 — Reopen slice `S3f` to own the S3-T9 ship half

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes

- Add `S3-T9` to `S3f` in section 9 of `docs/architecture/local-first-s3.md`. Mark its `S3-T9` ship-half check open for the console (E3, E6).
- Change the Slice cell of `S3-T9` in section 8 from `S3c` to `S3c, S3f` while keeping `S3-T9` in `S3c` (E2, E6).
- Update lines 7-11 and line 668 so `S3f` (rather than `S3e or S3f`) carries the ship half and real-git check of `S3-T9` (E3).

## Causal chain to the goal

Line 668 already states that `S3e or S3f` carries the real-git check of `S3-T9` because a real-git test in `core` exceeds `core`'s git-starts ceiling (E3).
Assigning the ship half to `S3f` resolves the `S3e or S3f` ambiguity in favor of the journey slice (`S3-T18`) that already runs multi-step real-git tests (E3).
However, `S3f` was marked built on 2026-12-02, so reopening `S3f` reverses its closed wave-ready status (A2, E3).

## Expected effect

- All 3 eval checks in `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md` pass (`3/3`) because `S3f` matches `S3[abdefg-z]` (E6).
- Slice count stays at 6, while 1 wave-gate slice (`S3f`) shifts from built to partially open (A2, E3).

## Cost and time to effect

One cycle edit to `docs/architecture/local-first-s3.md` plus this solution directory (A3).
Requires amending line 7 and section 9 row `S3f` to show `S3f` is incomplete despite its 2026-12-02 build record (A2, E3).

## Risks and early detection

1. **False signal on wave readiness (`A2`, `E3`).** Detection: `S3f` lifts the `wave next` refusal (`local-first-s3.md:664,711`), yet `HubTarget` and `mainsync` skip remote fetches (`E4`, `E5`).
2. **Blurs `S3f` wave-launch scope with `landing/push.go` guard work (`A1`, `E5`).** Detection: console work on `S3-T9` targets `landing/push.go`, which `S3f` did not touch (`E5`).
