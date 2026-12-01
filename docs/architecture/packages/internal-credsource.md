# internal/credsource

## Purpose

`internal/credsource` gives the pipeline its own git and gh credential. A cell never calls it. The design is component AD1-7 of the [architecture decisions plan](../../plans/architecture-decisions-2026-11.md).

## Design

- **One small interface.** `Source` has `Name` and `Env`. `Env` returns `KEY=value` pairs, or an explicit error. The only key is `EnvToken` (`GH_TOKEN`).
- **Three realizations.** `Keychain` runs `security find-generic-password` on macOS. `LibSecret` runs `secret-tool lookup` on Linux, and falls back to a file that only the pipeline reads. `CredentialManager` runs a PowerShell read on Windows. `ForOS` picks one and returns `ErrUnsupportedOS` for any other system.
- **Host adapters.** `ExecRunner` runs a command through `sysexec.Command` and returns its output. So the command has a cancel signal and a wait delay. `HomeFile` reads a file and reports its mode. It resolves a relative path against the home directory that the caller gives. The fallback file is `$HOME/.config/evolve/gh-token`, not a path under the working directory.
- **Errors of the fallback.** A `LibSecret` with no reader answers `ErrItemMissing` and keeps the cause of the lookup. When the lookup and the file both fail, the error keeps `ErrItemMissing`, the cause of the lookup and the cause of the read.
- **Windows module.** `Get-StoredCredential` comes from the CredentialManager PowerShell module. A default Windows install has no such module, so the lookup answers `ErrItemMissing`. The target has each single quote doubled before it enters the script.
- **Injected runner.** Each realization takes a `Runner` function. A test feeds canned output, so no test touches a real keychain.
- **Explicit errors.** A missing, failed or empty item gives `ErrItemMissing`. A fallback file that others can read gives `ErrFileMode`. The report function gets a name and an error, never the token.
- **A cell is the opposite.** `ipcenv.CredentialIsolation` unsets `GH_TOKEN`. `TestCredentialSource_ACellEnvironmentHasNoSourceVariable` proves that no variable of a source is set in a cell, and that each one is unset.

## Stage

The stage is `shadow`. `Observe` calls a source and reports which source answered, with its error. It changes no push and no gh call. The host credential stays in use.

`WithCredentialProbe` of `internal/phases/ship/landing` runs one probe before each real push. A dry run and a refused push run no probe. The ship phase wires it: `cmd/evolve` sets `Config.CredentialSource` from `ship.HostCredentialSource`, and `wiredLanding` passes the probe. The probe writes one line to the ship stderr. `TestWiredLanding_ARealPushGivesOneCredentialReport` pins the ship half. `TestWireOrchestratorDeps_TheShipPhaseCarriesTheHostCredentialSource` pins the half in `cmd/evolve`.

The probe has a time limit of `credentialProbeTimeout` (5 seconds). A locked keyring or a keychain dialog can make a lookup wait. At the limit, the lookup stops, and the report line holds the deadline error. The push goes on. `TestObserveCredential_BoundsTheLookupByTheProbeTimeout` pins it. A failed lookup keeps the cause of the runner in the error chain, together with `ErrItemMissing`.

The `enforce` stage needs a verified shadow record. It is not part of this change.

## Pinned by

`TestCredentialSource_TheMacOSKeychainAnswersWithTheTokenOrAnExplicitError`, `TestCredentialSource_TheLinuxSourceReadsLibSecretThenAFileOnlyThePipelineReads`, `TestCredentialSource_TheWindowsCredentialManagerAnswersWithTheTokenOrAnExplicitError`, `TestForOS_PicksOneSourcePerPlatformAndRefusesTheRest` and `TestObserve_ReportsWhichSourceAnsweredAndItsError`.
