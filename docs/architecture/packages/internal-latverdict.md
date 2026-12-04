# internal/latverdict

> Plan: [layered-latency-2026-12](../../plans/layered-latency-2026-12.md), slice S2. Spec: [layered-latency](../layered-latency.md), section 6. Callers: `internal/layerreport` and `internal/latledger`.

## Purpose

`internal/latverdict` gives the Track M verdict. It compares two samples of one segment: the reference and the waves after a change. It has no clock, no file access and no import outside the standard library.

## Design

- **Entry point.** `Judge(ref, after, noiseFloor)` returns a `Result` with the verdict, the two p values, the delta of the medians and the two sample counts.
- **Mann-Whitney U.** `MannWhitneyP` uses the normal approximation with the tie correction and the continuity correction. It returns the two-sided p value. A test checks it against R: `wilcox.test(1:10, 11:20, exact = FALSE)` gives p = 0.0001827.
- **Kolmogorov-Smirnov.** `KolmogorovSmirnovP` takes the largest gap between the two cumulative shares. It converts the gap with the asymptotic Kolmogorov distribution and the small-sample pad of Numerical Recipes. A test checks the distribution against the critical values of Massey (1951): 1.358 for 0.05 and 1.628 for 0.01.
- **Rules.** The rules run in this order:
  1. A sample with fewer than 8 values on either side gives `n too small`.
  2. A p value of 0.01 or less, with an absolute delta above the noise floor, gives `DIFFERENT`.
  3. A p value above 0.01 and up to 0.05 gives `UNKNOWN`.
  4. All other cases give `SAME`.
- **The p value.** The rules use the smaller of the two p values, as the spec says.
- **The delta.** The delta is the median of the after sample minus the median of the reference, divided by the median of the reference. A negative delta means the segment got faster. `Result.DeltaPct` gives it in percent. The package also holds the two report-only verdicts `not measured` and `no reference`, so one package names each verdict.

## Choices where the spec is silent

- The minimum n is 8 on each side. This is the p50 row of the table in section 6 of the spec. The spec table gives a minimum n for each percentile, and the verdict compares medians.
- `n too small` is a fourth value of `Verdict`. The spec says that a sample below the minimum is `UNKNOWN`. The report must print the words "n too small", so the package keeps the case apart. `internal/latledger` maps it to `UNKNOWN`.
- A reference median of 0 or less gives a delta of 0, because a relative change has no meaning there.
- The default noise floor is 0.10, the start value of the spec. The caller passes the value. S9 and the A/A pairs replace it.

## Invariants

- `Judge` never changes its input.
- Every function has 100% coverage.
- The package imports only the standard library.
