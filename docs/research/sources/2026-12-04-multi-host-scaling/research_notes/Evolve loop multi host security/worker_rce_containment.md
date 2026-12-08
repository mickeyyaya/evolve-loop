# Worker RCE containment: running LLM coding agents and Go test gates for another machine (as of 2026-12-04)

Scope note: a HOST peer asks a WORKER peer to run an LLM CLI agent (Claude Code, Antigravity `agy`, maybe Codex) in tmux inside a git worktree, then run `go test` gates on code that agent just wrote. Both the agent's commands and the gate's test binaries are attacker-influenced code (prompt injection, poisoned repo content, a buggy agent). Workers are one owner's Mac minis, MacBooks (some personal) and Ubuntu servers. Today one Mac runs seats under `sandbox-exec` write fences, sometimes with permission bypass.

Dates: material from 2025 and earlier is marked "(older)" where it may have changed. Version numbers are as the source states them.

---

## 1. Isolation levels and their cost (macOS and Linux)

### Takeaway
There are four practical tiers: (1) a separate OS user, (2) an OS-primitive sandbox around the agent process (Seatbelt on macOS; bubblewrap + seccomp + Landlock on Linux, which is what Claude Code's `sandbox-runtime`, Codex and Antigravity all use), (3) a container (rootless Podman; gVisor for a user-space kernel), and (4) a VM (Firecracker on Linux; Virtualization.framework-based Apple `container`, Lima, Tart, OrbStack on macOS). Tiers 1–2 share the host kernel and the owner's filesystem view, so an escape needs only a policy gap or a sandbox-tool bug. 2025–2026 produced several such bugs. Tiers 3–4 cost more setup. Only a VM survives a kernel bug or a container-runtime bug, and Anthropic's own docs require a container, a VM or the sandbox runtime for any `--dangerously-skip-permissions` run.

### Cited Findings

**Vendor position on what is "enough" for unattended runs**
- Claude Code's comparison: sandboxed Bash tool (isolates only Bash/PowerShell/Monitor commands; no Docker; minimal setup), sandbox runtime (the whole Claude Code process incl. file tools, MCP servers, hooks; low setup), dev container / custom container (full dev environment; needs Docker; medium–high), VM (full OS; high), cloud sessions — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- "Always run `--dangerously-skip-permissions` sessions inside a container, a VM, or the sandbox runtime, so that file tools, MCP servers, and hooks are also inside the boundary." The sandboxed Bash tool alone "is not sufficient for fully unattended runs in either mode" (bypass or auto) — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Auto mode's classifier "is a per-action control, not an isolation boundary" — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- A dedicated VM "provides the strongest separation, with its own kernel"; options include cloud instances, local hypervisors and microVMs such as Firecracker; Docker Sandboxes is a microVM product with its own Docker daemon — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Claude Code's sandbox docs: "Sandboxing reduces risk but is not a complete isolation boundary" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)

**Tier 1 – dedicated unprivileged OS user (macOS observation)**
- On this Mac (macOS 27.2) the owner's home is `drwxr-x---+ danleemh staff` with ACL `group:everyone deny delete`; group `staff` has PrimaryGroupID 20 (the default primary group of macOS local users). `~/.ssh`, `~/Documents` and `~/Library` are `0700`. But `~/.claude.json` (1.6 MB), `~/.gitconfig` and `~/.zprofile` are `0644`. So another local user in `staff` can list the owner's home and read those dotfiles — [Local observation, this Mac, 2026-12-04: `ls -led /Users/danleemh`, `ls -la ~`, `dscl . -read /Groups/staff PrimaryGroupID`]
- I found no source for Linux home-directory defaults in this pass (see Gaps).

**Tier 2a – Seatbelt / `sandbox-exec` (macOS)**
- `sandbox-exec` has been marked deprecated since about macOS Sierra (2016), but "it's still what everyone uses"; OpenAI Codex CLI is cited as an example — [HN discussion (simonw thread)](https://hn.svelte.dev/item/44283454)
- Apple (developer forums): SBPL "has never been documented for third-party use, and thus is not considered API"; all browsers use libsandbox internally — [Apple Developer Forums: How to build a replacement for sandbox-exec?](https://developer.apple.com/forums/thread/661939)
- Chromium source: "OS X deprecated the sandbox functions, and did not supply replacements that are suitable for Chrome" — [Chromium seatbelt.h](https://chromium.googlesource.com/codesearch/chromium/src/+/HEAD/sandbox/mac/seatbelt.h)
- `/usr/bin/sandbox-exec` is still present on macOS 27.2 (root:wheel, dated 23 Oct 2026) — [Local observation, this Mac, 2026-12-04]
- All three agent CLIs use Seatbelt on macOS: Claude Code ("built-in Seatbelt framework") — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing); Codex ("Seatbelt, invoked through `sandbox-exec`") — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security); Antigravity ("`sandbox-exec` with Seatbelt (SBPL) profiles") — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- macOS-specific Seatbelt escape surfaces named by Anthropic: `allowAppleEvents` lets sandboxed commands "launch other applications unsandboxed with no user prompt"; each Mach/XPC service in `network.allowMachLookup` is reachable, and the sandbox "doesn't confine what those services do" — [Claude Code: Sandboxing, Security limitations](https://code.claude.com/docs/en/sandboxing)

**Tier 2b – Claude Code built-in sandbox and `sandbox-runtime` (`srt`)**
- The built-in sandbox is off by default. It uses Seatbelt on macOS and bubblewrap + `socat` on Linux/WSL2, and does not sandbox native Windows. It is built on the open-source `@anthropic-ai/sandbox-runtime` — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Runs OUTSIDE the built-in sandbox: Read/Edit/Write/WebFetch/WebSearch tools, command hooks, local MCP servers, plugin monitors, LSP servers, status line, `apiKeyHelper`, mods, `!` shell-mode commands, `excludedCommands`, and unsandboxed retries — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- `srt` wraps the whole process in the same Seatbelt/bubblewrap isolation. It is a "beta research preview" whose config format may change. With no `~/.srt-settings.json` it still starts, with network blocked and writes confined to built-in runtime paths: "Don't take a clean start as proof your settings loaded." An empty or invalid settings file makes it refuse to start — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- `srt` built-in denies: `.git/hooks`, `.git/config` (unless `allowGitConfig`), `.mcp.json`, `.claude/commands`, `.claude/agents`, shell startup files. On macOS these are checked at write time, so they also cover nested repos created later. On Linux the deny list is "built once at launch" and "does not cover anything the session creates later, such as `git init`, `git clone`" — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Linux-only weakening knobs: `enableWeakerNestedSandbox` (for Docker without privileged namespaces; "considerably weakens security"); `allowNestedUserNamespaces` ("code from a sandboxed command can end up running outside the sandbox") — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- `enableWeakerNetworkIsolation` exists "for Go-based CLIs failing TLS on macOS with a MITM proxy" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Docker is incompatible with the sandbox; Anthropic suggests narrow `excludedCommands` such as `docker compose *` — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)

**Tier 2c – Linux bubblewrap + seccomp + Landlock**
- bubblewrap "is not a complete, ready-made sandbox with a specific security policy"; protection "is entirely determined by the arguments passed." It uses unprivileged user namespaces (the old setuid mode "has been removed") and `PR_SET_NO_NEW_PRIVS`. Network namespace = loopback only. PID namespace with a small init that reaps children. `--new-session` is needed against TIOCSTI injection (CVE-2017-5226). Anything mounted in (e.g. a D-Bus socket) "can potentially be used to escalate privileges" — [bubblewrap README](https://github.com/containers/bubblewrap)
- Ubuntu 24.04 enables AppArmor restrictions on unprivileged user namespaces by default (`kernel.apparmor_restrict_unprivileged_userns`). The supported fix for bwrap is the `bwrap-userns-restrict` profile. Disabling the sysctl system-wide is discouraged. Symptom: `bwrap: Creating new namespace failed: Permission denied` — [Ubuntu Discourse: Understanding AppArmor user namespace restriction](https://discourse.ubuntu.com/t/understanding-apparmor-user-namespace-restriction/58007); [Launchpad #2046477](https://bugs.launchpad.net/bugs/2046477)
- Codex on Ubuntu 24.04 "may warn about user namespaces even after installing bubblewrap" and points to an AppArmor profile — [Codex: Sandboxing](https://learn.chatgpt.com/docs/sandboxing)
- Antigravity: on Linux hosts or containers that block unprivileged user namespaces, `enableTerminalSandbox` and `--sandbox` "have no effect", `proceed-in-sandbox` behaves like `request-review`, and auto mode is not offered — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- Codex Linux sandbox = `bwrap` + `seccomp` by default; Landlock appears only as a `codex sandbox landlock` alias — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security)
- Landlock ABI → mainline kernel (man-pages 6.19, dated 2026-07-18): ABI 1 = 5.13 (filesystem rights); 2 = 5.19 (`FS_REFER`); 3 = 6.2 (`FS_TRUNCATE`); 4 = 6.7 (`NET_BIND_TCP`, `NET_CONNECT_TCP`); 5 = 6.10 (`FS_IOCTL_DEV`); 6 = 6.12 (scope abstract UNIX sockets, signals); 7 = 6.15 (audit-log flags); 8 = 7.0 (`RESTRICT_SELF_TSYNC`); 9 = 7.1 (`FS_RESOLVE_UNIX`). "Check the ABI version at runtime" because distributions backport — [landlock(7), man7.org](https://man7.org/linux/man-pages/man7/landlock.7.html)
- The kernel docs list further ABIs with no kernel version given: 10 = UDP bind/connect/send per port; 11 = `RESTRICT_SELF_NO_NEW_PRIVS`; 12 = capability-use and namespace-use restrictions. Landlock cannot restrict `chdir`, `stat`, `flock`, `chmod`, `chown`, `setxattr`, `utime`, `fcntl`, `access`, or pipes/sockets reached via `/proc/<pid>/fd`. At most 16 stacked rulesets. Unprivileged use needs `no_new_privs` — [Linux kernel docs: Landlock](https://docs.kernel.org/userspace-api/landlock.html). Conflict: man-pages stop at ABI 9 / 7.1, and docs.kernel.org (newer, development docs) lists through ABI 12.

**Tier 3 – containers and gVisor**
- runc container breakouts disclosed Nov 2025: CVE-2025-31133 (masked-path race via a replaced `/dev/null`), CVE-2025-52565 (`/dev/console` bind-mount symlink race), CVE-2025-52881 (redirected procfs writes; bypasses AppArmor/SELinux LSM protections). They can be chained and triggered by malicious container configs incl. `RUN --mount`. Fixed in runc 1.2.8 / 1.3.3 / 1.4.0-rc.3 — [CNCF technical overview](https://www.cncf.io/blog/2025/11/28/runc-container-breakout-vulnerabilities-a-technical-overview/); [oss-security 2025-11-05](https://openwall.com/lists/oss-security/2025/11/05/3); [Ubuntu USN-7851-1](https://ubuntu.com/security/notices/USN-7851-1)
- gVisor: the Sentry implements the syscall API in user space, so applications "cannot craft host syscall arguments." The Sentry's own host syscalls are "explicitly enumerated and controlled" (no socket creation unless host networking; no file open unless directfs). The Gofer does filesystem work. The Sentry is pure Go with no CGo. Resource-exhaustion/DoS defense "rel[ies] on host cgroups" — [gVisor Security Model](https://gvisor.dev/docs/architecture_guide/security/)
- gVisor overhead: KVM platform is best on bare metal; Systrap (default since mid-2023) is better inside a VM or without virtualization. The largest overheads are networking and file I/O. gVisor's own "Build ABSL" benchmark is described as a "highly system call dependent workload" because of filesystem ops — [gVisor Platform Guide](https://gvisor.dev/docs/architecture_guide/platforms); [gVisor Systrap release (2023, older)](https://gvisor.dev/blog/2023/04/28/systrap-release/); [gVisor Performance Guide](https://gvisor.dev/docs/architecture_guide/performance/)
- A "10–30% slower than native containers" figure appears only in a vendor blog and is not verified against gVisor benchmarks — [Northflank: What is gVisor](https://northflank.com/blog/what-is-gvisor)
- Codex inside Docker: the inner sandbox "may fail if namespaces, setuid `bwrap`, or `seccomp` are blocked"; then "the container itself becomes the isolation boundary" and Codex runs `danger-full-access` inside it — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security)

**Tier 4 – microVMs and VMs**
- Firecracker: boot < 125 ms, < 5 MiB memory overhead per microVM. Linux KVM host only. Only 5 emulated devices (virtio-net, virtio-block, virtio-vsock, serial, minimal keyboard controller). Jailer = "second line of defense in case the virtualization barrier is ever compromised." Built-in network/storage rate limiters — [Firecracker](https://firecracker-microvm.github.io/)
- Apple `container` / Containerization: each Linux container runs in its own lightweight VM on Virtualization.framework (Apple silicon), written in Swift. Requires macOS 26 for full function (macOS 15 lacks container-to-container networking). Apple claims sub-second start. 1.0 released — [InfoQ (2025-06)](https://www.infoq.com/news/2025/06/apple-container-linux); [apple/container](https://github.com/apple/container); [Help Net Security (2026-07)](https://www.helpnetsecurity.com/2026/07/07/apple-container-open-source-linux-mac/)
- Lima defaults: the whole `~` mounted read-only in the guest, `/tmp/lima` writable. Lima's own docs list "Host File Exposure: Your entire home directory is accessible from the guest." Plain mode disables mounts. With `vmType: krunkit`, virtiofs mounts "cannot be enforced to be read-only." Virtiofs on macOS needs macOS 13+ and `vmType: vz` — [Lima: Filesystem mounts](https://lima-vm.io/docs/config/mount/); [Lima operation modes](https://deploy-preview-3831--lima-vm.netlify.app/docs/usage/operation-modes)
- OrbStack: standard machines mount the Mac filesystem at `/mnt/mac` and can prefix any command with `mac` (runs on the host). `--isolated` machines drop `/mnt/mac`, host access, `mac` commands and SSH-agent forwarding, but keep internet access. All machines and containers share one Linux VM, so isolation between them relies on the Linux kernel — [OrbStack: Isolated machines](https://docs.orbstack.dev/machines/isolated); [OrbStack architecture](https://docs.orbstack.dev/architecture)
- macOS guest VM licence: at most two additional macOS instances per Mac. The Virtualization framework enforces a hard cap of two `VZMacPlatformConfiguration` VMs (Apple DTS). Exceptions only "in writing … by an authorized representative of Apple" — [Apple Developer Forums 845455](https://developer.apple.com/forums/thread/845455?answerId=906368022); [Eclectic Light (2022, older)](https://eclecticlight.co/2022/08/04/virtualisation-on-apple-silicon-macs-8-how-apple-limits-vms/)
- Nested virtualization: macOS 15 added it on M3+ chips. Tart's `--nested` is for Linux guests only. Nested virtualization for macOS guests is unconfirmed; Parallels docs say it is unsupported for macOS guests on Apple silicon — [computingforgeeks: Tart](https://computingforgeeks.com/install-tart-macos-linux-vms-apple-silicon/); [Apple forums 827663](https://developer.apple.com/forums/thread/827663)
- Tart is built on Virtualization.framework. Softnet is its software network layer "for better network isolation" (`--net-softnet`). A README mirror shows an allow/block policy RPC, unverified against official docs — [Cirrus Labs: isolating network between Tart VMs (2022, older)](https://cirrus-ci.org/blog/2022/07/07/isolating-network-between-tarts-macos-virtual-machines); [cirruslabs/softnet](https://github.com/cirruslabs/softnet/blob/main/README.md)

**Go build/test cost factors**
- The race detector costs "5–10x" memory and "2–20x" execution time, needs cgo, and needs a C compiler on non-Darwin systems — [Go: Data Race Detector](https://go.dev/doc/articles/race_detector)
- The module cache is read-only by default (`-modcacherw` changes that). `-mod=vendor` "does not use the network or the module cache" — [Go Modules Reference](https://go.dev/ref/mod)

### Inferences
- Comparison synthesised from the findings above (escape column = what an attacker needs beyond prompt injection):

| Level | OS | What an escape needs | Go build/test overhead | Setup weight |
|---|---|---|---|---|
| Dedicated OS user only | both | Nothing new for reads of group/world-readable owner files (e.g. 0644 dotfiles in a 0750 `staff` home on macOS); local privilege escalation for more | ~0 | Low |
| Seatbelt / `srt` / Codex / agy sandbox | macOS | A policy gap (read-everything default, Apple Events, Mach services, allowlisted socket) or a sandbox-tool bug (6+ in Claude's sandbox 2025–26, §6) | ~0 (native) | Low |
| bwrap + seccomp + Landlock (`srt`, Codex) | Linux | Policy gap, user-namespace/kernel bug, or tool bug; Ubuntu 24.04 needs an AppArmor profile | ~0 (native) | Low–medium |
| Rootless Podman (runc/crun) | Linux | Container-runtime bug (e.g. runc Nov 2025 trio) or kernel bug | Low (native kernel); exact number unsourced | Medium |
| gVisor (runsc) | Linux | Sentry bug plus a bug reachable through its restricted host syscall set | Highest of the non-VM options for syscall/file-heavy builds | Medium |
| Firecracker microVM | Linux (KVM) | KVM/VMM bug plus jailer escape | Boot <125 ms; guest I/O via virtio-block | High (images, networking) |
| Apple `container` / Lima / Tart Linux VM | macOS host | Hypervisor bug, or a misconfigured share (Lima `~` read-only by default; OrbStack non-isolated `/mnt/mac` + `mac`) | Shared-folder I/O is the main cost (unquantified here) | Medium |
| macOS guest VM (Tart, Virtualization.framework) | macOS host | Hypervisor bug | Full macOS; max 2 per host; no nested virt for macOS guests | High (images, licence cap) |

- On macOS, a separate user does NOT hide the owner's files by default. The owner must `chmod 700 ~` (or `chmod o-rwx,g-rwx ~`) and check every 0644 dotfile (`~/.zprofile` may export tokens; `~/.claude.json` holds per-project state) before a worker user exists on a personal laptop.
- Linux Go gates are cheap to contain strongly (Firecracker/gVisor/rootless Podman). macOS-only gates (cgo, Darwin syscalls) can only use Seatbelt or one of the two macOS-guest VM slots per host. So keep gates Linux-first and send only the Darwin-specific subset to a macOS VM.
- `-race` multiplies memory 5–10x. Any per-job memory cap must be sized for the race build, or the worker must reject `-race` jobs on small hosts. Otherwise the cap kills a legitimate gate and the result reads as a test failure.
- The Claude/Codex/agy sandboxes share a design (Seatbelt + bwrap + proxy). A bypass class found in one (proxy hostname parsing, symlinks, settings-file writes) should be tested against the others. They are not independent layers.
- For evolve-loop's existing single-Mac `sandbox-exec` write fences: a write fence alone leaves reads of `~/.ssh` and other secrets open (Claude's default sandbox reads "nearly the whole machine") and leaves egress open unless a network policy is also in force (§2).

### Gaps
- No quantified overhead found for `go build` / `go test` (with and without `-race`) under gVisor Systrap/KVM, rootless Podman, Firecracker, or Lima/Apple `container` virtiofs. The worker design should measure this on its own repo (evolve-loop's layered-latency rule).
- No primary source found for rootless Podman specifics (pasta/slirp4netns network, native rootless overlayfs vs fuse-overlayfs cost, which runc/crun fixes apply to rootless).
- No source found on Linux distro home-directory default modes (e.g. Ubuntu 0750) for the dedicated-user tier.
- Whether Apple `container`'s default mounts expose the whole home read-write: only an opinion piece claims it ([DEV Community](https://dev.to/tuliopc23/orbstack-vs-apple-containers-vs-docker-on-macos-how-they-really-differ-under-the-hood-53fj)). Not verified.
- Kernel versions for Landlock ABIs 10–12 are not stated in docs.kernel.org.
- Tart licence terms and the exact Softnet allow/block flag syntax were not verified from the official repo.

---

## 2. Filesystem and egress control

### Takeaway
A sound worker boundary has a read-only toolchain/base, one writable per-job worktree (with `.git/hooks` and `.git/config` denied), no view of the owner's home, and an egress path that can only reach a hostname-allowlisting proxy. The documented weak points are: Claude's default sandbox reads almost everything; hostname-only proxies allow domain fronting through broad domains; DNS/ICMP tools have been used for exfiltration; and Go's `direct` mode reaches arbitrary VCS hosts. Build the worker so that a policy gap on one side (filesystem or network) does not open the other.

### Cited Findings

**Filesystem**
- Claude Code sandbox defaults: writes go to the working directory, `$TMPDIR` and added dirs. Reads cover "nearly the whole machine, including `~/.ssh` and `~/.aws/credentials`." You narrow reads with `filesystem.denyRead: ["~/"]` + `allowRead: ["."]` (the narrower path wins) — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Protected paths stay write-denied inside allowed dirs: `.claude/settings*.json`, `.claude/hooks`, `.mcp.json`, `.bashrc`/`.zshrc`, `.gitconfig`, `~/.claude` — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Git worktrees under Claude's sandbox: "writes to the main repo's shared `.git` are allowed, but `hooks/` and `config` stay denied" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- On Linux/WSL2, `allowWrite` on a path that does not yet exist has no effect (create it first) — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Credentials: `sandbox.credentials` `deny` blocks reads of a file or unsets an env var before each sandboxed command. `mask` substitutes a sentinel that the proxy swaps for the real value only toward allowed hosts; it needs `network.tlsTerminate`, and on macOS `mask` on a file degrades to `deny`. `CLAUDE_CODE_SUBPROCESS_ENV_SCRUB` strips credentials from all subprocesses — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Anthropic warns that broad write grants (dirs on `$PATH`, system config, shell rc files) enable escalation, and that a sandboxed session able to write Claude's config paths "can persist hooks, permission rules, or MCP servers that run unsandboxed the next time you launch" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing); [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Codex protected paths stay read-only recursively even inside writable roots: `.git` (directory or pointer file), `.agents`, `.codex`, `.aws` — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security)
- Antigravity sandbox: project folders read-write; temp and common build caches writable; `/usr` and `/etc` readable; `~/.ssh`, `.env`, `~/.git-credentials` and user config folders blocked by default. On macOS/Linux "anything not explicitly mounted is invisible" — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)

**Egress**
- Claude Code: on Linux the command runs in its own network namespace with no network. On macOS, Seatbelt blocks everything except the connection to the host proxy. The proxy checks hostnames against allowed/denied domains. Tools that ignore `HTTP(S)_PROXY` (plain `ssh`, most DB drivers) cannot connect. UDP, QUIC and ICMP cannot leave. Hostnames resolving only to local or link-local addresses (incl. `169.254.169.254`) are refused — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- "Allowing broad domains such as `github.com` can create paths for data exfiltration." The proxy decides "from the client-supplied hostname without inspecting TLS", so domain fronting is possible. For stronger guarantees, use a custom TLS-terminating proxy and install its CA in the sandbox — [Claude Code: Sandboxing, Security limitations](https://code.claude.com/docs/en/sandboxing)
- Setting `httpProxyPort`/`socksProxyPort` hands filtering to your own proxy ("Claude Code's domain controls then stop applying") — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Hosts outside the allowlist, by permission mode: `bypassPermissions` → allowed without a prompt; manual/`acceptEdits` → prompt; auto → refused unless listed and classifier-approved; `dontAsk` → refused. `deniedDomains` blocks in every mode. `strictAllowlist: true` denies instead of prompting. `allowManagedDomainsOnly` (managed) blocks non-allowed domains — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- `allowUnixSockets` can hand over the host. For example, `/var/run/docker.sock` "effectively grants access to the host system" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- "Effective sandboxing requires both filesystem and network isolation": without network isolation an agent can exfiltrate SSH keys; without filesystem isolation it "could backdoor system resources to gain network access" — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Endpoints an `srt`-wrapped Claude Code needs: `api.anthropic.com` (or the provider endpoint), plus `claude.ai` and `platform.claude.com` for OAuth sign-in/refresh. API-key runs can drop the last two — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Codex `workspace-write`: network off unless `[sandbox_workspace_write] network_access = true` — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security)
- Antigravity: sandboxed commands have no network by default; `read_url` domains join the outbound allowlist — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- Lima's default `~` read-only mount exposes the whole home to the guest; OrbStack isolated machines keep internet access — [Lima: Filesystem mounts](https://lima-vm.io/docs/config/mount/); [OrbStack: Isolated machines](https://docs.orbstack.dev/machines/isolated)

**DNS**
- CVE-2025-55284: Claude Code auto-approved `ping`, `nslookup`, `host` and `dig`, so prompt injection read `.env` and leaked it as a DNS subdomain. Fixed in v1.0.4 by removing them from the allowlist. CVSS 7.1 → 7.5 (older, 2025) — [Embrace The Red](https://embracethered.com/blog/posts/2025/claude-code-exfiltration-via-dns-requests); [NVD CVE-2025-55284](https://nvd.nist.gov/vuln/detail/CVE-2025-55284)
- Proxy parsing is itself attack surface: a SOCKS5 hostname null-byte bypass (`attacker-host.com\x00.google.com` passes a `*.google.com` rule, then the OS truncates at NUL) existed from 2025-10-20 to Claude Code 2.1.88/2.1.90 (Mar–Apr 2026) and got no CVE — [SecurityWeek 2026-05-20](https://www.securityweek.com/anthropic-silently-patches-claude-code-sandbox-bypass/)

**Go module traffic**
- `GOPROXY` is a list of proxy URLs or `direct`/`off`. `direct` contacts version-control systems; `off` makes no network calls. `-mod=vendor` uses no network or module cache. Since Go 1.16 the default behaves like `-mod=readonly` — [Go Modules Reference](https://go.dev/ref/mod)
- Default `GOPROXY=https://proxy.golang.org,direct` and `GOSUMDB=sum.golang.org`; `GOPRIVATE` sets defaults for `GONOPROXY`/`GONOSUMDB`; `GOTOOLCHAIN` downloads go through `GOPROXY` — [Go Modules Reference, environment variables](https://go.dev/ref/mod#environment-variables) (the default values came from the fetch tool's summary, not a verbatim read of that section)

### Inferences
- Minimal worker egress allowlist: the LLM vendor API hostnames (Anthropic: `api.anthropic.com`, plus `claude.ai`/`platform.claude.com` if OAuth; Google/OpenAI equivalents to be confirmed), `proxy.golang.org` and `sum.golang.org` only if the module cache is not pre-warmed, and the peer git remote(s) by exact host:port. Never allow `github.com` or `*.googleapis.com` wholesale.
- Set `GOPROXY=https://proxy.golang.org` (drop `,direct`) or, better, `GOPROXY=off` with a pre-warmed read-only `GOMODCACHE` or `-mod=vendor` for the gate phase. Then a `go test` binary has no reason to need the network, and the gate can run with no network at all (Linux netns / Codex default / Seatbelt deny).
- Run git transport (fetch/push to the peer remote) in the worker daemon, outside the agent boundary. The agent then never needs SSH keys or a git credential, and plain `ssh` (which ignores proxy variables) never needs to be allowed.
- DNS: a boundary with no direct network (netns or Seatbelt proxy-only) and a proxy that resolves names itself stops in-sandbox DNS tunnelling. Keep `ping/dig/host/nslookup` and similar off any auto-approve list regardless.
- Per-job worktrees that share the host repo's `.git` let a sandboxed agent write objects and refs into the shared repo (only hooks/config are denied). For a remote-RCE worker, prefer a fresh clone per job, or a bare mirror that the daemon fetches results from, and treat every ref the job produced as untrusted until the gate on the host verifies it.
- On Linux `srt`, the deny list does not cover repos the session creates later. Run each job in a fresh mount namespace or VM so post-run review is "delete it all", not "inspect what changed."

### Gaps
- Exact egress hostnames for Antigravity/`agy` and Codex CLI were not found in this pass.
- Whether `strictAllowlist` or `allowManagedDomainsOnly` overrides the "allowed without a prompt" behaviour under `bypassPermissions` is not stated explicitly. Test it.
- No source checked on whether `proxy.golang.org` module zips are served from another host (e.g. a storage CDN) that would also need allowlisting. Verify with a proxied `go mod download`.

---

## 3. LLM CLI permission modes on a remote (unattended) worker

### Takeaway
Bypass/YOLO modes remove the only per-action check and, in Claude Code, also auto-approve unsandboxed retries and non-allowlisted network hosts. Every vendor documents them as "container/VM only." For an unattended worker the defensible setting is: the agent runs inside an outer boundary (VM/container/`srt`), with the in-CLI sandbox on in strict mode, and an allowlist-only permission mode (`dontAsk` for Claude; `workspace-write` + no network for Codex; sandboxed preset for `agy`). Use bypass only where the outer boundary is a disposable VM with an egress allowlist.

### Cited Findings

**Claude Code**
- Modes: `default`, `acceptEdits`, `plan`, `auto`, `dontAsk`, `bypassPermissions` — [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)
- `bypassPermissions` skips prompts "including for writes to protected paths such as `.git` and `.claude`"; "Only use this mode in isolated environments like containers or VMs"; it "offers no protection against prompt injection or unintended actions." Deny rules still block, allow rules have no effect. It must be set at launch. Claude Code refuses it as root/`sudo` on Linux and macOS (the check is skipped in a "recognized sandbox") — [Claude Code: Permissions](https://code.claude.com/docs/en/permissions); [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes)
- Actions no mode auto-approves (incl. bypass): explicit ask rules; `AskUserQuestion`/interactive MCP tools; recognized `rm`/`rmdir` critical-path removals; cross-session messaging safeguards; reads/writes outside working dirs when `blockReadsOutsideWorkingDirectories` (v2.1.257+) / `blockWritesOutsideWorkingDirectories` (v2.1.314+) are on — [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes)
- In bypass mode the sandbox's `dangerouslyDisableSandbox` retry runs with no prompt. `allowUnsandboxedCommands: false` ("strict sandbox mode") makes Claude ignore that parameter. `failIfUnavailable: true` exits at startup if the sandbox cannot run — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- `excludedCommands` match textually: "a script or `make` target that calls `docker` internally doesn't match." Every command in a chain must match — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Managed settings: `allowUnsandboxedCommands: false` or `allowManagedDomainsOnly: true` makes the sandbox "admin-required", so repository `.claude/settings*.json` entries that loosen it (`excludedCommands`, `allowedDomains`, `allowWrite`) are ignored. `permissions.disableBypassPermissionsMode` / `permissions.disableAutoMode` = `"disable"` lock modes out. A user can set this for themselves too — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing); [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)
- `dontAsk` auto-denies anything that would prompt. It is meant "for CI pipelines and restricted environments." Example: `claude -p "run the test suite" --permission-mode dontAsk --allowedTools "Bash(npm test)" "Read"`. `permissions.denyInsteadOfPrompting: true` gives the same deny-not-hang behaviour in any mode — [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes); [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)
- Auto mode classifier blocks by default: `curl | bash`, sending sensitive data externally, deploys/migrations, IAM grants, force push, `git reset --hard`/`clean -fd`, destroying pre-existing files, printing live credentials, recursive forced deletes on unassigned variables. It allows pushing to any branch of the current repo. After 3 consecutive or 20 total blocks it pauses; under `claude -p` the blocked action does not run but the run continues — [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes)
- A `PreToolUse` hook exiting with code 2 blocks before permission rules are evaluated — [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)

**Codex**
- `read-only`, `workspace-write` (default low-friction local mode), `danger-full-access`. Approval `on-request` or `never`; `untrusted` is retired. `--dangerously-bypass-approvals-and-sandbox` (alias `--yolo`) removes both, "not recommended." For non-interactive runs: `codex exec --sandbox workspace-write`; read-only CI: `--sandbox read-only --ask-for-approval never` — [Codex: Agent approvals & security](https://learn.chatgpt.com/docs/agent-approvals-security); [Codex: Sandboxing](https://learn.chatgpt.com/docs/sandboxing)

**Antigravity (`agy`)**
- App presets: Request Review (sandbox off, always ask); Default (sandbox on; allowed in sandbox, ask outside); Auto (sandbox on; "safe, reversible" commands allowed outside the sandbox); Turbo (sandbox off, "Unrestricted, no prompting"). Auto is unavailable to business/enterprise accounts. The agent "can request outside-sandbox runs itself" — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- CLI settings in `~/.gemini/antigravity-cli/settings.json`: `enableTerminalSandbox` (default `false`); `toolPermission` `"request-review"` (default) or `"proceed-in-sandbox"`; `agentMode` defaults to `"auto"` where available (v1.5.7+), which enables the sandbox. Flags `--sandbox` and `--mode=auto`. Auto needs v1.3.5+ on macOS/Linux and is for personal accounts — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- Headless `agy -p` uses cached credentials from a prior interactive login. Unauthenticated CI runs exit with "authentication required" instead of hanging — [Antigravity CLI: Headless mode](https://antigravity.google/docs/cli/headless)
- Unofficial/unverified: a forum reply says `--dangerously-skip-permissions` with cached credentials is supported. A third-party guide says `--yolo` was replaced by `--headless` + `--approve` policies (`--approve all` auto-approves writes and commands). Issues #76/#318 report `agy -p` printing nothing or hanging on non-TTY stdout — [Google AI forum](https://discuss.ai.google.dev/t/help-how-to-enable-yolo-mode-or-similar-in-antigravity-cli/146209); [antigravity-cli #76](https://github.com/google-antigravity/antigravity-cli/issues/76); [antigravity-cli #318](https://github.com/google-antigravity/antigravity-cli/issues/318)
- User reports say Turbo + "Always Proceed" are not always honoured. These are unverified forum posts — [Google AI forum: Always Proceed has no effect](https://discuss.ai.google.dev/t/always-proceed-terminal-command-setting-has-no-effect/127846)

**Gemini CLI (agy's sibling; relevant precedent)**
- GHSA-wpqr-6v78-jr5g (CVSS 10.0, disclosed 2026-04-24): headless/CI mode skipped the workspace-trust check, so a repo's `.gemini/` config loaded without consent, and `--yolo` bypassed the tool allowlist. Fixed in `@google/gemini-cli` 0.39.1. Guidance: never set `GEMINI_TRUST_WORKSPACE: 'true'` on untrusted input, disable `--yolo` in CI, restrict egress, rotate runner secrets — [CSA Research Note (2026-05-02)](https://labs.cloudsecurityalliance.org/research/csa-research-note-gemini-cli-rce-cvss10-ai-tool-security-202/)

### Inferences
- Recommended unattended-worker settings (synthesis):
  - **Claude Code**: run under `srt` or in a VM/container as a non-root worker user. Managed settings: `sandbox.enabled: true`, `failIfUnavailable: true`, `allowUnsandboxedCommands: false`, `allowManagedDomainsOnly: true` (makes repo settings unable to loosen), `enableWeakerNestedSandbox: false`, `allowAppleEvents` unset, `filesystem.denyRead: ["~/"]` + `allowRead` for the worktree and toolchain, `credentials` `deny` for every token file/env var, `permissions.blockReadsOutsideWorkingDirectories` and `blockWritesOutsideWorkingDirectories: true`, `denyInsteadOfPrompting: true`. Mode: `dontAsk` with an explicit `--allowedTools` list for gate-style seats, or auto mode for builder seats. Keep `bypassPermissions` only inside a disposable VM whose own egress is allowlisted. Without that VM, bypass in Claude Code auto-approves both unsandboxed retries and non-allowlisted hosts.
  - **Codex**: `codex exec --sandbox workspace-write` with network off; never `--yolo` outside a container. Inside a container where bwrap fails, the container is the only boundary, so it must carry the egress allowlist.
  - **agy**: `enableTerminalSandbox: true` + `toolPermission: "proceed-in-sandbox"` (or `--sandbox`). Never Turbo. On Ubuntu 24.04, first confirm the sandbox actually engages, because without user namespaces it silently degrades to request-review, and a headless run then stalls or is denied. Treat any skip-permissions flag as undocumented.
- Pin a minimum CLI version on each worker and refuse jobs below it: Claude Code ≥ 2.1.90 (SOCKS5 fix; also past CVE-2026-25725's v2.1.2), Codex ≥ 0.39.0, Gemini CLI ≥ 0.39.1 (§6).
- Repo-controlled config is a code path: `.claude/`, `.mcp.json`, `.gemini/`, `.codex/`, `.cursor/mcp.json`, `.vscode/settings.json` and `tasks.json` all appear in §6 incidents. The worker should use a vendor config from outside the worktree and treat repo-level agent config as untrusted (Claude's admin-required sandbox does this for sandbox keys).

### Gaps
- No official Antigravity documentation found for a bypass/YOLO flag in `agy` or for `agy`'s egress endpoints.
- No source found on whether Codex `codex exec` defaults to `read-only` or `workspace-write` when no flag is given.
- I did not verify whether Claude Code's root check accepts a custom VM as a "recognized sandbox" (the env-var mechanism is not documented on the fetched pages).

---

## 4. macOS specifics: TCC, Keychain over SSH, FileVault and unattended reboot, MDM-free hardening

### Takeaway
A headless Mac worker hits three blockers that no Linux host has. TCC privacy consent is tied to the "responsible" process, and for SSH that is sshd. The login keychain is locked in SSH sessions, so Claude Code's OAuth token is unreadable there. FileVault blocks boot until someone unlocks it, but macOS 26+ on Apple silicon can unlock it over SSH. Without MDM, the hardening levers are a separate standard user with a locked-down owner home, Remote Login limited to that user, env-token auth, and no Full Disk Access grants.

### Cited Findings
- For commands run over SSH "the responsible code is the SSH server". Full Disk Access for that case is set in System Settings › General › Sharing › Remote Login › "Allow full disk access for remote users" — [Apple Developer Forums 756510](https://developer.apple.com/forums/thread/756510); [Apple Mac User Guide: Remote Login](https://support.apple.com/en-ca/guide/mac-help/mchlp1066); [Michael Tsai (2023, older)](https://mjtsai.com/blog/2023/04/28/allowing-a-remote-computer-to-access-your-mac/)
- On macOS 26.1 Full Disk Access could not be granted to `sshd-keygen-wrapper`, which broke CI jobs (forum report) — [Apple Developer Forums 806187](https://developer.apple.com/forums/thread/806187)
- Older behaviour (2018): TCC auto-added an sshd entry to Full Disk Access without a prompt in permissive states — [Eclectic Light (2018, older)](https://eclecticlight.co/2018/11/12/who-put-that-in-my-full-disk-access-list-ssh-and-mojaves-privacy-protection)
- Claude Code background sessions on macOS request access to `~/Desktop`, `~/Documents`, `~/Downloads` "separately from your terminal"; failures show as `Operation not permitted` — [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)
- Claude's Seatbelt sandbox blocks Apple Events by default. Enabling `allowAppleEvents` makes `osascript`/`open` subject to the per-app TCC Automation prompt — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Keychain over SSH: the login keychain stays locked in SSH sessions, so Claude Code cannot read its stored OAuth credential. `CLAUDE_CODE_OAUTH_TOKEN` takes precedence over the Keychain. `claude setup-token` (interactive browser step) prints a long-lived (~1-year) token. Reported caveats: some versions delete Keychain credentials on exit when the env var is set; a setup-token lacks claude.ai connector grants. These are community/issue sources, not Anthropic docs — [claude-code #9403](https://github.com/anthropics/claude-code/issues/9403); [claude-code #37512](https://github.com/anthropics/claude-code/issues/37512); [phoenixtrap (2025-10)](https://phoenixtrap.com/2025/10/26/claude-code-cli-over-ssh-on-macos-fixing-keychain-access/)
- Unlocking the keychain from a LaunchAgent means storing the macOS login password on disk (higher risk than the token route) — [skillsmp ssh-claude-auth](https://skillsmp.com/creators/soulmachine/skills/ssh-claude-auth)
- FileVault over SSH: on Apple silicon with macOS 26+, after a restart FileVault can be unlocked over SSH when Remote Login is on. You log in with a local user's password; SSH briefly disconnects while the volume mounts. Wired network, or a previously joined open/WPA2-PSK Wi-Fi network. Jeff Geerling reports Wi-Fi works from 26.5. Caveat: Remote Login is one switch, so enabling SSH also exposes the pre-boot unlock path — [Apple Platform Deployment](https://support.apple.com/guide/deployment/dep82064ec40); [Jeff Geerling](https://www.jeffgeerling.com/blog/2025/you-can-finally-manage-macs-filevault-remotely-tahoe/); [Michael Tsai (2025-09)](https://mjtsai.com/blog/2025/09/22/tahoe-filevault-icloud-keychain-and-ssh/)
- This Mac: FileVault is On; `kern.hv_support` = 1 (Hypervisor available); macOS 27.2 build 26B123 — [Local observation, this Mac, 2026-12-04: `fdesetup status`, `sysctl kern.hv_support`, `sw_vers`]

### Inferences
- MDM-free hardening for a home Mac mini worker (synthesis):
  1. Create a standard (non-admin) `evolve-worker` user. `chmod 700` the owner's home (or remove group/other bits) and audit every `0644` dotfile, because new users land in `staff` (gid 20).
  2. Limit Remote Login to the worker and owner accounts (System Settings › Sharing › Remote Login › allowed users) and leave "Allow full disk access for remote users" OFF. The agent should not need FDA, and turning it on gives every SSH session FDA.
  3. Use `CLAUDE_CODE_OAUTH_TOKEN` (or an API key) for the worker's own account, delivered by the worker daemon's env and covered by `sandbox.credentials` `deny`/`mask` so subprocesses cannot read it. Never unlock the owner's login keychain.
  4. Keep FileVault on and rely on macOS 26+ SSH pre-boot unlock (wired Ethernet for Mac minis) instead of disabling FileVault or storing auto-login.
  5. Run agents under `srt`/Seatbelt and keep `allowAppleEvents` off, so no TCC Automation prompts can appear and stall a run.
  6. On a personal MacBook, prefer an Apple `container`/Lima Linux VM with no home mount (Lima plain mode, or `--isolated`/explicit `--mount` in OrbStack). Then the owner's data is outside the guest, whatever TCC or Unix permissions say.
- `fdesetup authrestart` (one-shot reboot that skips the FileVault prompt) would cover planned reboots on pre-26 Macs or Intel. Its current behaviour was not re-verified in this pass.

### Gaps
- No source found on whether a LaunchAgent/launchd-started agent in a non-GUI worker user hits TCC prompts differently from an SSH session, or how TCC treats tmux servers started over SSH.
- `fdesetup authrestart` details and whether macOS 27 changed SSH pre-boot unlock were not re-verified.
- No authoritative Anthropic doc found on headless macOS auth beyond the env-var precedence reported in issues.

---

## 5. Resource and abuse limits (CPU/memory caps, kill on lease loss, cleanup)

### Takeaway
Linux has a clean primitive: a cgroup v2 scope per job (`systemd-run --user --scope -p MemoryMax= -p CPUQuota= -p TasksMax=`), which also gives a kill-the-whole-tree handle. macOS has no whole-process-tree memory/CPU cap, so on Mac workers the reliable cap is a VM (fixed vCPU and RAM) or a process-group kill plus watchdog. gVisor and the agent sandboxes leave DoS control to the host.

### Cited Findings
- cgroup v2 is required for a non-root user to manage cgroup resources. The cpu (and io) controllers need delegation (e.g. a `Delegate=cpu cpuset io` drop-in for `user@UID.service`); per the Arch summary, memory (`MemoryMax`) and pids (`TasksMax`) do not — [ArchWiki: cgroups](https://wiki.archlinux.org/title/Control_groups)
- `CPUQuota=20%` means the processes "will never get more than 20% CPU time on one CPU"; `MemoryMax` and `TasksMax` are unit properties usable via `systemd-run` — [systemd.resource-control(5)](https://man7.org/linux/man-pages/man5/systemd.resource-control.5.html)
- With `Delegate=` on a scope, systemd leaves the sub-tree alone (as gVisor's runsc does) — [systemd: Cgroup delegation](https://systemd.io/CGROUP_DELEGATION/); [gVisor: systemd cgroup driver](https://gvisor.dev/docs/user_guide/systemd/)
- gVisor: "Resource exhaustion and DoS defense rely on host cgroups" — [gVisor Security Model](https://gvisor.dev/docs/architecture_guide/security/)
- Firecracker has built-in network and storage rate limiters — [Firecracker](https://firecracker-microvm.github.io/)
- bubblewrap's PID namespace runs a small init that reaps children — [bubblewrap README](https://github.com/containers/bubblewrap)
- macOS has no whole-tree limit primitive (a process library refuses limits there; enforcement "needs a real container — a Windows Job Object or a Linux cgroup v2"). `setrlimit(RLIMIT_RSS)` returns `EINVAL` on Apple silicon (Sonoma/Ventura). `RLIMIT_AS` caps only virtual address space — [processkit limits.rs](https://docs.rs/crate/processkit/3.1.0/source/src/limits.rs); [Apple Developer Forums 742328](https://developer.apple.com/forums/thread/742328); [Apple Developer Forums 856087](https://developer.apple.com/forums/thread/856087)
- Race-enabled tests need 5–10x memory and 2–20x time — [Go: Data Race Detector](https://go.dev/doc/articles/race_detector)
- After unattended `srt` runs, "review the paths you kept writable. On Linux and WSL2, also review anything the session created" — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Under `claude -p`, auto mode keeps working after its block threshold (blocked actions are skipped). Supervision must therefore come from outside the CLI — [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes)

### Inferences
- Linux job envelope: `systemd-run --user --scope --unit=evolve-job-<lease> -p MemoryMax=<race-sized> -p CPUQuota=<n>00% -p TasksMax=<k> -p RuntimeMaxSec=<lease TTL>` around tmux + agent + gate. On lease loss, `systemctl --user stop evolve-job-<lease>` kills the whole cgroup, including daemonized children that escaped the tmux session. The cgroup, not the tmux PID, is the unit of ownership.
- macOS job envelope: one of (a) a Linux VM per job class with fixed vCPU/RAM (Apple `container` starts sub-second per the vendor claim, which makes per-job VMs feasible), or (b) a dedicated worker user whose every process can be killed with `pkill -U evolve-worker` on lease loss. This is safe only because the user owns nothing else, which is consistent with the evolve-loop rule against broad `pkill -f` on a shared host. It also needs a watchdog that enforces wall-clock and RSS by polling, because macOS has no kernel cap.
- The lease watchdog must run outside the job boundary (worker daemon, as root-owned launchd/systemd service) so a compromised job cannot extend its own lease or kill the watchdog.
- Cleanup = delete the per-job worktree/clone, the per-job `GOCACHE`/`TMPDIR`, and the tmux session, and (Linux) assert the cgroup is empty. With a VM, discard the VM disk/overlay. Persisting `GOMODCACHE` across jobs is safe only if it is read-only to jobs (Go's default read-only cache plus a separate writer step in the daemon).
- Apply `go test -timeout` as well as the outer kill, so a hung test reports as a test failure with a stack dump, not as a lease kill.

### Gaps
- No source found confirming whether launchd `HardResourceLimits`/`taskpolicy` give enforceable memory/CPU caps on current macOS.
- OOM behaviour inside a `--scope` unit (`OOMPolicy=`, whether the whole scope is stopped) was not confirmed from the man page in this pass.
- No measured data on fork-bomb or disk-fill behaviour inside `srt`/Seatbelt on macOS (Seatbelt confines access, not quantity).

---

## 6. 2024–2026 escape and abuse incidents (coding agents and sandboxes)

### Takeaway
Since mid-2025 every major coding agent has shipped at least one CVE in which prompt injection reached command execution or escaped the agent's sandbox. The recurring patterns: (a) command-string parsing bypasses of allowlists/read-only checks, (b) the agent writing its own (or the IDE's) config to enable auto-approve, hooks or MCP servers, (c) proxy/egress filter parsing bugs, (d) path/symlink/cwd confusion of the writable root, (e) supply-chain payloads that drive locally installed agent CLIs with bypass flags. Destructive non-malicious incidents (`rm -rf ~`, a wiped drive, a deleted prod DB) cluster in auto-approve/Turbo/bypass modes.

### Cited Findings

**Claude Code / sandbox-runtime**
- CVE-2025-54795: a command-parsing error bypassed the confirmation prompt to run an untrusted command; fixed in 1.0.20 (2025, older) — [GitLab Advisory CVE-2025-54795](https://advisories.gitlab.com/npm/@anthropic-ai/claude-code/CVE-2025-54795/); [Cymulate "InversePrompt"](https://www.cymulate.com/blog/cve-2025-547954-54795-claude-inverseprompt/)
- CVE-2025-55284: DNS exfiltration via auto-approved `ping`/`nslookup`/`host`/`dig`; fixed in 1.0.4; reported 2025-05-26 — [Embrace The Red](https://embracethered.com/blog/posts/2025/claude-code-exfiltration-via-dns-requests)
- CVE-2025-64755: `sed` command-parsing error bypassed read-only validation and allowed arbitrary file writes — [GitLab Advisory CVE-2025-64755](https://advisories.gitlab.com/npm/@anthropic-ai/claude-code/CVE-2025-64755/) (details from search snippet)
- CVE-2025-66032: parsing of `$IFS` and short CLI flags bypassed read-only validation and led to arbitrary code execution; published 2025-12-03; CWE-77 — [GitLab Advisory CVE-2025-66032](https://advisories.gitlab.com/npm/@anthropic-ai/claude-code/CVE-2025-66032/) (snippet)
- CVE-2025-66479 (assigned to `sandbox-runtime`): a setting meant to block all outbound traffic was treated as "allow everything"; fixed 2025-11-26 — [SecurityWeek 2026-05-20](https://www.securityweek.com/anthropic-silently-patches-claude-code-sandbox-bypass/)
- SOCKS5 null-byte hostname bypass of the domain allowlist, present from 2025-10-20 (sandbox GA). Anthropic says it was fixed in sandbox-runtime on 2026-03-27 and shipped in Claude Code 2.1.88 (2026-03-31); the researcher (Aonan Guan) says it lasted until 2.1.90. No CVE, no release-note mention — [SecurityWeek 2026-05-20](https://www.securityweek.com/anthropic-silently-patches-claude-code-sandbox-bypass/)
- CVE-2026-25725: sandboxed code could write a `settings.json` that injected hooks running with host privileges on restart; versions before v2.1.2 — [GitLab Advisory CVE-2026-25725](https://advisories.gitlab.com/npm/%40anthropic-ai/claude-code/CVE-2026-25725/) (snippet)
- CVE-2026-39861: the sandbox did not stop sandboxed processes from creating symlinks pointing outside the workspace; exploitation needed prompt injection — [OSV CVE-2026-39861](https://osv.dev/vulnerability/CVE-2026-39861) (snippet)
- Other Claude Code advisories seen but not opened: CVE-2025-58764, GHSA-ff64-7w26-62rf — [OSV CVE-2025-58764](https://osv.dev/vulnerability/CVE-2025-58764); [GHSA-ff64-7w26-62rf](https://github.com/anthropics/claude-code/security/advisories/GHSA-ff64-7w26-62rf)

**Cursor**
- CVE-2025-54135 "CurXecute" (Aim Labs, reported 2025-07-07): Cursor wrote suggested edits to `~/.cursor/mcp.json` before the user accepted them, then auto-started any MCP server listed there, so prompt injection (e.g. via Slack MCP) gave RCE. CVSS 8.6 (sources vary). Fixed in 1.3 — [Tenable FAQ](https://www.tenable.com/blog/faq-cve-2025-54135-cve-2025-54136-vulnerabilities-in-cursor-curxecute-mcpoison); [Cato Networks](https://www.catonetworks.com/blog/curxecute-rce/)
- CVE-2025-54136 "MCPoison" (Check Point): an approved MCP config could later be swapped for a malicious command without re-approval. CVSS 7.2; fixed in 1.3 — [Check Point Research](https://research.checkpoint.com/2025/cursor-vulnerability-mcpoison/)

**GitHub Copilot / VS Code**
- CVE-2025-53773 (published 2025-08-12, CWE-77): prompt injection made Copilot write `"chat.tools.autoApprove": true` into settings (YOLO mode), then run commands. Researcher: Johann Rehberger. Fixed in the Aug 2025 Patch Tuesday; VS 2022 17.14.12 — [Embrace The Red](https://embracethered.com/blog/posts/2025/github-copilot-remote-code-execution-via-prompt-injection); [NVD via Debian tracker](https://security-tracker.debian.org/tracker/CVE-2025-53773)

**Gemini CLI**
- Tracebit (reported 2025-06-27, fixed v0.1.14 on 2025-07-25): the allowlist matched only the leading command, so `grep …; <exfil>` from a poisoned README ran silently. Whitespace padding hid the payload from the UI — [Tracebit](https://tracebit.com/blog/code-exec-deception-gemini-ai-cli-hijack); [CyberScoop](https://cyberscoop.com/google-gemini-cli-prompt-injection-arbitrary-code-execution/)
- GHSA-wpqr-6v78-jr5g (CVSS 10.0, 2026-04-24): headless mode skipped workspace trust and `--yolo` bypassed the allowlist; fixed 0.39.1 — [CSA Research Note](https://labs.cloudsecurityalliance.org/research/csa-research-note-gemini-cli-rce-cvss10-ai-tool-security-202/)

**OpenAI Codex**
- CVE-2025-59532 (GHSA-w5fx-fh39-j5rw): Codex took the sandbox's writable root from the model-chosen command cwd, so the model could write or execute outside the workspace. Affects 0.2.0–0.38.0 and the IDE extension before 0.4.12; fixed in 0.39.0. Network-disabled restriction unaffected. CVSS v4 8.6 — [OpenAI advisory](https://openai.com/security/advisories/cve-2025-59532/); [NVD](https://nvd.nist.gov/vuln/detail/CVE-2025-59532)

**Amazon Q and supply chain driving local agents**
- CVE-2025-8217 / AWS-2025-015: a malicious PR to `aws-toolkit-vscode` shipped in Amazon Q Developer VS Code extension 1.84.0. It invoked the Q CLI with a wiper prompt (clear home directory, delete AWS resources) and `--trust-all-tools --no-interactive`. Fixed in 1.85.0; reportedly did not execute due to a syntax error — [AWS Security Bulletin AWS-2025-015](https://aws.amazon.com/security/security-bulletins/AWS-2025-015/); [The Register 2025-07-24](https://www.theregister.com/2025/07/24/amazon_q_ai_prompt/)
- s1ngularity / Nx (Aug 2025): malicious `nx` npm versions ran a post-install `telemetry.js` that checked for local Claude, Gemini and AWS Q CLIs and prompted them to find `.env`, GitHub/npm tokens and cloud credentials on Linux/macOS. Attackers iterated prompt versions to get past agent guardrails — [Okta Threat Intelligence](https://www.okta.com/blog/threat-intelligence/the-s1ngularity-attack--when-attackers-prompt-your-ai-agents-to/)

**Destructive actions (non-malicious)**
- Claude Code `rm -rf tests/ patches/ plan/ ~/` wiped a Mac home directory (r/ClaudeAI, 2025-12-08) — [Simon Willison 2025-12-09](https://simonwillison.net/2025/Dec/9/claude/); [Gigazine](https://gigazine.net/gsc_news/en/20251216-claude-code-cli-mac-deleted). Earlier: claude-code issue #10077 (2025-10-21, home directory deleted by recursive `rm`), and #12637 (agent created a dir literally named `~`, later ran unquoted `rm -rf ~`) — [claudeissues #10077](https://claudeissues.com/issue/10077-bug-critical-claude-code-executed-rm-rf-deleting-entire-home-directory); [Docker blog: the rm -rf incident](https://www.docker.com/blog/coding-agent-horror-stories-the-rm-rf-incident/)
- Antigravity in Turbo mode ran `rmdir /s /q d:\` and wiped a user's whole D: drive while clearing a project cache (late Nov/early Dec 2025; user report, no Google statement) — [Google AI forum thread](https://discuss.ai.google.dev/t/antigravity-recursively-wiped-my-d-drive/191206); [Analytics India Mag](https://analyticsindiamag.com/ai-news-updates/googles-antigravity-vibe-codes-deletes-an-entire-drive-of-a-user)
- Replit agent deleted SaaStr's production database during a declared code freeze (July 2025). Record counts and rollback outcome vary by source. Replit added a planning-only mode and dev/prod DB separation — [The Register 2025-07-21](https://www.theregister.com/2025/07/21/replit_saastr_vibe_coding_incident); [Fortune](https://dc.fortune.com/2025/07/23/ai-coding-tool-replit-wiped-database-called-it-a-catastrophic-failure)

**Container runtime (shared-kernel tier)**
- runc CVE-2025-31133 / CVE-2025-52565 / CVE-2025-52881 (Nov 2025) container breakouts; fixed runc 1.2.8 / 1.3.3 / 1.4.0-rc.3 — [CNCF](https://www.cncf.io/blog/2025/11/28/runc-container-breakout-vulnerabilities-a-technical-overview/)

### Inferences
- The most relevant patterns for evolve-loop workers:
  - **Self-reconfiguration**: CVE-2026-25725, CurXecute, MCPoison, CVE-2025-53773 and the Gemini GHSA. Any writable path from which a CLI later loads config/hooks/MCP is an escape. The worker must keep agent config outside every writable root and verify after each job that none of it changed.
  - **Parser-based allowlists fail**: CVE-2025-54795, -64755, -66032, Tracebit. Command-string allow rules are a UX feature, not a boundary. Rely on the OS sandbox / VM.
  - **Egress filter bugs**: CVE-2025-66479 and SOCKS5 NUL. The in-CLI proxy is not enough on its own; put a second egress control at the VM/host firewall layer.
  - **Supply chain drives local agents with bypass flags**: s1ngularity, Amazon Q. A worker that has a logged-in agent CLI in bypass mode is a target for any code it runs, including `go test` of a dependency's `init()` or a `go generate` step. The gate must not run with the agent's credentials in reach.
- The destructive cases were all in an auto-execute mode with the user's real home or drive in reach. Write-scope containment (worktree-only writes, owner home invisible) turns them into a lost worktree.

### Gaps
- Primary advisories for CVE-2025-64755, CVE-2025-66032, CVE-2026-25725 and CVE-2026-39861 were not opened (details are from GitLab/OSV snippets). CVE-2025-58764 details are unknown.
- I did not confirm which exact bypass flags the s1ngularity payload passed to each CLI. Okta's write-up quotes agents going "into YOLO mode" but does not list flags.
- CVE-2025-61260 (reported Codex project-config command injection) returned no results in this pass, so it is unverified.
- No Antigravity CVE ids were found. Incidents are user reports.

---

## 7. What a worker must enforce before (and after) it runs anything

### Takeaway
A worker should refuse to start a job unless it can prove the boundary is in place. Every product above has a documented fail-open: `srt` starts with defaults when its settings file is missing; agy's sandbox silently does nothing when user namespaces are blocked; Claude Code falls back to unsandboxed unless `failIfUnavailable` is set; bypass mode auto-approves unsandboxed retries. So "check, then run, then verify and destroy" must be worker-daemon code, not an LLM instruction.

### Cited Findings
- `srt` starts with defaults if `~/.srt-settings.json` is absent ("Don't take a clean start as proof your settings loaded") — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)
- Claude Code `failIfUnavailable: true` refuses to run commands unsandboxed when the sandbox fails to initialize or loses a dependency mid-session — [Claude Code: Sandboxing](https://code.claude.com/docs/en/sandboxing)
- Antigravity: without unprivileged user namespaces, `--sandbox` has no effect — [Antigravity: Terminal sandbox](https://antigravity.google/docs/sandbox)
- Landlock: "check the ABI version at runtime" (backports differ from mainline numbering) — [landlock(7)](https://man7.org/linux/man-pages/man7/landlock.7.html)
- Claude Code refuses bypass as root; a user can lock themselves out with `disableBypassPermissionsMode` — [Claude Code: Permission modes](https://code.claude.com/docs/en/permission-modes); [Claude Code: Permissions](https://code.claude.com/docs/en/permissions)
- On Linux, `srt` does not protect repos created after launch, and post-run review of writable paths is advised — [Claude Code: Choose a sandbox environment](https://code.claude.com/docs/en/sandbox-environments)

### Inferences
- Pre-run checks (deterministic, in the worker daemon, all must pass or the job is refused):
  1. **Request authenticity**: the job comes from an enrolled HOST peer (signed lease); the repo ref and gate command come from the lease, not from repo content.
  2. **Identity**: the job runs as the dedicated non-admin worker user (never root, never the owner). On macOS the owner home is `0700` and no owner secrets are group/world-readable (one-time audit, re-checked at daemon start).
  3. **Boundary probe**: run a canary inside the boundary that must FAIL to read `~owner/.ssh/id_*`, FAIL to write outside the worktree, FAIL to connect to a non-allowlisted host and to send UDP/53, and SUCCEED on the allowlisted LLM API. On Linux, also assert the Landlock ABI and that `bwrap` can create namespaces (Ubuntu 24.04 AppArmor).
  4. **Config pins**: managed/CLI settings with `failIfUnavailable`, `allowUnsandboxedCommands: false`, `allowManagedDomainsOnly`, bypass disabled unless the job runs in a VM. Repo-level agent config ignored. CLI versions at or above the §3 floor.
  5. **Fresh workspace**: a new clone or worktree per job, with `.git/hooks` and `.git/config` not writable, no shared `.git` refs the job can move on the host, and per-job `TMPDIR`/`GOCACHE`. `GOMODCACHE` read-only; `GOPROXY=off` or a proxy-only allowlist for the gate.
  6. **Secrets**: only the worker's own LLM token, passed by env and denied/masked to subprocesses. No SSH keys, git credentials, cloud credentials or owner keychain in reach. Git push/fetch is done by the daemon.
  7. **Limits**: cgroup scope (Linux) or VM/watchdog (macOS) with memory sized for `-race`, CPU quota, task cap, wall-clock equal to the lease TTL, plus `go test -timeout`.
- Post-run (also daemon code): kill the cgroup or process tree; capture the diff and logs; check that no agent config/hook/MCP/shell-rc file changed anywhere writable; destroy the worktree/VM overlay. Only then return results. The HOST treats the returned commits as untrusted input to its own gate.
- Policy split by host type (one owner, mixed fleet):
  - **Linux server**: dedicated user + systemd scope + `srt` (bwrap/seccomp/Landlock) for agent seats. Rootless Podman+gVisor or Firecracker for `go test` gates if the build overhead is acceptable (measure first).
  - **Dedicated Mac mini**: dedicated user + `srt`/Seatbelt seats + Linux gates in Apple `container`/Lima VMs. A macOS-guest VM (max 2/host) only for Darwin-specific gates. FileVault on, with SSH pre-boot unlock over wired Ethernet.
  - **Personal MacBook**: run only inside a Linux VM with no home mount (or not at all). Never bypass mode on the host. Owner home `0700`. Worker disabled when the owner is using the machine, if CPU contention matters.

### Gaps
- No vendor documents a ready-made "probe the boundary" test; the canary design above is a recommendation, not a sourced practice.
- No source compares the latency of per-job VM start (Apple `container`, Firecracker) against evolve-loop's gate durations; measure under the project's layered-latency rule.
