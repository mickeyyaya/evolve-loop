# ADR-0181: Peers share one replicated landing log, and everything else is peer-to-peer

- **Status:** Proposed (2026-12-04). The addendum of 2026-12-05 adds decisions 25 to 38: the task board and the security controls. The operator answers of 2026-12-04 are in [plan section 10](../../plans/decentralized-multi-host-peers-2026-12.md#10-open-questions).
- **Plan:** [decentralized-multi-host-peers-2026-12](../../plans/decentralized-multi-host-peers-2026-12.md). **Research:** [multi-host-decentralized-scaling-2026-12](../../research/multi-host-decentralized-scaling-2026-12.md). **Design:** [multi-host-peers](../multi-host-peers.md).
- **Relates to:**
  - [ADR-0154](0154-the-pipeline-is-the-only-controller-and-each-agent-is-an-isolated-replaceable-worker.md): the pipeline is the only controller. P-7 below extends I-1 and I-3 across hosts.
  - [ADR-0177](0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md): main is local. The landing log orders the local main of each peer, and GitHub still gets only releases.
  - [ADR-0167](0167-shadow-stages-prove-themselves-on-chained-evidence.md): each part of this decision lands at `shadow` first.
  - [ADR-0064](0064-pipeline-integrity-boundary.md): the protected control plane. Each new peer key in the policy is a protected change.
  - [ADR-0080](0080-runtime-console-plane-separation.md): the plane separation. It named a multi-host loop as a future step.
  - [ADR-0101](0101-signal-center.md) and [ADR-0178](0178-latency-is-measured-layer-by-layer-from-each-api-to-each-journey-and-each-change-carries-its-measured-delta.md): each part emits its signals and its latency layers.
- **Evidence:**
  - A linear, gate-verified main is not coordination-free. The next position of main needs agreement (research P2.2, P2.4).
  - Each production git replicator copies objects freely and agrees on refs through a quorum (research P3.1 to P3.4).
  - An elected primary without a replicated log loses landed writes: Praefect documents an RPO under one minute (research P3.3).
  - Two voters tolerate zero failures, and three tolerate one (research P3.8).
  - The ship window, the verification lock and the inbox claim are single-host by construction (research F1.17 to F1.19).
  - A board that agents read spreads injection, and an agent-set "done" is gamed (research P12.4, P12.5).
  - The fleet is feasible only with a proven boundary, no LLM-readable signing key and settled terms (research P12.8).

## Context

The operator asked on 2026-12-04 for a way "to distribute the CPU loading and tasks to different connected devices". The operator then asked for a design that is "decentralized if possible, similar to p2p".

Today one Mac carries all the work. Its 14 CPUs serve a verification lock that stays busy, and the ship window caps landings near 1.7 ships per hour (research F1.1 to F1.4). The window holds its lease by process id, and an inbox claim is a file rename (F1.17, F1.18). Neither works across two hosts.

Theory and practice agree on one limit. Most facts in the loop are grow-only or owned by one peer, so peers can share them with no agreement. Three facts are not: the next commit of main, the holder of the ship window and the owner of each run-once task. Those need a quorum log and a fence token that the resource checks (research section 2).

## Decision

1. **P-1 Committed entries only.** Only a committed `land` entry of the landing log moves main on any peer.
2. **P-2 The leader only orders.** The leader appends entries and proposes expiry. It places no work and runs no gate.
3. **P-3 One owner for run-once work.** Each run-once task has exactly one owner: the peer of its live `claim` entry.
4. **P-4 Repeatable work is content-keyed.** `testkey.Compute` keys each repeatable result. A duplicate run is safe, and duplicates must agree.
5. **P-5 Platform classes never mix.** A darwin result never satisfies a linux check. A linux result never satisfies a darwin check.
6. **P-6 Signed, bound results.** Each result carries the signature of its peer key. It binds the tree and the toolchain.
7. **P-7 No LLM directs another across hosts.** Work crosses a host only as data. Only the local binary starts a local seat.
8. The landing log holds only what needs agreement. Spec §4.2 defines that state, with the voters; Raft configuration follows it.
9. Membership, repeatable work, git objects, records, the build cache and the trust list stay peer-to-peer.
10. The apply step reads only the leader stamp, the entry and the log state. It reads no git object and no clock.
11. Each peer checks the git objects of a `land` entry before it moves its own main.
12. The landing log moves main through `HubTarget.Publish`. It calls the window rules of `go/internal/shipwindow`.
13. The group runs one voter first, then three, and at most five. It passes two voters only for one promotion.
14. A machine that sleeps joins as a non-voter. It can propose entries, claim work and run work. Q3 restricts the MacBook further: it holds no claims, and the capability lands at MH5 (plan section 10, Q3).
15. One offline owner key signs each trust change. The apply step checks that signature against the key that `genesis` pins.
16. A peer-served cache entry is never the only evidence for a gate verdict.
17. Each part lands at `shadow`, and it moves to `enforce` on a verified record.
18. No LLM lane runs on a second host before the operator settles the Anthropic terms and billing.
19. A `land` names a signed, passing record for each row of the owner-signed required set. The apply step checks each one.
20. Each proposal carries the signature of its proposer, and an expiry entry needs the signature of the term's leader.
21. `testkey.Key` is the one home of the platform class of a result. No record field repeats it.
22. Required rows and verdict records use one vocabulary: the gate ids of the registry, through `gateregistry.GateID`.
23. Each signature is raw Ed25519 from the standard library. The apply step parses no signature format.
24. The stamp-term check rests on assumption A-1 of spec §4.3. MH6 proves it first, and the spec gives the fallback.
25. The task board is a read-only view of the log and the peer streams. Only `evolve` writes it.
26. No agent reads the board or writes a board field. The public channel between agents is refused.
27. The log holds the task entries `create`, `claim`, `yield`, `claim_expire`, `enqueue`, `land`, `reject` and owner-signed `amend`.
28. Each agent reads only its own card: typed fields and its own task spec, checked against the spec hash.
29. "Done" is a committed `land` with the claim token and a signed, passing verdict bound to the tree.
30. An agent can return a typed "cannot complete" outcome. The binary turns it into a `yield` to triage.
31. The trust state grants each peer one role: HOST, WORKER or BOTH. The local setting is a request only.
32. The SSH certificate principal carries the role. The apply step checks each entry against the role matrix of spec §19.2.
33. Tailnet Lock admits each machine. A tailnet tag never grants a role.
34. No signing key sits in an OS account that an LLM CLI can read.
35. Before each job, the worker proves its boundary in code. A failed check refuses the job and stops claims.
36. Each peer runs only a release signed by the release key (plan §10, Q21). The peer builds it again to the same hash.
37. Each peer keeps a signed, hash-chained audit trail, and the log anchors the head of each trail.
38. Each security control lands one stage before the capability that it guards (plan §7).

## Consequences

Good:

- No single machine stops landings when three voters run. The loss of one voter costs one election timeout (research P3.6).
- A stale holder, a sleeping laptop or a partitioned peer can waste one gate run. It cannot fork main or land an untested tree (research P3.9, note A1 Q5).
- The one-voter form behaves like today's single host. The step to three voters is a change of configuration, not a rewrite.
- A second Mac adds a second verification lock and its CPUs to the floor work. A Linux peer gives the first linux verdicts of the tree.

Bad:

- The binary gets its first large outside dependency: hashicorp/raft with a log store, and hashicorp/memberlist (F1.20).
- The group needs three always-on machines for fault tolerance. Two voters are worse than one (P3.8).
- A placement decision now spans several peers, so its explanation joins the records of several peers.
- The ship window still caps landings at one floor run for each landing. Only a split of the 20-minute package and floor shards shorten it (F1.2).
- More hosts add CPU. They add no model quota (P5.13).
- With a required set of one platform class, one compromised enrolled peer can land a false pass once. Spot checks find it after the landing ([spec §13](../multi-host-peers.md#13-security-model)).

What changes our mind:

- If the operator keeps two always-on machines and adds no third box, the group stays at one voter with owner-run failover.
- If a fault drill of the three-voter slice shows a fork or a lost landing, the group goes back to one voter.
- If the in-memory partition tests of the log library find a fork, the decision returns to design.
- If the log library adds more than 15 modules to `go/go.mod`, HYPOTHESIS bar, the operator decides again between A and B.
- A revocation rehearsal can fail to cut off a test peer at each layer, or a boundary drill can pass a seeded failure. Then the stages after stage 1 stop, and decisions 31 to 38 return to design.

## Rejected

The scores of each option are in [plan §4.3](../../plans/decentralized-multi-host-peers-2026-12.md#43-the-scores).

| Option | The fact that rules it out |
|---|---|
| (A) A fixed coordinator with pull-based workers, as the end state | The loss of the coordinator stops each landing until the owner acts (report 1). Its safe form is the one-voter form of this decision, so it stays as step one. |
| (C) A leaderless main: gossip claims or a CRDT order | A gate-verified main is not invariant-confluent (research P2.2, P2.4). A partition lets two peers claim one lane (P5.12). |
| (D) An elected coordinator without a replicated log | Async failover loses landed writes: "unreplicated writes can be lost on failover" (research P3.3). |
| (E) Stay on one host, with on-host levers only | The darwin set holds the two largest packages, and one host has 14 CPUs (F1.1, F1.6). One host is still one machine to keep alive. |
| (F) A packaged scheduler: Nomad, k3s, Ray or Temporal | Multi-node Ray and k3s are Linux-only. Nomad and Temporal add a second controller and state store (report 1, section 1). |
| etcd-io/raft or dragonboat | etcd-io/raft leaves network and disk IO to the application. The newest dragonboat line dates from 2021 (research P3.7). |
| go-libp2p, Iroh or mDNS for membership | Too heavy for 2 to 10 known peers; no Go binding on macOS; Wi-Fi multicast loss (research P4.3 to P4.5). |
| A board that agents read and write, with an LLM coordinator and verifier, as Antigravity `/swarm` has | It spreads injection, it lets agents game "done", and an LLM then directs other LLMs (research P12.4 to P12.7). |
| A tailnet tag or one shared cluster token as the proof of a role | A tag removes user authentication, and one token for each node gave ShadowRay each node (report 4, lines 13, 67). |
| Radicle, IPFS or Syncthing for code | A transport flaw with no setting that protects; upkeep; damage to a git repository (research P6.3). |
