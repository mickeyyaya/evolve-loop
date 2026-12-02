# Wave-level concurrency: scoped leases in place of the wave barrier (research, 2026-11)

> The source report and its research notes, verbatim: [sources/2026-11-27-wave-level-concurrency-in-harnesses/](sources/2026-11-27-wave-level-concurrency-in-harnesses/). The plan that uses this research: [oss-harness-architectures-2026-11](../plans/oss-harness-architectures-2026-11.md), which names the six changes of section 8 WC1 to WC6. The design: [harness-edge-contracts](../architecture/harness-edge-contracts.md). The decision record: [ADR-0170](../architecture/adr/0170-the-loop-keeps-the-llm-at-the-leaves-and-hardens-its-host-resume-fleet-and-self-edit-edges.md).
>
> This dossier is the level above [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md). That dossier covers lane concurrency inside one wave: the id-family rule, the flip of the train stage to `enforce` and the tuning of the cap. This dossier covers concurrency between waves, and between lanes and maintenance. It does not decide. The plan decides.

Date: 2026-11-27 (the source report). Written: 2026-12-02. Method: the source report read four research notes (agent harnesses, concurrency patterns, merge queues and workflow engines), each from live web searches and page reads. It re-read the code of `go/` at base `origin/main` `3e48919e4` on 2026-11-27. This dossier re-checked the cited lines of `runlease.go`, `repin.go`, `cmd_wave_next.go`, `admission.go` and `cap.go` with `git show 3e48919e4:<path>` on 2026-12-02.

Each claim has a label. *Measured* means that a source or our code reported it. *Inference* means our own reasoning. *Search summary* means a fact seen only in a search summary, not on the primary page.

## Request

The operator asked on 2026-11-27: "Show me the plan to support concurrency on both cycles in the loop and between waves." The request is recorded in [oss-harness-architectures-2026-11](oss-harness-architectures-2026-11.md) section 1.

## Terms used throughout

- **Run lease:** the file that each run writes, with three fields: `run_id`, `owner_pid` and `heartbeat_at`.
- **Wave barrier:** the rule that a verb waits until no run is live anywhere.
- **Load ceiling:** a limit on the count of runs at one time, for example 5 slots.
- **Correctness lock:** a lock that keeps two writers off one shared resource.
- **Upgrade gate:** a rule that keeps a new pipeline binary away from a run that started on the old one.
- **Fencing token:** a number that grows with each grant of a lock. A resource refuses a write that carries an older number.
- **Footprint:** the predicted edit set (packages and files written), reach set (the closure that the item reads) and hub flag of an item.
- **Speculation depth:** the count of batches that the train tests ahead of the batch at the head.
- **Tenant:** one wave as a set of items with a weight and a budget, inside one continuous driver.

## Table of contents

