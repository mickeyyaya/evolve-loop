# Cross-host plumbing and result integrity for a 2-10 machine evolve-loop fleet

Research date: 2026-12-04. Source dates are given where they matter. "(older)" marks material from before 2025.

## Secure networking: Tailscale, Headscale, WireGuard, SSH keys and certificates, mTLS — operational weight and failure behaviour

### Takeaway
For one operator with 2-10 macOS and Linux machines, a Tailscale tailnet (or Headscale, if the control plane must be self-hosted) with ordinary OpenSSH on top is the lowest-weight option. Its failure mode is soft: data-plane traffic survives a control-plane outage, but no device can join, ACLs cannot change and keys cannot be revoked until the control plane returns. Tailscale SSH cannot be the uniform transport, because its server side does not run on the standard macOS Tailscale apps.

### Cited Findings
- Tailscale's coordination server carries no data traffic: "Tailscale does not route any traffic through the coordination server." When it is down, devices keep talking directly or through DERP relays. — [Tailscale KB 1091](https://tailscale.com/kb/1091/what-happens-if-the-coordination-server-is-down)
- During a coordination-server outage: "New users and devices cannot be added to the network"; "Firewall rules cannot be updated" (cached rules still apply); "Existing users cannot have their keys revoked"; "Devices can continue to communicate with each other until one of the device's keys expires." — [Tailscale KB 1091](https://tailscale.com/kb/1091/what-happens-if-the-coordination-server-is-down)
- "Keys cannot be refreshed and exchanged, meaning that existing devices will gradually lose access to each other." So a long control-plane outage slowly degrades the data plane too. — [Tailscale KB 1091](https://tailscale.com/kb/1091/what-happens-if-the-coordination-server-is-down)
- Each node caches its peer list, peer locations and DERP server list in memory. If the coordination server goes down the cache cannot be updated, "but all your existing connections keep working." Tailscale also notes that if you need the control plane during an outage, "you feel the outage at full force." — [Tailscale blog, "Hypergrowth isn't always easy"](https://tailscale.com/blog/hypergrowth-isnt-always-easy) (via search summary); third-party incident history at [StatusGator](https://statusgator.com/services/tailscale/outage-history) and [status.tailscale.com](https://status.tailscale.com/incidents/01KAF1H8V7EGFKVG5KGZBB2RJC)
- DERP servers act as relays for traffic that cannot connect directly. A DERP server added during a control outage is not advertised until clients reconnect. — [Tailscale DERP servers](https://tailscale.com/kb/1232/derp/); [Tailscale KB 1091](https://tailscale.com/kb/1091/what-happens-if-the-coordination-server-is-down)
- Tailscale SSH authenticates with tailnet identity (WireGuard node keys), not SSH keys, and connects only "if the access control policies in the tailnet permit it." After a policy change, "clients respond to the new rules within seconds," and this also ends existing connections. — [Tailscale SSH docs](https://tailscale.com/kb/1193/tailscale-ssh)
- Tailscale SSH check mode re-authenticates with the identity provider. "The default check period is 12 hours" (range 1 minute to 168 hours, or "always"). The docs warn that "always" can break automation that opens many connections quickly, such as Ansible. — [Tailscale SSH docs](https://tailscale.com/kb/1193/tailscale-ssh)
- "Tailscale SSH's server component is only available on: Linux; macOS open source tailscaled CLI devices." Restarting `tailscaled` (for example during an upgrade) ends active Tailscale SSH sessions. The port is fixed at 22. It "is available for all plans." — [Tailscale SSH docs](https://tailscale.com/kb/1193/tailscale-ssh)
- Headscale is an open-source, self-hosted implementation of the Tailscale control server. It covers a single tailnet and is "designed for personal use or small open-source organizations." Features include OIDC, pre-auth keys, MagicDNS, split DNS, ACLs, subnet and exit nodes, ephemeral nodes and an embedded DERP server. Funnel, Serve and network flow logs are listed as planned. It aims to support the last 10 Tailscale client releases. It is not affiliated with Tailscale Inc., but one maintainer is a Tailscale employee. — [Headscale README](https://raw.githubusercontent.com/juanfont/headscale/HEAD/README.md); [pkg.go.dev headscale](https://pkg.go.dev/github.com/juanfont/headscale); secondary comparison: [dev.to Headscale vs Tailscale](https://dev.to/selfhostingsh/headscale-vs-tailscale-self-hosted-control-plane-1h1f)

### Inferences
- Tailscale's failure model suits a small fleet. A control-plane outage of minutes to hours does not stop running tasks. It does stop fleet changes, such as adding a worker or revoking a lost laptop. The coordinator should therefore not depend on the control plane for ongoing task traffic, only for membership changes.
- Headscale moves the control plane onto a machine the operator owns, which removes the third-party dependency. The cost is that the operator now runs, patches and backs up that control server. With one operator and fewer than 10 nodes, the hosted Tailscale control plane is likely the lower total weight. Headscale wins only if self-hosting or offline independence is a hard requirement.
- Fleet transport: on Macs that run the App Store or standalone Tailscale app, use plain OpenSSH over the tailnet addresses, not Tailscale SSH. This gives one SSH mechanism (keys or SSH certificates) for both Mac and Linux workers. Tailscale ACLs then limit which hosts can reach port 22.
- For the coordinator-to-worker task channel, SSH (running `evolve` on the worker as a remote command, plus git-over-SSH for objects) avoids a separate mTLS PKI. mTLS is worth its weight only if workers expose a long-lived HTTP or gRPC service.

### Gaps
- I did not fetch primary docs for plain WireGuard (manual key distribution, no NAT traversal coordinator), OpenSSH certificates (`ssh-keygen -s`, `TrustedUserCAKeys`, validity windows) or mTLS. I cannot cite their operational weight or failure behaviour from this pass. Background knowledge: plain WireGuard has no control plane to fail, but every peer change is a manual config edit on every peer; SSH certificates avoid per-host `authorized_keys` churn but need a CA key the operator guards.
- The Tailscale SSH page does not say how Tailscale SSH behaves when the control plane is unreachable, or what happens to check-mode re-authentication then.
- No 2026-specific Headscale release notes were found. Check headscale.net for current feature parity.

## Moving code and artifacts: git fetch/push over SSH, git bundle, partial and shallow clones, rsync/Mutagen/Syncthing, CAS stores, Go cache sharing — and how to ship exactly tree X and verify the result

### Takeaway
Git's own object model is the right transport. Object IDs are content hashes, so a worker that receives a commit whose `^{tree}` equals X holds exactly tree X, and the coordinator can check the result commit's parent and tree on receipt. Use git-over-SSH fetch and push of task-specific refs, or `git bundle` with `git bundle verify` when there is no live connection. File-sync tools (rsync, Mutagen, Syncthing) give no snapshot identity and are the wrong primitive for tree-bound work. A Go build cache can be shared with `GOCACHEPROG` (no longer experimental since Go 1.24), but every shared entry is a trust decision.

### Cited Findings
- A git bundle is a `.pack` file "with a header indicating what references are contained within the bundle." Bundles are used for "'offline' transfer of Git objects without an active 'server'." — [git-bundle docs](https://git-scm.com/docs/git-bundle)
- `git bundle create file old..new` produces a bundle that "will require the revision `old` (and any objects reachable from it) to exist" on the receiver. `git bundle verify` checks "that a bundle file is valid and will apply cleanly to the current repository", lists missing prerequisite commits, and exits nonzero if the bundle is invalid. — [git-bundle docs](https://git-scm.com/docs/git-bundle)
- Bundle limits: revisions must be accompanied by ref names (a bare SHA is refused with "Refusing to create empty bundle"). Push into a bundle is "not supported". Bundles carry no index, working tree, stash, config or hooks. Bundle format v3 adds capabilities such as an object filter. — [git-bundle docs](https://git-scm.com/docs/git-bundle)
- You can clone, fetch and `ls-remote` from a bundle file as if it were a remote. The docs show an incremental workflow that tags the last-sent commit and later bundles `lastR2bundle..master`. — [git-bundle docs](https://git-scm.com/docs/git-bundle)
- In protocol v2, "want <oid>: … Wants can be anything and are not limited to advertised objects." `want-ref <ref>` (if the server advertises `ref-in-want`) fetches a named ref, and the server returns `<oid> <refname>` pairs. `filter <filter-spec>` supports partial clone and partial fetch. `deepen`, `deepen-since` and `deepen-not` support shallow fetches. — [git protocol-v2 docs](https://git-scm.com/docs/protocol-v2)
- `uploadpack.allowReachableSHA1InWant` (Git 2.5, 2015, older) lets `upload-pack` serve a commit by SHA if it is reachable from any ref. An unreachable commit still fails. — [Fredrik Medley patch thread on lore.kernel.org](https://lore.kernel.org/all/xmqqvbfxeb0n.fsf@gitster.dls.corp.google.com/T/); [Atlassian BSERV-8268](https://jira.atlassian.com/browse/BSERV-8268)
- Mutagen's default `two-way-safe` mode auto-resolves conflicts only when no unsynchronized data is lost. Unresolvable conflicts stay in session state. `one-way-replica` makes beta an exact copy of alpha. — [Mutagen synchronization docs](https://mutagen.io/documentation/synchronization/); [Mutagen safety mechanisms](https://mutagen.io/documentation/synchronization/safety-mechanisms/)
- In REAPI, an Action is identified by "the digest of their wire format encoding". It names `command_digest`, `input_root_digest` (a Merkle `Directory` tree in the CAS) and `platform`. `Directory` children must be sorted and uniquely named for "canonical form", which is what makes equivalent trees hash the same. The ActionCache keys results by Action digest. Serving from cache is correct only if the Action is reproducible. `do_not_cache` marks actions that "cannot be cached, and in-flight requests for the same `Action` may not be merged." — [remote_execution.proto](https://github.com/bazelbuild/remote-apis/blob/main/build/bazel/remote/execution/v2/remote_execution.proto)
- REAPI `Platform` is "a set of requirements, such as hardware, operating system, or compiler toolchain." Property names are server-defined. — [remote_execution.proto](https://github.com/bazelbuild/remote-apis/blob/main/build/bazel/remote/execution/v2/remote_execution.proto)
- Go 1.24 (released 2025-02-11) made `GOCACHEPROG` non-experimental. With it, the go command's build and test cache is served by a child process that speaks a JSON protocol (issue #59719). — [Go 1.24 release notes](https://go.dev/doc/go1.24); [Go 1.24 blog](https://go.dev/blog/go1.24)
- Third-party GOCACHEPROG backends exist. `gocacheprog` (vearutop) has shim, daemon and direct modes for CI. `gobuildcache` (richardartoul) uses S3 as its backend and "performs zero automatic GC or trimming." Depot sells a hosted Go remote cache. — [vearutop/gocacheprog](https://pkg.go.dev/github.com/vearutop/gocacheprog); [richardartoul/gobuildcache](https://pkg.go.dev/github.com/richardartoul/gobuildcache@v1.0.0); [Depot blog](https://depot.dev/blog/go-remote-cache)

### Inferences
- **Proposed "exactly tree X" protocol (git-native; design inference, not a cited recipe):**
  1. The coordinator pins the task base as a ref, for example `refs/evolve/tasks/<id>/base` → commit C, where `C^{tree} == X`. A ref avoids depending on `allowReachableSHA1InWant`, and bundles need ref names anyway.
  2. The worker keeps a long-lived clone of the coordinator's repo and runs `git fetch coordinator refs/evolve/tasks/<id>/base`, or receives `git bundle create t.bundle <last-acked>..refs/evolve/tasks/<id>/base` and runs `git bundle verify`.
  3. Before starting, the worker asserts `git rev-parse C^{tree} == X` and starts from a clean worktree at C.
  4. The worker commits the result as R, with `R^1 == C`, and pushes to `refs/evolve/results/<id>/<attempt>`, or returns a bundle `C..R`.
  5. On receipt the coordinator checks four things: R's parent is C, `R^{tree}` equals the tree SHA the worker claims, the diff touches only allowed paths, and the attestation names `R^{tree}`. Git recomputes object hashes when it indexes a received pack, so a claimed tree SHA cannot point at different bytes. SHA-1 collision resistance is the residual assumption (git uses SHA-1DC; SHA-256 repos exist).
  6. Ship applies R onto the current local main in the serial window, so landing stays a single-writer step on the coordinator.
- Shallow or partial fetches (`deepen 1`, `filter blob:none`) cut first-sync cost for new workers. A persistent full clone per worker with incremental fetches is simpler and makes later fetches near-free, because each task differs from main by a few commits.
- rsync, Mutagen and Syncthing move files, not snapshots. They have no atomic "this directory is tree X" notion. Mutagen's two-way modes can mix edits from both sides. Use them at most for non-tree inputs such as large fixtures. They should not carry task code.
- Go build-cache sharing: since Go cache keys are content hashes of inputs, a shared cache is safe against staleness. But it is a write path from every worker into every other worker's builds (cache poisoning). For a fleet whose tests must be trusted, the safer default is a per-host local `GOCACHE` plus a periodic warm-up from main. Add GOCACHEPROG only with read-mostly semantics, for example only the coordinator writes, workers read.
- Treat casync and a full REAPI CAS as unnecessary for 2-10 hosts. Git is already a content-addressed Merkle store for source trees. REAPI's Action concept (command + input root + platform → result) is the useful idea to borrow for result keys (see the result-integrity section).

### Gaps
- Not fetched: Syncthing conflict semantics, casync docs, `transfer.fsckObjects` and `receive.fsckObjects` docs, git partial-clone docs, and the GOCACHEPROG protocol text in issue #59719.
- The protocol-v2 doc does not say whether `uploadpack.allowAnySHA1InWant` or `allowReachableSHA1InWant` still gate arbitrary `want <oid>` in v2. Fetching by ref name avoids the question.

## Distributed locks and admission: single coordinator vs etcd/Consul/Redis leases, fencing tokens, lease expiry and clock skew

### Takeaway
A lease-based lock is safe for correctness only if the protected resource itself rejects stale holders (fencing tokens). Leases measured in physical time across machines are exposed to pauses and clock behaviour. In evolve-loop the correctness-critical resource is the local main ref inside the serial ship window, which already lives on the coordinator. A single-writer coordinator that issues monotonically increasing attempt numbers, and that lands only through a compare-and-swap ref update, gives fencing without running etcd, Consul or Redis.

### Cited Findings
- Kleppmann (2016-02-08, older but still the standard reference): a client can pause (for example a GC pause) past its lease expiry and then make "some unsafe change". "You cannot fix this problem by inserting a check on the lock expiry just before writing back to storage." Network delays cause the same failure. — [Kleppmann, How to do distributed locking](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html)
- A fencing token "is simply a number that increases" on every lock grant. The storage server must "take an active role in checking tokens, and rejecting any writes on which the token has gone backwards." — [Kleppmann](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html)
- Redlock produces no fencing tokens, and its safety depends on timing. Redis expiry uses `gettimeofday`, which can jump. Kleppmann says Redlock is safe only under a synchronous model with bounded delay, pause and clock error, and that consensus systems (Raft, Paxos, Zab) do not depend on timing for safety. — [Kleppmann](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html)
- Efficiency locks (a failure means duplicate work) differ from correctness locks (a failure means corruption). For efficiency, Kleppmann recommends a single Redis node and documenting that locks are approximate. For correctness, he recommends ZooKeeper or "a database with solid transactional guarantees", plus fencing tokens on every resource access. He calls Redlock "neither fish nor fowl." — [Kleppmann](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html)
- etcd: "TTL is defined as a physical time interval". The server and client measure it with their own clocks, so "the server revokes the lease but the client still claims it owns the lease." "The lock APIs cannot be used as mutual exclusion mechanism by themselves"; exclusion comes from "version number validation". The etcd lock "cannot be used for protecting external resources." The authors "interpret that fencing token is revision number in the case of etcd." — [etcd docs, "Why etcd"](https://etcd.io/docs/v3.5/learning/why/)
- The same etcd page calls Consul's locking "not a bulletproof method" and says Consul lacks "multi-version keys, conditional transactions, and reliable streaming watches." It describes etcd as one Raft replication group that "cannot horizontally scale" and has a practical size of "several gigabytes". — [etcd docs, "Why etcd"](https://etcd.io/docs/v3.5/learning/why/) (note: written by etcd, so not neutral on Consul)

### Inferences
- etcd or Consul adds a 3-node Raft cluster to tolerate one failure. In a 2-10 machine home fleet, that cluster would run on the same few machines it coordinates, so it adds operational weight (quorum, upgrades, backups) without removing the main single point of failure: the local main repository on the coordinator. Redis gives only efficiency-grade locks (Kleppmann).
- Single-writer design for evolve-loop:
  - The coordinator holds all task state.
  - Each task attempt gets a monotonically increasing token (task id + attempt number, or one global counter).
  - The worker's result ref and attestation must carry that token.
  - The coordinator accepts a result only if its token equals the current attempt for that task.
  - Landing uses a compare-and-swap ref update (`git update-ref refs/heads/main <new> <expected-old>`), which rejects any write if main moved. That is a fencing check in the "storage" itself.
- Clock skew drops out of the correctness path when only the coordinator measures leases, with its own monotonic clock. Worker clocks can be wrong without harm. Worker timestamps should be informational only.
- Admission (how many tasks a worker takes) becomes a coordinator-side counter per worker. It does not need a distributed semaphore.

### Gaps
- Consul session and lock-delay semantics, and Redis `SET NX PX` docs, were not fetched. The Consul critique above comes from etcd's own comparison page.
- The etcd page gives no recommended cluster size. The 3-node figure is background knowledge, not cited here.

## Failure handling: worker loss mid-task, partitions, stragglers (speculative and hedged execution), idempotent retries, coordinator restart persistence

### Takeaway
With a single coordinator, worker loss and partitions reduce to lease timeouts plus fenced re-dispatch. A late result from a superseded attempt is rejected by token, or accepted only if it is byte-identical. Hedging (Dean and Barroso) is cheap for deterministic test runs. It is expensive and semantically awkward for LLM-generated diffs, because two attempts produce different results. The coordinator must persist the task table and token counter durably. Results themselves are durable as git refs.

### Cited Findings
- Hedged requests: send a duplicate only after the first request passes the ~95th-percentile expected latency. This limits extra load to about 5% while "substantially shortening the latency tail." In the paper's BigTable example, a 10 ms hedge cut tail latency for a 1,000-key fan-out "from 1,800ms to 74ms while sending just 2% more requests." Sources disagree on whether this is p99.9 or p99. — [Dean and Barroso, "The Tail at Scale", CACM 2013, older](https://cacm.acm.org/?p=49369) via [the morning paper summary](https://blog.acolyer.org/2015/01/15/the-tail-at-scale/); [DEV hedging post](https://dev.to/gabrielanhaia/request-hedging-the-tail-at-scale-technique-most-teams-skip-2j37)
- Losing hedges should be cancelled to avoid wasted work. "Tied requests" enqueue on several servers that cancel each other once one starts. — [the morning paper summary](https://blog.acolyer.org/2015/01/15/the-tail-at-scale/)
- REAPI precedent: `do_not_cache` actions "may not be merged" with in-flight duplicates. Cached results are correct only if the action is reproducible. — [remote_execution.proto](https://github.com/bazelbuild/remote-apis/blob/main/build/bazel/remote/execution/v2/remote_execution.proto)
- Tailscale precedent: nodes cache peer state so the data plane survives control-plane loss, but control actions block until the control plane returns. — [Tailscale KB 1091](https://tailscale.com/kb/1091/what-happens-if-the-coordination-server-is-down)

### Inferences
- **Worker loss mid-task:** the coordinator's lease (heartbeat timeout on its monotonic clock) expires. The task returns to the queue with attempt n+1. Any later push from attempt n is rejected by token (see the locks section). The worker's partial worktree is garbage, and nothing reached main.
- **Partition:** a partitioned worker keeps running. Its result is fenced out if the attempt was re-dispatched, and accepted if not. Accepting is safe because the result is still checked against its base tree and re-ships through the serial window. Set the lease timeout well above the longest normal heartbeat gap, including Mac sleep and wake, so that brief partitions do not cause duplicate LLM spend.
- **Stragglers:** hedge only deterministic, cheap-to-duplicate stages such as test or gate runs on a tree, where duplicate results must agree, which is itself a cross-check. Do not hedge LLM build stages by default. Each hedge doubles token spend and yields a different diff that needs its own review. If you hedge LLM work anyway, treat the attempts as competing candidates, not duplicates.
- **Idempotent retries:** key every result by (task id, base tree SHA, attempt token). A retried dispatch with the same key must return the stored result, not re-run. Test or gate runs keyed by (tree SHA, toolchain, OS/arch, command) are naturally idempotent and cacheable, as REAPI's ActionCache is.
- **What the coordinator must persist (fsync before acknowledging):**
  - the task table: id, base commit/tree, state, attempt token, assigned worker, lease deadline, and the budget already spent;
  - the global token counter, which must never move backwards after a restart;
  - the result refs (already durable in git);
  - the attestations and gate records (already tree-bound files).
- **Coordinator restart:** treat every in-flight lease as unknown. Either probe each worker for its current (task, attempt) or expire them all and bump tokens. Re-dispatch costs LLM spend, so probing first is cheaper. Workers must not need the coordinator to finish a running task; they hold the result until they can push it, as Tailscale nodes keep running on cached state.

### Gaps
- MapReduce "backup tasks" (Dean and Ghemawat 2004) were not fetched as a primary source for speculative re-execution.
- No source covers hedging cost models for LLM-agent tasks. The "do not hedge LLM stages" point is reasoning, not a cited result.
- The original CACM paper text was not fetched directly. Figures come from secondary summaries that disagree on the percentile label.

## Result integrity and provenance: trusting remote test results, SLSA/in-toto attestations, signing, binding results to (tree SHA, toolchain, OS/arch, binary hash), Go reproducibility across darwin/linux, same-OS gates

### Takeaway
Trusting a remote test result means trusting the worker that produced it. SLSA makes this explicit: `builder.id` names everything trusted to run the build faithfully. A small fleet can get most of the benefit cheaply:
- a per-worker signing key;
- an in-toto-style statement whose subject is the tree SHA, and whose predicate records toolchain, GOOS/GOARCH, flags, the `evolve` binary hash, the command and the exit code;
- coordinator-side spot re-runs.

Go builds are bit-reproducible across hosts since Go 1.21 when cgo is off and `-trimpath` is used. Test execution is not: tests must run on each OS the code targets.

### Cited Findings
- "Go 1.21.0 is the first Go toolchain with perfectly reproducible builds." A toolchain cross-compiled on another OS matched native builds; the author built a Linux/amd64 toolchain on a Mac and it matched Ubuntu's. For user programs the post recommends `CGO_ENABLED=0` and `-trimpath` so the source path stops mattering. cgo makes "the host C toolchain … a relevant input". `gorebuild` runs nightly and posts results at go.dev/rebuild. (Russ Cox, 2023-08-28, older.) — [go.dev/blog/rebuild](https://go.dev/blog/rebuild)
- Go stamps VCS information into binaries by default, controlled by `-buildvcs`. For git this includes `vcs.revision`, `vcs.time` and `vcs.modified` (dirty tree), readable with `go version -m`. `-buildvcs=false` suppresses it. A repository that exists but cannot be read makes the build fail. — [cmd/go test script version_buildvcs_git.txt](https://golang.org/src/cmd/go/testdata/script/version_buildvcs_git.txt)
- SLSA Provenance v1 has `buildDefinition` (`buildType`, `externalParameters`, `internalParameters`, `resolvedDependencies`) and `runDetails` (`builder.id`, `builderDependencies`, `version`). `builder.id` represents "the transitive closure of all entities that are trusted to faithfully run the build and record the provenance". Accuracy and completeness "are implied by runDetails.builder.id". `resolvedDependencies` is best effort through SLSA Build L3. — [SLSA Provenance v1](https://slsa.dev/provenance/v1)
- An in-toto Statement carries a subject list with digests and a `predicateType`, inside a DSSE envelope with payload type `application/vnd.in-toto+json`. Cosign can sign a local predicate file with a local key file (`cosign attest --predicate <file> --key cosign.key`), so Fulcio and Rekor are not required. Verification uses `cosign verify-attestation`. — [Sigstore cosign attestation docs](https://docs.sigstore.dev/cosign/attestation); [Sigstore verify attestation](https://docs.sigstore.dev/cosign/verifying/attestation/)
- A DSSE envelope can also be produced by hand: compute the pre-authentication encoding (PAE) and sign it with a private key (for example `openssl dgst -sha256 -sign`). — [JFrog, Deploy evidence using your own DSSE](https://docs.jfrog.com/governance/docs/deploy-evidence-directly-using-your-own-dsse-1)
- REAPI precedent for result keys: an action's identity is the digest of (command, input-root Merkle digest, platform). `platform` captures OS, hardware and toolchain requirements. — [remote_execution.proto](https://github.com/bazelbuild/remote-apis/blob/main/build/bazel/remote/execution/v2/remote_execution.proto)

### Inferences
- **Result key:** bind each gate or test record to the tuple (tree SHA, `go version` string, GOOS/GOARCH, CGO_ENABLED, GOFLAGS and build tags, `evolve` binary SHA-256, test command and argv, worker id), and add the exit code and a digest of the full log. This is the REAPI Action idea applied to evolve's tree-bound attestations. A record from darwin/arm64 does not satisfy a linux/amd64 gate, because the tuples differ.
- **Signing:** with 2-10 machines, give each worker an ed25519 key and have the coordinator keep an allowlist. `ssh-keygen -Y sign` or cosign with a local key (no transparency log) both work. The coordinator verifies the signature before it accepts a record. Keyless Sigstore (Fulcio, Rekor) adds an internet dependency and public log entries that a local-main workflow does not need.
- **Trust calibration:** a signature proves which worker said a result, not that the result is true. Cheap cross-checks:
  - the coordinator re-runs a random sample of remote test runs, or always re-runs the final pre-ship gate on the tree it is about to land;
  - two workers run the same deterministic gate and must agree (the hedging section's duplicate runs serve here);
  - Go binaries built on two hosts with `CGO_ENABLED=0 -trimpath` must hash identically, which detects a tampered or drifted toolchain.
- **Binary identity:** the `evolve` binary should be built once on a trusted host, hashed, and distributed. Its embedded `vcs.revision` and `vcs.modified=false` tie it to a commit. Workers report the hash they ran, and the coordinator rejects unknown hashes.
- **Same-OS gates:** Go cross-compilation means `go build` and `go vet` for linux can run on a Mac. But `go test` executes code, so OS-specific behaviour shows only on that OS: build-tagged files (`_darwin.go`, `_linux.go`), filesystem semantics (case-insensitive APFS by default versus case-sensitive ext4), file locking, signals, `/proc`, and process-group handling. Gates that test production behaviour must run on the production OS/arch. If production means the Macs the loop runs on today, darwin/arm64 is the required target, and Linux workers add coverage without replacing it. Unit tests free of OS-specific code can run anywhere, but their record must still name the OS/arch.
- cgo, if `evolve` ever uses it, breaks cross-host reproducibility unless the C toolchain is pinned (go.dev/blog/rebuild). Keep `CGO_ENABLED=0` as a fleet invariant and record it in the tuple.

### Gaps
- The in-toto attestation spec repository (Statement v1 field list) was not fetched directly. The Statement shape above comes from Sigstore and library docs.
- No source measured how often Go test results differ between darwin/arm64 and linux/amd64 for a real codebase. The same-OS list is reasoning from known platform differences, not a cited study.
- `ssh-keygen -Y sign` docs were not fetched.
- The newest SLSA version (v1.1 or v1.2, mentioned in third-party docs) was not checked. The field names above are from v1.

## Cost and energy of a small home-lab fleet: Mac mini M4/M4 Pro, MacBook, Linux mini PC; performance per watt for Go compile/test; sleep and wake-on-LAN; adding a machine vs upgrading

### Takeaway
Apple silicon Mac minis idle at about 3-5 W at the wall (Apple: M4 4 W idle, 65 W max; M4 Pro 5 W idle, 140 W max). Intel N100 mini PCs idle at about 5-12 W. Idle cost per always-on box is therefore about $10-30 a year, and machine count barely matters for energy; RAM, cores and operator time matter more. Remote wake is fragile: wake-on-LAN works only on the same subnet, mostly wired. macOS 26.5 (2026) adds "start up when power is connected: Always" for Mac mini 2024+, which allows smart-plug power-on, but FileVault then needs an SSH unlock. I found no source with measured Go-compile performance per watt.

### Cited Findings
- Apple's measured wall power, with idle meaning "only Finder open" at default power settings:
  - Mac mini (2024) M4, 16 GB, 256 GB: idle 4 W, max 65 W.
  - Mac mini (2024) M4 Pro, 64 GB, 8 TB: idle 5 W, max 140 W.
  - Mac mini (2023) M2, 24 GB: idle 7 W, CPU max 50 W.
  - Mac mini (2023) M2 Pro, 32 GB: idle 7 W, CPU max 100 W.

  Figures include "all power supply and system losses." — [Apple Support 103253](https://support.apple.com/en-us/103253)
- ENERGY STAR listing for the M4 Pro Mac mini, 24 GB (model A3239): short idle 3.6 W, long idle 3.0 W, sleep 0.7 W. — [ENERGY STAR certified computers 4513880](https://www.energystar.gov/productfinder/product/certified-computers/details/4513880/export/pdf/download)
- Jeff Geerling measured an M4 Pro Mac mini (24 GB, gigabit Ethernet) idling at about 3.5 W. This figure comes from a search snippet; the page was not fetched. — [jeffgeerling.com](https://jeffgeerling.com/node/3419)
- Intel N100 mini PCs: ServeTheHome measured N100 and N200 fanless appliances at about 10.5-12 W idle, and noted that 35 W-TDP 1L PCs such as the HP Elite Mini 600 G9 idle under 8 W. Other wall-meter tests report about 5-9 W idle and about 13-18 W under light load. — [ServeTheHome N100 power](https://servethehome.com/fanless-intel-n100-firewall-and-virtualization-appliance-review/4); [LinuxLinks DreamQuest N100](https://www.linuxlinks.com/dreamquest-n100-mini-pc-running-linux-power-consumption/); [Jeff Geerling, N100 vs Raspberry Pi (2025)](https://jeffgeerling.com/blog/2025/intel-n100-better-value-raspberry-pi); [minilabhq on measuring idle](https://minilabhq-com.pages.dev/posts/measuring-mini-pc-idle-wattage)
- PassMark CPU Mark (not a compile test): M4 Pro 14-core 38,376 versus Ryzen 5 9600X 30,019 (65 W TDP), and M4 Pro 37,982 versus Ryzen AI 9 HX 370 34,992. These pages report no power under load. — [cpubenchmark M4 Pro vs 9600X](https://cpubenchmark.net/compare/6345vs6199/Apple-M4-Pro-14-Core-vs-AMD-Ryzen-5-9600X); [cpubenchmark M4 Pro vs HX 370](https://www.cpubenchmark.net/compare/6345vs6143/Apple-M4-Pro-14--vs-AMD-Ryzen-AI-9-HX-370)
- Jeff Geerling (2026-06-12):
  - macOS 26.5 adds System Settings > Energy > "Start up when power is connected: Always" for Mac mini 2024+, Mac Studio 2025+ and iMac 2024+. An M4 Mac mini "booted up within 2 seconds" when a smart outlet restored power.
  - Wake-on-LAN (since Mac OS X 10.4) wakes a Mac from sleep with a magic packet.
  - With FileVault on, "you will first need to log in via SSH and enter the password for an admin account" after a remote boot.
  - Bug: if you choose Shut Down at the login window without logging in, the Mac does not power back on (Apple Feedback FB23071345).

  — [Jeff Geerling, "You can finally power on a Mac remotely"](https://jeffgeerling.com/blog/2026/power-on-your-mac-remotely)
- Wake-on-LAN uses broadcast frames, so it "generally only works when both devices are on the same subnet." Most 802.11 interfaces do not keep a link in low-power states and cannot receive a magic packet. — [Wikipedia, Wake-on-LAN](https://www.wikipedia.org/wiki/Wake-on-LAN)
- Apple's Bonjour Sleep Proxy lets a LAN device answer for a sleeping Mac and wake it when its services are requested. — [Wikipedia, Bonjour Sleep Proxy](https://en.wikipedia.org/wiki/Bonjour_Sleep_Proxy)
- Mac wake-on-LAN reliability, anecdotal: a headless M1 Mac mini user reports wake failing even with "Wake for network access" on and wired Ethernet. A remote-access vendor support guide says WoL is not supported for Mac hosts on Wi-Fi. A TeamViewer claim that Apple silicon Macs do not reliably support third-party WoL is second-hand. — [MacRumors thread](https://forums.macrumors.com/threads/how-to-remotely-trigger-sleep-and-wake.2446744); [TidBITS Talk](https://talk.tidbits.com/t/wake-on-lan-with-apple-silicon/33183); [Apple dev forums, darkwake and WoL](https://developer.apple.com/forums/thread/771999)

### Inferences
- **Energy cost:** a 4 W idle box uses about 35 kWh a year (4 W × 8,760 h); a 10 W N100 about 88 kWh. At an assumed $0.30/kWh, that is about $10 and $26 a year. Even 10 always-on Mac minis at idle cost about $100 a year. Energy should not drive the fleet-size decision, and an always-on policy is cheaper in operator time than sleep and wake orchestration.
- **Under load:** the M4's 65 W maximum and the M4 Pro's 140 W maximum are ceilings. A Go `go test ./...` wave keeps cores busy for minutes, not hours, so energy per wave is tens of Wh. This is a rough estimate, not measured.
- **Sleep policy for workers:** Mac workers should be wired, set never to sleep, and use the macOS 26.5 "start up when power is connected" setting plus a smart plug for hard recovery. FileVault on a headless worker forces an SSH unlock after each power cycle, so weigh FileVault against unattended recovery. Linux mini PCs support standard WoL on wired NICs. The coordinator's lease timeout must tolerate wake latency if sleeping workers are allowed.
- **Add a machine vs upgrade:**
  - LLM-bound agent stages are waits on remote APIs and cost little local CPU.
  - Local Go test and gate suites are the CPU-heavy part. This project's own operating notes record that concurrent full suites starve a host, which is an internal observation, not a web source.
  - So when suite concurrency per host is the bottleneck, adding a host adds suite slots almost linearly. Upgrading one host (M4 → M4 Pro) shortens each suite but keeps one shared disk, RAM pool and failure domain.
  - Adding a host also adds operator weight: OS updates, keys, toolchain drift checks. Past about 4-6 workers, the single coordinator's serial ship window, not worker count, likely becomes the throughput limit. This is reasoning, not measured.
- A MacBook as a worker brings battery, lid-close and sleep behaviour that makes it a poor always-on worker. Treat it as an opportunistic worker with short leases.

### Gaps
- MacBook (M4 or M5 MacBook Air/Pro) idle and load wall power were not fetched.
- I found no source with measured Go compile or test throughput per watt for M4/M4 Pro versus x86 mini PCs. Measuring it locally is the reliable route: `powermetrics` on macOS and RAPL or `turbostat` on Linux, with a fixed `go test ./...` on the evolve tree.
- Mac mini M4 and M4 Pro prices, and higher-RAM pricing, were not fetched, so no cost-per-core comparison is given.
- Apple's own documentation for "Wake for network access" on Apple silicon, and for the macOS 26.5 power-on setting, was not fetched. The 26.5 detail rests on Geerling's post.
