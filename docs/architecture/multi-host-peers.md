# Multi-host peers: one replicated landing log, and peer-to-peer for the rest

> [ADR-0181](adr/0181-peers-share-one-replicated-landing-log-and-everything-else-is-peer-to-peer.md) · plan: [decentralized-multi-host-peers-2026-12](../plans/decentralized-multi-host-peers-2026-12.md) · research: [multi-host-decentralized-scaling-2026-12](../research/multi-host-decentralized-scaling-2026-12.md).
> This file is the spec of record for the mechanism. It holds the landing state, the entries and their checks, the records, the trust ref and the peer protocol. The ADR holds the decision and its invariants P-1 to P-7. The plan holds the goals, the bars, the scores, the slices and the order. The research holds the evidence, cited here by its ids (F1.x, P2.x and so on).
>
> **Status:** proposed, round 3 of 2026-12-05, with the addendum of sections 18 and 19. Nothing in this file is built. Each `path:line` below names an existing home at base `312d63550c`. A path with no line number is a proposed new file.

**Terms used throughout.**

- **Peer:** one machine that runs the `evolve` binary and joins the group. Its id is the fingerprint of its peer key.
- **Voter, non-voter:** a voter counts toward the Raft majority. A non-voter gets the log and can propose entries.
- **Leader:** the voter that appends entries in the current Raft term. It only orders entries (P-2).
- **Landing log:** the one Raft log of the group.
- **Landing state:** the state of the landing log. Section 4.2 is its one definition.
- **Entry:** one command in the landing log, for example `land` or `claim`.
- **Stamp:** the outer wrapper with the Raft term that the leader writes around each entry that it appends (section 4.3).
- **Proposer signature:** the Ed25519 signature of the proposing peer over its entry. It proves the origin of each entry (section 4.3).
- **Gate id:** the `Name` of a gate in the gate registry. It is the one vocabulary of gates in this design (section 4.5).
- **Apply step:** the function that each peer runs on each committed entry. It changes the landing state or records a refusal.
- **Projection:** the step on each peer that moves its own main to match a committed `land` entry.
- **Window token, claim token:** the log index of the entry that granted the window or the claim. It only goes up.
- **Repeatable work, run-once work:** a test shard is repeatable. An LLM lane is run-once. Section 6.1 gives the classes.
- **Offer:** a request from one peer to another peer to run one piece of repeatable work.
- **Record:** a signed result of one piece of work, bound to its tree (section 8).
- **Platform class:** the GOOS, the GOARCH and the Go version of a run. Its one home is `testkey.Key.Class` (section 8.1).
- **Required set:** the records that each `land` must carry (section 4.5).
- **Trust ref:** the owner-signed git ref `refs/evolve/trust` (section 9).
- **Role:** HOST, WORKER or BOTH. The trust state grants it, and an SSH certificate principal carries it (section 19.1).
- **Task, card:** a task is one unit of run-once work in the log. A card is the input that code composes for the one agent of one task (section 18).
- **Boundary proof:** the checks in code that a worker runs before each job (section 19.3).

## Table of contents

