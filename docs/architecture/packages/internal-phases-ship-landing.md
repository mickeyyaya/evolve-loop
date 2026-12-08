# internal/phases/ship/landing

> **Proposed (2026-12-04):** on a group of machines, `HubTarget.Publish` stays the one land step. The projection of each committed `land` entry calls it. The spec: [multi-host-peers](../multi-host-peers.md) §4.8.

## Purpose

`internal/phases/ship/landing` is the fleet landing of the ship phase. It runs the fast-forward merge of a cycle branch, the push with its inline repair, the post-push head read and the ship-binding witness. It is a leaf under the ship phase. The host composes it and keeps the preflight, the verification read and its own log lines.

## Design

- **Leaf imports.** The package imports the standard library and three named internal packages. It never imports `internal/core` or the ship phase. `importgraph_test.go` declares this, and the compiler is the cycle guard.
- **Injected context.** The leaf does not read the environment. The host passes the fleet flag as a bool, the phase name as a string, and the run identity through `WithRun`. Source scans pin both rules.
- **Streams read at use.** `New` takes the git port and a streams accessor. The accessor is read at every use, because the host sets its streams after construction. A nil git port panics at first use.
- **Credential probe.** `WithCredentialProbe` sets a function that runs once before each real push. The ship phase sets it, when it has a credential source, for the shadow stage of [internal/credsource](internal-credsource.md). A dry run and a refused push do not run it. The probe cannot change the push.
- **Null objects.** A nil signal accessor, a nil center and a nil log sink are no-ops. `SignalsWired` reports if a center is reached.
- **Errors.** Every error the leaf returns is built at one site, `fail`, with the landing step stamped into the debug map. The divergence class depends on the fleet flag. Under a fleet, a diverged merge is transient and a peer's rebase recovers it. Otherwise it is a precondition that the repair ladder may fix.
- **Push repair.** The inline repair never rebases and never force-pushes. The once-per-run guard and the dry-run skip both arrive in the request, because the host owns them. Origin divergence is reclassified as `needs-reaudit`.
- **Rebind route.** At the worktree site only, a local branch that is a strict ancestor of the origin ref becomes `needs-rebind` (`GIT_FLEET_REBASE_NEEDED`, transient). The direct and push-only sites have no such probe, because their local branch already holds the commit. `TestRepairPush_RejectedWithLocalMainBehindOriginRoutesToRebind` and `TestRepairPush_RejectedWithTrulyDivergedOriginStaysNeedsReaudit` pin both outcomes.
- **Post-push head.** A failed head read after the push is a warning, not an error. The push has already landed.
- **Binding witness.** `WriteBinding` writes `ship-binding.json` atomically through a shared dossier type, so a field rename is a compile error. A write failure is returned as an error, because the callers must still see it. The push has already landed at that point.
- **Target port (ADR-0177, slice S3b).** `Target` has five methods: `Publish`, `Settle`, `Admit`, `MainRef` and `CatchesUp`. `New` gives the landing a `RemoteTarget`. `Targeting` returns a copy of the landing with another target. The host calls it once, when it wires the landing, and picks the target from the main source of the run.
- A plane with a detached `HEAD` (exit 1 of `symbolic-ref -q HEAD`) gives `CodeGitDetachedHead`. Pinned by `TestHubTarget_ARealDetachedHeadExitsOneAndIsTheTypedPrecondition`.
  - `RemoteTarget` keeps the code of today. `Publish` is `Push` and logs the push. `Settle` is `Integrate`. `Admit` fetches `origin` and compares with `origin/<branch>`. `CatchesUp` is true.
  - `HubTarget` has no push and no repair.
    - `Publish` finds the plane and takes its ship lock. It checks that the `HEAD` of the plane is `refs/heads/<branch>`. Then it resets the binary and runs `merge --ff-only` in the plane.
    - A failed fast-forward is a transient `GIT_FF_MERGE_DIVERGED` error, and main stays.
    - `Settle` runs no command, because the publish was the fast-forward.
    - `Admit` compares with `refs/heads/<branch>` and fetches nothing. `CatchesUp` is false.
  - The plane and the lock arrive as functions, so the leaf imports no lock package. When the project root of the host is the plane, the host gives a lock that does nothing. The host holds that lock already (S3-D10).
- **Limits.** `limits_test.go` enforces the clean-code limits: every function under 50 lines, nesting depth at most four, every file under 800 lines.

## Invariants

- The leaf never imports core or the ship phase. Pinned by `importgraph_test.go`.
- The leaf never writes stderr and never reads the environment. Pinned by `TestLeaf_NoHandWrittenStderrOrEnvReads`.
- Every whitelisted debug key is spelled through its shiperr constant. Pinned by `TestLeaf_SpellsTheWhitelistedDebugKeysThroughShiperr`.
- The landing reproduces the host's goldens for every scenario it owns. Pinned by `TestPush_ArgvAndLogSequencesMatchTheGoldens`.
- A green landing emits no signal. A fault emits its code once, and no event is terminal. Pinned by `TestLanding_NeverEmitsShipErrorAndHappyPathsAreSilent`.
- The repair outcome strings are fixed. Pinned by the postship tests and the `acs/cycle752` pin.
- A dry run sends no push. `Push` returns before any git call when `DryRun` is set. Pinned by `TestPush_ADryRunSendsNoPush`.
  - Until 2026-11-26 a dry run still sent the push and only skipped the repair. `ship --push-only --dry-run` then pushed 23 commits to `main` ([incident](../../incidents/2026-11-26-push-only-dry-run-pushed-to-main.md)).
- At the hub target, a lane lands by `merge --ff-only` in the plane under the ship lock of the plane, with no `push` and no `fetch`. Pinned by `TestHubTarget_PublishFastForwardsThePlaneUnderItsLockWithNoRemoteCall` and `TestHubTarget_PublishHoldsTheLockWhileItMerges`.
- At the hub target, a failed fast-forward is an error, and a plane whose `HEAD` is not the branch is refused. Pinned by `TestHubTarget_AFailedFastForwardIsATransientErrorAndNothingRunsAfter` and `TestHubTarget_RefusesAPlaneWhoseHeadIsNotTheBranch`.
- The hub target reads `refs/heads/<branch>` with no fetch. Pinned by `TestHubTarget_AdmitReadsMainWithNoFetchAndResumesAFastForwardableLanding`.
- The repair is skipped after the once-guard is spent. Pinned by `TestPush_OnceGuardSkipsTheRepair`.