1. [The answer first](#1-the-answer-first)
2. [Local evidence](#2-local-evidence)
3. [Outside survey: coding harnesses](#3-outside-survey-coding-harnesses)
4. [Outside survey: merge queues](#4-outside-survey-merge-queues)
5. [Outside survey: engines, controllers and locks](#5-outside-survey-engines-controllers-and-locks)
6. [Comparison table](#6-comparison-table)
7. [Gaps of evolve-loop](#7-gaps-of-evolve-loop)
8. [Refinements to adopt: six ranked changes](#8-refinements-to-adopt-six-ranked-changes)
9. [Adopt or reject](#9-adopt-or-reject)
10. [Measured, inferred and not found](#10-measured-inferred-and-not-found)

## 1. The answer first

No surveyed harness, merge queue, CI system or workflow engine stops all work for maintenance or for its own upgrade. Evolve-loop does. Its run lease answers one question: "is any run live anywhere?" That answer gates about 20 maintenance verbs, a second wave and a second loop.

So the wave boundary acts as one global lock that a run holds for a long time. The other systems split that lock into three mechanisms. A coarse slot ceiling bounds load. Named locks for each resource protect correctness. Versioned workers protect upgrades. Merge queues add a fourth idea: main moves one tested prefix at a time while new work starts.

*Implication (inference):* wave-level concurrency comes mostly from a narrower scope for each lock. It does not come from a second controller or from optimistic admission. Optimistic admission is a bad bet when one abort discards 50 to 90 LLM minutes. Section 8 ranks six changes in the order of their dependencies.

## 2. Local evidence

All lines in this section are at base `3e48919e4`, under `go/`.

**F2.1** The run lease is one file for each run, with three fields: `run_id`, `owner_pid` and `heartbeat_at` (`internal/runlease/runlease.go:38-42`). Its TTL is 10 minutes (`runlease.go:36`). `LiveRuns` scans every run folder and returns every live owner (`runlease.go:127-144`). *Measured: code.*

*Implication:* each caller treats "the list is not empty" as a refusal. The lease holds no resource name, no mode and no generation number.

**F2.2** A grep finds 25 non-test call sites of the live-run check. These call sites refuse:

| Verb | Call site |
|---|---|
| sync-main | `cmd_syncmain.go:185` |
| rebuild | `cmd_rebuild.go:84` |
| cli update | `cmd_cli.go:57` |
| gc | `cmd_gc.go:97` |
| boundary writes | `boundary_write.go:17` |
| cycle resume | `cmd_cycle_resume.go:65` |
| boundary log | `cmd_boundary_log.go:44` |
| gh writes | `cmdutil/gh.go:52` |
| wave next | `cmd_wave_next.go:223-226` |
| loop detach | `cmd_loop_detach.go:56-60` |

Other call sites only read the status (`cmd_wave_status.go:108`, `cmd_signals_tail.go:277`). *Measured: code.*

*Implication:* a caller can ask only "is anyone running?". The only safe answer for a writer is to wait until the whole wave ends.

**F2.3** `RepinShipSHA` writes one pinned running SHA into one state file (`internal/phaseintegrity/repin.go:20`). A rebuild under live lanes changes the integrity pin that the lanes verify against. *Measured: code.*

*Implication:* the refusal at `cmd_rebuild.go:84` is correct for the design of today. The design itself is the gap (inference).

**F2.4** A footprint separates an edit set from a reach set, and it has a hub flag (`internal/admission/admission.go:60-67`). Pessimistic mode refuses when edits meet edits, or edits meet reach. Optimistic mode refuses only on a shared edit (`admission.go:102-113`, `157-163`). *Measured: code.*

*Implication:* admission is a coarse form of the declared read and write sets of Calvin (P5.13). Admission is closer to current practice than the barrier is.

**F2.5** Admission differs from Calvin in three ways. The footprint comes from the item text (`namedPaths`, `admission.go:282`), and no check compares it with the real diff. A refused item gets no place in an order, only a later re-scan (`admission.go:76-99` returns `waiting` with no reservation). The id-family cell (`admission.go:161-163`, `305-311`) holds siblings whose files are disjoint. *Measured: code.*

*Implication:* the footprint can be wrong, a refused item can wait without end, and the family rule refuses pairs that do not conflict.

**F2.6** The train cap is fixed at 4 (`internal/integration/cap.go:5-7`). The train is in shadow, so lanes self-land. *Measured: code.*

**F2.7** The baselines below are measured by our own tooling. Most come from [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md).

| Baseline | Value | Source |
|---|---|---|
| Main moves | about 35 a day | that dossier, F4.7 and F4.8 |
| Red runs on main | 11 in 100 | that dossier, F4.7 and F4.8 |
| Ship recoveries | 46 in 29 of 53 cycles | that dossier, F4.9 |
| `family_held` underfill events | 75 of 176, in 13 days | that dossier, F4.5 |
| `family_held` plus `admission_refused` events | 79 of 176, in 13 days | that dossier, F4.5 |
| Width of wave 191 | 0.20 (1 lane of 5) | operator-verified fact |
| Shadow eject rate | 3% | that dossier |

**F2.8** Wave records form one numbered sequence, and a second wave number gets the refusal code `number_taken` (operator-verified fact). Status, latency and health read "the current wave". Code merges and inbox publishes happen only at a boundary, by operator policy and ADR-0148 decision 6 (that dossier, F4.12).

*Implication:* a second wave cannot run beside the first, and each reader of the wave state assumes one wave.

## 3. Outside survey: coding harnesses

Coding harnesses share one shape. They isolate each task at write time and resolve conflicts at merge time.

**P3.1** Claude Code gives each session or subagent its own worktree, and it runs worktree garbage collection while agents are live. Each live agent worktree holds a `git worktree lock`. A periodic sweep skips locked or dirty worktrees, and releases locks whose owner process has exited. *Measured: documented behavior.* [Claude Code worktrees](https://code.claude.com/docs/en/worktrees)

**P3.2** Claude agent teams claim tasks with file locks. Each teammate takes the next unblocked task when it finishes one, so no batch barrier exists. One session has one team, with a fixed lead. "Each teammate owns a different set of files" is guidance only. [Agent teams docs](https://code.claude.com/docs/en/agent-teams)

**P3.3** CAID, built on OpenHands, gives each engineer agent its own worktree. The manager runs `git merge` on each finished branch and then dispatches the next ready subtask. [OpenHands blog](https://openhands.dev/blog/asynchronous-software-engineering-agents)

**P3.4** Devin runs one child VM for each subtask under a coordinator. The coordinator "resolves conflicts" at hand-off through git branches. `parallel()` waits for all children, and `pipeline()` has "no barrier between stages". The coordinator fact rests on a search summary. [Devin dynamic workflows](https://docs.devin.ai/work-with-devin/dynamic-workflows.md)

**P3.5** Cursor gives the most cited warning. With lock-based coordination, "Twenty agents would slow down to the effective throughput of two or three, with most time spent waiting". *Measured: vendor-reported, not an experiment.* [Cursor blog](https://cursor.com/blog/scaling-agents)

**P3.6** Cursor now runs hundreds of workers that push to one branch, and the workers resolve their own conflicts. Cursor removed an integrator role. A periodic judge at the end of a cycle checks for drift. The optimistic design was "simpler and more robust", yet "No agent took responsibility for hard problems". [Cursor blog](https://cursor.com/blog/scaling-agents)

**P3.7** Factory Missions runs serial feature workers and parallel validators. Validators run after each milestone, so each milestone is a validation barrier. [Factory](https://factory.com/news/missions-architecture)

*Implication:* the wave barrier of evolve-loop is the coarse lock that P3.5 warns against. P3.1 shows maintenance beside live agents under a lock for each worktree.

## 4. Outside survey: merge queues

**P4.1** GitHub, GitLab, Mergify, Aviator and Zuul test change N as "main, every change ahead of N, and N". They run up to K such builds in parallel. They move main by fast-forward only to a prefix that passed. [GitHub merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue), [GitLab merge trains](https://docs.gitlab.com/ci/pipelines/merge_trains/), [Zuul gating](https://zuul-ci.org/docs/zuul/latest/gating.html)

| Queue | Parallel builds | Conflict detection | Global stop | Upgrade of its own config |
|---|---|---|---|---|
| GitHub | 1 to 100 `merge_group` builds | Textual conflict at group creation; required checks | No. "Jump to front" rebuilds all groups. | Inference: workflows load from the merge-group SHA, so a workflow change tests itself. |
| GitLab | 20 by default | Cumulative pipelines A, A+B, A+B+C | No. "Merge immediately" restarts the train. | A pipeline binds to its merged result. A stale pipeline cannot be retried. |
| Mergify and Aviator | A speculative batch PR or draft PR | Scopes from path globs or build-graph targets. Disjoint scopes run in independent queues. | No. A manual "reset queue" exists. | Not documented. |
| Zuul | A window that starts at 20 (AIMD) | Speculative stacking; separate shared queues for each project group | No | A config change in an untrusted project tests itself. A config-project change takes effect at merge. |

Sources: [Mergify queue modes](https://docs.mergify.com/merge-queue/queue-modes), [Aviator affected targets](https://docs.aviator.co/mergequeue/concepts/affected-targets), [Zuul project config](https://zuul-ci.org/docs/zuul/latest/project-config.html).

**P4.2** The only global resets in these systems are human overrides: jump-the-queue, merge-immediately or a deploy lock. Their docs call each one expensive.

**P4.3** The deploy lock of Shopify stops merges, but CI keeps testing the queued work. The queue drains right after the unlock. [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)

**P4.4** Shopify tolerates consecutive failures. At an assumed flake rate of 25%, false ejection fell from 25% to 0.39%. Chromium reruns a failure to see if it "fails without the CL too". These are the documented defences against flaky tests in a train. [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)

**P4.5** Chromium runs experimental builders on a share of CQ builds, and they block nothing. This is the shadow pattern of section 8. [Chromium CQ docs](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)

**P4.6** The window of Zuul grows by one after each merge and halves after each failure. [Zuul gating](https://zuul-ci.org/docs/zuul/latest/gating.html)

**P4.7** Uber SubmitQueue runs speculative builds in a speculation graph. A conflict means shared build targets, with hashes like a Merkle tree. In 2019, a serial queue at 1,000 changes a day with 30-minute builds gave the last change a turnaround of more than 20 days. [Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)

**P4.8** The 2024 rewrite of the Uber queue cut builds for each landed change from 3 to 6 down to about 2. It pruned unlikely speculations. It also gave 53% lower CI resource use and 37% lower P95 wait. *Measured.* [arXiv 2501.03440](https://arxiv.org/html/2501.03440v1)

**P4.9** Mergify has a fallback for a change that matches no partition rule: the change goes into every partition. [Mergify blog](https://articles.mergify.com/announcing-our-monorepo-feature-partition-rules/)

*Implication:* in a merge queue, landing is an event for each batch, not an "all lanes idle" event. Main moves only to a composed tree that passed.

## 5. Outside survey: engines, controllers and locks

**P5.1** Temporal pins each workflow to a Worker Deployment Version. A retired version is **Draining** while pinned runs remain. It becomes **Drained** when the last one closes, and only then is it removed. Current and Ramping versions take new runs. [Temporal Worker Versioning](https://docs.temporal.io/worker-versioning)

**P5.2** Temporal warns that "Rolling deployments are incompatible with Worker Versioning". Its decision guide puts short workflows, which finish before the next deploy, on PINNED with no patching. [Temporal production guide](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning)

**P5.3** A Temporal workflow can move to a new version at Continue-as-New. [Temporal blog](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)

**P5.4** Temporal task queues have fairness keys, "so a key with a large backlog can't crowd out the others". [Temporal fairness](https://docs.temporal.io/develop/task-queue-priority-fairness)

**P5.5** Kubernetes controllers upgrade by a replacement of pods. Leadership moves through a Lease, and the reconcile is level-triggered. So the new leader derives the state again with no drain. Exactly one controller-manager is active at one time. [Kubernetes Leases](https://kubernetes.io/docs/concepts/architecture/leases/)

**P5.6** A Kubernetes controller has a "stingy" work queue for each key and N workers. One reconcile for each key is in flight at one time. [client-go workqueue](https://pkg.go.dev/k8s.io/client-go/util/workqueue)

**P5.7** Coordinated Leader Election picks the oldest version during a version skew. [Kubernetes CLE](https://kubernetes.io/docs/concepts/cluster-administration/coordinated-leader-election/) controller-runtime splits runnables that run only on the leader from runnables that run on every replica. [controller-runtime manager](https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/manager)

**P5.8** Argo, Buildkite, Prefect and Dagster combine a named mutex, semaphore, group or pool with a coarse ceiling. Each lock covers one named resource. Buildkite gates serialize only a critical section. A changed `limit` in Buildkite affects only new jobs. [Argo synchronization](https://argo-workflows.readthedocs.io/en/latest/synchronization/), [Buildkite concurrency](https://buildkite.com/docs/pipelines/configure/workflows/controlling-concurrency), [Prefect limits](https://www.prefect.io/docs/v3/concepts/global-concurrency-limits)

**P5.9** Dagster keeps load and correctness apart. Its docs tell users to apply run-queue limits for total load (`max_concurrent_runs`), and pools "to protect a shared resource… across all runs". Argo has the controller ceiling `parallelism`. [Dagster concurrency](https://dagster.io/docs/guides/operate/managing-concurrency), [Argo parallelism](https://argo-workflows.readthedocs.io/en/latest/parallelism/)

**P5.10** Argo warns of head-of-line blocking when the workflow at the front needs several locks. Argo supports locks across controllers and documents the trap: "Held locks are never taken by another Workflow, even if the controller is inactive". A release then needs manual action. Its queue orders by priority, then by age. [Argo synchronization](https://argo-workflows.readthedocs.io/en/latest/synchronization/)

**P5.11** Prefect has an `ENQUEUE` collision strategy: an item that collides goes into the queue and is not dropped. Prefect also has lease slots. [Prefect deployments](https://docs.prefect.io/v3/concepts/deployments.md)

**P5.12** Bazel holds one lock for each output base. Each concurrent actor uses a separate `--output_base`. [Bazel scripts](https://bazel.build/run/scripts)

**P5.13** Calvin declares the read set and the write set of each transaction before it runs. A reconnaissance pass predicts the sets, and the transaction restarts when the real set differs (OLLP). The first transaction in the global order acquires its locks first. [Morning Paper on Calvin](https://blog.acolyer.org/2019/03/29/calvin-fast-distributed-transactions-for-partitioned-database-systems/)

**P5.14** Gray and others defined intention lock modes, shared and exclusive, at several granularities. [Purdue copy](https://www.cs.purdue.edu/homes/bb/cs542-20Spr/readings/cc/granularity-locks.pdf) SQL Server escalates to a coarser lock at 5,000 locks. [Microsoft guide](https://learn.microsoft.com/en-us/sql/relational-databases/sql-server-transaction-locking-and-row-versioning-guide)

**P5.15** A Chubby sequencer carries "the lock generation number". Where a resource cannot check a token, Chubby uses a lock-delay. It waits a fixed delay before it grants again a lease that expired uncleanly. [Chubby](https://www.usenix.org/legacy/event/osdi06/tech/full_papers/burrows/burrows_html/)

**P5.16** etcd gives a compare-and-swap on `mod_revision`. [etcd API](https://etcd.io/docs/v3.5/learning/api/)

**P5.17** Kleppmann shows that a lease alone cannot stop a paused holder from a stale write. A check of the expiry just before the write does not fix it. A monotonic fencing token that the resource checks does. [Kleppmann](https://martin.kleppmann.com/2016/02/08/how-to-do-distributed-locking.html)

**P5.18** The Go collector routes every pointer write through a "write barrier". Go cut its pauses from 300 to 400 ms to under 1 ms. Each release moved one class of O(heap) work out of the stop-the-world phase. *Measured.* [Go blog: Getting to Go](https://go.dev/blog/ismmkeynote)

**P5.19** Linux RCU switches a pointer atomically with `rcu_assign_pointer`. It frees the old data only after a grace period, when no reader holds it. [Linux RCU](https://www.kernel.org/doc/html/latest/RCU/whatisRCU.html) Epoch reclamation has a straggler problem: one slow reader holds the old epoch. [crossbeam-epoch](https://docs.rs/crossbeam-epoch/)

**P5.20** Online migrations use expand and contract: the new code reads both formats until the old code is gone. [Stripe](https://stripe.com/blog/online-migrations), [gh-ost](https://github.blog/engineering/gh-ost-github-s-online-migration-tool-for-mysql/)

**P5.21** Agrawal, Carey and Livny found that with limited resources, blocking gives the highest throughput. Optimistic methods win only when resources are under-used and restarts are cheap. *Measured: a simulation of 1987.* [Morning Paper summary](https://blog.acolyer.org/2016/01/07/concurrency-control-performance/)

**P5.22** Claim Plane freezes file-level scopes from a planner. Static scope admission raised the pair pass rate from 23.3% to 50.0%, but it serialized 93.3% of the clean cases. Dynamic admission failed closed in 46 of 90 runs, because the declared regions did not cover the real edits. The figures come from 360 runs. *Measured.* [arXiv 2608.00947](https://arxiv.org/abs/2608.00947)

**P5.23** In ParallACT, 58% of contradictory parallel failures are integration failures in which each patch passes alone. An LLM reconciler "recovers only a small part of the gap". *Measured.* [arXiv 2611.00314](https://arxiv.org/html/2611.00314)

**P5.24** A shared CRDT tree reported 5% to 10% semantic conflicts and a lower quality of parallel output. *Search summary.* [CodeCRDT, arXiv 2510.18893](https://arxiv.org/html/2510.18893v1)

**P5.25** 27.67% of 142,652 agent PRs textually conflict with their base. The rate rises from about 10% at 2 lines of churn to about 30% at 25 lines. *Measured.* [AgenticFlict](https://arxiv.org/html/2604.03551v2)

*Implication:* every source that made concurrency safe put a check at the point of write. Examples are a prefix build, a sequencer and a pin for each run. None relied on a global quiet point.

## 6. Comparison table

| System | Concurrency unit | Conflict detection | Global stop? | Upgrade of itself with work in flight |
|---|---|---|---|---|
| Claude Code worktrees and agent teams | One worktree for each session or subagent; teammates take tasks from a list | None before the write; task claims under file locks | No. GC runs while agents are live and skips locked worktrees. | Not documented |
| Cursor planners and workers | Hundreds of workers that push to one branch | Workers resolve their own conflicts | A periodic judge at the end of a cycle, against drift | Not documented |
| Devin managed sessions | One child VM for each subtask under a coordinator | The coordinator resolves conflicts at hand-off | `parallel()` waits for all; `pipeline()` has no barrier | Not documented |
| CAID (OpenHands) | One worktree for each engineer agent | The manager runs `git merge` on each finished branch | No. It merges at each finish. | Not documented |
| Factory Missions | Serial feature workers; parallel validators | Validators after each milestone | A validation barrier for each milestone | Not documented |
| GitHub, GitLab, Mergify, Aviator, Zuul | A speculative build of a prefix | See P4.1 | No. Only human overrides reset. | See P4.1 |
| Uber SubmitQueue | A speculative build in a speculation graph | Shared build targets | No | Not documented |
| Temporal | A workflow run on a task queue with fairness for each key | Not applicable: no shared tree | No | Pinned versions drain. Current and Ramping versions take new runs. |
| Argo, Buildkite, Prefect, Dagster | A named mutex, semaphore, group or pool, and a coarse ceiling | A lock for each named resource | No | Buildkite: a changed `limit` affects only new jobs |
| Kubernetes controllers | A stingy queue for each key, N workers, one leader | One reconcile in flight for each key | No | Pod replacement; Lease handoff; the oldest version leads during skew |
| Bazel | An output base | One lock for each output base | Only for one instance | A separate `--output_base` for each actor |
| **evolve-loop** | A lane in a wave of up to 5 | Package, file, reach and id-family cells, predicted from the item text | **Yes.** About 20 verbs and a second wave wait for zero live runs. | Drain every run, rebuild, pin one global ship SHA again |

*Implication:* evolve-loop is the only system in the table with a global stop for maintenance.

## 7. Gaps of evolve-loop

The one check of F2.1 does three jobs, in the terms of the other systems. It is the load ceiling (P5.9). It is the correctness lock for main, the inbox, worktrees and CLI installs (P5.8). It is the upgrade gate for the pipeline binary (P5.1).

| Id | Gap | Evidence | Outside pattern that closes it |
|---|---|---|---|
| G1 | About 20 maintenance verbs wait for zero live runs anywhere. | F2.2 | A named lock for each shared resource, apart from the load ceiling; GC under worktree locks (P3.1, P5.8) |
| G2 | The lease has no resource, no mode and no generation, so no fence stops a stale holder. | F2.1 | A monotonic fencing token that the resource checks; a Chubby sequencer; an etcd compare-and-swap (P5.15 to P5.17) |
| G3 | Rebuild refuses while any run is live, and pins one global ship SHA again. | F2.3 | Versions side by side, a pin for each run, Draining to Drained; an RCU grace period (P5.1, P5.19) |
| G4 | A second wave is refused (`loop_live`), and so is a second loop. | F2.2 | One leader, a queue for each key and fairness keys for each tenant; enqueue on a collision (P5.4, P5.6, P5.11) |
| G5 | Wave records form one numbered sequence. | F2.8 | Tenants with their own limits under one controller (P5.4, P5.9) |
| G6 | The id-family rule holds siblings with disjoint files in every mode. | F2.5, F2.7 | A conflict means shared build targets; a composed test catches the coupling (P4.1, P4.7) |
| G7 | The footprint comes from text, and no check compares it with the real diff. | F2.5 (`admission.go:189-213`, `282`) | A reconnaissance pass, then a restart when the real set differs; scopes frozen at plan time (P5.13, P5.22) |
| G8 | A conflict means refuse or wait with no place in an order. Across waves, `--only` drops the item. | F2.5, F2.7 | Locks granted in a global order; a queue by priority, then age (P5.10, P5.13) |
| G9 | The train is in shadow, so lanes self-land, and the cap is fixed at 4. | F2.6, F2.7 | Speculative prefix builds; fast-forward to a tested prefix; an AIMD window (P4.1, P4.6) |
| G10 | Code merges and inbox publishes happen only at a boundary. | F2.8 | Merges pause while CI continues; expand and contract for shared state (P4.3, P5.20) |

## 8. Refinements to adopt: six ranked changes

The rank follows the dependencies and the ratio of value to risk. Changes 1 to 3 let maintenance and upgrades run beside live lanes, with no change to lane safety. Changes 4 to 6 then use that freedom to raise the width. Each change runs in shadow first: code computes and logs the new rule beside the old rule, and the old rule still decides (P4.5).

| Rank | Change | Safety kept | Main risk | Success measure |
|---|---|---|---|---|
| R1 | Named leases for each resource | No verb changes a resource that a live run holds. | A verb uses a resource that it does not declare. | Minutes a day that verbs spend refused by `loop_live` |
| R2 | Fencing tokens on main, inbox and ledger writes | A stale holder cannot write. | Every writer must check the token. | Stale writes rejected in fault tests; zero in normal runs |
| R3 | Pinned, versioned binaries with a drain | Each run finishes on the binary that it started on. | State-format skew; a long-paused cycle holds the old version. | Time from a rebuild to the first lane on the new build |
| R4 | Train landing during a wave, speculation depth 2 | Main moves only by fast-forward to a tested prefix. | The CI cost of discarded speculation | Main moves a day, red CI runs, ship recovery rate |
| R5 | Footprint admission that queues | Two live lanes never share an edit cell, unless the train composes them. | Blocks that fail closed from under-declared scopes | Serialization rate on pairs that compose clean |
| R6 | Waves as tenants of one continuous driver | One leader, one writer of main, one lane for each item | Every reader of "the current wave" changes. | Width use (wave 191: 0.20) |

### R1. Named leases for each resource replace "any live run"

- **What changes.** A lease gets a list of held resources, each with a name and a mode, shared or exclusive, after the intention modes of P5.14.
- **Examples.** `worktree/<path>` exclusive; `pipeline-binary/<build>` shared; `cli/<name>` shared while a seat uses that CLI; `main` shared for lanes and exclusive for sync-main; `inbox` shared for readers.
- **Classes of call sites.** Each of the 25 call sites goes into one of three classes, after the controller-runtime split of P5.7. Status reads take no lock. Maintenance of one resource (gc of a worktree, cli update of one CLI, boundary log) takes the lock of that resource only. Global writers (sync-main, inbox publish, gh merges) stay serialized behind one writer lease, which R2 fences. The ceiling of 5 slots stays as a separate pool.
- **Cost and risk.** A verb can depend on a resource that it does not declare. The answer of Mergify (P4.9) applies: an unclassified verb keeps the global check. Argo warns of head-of-line blocking (P5.10), so a verb takes all its locks in one atomic step, or none.
- **Rollout.** In shadow, each call site evaluates both rules and emits a signal when the named-lease rule lets the verb run. Enforce verb by verb. Start with gc, because the sweep of Claude Code beside live agents is the documented precedent (P3.1). Then cli update for a CLI that no seat uses, and boundary log. Sync-main and inbox writes go last, after R2.
- **Measure.** The minutes a day that maintenance verbs wait on `loop_live`, the count of shadow "would have run" signals, and zero incidents traced to concurrent maintenance.

### R2. Fencing tokens on every main, inbox and ledger write

- **What changes.** Each grant of an exclusive lease takes a generation number that only grows (P5.15). Each write to a protected resource carries the generation and the revision that it read. The verb of the resource rejects a write whose generation is older than the newest that it has seen (P5.16).
- **Main.** The non-fast-forward rejection of git already acts as a compare-and-swap on the expected SHA. The change forbids every forced path and records the generation in the landing trailer, so an audit can find a stale writer.
- **Inbox, ledger and boundary state files.** These have no such check, so the writer verb holds a revision counter and checks it on each write.
- **Safety kept.** A holder that pauses past its 10-minute TTL (`runlease.go:36`) and wakes up cannot corrupt state. A lease alone cannot give this guarantee (P5.17).
- **Cost and risk.** Every writer path must go through one verb, the "write barrier" of P5.18. A missed path is a silent hole, so a static guard must deny direct writes. Where a resource cannot check tokens, the Chubby lock-delay is a cheaper stopgap (P5.15).
- **Rollout.** Shadow logs the generation on every write and flags the writes that enforce rejects. Enforce for the inbox and the ledger first, then for the fast-forward of the train.
- **Measure.** In fault-injection tests that pause a holder past its TTL, 100% of stale writes are rejected. In normal operation the count of rejections is zero.

### R3. Pinned, versioned pipeline binaries with a drain

- **What changes.** Each build goes to an immutable path, addressed by its content. One pointer names the Current build, and the pointer switches atomically, like `rcu_assign_pointer` (P5.19).
- **Pin for each run.** Each run records its build in its lease, as a shared `pipeline-binary/<build>` resource of R1, and runs to the end on that build. The integrity pin becomes a value for each run, not the one global SHA that `RepinShipSHA` writes (F2.3).
- **Drain.** A retired build is Draining while any lease names it, and code deletes it only when it is Drained (P5.1). Temporal puts short workflows on PINNED with no patching (P5.2). At 50 to 90 LLM minutes, a cycle is short in those terms (inference).
- **Later step.** A cycle can opt in to the new build at a phase boundary, like Continue-as-New (P5.3). This step comes only after a proof that the state formats are compatible.
- **Safety kept.** No run changes binaries under a phase that it already started. The provenance check on each build stays. A change to the pipeline follows the config-project model of Zuul (P4.1). Code verifies the change before it becomes Current. It takes effect only for new runs.
- **Cost and risk.** Two binaries read and write the same run state, so each state-format change follows expand and contract (P5.20). The straggler problem of P5.19 applies: a paused cycle pins the old build while it stays paused. So a resumed cycle must take the Current build or fail closed. The disk must hold two or more builds.
- **Rollout.** In shadow, record the build in each lease and compute the Drained status, while rebuild still refuses on live runs. Enforce by a rebuild that runs when no lease names the build that it deletes.
- **Measure.** The time from a merged pipeline fix to the first lane that runs it, which the wave length bounds today. The count of runs that saw a build change in the middle of a phase (target zero), and incidents from mixed formats.

### R4. Land through the train during the wave, with shallow prefix speculation

- **What changes.** [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md) makes the flip to `enforce` the precondition, and leaves the flip to the operator. This change adds one speculative step after the flip. While the train tests batch k on main, the driver composes batch k+1 on main plus k and tests it in parallel. When k fails, the driver builds k+1 again without k (P4.1).
- **Depth.** The depth follows the window of Zuul (P4.6), with a floor of 1 and a ceiling of 2 for a pool of 5 lanes.
- **Boundary hold.** A hold works like the deploy lock of Shopify: merges stop, and composed batches keep testing (P4.3).
- **Safety kept.** Main moves only by fast-forward to a prefix whose composed tree passed. This is the common invariant of every surveyed merge queue.
- **Cost and risk.** A failure at the head wastes the speculative build behind it. Uber cut builds for each landed change to about 2 (P4.8), so depth 2 costs at most about 2 builds for each landed batch (inference). Flaky tests multiply that waste, and P4.4 gives the documented defences. A merge inside a wave changes the boundary-only rule of the operator, so the operator decides it.
- **Rollout.** After the flip, run depth 2 in shadow: compose and test k+1, discard the result and compare it with the real outcome of k+1. Enforce depth 2 when the speculative result matches the real result.
- **Measure.** Main moves a day (baseline 35) and red runs on main (baseline 11 in 100). Ship recovery events (baseline 46 in 29 of 53 cycles). Builds for each landed batch, and the batch latency.

### R5. Footprint admission that queues and does not refuse

- **What changes.** Scout freezes the predicted footprint as a declared write set and read set, like Claim Plane (P5.22). At ship, code compares the real changed files with the declared set. On a difference the lane does not abort. It enters admission and the train again with its real set: the OLLP restart of Calvin (P5.13), at the scope of the merge.
- **Order.** Read-read overlap never conflicts, as today. A waiting item ages: after N skipped passes it reserves its cells, so items of a lower rank cannot take them first (P5.10, P5.13).
- **No drop.** An item refused at the wave level goes into the queue and is not dropped (P5.11).
- **Escalation.** A footprint above a size threshold escalates to the hub cell (P5.14).
- **Family rule.** The family rule leaves admission when the train composes and tests siblings, as [merge-train-lane-concurrency-2026-11](merge-train-lane-concurrency-2026-11.md) plans.
- **Safety kept.** Two live lanes never share an edit cell, unless the train composes and tests them together.
- **Cost and risk.** Claim Plane is the warning: static scopes serialized 93.3% of the clean cases, and dynamic scopes failed closed in 46 of 90 runs (P5.22). So no check blocks an undeclared write during the build. Code only detects it at ship. Reservations also lower the width for a short time.
- **Rollout.** In shadow, record the difference between the declared and the real set for every cycle. Also record how often admission kept apart a pair that the shadow compose later found clean. Enforce the OLLP re-entry first and the reservation second.
- **Measure.** The rate of differences, and the serialization rate of clean pairs (compare with 93.3%). The `family_held` and `admission_refused` underfill events (79 of 176 in 13 days).

### R6. One driver serves many waves as tenants of a continuous pool

- **What changes.** When a run is live, `evolve wave next` no longer refuses with `loop_live` (`cmd_wave_next.go:223-226`). It adds a tenant to the running driver: its `--only` set, a weight and a budget.
- **Scheduling.** The driver fills each free slot from all tenants by weighted round-robin, with fairness keys (P5.4). A stingy queue for each key gives one lane for each item (P5.6).
- **State.** A wave number becomes a tenant id, and status, latency and health are read for each tenant. The boundary becomes a completion event for each tenant, plus a periodic checkpoint that does not block lane starts. Cursor also keeps a periodic judge against drift (P3.6).
- **Safety kept.** One leader writes the queue and main (P5.5). Admission still runs across all live lanes of all tenants.
- **Cost and risk.** This is the largest change. Every reader of "the current wave" changes, the `number_taken` sequence becomes a sequence for each tenant, and the operator restates the boundary rules for each tenant. It needs R1 to R4 first. Without them, a second tenant only adds lanes that wait for the same global boundary.
- **Rollout.** In shadow, at each slot-free event the driver logs the tenant item that a continuous scheduler starts, and the resulting width. Enforce first for a second tenant whose items are disjoint from the live tenant, then lift that limit.
- **Measure.** Width use (wave 191: 0.20), the time from enqueue to the first lane, and the idle slot-minutes at boundaries.

## 9. Adopt or reject

| Practice | Decision | Reason |
|---|---|---|
| Named leases for each resource (P3.1, P5.8, P5.9) | Adopt (R1) | One lease does three jobs (F2.1, F2.2). |
| Fencing tokens (P5.15 to P5.17) | Adopt (R2) | A lease alone cannot stop a stale write. |
| Versioned builds with a drain (P5.1, P5.2, P5.19) | Adopt (R3) | A rebuild today pins one global SHA (F2.3). |
| Speculative prefix landing, depth 2 (P4.1, P4.6, P4.8) | Adopt after the train flip (R4) | Main moves today come from self-landing lanes (F2.6). |
| Declared footprint, checked at ship, with a queue (P5.11, P5.13, P5.22) | Adopt (R5) | The footprint comes from text and no check compares it (F2.5). |
| Tenants of one driver (P5.4, P5.5, P5.6) | Adopt last (R6) | It needs R1 to R4. |
| Two independent loop drivers | Reject | No vendor documents two orchestrators on one task queue (P3.2, P5.5, P5.10). Two drivers give two writers of main and the inbox, and two admission views. |
| Pure optimistic admission | Reject | Blocking wins when restarts are expensive (P5.21). An abort discards 50 to 90 LLM minutes and one of 5 slots. P5.23 and P3.6 agree. |
| An in-place binary swap under live runs | Reject | Temporal names rolling deploys as incompatible with versioning (P5.2). |
| A shared CRDT tree | Reject | 5% to 10% semantic conflicts and lower quality (P5.24). |
| A trained success predictor | Reject | The earlier dossier rejected it at 3 to 10 lanes, and no fact here changes that. |
| Removal of every periodic sync point | Reject | Cursor, the most continuous system documented, keeps one against drift (P3.6). |

The balanced design keeps admission pessimistic for the expensive step, the build. It keeps admission optimistic for the cheap step, a rebase and a test again at the train. R4 and R5 do this.

## 10. Measured, inferred and not found

| Claim | Status | Basis |
|---|---|---|
| Coarse locks held for a long time collapse agent throughput | Measured, vendor-reported | Cursor: 20 agents gave the throughput of 2 to 3 (P3.5) |
| Static scope admission serializes most clean pairs | Measured | Claim Plane: 93.3% of clean cases (P5.22) |
| Pruned speculation costs about 2 builds for each landed change | Measured | Uber 2024: 3 to 6 down to about 2 (P4.8) |
| Blocking beats optimism when restarts are expensive | Measured, simulation | Agrawal, Carey and Livny, 1987 (P5.21) |
| The gates of evolve-loop are global because the lease has no resource field | Measured, code | `runlease.go:38-42`, 25 call sites (F2.1, F2.2) |
| A pin for each cycle drains in about one cycle length | Inference | Temporal PINNED guidance applied to cycles of 50 to 90 minutes |
| Named leases remove most boundary waits | Inference | The pattern of Buildkite, Argo and Claude Code GC; the shadow of R1 measures it |
| Depth-2 speculation pays off at 5 lanes | Inference | Merge-queue practice; the shadow of R4 measures it |

**What the sources measured.** Conflict rates (P5.25), admission trade-offs (P5.22, from 360 runs), merge-queue cost (P4.7, P4.8) and GC pause cuts (P5.18). The Cursor figure is vendor-reported, not an experiment. These facts rest on search summaries, not on fetched pages: the caps of Jules, the coordinator of Devin, CodeCRDT and NP-Bench.

**Not found.** No paper or vendor compares rolling scheduling with barrier scheduling for coding agents. No source measures the throughput gained when a global maintenance window goes away. The research searched for both and found neither. No vendor documents how it upgrades its own orchestrator binary while agents run.

**Mappings are inference.** The mappings of this dossier are analogies. Temporal pins map to evolve-loop builds, and RCU grace periods to the deletion of a binary. Buildkite groups map to verb leases, OLLP to footprint checks at ship, and the Zuul window to speculation depth. The source systems run jobs from milliseconds to days, and evolve-loop runs jobs of 50 to 90 minutes. The shadow phase of each change turns these inferences into our own measurements before anything is enforced.

**Conclusion of the source.** The wave boundary does not protect lanes from each other: admission and the train do that. The boundary protects shared resources from maintenance, and runs from upgrades, with one flag that cannot tell a worktree from main. The first deliverable is a lease that says what it holds, and a generation number that lets a resource refuse a stale holder (synthesis).
