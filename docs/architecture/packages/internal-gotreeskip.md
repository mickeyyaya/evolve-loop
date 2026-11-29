# internal/gotreeskip

## Purpose

`internal/gotreeskip` holds the one rule for the directories that a Go source walk skips. Seven whole-tree walkers call it. Before this package, each walker kept a private copy, and the copies can drift apart.

## Design

- **The rule.** `SkipDir(name)` returns true for `vendor`, for `testdata`, and for each name that starts with `.` or `_`. The `go` tool ignores these directories.
- **The bare dot.** `SkipDir(".")` returns false. A walk root can be named `.`, and the root is never skipped. `rawgitratchet` also tests each segment of a relative path, and a path such as `./x_test.go` has the segment `.`.
- **Callers.** `rawgitratchet`, `sizeratchet`, `coversplit`, `emptytests`, `testrefs`, `testaudit` and `testdup` call it. Each call site keeps its own test that the walk root is never skipped.
- **Drift guard.** `TestWalkers_HoldNoPrivateCopyOfTheSkipRule` fails when one of these packages names `vendor` in its own source.

## Not covered

`commentaudit` and `ciparity` keep their own rules. The `commentaudit` rule has no underscore prefix test, so a merge changes which files it counts. The `ciparity` rule also skips `acs` and nested modules. Both stay open as a follow-up item.

`envscope.SkipDir` stays separate. Its rule is a map of `.git` and `node_modules`, and it has no dot or underscore prefix test. The two rules answer different questions, so they do not merge.
