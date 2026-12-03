# Option 1 — Add a new slice `S3g` for the S3-T9 ship half

Citations: [assumptions-and-evidence.md](../assumptions-and-evidence.md).

## What changes

- Add row `S3g` in section 9 of `docs/architecture/local-first-s3.md` for the `S3-T9` ship half (`push.go:236`, `mainsync.go`, `TestMovedMainAtLocalRebasesWithoutFetch`) (E1, E2, E6).
- Change the Slice cell of `S3-T9` in section 8 from `S3c` to `S3c, S3g`. Keep `S3-T9` in `S3c` (E2, E6).
- Update lines 7-11 and line 668 of `docs/architecture/local-first-s3.md`. Point both notes to `S3g` as open for the console (A1, E1, E3).

## Causal chain to the goal

All six slices `S3a` through `S3f` carry dated `Built` notes on 2026-12-01 and 2026-12-02 (E3).
Creating `S3g` isolates the open console task (`TestMovedMainAtLocalRebasesWithoutFetch` on `landing/push.go`) from closed slices (A1, A2).
Section 8 and section 9 then give `S3-T9` an explicit two-slice split (`S3c` proof half, `S3g` ship half). All 3 eval checks pass (E6).

## Expected effect

- All 3 eval checks in `.evolve/evals/local-first-s3-t9-ship-half-has-no-slice.md` pass (`3/3`) with 0 `ste-lint --strict` findings (E6).
- Zero of the 6 built slices (`S3a`–`S3f`) change status from built to open, preserving 100% of historical slice dates (A2, E3).

## Cost and time to effect

One cycle edit to `docs/architecture/local-first-s3.md` plus this solution directory (A3).
No Go code changes in this lane; the console builds `S3g` in a follow-up step because `landing/push.go` is protected (A1, E5).

## Risks and early detection

1. **Downstream notes still count 6 slices in S3.** Detection: `docs/architecture/local-first-s3.md:709` explicitly labels `6 slices` as `State on 2026-12-01`, and `S3g` is marked open for console work (`A1`, `E3`).
2. **Console work for `S3g` stalls.** Detection: `triage-report.md` deferred acceptance 2 (`A1`), and `S3g` stays open until `TestMovedMainAtLocalRebasesWithoutFetch` lands (`E5`).
