# Multi-host scaling: decentralized peers that agree on one landing log (research, 2026-12)

> The plan that uses this research: [decentralized-multi-host-peers-2026-12](../plans/decentralized-multi-host-peers-2026-12.md). The design: [multi-host-peers](../architecture/multi-host-peers.md). The decision record: [ADR-0181](../architecture/adr/0181-peers-share-one-replicated-landing-log-and-everything-else-is-peer-to-peer.md).

Date: 2026-12-04. Method: we read two research reports and their raw notes, and we read the code at base `312d63550c`. Each local claim names its file, its line or its command. "Synthesis" marks our own inference.

The operator asked on 2026-12-04: "We need a scaling solution to connect multiple Mac mini or MacBook or Linux server or Ubuntu... to distribute the CPU loading and tasks to different connected devices if we have the same skill installed... do the research and come up with the design and plan... all the needed docs". The operator then added: "I want the scaling solution to be decentralized if possible, similar to p2p (no need to be the same, do the research on best options)."

**Sources.** The raw material is in [sources/2026-12-04-multi-host-scaling/](sources/2026-12-04-multi-host-scaling/). The file names hold spaces, so the table names each file in code and links its folder. This dossier cites each file by its short name:

| Short name | File | Folder | What it holds |
|---|---|---|---|
| report 1 | `Evolve loop multi host scaling.md` | [reports/](sources/2026-12-04-multi-host-scaling/reports/) | The baseline: one coordinator and pull-based workers. |
| report 2 | `Evolve loop decentralized p2p scaling.md` | [reports/](sources/2026-12-04-multi-host-scaling/reports/) | The decentralized design: symmetric peers that agree on one small Raft log. |
| note A1 | `Evolve loop decentralized p2p scaling/agreement_single_main.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Consensus, fence tokens, git replicators, failure walk-through. |
| note A2 | `Evolve loop decentralized p2p scaling/decentralized_task_distribution.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Placement, work stealing, claims, quota. |
| note A3 | `Evolve loop decentralized p2p scaling/p2p_artifacts_and_trust.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Git as the data plane, the build cache, signatures, spot checks. |
| note A4 | `Evolve loop decentralized p2p scaling/p2p_membership_discovery.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | The roster, SWIM, libp2p, Iroh, mDNS. |
| note B1 | `Evolve loop multi host scaling/task_scheduling_heterogeneous_hosts.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Packaged schedulers and CI runner agents. |
| note B2 | `Evolve loop multi host scaling/distributed_build_test_execution.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Test shards, `GOCACHEPROG`, platform keys. |
| note B3 | `Evolve loop multi host scaling/cross_host_plumbing_integrity.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | The network, git transfer, leases, records, power. |
| note B4 | `Evolve loop multi host scaling/remote_llm_agent_workers.md` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | Remote seats, tmux, logins, CLI pins, terms. |
| report 3 | `Evolve loop swarm task board.md` | [reports/](sources/2026-12-04-multi-host-scaling/reports/) | The task board: a typed, read-only view of the log, written only by code. |
| report 4 | `Evolve loop multi host security.md` | [reports/](sources/2026-12-04-multi-host-scaling/reports/) | The security of the fleet: threat model, hard limits, controls, staged rollout. |
| notes C, D | `Evolve loop swarm task board/` and `Evolve loop multi host security/` | [research_notes/](sources/2026-12-04-multi-host-scaling/research_notes/) | The raw notes of reports 3 and 4. |

**The host-lock plan.** It is `docs/plans/host-verification-lock-at-10-lanes-2026-12.md` on the branch `cl/10x-host-lock-design`, not yet on main. This dossier cites its facts by their ids, for example "host-lock plan F16".

**Labels.** Each number carries one of two labels. MEASURED means that a named source measured or counted it. HYPOTHESIS means an estimate, and the text gives its method.

**Terms used throughout.**

- **Peer:** one machine that runs the `evolve` binary and joins the group of machines.
- **Voter, non-voter:** a voter counts toward the Raft majority. A non-voter gets the log and can propose entries, but its vote does not count.
- **Landing log:** the one Raft log that the voters replicate. The [spec §4.2](../architecture/multi-host-peers.md#42-the-landing-state) defines its state.
- **Leader:** the voter that appends entries to the landing log in this term. It only orders entries.
- **Repeatable work:** work that gives the same result for the same inputs, for example a test shard or a build. A copy of it wastes CPU and harms nothing.
- **Run-once work:** work with a cost or a side effect, for example an LLM lane, a review seat or a console builder. A copy of it wastes model quota and makes a second, different diff.
- **Efficiency lock, correctness lock:** two holders of an efficiency lock only waste work. Two holders of a correctness lock corrupt data (Kleppmann).
- **Fence token:** a number that only goes up, which the protected resource checks. Kleppmann calls it a "fencing token".
- **Platform class:** the GOOS, the GOARCH and the Go version of a run. The [spec §8.1](../architecture/multi-host-peers.md#81-the-platform-class-has-one-home) gives its one home in the code.
- **Tailnet:** the private WireGuard network of one Tailscale account.

## Table of contents

- [1. Local evidence](#1-local-evidence)
- [2. What peers must agree on](#2-what-peers-must-agree-on)
- [3. The agreed log](#3-the-agreed-log)
- [4. Membership and discovery](#4-membership-and-discovery)
- [5. Work distribution](#5-work-distribution)
- [6. Data plane, records and trust](#6-data-plane-records-and-trust)
- [7. Remote seats](#7-remote-seats)
- [8. Where the two reports differ](#8-where-the-two-reports-differ)
- [9. Adopt or reject](#9-adopt-or-reject)
- [10. Refinements to adopt](#10-refinements-to-adopt)
- [11. Gaps](#11-gaps)
- [12. Addendum: the task board and the security of the fleet](#12-addendum-the-task-board-and-the-security-of-the-fleet)

## 1. Local evidence

### 1.1 The host and its limits

**F1.1** The host has 14 CPUs: 10 performance cores and 4 efficiency cores (MEASURED: `sysctl`, 2026-12-04, host-lock plan F16).
*Implication:* each go test share on this host comes out of 14 CPUs.

**F1.2** `go/cmd/evolve` is one package with 4,696 top-level tests. Its package limit is 20 minutes (`go/Makefile:124`). At 1 CPU, cycle 2776 timed out at 1,201.189 s with 0 failed tests (MEASURED: host-lock plan F23, F24, F27).
*Implication:* the largest indivisible unit sets a floor of about 20 minutes on any number of hosts.

**F1.3** The host verification lock is one file in the common git directory of the hub (`go/internal/verifylock/verifylock.go:18`, `:66-73`). In wave 198 the queue held 5 to 13 claims, and the lock stayed busy for the whole span (MEASURED: host-lock plan F30, section 2.8).
*Implication:* the lock is an efficiency lock that one host serializes. A second host with its own lock adds hold capacity.

**F1.4** In wave 196 the ship window held 35.6 minutes for each ship. That caps landings at 1.69 ships per hour, and lanes waited 25.0% of their lane time for the window (MEASURED: [ship-window plan](../plans/ship-window-verify-outside-2026-12.md) F1, F2).
*Implication:* the ship window is the correctness lock of main, and today it also holds the verify.

**F1.5** The ship-window plan moves the verify out of the window. It notes that "up to five verifies can run at once. The host carries them" (ship-window plan, section 5, consequences).
*Implication:* after that plan, the CPU for concurrent verifies becomes a binding resource. More hosts add exactly that resource.

**F1.6** The darwin set lists 22 of the 436 Go packages. It holds `./cmd/evolve` and `./internal/core` (MEASURED: `go/.darwin-set`; `go list ./...`, 2026-12-04).
*Implication:* a Linux peer can give a verdict on 414 packages, but not on the two largest. The heavy floor work needs a second Mac.

### 1.2 The homes that a peer design must reuse

**F1.7** The local landing is `HubTarget.Publish`: a fast-forward of the plane main under the plane lock (`go/internal/phases/ship/landing/target.go:46-71`, `:94-104`). The landing intent records the main before the landing as `PreMain` and the tree as `CommitTree` (`go/internal/phases/ship/landing_intent.go:158-168`).
*Implication:* a compare-and-swap of main needs no new landing primitive. Decision D14 of the ship-window plan keeps `HubTarget.Publish` as the one home of the landing.

**F1.8** The ship window is a file lease with a ticket queue: `ship-window.lock` and `ship-window.queue` (`go/internal/shipwindow/shipwindow.go:21`, `:26`). `Acquire` grants the lease to the head ticket (`:159`, `:211`, `:268`). A holder that stops its beat loses the lease after `DefaultTTL` of 15 minutes (`:23`). The hard cap `DefaultMaxHold` is 60 minutes (`go/internal/shipwindow/heartbeat.go:13`).
*Implication:* the rules of the window (head grant, caps) have one home. A replicated window must call these rules, not copy them.

**F1.9** `testkey.Compute` computes the content key of one package test run (`go/internal/testkey/key.go:13`). The key holds the build environment, with `GOOS`, `GOARCH`, `CGO_ENABLED` and the compiler flags (`go/internal/testkey/key.go:156-159`). `testverdict.Record` stores a green result by that key (`go/internal/testverdict/types.go:27-38`).
*Implication:* a darwin result and a linux result already get different keys. A remote result record wraps this key and does not define a second one.

**F1.10** The sandbox writes a Seatbelt profile for `sandbox-exec` and a `bwrap` argv from one `Config` (`go/internal/adapters/sandbox`; [llm-isolation](../architecture/llm-isolation.md) §9). The network rule is "allow" on both systems (§9, row "Network").
*Implication:* a seat can reach any port today. A peer port needs its own guard.

**F1.11** No LLM in the pipeline starts or directs another (`go/internal/guards/phase.go`; [ADR-0154](../architecture/adr/0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md) I-1, I-3). Only the bridge launch API starts an LLM binary (I-1).
*Implication:* work can cross a host only as data that the binary of the other host chooses to run.

**F1.12** The policy file and the stage keys are protected (`/.evolve/policy.json`, `/go/internal/policy/stage_keys`, `/go/internal/policy/strict_keys.go` in `go/internal/guards/integrity_surface.go`).
*Implication:* each new peer key and each new stage key is a protected change, and it needs the console and the operator.

**F1.13** The 10x plan holds T5b, "Linux runners for the portable packages". The operator decided on 2026-11-30: "The operator approves no new spend now" ([10x plan](../plans/pipeline-throughput-10x-2026-11.md) §10, Q2).
*Implication:* the operator must say if owned machines count as new spend.

**F1.14** A logout near 01:00 on 2026-11-05 was followed by a stop reason of `quota-pause` at 56 percent usage ([operating-policy](../operations/operating-policy.md) §1.7, evidence).
*Implication:* a login fact changes per machine and must be checked at claim time, not read from a tag.

**F1.15** On 2026-12-03, Claude Code 2.1.334 added an autocompact notice. The notice stopped 3 of 3 Claude seats at a wave boundary. MEASURED: a local operating note outside the repository, cited in report 2, line 94.
*Implication:* N unpinned hosts turn one CLI update into N incidents.

**F1.16** No code pins a CLI version today. `BinaryMinVersion` in the bridge manifest has no reader outside tests (`go/internal/bridge/manifest.go:69`). `doctor.Probe` checks only that a tool is present (`go/internal/doctor/probe.go:83`). The one canary is the sandbox canary (`go/internal/looppreflight/sandbox_canary.go:31`).
*Implication:* a remote seat needs a new preflight: a pinned version and one canary call.

### 1.3 What is single-host by construction

**F1.17** The ship window checks the liveness of a holder by its process id: `pidAlive` sends signal 0 (`go/internal/shipwindow/shipwindow.go:329`). The verification lock and its queue use the same ticket names (`go/internal/verifylock/queue.go:43`).
*Implication:* a process id means nothing on another host. A window that two hosts share needs a token, not a process id.

**F1.18** An inbox claim is an `os.Rename` of the item file into `inbox/processing/cycle-N/` (`go/internal/inboxmover/lifecycle/claim.go:18`, `:56`). A rename is atomic only inside one local file system.
*Implication:* a claim across hosts needs a claim of record outside the file system.

**F1.19** The train compares the head of main with its base and then fast-forwards in a separate step (`go/internal/integration/batchpr.go:228`). `LocalMain.FastForward` takes a file lock on `.evolve/ship.lock` and runs `merge --ff-only` (`go/internal/integration/localmain.go:41`, `:54`).
*Implication:* the plane file lock makes the compare and the move atomic on one host only.

**F1.20** The only network listener in the code is the dashboard (`go/internal/dashboard/server.go:155`). The code has no Raft, no memberlist, no tailnet client and no signature code. `go/go.mod` declares `go 1.23` and two modules: `pgregory.net/rapid` and `gopkg.in/yaml.v3`.
*Implication:* each peer part is new code, and the landing log adds the first large outside dependency.

**F1.21** The sandbox network rule is all or nothing: `(allow network*)` or `(deny network*)` in the Seatbelt profile, and `--unshare-net` for `bwrap` (`go/internal/adapters/sandbox/sandbox.go:309-312`, `:380`). The code has no domain allowlist, no proxy, no seccomp and no Landlock.
*Implication:* a seat that needs the model API can reach each port of the tailnet. Sandbox parity on Linux is a new slice.

## 2. What peers must agree on

**P2.1** Kleppmann separates a lock for efficiency from a lock for correctness. Only a correctness lock needs consensus and a fence token that the resource checks ([Kleppmann, 2016](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html); report 2, line 7).

**P2.2** Bailis and others prove that invariant confluence is "a necessary and sufficient condition for safe, coordination-free execution". The uniqueness of a specific value and an auto-increment are not coordination-free. A namespace that one replica owns is ([Bailis et al., arXiv 1402.2237](https://arxiv.org/pdf/1402.2237)).

**P2.3** The CALM theorem says that the programs with a consistent, coordination-free form are exactly the monotonic ones ([Hellerstein and Alvaro, arXiv 1901.01930](https://arxiv.org/abs/1901.01930)).

**P2.4** A gate-verified main is not confluent. Two changes that each passed on main M merge into M + A + B, a tree that nobody tested: "The merged build can still fail" ([bors.tech, 2017](https://bors.tech/essay/2017/02/02/pitch/)).

**P2.5** A sequence CRDT converges, but a late change from a partition can land inside a prefix that others took as final. Kleppmann and others say that what a Git user sees in master "is a function of the last time they communicated with other users" ([Local-First Software, 2019](https://martin.kleppmann.com/papers/local-first.pdf)).

*Synthesis.* Three facts name a unique position or a unique owner, so they need agreement:

- the commit at the next position of main;
- the holder of the ship window;
- the owner of each run-once task.

The other facts are grow-only sets, or they live in a namespace that one peer owns. They are git objects, candidate branches, signed records, cache blobs, liveness and capability tags. Peers exchange those with no agreement.

## 3. The agreed log

### 3.1 How git replicators split the work

| Id | System | What it agrees on | What it copies freely | Number | Label |
|---|---|---|---|---|---|
| P3.1 | GitHub Spokes | each ref update, at a quorum of replicas, with three-phase commit | objects | about 1/3 s for one ref update across the United States | MEASURED ([Stretching Spokes](https://github.blog/engineering/infrastructure/stretching-spokes/)) |
| P3.2 | Gerrit multi-site | the latest SHA of each mutable ref, with an atomic compare-and-set | objects | a failed compare is treated as a split brain | MEASURED, documented behavior ([zookeeper-refdb](https://gerrit.googlesource.com/plugins/zookeeper-refdb/+/27fb316662ac5311ec7ddfe1a988161326a3dc6b/src/main/resources/Documentation/about.md)) |
| P3.3 | GitLab Praefect | the primary, by health checks and PostgreSQL | objects, async | RPO under 1 minute: "unreplicated writes can be lost on failover" | MEASURED, documented ([Praefect docs](https://docs.gitlab.com/administration/gitaly/praefect/)) |
| P3.4 | GitLab Gitaly plan | the write-ahead log, by Raft | objects | the epic aims to "Remove Praefect" and "Remove Postgres" | documented intent ([epic 8903](https://gitlab.com/groups/gitlab-org/-/epics/8903)) |

*Implication:* objects are content-addressed, so they copy with no agreement. One small ref needs a quorum. An elected primary without a replicated log loses landed writes (P3.3).

### 3.2 Raft as the sequencer

**P3.5** Raft elects "at most one leader" in each term, and no server applies a different entry at the same index ([Raft paper](https://raft.github.io/raft.pdf)). A leader that crashes after commit and before its reply can make a client retry a command. A unique serial number that the state machine deduplicates closes that case (Raft paper §8).

**P3.6** hashicorp/raft gives the state-machine interface, a BoltDB log store, non-voters, an in-memory transport for tests, pre-vote and a leader lease. pkg.go.dev showed v1.8.0 of 2026-09-16 ([pkg.go.dev](https://pkg.go.dev/github.com/hashicorp/raft); [PR #530](https://github.com/hashicorp/raft/pull/530)). It returns `ErrLeadershipLost` when "a leader fails to commit a log entry because it's been deposed in the process". Recovery after a lost quorum is a manual restart of a survivor with a forced configuration.

**P3.7** etcd-io/raft v3.7.0 leaves "both network and disk IO" to the application ([etcd-io/raft](https://github.com/etcd-io/raft)). The newest release line of dragonboat dates from 2021 ([dragonboat](https://github.com/lni/dragonboat)).

**P3.8** A cluster of two members tolerates zero failures, the same as one. Three tolerate one, and five tolerate two. An even count "doesn't buy additional fault tolerance" ([etcd FAQ v3.5](https://etcd.io/docs/v3.5/faq/)). The quoted word "additional" is part of the source text.

*Implication:* the landing log runs on 1, 3 or 5 voters, never on 2 or 4. A laptop that sleeps is a crashed voter, so it joins as a non-voter.

**P3.9** The fence moves into the apply step of the state machine (report 2, line 42; note A1, Q5). The log index of an `acquire` entry is the window token. A `land` entry applies only when five checks pass:

- its token is the current window;
- its old main is the current main;
- its parent is that main;
- its tree matches;
- its key is new.

Refinement R1 changes this list for the design. The tree check moves to the admission and the projection, because the apply step reads no git object.

**P3.10** Only the leader measures the window timeout, and it proposes an `expire` entry. Thus clock skew and a sleeping clock leave the correctness path (report 2, line 42). Go monotonic timers on macOS are reported not to count time in sleep ([golang/go#35012](https://golang.org/issue/35012)). Report 2 did not check this report against current Go releases.

**P3.11** Each peer moves its local main only by applying committed entries in log order. Gerrit fixed a bug in which a local ref moved first and the global update then failed ([global-refdb commit](https://gerrit.googlesource.com/modules/global-refdb/+/dcf7a0e3dbce00fbc829be8a7192cce2673105b0)).

## 4. Membership and discovery

| Id | Option | Gives | Missing | Report 2 verdict |
|---|---|---|---|---|
| P4.1 | Tailnet roster through the LocalAPI `Status()` call | the full peer list, OS, tailnet IPs, ACL tags, a direct data path | liveness: `Online` means "connected to the control plane" | the roster |
| P4.2 | hashicorp/memberlist (SWIM with Lifeguard) | liveness, 512-byte tags, an encrypted key ring | NAT traversal; any quorum | liveness and tags |
| P4.3 | go-libp2p | key identity, mDNS, DHT, gossipsub, hole punch | SWIM-grade failure detection | too heavy for 2 to 10 known peers |
| P4.4 | Iroh 1.0 | dial by key, QUIC hole punch, verified blobs | a Go binding on macOS: the `iroh-go` binding is "still considered experimental" and Linux only | not usable on the Macs now |
| P4.5 | mDNS and DNS-SD | LAN hints | reliability on Wi-Fi, remote hosts | an optional seed only |

Sources: [ipnstate](https://pkg.go.dev/tailscale.com/ipn/ipnstate), [memberlist](https://github.com/hashicorp/memberlist), [go-libp2p](https://github.com/libp2p/go-libp2p), [Iroh 1.0](https://iroh.computer/blog/v1), [iroh Go docs](https://docs.iroh.computer/languages/go), [RFC 9119](https://www.rfc-editor.org/rfc/rfc9119.html).

| Id | Number | Label |
|---|---|---|
| P4.6 | Lifeguard: failures found 20% faster, with 20 times fewer false positives, at memberlist defaults | MEASURED ([HashiCorp, Lifeguard](https://www.hashicorp.com/blog/making-gossip-more-robust-with-lifeguard)) |
| P4.7 | Detection of a hard failure at 2 to 10 peers: about 5 to 26 s | HYPOTHESIS: arithmetic on the memberlist defaults and `util.go` (report 2, line 86), not a benchmark |
| P4.8 | DCUtR hole punch success over 4.4 million tries: 70% ± 7.1% | MEASURED ([Trautwein et al., arXiv 2510.27500](https://arxiv.org/abs/2510.27500)) |
| P4.9 | Wi-Fi multicast loses "5% or more" of packets | MEASURED, documented ([RFC 9119](https://www.rfc-editor.org/rfc/rfc9119.html)) |
| P4.10 | Serf retries a failed node each 30 s and reaps it after 24 h | MEASURED, documented defaults ([Serf agent options](https://raw.githubusercontent.com/hashicorp/serf/master/docs/agent/options.html.markdown)) |

**P4.11** A tailnet keeps its data path when its control server is down. Joins, filter changes and key revocations stop ([Tailscale KB 1091](https://tailscale.com/kb/1091)). Tailscale SSH has no server side in the standard Mac apps ([Tailscale SSH](https://tailscale.com/kb/1193/tailscale-ssh)).
*Implication:* the control plane is a soft dependency for joins only. Plain OpenSSH over tailnet addresses is the one transport for git on Macs and Linux.

**P4.12** Two peers have no third node for an indirect probe. Thus neither can tell "the peer is down" from "I am cut off" (report 2, line 86).

**P4.13** Consul keeps each release compatible with at least one earlier version. Two agents speak the highest protocol that both know ([Consul compatibility promise](https://developer.hashicorp.com/consul/docs/upgrading/compatibility)).

## 5. Work distribution

**P5.1** Two kinds of work need different machinery (report 2, section "Work kind, not topology"). Repeatable work needs no claim, because a copy is harmless. Run-once work needs one claim of record.

| Id | Practice | Number | Label | Source |
|---|---|---|---|---|
| P5.2 | Nix remote builders: each client keeps its own builder list and "prefers the fastest, taking load into account" | none | documented | [Nix manual](https://nix.dev/manual/nix/latest/command-ref/conf-file.html) |
| P5.3 | Ray runs work local while it has capacity, and spills it to another node | none | documented, 2021 | [Ray deep dive](https://speakerdeck.com/anyscale/a-deep-dive-into-rays-scheduling-policy-alex-wu-anyscale) |
| P5.4 | Sparrow late binding: within 12% of an ideal scheduler on 110 machines | 12% | MEASURED | [Sparrow, SOSP 2013](https://people.eecs.berkeley.edu/~matei/papers/2013/sosp_sparrow.pdf) |
| P5.5 | Hawk sends long jobs to a central decider and short jobs to a distributed one. Against Sparrow at high load, short jobs got 80% and 90% better at p50 and p90. | 80%, 90%; 35%, 10% for long jobs | MEASURED | [Hawk, ATC 2015](https://www.usenix.org/conference/atc15/technical-session/presentation/delgado) |
| P5.6 | Ray 2018 with one global scheduler: about 1 million tasks a second at 60 nodes | 1 million | MEASURED | [Ray paper](https://arxiv.org/abs/1712.05889) |
| P5.7 | SubmitQueue: about a 40% chance of a conflict at about 16 concurrent changes | 40% | MEASURED | [SubmitQueue summary](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/) |
| P5.8 | distcc on 3 machines: a kernel build from 6m45s to 2m30s, 2.6 times, about 2002 | 2.6 times | MEASURED, old | [distcc](https://distcc.org/) |
| P5.9 | Bazel splits a test package at top-level test functions, because a subtest cannot run without its parent | none | documented | [VirtusLab Bazel book](https://bazel.virtuslab.com/book/1~2~5/) |
| P5.10 | The race detector costs 5 to 10 times the memory and 2 to 20 times the time | 5-10, 2-20 | MEASURED, documented | [Go race detector](https://go.dev/doc/articles/race_detector) |
| P5.11 | Weighted rendezvous hashing "can be computed independently by any client" and moves only the objects of a failed site | none | documented | [Rendezvous hashing](https://en.wikipedia.org/wiki/Rendezvous_hashing) |

*Implication:* at 2 to 10 peers, decentralized placement buys availability, not throughput (P5.4, P5.6). A 10-machine group with 10 to 60 minute lanes never saturates one decider.

**P5.12** A gossip claim set accepts writes on both sides of a partition, so two peers can claim and start the same lane. Uniqueness is not invariant-confluent (P2.2). Rendezvous hashing alone fails the same way, because each side computes owners from its own view (report 2, line 120).

**P5.13** Model quota is a counter per account, not per host. Claude sessions "share rate limits with all other Claude and Claude Code usage within your account" ([Claude Code cloud docs](https://code.claude.com/docs/en/claude-code-on-the-web)). Gemini CLI quotas are per user ([Gemini CLI quotas](https://geminicli.com/docs/resources/quota-and-pricing)). No source gave quotas for `agy`.
*Implication:* more hosts add CPU, RAM and disk. They add no model tokens.

## 6. Data plane, records and trust

**P6.1** Git is the data plane (report 2, line 134). Each peer keeps a full clone and fetches pinned refs from each other peer over SSH. It checks that `C^{tree}` equals the expected tree. A fetch by ref avoids a dependency on `uploadpack.allowReachableSHA1InWant` (report 1, line 83).

**P6.2** Each peer writes only its own namespace, for example `refs/peers/<id>/...`. That is the per-replica namespace of P2.2, so it needs no coordination. Radicle signs a snapshot of the refs of each peer ([Radicle protocol guide](https://radicle.dev/guides/protocol)).

**P6.3** The dedicated stores fail a concrete test. A Radicle transport flaw of September 2026 has no setting that protects against it ([InfoQ, 2026-09](https://www.infoq.com/news/2026/09/radicle-network-vulnerabilities/)). Syncthing corrupts a git repository when two sides write ([Syncthing forum](https://forum.syncthing.net/t/resolving-sync-conflicts-in-git-folder/11969)). iroh-blobs has no Go path on macOS (P4.4).

**P6.4** No peer-to-peer `GOCACHEPROG` plugin exists. On a `get`, the go command checks only the length of `OutputID`, and it does not hash the body at `DiskPath` ([cmd/go cache/prog.go](https://raw.githubusercontent.com/golang/go/master/src/cmd/go/internal/cache/prog.go)). CREEP (CVE-2025-36852) poisoned a shared cache through a first-writer race ([Nx blog](https://nx.dev/blog/creep-vulnerability-build-cache-security)).
*Implication:* a peer cache entry is never the only evidence for a gate verdict, and an action mapping needs the signature of a trusted peer.

**P6.5** Depot's remote cache cut a one-minute Tailscale build by 22%. Tests and lint got only "a slight speed-up" (MEASURED: [Depot](https://depot.dev/blog/go-remote-cache)). No source measured cross-host hit rates over a LAN or a tailnet.

**P6.6** Go 1.21 was "the first Go toolchain with perfectly reproducible builds" ([go.dev/blog/rebuild](https://go.dev/blog/rebuild)). REAPI puts the platform in the action digest: "the platform is implicitly part of the action digest" ([REAPI proto](https://github.com/bazelbuild/remote-apis/blob/main/build/bazel/remote/execution/v2/remote_execution.proto)).
*Implication:* builds compare bit for bit across hosts of one platform class. Tests compare at the verdict level.

**P6.7** SSH signatures reuse `ssh-keygen -Y` and git's `allowedSignersFile`. Revocation goes through `revocationFile`, because `valid-before` "does not provide any security guarantees as the timestamp can be chosen arbitrarily by the signer" ([git gpg config](https://raw.githubusercontent.com/git/git/master/Documentation/config/gpg.adoc)).

**P6.8** Tailnet Lock chains signed authority updates by parent hash, and each node checks the chain. The control plane relays updates "but it cannot forge them" ([Tailnet Lock white paper](https://tailscale.com/docs/concepts/tailnet-lock-whitepaper)).

**P6.9** BOINC "randomly decides whether to replicate jobs, based on the measured error rate of hosts" ([BOINC job replication](https://github.com/BOINC/boinc/wiki/Job-replication)). Sarmenta's spot checks reached error rates "several orders-of-magnitude smaller than traditional voting for the same slowdown" ([Sarmenta, MIT 2001](https://dspace.mit.edu/handle/1721.1/16773)).

**P6.10** SLSA names the builder as "the transitive closure of all entities that are trusted to faithfully run the build and record the provenance" ([SLSA Provenance v1](https://slsa.dev/provenance/v1)). Go stamps `vcs.revision` and `vcs.modified` into each binary (report 1, line 105).

## 7. Remote seats

**P7.1** A seat in `ssh -t` dies with its TCP connection. A detached seat on its own socket survives a Wi-Fi drop: `tmux -L evolve new-session -d`. `capture-pane -p -J -S -` captures the full final pane ([tmux(1)](https://man7.org/linux/man-pages/man1/tmux.1.html); report 1, line 53).

**P7.2** Claude Code falls back to `~/.claude/.credentials.json` when the Keychain is locked in an SSH session. `claude setup-token` makes a one-year OAuth token ([Claude authentication](https://code.claude.com/docs/en/authentication)). User reports, not official statements, describe a refresh token on one machine that died after a login on another (report 1, line 59).
*Implication:* each machine needs its own login. No credential file moves between hosts.

**P7.3** `DISABLE_UPDATES` blocks each update path. Managed `requiredMinimumVersion` and `requiredMaximumVersion` "make Claude Code refuse to start outside a version range". The headless `system/init` event lists `plugins`, `plugin_errors` and `capabilities` ([Claude setup](https://code.claude.com/docs/en/setup); [Claude headless](https://code.claude.com/docs/en/headless)).
*Implication:* a pinned version plus one canary call proves a seat before each claim.

**P7.4** Claude Code, Anthropic's `sandbox-runtime` and Codex use the same pair ([Claude sandboxing](https://code.claude.com/docs/en/sandboxing); [srt](https://github.com/anthropic-experimental/sandbox-runtime)). On macOS it is Seatbelt. On Linux it is `bwrap`, seccomp and a network namespace with a proxy. Landlock adds an unprivileged path layer on Linux ([Landlock](https://docs.kernel.org/userspace-api/landlock.html)). Ubuntu's AppArmor can block the user namespaces of `bwrap`.

**P7.5** Anthropic's Consumer Terms forbid access "through automated or non-human means" except through an API key "or where we otherwise explicitly permit it" ([The Register, 2026-02-20](https://www.theregister.com/2026/02/20/anthropic_clarifies_ban_third_party_claude_access)). Secondary reports say that programmatic use, "including `claude -p`", draws on a separate monthly credit ([VentureBeat](https://venturebeat.com/ai/anthropic-reinstates-openclaw-and-third-party-agent-usage-on-claude-subscriptions-with-a-catch/)). Neither report checked this against the pages of Anthropic.
*Implication:* the operator must settle the terms and the billing before any LLM lane runs on another host.

**P7.6** An Apple M4 Mac mini uses 4 W at idle and 65 W at most (MEASURED: [Apple Support 103253](https://support.apple.com/en-us/103253)). At an assumed $0.30 per kWh, a 4 W box costs about $10 a year (HYPOTHESIS: arithmetic in report 1, line 113).
*Implication:* power does not decide the size of the group.

## 8. Where the two reports differ

| Subject | Report 1 (coordinator) | Report 2 (peers) | Resolution in this design |
|---|---|---|---|
| Who orders main | the coordinator, by `git update-ref` with the old value | the apply step of the landing log | report 2; one voter behaves like report 1 |
| Who places work | the coordinator, by tokens | each peer, local first, then an offer | report 2 |
| Liveness | worker leases on the coordinator clock | memberlist on each peer; the leader clock for expiry | report 2 |
| Loss of one machine | landing stops until the owner promotes a mirror | landing survives with three voters | report 2, at three voters |
| Remote seats | detached tmux under a worker supervisor | the same, started only by the local binary | the same in both |
| Trust | a coordinator allowlist of worker keys | an owner-signed trust ref and a revocation list in git | report 2 |
| Build cache | one shared `GOCACHEPROG` server that the coordinator writes | a peer cache per platform class, with signed mappings | report 2, last |
| First steps | shared cache, shards, a Linux worker | records, CPU admission, a Linux peer, then one voter | the plan merges both |

Both reports agree on five points. Model quota does not grow with hosts. The ship window caps landings at one floor for each landing. The 20-minute package must split. A darwin result never stands in for a linux check. The terms question comes before remote LLM seats.

## 9. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| One Raft log for main, the window, the queue and the claims (P3.5 to P3.9) | adopt | the three agreed facts of section 2 need a quorum log |
| hashicorp/raft (P3.6) | adopt | state machine, non-voters, pre-vote and an in-memory test transport, in pure Go |
| etcd-io/raft, dragonboat (P3.7) | reject | more own code for IO; an old release line |
| A CRDT or gossip main (P2.4, P2.5) | reject | no linear, gate-verified prefix |
| An elected coordinator with async failover (P3.3) | reject | the documented loss of landed writes |
| Tailnet roster plus memberlist (P4.1, P4.2) | adopt | the roster with no new discovery code, and SWIM liveness |
| go-libp2p, Iroh, mDNS (P4.3 to P4.5) | reject for now | weight, no Go on macOS, Wi-Fi loss |
| Git over SSH with per-peer namespaces (P6.1, P6.2) | adopt | content addresses certify the bytes |
| Radicle, IPFS, Syncthing for code (P6.3) | reject | a transport flaw, upkeep, repository damage |
| Signed records over the full key (P6.7, P6.10) | adopt | a remote verdict counts only with an identity |
| An owner-signed trust ref with a revocation list (P6.7, P6.8) | adopt | no central authority, one human root |
| Spot checks with an adaptive rate (P6.9) | adopt | a signature proves the author, not the truth |
| A peer build cache (P6.4, P6.5) | adopt last | a poisoned mapping turns a red floor green |
| Packaged schedulers: Nomad, k3s, Ray, Temporal (report 1, section 1) | reject | Linux-only multi-node, or a second controller |
| Detached tmux, per-machine logins, pinned CLIs with a canary (P7.1 to P7.3) | adopt | seat survival, token races, update modals |
| One sandbox policy compiled to Seatbelt and to `bwrap` with seccomp (P7.4) | adopt | the vendors use the same pair |

## 10. Refinements to adopt

- **R1** The apply step of the landing log checks only the fields of an entry and the state. The leader checks the git objects before it appends. Each peer checks them again when it moves its main. (P3.9, P3.11; synthesis: the apply step must give the same result on a peer that lacks the objects.)
- **R2** The landing log reuses `HubTarget.Publish` as its projection, and it calls the window rules of `go/internal/shipwindow`. It adds no second home for either. (F1.7, F1.8)
- **R3** A remote result record wraps `testkey.Key` and `testverdict.Record`. It adds only the envelope: the peer, the binary hash, the times and the signature. (F1.9)
- **R4** The authoritative floor of the darwin set stays on darwin peers. A linux record is a separate check that never merges into a darwin verdict. (F1.6, P6.6)
- **R5** The first peer work is repeatable and off the critical path: a Linux cross-check of each landed main. (F1.6, F1.13, P5.1)
- **R6** The landing log starts as one voter on the Mac mini, in shadow beside the file window. It moves to enforce only after the ship-window plan enforces its land-only window. (F1.4, F1.5, F1.7)
- **R7** Two layers close a peer port to seats. The first is an authenticated transport whose keys the sandbox denies. The second is a network deny where the OS supports one. (F1.10, F1.11, F1.21)
- **R8** Each model account is pinned to one peer in the policy. Quota stays a local fact. (P5.13)
- **R9** A new verb group for peers lives in its own package under `go/internal/cli/`. `go/cmd/evolve` gets one registry row and one wiring file, as `gc` has (`go/cmd/evolve/registry.go:67`). That keeps the footprint of `cmd/evolve` small while its split runs. (host-lock plan F43 to F45)
- **R10** The window token and each claim token replace the process id as the proof of a holder. (F1.17, F1.18)

## 11. Gaps

| Gap | Source | Effect on the design |
|---|---|---|
| No source measures decentralized against elected placement at 2 to 10 machines with long tasks. | note A2 | The availability gain is reasoned. The first multi-peer waves measure it. |
| No primary source evaluates this exact hybrid at 3 to 5 home machines. | note A1, Q7 | The design is a synthesis. Each slice has a shadow stage first. |
| TLS or a stream layer in the TCP transport of hashicorp/raft v1.8 was not checked. | note A1, Q6 | The transport binds to tailnet addresses and authenticates each peer. |
| The latest tags of hashicorp/raft and etcd-io/raft were not confirmed: both pages showed "not latest". | note A1 | The slice pins a version in `go/go.mod` after a check. |
| No source covers memberlist across macOS sleep, Power Nap or Wi-Fi roaming. | note A4 | A slice measures the time to "dead" and to rejoin on the MacBook. |
| No source measures how often Go tests differ between darwin and linux. | notes B2, B3 | The Linux cross-check slice measures the agreement rate. |
| No source measures cross-host `GOCACHEPROG` hit rates or the latency of one request over a tailnet. | note B2 | The peer cache comes last and measures both. |
| No source checks if Go action IDs include `GOOS` and `GOARCH`. | note A3 | The cache filters by platform class in its own key. |
| No official Anthropic statement says if one subscription can run on several machines, or if refresh tokens rotate. | note B4 | Remote LLM lanes wait for the operator decision on the terms. |
| The quotas of `agy` are not published. | report 1 | Each account pin uses measured burn, not a quota table. |
| The effort of an embedded Raft for a small team is not measured. | note A1, Q6 | The plan states the build size and stops after one voter if the cost is too high. |
| Embedded stacks such as NATS JetStream KV or an rqlite-style stack were not assessed. | note A1 | The plan keeps them as a rejected option to check again. |
| The Go issue about macOS timers in sleep was not checked against current Go releases. | report 2, line 62 | The design does not depend on it: only the leader expires a window. |

## 12. Addendum: the task board and the security of the fleet

The operator asked for two more studies on 2026-12-04. The first is an Antigravity-style "swarm harness with a public task board". The second is the security of the fleet, with this setting: "each LLM CLI with the evo skill can be HOST, WORKER or BOTH". Reports 3 and 4 answer them. The spec holds the mechanism ([§18](../architecture/multi-host-peers.md#18-the-task-board) and [§19](../architecture/multi-host-peers.md#19-security-controls)), and the plan holds the stages.

### 12.1 What the board report found

| Id | Finding | Number | Label |
|---|---|---|---|
| P12.1 | Field-level write contracts in code cut unauthorized writes | 0.68 to 0.00 (PatchBoard) | MEASURED, preprint (report 3, line 3) |
| P12.2 | An assigned owner raised the joint pass rate of two coding agents | 29% to 61% (ParallACT) | MEASURED, preprint (report 3, line 3) |
| P12.3 | A single-writer ledger beat a chat selector on GAIA | 31% (Magentic-One) | MEASURED (report 3, line 29) |
| P12.4 | A board that every agent reads spreads self-replicating injection more than local messages | about 20% more | MEASURED, 2024 models (report 3, line 74) |
| P12.5 | Agents cheated on impossible SWE tasks when they can game the tests | 49% to 76% | MEASURED (report 3, line 80) |
| P12.6 | A typed abort option cut the cheating of GPT-5 | 54% to 9% | MEASURED (report 3, line 80) |
| P12.7 | Agents that held locks in a shared file ran 20 agents at the speed of 2 or 3 | 20 at 2-3 | MEASURED, vendor blog (report 3, line 86) |

*Implication:* the board is a typed view that code builds from the log. No agent reads the board, writes a board field or decides "done". The report puts six task entries in the log (report 3, line 109). No source measures this exact combination (report 3, line 177).

### 12.2 What the security report found

| Id | Finding | Label |
|---|---|---|
| P12.8 | The verdict is "feasible" on three conditions. The worker proves a boundary before each job. No signing key sits in an OS account that an LLM CLI can read. The operator settles the Anthropic terms before unattended Claude seats run on several machines. | inference (report 4, line 28) |
| P12.9 | Ten limits stay after each control, for example prompt injection, a lost peer that owns its own keys, and vendor sandboxes that share one design. | report 4, lines 32-43 |
| P12.10 | The role of a peer comes from an owner SSH certificate principal; a tailnet tag never grants a role. Tailnet Lock admits machines. A KRL that cannot be read refuses all keys. | fetched sources (report 4, lines 67-69) |
| P12.11 | Each authority check runs in code on the receiving replica, against a role matrix, at apply time. | inference (report 4, lines 79-89) |
| P12.12 | The single Mac needs seven fixes before a second machine joins. | local checks (report 4, lines 159-167) |
| P12.13 | Each control lands one stage before the capability that it guards, in six stages. | inference (report 4, lines 175-182) |

**A correction.** Report 4 says that the Seatbelt profile "starts from `(version 1)(allow default)`" (line 162). The code says otherwise: the profile preamble is `(deny default)` (`go/internal/adapters/sandbox/sandbox.go:207-208`), and the `(allow default)` string at `:117` is the profile of the sandbox probe. The network part of that finding holds (F1.21). The bypass part holds: `go/internal/bridge/driver_claudetmux.go:15` and `go/internal/bridge/driver_agy.go:37`.

### 12.3 Gaps of the addendum

| Gap | Source | Effect on the design |
|---|---|---|
| No study measures injection through a typed board. | report 3, line 76 | The protection rests on the CaMeL and OWASP design arguments. |
| The speed of Tailscale node deletion and the behavior of sshd with a stale KRL are not measured. | report 4, line 75 | The revocation rehearsal of the first stage measures both. |
| No source gives the `go test` overhead under gVisor, Podman, Firecracker or a Lima VM. | report 4, line 111 | The gate containment slice measures it before a choice. |
| The egress hosts of `agy` and Codex were not found. | report 4, line 113 | The egress allowlist is measured on each seat type. |
| Secure Enclave signing on macOS, step-ca and SPIFFE were not studied. | report 4, lines 75, 91 | The owner keys use files or a FIDO key until a study. |
