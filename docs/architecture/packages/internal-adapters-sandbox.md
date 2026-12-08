# internal/adapters/sandbox

> **Isolation ([ADR-0154](../adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md)).** The sandbox holds the read grants, the exec deny and the write fence of the agent cell (I-3, I-5, I-7). The spec of record: [llm-isolation.md](../llm-isolation.md).
>
> **Proposed (2026-12-04):** a remote peer compiles the same policy. It adds a deny of the peer key folder and of the peer ports, and seccomp and Landlock on Linux. The spec: [multi-host-peers](../multi-host-peers.md) §10.

## Purpose

`internal/adapters/sandbox` ports the OS-level sandboxing layer. It has two halves. The generators build the macOS `sandbox-exec` profile (SBPL) and the Linux `bwrap` argv from one `Config`. The probe measures if the host's sandbox binary actually applies. `confinement.go` is the single source of the confinement decision that the bridge launch path and the host preflight both consume. The package is ported from `scripts/cli_adapters/claude.sh`.

## Design

- `GenerateSBPL`, `GenerateBwrapArgv` and `BwrapPrefix` build the profile from the `Config` alone, so unit tests run on any host. The bwrap generator only reads the file system to check that a path exists. `BwrapPrefix` serves a caller that composes the inner argv later. `GenerateBwrapArgv` is the backward-compatible form.
- `Probe` checks the host for the binary and measures if it applies. It is cached once per process. The bridge's `ShouldWrap` and preflight therefore share one measured value, and the capability exec runs at most once.
- `Sandbox` is the runtime-dispatching `Exec` wrapper. It degrades to a plain exec with a stderr NOTE when the host has no sandbox binary.
- `DetectNested` and `ConfinementSatisfied` are the two halves of the confinement decision. `ShouldWrap` decides if to try the wrapper.
- `Config.ExecDenyPaths` and `Config.ExecDenyEnforce` hold the exec deny of I-3 ([llm-isolation.md](../llm-isolation.md) §7.1). At `enforce`, `writeExecDenyRules` denies the exec of each path and of `/usr/bin/sandbox-exec`. An exec by `sandbox-exec` itself stays allowed, so the launch of the cell goes through. When `ExecDenyEnforce` is false, the same rules allow the exec and report it.
- `Config.ExecDenyRoots` gets the same rules with `subpath`, so a deny covers each file under an install root. At `enforce`, `BwrapPrefix` ends with `--ro-bind /dev/null <path>` for each path and `--tmpfs <root>` for each root. The caller gives real paths, because an SBPL `literal` matches the real path of a file and not a symlink.
- `Config.ReadIsolation` holds the read rules of I-4 and I-5 ([llm-isolation.md](../llm-isolation.md) §8.5). `writeReadIsolation` writes them after the write denials and before `DenyReadPaths`, in this order:
  1. the guard of `RunsDir` and the guards of the home secrets;
  2. the grant of the own workspace and of each indexed path;
  3. the read and write guards of the raw output, and the write guards of `<ws>/inputs` and `PinnedFiles`.

   Each grant of an indexed path, and each path of `ReportOnly`, is an `allow` with a report and the message `evolve-cell=<tag> rule=grant.index` (`RuleGrantIndex`). The message has no `inv=` field, so no violation parser reads it. `ReportOnly` holds the indexed paths in the repo, such as a lesson. The repo grant already allows them, so the rule adds no scope. Its rules come first, before the guard of `RunsDir`, so each later guard and deny still wins. The bridge reads the reports into the access log of the cell context index ([cell-context-index.md](../cell-context-index.md) §8).

   Each guard carries the message `evolve-cell=<tag> rule=<rule> inv=<I4|I5>`. At `enforce` a guard is a `deny`, and otherwise an `allow` with a report. A guard of a home secret is a `deny` at `shadow` too. A read guard uses the operation `file-read-data`, and each grant names `file-read*` and `file-read-data`. A grant of `file-read*` alone does not reopen a path that a `file-read-data` deny closed (measured on macOS, 2026-10-26).
