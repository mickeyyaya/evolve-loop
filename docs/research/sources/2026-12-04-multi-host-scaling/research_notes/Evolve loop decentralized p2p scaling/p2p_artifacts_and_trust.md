# P2P artifact sharing and peer trust for a single-owner evolve fleet (2-10 macOS/Linux hosts), as of 2026-12-04

Scope note: these notes extend the centralized basics already settled (git transport, pinned ref + `C^{tree}` check, GOCACHEPROG stable since Go 1.24, signed per-worker result records). They cover only peer-to-peer forms and the cost of decentralization. Local toolchain checked: `go version go1.27.2 darwin/arm64`.

## Q1. Git as a p2p DAG: per-peer remotes, git's trust model, git-bug, Radicle

### Takeaway
Plain git is already a workable p2p content layer for a fleet this size: every peer holds a full clone, adds every other peer as a remote over SSH on the tailnet, and checks content by tree SHA. Git's own trust tools (SSH signing, `allowedSignersFile`, `revocationFile`) authenticate *who* claims a ref, but key validity windows rest on signer-chosen timestamps. Radicle is not usable for this fleet in December 2026: each device needs its own identity and delegate entry, private repos are declared unsafe after the September 2026 transport disclosure, and a breaking network rewrite onto Iroh is pending.

### Cited Findings
**Git signing and verification (current git master docs)**
- `gpg.format` accepts `openpgp` (default), `x509`, `ssh` — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)
- `gpg.ssh.allowedSignersFile` is "A file containing ssh public keys which you are willing to trust"; a key present there gets trust level `fully` — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)
- "Since OpenSSH 8.8 this file allows specifying a key lifetime using valid-after & valid-before options." Git checks that the committer or tagger timestamp falls inside the window. The doc adds: "This does not provide any security guarantees as the timestamp can be chosen arbitrarily by the signer." — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)
- `gpg.ssh.revocationFile` is "Either a SSH KRL or a list of revoked public keys"; a key listed there is always treated as trust level "never" and its signatures show as invalid — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)
- `gpg.minTrustLevel`: when unset, verification for merge operations needs at least `marginal`, and other operations need at least `undefined`. Setting it overrides both — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)

