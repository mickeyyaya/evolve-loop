# Build Explanation — Cycle 2779

## Build Binding
- Cycle: 2779
- Base SHA: c58b204c8b4a867f0b25d9f659415c84e451aac7

## Summary
The failure-class autofiler now creates one inbox item per exact failure fingerprint and copies the failed checks and error lines at digest assembly time.

## Rationale
One class hash previously merged distinct exact fingerprints into one inbox item with no error lines. Copying check names and error lines into each digest keeps root-cause evidence intact after run directory cleanup.

## Changed Areas
- `go/internal/core/failure_digest.go` — adds `ErrorLines` to `FailureDigest` and captures up to three error lines from `audit-fail-reason.json` so cause evidence persists after run cleanup.
- `go/internal/core/failure_class.go` — adds `hasReadableCause`, `causeItemID`, `groupByFingerprint`, and `classCauseItems`, skips cause-free recurrence-1 classes, and attaches per-fingerprint items with error lines to the staged intent.
- `go/internal/dispositionrouter/dispositionrouter.go` — adds `AutofileItem` and `Intent.Items` so a staged class intent carries per-fingerprint inbox items across the boundary.
- `go/internal/recurrence/apply.go` — ensures the inbox directory exists in `ApplyBoundary` and expands `Intent.Items` through `autofileActions` into separate inbox files.

## Design Decisions
Each class still stages one `dispositionrouter.Intent` that carries per-fingerprint entries in `Intent.Items`. This design preserves existing escalation intent contracts and lets `retrofile.FileActions` update each fingerprint item independently.

## Verification
Cycle 2779 ACS predicates and targeted unit tests in `core`, `dispositionrouter`, and `recurrence` verify per-fingerprint items, post-cleanup cause preservation, and cause-free recurrence-1 suppression.

## Compatibility
Existing `dispositionrouter.Intent` callers without `Items` keep their single-item `ApplyBoundary` behavior, and cause-free classes still autofile once class recurrence reaches the console floor.

## Limitations
Each digest stores at most three non-boilerplate error lines from `audit-fail-reason.json`; cycles that lack both checks and non-boilerplate lines suppress autofile only at recurrence 1.
