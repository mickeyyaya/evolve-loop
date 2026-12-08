# Peer authentication, authorization, audit and threat model for a single-owner evolve-loop fleet (HOST / WORKER / BOTH, 2-10 machines)

Research date: 2026-12-04. Each dated item carries its date; items from 2025 or earlier are marked "(older)". Design context assumed: symmetric peers, one small Raft log (main, ship window, run-once task owners, trust pointer), peer-to-peer over a Tailscale tailnet with plain OpenSSH, an evolve-owned task board where agents only propose typed updates, and the rule "no LLM controls another LLM".

## 1. Threat model: what a single-owner home fleet must defend against (STRIDE)

### Takeaway
There is no malicious insider, so the main threat is code that runs as the owner on one peer: a poisoned dependency, a prompt-injected LLM agent, or a stolen laptop. Recent incidents show that such code drives the locally installed AI CLIs, installs persistent job runners, and then uses the scheduler to reach every other node. The design must therefore assume that any one peer, including its LLM agent, can be fully hostile. Neither "on the tailnet" nor "has the cluster token" may count as authorization.

### Cited Findings
**Compromised peer through its LLM agent or its toolchain**
- (older, Aug 2025) In the s1ngularity attack, malicious Nx npm releases ran a postinstall script. The script checked for Claude Code, Gemini CLI and Amazon Q and ran them with `--dangerously-skip-permissions`, `--yolo` and `--trust-all-tools` to scan the filesystem for secrets. The stolen data went to public GitHub repositories named `s1ngularity-repository`. The attackers had obtained the npm publish token through a GitHub Actions injection flaw. — [Snyk](https://snyk.io/blog/weaponizing-ai-coding-agents-for-malware-in-the-nx-malicious-package); [Socket](https://socket.dev/blog/nx-packages-compromised); [Nx postmortem](https://nx.dev/blog/s1ngularity-postmortem)
- Kaspersky's response guidance after s1ngularity: rotate GitHub tokens, npm tokens, SSH keys, and the Claude, Gemini and Q keys. — [Kaspersky](https://www.kaspersky.com/blog/nx-build-s1ngularity-supply-chain-attack/54223/)
- (older, 2025) In Shai-Hulud / "Sha1-Hulud: The Second Coming", the malware downloads the official GitHub Actions runner into a hidden `~/.dev-env` directory and registers it as a self-hosted runner named `SHA1HULUD`. — [Sysdig](https://www.sysdig.com/blog/how-threat-actors-are-using-self-hosted-github-actions-runners-as-backdoors)
- The same worm adds a `discussion.yaml` workflow, so attackers run commands on the infected machine by opening GitHub discussions. — [Unit 42](https://unit42.paloaltonetworks.com/?p=157750)
- Sysdig reports that the attacker sets an override so backdoor commands run as root, and uses `RUNNER_TRACKING_ID` so that processes a job starts are not killed when the job ends. — [Sysdig](https://webflow.sysdig.com/blog/how-threat-actors-are-using-self-hosted-github-actions-runners-as-backdoors)
- Mend counts more than 800 affected packages and calls the runner install "persistent, authenticated remote command execution". — [Mend](https://www.mend.io/blog/shai-hulud-the-second-coming/)
- Meta (31 Oct 2025, older): "Prompt injection is a fundamental, unsolved weakness in all LLMs". Under its "Agents Rule of Two", an agent in one session must have no more than two of three properties: [A] "process untrustworthy inputs", [B] "access to sensitive systems or private data", [C] "change state or communicate externally". An agent that needs all three "should not be permitted to operate autonomously and at a minimum requires supervision". — [Meta AI blog](https://ai.meta.com/blog/practical-ai-agent-security/)
- Simon Willison calls the Rule of Two "the best practical advice for building secure LLM-powered agent systems today". A companion paper, "The Attacker Moves Second", reports that adaptive attacks got past 12 published prompt-injection and jailbreak defenses. — [Simon Willison](https://simonwillison.net/2025/Nov/2/new-prompt-injection-papers/); [Habr summary](https://habr.com/en/articles/962818)
- One critique holds that the Rule of Two "does not intrinsically stop" a compromise in one agent from spreading to interconnected agents. — [Ken Huang](https://kenhuangus.substack.com/p/the-rule-of-two-vs-reality-why-metas)

**Compromised scheduler or host fans out to every worker**
- (Nov 2025, older) In ShadowRay 2.0, attackers submitted jobs to Ray's unauthenticated `/api/jobs/` endpoint. They then used Ray's `NodeAffinitySchedulingStrategy` to pin jobs to every live node in the cluster, and from there scanned for and infected other Ray dashboards. — [Oligo](https://oligo.security/blog/shadowray-2-0-attackers-turn-ai-against-itself-in-global-campaign-that-hijacks-ai-into-self-propagating-botnet)
- ShadowRay 2.0 persistence: a cron job every 15 minutes, disguised systemd and init.d services, edits to `~/.bashrc`, an attacker SSH key added to root's `authorized_keys`, and processes renamed to `kworker/0:0`. The loot included MySQL credentials from job environment variables, cloud credentials, AWS EKS role access and a 240 GB NFS archive of source code, models and data. — [Oligo](https://oligo.security/blog/shadowray-2-0-attackers-turn-ai-against-itself-in-global-campaign-that-hijacks-ai-into-self-propagating-botnet)

**Stolen laptop / device key theft**
- "Tailnet Lock keys are stored on the device. If the device is compromised, the key can be obtained." — [Tailscale Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- For a device tagged and authenticated for the first time, "the tagged device's key expiry is disabled by default". Tailscale says: "Do not use tags to authenticate end-user devices, such as laptops or mobile devices." — [Tailscale tags](https://tailscale.com/kb/1068/tags)
- After a suspected compromise, the Tailworm write-up advises deleting the node from the control plane and reimaging it, because a stolen node key survives a reimage. — [Corgea](https://corgea.com/research/ts-2026-014-015-016-017-tailscale-tailworm-ssh-unix-socket-root-escalation/)

**Compromised Tailscale account or coordination server**
- Tailnet Lock threat model: "a compromised control plane could read or write traffic by distributing attacker-generated keys". Its design goal is that "Tailscale infrastructure cannot add an unauthorized node to a tailnet with Tailnet Lock enabled". — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Tailnet Lock does not stop denial of service. A compromised control plane can withhold new node keys or distribute a policy that "denies access to all nodes". The control plane also still interprets the access policy. Enablement is trust-on-first-use, because each node "relies on the initial state of Tailnet Lock sent to it from the control plane". — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Disablement needs a secret, because without one "a compromised coordination server could trivially disable Tailnet Lock". If you lose the disablement secrets and did not give one to support, "the tailnet cannot be recovered". — [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)

**The tailnet's own agent software as attack surface (2026)**
- (Oct 2026) The "Tailworm" audit of tailscaled v1.104.2 led to TS-2026-014..017, all fixed in v1.104.4 (27-28 Oct 2026). In TS-2026-014, Tailscale SSH Unix-socket forwarding ran as root with a TOCTOU race, so a peer could reach `/run/docker.sock` or `tailscaled.sock`. In TS-2026-016, `tailscale serve` TCP forwarding could give a remote peer LocalAPI write control. The preconditions were being a tailnet peer with an SSH grant (014) or being an "ACL-authorized remote peer" (016). Tailscale SSH `action: check` does not block 014 once a session exists. The write-up does not show that the flaws self-propagate. — [Corgea (third-party summary)](https://corgea.com/research/ts-2026-014-015-016-017-tailscale-tailworm-ssh-unix-socket-root-escalation/)
- Other 2026 bulletins:
  - TS-2026-009: SSH argument handling let root access bypass ACLs.
  - TS-2026-011 (Aug 2026): 4via6 validation flaws exposed host-scoped addresses, including cloud metadata and loopback services.
  - TS-2026-003: OAuth access tokens created between 1 Mar and 29 May 2026 were written to tailnet audit logs.

  — [Tailscale security bulletins](https://www.tailscale.com/security-bulletins); [CIRCL TS-2026-003](https://cve.circl.lu/vuln/ts-2026-003)

**Malicious LAN / browser-reachable local services**
- (Aug 2026) CISA added Ray CVE-2025-62593 to KEV on 17 Aug 2026. Ray tried to block browser access by rejecting a `User-Agent` that starts with `Mozilla`. Researchers bypassed that check and chained it with DNS rebinding, so a developer visiting a malicious page got shell commands run on their machine. Fixed in Ray 2.52.0 (26 Nov 2025). — [Anyscale](https://anyscale.com/blog/ray-cve-2025-62593-kev-what-you-need-to-know)
- CVE-2026-27482: in Ray ≤2.53.0, the dashboard blocked browser-origin POST/PUT but not DELETE, which allowed unauthenticated requests through DNS rebinding. Fixed in 2.54.0. — [NVD CVE-2026-27482](https://nvd.nist.gov/vuln/detail/CVE-2026-27482)
- Anyscale's advice: bind the dashboard to loopback on developer machines, and do not use `--dashboard-host=0.0.0.0` unless needed. — [Anyscale](https://anyscale.com/blog/ray-cve-2025-62593-kev-what-you-need-to-know)

**Comparable systems' own threat-model boundaries**
- Nomad treats access to the data directory, the config directory and process memory as out of scope. Memory access exposes "almost all aspects of the agent being compromised including access to certificates and other secrets". Server data, including ACL tokens and TLS certificates, is "stored unencrypted at rest". Nomad "is not secure-by-default". — [HashiCorp Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)

### Inferences
- **STRIDE for this fleet.** The per-category threats below are reasoning from the findings above, not taken from one source.
  - **Spoofing.**
    - A worker claims to be a HOST.
    - A non-fleet LAN or tailnet device calls the peer RPC.
    - A compromised coordination server injects a node.
    - Defenses: role encoded in a CA-signed identity (Nomad's role-in-SAN pattern), and Tailnet Lock against node injection.
  - **Tampering.**
    - A task brief is changed in flight or at rest on the task board.
    - A worker's result branch is altered before landing.
    - A Raft entry is proposed by a peer with the wrong role.
    - Defenses: signed task envelopes and signed results, plus role checks in the state machine when an entry is applied.
  - **Repudiation.**
    - Without signed and recorded actions, nobody can tell which peer or which agent session asked for a landing or a trust change.
  - **Information disclosure.**
    - Secrets in job environment variables (ShadowRay).
    - API keys that the LLM CLI can read (s1ngularity).
    - Tokens in logs (TS-2026-003).
    - Plaintext tokens on disk (Ray, Nomad).
  - **Denial of service.**
    - The control plane withholds keys (Tailnet Lock's stated limit).
    - A compromised peer floods task proposals.
    - A peer's tailscaled gets OOM-killed (TS-2026-015).
  - **Elevation of privilege.**
    - A worker-role credential is used for host or trust actions.
    - Tailscale SSH or serve flaws give root (TS-2026-014/016).
    - A compromised HOST fans jobs out to every worker (ShadowRay's node-affinity pattern).
- **"Insider-less but injection-heavy" means the realistic adversary has the owner's own UID.** On a compromised peer, any process running as the agent's OS user can read every file that user can read. That includes signing keys, LLM API keys and SSH keys. It can also drive the LLM CLI in permission-skipping mode (s1ngularity). So host and trust keys must live outside the account that runs the LLM CLI, or on hardware.
- **Rule of Two mapping.** A WORKER agent always has [A], because it processes untrusted repository content, issue text and web pages. It must therefore not have both [B] (fleet signing keys, other repos' secrets) and [C] (landing on main, messaging peers). "Agents only propose typed updates" removes [C] from the LLM. The deterministic `evolve` binary must then also hold [B] away from the LLM.
- **Single-owner simplification.** With one human and 2-10 machines, the fleet does not need multi-tenant ACL machinery. It does need per-machine and per-role separation, because the blast radius of one compromised machine is the whole fleet by default.

### Gaps
- Exact publication date of "Sha1-Hulud: The Second Coming" was not verified in this session; vendor write-ups place it in 2025.
- SecurityWeek's page on Tailworm returned HTTP 403, so the "worm" naming and the disclosure-timeline claims rest on the Corgea write-up only. Self-propagation is not established.
- No source found that measures how often prompt injection leads to fleet-level compromise in multi-machine coding-agent setups. The risk is argued from incidents and principles, not data.
- The first search surfaced a SecurityWeek mention of a Ray "CVE-2026-19490" authentication bypass. No corroborating source was found, so treat it as unverified.

## 2. Peer identity, enrollment and revocation: which option fits 2-10 machines and how to revoke fast

### Takeaway
Use two independent identity layers.
- **Network admission.** Tailscale node keys, protected by Tailnet Lock so that a compromised coordination server or Tailscale account cannot inject peers.
- **Application identity.** An owner-run OpenSSH CA issues short-lived host and user certificates. Each certificate's principal encodes the role, and every sshd loads a KRL.

The design already uses plain OpenSSH, so SSH certificates add no second PKI, unlike mTLS with a private CA. For fast revocation, pull every lever together: delete or revoke the node in Tailscale, push the KRL, remove the peer from Raft membership and the trust pointer, and rely on short certificate lifetimes as the backstop.

### Cited Findings
**OpenSSH certificates**
- A CA signs user and host keys. `-I` sets a key identifier "that will be used in logs and may be used to revoke keys". `-n` sets "one or more (comma-separated) principals". `-h` signs host certificates, whose principals are hostnames. `-z` sets a serial. Without `-V`, certificates are valid "from the Unix Epoch to the distant future". — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen)
- User certificate options include:
  - `force-command`: "Forces the execution of command instead of any shell or command specified by the user"
  - `source-address`: "Restrict the source addresses from which the certificate is considered valid"
  - `no-port-forwarding`
  - `no-pty`
  - `verify-required`: for FIDO `ecdsa-sk`/`ed25519-sk` keys

  "unknown critical options will cause the certificate to be refused". — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen)
- KRLs revoke by serial, by serial range, by key ID or by SHA256 hash, in "as little as one bit per certificate if they are being revoked by serial number". `-u` merges into an existing KRL and `-Q` tests a key against a KRL. Revoking by serial or key ID requires the CA key passed with `-s`. — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen)
- Revoking by key ID can revoke all certificates tied to one identity, such as a host. — [OpenSSH PROTOCOL.krl](https://android.googlesource.com/platform/external/openssh/+/master/PROTOCOL.krl)
- OpenSSH does not support KRL signatures, and OpenSSH 9.4+ refuses to load KRLs that contain them. To sign a KRL, use SSHSIG (`ssh-keygen -Y sign`) instead. — search summary of OpenSSH man pages and protocol docs ([PROTOCOL.krl](https://src.rcs.uwaterloo.ca/source/raw/openbsd-src/usr.bin/ssh/PROTOCOL.krl)); not re-verified line by line.
- A third-party Go package page reports that `ssh-keygen -k` in OpenSSH 10.3p1 can write a bitmap that its own reader then rejects with "bignum is too large", when many sparse serials lie close together. This is unconfirmed upstream. — [go-authn/krl](https://pkg.go.dev/github.com/go-authn/krl)

**sshd directives**
- `TrustedUserCAKeys`: "certificates that lack a list of principals will not be permitted for authentication using TrustedUserCAKeys". — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- `AuthorizedPrincipalsFile` "lists principal names that are accepted for certificate authentication". Each name can carry key options, so a principal such as `evolve-worker` can be mapped to a forced command. — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- `RevokedKeys` accepts a KRL. "if this file is not readable, then public key authentication will be refused for all users", which means it fails closed. — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- `ForceCommand` ignores the client's command and puts it in `SSH_ORIGINAL_COMMAND`. It "does not restrict other access types, such as TCP or agent forwarding", and "disabling TCP forwarding does not improve security unless users are also denied shell access". — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- `ExposeAuthInfo` writes the methods and public credentials used to authenticate into a file named by `SSH_USER_AUTH`. — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- `PermitUserEnvironment` "may enable users to bypass access restrictions" and defaults to `no`. — [sshd_config(5)](https://man.openbsd.org/sshd_config)

**SSHSIG for signed data and enrollment**
- `ssh-keygen -Y sign` / `-Y verify` sign and verify arbitrary data against an allowed-signers file. A namespace is required "to prevent signature confusion across different domains of use"; the man page recommends `NAMESPACE@YOUR.DOMAIN` names. Allowed-signers options include `cert-authority`, `namespaces=`, `valid-after=` and `valid-before=`. `-Y check-novalidate` "does not validate if a signature comes from an authorized signer". — [ssh-keygen(1) ALLOWED SIGNERS](https://man.openbsd.org/ssh-keygen#ALLOWED_SIGNERS)

**mTLS with a private CA (the Nomad pattern)**
- Nomad's server and client certificates must be signed by the same CA, and each side validates the other. The role is encoded in the X.509 SAN, for example `client.us-east.nomad`, which "prevents a node from masquerading as a server or client". — [Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)
- Nomad gossip on port 4648 uses symmetric gossip keys or TLS. — [Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)

**Tailscale node keys, tags and Tailnet Lock**
- Tailnet Lock: every node runs a TKA that tracks trusted Ed25519 Tailnet Lock keys (TLKs). Changes to the key set are hash-linked AUMs, each signed by a TLK that was trusted just before it. "Signing keys are verified by the locally-managed key authority, and are never seen or stored by the control plane." — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- New nodes start locked out until a TLK signs them (`tailscale lock sign`). "Node keys that fail signature verification are not accepted." — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Signing nodes: you "must select at least two signing nodes", up to a maximum of 20. — [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- `tailscale lock revoke-keys` removes a compromised TLK. Several signing nodes co-sign with `--cosign` until "the number of times you used --cosign exceeds the number of revoked keys". "Any nodes that were previously signed by a revoked key lose their authorization and require a new signature." — [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- A key that is not compromised is removed with `tailscale lock remove`. — [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- The white paper describes fork resolution by summed key weight. A RemoveKey AUM cannot remove the last key. — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- `tailscale lock init` shows 10 disablement secrets once, and any single one disables the lock. Once a secret is used, it "should be considered public". — [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- "A signed auth key is equivalent to a private signing key on a signing node in your tailnet, and poses a risk to your tailnet if leaked." — Tailnet Lock docs, as quoted in search results ([Tailnet Lock](https://tailscale.com/kb/1226/tailnet-lock))
- Tags: "Applying a tag to a device removes any user-based authentication"; a device has tags or a user, not both. Only tag owners (or Owner/Admin/Network admin) can apply tags. — [Tailscale tags](https://tailscale.com/kb/1068/tags)
- Re-tagging with re-authentication generates a new node key but keeps the IP address. — [Tailscale tags](https://tailscale.com/kb/1068/tags)
- Tagged devices have key expiry disabled by default. — [Tailscale tags](https://tailscale.com/kb/1068/tags)
- App capabilities: grants can carry an `app` map with names in the form `domain.com/cap/feature`. The destination application reads the connecting peer's capabilities through LocalAPI, `tsnet` or a `tailscale serve` header. Names under `tailscale.com` and `tailscale.io` are reserved. — [Tailscale grants app capabilities](https://tailscale.com/kb/1537/grants-app-capabilities)

**Anti-pattern: a shared cluster bearer token (Ray)**
- Ray token authentication arrived in 2.52.0. It became the default for local clusters in 2.59 and for all clusters in 2.61. "Every node in a cluster and every client that connects to it needs the same token." "Tokens don't expire." Tokens are stored in plaintext by default and are sent as an HTTP header, which is plaintext over plain `http`. "Tokens alone don't protect against network eavesdropping." — [Ray token auth (master docs)](https://docs.ray.io/en/master/ray-security/token-auth.html)
- The stable docs at the time described the 2.52 behavior as opt-in, and the default changed in later releases.
- A third-party write-up says that a `RAY_AUTH_MODE` value with a typo silently falls through to disabled. — [particula.tech](https://particula.tech/blog/ray-cluster-authentication-token-auth-cves)

### Inferences
- **Fit for 2-10 machines: SSH CA plus Tailnet Lock.** Recommended set-up:
  - Keep the owner CA key off every machine that runs an LLM agent, for example on a FIDO hardware key (`ed25519-sk` with `verify-required`) or on an offline machine.
  - Issue host certificates (`-h`, principal = tailnet hostname) so peers verify each other's host keys.
  - Issue per-machine user certificates as follows:
    - principals encode the role (`evolve-host`, `evolve-worker`, both for BOTH);
    - `-I` = machine id;
    - `-z` = a monotonic serial;
    - `-V` = hours to a few days;
    - `source-address` = the peer's tailnet IP;
    - `force-command` = the evolve peer-RPC entry point;
    - `no-pty` and `no-port-forwarding`.
  - mTLS with a private CA is equivalent in strength, but it adds a second PKI and a TLS listener that must be built and patched. SSH certificates reuse the transport the design already chose.
- **Enrollment.** The owner runs a one-shot step: the new machine generates its key locally, and the owner signs its Tailscale node key (`tailscale lock sign`) and its SSH host and user keys. That avoids long-lived bearer enrollment tokens. Per Tailscale, a pre-signed auth key is as powerful as a TLK, so if one is used it should be single-use and short-lived, or avoided.
- **Signing nodes.** At least two always-on, non-laptop machines (for example the Mac minis) should be Tailnet Lock signing nodes, because a stolen laptop's TLK can be extracted. Keep the disablement secrets offline.
- **Fast revocation runbook, in order:**
  1. Delete the node in the Tailscale admin console, or `tailscale lock revoke-keys` if it was a signing node. This cuts it off at the network layer.
  2. Add its serial or key ID to the KRL and distribute the KRL. Distributing it through a committed Raft entry reaches every live peer within one commit. sshd's fail-closed `RevokedKeys` handling means a corrupted KRL denies access rather than allowing it.
  3. Remove the node from Raft membership and from the trust pointer.
  4. Rely on certificate expiry (`-V`) as the backstop for peers that were offline.
  5. Rotate any secrets the node held: LLM API keys, GitHub tokens.

  Steps 1 to 3 are independent, so a compromised Tailscale account (step 1 unavailable) still leaves steps 2 to 4.
- **Never treat tailnet membership or a Tailscale tag as the role.** Tags are mutable by the Tailscale account owner, and tagged keys do not expire by default. A Tailscale app capability can serve as an extra, network-side signal, but the role must come from the owner-CA certificate.
- **Tags or user identity for laptops.** Tailscale advises against tags for laptops. A user-owned MacBook keeps key expiry, but its tailnet identity is the user. Its fleet role then comes only from its SSH certificate, which is consistent with the point above.

### Gaps
- The time it takes Tailscale node deletion or Tailnet Lock revocation to reach peers is not documented in the pages read.
- Signed enrollment-token designs, such as step-ca, SPIFFE/SPIRE join tokens or Nomad's introduction workflow, were not researched in this session.
- Whether Tailscale LocalAPI WhoIs reports the node, the user or the tag as the source identity for app capabilities is not stated on the grants page.
- KRL distribution latency, and the behavior of `RevokedKeys` when a peer holds a stale KRL, were not measured.

## 3. Role-based authorization for HOST / WORKER / BOTH, capability tokens and signed task envelopes

### Takeaway
Use static, CA-issued roles for "who may ever act as HOST" and per-task signed envelopes as single-use capabilities for "this worker may run this task at this commit until time T". Re-check every authorization deterministically at three points: when a Raft entry is applied, when a worker accepts a task, and when a result lands on main. The worker's credential must be cryptographically unable to produce host or trust actions. On a BOTH machine, the host signing key must sit in a different OS identity from the LLM agent. This follows Buildkite's "uploaders vs runners" split and Jenkins' "no builds on the controller".

### Cited Findings
**Buildkite signed pipelines**
- What is signed: "Commands", "Environment variables defined in the pipeline YAML", "Plugins and plugin configuration", the matrix "as a whole", and the repository, which "prevents you from copying a signed step from one repository to another". — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- What is not signed: "Environment variables set by the agent, hooks, or the user's shell are _not_ signed"; these can override a step's environment. — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- Goal: "if a threat actor could modify a job in flight, the agent would refuse to run it due to mismatched signatures", and "further isolating you from Buildkite itself being compromised". — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- Verification: agents verify against a `verification-jwks-file`. `verification-failure-behavior` defaults to `block`; with `warn`, the agent "will still proceed to execute the job". — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- Algorithms: EdDSA is the default, with PS512 and ES512 also supported. PS512 and ES512 are nondeterministic. — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- KMS: with KMS keys, "the agent never has access to the private key used to sign pipelines". — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- Separate pools: "One pool should be the _uploaders_ and have access to the private keys", and another pool runs jobs and verifies. Verify-only agents need only public-key read access. — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)

**Role-separation precedents**
- Nomad: "ACLs provide capability-based authorization, with capabilities granted to ACL tokens". mTLS with the role in the SAN stops role masquerading. — [Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)
- Jenkins agent-to-controller access control "prevents agent processes from being able to send malicious commands to the Jenkins controller". It is always on since 2.326, under JEP-235. Without it, a compromised agent "would still be able to obtain data or execute commands on the Jenkins controller". — [Jenkins controller isolation](https://www.jenkins.io/doc/book/security/controller-isolation/)
- Jenkins: builds on the built-in node "have the same level of access to the controller file system as the Jenkins process". If an agent runs on the controller machine, it must run as a separate OS user with "no file system access (neither read nor write) to the Jenkins home directory" and no privilege escalation. — [Jenkins controller isolation](https://www.jenkins.io/doc/book/security/controller-isolation/)
- CloudBees: build agents are not trusted, and the controller should have no executors. — [CloudBees trust model](https://docs.cloudbees.com/docs/cloudbees-ci/latest/secure/trust-model)
- GitHub JIT runners "perform at most one job before being automatically removed". Reused hardware needs automation to guarantee a clean environment. — [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- Organization-level runners serve many repositories, so a compromise has wide impact. Runner groups create boundaries. — [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- Tailscale grants can attach application capabilities to a source/destination pair, and the destination app reads them per connection. — [Tailscale grants app capabilities](https://tailscale.com/kb/1537/grants-app-capabilities)
- Tailnet Lock models trust changes as hash-chained AUMs, each signed by a key that was trusted just before. A compromised key is revoked when enough other keys outweigh it. — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- OpenSSH allowed-signers entries can be limited to `namespaces=` and a validity window. `-Y verify` returns zero only for "an authorized signer". — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen#ALLOWED_SIGNERS)

### Inferences
**Role-to-action matrix.** Each action is enforced by the deterministic state machine on every peer when the Raft entry is applied, not by the proposing peer.

| Action | WORKER | HOST | BOTH | Owner key only |
|---|---|---|---|---|
| Propose typed task-board updates (status, result reference, failure report) | yes, only for tasks assigned to it | yes | yes | — |
| Assign work (write a run-once task-owner entry) | no | yes | yes | — |
| Accept work (claim an assignment addressed to itself) | yes | no, unless also a worker | yes | — |
| Land on main / open the ship window | no | yes, needs a host signature over (result commit, task envelope hash), ship-window ownership in Raft, and passing gates | yes | — |
| Change trust (membership, CA pointer, KRL, role grants) | no | no | no | yes, or k-of-n host signatures (Tailnet Lock style) |

**Capability tokens vs static roles.**
- Static roles (certificate principals) answer "may this machine ever hold the HOST key".
- The per-task envelope is a narrow, single-use capability.
- Avoid bearer tokens that carry a role. Ray's single shared, non-expiring token shows the failure: whoever holds it holds everything.

**Signed task envelope.** Sign with SSHSIG using a dedicated namespace such as `task@evolve-loop`, or with Ed25519 JWS like Buildkite.

Fields:
- task id
- issuer node id
- certificate serial
- assignee node id
- Raft term/index of the committed assignment
- repository identity
- base commit SHA
- allowed write paths
- the brief text or its hash
- the policy/gate profile
- the CLI/model routing
- nonce
- not-before / not-after

What the worker verifies before running anything, failing closed (Buildkite's default `block`, never `warn`):
1. The signature is valid under an allowed-signer that carries the `evolve-host` principal and the right namespace, and is not in the KRL.
2. The assignee is this node.
3. The referenced Raft entry is committed and matches the envelope hash.
4. The time is within the window and the nonce has not been seen before.
5. The repository and base SHA match, so an envelope cannot be replayed onto another repository (Buildkite signs the repository for this reason).
6. The brief hash matches.
7. Only allow-listed environment keys are taken from the envelope, because Buildkite notes that agent, hook and shell environment are not signed.

**Stopping a compromised worker from escalating.**
- The worker holds only a worker certificate, so it cannot produce host-namespace signatures, and the state machine rejects host-only entry types that carry worker signatures.
- Its SSH principal is bound to `force-command` (peer RPC only) with `no-pty`, `no-port-forwarding` and `source-address`.
- Results are proposals that a HOST must countersign. The worker cannot push to main.
- Under the Jenkins lesson, the HOST side must not run worker jobs as its own user. On a BOTH machine, run the host signer (or the whole `evolve` host role) as a separate macOS/Linux user, or behind a hardware key. The LLM CLI user then cannot read the host key, which is the Buildkite "uploaders vs runners" split inside one box.

**Stopping a compromised HOST from fanning out (the ShadowRay lesson).**
- One HOST can still sign bad tasks. Cap the number of assignments per HOST per wave.
- Require that tasks touching protected paths or trust carry the owner's signature.
- Make workers refuse envelopes whose brief or policy profile is not in an allow-list of task types.
- This keeps "no LLM controls another LLM" true at the protocol level. The host's LLM only proposes a typed assignment. The deterministic `evolve` binary validates the assignment and signs it with a key the LLM cannot read.

**Raft does not check meaning.** Any member can propose, and the leader appends what it receives. Every authorization check must therefore run when the entry is applied, on every replica, against the signer's role at that log index. This is general Raft reasoning, not a sourced claim.

### Gaps
- No public design was found that applies Buildkite-style job signing to multi-machine LLM coding agents. The envelope above is a synthesis.
- Buildkite agent registration tokens, session tokens and job-scoped tokens were not researched in this session. Only pipeline signing was read.
- Nomad workload identity and the ACL bootstrap-token lifecycle were not on the fetched page.
- Hardware-backed signing on macOS (Secure Enclave) for the host role key was not researched.

## 4. Lessons from comparable systems' failures (GitHub runners, Buildkite, Nomad/Consul, Ray/ShadowRay, Jenkins)

### Takeaway
Four failures recur:
- Persistent workers run untrusted code and keep state between jobs.
- A control API with no authentication, or with one shared secret, is trusted because it sits on "a private network".
- A compromised worker or scheduler reaches all other nodes.
- Secrets sit in job environments, on disk or in logs.

The systems that hold up sign the work itself (Buildkite), encode the role in the transport identity (Nomad), always enforce agent-to-controller limits (Jenkins), and keep runners ephemeral and single-job (GitHub JIT). Each of these maps directly onto the evolve fleet.

### Cited Findings
**GitHub self-hosted runners**
- Self-hosted runners "should almost never be used for public repositories". Even on private repositories, anyone who can open a pull request may be able to compromise the runner. Environment secrets protected by required reviews "are still exposed on self-hosted runners". — [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- Self-hosted runners "can be persistently compromised by untrusted code in a workflow". Destroying the runner after each job does not fully fix this, because a runner cannot be guaranteed to run only one job, and secrets passed as command-line arguments can be visible to other jobs. Keep SSH keys and API tokens on runner machines to a minimum and consider access to cloud metadata endpoints. — [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- Give `GITHUB_TOKEN` least privilege, with read-only contents as the default. Do not combine `pull_request_target` / `workflow_run` with a checkout of untrusted PR code. Pass untrusted context through an intermediate environment variable to avoid script injection. — [GitHub Actions secure use](https://docs.github.com/en/actions/reference/security/secure-use)
- (older, Jan 2024) PyTorch, by John Stawinski and Adnan Khan of Praetorian:
  - A fork pull request could make an outsider a contributor, which let them run workflows on self-hosted runners. By default, any workflow in the repository can use an attached runner.
  - They kept access by installing their own runner ("Runner on Runner") on three PyTorch runners.
  - They found AWS keys and GitHub PATs that could have let an attacker modify releases or push to main.
  - Fixes: ephemeral, isolated runners and approval for outside contributors' PRs.

  — [SecurityWeek](https://www.securityweek.com/new-class-of-ci-cd-attacks-could-have-led-to-pytorch-supply-chain-compromise/); [devclass](https://devclass.com/2024/01/15/spotlight-on-github-self-hosted-runners-again-as-researcher-demonstrates-attack-on-pytorch-code)
- (older, Mar 2025) tj-actions/changed-files, CVE-2025-30066:
  - It was likely enabled by the compromise of reviewdog/action-setup (CVE-2025-30154).
  - CISA's exposure windows: 12 Mar 00:00 to 15 Mar 12:00 UTC 2025 for tj-actions, and 11 Mar 2025, 18:42 to 20:31 UTC, for reviewdog.
  - Both CVEs went into KEV. Sources disagree on the KEV date (18 vs 26 Mar).

  — [CISA alert](https://www.cisa.gov/news-events/alerts/2025/03/18/supply-chain-compromise-third-party-github-action-cve-2025-30066)
- The action was used by more than 23,000 repositories. — [FortiGuard](https://www.fortiguard.com/threat-signal-report/6052/github-actions-supply-chain-attack)
- Wiz, as reported by InfoWorld, warns that unrotated secrets allow a repeat attack. — [InfoWorld](https://www.infoworld.com/article/3849245/github-suffers-a-cascading-supply-chain-attack-compromising-ci-cd-secrets.html)
- (older, 2025) Shai-Hulud V2 turned infected developer machines into self-hosted runners named `SHA1HULUD`. Sysdig says Praetorian first documented the technique in 2022. — [Sysdig](https://www.sysdig.com/blog/how-threat-actors-are-using-self-hosted-github-actions-runners-as-backdoors); [Zscaler](https://www.zscaler.com/blogs/security-research/shai-hulud-v2-poses-risk-npm-supply-chain)
- SentinelOne detection advice: watch for unauthorized workflow-file changes and for unexpected runner registrations. — [SentinelOne](https://www.sentinelone.com/?p=135450)

**Buildkite**
- Signing protects against a compromised Buildkite control plane and against in-flight modification. Pipeline-YAML environment variables are signed, but agent, hook and shell environment is not. Use separate uploader (signer) and runner (verifier) pools, and keep signing keys in KMS where possible. — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)

**Nomad / Consul**
- Requests are authenticated with mTLS and authorized with ACLs, and the role sits in the SAN. Nomad "is not secure-by-default". Memory and data-directory compromise is out of scope, and state, including ACL tokens, is unencrypted at rest. `tls.verify_https_client=false` is "safe if ACLs are enabled". Job operators with valid credentials can still misuse the cluster. — [Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)

**Ray / ShadowRay**
- (older, Mar 2024) The original ShadowRay campaign exploited CVE-2023-48022, unauthenticated RCE through the Jobs API, from late 2023 to March 2024. — [MITRE ATT&CK C0045](https://attack.mitre.org/campaigns/C0045)
- (Nov 2025, older) ShadowRay 2.0 (group "IronErn440"):
  - It may have been active since September 2024.
  - Oligo puts internet-exposed Ray servers at "more than 230,000" in one place and "over 200,000" in another, against "only thousands" at the first disclosure. The page is internally inconsistent.
  - "CVE-2023-48022 itself was never directly fixed". Anyscale treats the behavior as by design: "Security and isolation must be enforced outside of the Ray Cluster."
  - Payloads were "likely to be AI-generated".
  - GitLab removed the repository on 5 Nov 2025. The attackers moved to GitHub, and GitHub blocked that account on 17 Nov 2025, the same day a new one was opened.

  — [Oligo](https://oligo.security/blog/shadowray-2-0-attackers-turn-ai-against-itself-in-global-campaign-that-hijacks-ai-into-self-propagating-botnet); [The Register](https://www.theregister.com/2025/11/18/selfreplicating_botnet_ray_clusters/); [The Hacker News](https://thehackernews.com/2025/11/shadowray-20-exploits-unpatched-ray.html)
- Follow-ups:
  - Ray 2.52.0 (26 Nov 2025) added token authentication and fixed CVE-2025-62593. — [Anyscale](https://anyscale.com/blog/ray-cve-2025-62593-kev-what-you-need-to-know)
  - Token authentication became the default in 2.59 (local clusters) and 2.61 (all clusters). — [Ray docs](https://docs.ray.io/en/master/ray-security/token-auth.html)
  - CVE-2025-62593 went into CISA KEV on 17 Aug 2026. — [CSA research note](https://labs.cloudsecurityalliance.org/wp-content/uploads/2026/08/CSA_research_note_ray-cve-2025-62593-active-exploitation_20260818-csa-styled.pdf); [Anyscale](https://anyscale.com/blog/ray-cve-2025-62593-kev-what-you-need-to-know)
  - CVE-2026-27482 (DELETE bypass via DNS rebinding, fixed in 2.54.0). — [NVD](https://nvd.nist.gov/vuln/detail/CVE-2026-27482)
  - CVE-2026-32981 (dashboard path traversal, CVSS 3.1 score 7.5). No source found shows it is in KEV. — [NVD](https://nvd.nist.gov/vuln/detail/CVE-2026-32981)

**Jenkins**
- Agent-to-controller access control has been mandatory since 2.326 (JEP-235). Before that release it could be disabled from the UI or with a kill-switch file. No builds should run on the controller. A separate OS user for any agent on the controller host, with no access to `JENKINS_HOME`. — [Jenkins controller isolation](https://www.jenkins.io/doc/book/security/controller-isolation/); [Jenkins agent→controller](https://jenkins.io/doc/book/security/controller-isolation/agent-to-controller)

### Inferences
Lessons mapped onto evolve:
1. **Persistent workers (GitHub, PyTorch, Shai-Hulud).** Every evolve worker is a persistent, owner-UID machine that runs an LLM over untrusted repository content. Treat it like a self-hosted runner on a public repository.
   - One task per fresh worktree, like JIT runners.
   - No long-lived fleet secrets in the worker's environment.
   - Watch for new persistence: cron, launchd/systemd units, `authorized_keys` changes, new runner registrations, `~/.bashrc` edits. These are exactly ShadowRay's and Shai-Hulud's techniques.
2. **No unauthenticated, bearer-token or shared-token control API (Ray).** The peer RPC must sit behind per-machine certificates. It must not listen on `0.0.0.0` or on unauthenticated loopback HTTP, because DNS rebinding reaches loopback (CVE-2025-62593, CVE-2026-27482). It must fail closed when configuration is wrong; Ray's typo falls through to disabled. A Unix socket or SSH `ForceCommand` avoids the browser-reachable surface entirely.
3. **Sign the work and make it non-portable (Buildkite).** Sign the repository and the base SHA. Never let unsigned environment change the meaning of a task. Separate the signer identity from the runner identity, even on a BOTH box.
4. **Agent-to-controller limits are always on (Jenkins).** A worker's RPC surface toward the host is a short, typed list: claim, heartbeat, propose result, report failure. No generic "run this on the host" or "write this file" verbs. No switch to turn the limits off; Jenkins removed its switch in 2.326.
5. **Role in identity (Nomad).** Put the role in the certificate principal so a worker cannot masquerade as a host. Accept that a compromised node's memory exposes its own keys, so the role keys on each node must be the minimum for that role.
6. **Prefer plain OpenSSH over Tailscale SSH for agent RPC.** The 2026 Tailscale SSH and serve bulletins (TS-2026-004, 009, 014, 016) show that tailnet-level SSH features were a root-escalation surface. The design already chose OpenSSH. Keep tailscaled updated anyway (v1.104.4+ as of Oct 2026), keep the tailnet policy to explicit peer-to-peer pairs, and do not grant Tailscale SSH or serve.
7. **Rotate after an incident (tj-actions, s1ngularity).** Rotation of LLM API keys, GitHub tokens and SSH keys must be scripted, so the runbook takes minutes, not hours.

### Gaps
- Consul-specific gossip-key rotation and ACL default-deny details were not fetched in this session. The Nomad page is the only HashiCorp source used.
- Ultralytics (Dec 2024) and other 2024-2025 Actions cache-poisoning incidents were not researched.
- Real-world Buildkite signing bypasses or incidents: none found or searched.
- Whether Anyscale's 2.61 default-on token authentication changed exposure counts: no measurement found.

## 5. Audit: a tamper-evident record of who asked whom to do what

### Takeaway
Use the Raft log as the ordered, quorum-agreed record of decisions. Raft compaction discards old entries, and a leader appends whatever it is sent, so each fleet action should also be a signed record in an append-only, hash-chained audit log, the same model as Tailnet Lock's AUM chain. Each record should be anchored by its Raft index, carry the signer's certificate serial and key ID, and never contain secrets.

### Cited Findings
- Tailnet Lock records trust changes as authority update messages (AUMs) that "form a hash-linked chain". Each is signed by a key trusted immediately before it. Forks resolve by summed key weight, with removals winning ties. — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- The SSH certificate key ID (`-I`) is "a key identifier that will be used in logs and may be used to revoke keys". — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen)
- `ExposeAuthInfo` "writes a temporary file containing a list of authentication methods and public credentials", named by `SSH_USER_AUTH`. A forced command can therefore record the exact certificate that authenticated the session. — [sshd_config(5)](https://man.openbsd.org/sshd_config)
- SSHSIG signatures carry a namespace and verify against an allowed-signers list. `-Y find-principals` maps a signature back to the principal. — [ssh-keygen(1)](https://man.openbsd.org/ssh-keygen#ALLOWED_SIGNERS)
- Buildkite's EdDSA signatures are deterministic, while PS512 and ES512 are not, "which can complicate drift detection". — [Buildkite signed pipelines](https://buildkite.com/docs/agent/v3/signed-pipelines)
- Logs can leak secrets: TS-2026-003 wrote OAuth access tokens into tailnet audit logs between 1 Mar and 29 May 2026. Later tokens are logged redacted. — [CIRCL TS-2026-003](https://cve.circl.lu/vuln/ts-2026-003); [Tailscale bulletins](https://www.tailscale.com/security-bulletins)
- Nomad stores state, including ACL tokens, unencrypted at rest. — [Nomad security model](https://developer.hashicorp.com/nomad/docs/concepts/security)
- Ray stores tokens in plaintext by default. — [Ray token auth](https://docs.ray.io/en/master/ray-security/token-auth.html)
- Detection guidance after Shai-Hulud: audit workflow-file changes and new runner registrations. — [SentinelOne](https://www.sentinelone.com/?p=135450)
- Oligo notes that code scanning and misconfiguration tools may miss abuse of intended functionality such as job submission, and recommends runtime anomaly monitoring. — [Oligo](https://oligo.security/blog/shadowray-2-0-attackers-turn-ai-against-itself-in-global-campaign-that-hijacks-ai-into-self-propagating-botnet)

### Inferences
**Record shape** (deterministic JSON, signed with SSHSIG namespace `audit@evolve-loop` or Ed25519):
- `seq`, `prev_hash`
- `raft_term` / `raft_index`
- `actor_node`, `actor_role`, `cert_serial`, `cert_key_id`
- `on_behalf_of`: the owner or a scheduled wave
- `action`: one typed verb
- `target_node`
- `task_id`, `envelope_hash`
- `repo`, `base_sha`, `result_sha`
- `cli` / `model` / `permission_mode`: for example, whether a skip-permissions flag was used
- `decision`: accepted / rejected, plus the reason code
- `ts`

Every peer verifies the chain when it replicates. Periodically anchor the chain head into a Raft entry, and optionally into an off-fleet copy, so a later snapshot or compaction cannot quietly rewrite history.

**What to log, at minimum:**
- enrollment and certificate issuance (serial, principals, validity)
- KRL updates and Tailscale node additions, removals and Tailnet Lock changes
- role or trust-pointer changes
- ship-window open and close
- task proposals, assignments, accepts and declines
- every signature-verification failure and envelope rejection (these are the main signal for an attack in progress)
- landings on main, with the countersigning host
- LLM CLI invocations with model and permission flags
- new persistence on any peer: launchd/systemd/cron units, `authorized_keys` changes, new GitHub runner registrations

**Never log:**
- tokens
- API keys
- environment values
- brief bodies that may contain secrets (log their hashes instead)

TS-2026-003 shows that an audit log becomes a secret store if this is not enforced.

**Why the Raft log alone is not enough.**
- It proves the order in which the cluster agreed on entries. It does not prove who authored each entry, unless entries carry signatures checked when they are applied.
- Snapshotting truncates history.

These points come from general Raft design knowledge; no Raft source was fetched in this session.

### Gaps
- No primary source was fetched on Raft log compaction or snapshot semantics, or on transparency-log designs (Certificate Transparency, Sigstore Rekor) that could anchor the audit chain. Both are suggested follow-ups.
- Retention and size budgets for a 2-10 machine audit log were not researched.
- No source was found on auditing LLM CLI sessions themselves: what Claude Code or Antigravity log natively, and whether those logs can be made tamper-evident.