**Git transfer integrity**
- `transfer.fsckObjects` (default false) aborts a fetch or receive on a malformed object or a link to a nonexistent object. On the fetch side, the doc warns that because the check does not quarantine, "it cannot be relied upon to leave the object store clean". Malicious objects can get in even when the fetch fails, and malformed objects are left unreferenced in the repository — [git transfer.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/transfer.adoc)
- `transfer.connectivityCheck` (default `full`) checks that all objects reachable from the incoming tips exist locally. `incremental` diffs trees against their parents, and `auto` picks `incremental` at 1000 incoming commits or fewer by default — [git transfer.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/transfer.adoc)
- Hash function status: the official breaking-changes page lists SHA-256 as the default for *new* repos in Git 3.0, says 3.0 has "no planned release date", and says there is no plan to deprecate `sha1` repositories — [Git BreakingChanges](https://git-scm.com/docs/BreakingChanges). A 2026 secondary article says GitHub still lacks SHA-256 repo support — [DEV Community](https://dev.to/truongandev/whats-new-in-git-in-2026-the-road-to-git-30-30e). A DeployHQ claim that SHA-256 became the default in 2.51 conflicts with the official docs and is unreliable — [DeployHQ](https://www.deployhq.com/blog/git-3-0-on-the-horizon-what-git-users-need-to-know-about-the-next-major-release.md)

**git-bug (issues as git objects)**
- git-bug is a "distributed, offline-first" tracker that embeds issues and comments as objects in the git repo. It adds no files to the working tree and syncs over ordinary git remotes. Its README calls it "more than a proof of concept, but still not fully stable" — [git-bug README (fork mirror)](https://github.com/jyn514/git-bug). I did not retrieve its identity data model.

**Radicle (radicle.xyz now redirects to radicle.dev)**
- Identity: a Node ID is an Ed25519 public key, encoded as a `did:key` DID. The key can be made offline with no email. Losing the key means making a new identity — [Radicle Protocol Guide](https://radicle.dev/guides/protocol)
- Repo identity doc at `refs/rad/id`: name, default branch, delegate DIDs, signature threshold. The RID is a SHA-1 digest of the initial identity doc. "the canonical branch is established dynamically based on the signature threshold", and only the default branch is threshold-based today — [Radicle Protocol Guide](https://radicle.dev/guides/protocol)
- Gossip has three message types: Node Announcements (NID plus addresses), Inventory Announcements (which repos a node hosts, used to build the routing table) and Refs Announcements (signed refs, "relayed only to nodes interested in the relevant repository"). Data moves over git's fetch protocol on the same multiplexed connection. Signed refs live in `refs/rad/sigrefs` — [Radicle Protocol Guide](https://radicle.dev/guides/protocol)
- Seeding scope: the default is `followed` (repo delegates plus nodes followed with `rad follow`). `--scope all` takes content from all peers. Public repos are seeded by the team-run `iris` and `rosa` seeds. "You can run your own" seed — [Radicle User Guide](https://radicle.dev/guides/user)
- Multiple machines per person: "each device is required to be identified by its own DID". To push from several devices, you add each device DID as a delegate (`rad id update`). Linking devices to one identity is planned, not shipped — [Radicle User Guide](https://radicle.dev/guides/user)
- NAT: the guide says NAT "typically creates barriers". It gives Tor onion services as the way to connect peers directly without a seed — [Radicle User Guide](https://radicle.dev/guides/user)
- Private repos: an `allow` list of DIDs, with data "not encrypted at rest". The user guide now warns that "severe security vulnerabilities make them unfit for use today" — [Radicle Protocol Guide](https://radicle.dev/guides/protocol); [Radicle User Guide](https://radicle.dev/guides/user)
- September 2026 disclosure: the transport "does not give the confidentiality it was expected to give", and Node IDs can be spoofed to read private repos. "no setting or allow-list protects against them." It was published before a fix existed, and "A major update that will be backward-incompatible is underway" — [LWN via Noise mirror, 2026-09-23](https://noise.getoto.net/2026/09/23/critical-security-vulnerabilities-in-the-radicle-network-protocol/); [InfoQ](https://www.infoq.com/news/2026/09/radicle-network-vulnerabilities/). Secondary sources say the fix replaces the custom Noise transport with Iroh and will hard-partition 1.x from upgraded nodes. I found no shipped fixed release — [InfoQ](https://www.infoq.com/news/2026/09/radicle-network-vulnerabilities/); [LWN](https://lwn.net/Articles/1096200/)
- Earlier, March 2026: a replay attack on signed references affected versions before 1.7.0 and was fixed in 1.7.0 — [Radicle disclosure (search summary, page not fetched)](https://radicle.xyz/2026/03/30/disclosure-of-vulnerability-in-signed-references); [Radicle 1.7.0](https://radicle.xyz/2026/03/18/radicle-1.7.0)

### Inferences
- **Peer remotes.** A fleet of N ≤ 10 needs at most N−1 remotes per peer, for example `peer-<host>` with a URL like `ssh://<host>.tailnet/…/.repo.git`. Fetching a pinned ref from whichever peer has it and checking `C^{tree}` makes the *bytes* self-certifying. What a peer still has to trust is the *claim* attached to a tree ("tree T passed floor F on host H"), so that claim, not the transport, is what gets signed.
- **Peer ref namespaces.** Use per-peer ref namespaces such as `refs/peers/<worker-id>/…`, each written only by its owner, and borrow Radicle's sigrefs idea: each peer signs a snapshot of its own refs. A peer can then forward another peer's refs without being able to forge them. This copies Radicle's design without adopting its network stack.
- **Key windows.** `valid-before` / `valid-after` in `allowedSignersFile` cannot revoke a compromised key, because the signer chooses the timestamp. Revocation needs `revocationFile` (a KRL), distributed to every peer.
- **Fetch hygiene.** Set `transfer.fsckObjects=true` on peer fetches. Treat it as hygiene, not security, because the fetch side does not quarantine. Security comes from the tree SHA plus the signature on the claim.
- **SHA-1 dependency.** SHA-1 object IDs remain the practical default in 2026. Binding results to SHA-1 tree IDs depends on git's collision-detecting SHA-1. For one owner who never takes trees from strangers, that risk is low.
- **Radicle verdict: no, not now.**
  - A single owner gets nothing from Radicle's open-network seeding, and every host would be a separate delegate DID.
  - Threshold canonicalization covers only the default branch.
  - The private-repo path is broken, and the transport is about to break wire compatibility.
  - Watch the Iroh-based major release. If it ships and settles, Radicle's per-device signed refs and gossip become worth another look.

### Gaps
- I could not fetch the primary radicle.dev September 2026 disclosure, so I do not have the exact affected-version list or the interim workarounds.
- I did not retrieve git-bug's identity model or its current (2026) maturity.
- I did not verify the `namespaces=` and `cert-authority` options of OpenSSH `allowed_signers` against the ssh-keygen(1) man page in this session.

## Q2. Content-addressed p2p stores and p2p Go build-cache sharing via GOCACHEPROG

### Takeaway
Every content-addressed store here (Iroh blobs, IPFS, Bazel CAS, Nix store paths) verifies *bytes* by hash for free. None can verify the *key→result mapping* (action→output), and that mapping is where cache poisoning lives. The go command does no checking of what a GOCACHEPROG child returns, so a peer-querying plugin must do all verification itself. All the GOCACHEPROG plugins found are client→central-store (S3, Redis, HTTP). I found no peer-to-peer one.

### Cited Findings
**GOCACHEPROG protocol and what the go command trusts**
- The child process speaks JSON over stdin/stdout. It must first send a Response with ID 0 listing `KnownCommands`. Commands are `get`, `put` and `close`. A `get` returns `Miss`, or else `OutputID`, `Size`, `Time` and `DiskPath`. The body must be a local file that exists "at least until a "close" request" — [cacheprog.go](https://raw.githubusercontent.com/golang/go/master/src/cmd/go/internal/cacheprog/cacheprog.go)
- On `get`, the go command only checks that `OutputID` has the right length. It copies `Size` from the response unchecked and records `DiskPath` without opening or hashing it. On `put`, the go command computes the SHA-256 `OutputID` itself from local data — [prog.go](https://raw.githubusercontent.com/golang/go/master/src/cmd/go/internal/cache/prog.go)
- Test results live in the same cache: "The -testcache flag causes clean to expire all test results in the go build cache." — `go help clean`, Go 1.27.2 (local); [cmd/go docs](https://pkg.go.dev/cmd/go#hdr-Remove_object_files_and_cached_files)
- Test-cache scope: "Tests that open files within the package's module or that consult environment variables only match future runs in which the files and environment variables are unchanged." `-count=1` is "the idiomatic way to disable test caching" — `go help test`, Go 1.27.2 (local); [cmd/go docs](https://pkg.go.dev/cmd/go#hdr-Test_packages)

**Existing GOCACHEPROG plugins (all centralized backends)**
- `tailscale/go-cache-plugin`: S3-backed, with an optional caching module proxy (`--modproxy`). The latest release found is v0.1.1 (2025-06-18) — [pkg.go.dev](https://pkg.go.dev/github.com/tailscale/go-cache-plugin)
- `richardartoul/gobuildcache`: S3 Express One Zone, shared across a fleet of CI VMs, with asynchronous backend writes and no automatic GC — [pkg.go.dev](https://pkg.go.dev/github.com/richardartoul/gobuildcache)
- `platacard/cacheprog`: S3/MinIO plus an HTTP storage adapter — [GitHub](https://github.com/platacard/cacheprog)
- `vearutop/gocacheprog`: a direct mode, or a shim mode with a local daemon on a Unix socket — [pkg.go.dev](https://pkg.go.dev/github.com/vearutop/gocacheprog)
- `yonesko/gocacheprog`: Redis-backed — [pkg.go.dev](https://pkg.go.dev/github.com/yonesko/gocacheprog)
- No search turned up a plugin where peers share cache entries with each other directly.

**Iroh / iroh-blobs**
- BLAKE3 verified streaming: "the requester will notice if data is incorrect after at most 16 KiB". Data and the BLAKE3 outboard (hash tree) are stored separately. HashSeq blobs hold sequences of 32-byte hashes. Chunks only move from absent to present, so downloads from several sources commute. The default store keeps small blobs inline in redb and large blobs as files — [iroh-blobs DESIGN.md](https://docs.rs/crate/iroh-blobs/latest/source/DESIGN.md)
- Maturity conflict: the 0.9x docs and one fork say "this version of iroh-blobs is not yet considered production quality", and recommend 0.35 for production — [iroh-blobs 0.97 docs](https://docs.rs/crate/iroh-blobs/latest); [arachne-iroh-blobs](https://docs.rs/arachne-iroh-blobs). The DESIGN.md I read (0.105.0 per the fetch) has no such warning.
- Iroh 1.0 (core transport) is released and promises wire and API stability across 1.x. The latest crate is 1.0.3 — [Iroh 1.0 blog](https://iroh.computer/blog/v1); [docs.rs iroh 1.0.3](https://docs.rs/crate/iroh/latest)
- Connections go first through a "home relay", then QUIC NAT traversal. 1.0 also fixed hole punching when the server is behind a hard NAT. The n0 public relays for v0.9x and 1.0 release candidates shut down on 2026-09-30, and for v0.35 on 2026-12-31 — [Iroh 1.0 blog](https://iroh.computer/blog/v1); [iroh 1.0.0-rc.1](https://iroh.computer/blog/iroh-1-0-0-rc-1)
- Iroh is Rust-first. A Go binding exists, `tmc/go-iroh` (v0.2.3) — [pkg.go.dev go-iroh](https://pkg.go.dev/github.com/tmc/go-iroh@v0.2.3). I did not check its maturity.

**IPFS / kubo private swarm**
- A private swarm requires every node to share one `swarm.key`. A 2026 hands-on report:
  - removes all bootstrap nodes and delegated routers, uses DHT routing plus a 24/7 relay server, and adds peers by hand;
  - finds that "If you add data to your node, it remains local until another node pulls in the content", and that unpinned data can be garbage-collected on peers;
  - concludes the setup is "pretty much useless for most people", with Syncthing or Nextcloud fitting better — [Solène, 2026-08-21](https://dataswamp.org/~solene/2026-08-21-your-own-ipfs-network.html)
- Private swarms cannot use the public DHT or IPNI indexers, so you build your own discovery — [discuss.ipfs.tech](https://discuss.ipfs.tech/t/optimizing-private-ipfs-building-a-private-indexer-for-swarmkeyd-networks/20081)
- The only way to revoke one node is to rotate the whole network's key, because anyone holding the key is trusted indefinitely — [discuss.ipfs.tech](https://discuss.ipfs.tech/t/discussion-identity-revocation-and-node-roles-in-private-ipfs-networks/20247)

**Peer-to-peer Nix caches**
- peerix runs a local substituter on every host and discovers other peerix daemons on the LAN. Each host generates its own binary-cache signing key — [NixOS Discourse (2021)](https://discourse.nixos.org/t/introducing-peerix-share-your-nix-store-between-your-computers/15544); [Solène, 2022](https://dataswamp.org/~solene/2022-08-25-nixos-with-peerix.html)
- A forum user calls the original peerix "unmaintained" and says it "sometimes doesn't work well". Its last update was May 2024 (older). A fork adds LAN broadcast and an Iroh mode, at v0.0.1 only — [NixOS Discourse](https://discourse.nixos.org/t/nix-store-cache-in-local-network/28972); [search summary for sophronesis/peerix](https://worker-github.zxx930427.workers.dev/sophronesis/peerix)
- A 2023 Nix working group on a p2p binary cache produced no visible shipped result — [NixOS Discourse (2023)](https://discourse.nixos.org/t/peer-to-peer-binary-cache-rfc-working-group-poll/29568)
- Remote builders: adding a user to `trusted-users` "is essentially equivalent to giving that user root access". Copies fail with "lacks a signature by a trusted key" unless `require-sigs` is weakened. Content-addressed derivations are cited as a way to avoid trusting the builder user — [NixOS Discourse](https://discourse.nixos.org/t/evaluating-the-security-implications-of-a-company-wide-nix-remote-builder/19417); [Discourse ssh-ng thread](https://discourse.nixos.org/t/why-does-copying-closure-over-ssh-ng-fail-where-ssh-succeeds/79574); [NixOS wiki](https://wiki.nixos.org/wiki/Distributed_build)
- Tweag's Trustix compares build outputs for one input across independent builders to decide trust. I did not fetch the README this session — [tweag/trustix](https://github.com/tweag/trustix)

**Bazel REAPI CAS as a model**
- Official guidance: "Take care in who has the ability to write to the remote cache. You may want only your CI system to be able to write to the remote cache." — [Bazel remote caching](https://bazel.build/remote/caching)
- `--remote_upload_local_results=false` is client behaviour, not an authorization barrier. Writes must be denied at the server — [VirtusLab Bazel book §6.2.3](https://bazel.virtuslab.com/book/6~2~3/)
- CREEP (CVE-2025-36852): a first-writer-wins race lets untrusted builds poison a cache that trusted builds read — [Nx blog](https://nx.dev/blog/creep-vulnerability-build-cache-security)
- A Bazel developer advises restricting action-cache uploads to trusted parties, preferably remote executors with no network — [bazel-discuss](https://groups.google.com/g/bazel-discuss/c/0005BAB_mlI)

**BitTorrent**
- I did not research BitTorrent-specific sources. See Gaps.

### Inferences
**What a p2p GOCACHEPROG plugin would look like (design sketch, not an existing project)**
1. A local disk cache stays authoritative for its own `put`s.
2. On a local miss, the plugin sends `get(ActionID)` to a small set of peers in parallel, with a tight deadline (one LAN or tailnet RTT plus transfer), and keeps a negative cache for misses.
3. On a hit, the plugin downloads the body, checks `sha256(body) == OutputID` itself (the go command will not), writes the body to a local file and returns `DiskPath`.
4. The `ActionID → OutputID` mapping is accepted only from peers whose per-worker key signed it. The mapping is the unverifiable half, like Bazel's action cache versus its CAS.

**Why compiled artifacts carry trust too**
- Compiled packages feed the test binaries. A poisoned `ActionID → OutputID` entry from a compromised peer can therefore turn a red floor green, even with `-count=1`.
- `-count=1` turns off reuse of cached test *results* only. It does not stop reuse of compiled packages from the cache.
- So a p2p build cache is a trust extension into every gate, not just a speed-up. Two possible policies:
  - Accept peer cache entries only for the build phase on hosts in the same trust tier.
  - Never let a peer-served entry be the *only* evidence for a gate verdict: gate hosts rebuild locally, or spot-check (see Q4).

**Expected hit rate and how to fetch**
- Go action IDs fold in the toolchain and target (GOOS/GOARCH), which is a code-level fact I did not verify here. If so, macOS/arm64 and Linux/amd64 peers would share almost nothing. A p2p Go cache pays off only *within* an OS/arch/toolchain class, which in a 2-10 host fleet may be 1-5 hosts.
- With so few peers, a full mesh `get` broadcast is fine, and a DHT is overkill.
- Iroh-blobs' verified streaming and multi-source download fit large artifacts such as test binaries and worktree tarballs. For Go cache entries, the body is usually small, and plain HTTP over the tailnet plus a SHA-256 check gives the same integrity with less stack.

**The test-cache blind spot**
- `go test` tracks only files inside the module. Files read through `..` that leave the module are not part of the cache key.
- Any shared, p2p test-result cache would inherit that blind spot. That is one more reason to keep test results out of peer sharing and share only build actions.

### Gaps
- No source on p2p GOCACHEPROG plugins exists to cite. The sketch above is inference.
- I did not quantify GOCACHEPROG `get` volume per `go test ./...` or peer-lookup latency.
- I did not research BitTorrent-style swarms for build artifacts specifically. Prior knowledge suggests they suit large, many-reader blobs, not a 2-10 host fleet, but I have no source for that.
- I did not verify whether Go ActionIDs include GOOS/GOARCH in the current source.

## Q3. Syncthing for worktrees: fit and misfit

### Takeaway
Syncthing is the wrong tool for `.git` directories and live worktrees: it has no notion of git's multi-file consistency, and concurrent writers corrupt repos. It fits a narrow role: one-directional distribution of finished, immutable artifact directories, such as signed result bundles, from a "Send Only" producer.

### Cited Findings
**Protocol facts**
- The device ID is the SHA-256 of the device's X.509 certificate. Authentication is by the TLS 1.3+ certificate, and "the connection MUST be dropped if the remote device does not pass authentication." — [BEP v1 spec](https://docs.syncthing.net/specs/bep-v1.html)
- Blocks are 128 KiB to 16 MiB, choosing the smallest size that gives fewer than 2000 blocks. Version vectors use the first 64 bits of the device ID as the ID. The global model takes the highest change version per file — [BEP v1 spec](https://docs.syncthing.net/specs/bep-v1.html)
- An `introducer` flag lets trusted devices introduce others. RECEIVE_ENCRYPTED folders exist for untrusted devices — [BEP v1 spec](https://docs.syncthing.net/specs/bep-v1.html)
- Versioning modes are trash can, simple, staggered and external, and they apply only to changes received from other devices. For a local change, Syncthing "will not and can not archive the old version" — [Syncthing versioning docs](https://docs.syncthing.net/users/versioning.html)

**Git in a synced folder (community reports, anecdotal)**
- Concurrent changes on two sides get "merged" into a state that "is not something that is consistent in the Git world. The result is a corrupt repository." — [Syncthing forum](https://forum.syncthing.net/t/resolving-sync-conflicts-in-git-folder/11969)
- Syncing while `.git` is being written is "a big no no", and regulars advise git push/fetch or excluding `.git` — [Syncthing forum](https://forum.syncthing.net/t/can-syncthing-reliably-sync-local-git-repos-not-github/8404); [Syncthing forum](https://forum.syncthing.net/t/is-putting-a-git-workspace-in-a-synced-folder-really-a-good-idea/1774)

### Inferences
**Why it misfits worktrees**
- An evolve worktree has a `.git` *file* pointing into the shared `.repo.git`, plus per-worktree admin dirs under `.repo.git/worktrees/`.
- Syncing a worktree without its admin dir breaks it. Syncing `.repo.git` with several writers is the documented corruption case.
- Syncthing's file-level last-writer model contradicts tree-SHA binding: a synced tree has no atomic snapshot, so the tree SHA can describe a state that never existed on any single host.

**Where it fits**
- A per-host `outbox/` folder set to "Send Only" on its owner and "Receive Only" elsewhere, holding immutable, signed, content-named files (`<treeSHA>-<worker>.result.json` plus signature).
- There, Syncthing gives mutual-TLS device auth and NAT-tolerant delivery for free.
- git can do the same job with one more fetch, so Syncthing earns its place only if a non-git channel is wanted.

### Gaps
- No official Syncthing document addresses git repos. The evidence is forum reports.
- I did not fetch the separate "Untrusted Device Encryption" spec.

## Q4. Trust among peers: fault model, signing keys, spot-check re-execution, blast radius, enrollment and revocation

### Takeaway
For one owner's 2-10 machines, the right model is crash-fault plus "one host may be compromised". Byzantine quorums are not needed. What gives integrity is:
- per-worker signing keys (SSH signing or minisign) on result claims;
- a trust list that the owner signs and git distributes;
- low-rate, adaptive re-execution of a random sample of peer results, in the style of BOINC adaptive replication.

At this scale the spot checks mostly catch environment drift and nondeterminism, not malice. Enrollment and revocation can be decentralized with a Tailnet-Lock-style signed update chain kept in git. With one owner, though, an owner-held root key is simpler and equally sound.

### Cited Findings
**Volunteer-computing validation (BOINC; mostly older sources)**
- BOINC runs each job on at least 2 hosts and treats a result as valid when they agree. Floating-point differences make "two different results may be equally correct", so options are bitwise, fuzzy or homogeneous-replication comparison — [BOINC wiki: Job replication](https://github.com/BOINC/boinc/wiki/Job-replication)
- Adaptive replication "randomly decides whether to replicate jobs, based on the measured error rate of hosts". When the first instance goes to a low-error host, "with high probability no further instances will be sent". It "is independent of the comparison policy" — [BOINC wiki](https://github.com/BOINC/boinc/wiki/Job-replication)
- The 2019 BOINC paper tracks consecutive validated jobs per (host, app version). Past a threshold, replication becomes probabilistic and its probability falls toward zero — [Anderson, arXiv 1903.01699 (2019)](https://arxiv.org/pdf/1903.01699)
- The wiki lists the threats as hardware faults ("errors in floating-point computation") and volunteers who "maliciously return wrong results", including by reverse-engineering the app's internal validation — [BOINC wiki](https://github.com/BOINC/boinc/wiki/Job-replication)
- Einstein@Home lowered its quorum from 3 to 2 matching results from different volunteers — [arXiv 1303.0028 (2013, older)](https://arxiv.org/pdf/1303.0028)
- Sarmenta's credibility-based fault tolerance combines voting with spot-checking and reports error rates "several orders-of-magnitude smaller than traditional voting for the same slowdown" — [Sarmenta PhD, MIT 2001 (older)](https://dspace.mit.edu/handle/1721.1/16773); [CCGRID 2001 paper](https://groups.csail.mit.edu/cag/bayanihan/papers/ic2001/ic2001.pdf)
- Iterative redundancy reaches the same reliability at lower cost than k-modular or progressive redundancy — [Brun et al., ICDCS 2011 (older)](https://www.cs.washington.edu/homes/brun/pubs/pubs/Brun11icdcs.pdf)

**Signing tools**
- minisign: Ed25519 over a BLAKE2b-512 prehash. "Trusted comments" are signed metadata "that cannot be modified without the secret key", suggested for timestamps, file names and version numbers to stop downgrade attacks. Keys carry an 8-byte random key ID. The page describes no revocation or expiry — [minisign](https://jedisct1.github.io/minisign/)
- cosign keyed blob signing: `cosign sign-blob --key cosign.key --bundle bundle.sigstore.json <file>`. The bundle normally includes "proof of transparency log inclusion". The current sign-blob page does not document a flag to skip the transparency log — [Sigstore: Signing Blobs](https://docs.sigstore.dev/cosign/signing/signing_with_blobs/); [cosign sign-blob ref](https://raw.githubusercontent.com/sigstore/cosign/main/doc/cosign_sign-blob.md)
- SSH signing via git: trust via `allowedSignersFile`, revocation via a KRL in `revocationFile`. Validity windows rely on the signer's timestamp (see Q1) — [git gpg.adoc](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)

**Enrollment and revocation without a central authority: Tailnet Lock as the reference design**
- Each node runs a local tailnet key authority (TKA). Changes are authority update messages (AUMs) chained by parent hash "similar to Git commits". The control plane relays AUMs "but it cannot forge them" — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- An AUM must be signed by a key trusted in the previous state. Removal may "not remove all keys". Forks are resolved deterministically: highest signing-key weight wins, then removal beats addition, then the lower hash wins — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- To recover from a compromised key, you draft a forking update (`tailscale lock revoke-keys`) and sign it on enough trusted nodes to outweigh the compromised keys. This retroactively drops the attacker's changes — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Disablement secrets are 32 random bytes, stored only as Argon2 derivations — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Limits:
  - Enablement and node addition are trust on first use (TOFU).
  - A malicious control plane can still deny service.
  - Every new node stays locked out until a holder of a trusted key signs it.
  - Setup requires at least two signing nodes.
  — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper); [Tailnet Lock docs](https://tailscale.com/docs/features/tailnet-lock)
- Counter-example: a private IPFS swarm has a shared key and no per-node revocation, so revoking anyone means rotating the key for everyone — [discuss.ipfs.tech](https://discuss.ipfs.tech/t/discussion-identity-revocation-and-node-roles-in-private-ipfs-networks/20247)

### Inferences
**Fault model**
- All hosts share one owner, one tailnet and usually the same credentials (CLI subscriptions, SSH agent), so "Byzantine peer" really means "compromised host". A compromised host can usually reach the owner's other secrets anyway.
- So the priority is to *limit blast radius and detect* (signed claims, per-worker keys, spot checks), not to *tolerate* through ≥3f+1 voting.
- The faults that will actually happen are crash, partition, disk-full, clock skew, toolchain or OS drift, and flaky tests. Validation should target those.

**Spot checks for test floors (adapting BOINC)**
- Keep a per-(worker, floor, OS/arch, toolchain) streak of results that later re-execution confirmed.
- Re-run a random sample on a *different* host. The rate starts high for a new or changed worker (for example 100% for the first k results) and decays toward a floor (for example 5%), never zero.
- Any mismatch resets the streak and quarantines that worker's unverified claims.
- Use *bitwise* comparison for build outputs: Go toolchains have been reproducible since Go 1.21 per the Go team's "Perfectly Reproducible, Verified Go Toolchains" post, which I did not re-fetch this session — [go.dev/blog/rebuild](https://go.dev/blog/rebuild).
- Use *verdict-level* comparison (pass/fail plus the set of failing test names) for tests, because test output carries timings.
- A mismatch caused by flakiness rather than fraud is itself a signal worth a ledger entry.

**Signing format**
- minisign trusted comments are a neat fit for binding (tree SHA, Go version, GOOS/GOARCH, flags hash, binary hash, worker ID) into the signed part.
- SSH signing reuses keys and tooling already present (`ssh-keygen -Y sign/verify`, git `allowedSignersFile`), so it needs no new dependency. This is the simpler choice.
- cosign without Rekor adds a large dependency for features (Fulcio, transparency log) that a private fleet will not use.

**Enrollment and revocation**
- Store `fleet/allowed_signers` and `fleet/revoked.krl` in the repo, on a ref that only accepts commits signed by an existing trust-list key. That gives a TKA-like chain where git is the AUM log, and it is decentralized because every peer verifies the chain locally.
- The simpler equivalent: the owner's offline or hardware key is the single root. A new host proves possession of its new key, the owner signs a commit adding it, and peers pick it up on the next fetch.
- Revocation is a signed commit that appends to the KRL. A revoked worker's past claims are re-classified as unverified until re-executed. This mirrors Tailnet Lock's retroactive removal.

**Blast-radius limits**
- Each worker key may sign only claims about its own runs.
- No peer can write another peer's ref namespace.
- Peer-served cache entries never act as gate evidence by themselves.
- Landing on main needs a verdict either re-checked by the landing host or carrying a spot check from a second host.
- Credentials (LLM CLI tokens) stay per-host and never travel through the artifact channel.

### Gaps
- I did not retrieve the BOINC server's current adaptive-replication thresholds, or Sarmenta's exact spot-check formulas.
- I did not confirm whether `cosign sign-blob --key` uploads to Rekor by default in the current cosign version, or the exact flag to turn that off.
- I did not verify OpenSSH `allowed_signers` `cert-authority` support (SSH CA as a root key) against the man page this session.

## Q5. Real-world decentralized systems relevant to a 2-10 host single-owner fleet, and their operational weight

### Takeaway
Most "p2p" systems that work well at small scale are hybrids: a central or elected control plane with a p2p data plane (Tailscale, icecream, Nix remote builders, Consul). The truly masterless ones are either membership-only (Serf) or weak on a single-owner fleet's real needs (IPFS, Radicle).

### Cited Findings
- **Tailscale.** A coordination server (control plane) relays state, while nodes enforce Tailnet Lock signatures locally. The control plane "never sees" lock keys, but it can still deny service — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- **icecream.** It uses "a central server that dynamically schedules the compile jobs to the fastest free server". One scheduler per network. Daemons find it automatically through UDP broadcast. Environments are shipped as tarballs. The docs say: "Never use icecream in untrusted environments" — [icecream README](https://github.com/icecc/icecream); [icecream(7) Debian man page](https://dyn.manpages.debian.org/trixie/icecc/icecream.7.en.html)
- **Nix remote builders.** Builders are listed statically on the client. The connecting user must be in `trusted-users`, which is root-equivalent, and paths need signatures from trusted keys — [NixOS wiki](https://wiki.nixos.org/wiki/Distributed_build); [NixOS Discourse](https://discourse.nixos.org/t/evaluating-the-security-implications-of-a-company-wide-nix-remote-builder/19417)
- **Serf.** Modified SWIM gossip, "masterless", with failure detection from peer observations only. Lifeguard (Serf 0.8, older) cut false failure detections under CPU or network stress. Deployed at more than 10,000 nodes per cluster — [Consul gossip docs](https://developer.hashicorp.com/consul/docs/v1.17.x/architecture/gossip); [HashiCorp Serf 0.8 blog (older)](https://www.hashicorp.com/blog/serf-0-8)
- **Consul.** Recommends 3 or 5 voting servers. A single server is "highly discouraged" except for development. 3 servers tolerate 1 failure and 5 tolerate 2, and even counts add nothing — [Consul fault tolerance](https://developer.hashicorp.com/consul/docs/concept/reliability)
- **Syncthing.** Mutual-TLS device IDs, block exchange, introducers. See Q3 — [BEP v1](https://docs.syncthing.net/specs/bep-v1.html)
- **Radicle.** Delegates per device, team-run public seeds by default, a broken private transport and a pending breaking upgrade. See Q1 — [Radicle User Guide](https://radicle.dev/guides/user)
- **IPFS private swarm.** Needs its own bootstrap, relay and discovery. The author of a 2026 report concludes it is "pretty much useless for most people" — [Solène 2026](https://dataswamp.org/~solene/2026-08-21-your-own-ipfs-network.html)
- **Nix p2p cache (peerix).** Called "unmaintained" — [NixOS Discourse](https://discourse.nixos.org/t/nix-store-cache-in-local-network/28972)

### Inferences
Operational weight for one operator, roughly ordered lightest to heaviest:
1. git over SSH on the tailnet (already present)
2. Syncthing (one daemon, GUI, low upkeep)
3. Serf (embeddable Go library: membership plus events, no consensus)
4. icecream-style central scheduler (one more daemon, a single point of failure)
5. Iroh (a new Rust-first stack, relay dependency or self-hosted relay)
6. Consul (3 servers to be safe, which is a big share of a 2-10 host fleet)
7. IPFS private swarm (bootstrap, relay, GC and pinning to manage)
8. Radicle (per-device delegates, a security state in flux)

Notes on the options:
- Serf is the one masterless piece worth considering, because evolve is Go: `hashicorp/serf` or `memberlist` can embed directly in the binary for "who is alive, what does each host advertise". That claim is not verified against the current API.
- A Raft quorum (Consul or embedded) pays off only when a durable shared state machine is needed, such as task claims or a ledger.
- At N=2 a quorum is impossible: losing either node loses majority. At N=3-4 it ties up most of the fleet as voters.

### Gaps
- I found no first-hand operational reports of Serf, Consul or Syncthing at exactly 2-10 nodes run by one person. The weight ranking is inference.
- I did not verify that Serf or memberlist is still actively maintained in 2026.

## Q6. Honest trade-offs: where decentralization is worse than an elected coordinator at this scale

### Takeaway
At 2-10 hosts with one operator, go p2p for the **data plane**: git objects fetched from any peer, cache blobs, result bundles. Content addressing makes that safe and cheap. Keep the **control plane** to a single coordinator (static or lease-elected): task claims, scheduling, landing on main, the trust-list root. Decentralizing the control plane costs debuggability, duplicate work, convergence lag and operator attention, and buys almost nothing when every machine already has the same owner.

### Cited Findings
- Systems that work at small scale split control from data: icecream's central scheduler — [icecream README](https://github.com/icecc/icecream); Tailscale's coordination server plus locally verified p2p state — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
- Consensus has a floor: Consul needs 3 or 5 voters, and a single server is discouraged for production — [Consul fault tolerance](https://developer.hashicorp.com/consul/docs/concept/reliability)
- First-writer-wins races in shared caches are an exploitable class (CREEP, CVE-2025-36852) — [Nx blog](https://nx.dev/blog/creep-vulnerability-build-cache-security)
- Conflict-tolerant decentralized sync can produce states that never existed (Syncthing plus git) — [Syncthing forum](https://forum.syncthing.net/t/resolving-sync-conflicts-in-git-folder/11969)
- Gossip systems need extra mechanisms to avoid false failure detection under load (Serf Lifeguard) — [HashiCorp Serf 0.8 blog](https://www.hashicorp.com/blog/serf-0-8)
- Decentralized trust has costs in practice:
  - Tailnet Lock leaves new nodes locked out until signed, and recovery needs enough key holders available. The paper does not say how that is coordinated — [Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)
  - Radicle needs per-device delegate management, and a breaking network migration will partition 1.x nodes — [Radicle User Guide](https://radicle.dev/guides/user); [InfoQ](https://www.infoq.com/news/2026/09/radicle-network-vulnerabilities/)

### Inferences
**Where decentralization is worse at this scale**
- **Debuggability.** One coordinator gives one ordered log of claims, dispatches and verdicts. In a p2p design, "why did host C rebuild tree T" means joining N partial logs with skewed clocks. Under the owner's layered-latency rule, a cross-host critical path is far easier to measure through one coordinator's timestamps.
- **Duplicate work.** Without a single claim authority, two peers can take the same task. Avoiding that needs consensus (Raft, which at N=2-3 is fragile or wasteful) or a CRDT claim set that still allows races and wasted `go test` floors. Heavy floors make duplicated work very costly.
- **Convergence lag.** Gossip spreads in O(log N) rounds, and with N ≤ 10 the gain over a coordinator push is nil. Git fetch between peers is pull-based, so a peer sees a new tree only when it fetches. Event-driven peers need a notification channel anyway, which is exactly what a coordinator gives.
- **Complexity budget.** Every p2p layer adds a daemon, a key, discovery, NAT handling and GC policy, for example Iroh's relays and IPFS pinning and GC. One operator also runs the evolve pipeline. The sources here suggest the p2p stores that fit best are the ones already present (git, SSH, the tailnet).
- **Trust root.** With one owner, a "decentralized" trust list still has one human root. Tailnet-Lock-style multi-signer weights add recovery ceremony without removing that root.

**Where p2p wins**
- **Bulk data fan-out.** Fetching trees from the nearest peer and verifying by SHA works with no coordinator in the data path.
- **Availability.** Coordinator downtime does not stop peers from finishing in-flight work or sharing finished artifacts.
- **Locality.** macOS laptops sharing with each other, and Linux boxes sharing with each other, within an OS/arch class.

**Recommended hybrid (inference)**
- A single coordinator (a static choice, or a lease held in a git ref and taken over by an explicit operator step) owns claims, scheduling, landing and the trust-list root.
- Every host keeps a full clone with peer remotes and fetches by tree SHA.
- Every result is a per-worker signed claim.
- An optional per-OS/arch p2p GOCACHEPROG layer verifies `sha256(body) == OutputID` and accepts only signed action mappings.
- The coordinator runs BOINC-style adaptive spot-check re-execution on a second host.
- Revocation is a signed KRL commit.
- Automatic leader election (Raft) is skipped unless measured coordinator downtime justifies it.

### Gaps
- I found no experience report that directly compares a p2p and a coordinator design for a 2-10 host build or test fleet. The trade-offs above are reasoned from the cited system designs, not measured.
