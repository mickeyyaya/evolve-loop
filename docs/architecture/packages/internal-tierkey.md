# internal/tierkey

> The design of record: [throughput-t3b.md](../throughput-t3b.md), decisions D8 and D30, and slice S1.

## Purpose

`internal/tierkey` builds the toolchain part of the key input of one tier test run. It is a separate package so that the closure of [internal-tierreuse.md](internal-tierreuse.md) stays a leaf. `GoEnv` calls `internal/sysexec` and `internal/testkey`, which a leaf must not import (throughput-t3b F22).

## Design

- `GoEnv(ctx, run, moduleDir)` runs `go env -json` in the module directory through the injected runner. It returns the Go version and the build variables of `testkey.BuildEnvNames()`. A variable that the toolchain omits is present with an empty value, because the key refuses a build environment with a gap.
- A failed run, or an output that is not JSON, returns an error. The caller then treats each package as unkeyed.
- The scan shadow of `internal/phases/ship` is the only caller in slice S1.

## Invariants

- The package is on the protected surface (D30). A cycle that drops a variable from the key input lets two builds share one key.
- The function moved from `phases/ship` with no change of behavior.

## Known limits

- The input builder for a whole tier run (the tree id and the command key) comes in slice S2a.