- [1. Goals](#1-goals)
- [2. A worked example](#2-a-worked-example)
- [3. Peer roles](#3-peer-roles)
- [4. The landing log](#4-the-landing-log)
- [5. Membership and capability tags](#5-membership-and-capability-tags)
- [6. Work classes and the offer protocol](#6-work-classes-and-the-offer-protocol)
- [7. Git namespaces and fetch by tree](#7-git-namespaces-and-fetch-by-tree)
- [8. The record and its signature](#8-the-record-and-its-signature)
- [9. The trust ref and the revocation list](#9-the-trust-ref-and-the-revocation-list)
- [10. Sandbox parity](#10-sandbox-parity)
- [11. Remote seats](#11-remote-seats)
- [12. Failure modes](#12-failure-modes)
- [13. Security model](#13-security-model)
- [14. Observability](#14-observability)
- [15. Configuration](#15-configuration)
- [16. Guards](#16-guards)
- [17. Limits](#17-limits)
- [18. The task board](#18-the-task-board)
- [19. Security controls](#19-security-controls)

## 1. Goals

The plan owns the goals, their measures and their bars ([plan §3](../plans/decentralized-multi-host-peers-2026-12.md#3-goals-and-non-goals)). This spec does not repeat them. Each section below names the goal that it serves.

## 2. A worked example

The values in this example are illustrative, not measured. The group has four peers:

| Peer | Machine | Role | Platform class |
|---|---|---|---|
| `mini-1` | the Mac mini of today | voter, leader in this term | darwin/arm64 |
| `lin-1` | an always-on Linux server | voter | linux/amd64 |
| `lin-2` | an always-on Ubuntu box | voter | linux/amd64 |
| `book-1` | the MacBook | non-voter | darwin/arm64 |

Lane 2790 runs on `mini-1`. Its Audit passes. Main is commit `M` at landing state index 412. In this example the required set names two registry gates, `unit-test-floor` and `repo-contract-floor`, for darwin/arm64, and one review row. Plan Q12 sets the real rows.

1. The lane commits `C` with parent `M` and tree `T`. It publishes `refs/peers/mini-1/cand/2790` in its own namespace.
2. The verify runs outside the window, as the [ship-window plan](../plans/ship-window-verify-outside-2026-12.md) W4 designs it. The `unit-test-floor` gate splits the tests of `./cmd/evolve` into four shards.
3. `mini-1` runs two shards. It offers two shards to `book-1`, the only other darwin peer.
4. `book-1` fetches the candidate ref, checks that `C^{tree}` is `T`, runs its shards and returns two signed records.
5. `mini-1` checks each record, then signs one aggregate record for `unit-test-floor` that names the four shard records.
6. `mini-1` proposes `enqueue` (index 415) and then `acquire` (index 416), each with its proposer signature. The window token is 416.
7. `mini-1` proposes `land` with token 416, old main `M`, new `C`, tree `T`, the required set and the key `(2790, T)`. It signs the entry with its peer key.
8. The leader fetches `C` and checks its tree and parent. It holds a second copy, so the copy rule of section 4.7 holds.
9. The leader stamps and appends the entry at index 417. A majority stores it, so it commits.
10. Each peer applies index 417. The checks of section 4.4 pass. The landing state now says that main is `C`.
11. Each peer projects. It fetches `C` when it lacks it, checks it, and moves its own main to `C`.
12. `lin-1` fetches main `C` and runs the linux suite. It publishes a signed linux record that no darwin check counts (P-5).

If `mini-1` slept after step 7, it sent no `renew`. The leader then proposed `expire` after the TTL. On wake, its next `land` with token 416 fails the token check on each peer. It lost one gate run, and main did not fork.

```mermaid
sequenceDiagram
  participant H as mini-1 (holder)
  participant B as book-1 (non-voter)
  participant L as leader
  participant V as other voters
  H->>B: offer two shards of ./cmd/evolve
  B-->>H: two signed records
  H->>L: enqueue, then acquire
  L->>V: stamp, append, commit
  H->>L: land(token, M, C, T, required set, key)
  L->>L: admission: fetch C, check tree and parent
  L->>V: stamp, append, commit
  V->>V: apply: the checks of section 4.4; main = C
  V->>V: projection: fetch, check, move own main
```

## 3. Peer roles

### Issue

Today one host holds every role: the queue, the window, the landing, the lanes and the gates (research F1.3, F1.4).

### Gap

The ship window checks a holder by its process id (`go/internal/shipwindow/shipwindow.go:329`). An inbox claim is a file rename (`go/internal/inboxmover/lifecycle/claim.go:56`). Neither fact means anything on a second host (F1.17, F1.18).

### Solution

Each peer runs the same binary. A role is a property of the peer in the group, not a different program. The voter count rules are ADR-0181 decisions 13 and 14.

| Capability | Voter | Non-voter |
|---|---|---|
| Counts toward the majority | yes | no |
| Can become the leader | yes | no |
| Proposes entries (forwarded to the leader) | yes | yes |
| Holds the ship window and lands | yes | yes |
| Claims run-once work and runs seats | yes, after its preflight | yes, after its preflight, except a peer without the claim capability (from MH5; plan section 10, Q3) |
| Accepts offers of repeatable work | yes | yes |

hashicorp/raft changes the configuration one server at a time. Thus the step from one voter to three uses this order:

1. Add both new machines as non-voters with `evolve peer join`.
2. Wait until each non-voter has the last committed index.
3. The owner adds the first machine to `voters` with a `trust` entry. Then `evolve peer promote` makes it a Raft voter.
4. The group now has two voters, and a commit needs both.
5. Do the same for the second machine at once. The group now has three voters.

During step 4 a landing waits if either voter is down. The plan drills this step in MH8. The step from three voters back to one removes one voter at a time, in the reverse order.

## 4. The landing log

### Issue

Main, the ship window and the inbox claims each live in files of one host (F1.8, F1.18, F1.19).

### Gap

The facts "the next commit of main", "the holder of the window" and "the owner of a run-once task" need agreement across hosts (research section 2). A file lock cannot give it, and an elected primary without a log loses landed writes (P3.3).

### Solution

#### 4.1 The library and its files

The landing log uses hashicorp/raft with a BoltDB log store (research P3.6). The proposed package is `go/internal/landinglog/`:

| File | Holds |
|---|---|
| `go/internal/landinglog/entry.go` | the entry types and their versioned encoding |
| `go/internal/landinglog/stamp.go` | the stamp of the leader and the `term_start` entry (section 4.3) |
| `go/internal/landinglog/state.go` | the landing state and its snapshot form |
| `go/internal/landinglog/apply.go` | the apply step and its checks (section 4.4) |
| `go/internal/landinglog/admit.go` | the admission checks of the leader (section 4.7) |
| `go/internal/landinglog/node.go` | the Raft node, the log store and the transport |
| `go/internal/landinglog/project.go` | the projection of each committed `land` (section 4.8) |

The log store lives under `<runtime>/.evolve/peers/raft/`. The transport binds only to the tailnet address of the peer, and it authenticates each peer (section 6.4).

#### 4.2 The landing state

This table is the one definition of the landing state. The ADR, the plan and the research link here.

| Field | Content | Bound |
|---|---|---|
| `main` | the SHA of main | one SHA |
| `lands` | the recent landing records: index, change, old, new, tree, holder, key | the last 256 records, HYPOTHESIS size (section 4.6) |
| `window` | the token, the ticket, the peer of the holder and the index of its last `renew`; or free | one record |
| `queue` | the ship tickets, in the order of the window rule | the open tickets |
| `claims` | for each run-once task: the peer and the claim token | the open claims |
| `tasks` | for each task: its `create` fields, its state, its count of tries and the HOST that created it (section 18.2) | the open tasks and the last 256 closed ones, HYPOTHESIS |
| `anchors` | the last audit trail head of each peer, from `audit_anchor` (section 19.6) | one for each peer |
| `term` | the current Raft term and the peer id of its leader, from the last `term_start` | one record |
| `owner_key` | the raw Ed25519 public key of the owner, pinned by `genesis`, and the owner sequence of `trust` and `amend` | one key and one number |
| `trust` | the trust ref commit. Each allowed peer key with its role and its GOOS and GOARCH. The voters, the revoked keys, the required set and the fleet policy of section 9. | about 20 keys and 10 gate rows, HYPOTHESIS |

The `voters` list of the `trust` state is the one home of the voter set. The Raft configuration follows it: `evolve peer promote` and `evolve peer demote` change Raft only after the matching `trust` entry applies. In both directions the `trust` entry comes first. Between the two steps, the list grants no power that Raft does not. Only a Raft election makes a leader, and the list only says whose `term_start` counts. A Raft leader that the list omits loses only its timer authority until the change ends: a gap of liveness, not of safety.

#### 4.3 The proposer signature, the stamp and `term_start`

The proposer proves the origin of each entry, not the leader. Each entry names its signer and carries a proposer signature. The signature is Ed25519 over the prefix `evolve-entry/1`, a zero byte, the log id of `genesis` and the canonical JSON of the entry. The apply step verifies it with `crypto/ed25519.Verify` against the allowed keys of the `trust` state. The checks of section 4.4 then compare the signer with the holder, the owner or the peer that the state names. A leader that changes a field breaks the signature, so it cannot forge an origin.

The leader wraps each entry that it appends in a stamp. The stamp holds only the Raft term of the leader and the entry bytes as the proposer sent them. The identity of the TLS session of section 6.4 is a hint for the admission checks, not a proof.

When a voter becomes the leader of term T, its first entry is `term_start`. The entry holds the term T and the peer id of the leader, and the leader signs it. The apply step accepts it only when four checks pass:

1. T equals the stamp term of the entry that carries it.
2. T is above the term of the last accepted `term_start`.
3. The signer is the named leader.
4. The signer is in `voters` of the `trust` state.

A voter that does not lead term T cannot take T. Raft lets only the leader of term T append entries in term T, so only that leader writes the stamp T. The honest leader appends its own `term_start` for T first, and it appends no `term_start` of another peer (section 4.7). A `term_start` for T from any other voter thus fails check 1 or check 2. The state records the term and the leader of the last accepted `term_start`. The timer entries of the leader (`expire`, `dequeue` and `claim_expire`) must carry the signature of that leader.

**Assumption A-1.** hashicorp/raft passes each committed entry to `FSM.Apply` as a `*raft.Log`, and `Log.Term` is the term of the leader that appended it. The apply step refuses an entry whose stamp term differs from `Log.Term`. This session did not check A-1 in the library source, so the first acceptance test of MH6 proves it with the in-memory transport.

**The fallback if A-1 does not hold.** The apply step compares the stamp term with the term of the last `term_start` in the state instead. The `term_start` entry itself is the one exception: its checks 1 and 2 above apply. Raft log terms do not go down along the log, and each leader appends `term_start` before any other entry. Thus each later entry of a term follows its `term_start`. Neither form changes the safety of main, because a deposed leader cannot commit an entry.

#### 4.4 The entries and the checks of each apply step

ADR-0181 decision 10 limits the apply step to the stamp, the entry and the landing state. Thus each peer gets the same result, also a peer that lacks the objects of a commit.

**Two kinds of signer.** This list is the one home of the exception:

- Three entries carry the owner signature, not a peer signature: `genesis`, `trust` and `amend`. Each passes the owner checks of its own row. One owner sequence in the state orders `trust` and `amend`, so a stale or replayed owner entry fails.
- Each other entry first passes three common checks:
  - its proposer signature verifies under an allowed key that is not revoked;
  - its stamp term passes the term check of section 4.3;
  - the role of its signer passes the role matrix of section 19.2.

This table is the one home of the fields and the checks of each entry. Sections 18 and 19 explain the task and security entries, and they link here.

| Entry | Signer | Fields | Apply checks | Effect on the state |
|---|---|---|---|---|
| `genesis` | the owner key, once | owner key, owner signature | the state is empty; the owner signature verifies under the named key (section 9) | `owner_key` = the key; the owner sequence = 0 |
| `trust` | the owner key; any peer can carry it | owner sequence, commit, parent commit, `allowed` (peer id, role, GOOS and GOARCH, key), `voters`, `revoked`, `krl`, `required`, fleet `policy`, next owner key, owner signature | (1) The owner sequence is the state value plus one. (2) The parent equals the `trust` commit. (3) The owner signature verifies under `owner_key` (section 9). (4) Each voter has the role HOST or BOTH. | `trust` = the new values; `owner_key` = the next key, if one is set |
| `amend` | the owner key; any peer can carry it | owner sequence, task id, action (cancel, reprioritize, rescope or resolve), the new values, owner signature | (1) The owner sequence is the state value plus one. (2) The owner signature verifies under `owner_key`. (3) The task exists. | the task changes as the action says. A narrower operator key for reprioritize and resolve comes at MH16 (plan §10, Q10); until then `amend` stays owner-only. |
| `term_start` | the leader of the new term | term, leader peer id | (1) The term equals the stamp term. (2) The term is above the term of the last `term_start`. (3) The signer is the named leader. (4) The signer is in `voters`. | `term` = the new term and leader |
| `create` | a HOST | The task id, a hash of the source and the spec. The kind, the spec hash and the source, an inbox item id. The dependencies and the owned and forbidden prefixes. The gate ids, the gate-definition hash and the rank inputs. An optional owner co-signature. | (1) The id is new; a second `create` of one id changes nothing. (2) Each dependency exists, with no cycle. (3) The kind is in the allowed kinds of the fleet policy. (4) The open tasks of the signer stay below its cap. (5) Owned prefixes that meet the protected prefixes need an owner co-signature that verifies under `owner_key`. | a new pending task |
| `enqueue` | the lander: the peer of a lane, or a HOST for a task | change, peer, candidate ref, tree, base main, key. For a task also: task id, claim token, the candidate record of the claim owner, the verdict records. | (1) The signer is the peer. (2) The key is not in `queue` or `lands`. For a task also: (3) the claim token is current. (4) The claim owner signed the candidate record, which names this tree and the token. (5) The verdict records pass record checks 1, 3 and 4 (section 8.3), name the gate-definition hash of the task, and pass. | a new ticket in `queue`, owned by the signer, with the candidate commit and tree |
| `acquire` | the peer of the head ticket | ticket | `window` is free; the ticket is the head by the window rule (section 4.9); the signer owns the ticket | `window` = the ticket; token = the index of this entry |
| `renew` | the holder | token | the token is the window token; the signer is the holder | the last `renew` = the index of this entry |
| `release` | the holder | token, reason | the token is the window token; the signer is the holder | `window` is free; the ticket leaves `queue` |
| `expire` | the leader timer | token, the last `renew` that the leader saw | the signer is the leader of `term`; the token is the window token; the seen `renew` equals the last `renew` of the state | as `release`, with the reason `expired` |
| `dequeue` | the leader timer | ticket | the signer is the leader of `term`; the ticket is in `queue` and does not hold the window | the ticket leaves `queue` |
| `land` | the holder | token, change, old main, new commit, parent, tree, required set, key | (1) The token is the window token, and the signer is the holder. (2) Old main equals `main`, and (3) parent equals old main. (4) The key is not in `lands`. (5) The required set is complete (section 4.5). (6) The new commit is not `main` and not a commit in `lands`. (7) The key equals the key of the ticket in the window. | `main` = the new commit; a new landing record; `window` is free; the ticket leaves `queue` |
| `land` of a task ticket | the holder | the fields of `land`, and the candidate commit and the candidate tree that the merge took | the checks of `land`, and: (8) the claim token of the task is current. (9) The candidate commit and tree equal those of the ticket, which the claim owner signed. (10) Each record of the required set names that candidate commit as the one that its tree merged. | as `land`; the task is landed, its dependents become claimable, and its inbox item closes |
| `reject` | the holder | token, task, the digest of the red verdict of the merged floor | the token is the window token; the signer is the holder | `window` is free; the ticket leaves `queue`; the task goes back to its claim owner, to rebase and gate again |
| `claim` | the claiming WORKER | task, peer, boundary digest, base main, key, try number, release id | (1) The signer is the peer. (2) The release id is the current release of the fleet policy. (3) The task is pending, and each dependency landed. (4) The task has no live claim, and its owned prefixes meet no live claim. | `claims[task]` = the peer; token = the index of this entry; the task is claimed |
| `yield` | the owner of the claim | task, token, reason: gate red after the budget of tries, seat failed, boundary failed, stalled, cannot complete, or hand-off before the start | the token is the claim token; the signer is the owner | the claim ends. The task is pending again, or it needs triage after the cap of tries or with "cannot complete". |
| `claim_expire` | the leader timer | task, token | the signer is the leader of `term`; the token is the claim token | as `yield`, with the reason `expired` |
| `audit_anchor` | the peer of the trail | peer, trail head, sequence | the signer is the peer; the sequence is above the sequence of its last anchor | `anchors[peer]` = the head (section 19.6) |

A check that fails records a refusal with its reason, the same on each peer. A refusal changes nothing else.

The check of `expire` against the last `renew` closes a race with no clock. If the holder renews after the leader decides, the `renew` commits first or the `expire` does. In the first case the `expire` names an old `renew` and fails. In the second case the holder lost the window, and its next `land` fails check 1.

#### 4.5 The required set of a `land`

A `land` must carry a signed record for each row of the required set. The required set lives in the `trust` state, so only an owner-signed entry can change it.

**One gate vocabulary.** The rows and the records use one vocabulary: the gate ids of the registry, the `Name` of each `gatecontract.Entry` that `gateregistry.Entries()` returns (`go/internal/gateregistry/gateregistry.go:10`). One function checks that a gate id is in that vocabulary: `gateregistry.GateID(name string) (string, error)`, in the package `go/internal/gateregistry`. It returns the name only when a registry entry has that name, and an error otherwise. It is a membership check, not a mapping.

- Each writer of a verdict record sets `Record.Gate` through `GateID`.
- The HOST binary sets the gate ids of each `create` through `GateID`, and the leader checks them at admission. The apply step cannot read the registry, because the registry is code.
- The owner's `evolve peer trust` verb builds the rows from the names of `gateregistry.Entries()`.
- The apply step compares two strings of the one vocabulary. It runs no mapping.

Today two writers use other ids: `ship` and `build-floor` (`go/internal/phases/ship/scanshadow.go:29-30`). Neither id has a registry entry. MH7 therefore needs a decision first: the registry gate of each writer, or a new registry entry for it. Plan Q12 holds that decision. The store finds a record by its key, not by its gate (`go/internal/testverdict/store.go:37`), so a later rename keeps the stored hits.

**One platform for each key.** The trust state pins the GOOS and GOARCH of each peer key, not its Go version, so a toolchain change needs no trust change. A record passes a row only when its `Key.Class` equals the class of the row (record check 4). Its GOOS and GOARCH must also match the pin of the signer. A required set with rows of two platforms needs the signatures of two peers.

| Row of the required set | The record that satisfies it |
|---|---|
| one row for each gate id of the landing class, for each required platform class | a `verdict` record with that `Gate`, that `Key.Class`, the tree of the `land` as its `TreeID`, and the outcome pass |
| one review row | an `attestation` record for the change of the `land`, with the outcome pass |
| one test-change row, for a task ticket | a `verdict` record of the registry gate that reads the diff of the candidate with git. It passes when the diff touches no test or gate path, or when a passing review verdict exists. |

The test-change row moves the "review needed" decision out of the apply step into a gate with git, which signs it. Thus the apply step checks only fields and signatures. For a task ticket, each record also names the candidate commit that its tree merged (section 8.2).

A gate that ran in shards gives one `aggregate` record. The aggregate names the digest of each shard record, and the `land` carries the shard records too. The apply step checks the aggregate and each shard record.

For each record, the apply step runs record checks 1, 3 and 4 of section 8.3: the signature, the tree and the platform class. Each is pure computation. A `land` with a missing, failed or unsigned row is refused with the reason `required`.

The binding of the review attestation to the landed tree stays in the ship path. The carry of an audited change over moved mains ([ADR-0180](adr/0180-the-audited-change-carries-over-up-to-three-moved-mains.md)) needs git, so the holder checks it before it proposes, as today.

#### 4.6 Why a replay outside the dedupe window fails

The `lands` field keeps only the last 256 records, so check 4 sees only those keys. Check 2 carries the guarantee outside that window:

1. Main moves only through a `land` whose parent is the old main (check 3).
2. Thus each new main is a child of the old main. The history of main is a chain of commits.
3. A git commit cannot be its own ancestor, so a value of main never comes back.
4. A replayed `land` names an old main that is no longer `main`. Check 2 refuses it, at any later index.

Check 4 still matters inside the window. Its reason `duplicate` tells a proposer that retried after `ErrLeadershipLost` that its first try landed. A replayed `enqueue` outside the window can add a stale ticket. Its `land` then fails check 2, and the leader removes the ticket with `dequeue`.

The premise of step 1 is a true parent field. The apply step only reads that field. The leader checks the real parent at admission, and each peer checks it at projection. A holder that signs a false parent gets a refused projection on each honest peer: drift and a stall, not a fork. Check 6 of `land` also refuses a new commit that is `main` or a commit in `lands`, a cheap guard against a move back.

#### 4.7 The admission checks of the leader

A non-leader peer forwards each proposal to the leader through the peer RPC (section 6.4). The leader checks it before it appends. These checks keep an entry that is sure to fail out of the log. The safety of main does not depend on them.

1. The proposer is an allowed peer, and the entry is at most 64 KiB, HYPOTHESIS bound.
2. For `land`, the leader fetches the new commit by its candidate ref. It checks the tree and the parent against the entry fields.
3. For `land`, the copy rule holds (below).
4. The leader appends its own `term_start` before any other entry of its term. It appends no `term_start` of another peer.

The copy rule depends on the voter count:

| Voters | Rule | Durability of a landed commit |
|---|---|---|
| one | the one voter holds the objects before it appends. It is the leader, so check 2 gives the copy. | the same as today's single host |
| three or more | the objects are on two machines before the append: the leader, after check 2, and the holder. If the holder is the leader, one more voter answers that it holds them. | no single machine loss loses a landed commit |

The safety argument does not change with the voter count. A copy that fails cannot fork main or land an untested tree, because the apply checks do not read objects. A lost copy can only delay a projection, and `PEER_PROJECTION_BEHIND` reports it.

#### 4.8 The projection

Each peer runs one projector. It reads committed `land` records in index order. For each record it does four steps:

1. If the new commit is missing, fetch it by its candidate ref from any peer that holds it.
2. Check that the commit has the recorded parent and the recorded tree.
3. Move the plane main from the old SHA to the new SHA through the land step of the ship path.
4. Record the projected index and the main SHA, the drift probe of research P3.11.

The land step is `HubTarget.Publish` (`go/internal/phases/ship/landing/target.go:46-71`), with the compare of main against the tested base that W4 of the ship-window plan adds. The projection fills its inputs from the `land` entry:

| Input | Field | Value |
|---|---|---|
| `Integration` | `Branch` | `main`, the branch of the plane |
| `Integration` | `CycleBranch` | the candidate ref, `refs/peers/<id>/cand/<change>`, for the log line |
| `Integration` | `Commit` | the new commit of the entry |
| `Integration` | `Binary` | the tracked binary path that the ship uses today |
| `Integration` | `Fleet` | the value that the ship path of that plane sets today (`go/internal/phases/ship/landing_intent.go:216`) |
| `PushRequest` | `Branch`, `Commit` | the same branch and commit; `DryRun` is false |
| `PushRequest` | `Site` | `SiteWorktree`, as the lane landing of today (`go/internal/phases/ship/landing_intent.go:248`) |
| `PushRequest` | `RepairAttempted` | false |

`resetBinary` (`go/internal/phases/ship/landing/target.go:86`) runs on each peer for each landing. It resets the tracked binary of that plane, so the fast-forward does not stop on a dirty file. The projection adds no second home for the landing. The holder also projects its own landing (P-1).

A failure in step 2 or step 3 is drift, never a decision. The peer emits `PEER_PROJECTION_DRIFT`, stops its own proposals and fetches again.

#### 4.9 The window rule, timers and retries

The window rule has one home, `go/internal/shipwindow`. Today `queueHead` (`go/internal/shipwindow/shipwindow.go:268`) finds the head ticket, tests each ticket with an `alive` process-id test and removes a dead ticket. The slice that builds the log moves the order into one pure function, `Head(queue, isLive)`. The file lease passes `pidAlive` (`:329`). The apply step passes "the ticket is in `queue`", because a dead ticket leaves `queue` through a `dequeue` entry. The land reservation of the ship-window plan (W4, D8) is a ticket order inside the same function.

The timers of the leader are these. Each one starts at the apply of an entry, on the clock of the leader only.

| Timer | Start | End | Entry | Value |
|---|---|---|---|---|
| Hold TTL | the grant, or the last `renew` | no `renew` for `DefaultTTL` | `expire` | 15 minutes (`go/internal/shipwindow/shipwindow.go:23`) |
| Hold cap | the grant | the hold passes the cap | `expire` | `DefaultMaxHold`, 60 minutes (`go/internal/shipwindow/heartbeat.go:13`), or the land-only cap of W5 |
| Dead ticket | the memberlist view of the leader marks the ticket peer dead | 5 minutes of continuous death, HYPOTHESIS | `dequeue` | resets when the peer is alive again |
| Claim grace | the memberlist view of the leader marks the owner dead | 5 minutes of continuous death, HYPOTHESIS (report 2, line 124) | `claim_expire` | resets when the owner is alive again |

The holder proposes `renew` each `DefaultTTL ÷ 3`, as the file lease beats today (`go/internal/shipwindow/heartbeat.go:52`). After a leader change, the new leader starts each timer at its own first apply. A failover can thus add up to one timer period, which costs time and not safety.

A lane process that dies on a live peer does not make the peer dead. The supervisor on that peer sees the exit, and it proposes `release` or `yield` for its own entries.

Each `enqueue`, `land` and `claim` carries a key. If a proposal returns `ErrLeadershipLost`, the proposer reads the state through a barrier and proposes again with the same key (research P3.5).

#### 4.10 The ledger stays per peer

The hash-chained ledger stays on each peer (`go/internal/adapters/ledger/ledger.go:90`). It records the cycles of that peer. The landing log records the order of main for the group. Neither copies the other.

## 5. Membership and capability tags

### Issue

The pool knows only the lanes of one host (`go/internal/orchestrator/pool.go:33`). No code knows another machine (F1.20).

### Gap

A work offer needs the list of peers, their liveness and their platform class. A tag that a peer reports about itself can be wrong (report 1, line 21).

### Solution

Three sources, each with one job:

| Source | Job | Home |
|---|---|---|
| The roster | who belongs | the tailnet LocalAPI `Status()`, filtered by the tag `tag:evolve-peer`; or the static list `peers.roster` in the policy |
| hashicorp/memberlist | who is alive | SWIM probes over tailnet addresses, with a key ring |
| The tags | what a peer can do | at most 512 bytes in the memberlist node metadata |

The proposed package is `go/internal/peerset/`, with `roster.go`, `members.go` and `tags.go`. mDNS is not a source of liveness (research P4.5).

The tags hold slow facts only:

| Tag | Example |
|---|---|
| peer id | the fingerprint of the peer key |
| binary | the short SHA-256 of the `evolve` binary and its `vcs.revision` |
| protocol | the version of the entry encoding and of the peer RPC |
| platform class | `testkey.ClassOf` of the local toolchain (section 8.1) |
| CPUs and RAM | `14`, `64G` |
| seat slots | the free seat count |
| voter | voter or non-voter, from the Raft configuration |
| requested role | the `peers.role` request of the install; a hint only, never an authority (section 19.1) |
| state | `accepting` or `draining` |
| policy digest | the SHA-256 of the `peers` key of the policy |
| account digests | the SHA-256 of each model account id that the peer serves |

Fast facts, such as free CPU tokens, are asked at the time of an offer, not put in the tags.

Rules:

1. A peer gets no offer and no claim before it stays alive for 60 s, a HYPOTHESIS start value.
2. A peer outside the N−1 protocol window gets no offer, and it cannot propose (research P4.13).
3. A peer whose policy digest differs from the digest of the leader gets no offer and no claim.
4. Two peers that advertise one account digest both refuse claims for it, and each emits `PEER_ACCOUNT_CONFLICT`.
5. A tag is a hint. Record check 4 of section 8.3 catches a peer that lies about its platform class.
6. Before the MacBook sleeps, `evolve peer drain` sets its state to `draining`.

Detection of a hard failure takes about 5 to 26 s at 2 to 10 peers. That is a HYPOTHESIS from the memberlist defaults (research P4.7). The plan measures it on the MacBook.

## 6. Work classes and the offer protocol

### Issue

Five builders that ran full suites at once drove the load average to 79 on 14 CPUs (report 1, line 23). In wave 198 the verification lock queue held up to 13 claims (F1.3).

### Gap

The verification lock is per host (`go/internal/verifylock/verifylock.go:66-73`). No path sends a test run to another host.

### Solution

#### 6.1 The three classes

| Class | Examples | A copy costs | Moves by | Claim | Fence |
|---|---|---|---|---|---|
| Repeatable (R) | `go test` shards, build, vet, lint, gate shards, spot re-runs | CPU minutes; harmless | local first, then an offer | none | first valid record wins; copies must agree |
| Run-once (O) | lanes and cycles, review seats, console builders | 10 to 60 minutes of quota and a second diff | a pull by a peer with a free seat | a `claim` entry | the claim token at each side effect |
| Landing (L) | the ship window and the land step | not allowed | the landing log | `acquire` | the window token at `land` |

#### 6.2 The key of repeatable work

`testkey.Compute` is the one home of the content key (`go/internal/testkey/key.go:13`). It folds the Go version, `GOOS`, `GOARCH`, `CGO_ENABLED` and the flags into the digest (`go/internal/testkey/key.go:58-65`). The offer, the record and the spot check all name this key. No peer code computes a second key (P-4).

#### 6.3 The offer protocol

The proposed package is `go/internal/peerwork/`, with `offer.go`, `admit.go` and `fetch.go`.

1. The peer computes the key. If its `testverdict` store holds a green result for the key, it uses that result.
2. If its own CPU admission has room, it runs the work locally.
3. Else it finds the feasible peers: the same platform class, enough RAM, alive, accepting and settled.
4. It orders them by the weighted rendezvous hash of the key and the peer id (research P5.11).
5. It sends an offer to the first peer. The offer names the key, the class, the ref, the tree and a deadline.
6. The other peer answers `accept` or `refuse` against its own CPU admission (section 6.5).
7. The accepting peer fetches by tree (section 7), runs the work and returns a signed record.
8. The offering peer runs the record checks of section 8.3. The first valid record wins.
9. A later copy must agree. A difference emits `PEER_RESULT_MISMATCH` and files a flake or drift item.
10. If no answer comes before the deadline, the peer offers again or runs the work locally.

A copy of repeatable work is safe, so a straggler can get a hedge copy. A copy of run-once work never runs.

#### 6.4 The peer RPC

One listener serves the peer RPC: forwarded proposals, offers, fetch requests, status and inbox reads. It binds only to the tailnet address. It uses mutual TLS with certificates from the peer keys, and each side pins the allowed fingerprints of the trust state. The Raft transport uses the same stream layer. The identity of the session is a hint for admission; the proposer signature of section 4.3 is the proof of origin. Git uses SSH (section 7).

#### 6.5 CPU admission on the accepting peer

Each peer counts its own CPU. It refuses an offer that it cannot run now. Approach E of the host-lock plan builds a token pool later (`docs/plans/host-verification-lock-at-10-lanes-2026-12.md` on the branch `cl/10x-host-lock-design`). Until then, an accepted offer takes one claim of the verification lock, `verifylock.AcquireClaim` (`go/internal/verifylock/verifylock.go:151`). The claim sets `Claim.Source` to `peer` (`go/internal/verifylock/verifylock.go:30-35`). The CPU share of the run comes from `lanebudget` (`go/internal/lanebudget/lanebudget.go:74`, `:84`), the one home of each share.

#### 6.6 The darwin set decides where floor work runs

The darwin set lists the packages whose code or tests differ on macOS (`go/.darwin-set`; `go/internal/ciparity/darwin_set.go:37`). It holds 22 of the 436 packages, with `./cmd/evolve` and `./internal/core` (F1.6). Thus:

- the required set names darwin/arm64 for each gate, so the floor of a darwin-set package runs only on darwin peers;
- a package outside the darwin set gets a linux record from a Linux peer, as a separate check;
- a linux record satisfies no darwin row of the required set until the owner changes that set (plan, Q8).

#### 6.7 Run-once work

Each peer pulls run-once work. It never pushes work to another peer. Section 18 gives the task entries, the card and the board view.

1. A peer with a free seat runs its boundary proof (section 19.3).
2. It picks the next claimable task that its own accounts can serve. Rendezvous order cuts races between peers.
3. It proposes `claim` with the digest of its boundary proof.
4. It starts the lane only after the entry commits and the state names it as the owner.
5. Each side effect carries the claim token: the candidate ref, the `land` entry and each inbox transition.
6. A peer that cannot reach a majority starts no new phase of a claimed lane.

The inbox content keeps its one home on the first voter (`runtime/.evolve/inbox/`). Other peers read an item through the peer RPC. The file move of a claim (`go/internal/inboxmover/lifecycle/claim.go:18`) becomes the projection of the `claim` entry on that peer. A `claim` for an item that the inbox peer already closed fails at its projection, and the claimant yields.

The console keeps its role for the operator. Instead of a seat on another host, it proposes an entry. The peer that claims the task runs `evolve agent run` locally (P-7).

## 7. Git namespaces and fetch by tree

### Issue

Lanes share one object store on one host ([ADR-0080](adr/0080-runtime-console-plane-separation.md)). No peer can fetch from another today.

### Gap

A file-sync tool moves files with no snapshot identity (report 1, line 83). A peer that writes the refs of another peer breaks the one-owner rule of research P6.2.

### Solution

Each peer keeps a full clone in its hub. It adds each other peer as a fetch-only remote over SSH on the tailnet.

| Ref | Writer | Readers | Content |
|---|---|---|---|
| `refs/heads/main` | the projection of each peer, on its own hub | each local worktree | main, as the landing log orders it |
| `refs/peers/<id>/cand/<change>` | peer `<id>` only | each peer | a candidate commit for landing |
| `refs/peers/<id>/base/<offer>` | peer `<id>` only | the accepting peer | the pinned base of an offer |
| `refs/peers/<id>/records` | peer `<id>` only | each peer | an append-only chain of record batches |
| `refs/evolve/trust` | the owner only, by a signed commit | each peer | the trust list (section 9) |

Rules:

1. A peer writes only its own namespace. It never pushes into another peer.
2. A peer fetches by ref name, never by a bare SHA.
3. After each fetch, the peer checks the commit SHA and `<commit>^{tree}` against the expected values. A mismatch refuses the work.
4. Each peer authenticates with an SSH user certificate from the owner CA (section 19.1). Its forced command runs only `git-upload-pack` on the hub path.
5. `transfer.fsckObjects` is on. It is hygiene, not a security control (research P6.1).
6. Before a `land`, the copy rule of section 4.7 holds.

## 8. The record and its signature

### Issue

A gate verdict today is a file on the host that ran the gate. The commit gate binds an attestation to a tree (`go/internal/commitgate/attestation.go:9`), and nothing signs it.

### Gap

A result from another host counts only if the reader can check who made it and for which tree and toolchain (research P6.10). No signature code exists (F1.20).

### Solution

#### 8.1 The platform class has one home

`testkey.Toolchain` holds the Go version and the build environment (`go/internal/testkey/input.go:31-36`). `testkey.Compute` folds them into the digest of the key, so a darwin key and a linux key differ. The digest does not expose them for a reader, and `testkey.Key` has no readable class field (`go/internal/testkey/input.go:23-29`).

The design adds that field to the one home. A new `testkey.ClassOf(Toolchain)` returns the class: GOOS, GOARCH and the Go version. `testkey.Compute` fills a new `Key.Class` from it. The digest already holds the same values, so it does not change, and the `testverdict` store keeps each hit. The record, the offer filter, the tags and the apply step all read the class from `Key.Class` or from `ClassOf`. No record field repeats it.

#### 8.2 The fields

A record has one of four kinds. Each kind wraps the structure that already exists, and the envelope adds only what a remote reader needs.

| Kind | Wraps |
|---|---|
| `verdict` | `testverdict.Record` (`go/internal/testverdict/types.go:27-38`): the package, the outcome, the `testkey.Key` with its `Class`, the log, the gate, the tree id and the time |
| `aggregate` | the gate, the tree and the digest of each shard record of one sharded gate |
| `attestation` | the audit binding of a lane ship, or the commit-gate attestation of a manual ship (`go/internal/commitgate/attestation.go:9`), with the change id |
| `candidate` | the task id, the claim token, the candidate commit, the tree and the digest of each verdict record of a task (section 18.2) |

| Envelope field | Content |
|---|---|
| `schema` | `peer-record/1` |
| `kind` | `verdict`, `aggregate`, `attestation` or `candidate` |
| `body` | the wrapped structure. `testverdict` stores only a pass (`go/internal/testverdict/types.go:20`), so the envelope itself carries a red verdict and its failing test names. |
| `peer` | the peer id and the key fingerprint |
| `binary` | the SHA-256 of the `evolve` binary, its `vcs.revision` and `vcs.modified` |
| `command` | the command class and the argv |
| `bind` | the offer id, or the claim token, or the window token |
| `merged` | for a record over the merged tree of a task ticket: the candidate commit that the tree merged. The verifier computes it with git before it signs. |
| `gate_def` | for a gate of a task: the gate-definition hash of the task |
| `times` | queued, started and ended, so a reader splits the wait from the work |
| `exit` | the exit code |
| `log_digest` | the SHA-256 of the full log |
| `sig` | the signature |

#### 8.3 The signature and the record checks

The signature is Ed25519 from the Go standard library (`crypto/ed25519`). It covers the prefix `evolve-record/1` and a zero byte, then the canonical JSON of the record with sorted keys. The check needs no outside module and no parser.

`evolve peer init` makes the peer key with `crypto/ed25519` and stores it in PKCS#8 form. The trust list holds its raw 32-byte public key, its role and its GOOS and GOARCH. It holds no Go version, so a toolchain change needs no trust change. One new package, `go/internal/peersig/`, signs and checks each signed object: records, entries, offers, the trust digest, the release manifest and the audit records. Each prefix (`evolve-record/1`, `evolve-entry/1`, `evolve-offer/1`, `evolve-trust/1`, `evolve-release/1`, `evolve-audit/1`) keeps one kind of signature from passing as another. The SSH keys of the git transport carry the owner-CA certificates of section 19.1.

A record counts for a gate only when each check passes:

1. The signature is valid, and the key is allowed and not revoked in the `trust` state.
2. The `Key` of a `verdict` record equals the key that the offer or the gate asked for, with its `Class`.
3. The tree of the record equals the tree of the check.
4. `Key.Class` equals the class of the check, and its GOOS and GOARCH match the pin of the signer (P-5).
5. `vcs.modified` is false, and `vcs.revision` is main or an ancestor of main.
6. The worker is out of probation for this class (section 8.4).

The apply step of `land` runs checks 1, 3 and 4 on each record of the required set (section 4.5). Those checks are pure computation, so each peer gets the same answer. Checks 2, 5 and 6 run on the peer that asked for the work, before it proposes.

#### 8.4 Probation and spot checks

A signature proves who made a record, not that it is true. The group runs spot checks in the BOINC form (research P6.9).

| Item | Rule |
|---|---|
| Unit of trust | one worker, one gate, one platform class |
| Probation | a new or changed unit gives records that do not count for a gate. Each one runs again on another peer. |
| End of probation | 20 records in a row that agree with the copy, HYPOTHESIS start value |
| Sample after probation | a rate that falls from 100% toward a floor of 5% with the streak, HYPOTHESIS start values; never 0 |
| Choice of the sample | the hash of the `land` index and the record key, below the rate. Each peer computes the same set. |
| Who runs it | another peer of the same platform class |
| Timing | after the landing. A check before each landing puts a second floor on the critical path (report 1, line 107). |
| A failed spot check | the unit returns to probation, `PEER_SPOTCHECK_FAILED` fires, and the main-red path of the ship runs (`go/internal/phases/ship/main_red_stop.go`) |

Any peer can run `evolve peer audit` to check that each sampled record has its copy.

## 9. The trust ref and the revocation list

### Issue

No code knows which key belongs to which host (F1.20).

### Gap

A list that each peer edits by hand drifts. A central authority is one more service to keep alive. Tailnet Lock shows a third form: a signed chain that each node checks (research P6.8). The apply step reads no git object, so it cannot check the signature of a git commit. A signature format that needs a parser puts a parser inside the one step where each peer must agree.

### Solution

The ref `refs/evolve/trust` is the one home of the trust content. Each commit on it holds these files:

| File | Content |
|---|---|
| `allowed` | one line for each peer: the peer id, its role (section 19.1), its GOOS and GOARCH, and its raw Ed25519 public key in base64 |
| `voters` | the peer ids of the voters; each voter has the role HOST or BOTH; the Raft configuration follows it (section 4.2) |
| `revoked` | one line for each revoked raw public key in base64 |
| `krl` | the OpenSSH key revocation list of the SSH certificates (section 19.1) |
| `required` | the rows of the required set (section 4.5), from the names of `gateregistry.Entries()` |
| `policy` | the fleet policy. It holds the SSH CA public key and the current release id. It also holds the open-task cap of each HOST, the allowed task kinds and the protected prefixes (section 19). |
| `signature` | the raw Ed25519 signature of the owner over the trust digest |

The trust digest covers the prefix `evolve-trust/1`, the owner sequence and the parent commit. It also covers the SHA-256 of each other file of the commit and the next owner key. One function of `go/internal/peersig/` checks it with `crypto/ed25519.Verify`, with no parser. The apply step calls that function for each `trust` entry, under `owner_key`. `evolve peer trust verify` calls the same function on the git content, so the ref and the log use one check.

The owner key is an Ed25519 key:

- `evolve peer trust keygen` makes it with `crypto/ed25519` and stores it in PKCS#8 form, on the owner machine only.
- A key from `ssh-keygen -t ed25519` also has a raw public key: the last 32 bytes of the base64 blob of its `.pub` line. The owner tool needs its private part in PKCS#8 form (plan §10, Q10, for where the key lives).
- `evolve peer trust sign` makes the signature. MH2 has a cross-test: a signature from this verb verifies in the apply step.

How a bad `trust` entry fails, with no trust in its proposer:

| Bad entry | The check that refuses it |
|---|---|
| a forged list from a compromised peer | the owner signature fails under `owner_key` |
| a stale entry of an earlier version | the sequence or the parent is not the next one |
| a replay of an entry that already applied | the sequence is not the next one |
| a second `genesis` | the state is not empty |

The owner key is pinned twice:

1. The `genesis` entry pins `owner_key`. The operator makes it on the first voter, once, with a signature of the owner key.
2. Each peer pins the fingerprint in `peers.trust.owner_key` of its own policy, at enrollment.
3. Each peer compares the two at its first projection. On a mismatch, it stops its proposals and emits `PEER_TRUST_DRIFT`.
4. Each peer compares the lists of each `trust` entry with the git content of its commit, at projection. A mismatch emits `PEER_TRUST_DRIFT`.
5. A new owner key comes only through a `trust` entry that the old owner key signed.

The owner key is not on any peer. Enrollment and revocation:

1. `evolve peer init` makes the peer key on the new machine and prints its raw public key.
2. The owner runs `evolve peer trust add` on the owner machine with the key, the GOOS and the GOARCH of the peer.
3. That verb writes the new trust commit with its `signature` file.
4. Any peer that fetched the new commit proposes the `trust` entry.
5. To revoke, the owner runs `evolve peer trust revoke <peer>`. The key moves to `revoked`.
6. After the `trust` entry applies, each record of the revoked key becomes unverified. Spot checks run each record of that key again from the last 50 landings, HYPOTHESIS window.
7. The owner also removes the machine from the tailnet ACL. That step needs the control plane (research P4.11).

## 10. Sandbox parity

### Issue

A seat on a second host must have the same fences as a seat on the Mac. A seat must not reach a peer port.

### Gap

The sandbox writes a Seatbelt profile and a `bwrap` argv from one `Config` (`go/internal/adapters/sandbox/sandbox.go:150`, `:325`). The network rule is all or nothing, and the code has no seccomp and no Landlock (F1.21).

### Solution

One policy, compiled for each system, as Claude Code, `srt` and Codex do (research P7.4):

| Guarantee | macOS | Linux | Today |
|---|---|---|---|
| Write fence of the worktree and the protected paths | Seatbelt `subpath` and `prefix` denies | `bwrap` read-only binds | built ([llm-isolation](llm-isolation.md) §9.1) |
| Exec deny of the LLM binaries | Seatbelt `process-exec` deny | `bwrap` masks | built at `shadow` (§9) |
| Read deny of the secrets in `$HOME` | Seatbelt `file-read-data` deny | `bwrap` masks | built at `shadow` (§9.2) |
| Read deny of the peer key folder | the same deny, one more entry | the same mask, one more entry | new |
| No connection to a peer port | a Seatbelt `network-outbound` deny of the tailnet range, HYPOTHESIS syntax | Landlock TCP connect rules that allow only port 443, HYPOTHESIS: kernel 6.7 or later | new |
| Syscall filter | none: Seatbelt covers it | seccomp in the form of `srt` | new |
| No signal to a host process | `(target same-sandbox)` | `--unshare-pid` | built (§23) |

Two layers close a peer port. The first is the authentication of section 6.4: a seat cannot read the peer key, so it cannot open a session. The second is the network deny. The first layer is the guarantee. The second is defence in depth.

Before a peer accepts run-once work, it runs five deny probes in a real cell:

1. a write outside the worktree;
2. an exec of a denied binary;
3. a read of `~/.ssh`;
4. a read of the peer key folder;
5. a connection to a peer port.

Each probe must fail. These probes are part of the boundary proof of section 19.3, which also gives the containment of each OS. A Linux peer runs on bare metal or a full VM, not in a nested container. On Ubuntu, the enrollment check reads the AppArmor rule for user namespaces (research P7.4).

## 11. Remote seats

### Issue

On 2026-12-03 one CLI update stopped 3 of 3 Claude seats (F1.15). A logout looked like a quota pause (F1.14).

### Gap

No code pins a CLI version. The probe checks only presence (F1.16). Each extra host multiplies these failures.

### Solution

#### 11.1 Supervision stays local

Each peer starts its own seats through the one launcher, `bridge.LaunchLLM` (`go/internal/bridge/launch_llm.go:38`). A seat runs in a detached tmux session on the socket `evolve-bridge` (`go/internal/bridge/tmux.go:67`, `:110`). The final pane goes to `<ws>/<agent>-<session>-final-pane.txt` (`go/internal/bridge/driver_tmux_prepare.go:70`). No peer opens a tmux session or a shell on another peer.

#### 11.2 Logins stay on their machine

1. Each peer logs in on its own machine. No credential file crosses a host.
2. Credentials stay on local disk, never on NFS, iCloud or git.
3. The status of a peer reports the end date of each login. It never reports a secret.
4. Each model account is pinned to one peer in that peer policy (`peers.accounts`). Quota then stays a local fact (research P5.13).

#### 11.3 The claim preflight

The claim preflight is the boundary proof of section 19.3. That section is its one home: the binary, the CLI versions, the logins, the canary call, the deny probes and the policy digest. The rollout of a new CLI version is in section 19.4.

## 12. Failure modes

| Failure | What happens | Cost | Signal |
|---|---|---|---|
| The MacBook sleeps | memberlist marks it dead in about 5 to 26 s, HYPOTHESIS. Its open offers run again elsewhere. If it holds the window, its `renew` stops, and the leader expires the hold after the TTL. The leader expires the claims of a sleeping non-voter that holds claims after the grace. From MH5 the MacBook holds no claims (plan section 10, Q3), so its sleep drops only its offers of repeatable work. | the work of its open offers | `PEER_MEMBER_DEAD`, `PEER_WINDOW_EXPIRED`, `PEER_CLAIM_EXPIRED` |
| A network partition | only the side with a majority commits. The other side builds and gates, but it cannot claim or land. After the heal, check 2 refuses its stale `land` with "rebase needed". | a paused landing on the minority side | `PEER_QUORUM_LOST` on the minority |
| The leader dies during a ship | the gate on another peer goes on. A new leader comes after one election timeout. The `land` commits in the new term. | seconds | `PEER_LEADER_CHANGED` |
| The leader dies after it appends `land` and before the commit | the proposer gets `ErrLeadershipLost`. It reads through a barrier and proposes again with the same key. | one retry | `PEER_PROPOSE_RETRY` |
| A stale holder: two peers believe they hold the window | the stale `land` fails the token check on each peer | one wasted gate run | `PEER_LOG_REFUSED` with `reason=token` |
| The holder process dies during its gate | its `renew` stops. The leader proposes `expire` after the TTL. The next holder gets a higher token. | up to one TTL and the gate time | `PEER_WINDOW_EXPIRED` |
| The peer of a waiting ticket dies | the leader proposes `dequeue` after the grace, so the ticket does not block the head | up to one grace | `PEER_TICKET_DEQUEUED` |
| A replay of an old `land` | check 4 refuses it inside the dedupe window; check 2 refuses it outside (section 4.6) | none | `PEER_LOG_REFUSED` |
| An `expire` or `claim_expire` from a peer that is not the leader of the term | the signer check refuses it (section 4.3) | none | `PEER_LOG_REFUSED` with `reason=signer` |
| An entry with a changed field or a forged origin | the proposer signature fails | none | `PEER_LOG_REFUSED` with `reason=signature` |
| A forged or stale `trust` entry | the owner signature, the sequence or the parent check refuses it (section 9) | none | `PEER_TRUST_REFUSED` |
| A `land` without its required set | check 5 refuses it (section 4.5) | the gate time of the holder | `PEER_LOG_REFUSED` with `reason=required` |
| A compromised enrolled peer | section 13 lists what it can and cannot do. With a required set of one class, it can land a false pass for its own tree once. The spot checks after the landing catch it. | one red main until the main-red path stops the loop; then until the owner revokes its key | `PEER_SPOTCHECK_FAILED`, `PEER_RESULT_MISMATCH` |
| A compromised leader | section 13 lists what it can and cannot do. It can reorder entries, stall landings and expire holds and claims. | until the operator moves the leadership or revokes its key | `PEER_WINDOW_EXPIRED`, `PEER_CLAIM_EXPIRED` |
| The majority is lost | landings stop, and building and gates go on. The owner runs `evolve peer recover` on the peer with the highest committed index. | a paused landing until the owner acts | `PEER_QUORUM_LOST` |
| A peer lacks the objects of a committed `land` | it marks itself behind, fetches, and then projects | a delay on that peer | `PEER_PROJECTION_BEHIND` |
| The projection fails its check | drift: the peer stops its proposals and fetches again | that peer stops proposals | `PEER_PROJECTION_DRIFT` |
| A full disk | the peer refuses offers and claims. A voter with a full disk falls behind the log. | the capacity of one peer | `PEER_DISK_FULL` |
| Version skew after a wake | the peer is outside the N−1 window, so it gets no offer and cannot propose | that peer waits for its upgrade | `PEER_VERSION_SKEW` |
| A CLI update adds a dialog | the canary fails, so the peer refuses claims | the seats of one peer | `PEER_PREFLIGHT_FAILED` |
| The tailnet control plane is down | the data path goes on. Joins, ACL changes and key revocations in the tailnet stop. A revocation in the trust ref still works. | no new peer | none from `evolve` |

## 13. Security model

The fault model is one owner, crash faults, partitions, drift and at most one compromised host (report 2, line 146). The group does not use Byzantine voting. Report 4 adds that any one peer, with its LLM agent, can turn hostile (research P12.8). Section 19 gives the controls for that case. The Agents Rule of Two applies to each seat (report 4, line 11). The seat processes untrusted input, so the binary keeps the signing keys and the state changes out of its reach.

| Asset | Threat | Control |
|---|---|---|
| Main | a fork, or an untested tree | P-1; the apply checks of section 4.4; the required set of section 4.5; probation and spot checks; P-5 |
| The landing log | a forged entry | the proposer signature of each entry, checked in the apply step. Mutual TLS with pinned peer keys. Raft accepts entries only from the leader of the term. |
| The trust state | a forged key list or required set | the owner signature on each `trust` entry, checked in the apply step against the key that `genesis` pins (section 9) |
| Peer keys | theft by a seat | the sandbox read deny of the key folder (section 10) |
| Model credentials | a copy to another host | per-machine logins; the secret read deny; no credential in any record or ref |
| Each peer port | a connection from a seat | authentication first, then the network deny |
| The build cache | a poisoned mapping | signed mappings only; ADR-0181 decision 16 |
| SSH to the hub | a shell for another peer | an owner-CA certificate whose forced command runs only `git-upload-pack`; a fail-closed KRL; tailnet ACLs on port 22; no agent forward (section 19.1) |

This table is the one statement of what a compromised host can do. Sections 12, 17 and 19 link here. A BOTH peer has the powers of the HOST row and of the WORKER row.

| Compromised host | It can | It cannot |
|---|---|---|
| The leader | Reorder entries. Delay or drop proposals, so it stalls landings. Expire the window and claims through its own signed timer entries. Dequeue tickets. | Forge the origin of an entry, because each proposer signs its entry. Acquire, renew, land or claim for another peer. Land a tree without the signed records of the required set. Change the trust state without the owner signature. |
| A HOST | Create tasks of the allowed kinds, below its cap of open tasks. Choose the merge of a candidate onto the current main. Sign false records for its own runs. With a required set of one platform, land a false pass once. Hold the window up to the hold cap. | Create a task on protected prefixes without the owner co-signature. Claim a task. Enqueue a task without the candidate signature of its claim owner. Land under a task ticket a tree that does not name its enqueued candidate. Sign for another peer. Change the trust state or amend a task. |
| A WORKER | Sign false records and a false candidate for its own claimed task. Claim tasks that its own accounts serve. | Hold the window, land, or create a task. Land its own candidate: a HOST runs the merged floor itself. Sign a row of a platform that the trust list does not pin to its key. Change the trust state. |

Three controls bound a false pass of one HOST:

1. The spot checks of section 8.4 run each record of a new unit again, and a sample after probation. A failed check starts the main-red path and returns the unit to probation.
2. The platform binding of section 4.5: with rows of two platforms, a `land` needs the keys of two peers. One compromised peer then cannot land alone.
3. The revocation of section 9 marks each record of the key as unverified.

With a required set of one platform, the first control acts only after the landing. Plan Q12 decides if the required set takes a second platform.

Four rules bound the harm of a compromised peer:

1. A key signs only the runs of its own peer.
2. No peer writes the namespace of another peer.
3. A peer-served cache entry is never the only evidence for a verdict (ADR-0181 decision 16).
4. Model credentials stay on their host and never travel through any record, ref or RPC.

## 14. Observability

The signals use a new module `peer` in `go/internal/signalcenter/event.go`. Each code starts with `PEER_`, as the prefix rule of the module list requires. Each code registers through `RegisterCode` (`go/internal/signalcenter/registry.go:78`).

| Part | Codes | Key fields |
|---|---|---|
| Landing log | `PEER_LOG_APPLIED`, `PEER_LOG_REFUSED`, `PEER_LEADER_CHANGED`, `PEER_QUORUM_LOST`, `PEER_PROPOSE_RETRY` | entry type, index, term, signer, reason, commit latency |
| Window and claims | `PEER_WINDOW_GRANTED`, `PEER_WINDOW_EXPIRED`, `PEER_TICKET_DEQUEUED`, `PEER_CLAIM_GRANTED`, `PEER_CLAIM_EXPIRED` | token, ticket or task, peer, wait |
| Projection | `PEER_PROJECTION_BEHIND`, `PEER_PROJECTION_DRIFT` | index, expected SHA, local SHA |
| Membership | `PEER_MEMBER_ALIVE`, `PEER_MEMBER_SUSPECT`, `PEER_MEMBER_DEAD`, `PEER_VERSION_SKEW`, `PEER_POLICY_DRIFT`, `PEER_ACCOUNT_CONFLICT` | peer, state, protocol, digest |
| Offers | `PEER_OFFER_ACCEPTED`, `PEER_OFFER_REFUSED`, `PEER_RESULT_MISMATCH` | key, class, peer, reason, round trip, fetch time |
| Trust | `PEER_TRUST_UPDATED`, `PEER_TRUST_REFUSED`, `PEER_TRUST_DRIFT`, `PEER_KEY_REVOKED`, `PEER_SPOTCHECK_FAILED` | sequence, commit, fingerprint, record key |
| Seats | `PEER_PREFLIGHT_FAILED`, `PEER_DISK_FULL` | step, CLI, version, free bytes |
| Board | `PEER_TASK_CREATED`, `PEER_TASK_CLAIMED`, `PEER_TASK_CANNOT_COMPLETE`, `PEER_TASK_LANDED`, `PEER_TASK_REJECTED` | task, token, reason, try number |
| Security | `PEER_ROLE_REFUSED`, `PEER_BOUNDARY_FAILED`, `PEER_DIGEST_MISMATCH`, `PEER_RELEASE_MISMATCH`, `PEER_TRAIL_BROKEN` | peer, role, check, expected digest, local digest |

The latency layers of the operating policy ([operating-policy](../operations/operating-policy.md) §0.1) map to this design:

| Layer | Segment that this design adds |
|---|---|
| L0 | one log commit, from the proposal to the apply; one offer round trip; one fetch by tree; one signature check |
| L1 | each exported API of `landinglog`, `peerset`, `peerwork`, `peerrecord` and `peertrust` gets a static latency test |
| L2 | the land step of the ship now holds one log commit. The verify can hold remote shards. |
| L3 | a lane can span two peers: its seats on one, its shards on several |
| L4 | the journey "an inbox item lands on the local main" now spans peers. The `times` of each record let the critical path join across peers. |

## 15. Configuration

The policy file is not tracked in git, so each peer holds its own copy of `.evolve/policy.json`. The `peers` key is the one home of each peer setting. Its digest travels in the tags (section 5), so drift between peers shows at once.

| Key | Content | Stage |
|---|---|---|
| `peers.roster` | the static peer list, when no tailnet tag is used | none |
| `peers.trust.owner_key` | the fingerprint of the owner key | none |
| `peers.accounts` | the model accounts that this peer serves | none |
| `peers.cli_pins` | the pinned version of each CLI | none |
| `peers.role` | the role that this install asks for: HOST, WORKER or BOTH. It is a request only; the trust state grants the role (section 19.1). | none |
| `peers.offers.stage` | `off`, `shadow` or `enforce` for repeatable work | the offer slice |
| `peers.landing_log.stage` | `off`, `shadow` or `enforce` for the landing log | the log slices |
| `peers.claims.stage` | `off`, `shadow` or `enforce` for run-once work | the claim slice |
| `peers.cache.stage` | `off`, `shadow` or `enforce` for the peer build cache | the cache slice |
| `peers.board.stage` | `off`, `shadow` or `enforce` for the task entries of section 18 | the board slice |

The policy file is protected. Each new key also needs `go/internal/policy/strict_keys.go` and the stage-key file of `go/internal/policy/`, which are protected (F1.12).

The verbs live in one new package, `go/internal/cli/peercmd/`. `go/cmd/evolve` gets one registry row and one wiring file, as the `gc` verb has (`go/cmd/evolve/registry.go:67`, `go/cmd/evolve/cmd_gc.go`).

| Verb | Does |
|---|---|
| `evolve peer init` | makes the peer key and prints the public key; with `--genesis` on the first voter, appends `genesis` |
| `evolve peer status` | prints the roster, the liveness, the tags, the leader and the projected index |
| `evolve peer join`, `evolve peer leave` | wrap `AddNonvoter` and `RemoveServer`; remove before add |
| `evolve peer promote`, `evolve peer demote` | change a non-voter to a voter, or back, one at a time, after the matching `trust` entry applies (section 4.2) |
| `evolve peer drain` | sets the state to `draining` before a sleep |
| `evolve peer recover` | the owner step after a lost majority: a forced configuration on the peer with the highest committed index |
| `evolve peer trust keygen`, `add`, `revoke`, `sign`, `verify` | make the owner key; write, sign and check the trust ref with one check function |
| `evolve peer audit` | checks that each sampled record has its copy |
| `evolve peer board` | prints the read-only board view for the operator and the console (section 18.4) |
| `evolve peer release sign`, `verify` | sign the release manifest with the release key; rebuild and compare on a peer (section 19.4) |
| `evolve peer trail` | prints and checks the audit chain of a peer (section 19.6) |

## 16. Guards

Each guard is proposed. The plan names the slice that builds it.

| Rule | Guard | State |
|---|---|---|
| P-1: only a committed `land` moves main | a test: a projector given an uncommitted entry moves nothing; a test: the holder moves its main only through the projection | proposed |
| P-2: the leader only orders | a test: the apply step refuses an `expire`, `dequeue` or `claim_expire` that the leader of the term did not sign. A static test: `landinglog` imports no package of placement. | proposed |
| The origin of each entry | a test: an entry with a changed field, or signed by a key that is not its named signer, is refused | proposed |
| Assumption A-1 | the first acceptance test of MH6: `FSM.Apply` gets a `*raft.Log` whose `Term` is the term of the append | proposed |
| The term of `term_start` | a test: a `term_start` whose term differs from its stamp term, or whose signer is not in `voters`, is refused | proposed |
| The voter set has one home | a test: `evolve peer promote` changes Raft only after the matching `trust` entry applies | proposed |
| One gate vocabulary | a test: each row of the required set names a gate id that a verdict writer emits; a test: each writer sets `Record.Gate` through `gateregistry.GateID` | proposed |
| P-3: one owner for run-once work | a property test over random schedules with the in-memory transport: at most one live claim for each task | proposed |
| P-4: content-keyed repeatable work | a static test: `peerwork` calls `testkey.Compute` and defines no key of its own | proposed |
| P-5: platform classes never mix | a test: a darwin `Key.Class` fails a linux row of the required set, and the reverse. A static test: no record field holds GOOS or GOARCH. | proposed |
| P-6: signed, bound results | a test: a change of any field breaks the signature. A revoked key fails. A `land` without its required set is refused. A darwin key fails a linux row. | proposed |
| P-7: no LLM directs another across hosts | a static test: no peer RPC handler starts a process; only `bridge.LaunchLLM` starts a seat | proposed |
| The apply step is deterministic | a static test: `apply.go` imports no `os`, `net`, `time` or `os/exec`; a property test: two state machines given one log reach one state | proposed |
| No fork under faults | a property test with the in-memory transport: partitions, leader loss and sleeps give one linear main, at the MH6 bar of [plan §6.1](../plans/decentralized-multi-host-peers-2026-12.md#61-the-slice-table) | proposed |
| A replay never lands | a property test: a replay of any applied `land` at any later index is refused, also after the dedupe window | proposed |
| The trust state needs the owner | a test: a `trust` entry with a forged signature, a stale sequence or a wrong parent is refused | proposed |
| One window rule | a test: the file lease and the apply step call one `Head` function | proposed |
| The copy rule | a test: with three voters, the leader refuses a `land` whose objects are on one machine; with one voter, it appends | proposed |
| No agent writes a board field | a static test: no seat path writes a log entry; a test: an artifact that fails its schema emits no progress record | proposed |
| The role matrix | a test for each row of the matrix of section 19.2: an entry from a role outside its column is refused | proposed |
| A WORKER task lands through a HOST | a test: a HOST enqueues the candidate of a WORKER and lands it. A WORKER `acquire` is refused. An `enqueue` without the candidate signature of the claim owner is refused. | proposed |
| The land is bound to the signed candidate | a test: a `land` of another tree under a valid ticket is refused. A test: a required-set record for another candidate is refused. Plan slice MH16 names these red tests. | proposed |
| Test changes need a signed review decision | a test: a task `land` with no passing test-change row is refused (the red tests of plan slice MH16) | proposed |
| Owner entries | a test: an `amend` with a stale owner sequence, or with a forged owner signature, is refused; a valid `amend` applies | proposed |
| The boundary proof | a test for each check of section 19.3: a failed check refuses the job and stops claims on that peer | proposed |
| One release | a test: a claim from a peer of another release id is refused | proposed |

## 17. Limits

The plan lists the non-goals ([plan §3](../plans/decentralized-multi-host-peers-2026-12.md#3-goals-and-non-goals)). The mechanism has these limits of its own:

- The design trusts the owner. One stolen owner key can enroll a false peer or weaken the required set. The owner key is offline for that reason.
- A compromised leader or enrolled peer keeps the powers that section 13 lists. With a required set of one class, one enrolled peer can land a false pass once. The spot checks find it only after the landing.
- The apply step checks the review attestation by its signature and the change id. The carry of the attestation to the landed tree stays a check of the holder (section 4.5).
- A failover can add up to one timer period to a hold or a grace (section 4.9).
- The detection times, the grace, the probation length and the spot-check rates are start values. The slices measure them.
- The inbox read path of section 6.7 is a sketch. The claim slice writes its design card before its build.
- A hardware owner key needs an Ed25519 signer that the owner tool can call. Plan §10, Q10, records that the owner key lives offline on a FIDO key. An `ed25519-sk` signature is not plain Ed25519, so MH2 decides between a raw-Ed25519 FIDO2 token and a signing proxy (plan §10, Q10).
- The stamp-term check rests on assumption A-1 until MH6 proves it. Section 4.3 gives the fallback.
- The task board of section 18 is a view, not a channel. It cannot make the tests of a task meaningful; protected test paths, mutation probes and the "cannot complete" outcome address that (report 3, line 82).
- The ten residual limits of report 4 stay after each control (research P12.9). Section 19.7 lists them.

## 18. The task board

### Issue

The operator asked for an Antigravity-style "swarm harness with a public task board", in which each agent reads its assigned task and updates it when done. In Antigravity, an LLM coordinator posts free text on one board on one host, and an LLM verifier judges "done" (report 3, line 7). The measured results punish a board that agents read, agent-held locks and an agent-set "done" (research P12.4 to P12.7).

### Gap

The landing log of section 4 holds the owner of each claim. It holds no task, no dependency, no scope, no pinned gate and no "cannot complete" outcome.

### Solution

#### 18.1 Keep the view, refuse the channel

A public board is two things: a view and a channel (report 3, line 181). The design keeps the view and refuses the channel.

| Part of the board | Kept or refused | Reason |
|---|---|---|
| A view of each task for the operator and the console | kept | visibility, no duplicate work, and code unblocks dependents |
| Agents read the board | refused | a board that each agent reads spreads injection (P12.4) |
| Agents write a status or "done" | refused | agents game the "done" that they write (P12.5) |
| Agents claim through the board | refused | agent-held locks collapse throughput (P12.7) |
| An LLM coordinator | refused | no LLM in the pipeline starts or directs another (ADR-0154) |

#### 18.2 The task entries

The log holds only the task fields where a race or a lost write gives a wrong answer. The task entries are rows of the entry table of section 4.4, the one home of their fields and checks. They are `create`, `amend`, `claim`, `yield`, `claim_expire`, the `enqueue` of a task, `land` and `reject`. This section explains how they work together.

1. A HOST creates each task from a schema-checked inbox item (section 18.5).
2. A WORKER claims the task. The check that owned prefixes do not meet is an efficiency measure; safety rests on `land` and the gates.
3. The WORKER runs the pinned gates. It signs the verdict records and one `candidate` record (section 8.2).
4. A WORKER cannot hold the window (section 19.2). Its binary sends the records to a HOST through the peer RPC, in rendezvous order.
5. That HOST proposes the `enqueue` of the task, with the records inside, so it owns the ticket from the start.
6. The HOST acquires the window and runs the floor on the merged tree itself. It treats the candidate as untrusted input (report 4, line 93).
   - The HOST chooses the merge of the candidate onto the current main. That choice is safe, because the signed required set verifies the merged tree.
   - Each record of that set names the candidate that the tree merged, and the `land` names the candidate of the ticket. The apply step checks that the names are equal (section 4.4).
7. A green floor gives `land`. A red floor gives `reject`, and the task goes back to its claim owner.

On a BOTH peer, one binary signs the candidate record and the `enqueue`. A candidate that no HOST takes keeps its claim until the claim owner yields it or the leader expires the claim.

#### 18.3 The card

Each agent reads only its own card. The owning binary composes it at the start of the seat. The card extends the input bundle of the artifact index ([llm-isolation](llm-isolation.md) §8, `go/internal/inputindex/`) with typed fields:

- the spec text with its acceptance criteria, and the owned and forbidden prefixes and the gate ids of the `create` entry;
- the base main of the claim;
- for each landed dependency: its main SHA, its changed paths and the typed fields of its declared artifacts;
- on a retry: the failure record of the last verdict, never the transcript of the last try.

The card holds no other task, no other agent, no other peer and no free text that another agent wrote. The one free text in a card is the spec of its own task, the text of its inbox item. The composer fetches that item from the inbox peer through the peer RPC and checks it against the spec hash of `create` before use. The HOST that created the task vouches for the text, and residual limit 1 of section 19.7 applies to it. Coupled work becomes a dependency edge, so the second card already holds the landed result of the first task (report 3, line 137).

#### 18.4 Progress, "done", "cannot complete" and the view

1. An agent writes only its declared phase artifacts, in its own cell, as today. It writes no board field.
2. The binary checks each artifact against its schema. Then it appends a signed progress record to `refs/peers/<id>/progress`.
3. A progress record is a hint. It can delay a stall alert, but it cannot assign, release or complete a task.
4. The artifact schema gets one typed outcome, "cannot complete", with a reason code and evidence references.
5. The binary turns "cannot complete" into `yield` with that reason, and the task goes to triage (P12.6).
6. A watchdog in the owning binary stops a seat with no valid artifact within the phase budget. It proposes `yield` with the reason "stalled".
7. "Done" is the commit of the `land` that carries the claim token, after an `enqueue` with a signed, passing verdict. No agent takes either step.

The board view is a fold of the committed log and the signed peer streams. Each peer can build it again. `evolve peer board` prints it for the operator and the console. The view shows free-text notes only on request and as quoted data. The console acts on the board only through operator verbs that write typed `amend` entries.

#### 18.5 One task from intake to "done"

| Step | Actor (always code) | What it writes, and where | What the agent sees |
|---|---|---|---|
| Intake | a HOST binary with a schema-checked inbox item | `create`, in the log | nothing |
| Claim | the scheduler of a WORKER with a free seat and a green boundary proof | `claim`, in the log | nothing |
| Start | the owning binary | a worktree at the base main, the card, then `evolve agent run` | its card |
| Update | the owning binary, after each artifact passes its schema | a signed progress record, in the peer stream | it writes its artifact, as today |
| Candidate | the owning binary runs the pinned gates, signs the verdicts and the `candidate` record, and sends them to a HOST | the records and the candidate ref; then the HOST proposes `enqueue` | nothing |
| Ship | the window holder runs the floor on the merged tree | `land` or `reject`, in the log | nothing |
| Done | the apply step of each peer | the task is landed; dependents become claimable | dependent cards carry the result |

## 19. Security controls

### Issue

Report 4 assumes that any one peer, with its LLM agent, can turn hostile (research P12.8). Today the single Mac runs Claude and agy seats with `--dangerously-skip-permissions` (`go/internal/bridge/driver_claudetmux.go:15`, `go/internal/bridge/driver_agy.go:37`), with the network open (F1.21). A test child printed live API keys into a transcript on 2026-12-01 (report 4, line 163).

### Gap

The design up to section 17 signs each entry and each record. It does not yet name the role of a machine or prove the boundary of a job. It does not pin the release of each peer or keep an audit trail.

### Solution

#### 19.1 Identity and roles

Two identity layers fail apart (report 4, line 67):

| Layer | Mechanism | Where the key lives |
|---|---|---|
| Network admission | Tailnet Lock: a new node stays out until a lock key signs it. Two always-on signing nodes, the Mac mini and one Linux host, never a laptop. | the ten disablement secrets offline |
| Application role | An owner SSH CA. Each peer gets a host certificate and a user certificate whose principals carry the role: `evolve-host`, `evolve-worker`, or both. | the CA key on a FIDO key or an offline machine |

Each user certificate sets the machine id (`-I`), a serial (`-z`), a validity of hours to a few days (`-V`), `source-address`, `force-command`, `no-pty` and `no-port-forwarding`. The receiving sshd uses `TrustedUserCAKeys`, `AuthorizedPrincipalsFile` and `RevokedKeys`. A `RevokedKeys` file that sshd cannot read refuses each key, so the KRL fails closed (report 4, line 69). A tailnet tag never grants a role.

Three keys exist, and each has one job (plan §10, Q10 and Q21). The operator key of Q10 comes at MH16, and the release key pin in the trust ref comes at MH13 (plan §10, Q21). The owner key is a raw Ed25519 key (section 9). It signs the trust digest, each `amend` and each `create` co-signature. A separate release key signs the release manifest. The owner CA key is an SSH key on a FIDO key or an offline machine, and it signs only the SSH certificates.

The role of an install is a per-install setting: "each LLM CLI with the evo skill can be HOST, WORKER or BOTH". The `peers.role` key holds the request only. The owner grants the role in the `allowed` line of the trust ref, and the CA issues the certificate from that line. Thus the trust ref is the one home of the role, and the principal is its projection. A worker that edits its own setting to HOST gains nothing.

| Role | Voter | Holds the window and lands | Creates tasks | Claims and runs tasks | Accepts offers |
|---|---|---|---|---|---|
| HOST | can be, when the owner lists it in `voters` | yes | yes | no | yes |
| WORKER | no | no | no | yes | yes |
| BOTH | can be, when the owner lists it in `voters` | yes | yes | yes | yes |

The peer RPC and the Raft transport keep mutual TLS with pinned peer keys (section 6.4). Report 4 prefers a forced SSH command for the RPC. The design keeps TLS, because the apply step checks a signature on each entry, so the transport is a second layer.

Raft and memberlist bind only to tailnet addresses, with tailnet grants for each pair of peers. No peer turns on Tailscale SSH or `tailscale serve`, and tailscaled stays at v1.104.4 or later (report 4, line 73). Gossip carries hints only. Each entry carries a proposer signature (section 4.3), so the authentication of the transport is a second layer.

The revocation runbook runs in this order:

1. Delete the node in Tailscale, or run `tailscale lock revoke-keys` for a signing node.
2. Run `evolve peer trust revoke <peer>`. It adds the key to `revoked` and the certificate serial to `krl`.
3. The `trust` entry applies on each live peer within one commit.
4. Remove the peer from `voters`, then from the Raft configuration (section 4.2).
5. Short certificate lifetimes cover the peers that were offline.
6. Rotate each secret that the machine held.

Steps 2 to 4 work also when the Tailscale account is lost. The plan rehearses the runbook before any machine gets work.

#### 19.2 The role matrix

The apply step checks the role of the signer of each entry against the `trust` state at that log index (report 4, line 79). Each replica runs the check.

| Entry | HOST | WORKER | BOTH | Other signer |
|---|---|---|---|---|
| `genesis`, `trust`, `amend` | no | no | no | the owner key only; an operator key for reprioritize and resolve comes at MH16 (plan §10, Q10) |
| `term_start` | yes, when in `voters` | no | yes, when in `voters` | none |
| `expire`, `dequeue`, `claim_expire` | no | no | no | the leader of the term only |
| `create`, `enqueue`, `acquire`, `renew`, `release`, `land`, `reject` | yes | no | yes | none |
| `claim`, `yield` | no | yes | yes | none |
| `audit_anchor` | yes | yes | yes | the peer of the trail only |

A WORKER signs the `candidate` record of its task, and a HOST signs the `enqueue` that carries it (section 18.2). Thus each task ticket needs the signatures of both roles. The `land` of that ticket must name the same candidate, and so must each record of its required set (section 4.4). Section 13 states what a compromised HOST can still do. Checks 3, 4 and 5 of `create` bound it: the allowed kinds, the cap of open tasks, and the owner co-signature for protected prefixes.

The fleet policy projects the protected prefixes from `guards.ProtectedSurfaceManifest` (`go/internal/guards/integrity_surface.go:37`), the one home of the protected list. The owner's trust verb writes the projection.

The `create` and `claim` entries form the task envelope, with a fixed field list (section 18.2). No separate envelope exists, and no second signature format exists (ADR-0181 decision 23). The worker checks the envelope in the order of section 19.3, check 1.

#### 19.3 The boundary proof and the containment of each OS

Before each job, the worker binary runs these checks in this order (report 4, line 125). A job is an offer or a claimed task. If a check fails, the binary refuses the job.

1. The job has its committed, signed entries. For a task, a `create` from an allowed HOST and a `claim` that names this peer. For an offer, an offer that an allowed peer signed under the prefix `evolve-offer/1`.
2. The job runs as the dedicated non-admin worker user, never as root or as the owner.
3. A canary inside the boundary fails to read `~/.ssh` and the peer key folder, and to write outside the worktree.
4. The canary also fails to reach a host off the allowlist or to send UDP to port 53. It reaches the allowlisted model API.
5. The policy digest, the CLI versions and the `evolve` binary match the signed release (section 19.4).
6. The workspace is a fresh clone, with `.git/hooks` and `.git/config` not writable, and with its own `TMPDIR` and `GOCACHE`.
7. The only secret in reach is the model credential of the seat, hidden from subprocesses, of the right kind.
8. The resource caps are in force.
9. Each routed login is valid for at least 24 hours, HYPOTHESIS margin.
10. One headless canary call shows the expected `capabilities`, each plugin loaded, and an empty `plugin_errors`.

After the job, the binary stops the process tree or the cgroup and keeps the diff and the logs. It checks that no agent config, hook, MCP file or shell rc file changed. Then it deletes the clone or the VM overlay. The lease watchdog runs outside the boundary, as a root-owned service.

Any failed check stops claims on that peer at once and emits `PEER_BOUNDARY_FAILED`. This follows the brake rule of the project: a consistent failure stops the work first.

| Machine | Agent seats | Gate runs | Caps |
|---|---|---|---|
| Ubuntu server | a dedicated non-admin user; `bwrap`, seccomp and Landlock (section 10); the AppArmor profile for user namespaces | rootless Podman with gVisor, or Firecracker; no network (`GOPROXY=off`, a read-only module cache) | `systemd-run --user --scope` with `MemoryMax`, `CPUQuota`, `TasksMax` and `RuntimeMaxSec` |
| Mac mini | a dedicated standard user; the owner home at mode `0700`; Seatbelt | Linux gates in a Lima or `container` VM; darwin gates in one of at most two macOS guest VMs | the VM limits, or a watchdog that stops the processes of the worker user |
| MacBook | none from MH5, because agent seats run only for claimed run-once tasks and the MacBook holds no claims (plan section 10, Q3); a non-voter | the same VM | the VM limits |

More rules of the boundary:

- An unattended seat that leaves the OS sandbox runs only inside a disposable VM with its own egress allowlist. A Claude seat on the host runs in `dontAsk` or auto mode with the strict sandbox. An agy seat stays in bypass mode inside the OS sandbox (plan §10, Q16).
- The egress allowlist names exact hosts. The seat proxy and the VM or host firewall each enforce it.
- The memory caps fit `-race`, which takes 5 to 10 times the memory (research P5.10). Else a cap stop looks like a test failure.
- The binary, outside the boundary, does all git transport, so the agent holds no SSH key.
- No signing key sits in an OS account that an LLM CLI can read. The binary runs as its own OS user and owns the peer key folder at mode `0700`.
- On a BOTH machine, the host signer and the seats run as different OS users (report 4, line 91). The sandbox deny of section 10 stays as a second layer.

#### 19.4 The release and the configuration

1. A release key signs one release manifest (plan §10, Q21), under the prefix `evolve-release/1` of `go/internal/peersig/`.
2. The manifest lists the SHA-256 of each binary of each platform and the hash of the skills and plugin tree. It also lists the git commit, the policy digest and the approved CLI versions.
3. The release id is the digest of the manifest. The fleet policy of the trust ref names the current release id.
4. Each peer builds the commit again with `CGO_ENABLED=0 go build -trimpath`. It refuses the release if the hash differs (research P6.6).
5. Each claim and each RPC message carries the release id. A peer refuses work from another release, and fails closed.
6. A new release goes to one canary peer and one soak first. Versions sit side by side behind one symlink, so a rollback is a symlink flip.

The configuration below the agent:

- Skills and plugins reach a peer only in the signed release, from a marketplace pinned to a commit SHA.
- From stage 4: managed settings lock the marketplaces, plugin-only customization, the sideload flags and the MCP servers. Each MCP server is pinned by its binary hash and by the hash of its tool descriptions.
- Headless seats start with `--setting-sources user`, so a repository cannot add hooks or MCP servers to them.
- From stage 4: Claude Code pins with `DISABLE_UPDATES` and a managed minimum version equal to the maximum. At stage 0 the pins are the fail-closed `claude --version` check, the env pin and the digest over the files that exist. Codex pins with `requirements.toml`. The launcher sets `AGY_CLI_DISABLE_AUTO_UPDATE` in the environment that it builds.
- `evolve` compares `claude --version` with the manifest before each seat and fails closed. A new CLI version goes first to one canary peer and one smoke seat.
- The guard policy is root-owned managed settings at stage 4, when seats run as their own OS user. No root-owned file exists before then (plan §10, Q24).
- The policy digest is a SHA-256 over the managed files, the hook scripts, the user settings and the plugin. It also covers the Codex and agy config and the CLI and `evolve` binaries. The binary computes it before each claim, before each seat and on a timer. A mismatch refuses work with `PEER_DIGEST_MISMATCH`.
- No cycle diffs the guard surface. The commit gate, a PreToolUse deny and OS ownership each enforce that rule.
- Each peer keeps its own `GOCACHE` and `GOMODCACHE`. A release builds from an empty cache with `-mod=readonly`.

#### 19.5 Credentials

Section 11.2 gives the login rules. The security controls add these rules (report 4, lines 143-147):

- Values never cross peers. Names and state do: the secret names, the credential kind, the sign-in end dates, the quota readings and the retry categories.
- Each machine gets its own `setup-token`, so a revocation affects one worker.
- Unattended API-key seats sit in a dedicated Console organization that the capped monthly API credit funds (plan Q17).
- Workers keep no long-lived secret other than the model credential: no GitHub token and no SSH key in the reach of a seat.
- The model-improvement setting is off. Workers set `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC` and a short `cleanupPeriodDays`.
- Quota follows the account. The scheduler keeps a budget for each account, and it stops each seat of an exhausted account together.

#### 19.6 The audit trail

The Raft log proves the order of entries, and snapshots cut its history. Thus each peer also keeps an audit trail (report 4, line 151):

- The trail is an append-only chain of signed records in `refs/peers/<id>/trail`, under the prefix `evolve-audit/1`. A chain of git commits is hash-linked.
- A record holds its sequence, the Raft term and index, and the actor peer with its role and certificate serial. It also holds the typed action, the target, the task id, and the base and result SHAs. It holds the CLI, the model, the permission mode, the decision with its reason code, and the time.
- The trail covers enrollment, certificates, KRL and Tailnet Lock changes, and role changes. It also covers window events, claims, landings, each CLI launch with its permission flags, and each signature failure and refusal.
- It also records the signs of persistence: new launchd, systemd or cron units, `authorized_keys` changes, rc-file edits, runner registrations and new workflow files.
- It stores no token, key, environment value or brief body, only their hashes.
- An `audit_anchor` entry in the log pins the head of each trail, and a copy of each head goes off the fleet. `evolve peer trail` checks a chain.
- The `audit_anchor` entry is a row of the entry table of section 4.4.

The hash-chained ledger of cycles (section 4.10) stays separate. The trail records security events.

#### 19.7 Residual limits

These limits stay after each control (report 4, lines 32-43):

1. Prompt injection has no complete defense. Each worker agent can be steered inside its boundary.
2. A compromised peer loses its own role keys, login and quota until revocation and rotation (section 13).
3. A compromised HOST can sign bad tasks inside its role, within the checks of `create` (section 13).
4. A vendor sandbox is not an isolation boundary. A VM must sit outside for unattended bypass seats.
5. The sandboxes of Claude Code, Codex and agy share one design, so they are not independent layers.
6. macOS cannot cap the memory of a process tree, and a Mac runs at most two macOS guest VMs.
7. A compromised Tailscale account can cut the mesh. It cannot add a peer under Tailnet Lock.
8. Agents can game the tests that decide "done". Mutation probes and the review of test diffs reduce this.
9. Quota is per account, so more machines add no tokens.
10. agy has thin controls: no documented version pin and no managed policy.

#### 19.8 The stop rule

1. Any signature failure, policy-digest mismatch or canary failure stops claims on that peer at once.
2. No stage of the plan proceeds while the revocation runbook is not rehearsed.
3. The measure of success is how fast the group cuts off one compromised peer.
