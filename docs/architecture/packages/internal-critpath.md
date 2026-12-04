# internal/critpath

> Plan: [layered-latency-2026-12](../../plans/layered-latency-2026-12.md), slice S1. Spec: [layered-latency](../layered-latency.md), sections 4 and 5. Callers: none yet. Slices S2 to S9 wire the package.

## Purpose

`internal/critpath` finds the critical path of one span tree. It is a pure function. It has no clock, no file access and no import outside the standard library.

## Design

- **Entry point.** `Analyze(spans, rootID, allowance)` takes the flat list of spans and the id of the root. Each `Span` has an id, a parent id, a start, an end and the flag `Async`. The result is a `Result`.
- **Input errors.** Each of these returns an error: a negative allowance, a duplicate id, a span that ends before it starts and a missing root. A span that the root does not reach is ignored.
- **Walk.** The walk follows section 5 of the spec. For each span it sorts the `sync` children by end, latest first, and by id on a tie. The first child is the last finishing child. A later child joins the path only when it ends by the start of the last accepted child plus the allowance. Other children go off the path.
- **Stamp overlap.** An accepted child that ends after the start of the next accepted child is cut back to that start. `Result.Trimmed` counts each cut. A child that this cut leaves with a start after its end becomes a span of zero length.
- **Overflow.** Before the walk, each span cuts its children to its own bounds. A cut counts in `Result.Truncated`. A child wholly outside the parent is dropped and counts in `Result.Dropped`. The cut uses the bounds of the parent after its own stamp cut.
- **Async.** An `async` child never joins the walk. Its id is in `Result.Async`, and its children are not read.
- **Exclusive time.** `Node.Exclusive` is the wall time of a span on the path minus the time of its children on the path. The children on the path do not overlap after the cuts. So the exclusive times of the path sum to the wall time of the root. A test asserts this for fixed fixtures and for random trees with a fixed seed.
- **Slack.** `Off.Slack` is the end of the span that skipped the child minus the end of the child, with a lower bound of 0. `Off.SkippedBy` names that span. The spec gives the reason for this conservative value in section 5.
- **Potential improvement.** `Node.Improvement` is the end of an on-path child minus the latest end of the children that it skipped, with a lower bound of 0. When it skipped none, the value is the wall time of the child. The root has no improvement.
- **Order.** `Result.Path` lists the root, then the last finishing child with its subtree, then the earlier children in turn.

## Choices where the spec is silent

- A child is wholly outside its parent when it ends before the parent starts or starts after the parent ends. A child that only touches a bound is cut, not dropped.
- A span counts once in `Truncated`, even when both ends are cut.
- A child that is wholly outside its parent is dropped, also when it is async. It does not appear in `Result.Async`. An async child that overflows is cut, counted in `Truncated` and listed in `Result.Async`.
- The root is never a child. A root whose parent id names a span of its own tree reads as a root, and the walk does not loop.
- A span that the root does not reach is ignored, also when its parent chain loops.

The spec records these choices in [section 5 of layered-latency](../layered-latency.md#5-the-critical-path).

## Signal

Each timed unit closes with one signal of the code `LATENCY_SPAN`. The module `latency` owns the code. `signalcenter.CodeLatencySpan` names it, and the registry documents its fields. This slice registers the code and emits nothing.

## Invariants

- `Analyze` never changes its input.
- Every function has 100% coverage.
- The package imports only the standard library.