- `ReadIsolation.secretsDenied` is true when the cell has read isolation, that is at `shadow` and at `enforce`. The SBPL writer denies each secret entry at `shadow` (`writeReadIsolation` through `guardSecret`), and the run, raw and inputs rules stay behind `Enforce`. Pinned by `TestReadIsolation_ShadowDeniesTheSecretClass`.
- At `shadow` and at `enforce`, `bwrapReadIsolation` masks each secret file with `/dev/null` and mounts a `tmpfs` on each secret directory. It masks only an entry that exists, because a mount needs its target. Pinned by `TestSandboxWrap_ShadowMasksTheSecretClassOnLinux`.
- At `enforce`, `bwrapReadIsolation` mounts a `tmpfs` on `RunsDir` and binds the own workspace again. It binds each grant read-only (`--ro-bind-try`) and masks each raw file and secret file with `/dev/null`. It mounts a `tmpfs` on each raw and secret directory, and binds `<ws>/inputs` read-only. At `shadow` it adds only the secret masks, because `bwrap` has no report.
- `Config.ProtectedWriteSubpaths`, `Config.ProtectedWritePrefixes` and `Config.ProtectedWriteEnforce` hold the protected write rule of I-7 ([llm-isolation.md](../llm-isolation.md) §9.1). At `enforce`, `writeProtectedWriteRules` denies each write with `subpath` or `prefix`, after every write grant. When `ProtectedWriteEnforce` is false, the same match allows the write and reports it. At `enforce`, `bwrapProtectedWriteMasks` binds each protected path that exists read-only, before the exec masks. A prefix gets a bind for each file in its directory that starts with it.
- The signal rule `(allow signal (target same-sandbox))` under `(deny default)`, and `--unshare-pid` for `bwrap`, keep a `kill(-1)` of a cell inside the cell. `TestSandboxContract_KillMinusOneFromACellReachesNoHostProcess` pins both and runs no signal.
- `getenv` is injected. The detection is tested with a map, and it reads the bridge's request-local env chain in production.
- `Config.Messaging` (a `*MessagingScope`) holds the rules of agent messaging ([agent-messaging.md](../agent-messaging.md) §13, component M6). A nil scope adds no byte to the profile or the argv.
- A scope adds six rules as the last lines of the profile, after the protected write pass. The last matching rule wins. The rules deny read of the tree, allow read of its dispatch directory, deny write of the tree and allow write of its outbox. Two more rules deny write and read of the store prefix.
- `bwrapMessagingMasks` puts `--tmpfs` on the tree, binds the own dispatch read-only and the own outbox read-write, and puts `--tmpfs` on each store channel directory. The caller lists every existing `msg.*` channel directory, so the mask covers the same set as the prefix deny. The caller also makes the tree and the directories first.

## Invariants

- `HomeSecrets` is the one list of the secret paths below `$HOME` that a cell cannot read. It names no CLI rule: the login files of the families are listed, and the bridge decides which cell keeps its own. `guardSecret` emits a read deny and a write deny for each existing path. A missing path gets no rule on macOS and no mask on Linux.

- A nested-session hint is not a measured capability. It is not proof of outer confinement. `DetectNested` reports only a possible nested session. `CLAUDECODE_TYPE=host` marks the top-level host process. That process is not nested under another sandbox, so it can confine its children.
- `ShouldWrap`: a measured capability outranks session hints. An unchecked nested hint stays refused. Success here does not authorize an unwrapped launch, and it does not attest an outer sandbox.
- `ConfinementSatisfied` is fail-closed. Mode `off` is an explicit host opt-out and is never verified confinement. Any other mode is unsatisfied when the wrap did not apply, including unverified nested environments.
- A sampled parent-directory write denial cannot prove the profile's read and write policy. The optional preflight canary therefore does not waive the gate.
- The capability is measured because the env-var guess was wrong. In some nested macOS environments `sandbox_apply()` returns EPERM despite an available binary. The bridge had gated on the binary alone. `EVOLVE_SANDBOX=on` still wrapped under nested macOS and hung the claude REPL boot (exit 80).
- `CapabilityChecked` separates "measured incapable" from "never measured". An unmeasured caller keeps the legacy heuristic, so it behaves as it did before measurement existed.
- The capability exec has a timeout. A trivial confined `/usr/bin/true` returns quickly when the sandbox applies, and it fails fast when it cannot. The timeout keeps a pathological host from reintroducing the 80 s REPL-boot hang. A timeout means not capable. `WaitDelay` bounds the drain, so `Run` returns even when a grandchild holds the pipes.
- SBPL rule order matters, because a later rule overrides an earlier one for overlapping subpaths. The order follows bash. A deny on the repo, followed by per-path write allows, yields a read-only repo with cycle-specific write zones.
- In the bwrap prefix, a broad scratch grant such as `/tmp` must precede a read-only repository beneath it. Otherwise the later parent grant reopens the whole repo.
- Overlays on writable binds use `--ro-bind`, not `--ro-bind-try`. `--ro-bind-try` silently discards a mandatory restriction. Other CLI state dirs are re-bound with `--bind-try`, because not every host has every CLI directory. REPL boot can update auth, cache and config under HOME.
- A write grant that is missing at launch gets `--bind-try`, not `--bind`. The reason is that bwrap fails the whole launch when the source of a `--bind` does not exist. A grant that already exists keeps `--bind`, so a wrong path stays visible. The check is one `pathExists` call at wrap time. A path that disappears between the check and the mount still fails the launch.
- On Linux, bwrap does not mount a `--bind-try` source that is missing. Under the read-only repository, the cell cannot create that path. On macOS, SBPL lets the cell create the leaf when its parent exists. The two hosts therefore differ for a grant that the cell creates later.
- Network isolation comes from bwrap's namespace, not from allow and deny rules.

## Findings

- The pure generators cannot show that a profile applies on a given host. Only the measured probe can.
