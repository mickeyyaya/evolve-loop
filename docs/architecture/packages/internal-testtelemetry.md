# internal/testtelemetry

## Purpose

`internal/testtelemetry` holds the names of the environment keys that `cmd/testrusage` and `cmd/spawnshim` share. `testrusage` writes `TESTRUSAGE_PKG`. `spawnshim` reads it, and it reads `TESTRUSAGE_SPAWN_OUT`.

## Design

- **One home for each key.** Both programs import `PackageEnv` and `SpawnOutEnv`. A rename changes both programs together.
- **Constants only.** The package has no function and no dependency.

## Invariants

- **The CI job and the allowlist use the same names.** `go.yml` exports `SpawnOutEnv`, and the envtaint allowlist permits both keys. Pinned by `TestKeys_AreTheNamesTheCIJobExportsAndTheAllowlistPermits`.
- **The keys are distinct and not empty.** Pinned by `TestKeys_AreDistinctAndNotEmpty`.

## Findings

- The shim writes nothing when `TESTRUSAGE_PKG` is empty. Two copies of the key can drift and leave the count file empty with no error. One home removes this risk.

Related: [cmd-spawnshim](cmd-spawnshim.md), [cmd-testrusage](cmd-testrusage.md).
