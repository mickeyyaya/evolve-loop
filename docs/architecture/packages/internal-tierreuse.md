# internal/tierreuse

> The design of record: [throughput-t3b.md](../throughput-t3b.md), decisions D8, D30 and D31, and slice S1.

## Purpose

`internal/tierreuse` holds the rules that let one green test result serve a later tier of a cycle. Slice S1 holds only the code that moved here from other packages. The package imports the standard library only. Its closure is the package itself. A change of a rule thus gives a new decision version for the stage evidence. A wider closure of 45 packages gives that version much more often (throughput-t3b F19, F22).

## Design

- `SplitTestArgs(args)` splits the arguments of a `go test` command into its flags and its build tags. It keeps the value of `-timeout` and `-run`, and drops each other value.
- `SplitPackages(args)` splits the arguments into the flag part and the package patterns. It keeps the value of `-timeout`, `-run`, `-tags`, `-p` and `-parallel`. It never writes into the slice of the caller.
- `Tap` reads a `go test -json` stream and keeps one `Result` for each package-level `pass` or `fail` event. `NewTap(args)` takes the arguments of the command, so each result holds the flags and the tags of its run. `Results()` returns the results and `Dropped()` returns the count of dropped lines. A line of more than 1 MiB with no newline is dropped and counted. The stream then recovers at the next newline.
- `Result` holds the package, the pass flag, the tags and the flags of one package result.
- `CIEnvAllowlist` lists the 12 environment names that the CI-parity tier passes to its `go test` run. `ciparity.CIEnv` reads it.

## Invariants

- The package imports no module-local package. `TestTierreuse_ImportsNoModuleLocalPackage` runs `go list -deps` and fails on any such import (acceptance test AT27).
- The slice changes no verdict, no key and no argument list. The scan keeps its rule and its key (D25). The moved functions keep their behavior, and the tests of the scan run unchanged.
- The package is on the protected surface (D30).

## Known limits

- The flag split keeps the table of today. The full parse of D3 and D4 (`CommandKey`) comes in slice S2a.
- `Tap` copies no `Output` text and no `Elapsed` time yet. D15 and D34 add them in later slices.
