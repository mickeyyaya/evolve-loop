# Plan: run the loop on several machines as peers that share one landing log

- **Status:** proposed, round 3 plus the operator answers of 2026-12-04 (section 10), 2026-12-05. The addendum of 2026-12-05 adds the task board and the security controls: slices MH12 to MH17 and the stages of section 7.1. Step 1 of the operator procedure: design, then architecture review, then build. Section 11 maps each finding of rounds 1 and 2 to its fix.
- **Design:** [multi-host-peers](../architecture/multi-host-peers.md). **Decision:** [ADR-0181](../architecture/adr/0181-peers-share-one-replicated-landing-log-and-everything-else-is-peer-to-peer.md). **Research:** [multi-host-decentralized-scaling-2026-12](../research/multi-host-decentralized-scaling-2026-12.md).
- **Related plans:** [ship window](ship-window-verify-outside-2026-12.md) (W0 to W5). [10x](pipeline-throughput-10x-2026-11.md) (T5b, Q2). [split of `cmd/evolve`](split-cmd-evolve-2026-11.md). The host-lock plan is `docs/plans/host-verification-lock-at-10-lanes-2026-12.md` on the branch `cl/10x-host-lock-design` (H, G, P0, B1, A1; round 4 removed C). It is not on main yet, so this plan cites it by its ids, for example "host-lock F38".
- **Ids:** the PF ids are the facts of this plan (section 2). "Research F1.x" and "research P2.x" are ids of the research dossier. Each code line is at base `312d63550c`. "Synthesis" marks our own inference or arithmetic.

**Where each belief lives.** This plan owns the goals, the bars, the scores, the slices and the order. The [spec](../architecture/multi-host-peers.md) owns the mechanism and the landing state. [ADR-0181](../architecture/adr/0181-peers-share-one-replicated-landing-log-and-everything-else-is-peer-to-peer.md) owns the decision, its invariants and the conditions that reverse it. Each file links to the others and does not restate them.

**Terms used throughout.** The spec defines peer, voter, leader, landing log, landing state, entry, stamp, apply step, projection, token, offer, record, platform class, required set and trust ref. This plan adds four terms:

- **Slice:** one unit of build with its own red tests, its own pass test and its own rollback. The ids start with MH, and section 6.1 lists them all.
- **Measured wave:** a wave of the loop that carries one timed change and reads its effect ([operating-policy](../operations/operating-policy.md) §0.1, M7).
- **X:** ships per hour.
- **MEASURED, HYPOTHESIS:** a MEASURED value comes from a source that this plan cites. A HYPOTHESIS is an estimate with its method.

## Table of contents

- [1. Request](#1-request)
- [2. Facts](#2-facts)
- [3. Goals and non-goals](#3-goals-and-non-goals)
- [4. Candidate designs](#4-candidate-designs)
- [5. Decisions](#5-decisions)
- [6. Components](#6-components)
- [7. Order](#7-order)
- [8. Verification](#8-verification)
- [9. Risks](#9-risks)
- [10. Open questions](#10-open-questions)
- [11. Review findings and their fixes](#11-review-findings-and-their-fixes)

## 1. Request

The operator asked on 2026-12-04: "We need a scaling solution to connect multiple Mac mini or MacBook or Linux server or Ubuntu... to distribute the CPU loading and tasks to different connected devices if we have the same skill installed... do the research and come up with the design and plan... all the needed docs".

The operator then added: "I want the scaling solution to be decentralized if possible, similar to p2p (no need to be the same, do the research on best options)."

The console brief asks for at least four approaches:

- A, a fixed coordinator with workers;
- B, symmetric peers with one Raft log;
- C, a leaderless main;
- D, an elected coordinator without a replicated log.

It asks for a score of each and a slice plan from one voter to three. Each slice needs a measured pass test and a rollback. The brief also asks for the order against the host-lock work C and A1, and the open operator questions.

The addendum answers two more requests of the operator. The first is an Antigravity-style "swarm harness with a public task board". The second is the security of the fleet, with this setting: "each LLM CLI with the evo skill can be HOST, WORKER or BOTH". Research §12 holds the evidence. Spec §18 and §19 hold the mechanism. This plan adds slices MH12 to MH17 and the stages of section 7.1.

## 2. Facts

| Id | Fact | Source | Label |
|---|---|---|---|
| PF1 | The host has 14 CPUs. | research F1.1 | MEASURED |
| PF2 | `cmd/evolve` has 4,696 tests and a 20-minute limit. At 1 CPU it timed out at 1,201.189 s with 0 failed tests. | research F1.2 | MEASURED |
| PF3 | The verification lock is per host. In wave 198 its queue held 5 to 13 claims, and it stayed busy. | research F1.3 | MEASURED |
| PF4 | The ship window held 35.6 minutes for each ship in wave 196. That caps X at 1.69. Lanes waited 25.0% of lane time. | research F1.4 | MEASURED |
| PF5 | X was 1.766 and 2.079 at two readings of wave 198. | host-lock F38 | MEASURED |
| PF6 | After the ship-window plan, up to five verifies run at once outside the window, on one host. | research F1.5 | the ship-window plan states it |
| PF7 | The darwin set holds 22 of 436 packages, with `./cmd/evolve` and `./internal/core`. | research F1.6 | MEASURED |
| PF8 | The landing is `HubTarget.Publish`, a fast-forward under the plane lock. The ship-window plan keeps it as the one home (its D14). | research F1.7 | code read |
| PF9 | The window, the lock queue and the inbox claim prove a holder by a process id or a file rename. | research F1.17, F1.18 | code read |
| PF10 | The code has no listener for peers, no Raft and no signature. `go/go.mod` declares `go 1.23` and two modules. | research F1.20 | code read |
| PF11 | The sandbox network rule is all or nothing. The code has no seccomp and no Landlock. | research F1.21 | code read |
| PF12 | No code pins a CLI version. One CLI update stopped 3 of 3 Claude seats on 2026-12-03. | research F1.15, F1.16 | MEASURED, local note |
| PF13 | Two voters tolerate zero failures. Three tolerate one. | research P3.8 | documented |
| PF14 | An elected primary without a replicated log loses landed writes: an RPO under one minute. | research P3.3 | documented |
| PF15 | A gate-verified main and a unique claim are not coordination-free. | research P2.2, P2.4, P5.12 | proven |
| PF16 | At 2 to 10 machines, decentralized placement buys availability, not throughput. | research P5.4, P5.6 | MEASURED at 60 to 110 nodes; synthesis for 2 to 10 |
| PF17 | T5b, Linux runners, is blocked: "The operator approves no new spend now". | research F1.13 | operator decision, 2026-11-30 |
| PF18 | The terms of Anthropic restrict automated access, and the billing of `claude -p` is reported to differ. | research P7.5 | secondary reports |
| PF19 | One `cmd/evolve` item in progress refused 5 todos at admission. The split item itself was refused. | host-lock F43 to F45 | MEASURED |
| PF20 | `testkey.Key` has no readable platform field. `Toolchain` holds the Go version and the build environment, and `Compute` folds them into the digest. | `go/internal/testkey/input.go:23-36`, `go/internal/testkey/key.go:58-65` | code read |
| PF21 | `gateregistry.Entries()` holds the gate ids of the registry, for example `unit-test-floor`. Verdict writers use two other ids today: `ship` and `build-floor`. | `go/internal/gateregistry/gateregistry.go:10`, `go/internal/phases/ship/scanshadow.go:29-30` | code read |
| PF22 | The Claude and agy seats run with `--dangerously-skip-permissions`. | `go/internal/bridge/driver_claudetmux.go:15`, `go/internal/bridge/driver_agy.go:37` | code read |
| PF23 | A test child printed 11 API key values into a session transcript on 2026-12-01. | report 4, line 163 | MEASURED, local note |
| PF24 | The kernel guards are hooks in the project file `.claude/settings.json`. No root-owned managed settings exist. | report 4, line 165 | local check of report 4, not checked again |
| PF25 | The board report finds no source that measures its combination of six task entries, a card and a code-run "done". | research §12.1 | gap |
| PF26 | The fleet is feasible on three conditions: a proven boundary, no LLM-readable signing key, and settled terms. | research P12.8 | inference of report 4 |

## 3. Goals and non-goals

The goals are in order. A gain in X never pays for a red or forked main. The bar of each goal is the pass test of one slice in section 6.1, its one home.

| Goal | Measure | Bar |
|---|---|---|
| G1. Main stays linear and gate-verified | forks; landed trees without their required set | 0 in each wave; the guards of MH6 and MH7 |
| G2. Landings survive the loss of one machine | the next `land` commits after one voter stops, at three voters | the drill of MH8 |
| G3. More CPU for floor work | the hold of floors with `./cmd/evolve` in one load band | the bar of MH5 |
| G4. The first linux verdicts | a signed linux record for each landed main | the bar of MH4 |
| G5. No duplicate run-once work | two live claims for one task | the bar of MH10 |
| G6. Each slice is measured | each slice reports its layer, its delta and its sample count | 100% of the slices |
| G7. No agent reads the board or decides "done" | board fields that an agent wrote; landed tasks that a later change reverts | the bar of MH16 |
| G8. Each job runs inside a proven boundary | jobs that ran without a green boundary proof | the bar of MH9 |
| G9. A compromised peer is cut off fast | the time of each layer of the revocation runbook | the drill of MH2 |

Non-goals:

- The plan does not raise the serial cap of the ship window. The ship-window plan owns the window hold, and the split plan owns the 20-minute package.
- The plan does not add model quota. More hosts add CPU, not tokens (research P5.13).
- The plan does not move the release path or GitHub ([ADR-0177](../architecture/adr/0177-the-pipeline-lands-and-verifies-locally-and-github-receives-only-official-releases.md)).
- The plan runs no LLM lane on a second host before Q1 has an answer (ADR-0181 decision 18).

## 4. Candidate designs

### 4.1 The six designs

| Id | Design | Who orders main | Who places work | Loss of one machine |
|---|---|---|---|---|
| A | A fixed coordinator with pull-based workers (report 1) | the coordinator, by a compare of main | the coordinator, by tokens | landings and dispatch stop until the owner acts |
| B | Symmetric peers that share one Raft landing log (report 2) | the apply step on each peer | each peer: local first, then an offer or a pull | landings go on with three voters |
| C | A leaderless main: gossip claims, a CRDT order | no safe answer exists | each peer | the group survives, but main is not safe |
| D | An elected coordinator without a replicated log | the master of the term | the master | an automatic failover that can lose landings |
| E | Stay on one host, with the on-host levers only | the host | the host | everything stops |
| F | A packaged scheduler: Nomad, k3s, Ray or Temporal | a second controller | the scheduler | depends on the product |

### 4.2 The criteria

We name the criteria before the scores. Each score is 1 (bad) to 5 (good).

| Criterion | Weight | What a 5 means |
|---|---|---|
| Safety of main | 2, and a veto below 5 | no fork and no untested landing under any fault |
| Gain in CPU for gates | 2 | the full CPU of each peer serves the floors and verifies |
| Availability | 1 | landings survive the loss of any one machine |
| Decentralization | 1 | no fixed machine holds a special role |
| Operator cost | 1 | the fewest machines, verbs and recovery steps |
| Build size | 1 | the least new code and the fewest new dependencies |
| Fit with the code homes | 1 | it reuses the homes that the spec names |
| Path in steps | 1 | each step lands alone, with a shadow and a rollback |

Safety is a veto, because goal G1 comes first. A design with a safety score below 5 is out, whatever its total.

### 4.3 The scores

| Design | Safety (×2) | CPU gain (×2) | Availability | Decentralization | Operator cost | Build size | Fit | Path | Total | Veto |
|---|---|---|---|---|---|---|---|---|---|---|
| A | 5 | 4 | 2 | 1 | 4 | 4 | 4 | 5 | 38 | pass |
| B | 5 | 4 | 4 | 4 | 3 | 2 | 4 | 4 | 39 | pass |
| C | 1 | 3 | 5 | 5 | 3 | 3 | 1 | 2 | 27 | out |
| D | 2 | 4 | 4 | 3 | 3 | 3 | 3 | 3 | 31 | out |
| E | 5 | 2 | 1 | 1 | 5 | 5 | 5 | 5 | 36 | pass |
| F | 3 | 3 | 3 | 2 | 2 | 2 | 1 | 2 | 24 | out |

The reasons for the key scores:

- C gets safety 1, by PF15.
- D gets safety 2, by PF14.
- F gets safety 3 and fit 1: multi-node Ray and k3s are Linux-only, and each product is a second controller (report 1, section 1).
- A and B get the same CPU gain. The offload of floor shards is the same in both. Neither raises the cap of the window (PF16).
- B gets build size 2. It adds Raft, a log store, memberlist and a transport, the first large outside dependencies (PF10).
- E gets CPU gain 2. One host keeps 14 CPUs, and the two darwin-set giants stay on it (PF1, PF7).

### 4.4 Why B wins

B wins by one point over A, and three over E. The decisive difference is not the total. The one-voter form of B behaves like A, with the same safety and the same operator cost. B then turns into a group that survives the loss of a machine with two promotions, not a rewrite. A has no such step: its failover is an owner step forever, or it becomes D. That fits the request "decentralized if possible" at the lowest safe cost.

B pays for this in build size and in three always-on voters. The plan contains that cost in two ways. The slices with no landing behavior come first (MH1 to MH4). The group can stop at one voter after MH7 and keep each gain in CPU. The conditions that reverse the decision are in [ADR-0181](../architecture/adr/0181-peers-share-one-replicated-landing-log-and-everything-else-is-peer-to-peer.md#consequences), "What changes our mind".

### 4.5 What throughput to expect

These estimates are HYPOTHESIS values. Each slice measures its own number.

| Lever | Method | Estimate |
|---|---|---|
| A second Mac with its own verification lock | the utilization law of the host-lock plan, section 2.8: two locks serve the queue in parallel | up to 2 times the lock ceiling on X, while the lock binds |
| Floor shards of `./cmd/evolve` on two Macs | hold′ = s + (1 − s) ÷ k, with the serial share s ≈ 0.2 (host-lock F24) and k = 2 | the floor hold falls 30% to 40% |
| A Linux cross-check | off the critical path | no change in X; new linux verdicts |
| Three voters | one log commit adds milliseconds to a land step of minutes (research P3.1) | no change in X; availability |
| Remote LLM lanes | quota does not grow with hosts (research P5.13) | X grows only with more accounts |

The serial ship window stays the cap. After W4 of the ship-window plan, the window holds about 1 to 2 minutes for each ship, an estimate of that plan. Then the CPU for concurrent verifies binds, which is what peers add (PF6).

## 5. Decisions

These are the decisions of the plan: the order, the scope and the first steps. The architecture decisions are in ADR-0181, and the plan does not restate them.

| Id | Decision | Because | Rejected options and why |
|---|---|---|---|
| D1 | Build design B of ADR-0181 in the slices of section 6, in the order of section 7. | section 4.3, section 4.4 | Build A first and B later: the window home then changes twice. |
| D2 | The first work on a peer is the Linux cross-check of each landed main. It is records only and off the critical path. | research R5; PF7 | Linux shards first: the darwin set holds the two giants. Remote LLM lanes first: ADR-0181 decision 18. |
| D3 | The first CPU lever is darwin floor shards on a second Mac (MH5). Its enforce wave carries no A1 move. | PF2, PF3, PF7; host-lock D5 | Shards before the host-lock lever (P0, then B1 if needed): two changes on one metric in one wave. |
| D4 | The new verbs live in `go/internal/cli/peercmd/`. `go/cmd/evolve` gets one registry row and one wiring file, as `gc` has (`go/cmd/evolve/registry.go:67`, `go/cmd/evolve/cmd_gc.go`). | research R9; PF19 | Verbs in `go/cmd/evolve`: a larger footprint there while the split runs. |
| D5 | Each slice that changes behavior has a stage key with `shadow` first. Each enforce takes its own measured wave. | [ADR-0167](../architecture/adr/0167-shadow-stages-prove-themselves-on-chained-evidence.md); operating-policy M7 | Two timed changes in one wave: their effects cannot be told apart. |
| D6 | The landing log library lands together with its first production caller, the shadow of the ship path (MH6). | operating-policy (wiring proofs); round 1 review | A library slice alone: no caller for several waves, and drift from `shipwindow` with each test green. |
| D7 | The landing log enforces only after W4 of the ship-window plan holds at enforce for one wave. | PF8; ship-window plan W4 | Before W4: two designs then change one land step at the same time. |
| D8 | No slice raises the `go` directive as a side effect. MH3 and MH6 report the minimum Go version of each new module first. A raise is its own change (Q11). | PF10; round 1 review | A raise inside MH3 or MH6: an untracked toolchain change inside each platform class. |
| D9 | The peer cache needs a Go 1.24 toolchain on each peer. It changes no `go` directive. | PF10; research note B2 | A raise of the `go` directive for the cache: the directive sets the language version, and the toolchain that runs reads `GOCACHEPROG`. |
| D10 | MH1 adds the platform class to `testkey.Key` as `Key.Class`, through one function `testkey.ClassOf`. The digest does not change. | PF20; spec §8.1 | A `platform` field in the record: a second home. The class only inside the digest: no reader can compare it. |
| D11 | The MacBook takes repeatable work only and never claims tasks, from MH5 (Q3, open design point). | PF13; ADR-0181 decision 14 | Claims on the MacBook now: a lid close costs a grace of quota. |
| D12 | MH2 adds `gateregistry.GateID`, the one membership check of a gate id. MH7 moves the two other writer ids after Q12 names their registry gates. | PF21; spec §4.5 | A table that maps `ship` and `build-floor` to rows: a second home of gate ids that drifts with each new gate. |
| D13 | MH1 adds `go/internal/peersig/`, the one package that signs and checks records, entries and the trust digest with raw Ed25519. | spec §8.3, §9; round 2 review | An SSHSIG parser in the apply step: a parser bug splits the peers at the one step where they must agree. |
| D14 | The rollout follows the six stages of section 7.1. Each security control lands one stage before the capability that it guards. | research P12.13; ADR-0181 decision 38 | One stage for all controls at the end: a capability then runs with no control for a time. |
| D15 | Stage 0 hardens the single Mac before any second machine joins (MH12, MH13, MH9, MH14). | PF22 to PF24; report 4, line 169 | Harden only the new peers: the single Mac has the exact shape that the s1ngularity attack looked for. |
| D16 | The task board runs first at one voter, on local lanes (MH16), before any remote claim (MH10). | report 3, line 177 | The board with remote claims only: its gain in visibility and fencing waits for Q1. |

## 6. Components

### 6.1 The slice table

This table is the one home of each bar. Each bar is a HYPOTHESIS start value. The slice records its baseline before it moves, and the operator can change a bar with that baseline in hand.

The protected column lists only the files of the diff, checked against `go/internal/guards/integrity_surface.go`. Each new policy key value and each stage flip is also an operator edit of the protected `.evolve/policy.json` on each peer.

| Id | What | Protected files | Pass test (measured) | Rollback |
|---|---|---|---|---|
| MH1 | `Key.Class` in `testkey`; the `peersig` package; signed records; `evolve peer init` and `peer record` | `go/internal/testkey/input.go`, `go/internal/testkey/key.go` | sign and check each green verdict of one wave: 100% checked, 0 failures. The p99 of one check is at most 5 ms. The verdict store hit rate does not change. | revert the slice; no gate reads a record yet |
| MH2 | The trust ref with roles, the SSH CA key, the KRL and the fleet policy; the owner Ed25519 signature; `genesis`; `gateregistry.GateID`; `evolve peer trust` | `go/internal/policy/strict_keys.go`, `go/internal/gateregistry/gateregistry.go` | a drill on two hosts: a signature of the owner tool verifies in the apply step. A forged and a stale `trust` entry are refused. The revocation runbook of spec §19.1 cuts off a test peer at each layer, and each layer time is recorded. An unenrolled device cannot reach the peer RPC. | delete the key `peers.trust.owner_key` |
| MH3 | Membership, tags, the peer RPC with mutual TLS; `evolve peer status` and `drain` | `go/internal/policy/strict_keys.go` | a three-machine drill: the MacBook is dead within 30 s of a lid close; 0 false deaths of wired peers in 24 h | stop the listener |
| MH4 | The Linux cross-check of each landed main | none | one wave: a linux record for 95% of landed mains within 60 minutes; the agreement rate for each package reported | stop `evolve peer serve` on the Linux peer |
| MH5 | Darwin floor shards on a second Mac, CPU admission, probation, spot checks | `go/internal/core/build_floor_reviewer.go`, `go/internal/policy/stage_keys.go` | enforce wave: the floor hold with `./cmd/evolve` falls 30% in one load band; 0 timeouts; 0 failed spot checks | `peers.offers.stage` to `shadow` |
| MH6 | The landing log library and one voter at `shadow` beside the file window, on the production ship path | `go/internal/phases/ship/gitops_landing.go`, `go/internal/phases/ship/landing_intent.go`, `go/internal/policy/stage_keys.go` | First, the A-1 test passes, or the fallback of spec §4.3 is in. 10,000 fault schedules give one linear main. Then one wave: 100% of landings mirrored, 0 disagreements. The p99 of a land step grows at most 50 ms. The commit p99 is at most 20 ms. | `peers.landing_log.stage` to `off` |
| MH7 | One voter at `enforce`: the window token, the required set and the projection move main, on the ship path and the batch path | `go/internal/phases/ship/gitops_landing.go`, `go/internal/phases/ship/native.go`, `go/internal/phases/ship/landing/target.go`, `go/internal/integration/train.go`, `go/cmd/evolve/cmd_integration_batch.go` | one wave in switchback blocks: 0 reds on main, 0 forks, 100% of landings with their required set, 100% of verdict gate ids from `GateID`. The serial time is at most 5% above the W4 wave. | `peers.landing_log.stage` to `shadow` |
| MH8 | Three voters, the MacBook as a non-voter, the membership and recovery verbs | none | a fault drill: the two-voter step of the promotion, and a new leader within 10 s. A landing after one voter stops. A stop, then a recovery, after two stop. 0 drift. | `evolve peer demote` and `leave` for the two Linux voters |
| MH9 | The boundary proof of spec §19.3 before each job, first on the single Mac; Linux seccomp and Landlock; the peer key and peer port denies | `go/internal/adapters/sandbox/sandbox.go`, `go/internal/adapters/sandbox/landlock_linux.go`, `go/internal/adapters/sandbox/seccomp_linux.go`, `go/internal/bridge/sandbox_wrap.go`, `go/internal/bridge/sandbox_paths.go`, `go/internal/looppreflight/checks.go`, `go/internal/policy/strict_keys.go` | a green proof each hour for 7 days on each peer. One seeded failure of each check refuses the job and stops claims. 0 false refusals. | the stage of each rule to `shadow` |
| MH10 | Remote claims across peers, on the task entries of MH16 | `go/internal/inboxmover/lifecycle/claim.go`, `go/internal/policy/stage_keys.go` | shadow wave: 0 duplicate claims. Enforce wave with one remote lane: 0 duplicate lanes, 0 token escapes, X not below the last wave | `peers.claims.stage` to `shadow` |
| MH11 | The peer build cache for each platform class, with signed mappings | `go/internal/policy/stage_keys.go` | shadow wave: hit rate and request latency for each class. Enforce only if the floor compile time falls 15% with 0 failed spot checks | `peers.cache.stage` to `off` |
| MH12 | Single-host hardening. Host seats leave bypass mode, as the seat-permission plan `docs/plans/seats-leave-permission-bypass-2026-12.md` stages it. A read deny of the owner home and the one design of the egress allowlist. An allow-listed environment for seats and test children. | `go/internal/bridge/driver_claudetmux.go`, `go/internal/adapters/sandbox/sandbox.go`, `go/internal/bridge/sandbox_wrap.go`, `go/internal/bridge/hermetic_env.go` | One wave on the single Mac. 0 Claude host seats in bypass mode (the agy exception has its home in the seat-permission plan) and 0 key values in transcripts. The canary checks 3 and 4 of spec §19.3 are green. X is not below the last wave. | the stage of each rule to `shadow` |
| MH13 | The signed release manifest, the rebuild compare, the policy digest and fail-closed CLI pins | `go/internal/looppreflight/checks.go` | A seeded rebuild with another hash is refused. A seeded edit of a file that the digest covers refuses work (a root-owned managed file only from stage 4). One wave checks the digest before 100% of claims and seats. | the stage of the release check to `shadow` |
| MH14 | The audit trail of each peer and its `audit_anchor` entry | none | one wave: 100% of launches, refusals and signature failures have a record; a seeded edit breaks the chain check; 0 secret values in any record | stop the trail writer; nothing reads it yet |
| MH15 | Gate containment for each OS: a VM or gVisor for gates, resource caps, no network | none | per-job canary green on each peer. The floor overhead under each containment is measured; it is at most 20% for the chosen one. A seeded memory hog stops with no false test failure. | run offered gates outside the containment at `shadow` |
| MH16 | The task board at one voter: the task entries, the card, `evolve peer board`, "cannot complete", the progress stream | `go/internal/inputindex/card.go`, `schemas/handoff/build-report.schema.json`, `go/internal/policy/stage_keys.go` | One wave at one voter. 100% of lane tasks have `create`, `claim` and `land` in the log. 0 board fields that an agent wrote. Each "cannot complete" goes to triage. The measures of report 3, line 177, are recorded. | `peers.board.stage` to `off` |
| MH17 | Separate OS users. The binary owns the keys, and seats run as a dedicated non-admin user. Mac seats get Linux-VM gates; the MacBook runs only in a Linux VM. | `go/internal/bridge/launch.go`, `go/internal/bridge/launch_llm.go` | a canary as the seat user fails to read the key folder with the sandbox off. One wave of lanes as the seat user, with X not below the last wave. | seats run as the owner user again |

### 6.2 The slices

Each slice below gives its gap, its files, its red tests, the method of its pass test and its wiring proof. The bar and the rollback are in section 6.1.

**MH1. The platform class and signed records.**

- *Gap:* a remote result counts only with an identity, and no signature code exists (PF10). The platform class has no reader in `testkey` (PF20).
- *Files:* `go/internal/testkey/input.go`, `go/internal/testkey/key.go`, `go/internal/peersig/peersig.go`, `go/internal/peerrecord/record.go`, `go/internal/peerrecord/check.go`, `go/internal/cli/peercmd/peercmd.go`, `go/internal/cli/peercmd/init.go`, `go/internal/cli/peercmd/record.go`, `go/cmd/evolve/cmd_peer.go`, `go/cmd/evolve/registry.go`, `go/cmd/evolve/cli_contract_verbs.go`.
- *Red tests:* `TestCompute_KeyClassComesFromTheToolchainAndTheDigestDoesNotChange`, `TestPeerSig_APrefixOfOneKindNeverVerifiesAnother`, `TestRecord_AChangeOfAnyFieldBreaksTheSignature`, `TestRecord_ADarwinClassFailsALinuxCheck`, `TestRecord_ALinuxClassFailsADarwinCheck`, `TestRecord_ASignerOfAnotherPinnedClassFailsTheRow`, `TestRecord_NoEnvelopeFieldHoldsGOOSOrGOARCH`, `TestRecord_AModifiedBinaryFailsTheCheck`.
- *Method:* `evolve peer record sign` and `check` run offline over each green `testverdict` record of one wave. The verdict store hit rate of that wave is compared with the wave before.
- *Wiring proof:* the registry row runs the verb, and a test runs it through `dispatch`.

**MH2. The trust ref, the owner signature, `genesis` and the gate ids.**

- *Gap:* no code knows which key belongs to which host (spec section 9). Two gate vocabularies exist (PF21).
- *What the addendum adds:* the role of each peer, the `krl`, the SSH CA key and the fleet policy in the trust ref. `evolve peer trust` issues each SSH certificate from the `allowed` line of the peer (spec §19.1).
- *Operator steps (Q13, Q14):* Tailnet Lock with two always-on signing nodes. The SSH CA key on a FIDO key or an offline machine. The sshd settings of spec §19.1.
- *Files:* `go/internal/peertrust/chain.go`, `go/internal/peertrust/allowed.go`, `go/internal/peertrust/revoked.go`, `go/internal/peertrust/required.go`, `go/internal/gateregistry/gateregistry.go`, `go/internal/cli/peercmd/trust.go`, `go/internal/policy/peers.go`, `go/internal/policy/policy.go`, `go/internal/policy/strict_keys.go`.
- *Red tests:*
  - `TestTrustEntry_ASignatureOfTheOwnerToolVerifiesInApply`, the cross-test of `evolve peer trust sign` and the apply check.
  - `TestTrustEntry_AForgedSignatureIsRefused`, `TestTrustEntry_AStaleSequenceIsRefused`, `TestTrustEntry_AWrongParentIsRefused`, `TestGenesis_ASecondGenesisIsRefused`.
  - `TestTrustRef_VerifyAndApplyCallOneCheckFunction`.
  - `TestGateID_AReturnsTheNameOfARegistryEntryAndRefusesAnyOther`, `TestRequired_EachRowNamesARegisteredGate`.
- *Method:* on the Mac mini and one Linux box, the verb signs a real trust commit and the apply step checks it. A drill proposes a forged entry, a stale entry and a revocation.
- *Wiring proof:* `evolve peer trust verify` reads the real ref through `dispatch`.

**MH3. Membership, tags and the peer RPC.**

- *Gap:* the pool knows only the lanes of one host (spec section 5).
- *Files:* `go/internal/peerset/roster.go`, `go/internal/peerset/members.go`, `go/internal/peerset/tags.go`, `go/internal/peerrpc/server.go`, `go/internal/peerrpc/tls.go`, `go/internal/signalcenter/event.go`, `go/internal/cli/peercmd/status.go`, `go/internal/cli/peercmd/drain.go`, `go/internal/policy/peers.go`, `go/internal/policy/strict_keys.go`, `go/go.mod`, `go/go.sum`.
- *Red tests:* `TestPeerRPC_AKeyOutsideTheTrustStateIsRefused`, `TestTags_APeerWithAnotherPolicyDigestGetsNoOffer`, `TestTags_APeerOutsideTheProtocolWindowIsMarkedSkew`, `TestTags_TwoPeersWithOneAccountBothRefuseIt`, `TestTags_TheTagsFitIn512Bytes`, `TestTags_TheClassComesFromClassOf`.
- *Method:* a drill with the Mac mini, one Linux box and the MacBook. The signals give the time to "dead" and the false deaths. The slice reports the minimum Go version of memberlist (D8).
- *Wiring proof:* `evolve peer status` reads the live membership through `dispatch`.

**MH4. The Linux cross-check.**

- *Gap:* Linux-only failures surface only after a release (report 1, line 41). T5b waits for agreement data (PF17).
- *Files:* `go/internal/peerwork/fetch.go`, `go/internal/peerwork/crosscheck.go`, `go/internal/cli/peercmd/serve.go`.
- *Red tests:* `TestFetchByTree_ATreeMismatchRefusesTheWork`, `TestFetchByTree_ABareSHAIsNeverFetched`, `TestCrossCheck_ALinuxRecordNeverEntersADarwinRow`, `TestCrossCheck_ALinuxOnlyRedFilesAnItem`.
- *Method:* the records of one wave against the landings of that wave. The report gives the agreement rate of darwin and linux for each package. Each linux-only red becomes an inbox item.
- *Wiring proof:* `evolve peer serve` runs on the Linux peer and writes `refs/peers/<id>/records`.

**MH5. Darwin floor shards on a second Mac.**

- *Gap:* one host serves the verification lock, and the two giants are darwin-only (PF3, PF7).
- *Files:* `go/internal/peerwork/offer.go`, `go/internal/peerwork/admit.go`, `go/internal/peerwork/shards.go`, `go/internal/peerwork/spotcheck.go`, `go/internal/verifylock/observer.go`, `go/internal/verifylock/holder.go`, `go/internal/core/build_floor_reviewer.go`, `go/internal/policy/stage_keys.go`.
- *Red tests:* `TestShards_EachTopLevelTestRunsInExactlyOneShard`, `TestShards_TheMergedCoverProfileEqualsTheProfileOfOneRun`, `TestOffer_AWorkerOnProbationGivesNoRecordThatCounts`, `TestOffer_TheAcceptingPeerTakesAVerifyLockClaimWithSourcePeer`, `TestSpotCheck_EachPeerComputesTheSameSample`.
- *Shadow:* the second Mac runs the shards beside the local floor. The wave records the agreement and the floor time that the shards give. The local floor still decides.
- *Method:* the enforce wave reads the median hold of floors with `./cmd/evolve` in one load band. It also reads the floor timeouts, the first-pass red rate and the spot checks.
- *Wiring proof:* the production floor cover pass calls `peerwork` at `shadow` and at `enforce`.

**MH6. The landing log at `shadow`, one voter.**

- *Gap:* no code agrees on a fact across hosts (PF9, PF10), and nobody knows if a log agrees with the file window on real landings.
- *Files:* `go/internal/landinglog/entry.go`, `go/internal/landinglog/stamp.go`, `go/internal/landinglog/state.go`, `go/internal/landinglog/apply.go`, `go/internal/landinglog/admit.go`, `go/internal/landinglog/node.go`, `go/internal/landinglog/project.go`, `go/internal/landinglog/shadow.go`, `go/internal/shipwindow/head.go`, `go/internal/shipwindow/shipwindow.go`, `go/internal/phases/ship/shipwindow_lease.go`, `go/internal/core/shipwindow_hold.go`, `go/internal/phases/ship/gitops_landing.go`, `go/internal/phases/ship/landing_intent.go`, `go/internal/policy/stage_keys.go`, `go/go.mod`, `go/go.sum`.
- *The window rule:* `queueHead` (`go/internal/shipwindow/shipwindow.go:268`) becomes the pure `Head(queue, isLive)`, with no change of behavior (spec section 4.9). If W4 changes the same file first, this slice rebases on W4.
- *Red tests:*
  - First, the spike for assumption A-1: `TestRaftSpike_FSMApplyGetsTheLogTermOfTheAppend`. With the in-memory transport, `FSM.Apply` gets a `*raft.Log` whose `Term` equals the term of the leader that appended it. If it fails, the slice builds the fallback of spec §4.3 before any other test.
  - `TestApply_AStaleTokenMovesNoMain`, `TestApply_ARepeatedKeyAppliesOnce`, `TestApply_AParentThatIsNotMainIsRefused`, `TestApply_ImportsNoClockNoFileAndNoNetwork`.
  - `TestApply_AReplayOfAnyAppliedLandAtAnyLaterIndexIsRefused`, also after the dedupe window (spec section 4.6). `TestApply_ALandBackToACommitInLandsIsRefused`.
  - `TestApply_AnEntryWithAChangedFieldFailsItsProposerSignature`, `TestApply_AnEntrySignedByAnotherPeerIsRefused`.
  - `TestApply_AnExpireNotSignedByTheLeaderOfTheTermIsRefused`, `TestApply_AnExpireThatNamesAnOldRenewIsRefused`, `TestApply_ALandWithoutItsRequiredSetIsRefused`.
  - `TestApply_ATermStartWhoseTermDiffersFromItsStampIsRefused`, `TestApply_ATermStartOfASignerOutsideVotersIsRefused`, `TestAdmit_TheLeaderAppendsNoTermStartOfAnotherPeer`.
  - `TestLandingLog_TenThousandFaultSchedulesGiveOneLinearMain`, `TestLandingLog_AtMostOneLiveClaimForEachTask`.
  - `TestAdmit_TheCopyRuleFollowsTheVoterCount`, `TestHead_TheFileLeaseAndTheApplyStepUseOneRule`.
  - `TestShadow_EachLandingWritesOneLandEntryWithTheIntentFields`, `TestShadow_ADisagreementEmitsARefusalAndNeverBlocksTheShip`.
- *Method:* the property tests run with the in-memory transport. The shadow wave compares each log decision with the file window. The slice reports the count of new modules, the minimum Go version of each (D8) and the change in binary size.
- *Wiring proof:* `TestShadow_TheProductionShipPathCallsTheLog`: the ship path of `gitops_landing.go` calls the shadow at `shadow`, and calls nothing at `off`.

**MH7. One voter at `enforce`.**

- *Gap:* the window proves a holder by a process id (PF9). Two landing paths move main: the ship and the batch (research F1.19).
- *Blocked by:* Q12, which names the registry gate of the writers `ship` and `build-floor`. `GateID` checks membership; it does not decide that mapping.
- *Files:* `go/internal/shipwindow/shipwindow.go`, `go/internal/phases/ship/shipwindow_lease.go`, `go/internal/phases/ship/gitops_landing.go`, `go/internal/phases/ship/native.go`, `go/internal/phases/ship/landing/target.go`, `go/internal/integration/localmain.go`, `go/internal/integration/train.go`, `go/cmd/evolve/cmd_integration_batch.go`, `go/cmd/evolve/cmd_composition_wiring.go`, `go/internal/phases/ship/scanshadow.go`, `go/internal/peerrecord/gate.go`, `go/internal/landinglog/project.go`.
- *What it adds:* each gate of the required set writes a signed `verdict` record, and the ship writes the `attestation` record. The `land` carries the required set (spec section 4.5). The two writer ids of `go/internal/phases/ship/scanshadow.go:29-30` move to registry ids through `gateregistry.GateID`.
- *Red tests:* `TestEnforce_AStaleTokenMovesNoMainOnTheShipPath`, `TestEnforce_TheBatchLandsOnlyThroughACommittedLand`, `TestEnforce_TheHolderMovesItsMainOnlyThroughTheProjection`, `TestEnforce_EachRequiredGateWritesASignedVerdict`, `TestEnforce_TheShadowValueRestoresTheFileLease`, `TestEachVerdictWriterSetsItsGateThroughGateID`, `TestRequired_EachRowNamesAGateIdThatAVerdictWriterEmits`.
- *Method:* one wave in switchback blocks of 2 to 4 hours, as W4 uses. The wave reads the reds on main, the forks, the required sets, the serial time and `ORCHESTRATOR_SHIP_WINDOW_LEASE_BROKEN`.
- *Wiring proof:* the ship path and the batch path each land through the log at `enforce`, in a test through `dispatch`.

**MH8. Three voters and the MacBook.**

- *Gap:* one voter has the fault tolerance of one machine (PF13).
- *Files:* `go/internal/landinglog/node.go`, `go/internal/landinglog/project.go`, `go/internal/cli/peercmd/join.go`, `go/internal/cli/peercmd/promote.go`, `go/internal/cli/peercmd/recover.go`.
- *Red tests:* `TestJoin_RemoveComesBeforeAdd`, `TestPromote_OneServerAtATime`, `TestPromote_RaftFollowsTheAppliedVoterList`, `TestRecover_RefusesAPeerBelowTheHighestCommittedIndex`, `TestProjection_EachPeerReachesTheSameIndexAndMain`.
- *Method:* a fault drill on the real machines, read from the signals:
  1. promote in the order of spec section 3, and record the time at two voters;
  2. kill the leader during a gate on another peer: the `land` commits, and a new leader comes;
  3. stop one voter: the next `land` commits;
  4. stop two voters: landings stop, gates go on, and `PEER_QUORUM_LOST` fires;
  5. run `evolve peer recover`: landings start again;
  6. after each step, the projected index and main are equal on each peer.
- *Then:* one measured wave at three voters, with X not below the MH7 wave.
- *Wiring proof:* each verb runs through `dispatch` in the drill.

**MH9. The boundary proof.**

- *Gap:* no CLI pin, no canary call, no Linux seccomp or Landlock, and an all-or-nothing network rule (PF11, PF12). No job proves its boundary before it runs (PF26).
- *What it builds:* the ten checks and the after-job checks of spec §19.3. They run first for the local seats of the single Mac (stage 0), then on each peer. Check 5 needs MH13.
- *Files:* `go/internal/looppreflight/boundary.go`, `go/internal/adapters/sandbox/sandbox.go`, `go/internal/adapters/sandbox/landlock_linux.go`, `go/internal/adapters/sandbox/seccomp_linux.go`, `go/internal/bridge/sandbox_wrap.go`, `go/internal/bridge/sandbox_paths.go`, `go/internal/looppreflight/checks.go`, `go/internal/policy/peers.go`, `go/internal/policy/strict_keys.go`.
- *Red tests:* five contract rows, one for each deny probe of spec section 10, on each OS. One red test for each check of spec §19.3, for example `TestBoundary_ARootOrOwnerUserRefusesTheJob`, `TestBoundary_AWritableGitHooksFolderRefusesTheJob`, `TestBoundary_AnAPIKeyOnASubscriptionSeatRefusesTheJob`, `TestBoundary_AFailedCheckStopsClaimsOnThePeer`.
- *Method:* the proof runs each hour on each peer for 7 days. Each check gets one seeded failure.
- *Wiring proof:* the loop preflight calls the boundary proof before each claim and each offer.

**MH10. Remote claims across peers.**

- *Gap:* an inbox claim is a file rename on one host (PF9).
- *Blocked by:* Q1. It builds on the task entries of MH16 and the OS users of MH17.
- *Files:* `go/internal/landinglog/claims.go`, `go/internal/peerrpc/inbox.go`, `go/internal/inboxmover/lifecycle/claim.go`, `go/internal/orchestrator/pool.go`, `go/internal/admission/admission.go`, `go/internal/policy/stage_keys.go`.
- *Design card first:* the inbox read path of spec section 6.7 gets its own card and review before the build.
- *Red tests:* `TestClaims_TwoPeersRaceOneItemAndOneClaimCommits`, `TestClaims_AnInboxMoveWithAStaleTokenIsRefused`, `TestClaims_AMinorityPeerStartsNoNewPhase`, `TestClaims_TheConsoleProposesAndStartsNoRemoteProcess`, `TestClaims_AForwardedClaimExpireIsRefused`.
- *Method:* a shadow wave counts the duplicate claims. The enforce wave runs one remote lane and reports the burn of the remote account for each ship.
- *Wiring proof:* the pool claims through the log at `enforce`.

**MH11. The peer build cache.**

- *Gap:* each peer compiles each package again. A shared cache is also a write path into each gate (research P6.4).
- *Condition:* a Go 1.24 toolchain or later on each peer (D9).
- *Files:* `go/internal/peercache/prog.go`, `go/internal/peercache/verify.go`, `go/internal/policy/stage_keys.go`.
- *Red tests:* `TestPeerCache_ABodyWhoseHashDiffersFromTheOutputIDIsRefused`, `TestPeerCache_AnUnsignedMappingIsRefused`, `TestPeerCache_AVerdictWithAPeerOnlyInputRebuildsLocally`.
- *Method:* the shadow wave measures the hit rate and the request latency for each platform class.
- *Wiring proof:* the floor runs with `GOCACHEPROG` set to the plugin at `shadow`.

**MH12. Single-host hardening.**

- *Gap:* host seats run in bypass mode (PF22). A test child put live keys into a transcript (PF23). The network is open for each seat that reaches a model (PF11).
- *Files:* `go/internal/bridge/driver_claudetmux.go`, `go/internal/bridge/driver_agy.go`, `go/internal/bridge/realizer.go`, `go/internal/adapters/sandbox/sandbox.go`, `go/internal/bridge/sandbox_wrap.go`, `go/internal/bridge/hermetic_env.go`.
- *Order:* MH12 is the one home of the egress allowlist design, and it designs the list once at stage 0. The operator gave this answer (H8) on 2026-12-04, and the seat-permission plan records it under its Q11. The move of host seats out of bypass follows the seat-permission plan `docs/plans/seats-leave-permission-bypass-2026-12.md` (branch `cl/10x-seat-permission-mode-design`; Q16). MH12 does not restate its stages.
- *What it builds:* host seats in `dontAsk` or auto mode with the strict sandbox. A read deny of the owner home except the worktree, the toolchain and the CLI state. An egress allowlist. The allow-listed environment of ADR-0154 I-2 at `enforce`, for seats and test children.
- *Operator steps (Q24):* `chmod 700` on the home and `600` on the dotfiles; the model-improvement setting off.
- *Red tests:* `TestDriver_AClaudeHostSeatNeverGetsTheBypassFlag` (Claude seats only; agy seats follow the seat-permission plan), `TestSandbox_TheOwnerHomeIsDeniedExceptTheWorktree`, `TestHermeticEnv_ATestChildGetsNoKeyVariable`.
- *Method:* one wave on the single Mac. A scan of the transcripts of the wave counts key values.
- *Wiring proof:* each seat launch in the wave goes through the changed drivers.

**MH13. The signed release and the policy digest.**

- *Gap:* each CLI updates itself, and no code compares a binary or a config with a signed release (PF12, PF24).
- *Files:* `go/internal/releasepipeline/peer_manifest.go`, `go/internal/cli/peercmd/release.go`, `go/internal/peerset/digest.go`, `go/internal/looppreflight/checks.go`.
- *Red tests:* `TestRelease_ARebuildWithAnotherHashIsRefused`, `TestRelease_AClaimFromAnotherReleaseIsRefused`, `TestDigest_AnEditOfAManagedFileRefusesWork`, `TestPins_AClaudeVersionOffTheManifestRefusesTheSeat`.
- *Operator steps:* set the stage 0 pins of spec §19.4 (the fail-closed `claude --version` check, the env pin and the digest over the files that exist). The managed-settings locks and the `DISABLE_UPDATES` pin come from stage 4. No root-owned managed-settings file exists now (Q24). Stage 4 revisits it.
- *Method:* one wave with the digest before each claim and each seat, and the seeded edits.
- *Wiring proof:* the loop preflight calls the digest check.

**MH14. The audit trail.**

- *Gap:* the Raft log proves the order of entries, not their authors after a snapshot (spec §19.6).
- *Files:* `go/internal/peeraudit/trail.go`, `go/internal/peeraudit/record.go`, `go/internal/cli/peercmd/trail.go`, `go/internal/landinglog/anchor.go`.
- *Red tests:* `TestTrail_ASeededEditBreaksTheChain`, `TestTrail_ARecordHoldsNoSecretValue`, `TestAnchor_ALowerSequenceIsRefused`.
- *Method:* one wave on the single Mac; the anchor entry joins at stage 3 with MH6.
- *Wiring proof:* each seat launch and each refusal writes a record.

**MH15. Gate containment for each OS.**

- *Gap:* a gate runs the code that an agent just wrote, on the host kernel (report 4, line 103).
- *Files:* `go/internal/peerwork/contain_linux.go`, `go/internal/peerwork/contain_darwin.go`, `go/internal/peerwork/caps.go`.
- *What it builds:* the gate column of the table of spec §19.3, for offered jobs.
- *Red tests:* `TestContain_AGateHasNoNetwork`, `TestContain_AMemoryCapStopsTheTreeAndReportsTheCap`, `TestContain_TheRaceFloorFitsItsCap`.
- *Method:* the floor runs with and without each containment on the same tree, to measure the overhead before the choice (Q23).
- *Wiring proof:* each offered gate on a peer runs inside the containment at `enforce`.

**MH16. The task board at one voter.**

- *Gap:* the log holds no task, no scope, no pinned gate and no "cannot complete" (spec §18).
- *Files:* `go/internal/landinglog/tasks.go`, `go/internal/peerwork/progress.go`, `go/internal/cli/peercmd/board.go`, `go/internal/inputindex/card.go`, `schemas/handoff/build-report.schema.json`, `go/internal/policy/stage_keys.go`.
- *Red tests:* `TestTasks_ACreateWithACycleIsRefused`, `TestTasks_AClaimBeforeItsDependencyLandsIsRefused`, `TestTasks_ACannotCompleteOutcomeYieldsToTriage`, `TestTasks_AnEnqueueWithoutAPassingVerdictIsRefused`, `TestCard_HoldsNoFreeTextOfAnotherAgent`, `TestCard_ASpecThatFailsItsHashIsRefused`, `TestBoard_TheViewIsTheSameFoldOnEachRun`, `TestApply_EachRoleMatrixRowRefusesAnotherRole`, `TestTasks_AHostEnqueuesTheCandidateOfAWorkerAndLandsIt`, `TestTasks_AWorkerAcquireIsRefused`, `TestTasks_AnEnqueueWithoutTheCandidateSignatureOfTheClaimOwnerIsRefused`, `TestAmend_AStaleOwnerSequenceIsRefused`, `TestTasks_ALandOfAnotherTreeUnderAValidTicketIsRefused`, `TestTasks_ARequiredSetRecordForAnotherCandidateIsRefused`, `TestTasks_ALandWithoutTheTestChangeRecordIsRefused`.
- *Method:* one wave at one voter, on local lanes. The wave records the measures of report 3, line 177.
- *Wiring proof:* the pool creates and claims each local lane task through the log at `enforce`.

**MH17. Separate OS users.**

- *Gap:* the seats, the keys and the owner share one OS user (report 4, line 91).
- *Files:* `go/internal/bridge/launch.go`, `go/internal/bridge/launch_llm.go`, `go/internal/peerset/osuser.go`.
- *What it builds:* the binary runs as its own user and owns the peer key folder; each seat runs as a dedicated non-admin user. On a BOTH machine, the host signer and the seats run as different users.
- *Red tests:* `TestLaunch_ASeatRunsAsTheSeatUser`, `TestOSUser_TheSeatUserCannotReadTheKeyFolder`.
- *Operator steps (Q15):* create the users and set the folder modes on each machine.
- *Method:* one wave of lanes as the seat user on the Mac mini.
- *Wiring proof:* `bridge.LaunchLLM` starts each seat as the seat user at `enforce`.

## 7. Order

Two rules order the work. The stages of section 7.1 gate each capability behind its controls. The order of section 7.2 times each build against the host-lock and ship-window plans. A slice starts only when both allow it.

### 7.1 The stages

The stages come from report 4 (lines 175-182). Each stage ends with a deterministic exit check, never the report of an LLM. No stage proceeds while the revocation runbook is not rehearsed (spec §19.8).

| Stage | Slices and operator steps | Capability that it unlocks | Exit check |
|---|---|---|---|
| 0. Harden the single Mac (now) | MH12, MH13, MH9 on the single Mac, MH14, MH1; operator steps of Q24 | none new | the canary fails to read `~/.ssh` and to reach a host off the allowlist. The digest over the files that exist matches the manifest, and so do the env pin and the fail-closed `claude --version` check. No managed-settings lock is expected before stage 4 (Q24) |
| 1. Admit machines, give them no work | MH2, MH3; Tailnet Lock with two signing nodes, peer-pair grants, no Tailscale SSH or `serve` (Q13, Q14) | git mirroring, membership, read-only status | the runbook revokes a test peer at each layer; an unenrolled device cannot reach the peer RPC |
| 2. Contained CPU work | MH15, MH4, then MH5; the rebuild compare of MH13 on each peer | repeatable gates and builds on peers | the per-job canary passes; the rebuild hashes match; the spot checks agree |
| 3. The agreed log and the board | MH6, MH7, MH16, the anchor of MH14, then MH8 | the window and the task entries through the log; later, the loss of one voter | a WORKER-signed HOST entry and a stale `land` are refused on each replica |
| 4. Remote LLM seats | MH17, MH9 on each peer, MH10; Q1 answered | run-once tasks claimed by remote workers | the canary, the digest and the versions match before each claim |
| 5. The peer build cache (optional, last) | MH11 | cache hits across peers within one platform class | the spot checks on cached builds agree |

### 7.2 The order against the other plans

The host-lock plan and the ship-window plan change the same resources: the verification lock, the floor of `cmd/evolve`, and the ship window. This order keeps one timed change in each measured wave, and it gives each file one owner at a time.

1. **Now, in parallel with any wave:** MH1, one of the stage 0 slices (Q4, answered 2026-12-04). MH2 follows at stage 1. Each has a verb as its caller and changes no timed path. MH1 leaves the key digest as it is (D10).
2. **Waves 199 to 201:** H and G land at the 199 boundary. P0 lands at 200. B1 lands at 201 if needed. This plan adds nothing there. The order is in section 7 of `docs/plans/host-verification-lock-at-10-lanes-2026-12.md`.
3. **After MH2:** MH3, then MH4 on the first Linux box. MH4 is records only, so it can run in any wave. It needs the answer to Q6.
4. **After the W0 and W2 records of the ship-window plan:** MH6. Its shadow adds records only, so it is not a timed change.
5. **After P0 and B1 (if it lands) are measured:** MH5 at `shadow`, then at `enforce`. Its wave has no A1 move (Q5).
6. **After W4 of the ship-window plan holds at enforce for one wave:** MH7 in its own measured wave.
7. **After MH7 holds for one wave, and the voter hardware exists (Q2):** MH8.
8. **Stage 0, then after MH3:** MH9. Its single-host part needs no peer code and starts at stage 0. Its per-peer part, the peer key and port denies, follows MH3. It changes protected sandbox files, so the console builds it.
9. **After MH7, MH9 and an answer to Q1:** MH10.
10. **Last, after MH5 and a Go 1.24 toolchain on each peer:** MH11.
11. **Stage 0, now:** MH12, MH13 and MH14. MH12 changes how host seats run, so it takes its own measured wave.
12. **After MH6 at `shadow`:** MH16, at one voter on local lanes. MH10 then builds on it.
13. **Before MH10:** MH17. Its wave of lanes as the seat user is a timed change of its own.

The reasons:

- The host-lock lever comes before MH5, because MH5 changes the floor hold that the lever measures.
- A1 moves one `cmd/evolve` group at each boundary from wave 201 (host-lock D5). Each move changes the metric of MH5, so MH5 enforces at a boundary with no A1 move, or after A1 ends.
- MH7 waits for W4, because both change the land step. W4 owns `go/internal/shipwindow/shipwindow.go` and the land step first.
- MH9 does not wait for Q1, because the preflight also guards each local seat against a CLI update.

```mermaid
flowchart LR
  subgraph now[Now: verbs with no timed path]
    MH1 --> MH2
  end
  subgraph hostlock[Host-lock plan]
    H[H, G: wave 199] --> P0[P0: wave 200] --> B1[B1: wave 201, if needed] --> A1[A1: one group per boundary]
  end
  subgraph ship[Ship-window plan]
    W0[W0, W2 records] --> W4[W4 enforce]
  end
  MH2 --> MH3 --> MH4
  MH3 --> MH9
  MH2 --> MH6
  W0 --> MH6
  B1 --> MH5
  MH3 --> MH5
  MH6 --> MH7
  W4 --> MH7
  MH7 --> MH8
  MH7 --> MH10
  MH9 --> MH10
  MH5 --> MH11
  MH12 --> MH9
  MH13 --> MH9
  MH6 --> MH16 --> MH10
  MH17 --> MH10
  MH15 --> MH5
```

The edge `B1 --> MH5` applies when B1 lands. If B1 does not land, the edge is `P0 --> MH5`.

## 8. Verification

### 8.1 Before and after

The "after" column names the bar in section 6.1. It does not repeat the number.

| Measure | Before (source) | After | Slice |
|---|---|---|---|
| X | 1.766 and 2.079 in wave 198 (PF5) | not below the last wave, at each enforce | MH5, MH7, MH8, MH10 |
| The window cap on X | 1.69 in wave 196 (PF4) | no change from this plan | none |
| The floor hold with `./cmd/evolve` | the wave 200 value in one load band | the bar of MH5 | MH5 |
| The lock wait share | 18.9% to 43.2% in wave 198 (host-lock F29) | lower than the wave 200 value, reported beside the MH5 bar | MH5 |
| Linux verdicts of main | none | the bar of MH4 | MH4 |
| Machines whose loss stops landings | 1 of 1 | the drill of MH8 | MH8 |
| The p99 of one log commit | none | the bar of MH6 | MH6 |
| Duplicate run-once work | 0 on one host | the bar of MH10 | MH10 |

### 8.2 How each slice is judged

- Each enforce wave reports the layer that the slice moved, the delta, the sample count and the baseline (operating-policy M7).
- MH7 uses switchback blocks of 2 to 4 hours, as the ship-window plan does (its D11).
- A slice with too few samples gives "no result", not a pass. The operator then chooses one more wave or the rollback.
- Each new signal has a test that reads its whole text with equality ([operating-policy](../operations/operating-policy.md) §1.7).

### 8.3 What the tests cannot prove

- The property tests of MH6 use an in-memory transport. They do not prove the behavior of a real tailnet or a real sleep. The drills of MH3 and MH8 cover those.
- No source measures decentralized placement at 2 to 10 machines with long tasks (research §11). The first multi-peer waves give the first numbers.
- A spot check runs after the landing. It finds a false record late, and the main-red path then stops the loop.
- The agreement rate of MH4 compares verdicts, not behavior. A test that passes on both systems for different reasons stays hidden.

## 9. Risks

| Risk | Control |
|---|---|
| Raft code paths are new to the project, and an error can fork main. | MH6 property tests over 10,000 fault schedules; MH6 shadow; MH7 switchback; MH8 drill; the rollback to `shadow`. |
| The new modules grow `go/go.mod` from two modules, and one can need a newer `go` directive. | MH3 and MH6 report the count and the minimum Go version first (D8). Q9 and Q11 let the operator stop. |
| A sleeping non-voter holds a window or a claim. | Its `renew` stops, and the leader expires the hold after the TTL. A late `land` fails the token check. The spec lets a non-voter hold the window (section 3 table), so both halves stay. The MacBook holds no claim from MH5 (Q3). |
| A compromised peer signs false records, or forges the trust state. | Probation, spot checks and the required set; the owner signature on each `trust` entry (spec section 9). |
| A peer port is reachable from a seat today (PF11). | Mutual TLS with keys that the sandbox denies, before any remote seat runs (MH3, MH9). |
| Policy copies drift between peers, because the policy file is not tracked. | The policy digest in the tags. A peer with another digest gets no offer and no claim. |
| A CLI update stops the seats of each peer. | The pinned version, the managed range and the canary of MH9. |
| MH5 and A1 change the same metric. | MH5 enforces at a boundary with no A1 move (section 7, Q5). |
| MH7 and W4 change the same land step. | MH7 waits for W4 at enforce (D7). |
| The operator buys hardware, and the measured gain is small. | MH4 and MH5 run first on the hardware that exists. Each slice reports its delta before the next purchase. |
| The terms forbid seats on several machines. | MH10 waits for Q1. The CPU slices do not depend on it. |
| Host seats that leave bypass mode stop on a prompt or change their behavior. | MH12 takes its own measured wave, with X as a guard, and its rules start at `shadow`. |
| A separate seat user loses the Keychain login of the owner. | MH17 hands each seat its own token through the binary, hidden from subprocesses (report 4, line 111). Its wave measures the effect. |
| A containment adds too much time to each gate. | MH15 measures the overhead on one tree before the choice (Q23). |

## 10. Open questions

1. **Q1. The Anthropic terms and billing.** Is it allowed to drive Claude seats from a pipeline on several machines (PF18, secondary evidence)? OWNER CONFIRM with Anthropic (report 4, line 61). Do unattended `claude -p` or scripted TUI seats count as "ordinary, individual usage", and can `claude -p` spend the monthly API credit? *Blocks:* MH10 and each LLM lane on a second host.
2. **Q2. The voter hardware.** Three always-on machines, or two machines and a small always-on box as the third voter? *Blocks:* MH8.
3. **Q3. The MacBook.** Is the MacBook a CPU-only peer that takes repeatable work and no claims? *Affects:* MH5 capacity and MH10.

   *Answered 2026-12-04:* yes. From MH5, the MacBook is a CPU-only peer that never claims tasks. Source: answer A4, auto-approved at 17:08Z after the 5-minute rule, with no reply.

   *Open design point:* the design lands at MH5: a per-peer capability that turns claims off, so the peer offers repeatable work only. Until MH5, decision 14 holds for every non-voter. Before MH5, the MacBook joins for membership only (MH3), and it gets no offers and no claims.
4. **Q4. The first slice scope.** The recommendation is MH1 and MH2, then MH3 and MH4. The alternative starts with MH5, which needs a second Mac.

   *Answered 2026-12-04:* the first slices are stage 0, single-Mac hardening: MH12, MH13, MH9, MH14, MH1. This replaces the MH1-and-MH2-first recommendation. Source: answer A5, auto-approved at 17:08Z after the 5-minute rule, with no reply.
5. **Q5. The order against the host-lock work.** The round-3 recommendation was C first, in wave 200. MH5 then enforces at a boundary with no A1 move, and MH7 follows W4.

   *Answered 2026-12-04:* multi-host work does not move ahead of the host-lock work. Source: answer H9, applied under the 8-hour approval of the recommended options at 17:12Z.

   *Update of 2026-12-05:* the wave-199 data refuted the premise of C: a holder used about 1.5 CPUs of its 5-CPU share. So round 4 of the host-lock plan removed C from the order. It puts P0 at the wave 200 boundary (`cmd/evolve` leaves `fleet.orchestrator.file_cells`). It puts B1 (lock by scope) at the wave 201 boundary, if the wave-200 light wait needs it. The recommendation above reads "the host-lock lever first", not "C first".
6. **Q6. Owned hardware and the spend decision.** Does a machine that the operator already owns count as "new spend" under the decision of 2026-11-30 (PF17)?
7. **Q7. The protected edits.** Does the operator approve the protected files of section 6.1, slice by slice? MH1 adds the field `Key.Class` to the protected `testkey`.

   *Answered 2026-12-04:* yes. The protected-file list of each slice is approved now. Each build shows its exact diff and stops at any file outside its list. Source: answer H2, applied under the 8-hour approval at 17:12Z.
8. **Q8. Linux authority for portable packages.** After MH4, can a linux row replace a darwin row for a package outside the darwin set?
9. **Q9. The outside dependencies.** Does the operator accept hashicorp/raft, raft-boltdb and memberlist in a module that has two dependencies today?
10. **Q10. The owner key.** The owner key is an Ed25519 key in PKCS#8 form, made by `evolve peer trust keygen` or converted from `ssh-keygen`. Where does it live offline? It also signs each `amend` and each task on the protected prefixes, so each triage step needs it. Does the operator accept that cost, or grant a narrower operator key for reprioritize and resolve?

    *Answered 2026-12-04:* the owner key lives offline on a FIDO key. A narrower operator key signs everyday triage (reprioritize, resolve). Only the operator creates keys. Source: answer H10, applied under the 8-hour approval at 17:12Z.

    *Open design points:* the design lands at MH16: `amend` split by action, the operator public key in the trust ref. Until then `amend` stays owner-only. The design lands at MH2 for the FIDO verify path: an `ed25519-sk` signature is not plain Ed25519, and decision 23 verifies raw Ed25519. MH2 decides between a raw-Ed25519 FIDO2 token and a signing proxy. Decision 23 stays until MH2 decides.
11. **Q11. The `go` directive.** If a new module needs a `go` directive above 1.23, does the operator approve that raise as its own change?
12. **Q12. The required set.** Which registry gate ids, for which platforms, must each `land` carry? A second platform needs a second peer for each landing (spec §13). Which registry gate is each of the writers `ship` and `build-floor`, or does each need a new entry?
13. **Q13. Tailnet Lock.** Does the operator turn on Tailnet Lock? The signing nodes are the Mac mini and one Linux host, and the ten disablement secrets stay offline. *Blocks:* stage 1.
14. **Q14. The SSH CA.** Does the CA key live on a FIDO key (`ed25519-sk`) or on an offline machine? What lifetime do the certificates get? *Blocks:* MH2 at stage 1.
15. **Q15. Separate OS users.** Does each machine run the binary as its own user, with the keys? Do the seats run as a dedicated non-admin user? *Blocks:* MH17 and stage 4.
16. **Q16. Seats out of bypass mode.** Do host seats move to `dontAsk` or auto mode with the strict sandbox, with bypass only in a disposable VM? *Blocks:* MH12.

    *Answered 2026-12-04:* adopt the staged design of the seat-permission plan. Claude seats leave bypass one class at a time, each after a trial run. agy stays in bypass inside the OS sandbox. Source: answer H1, applied under the 8-hour approval at 17:12Z.
17. **Q17. The API-key split.** Do unattended seats run on API keys in a dedicated Console organization, funded by the capped monthly credit? *Affects:* stage 4.
18. **Q18. The agy terms.** OWNER CONFIRM with Google that the `evolve` launch of `agy` matches §6 of its terms (report 4, line 61).
19. **Q19. A second account.** OWNER CONFIRM with each vendor before a second personal account adds quota.
20. **Q20. Code under NDA.** OWNER CONFIRM which tier a repository with code under NDA needs.
21. **Q21. The release key.** Does the owner key sign the release manifest under its own prefix, or does a separate key sign it?

    *Answered 2026-12-04:* a separate release key signs the release manifest, one key per purpose. Source: answer H11, applied under the 8-hour approval at 17:12Z.

    *Open design point:* the design lands at MH13: where the trust ref pins the release key.
22. **Q22. The task caps.** What start values do the open-task cap of each HOST and the list of allowed task kinds get?
23. **Q23. The gate containment.** Which containment runs the gates: gVisor or Firecracker on Linux, Lima or `container` on the Mac? MH15 measures the overhead first.
24. **Q24. Host steps that need root.** Does the operator set the home and dotfile modes, install the root-owned managed settings, and turn off the model-improvement setting?

    *Answered 2026-12-04:* the operator does the root steps (the home and dotfile modes; the model-improvement setting off). There is no root-owned managed-settings file now. Revisit this at stage 4, when seats run as their own OS user. Source: answers H12 and H6, applied under the 8-hour approval at 17:12Z.

All other questions stay open. Q1, Q18, Q19 and Q20 are OWNER CONFIRM.

## 11. Review findings and their fixes

| Round 1 finding | Fix in round 2 |
|---|---|
| Architecture CRITICAL 1: the goals and the landing state had several homes, and the goal bars already differed. | The plan owns the goals and the bars (section 3, section 6.1). Spec §1 links here. Spec §4.2 is the one definition of the state. ADR decision 8 links it, and the voters stay in Raft configuration. |
| Architecture CRITICAL 2: the platform class had two homes. | `testkey.Key.Class` and `testkey.ClassOf` are the one home (D10, spec §8.1). The record has no `platform` field. |
| Architecture HIGH 3: any peer can rewrite the trust state of round 1. | Each `trust` entry carries an owner signature. The apply step checks it under the key that `genesis` pins (spec §9). Round 3 changed its form to raw Ed25519. |
| Architecture HIGH 4: MH6 had no caller. | The library lands with its first production caller, the shadow of the ship path (D6, MH6). |
| Architecture HIGH 5: the window liveness rule had no counterpart in the log. | `Head(queue, isLive)`, the `renew` and `dequeue` entries, and the timers of spec §4.9. |
| Code MAJOR 1, architecture MEDIUM 6: the one-voter form refused each `land`. | The copy rule depends on the voter count (spec §4.7). |
| Code MAJOR 2, docs MEDIUM: the dedupe window. | Spec §4.6 states why check 2 refuses a replay outside the window. MH6 has the property test. |
| Code MAJOR 3: leader-only entries had no proof in the apply step. | The `renew` index in `expire`. Round 3 replaced the leader stamp of the origin with proposer signatures and `term_start`. |
| Docs HIGH: a `land` had no required set of records. | Spec §4.5 defines the required set, from the gate registry, owner-signed. Check 5 of `land` refuses a missing row. Q12 asks for the start set. |
| Architecture MEDIUM 7: the projection input was not specified. | Spec §4.8 maps the entry fields onto `Integration` and `PushRequest`. |
| Architecture MEDIUM 8, docs MEDIUM: the `go` directive. | D8, D9 and Q11. MH11 needs a toolchain, not a directive change. |
| Docs MEDIUM: the F ids of the plan clashed with the research ids. | The plan facts carry PF ids. |
| Docs MEDIUM: the step from one voter to three passes two. | Spec §3 gives the promotion order. The MH8 drill measures the two-voter step. |
| Code MINOR: `verifylock.Claim` has no class field. | `Claim.Source` is `peer` (spec §6.5). |
| Code MINOR: the protected columns. | Section 6.1 lists the protected files of each diff, checked against the manifest. `native.go` is protected (`go/internal/guards/integrity_surface.go:174`). |
| Architecture LOW, docs LOW: the order of the research refinements. | R1 to R10 are in order. |

| Round 2 finding | Fix in round 3 |
|---|---|
| Architecture HIGH 1: the required rows and the verdict gate ids used two vocabularies. | One vocabulary, the registry gate ids. `gateregistry.GateID` is the one mapping function (D12, spec §4.5). MH7 moves the two other writer ids. PF21 states the gap. |
| Architecture HIGH 2: spec §12 and §13 claimed a control that no check held. | Proposer signatures and the class of each key pinned in the trust list (spec §4.3, §4.5). Spec §13 is now the one statement of what a compromised leader or peer can and cannot do. §12 and §17 link it. |
| Code MAJOR 1: the leader alone attested the origin. | The proposer signature proves the origin. The stamp holds only the term. Timer entries need the signature of the leader that `term_start` names. |
| Code MAJOR 2: an SSHSIG parser in the apply step. | Raw Ed25519 with `crypto/ed25519.Verify`, in one package `go/internal/peersig/` (D13). MH2 has the cross-test of the owner tool and the apply step. |
| Code MAJOR 3: the Raft term was an unverified premise. | Assumption A-1 in spec §4.3, with its fallback. The first acceptance test of MH6 proves it. |
| Architecture MEDIUM: the bar of the fault schedules in two homes; the parent premise of the replay proof. | Spec §16 links the MH6 bar. Spec §4.6 states the premise and adds check 6 of `land`. |
| Code MINOR: the projection omitted `Fleet`, `Site` and `RepairAttempted`. | Spec §4.8 maps them. |
| Architecture LOW, code MINOR: section links of two package notes; research P3.9. | The notes cite spec §4.8 and §4.9. P3.9 notes the refinement R1. |
