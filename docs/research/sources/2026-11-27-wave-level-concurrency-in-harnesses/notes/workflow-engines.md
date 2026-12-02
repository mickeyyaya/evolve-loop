# Workflow engines, CI systems and cluster controllers: overlapping runs, scoped locks, and upgrades with runs in flight

Research date: 2026-11-27. Facts are from official docs fetched on that date unless marked otherwise. "Older" marks facts whose source is dated earlier than 2026 or which describe legacy behavior.

Lens used to judge relevance (from the brief): evolve-loop has one loop driver, one wave of up to 5 cycles at a time, a global "any live lease" refusal for a second wave, and about 20 maintenance verbs that refuse while any run is live. Each section maps findings to (a) bounding concurrency, (b) lock scope, (c) maintenance or upgrade with work in flight, and (d) one controller serving many streams.

## Temporal: worker versioning, long-running workflows across deploys, task queue partitions, rate and concurrency limits

### Takeaway
Temporal does not stop work to deploy. Several worker builds ("Worker Deployment Versions") poll at the same time, and the server sends each workflow to the version it is pinned to, or moves it to the newest version (auto-upgrade). An old version moves through Active, Draining and Drained states, and only a Drained version is removed. This is a per-run version pin, not a global quiet point. Worker Versioning became GA on 2026-03-30. Concurrency and fairness are scoped per task queue, per priority level and per fairness key (tenant), not system-wide.

### Cited Findings
**Versioning model (c)**
- A Worker Deployment is a logical service that groups similar Workers. A Deployment Version is the deployment name plus a Build ID, and all Workers in one version share the same code build. Workers report their version to the server when they start polling. — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)
- Versioning behavior is set per Workflow Type. **Pinned**: the workflow is guaranteed to finish on one version. **Auto-Upgrade**: the workflow moves to the latest version when the current version changes, so the code must stay replay-safe (for example, with patching). — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)
- Routing roles: **Current** receives new and Auto-Upgrade workflows. **Ramping** receives a set percentage (0–100) of new workflows. **Target** is where an Auto-Upgrade workflow goes next. Old versions "can keep polling for pinned Workflows or rollback." — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)
- Version statuses: Inactive → Active (Current or Ramping) → **Draining** (no longer Current or Ramping, but still has open pinned workflows; the status "updates periodically, so it can lag") → **Drained** (all pinned workflows closed). — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)
- Activities: pinned workflows run their activities on the pinned version. Auto-Upgrade workflows run activities on the Target version. "Independent Activities" run on the Current or Ramping version of their own task queue. — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)
- Inheritance: a pinned run passes its version down a Continue-as-New chain, and a pinned parent passes its version to children on the same versioned task queue. Cron jobs never inherit a version. — [Temporal docs: Worker Versioning](https://docs.temporal.io/worker-versioning)

**Deploy strategy guidance (c)**
- "Rolling deployments are incompatible with Worker Versioning." Blue-green uses two versions. **Rainbow** deployments run more than two active versions at once. "To use Workflow Pinning, we recommend using rainbow deployments." "For most teams, Worker Versioning should be the default recommendation." — [Temporal docs: Worker Versioning (production)](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning)
- Decision guide: short workflows (finish before the next deploy) → PINNED, no patching. Medium workflows, no Continue-as-New → AUTO_UPGRADE + patching. Long workflows with Continue-as-New → PINNED + upgrade on Continue-as-New. Long workflows without Continue-as-New → AUTO_UPGRADE + patching. — [Temporal docs: Worker Versioning (production)](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning); same table in [Temporal blog, 2026-03-30](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)
- Risk: during a ramp, if the Current or Ramping version has no Workers, other versions can get few or no tasks (the docs use a 50% ramp as the example). Do not version worker-specific task queues, because that wastes the per-version task queue limit. The docs mention limits on deployments, versions and task queues but give no numbers on that page. — [Temporal docs: Worker Versioning (production)](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning)
- Minimum versions: Go SDK v1.35.0, Python 1.11, Java 1.29, TypeScript 1.12, .NET 1.7.0, Ruby 0.5.0. Self-hosted: Server v1.29.1, CLI v1.4.1, UI v2.38.0. — [Temporal docs: Worker Versioning (production)](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning)

**Status and rationale (c)**
- Worker Versioning reached GA across all SDKs on 2026-03-30. Upgrade on Continue-as-New entered Public Preview at the same time. — [Temporal blog: GA for Worker Versioning](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)
- The problem Temporal states: "If you change your Workflow logic, you risk breaking Workflows that started execution before the latest Worker Deployment." Patches "accumulate into real code complexity and cognitive overhead" because workflows can run for days, weeks or years. — [Temporal blog: GA for Worker Versioning](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)
- Upgrade on Continue-as-New: a running workflow can detect a new target version (`target_worker_deployment_version_changed`) and opt in at its next Continue-as-New. "Each run can be short enough to complete on a single version" while the logical workflow spans many versions. Stated targets: entity workflows, AI agents with long sleeps, batch processors. — [Temporal blog: GA for Worker Versioning](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)
- The blog post gives no customer numbers on deploy safety or deploy rate. — [Temporal blog: GA for Worker Versioning](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)

**Kubernetes automation: the Temporal Worker Controller (c, d)**
- The Worker Controller is a Kubernetes operator that watches `TemporalWorkerDeployment` resources. It creates one Kubernetes Deployment per version, registers Build IDs with Temporal, and cleans up drained versions. Workflows pinned to v1 finish on v1 Workers, and new workflows start on the current version. — [Temporal blog: Safe deployments on Kubernetes, 2026-04-22](https://temporal.io/blog/safe-deployments-with-temporal-worker-versioning-on-kubernetes)
- Sunset settings: `scaledownDelay` (example 5m) scales down old pods after draining starts. `deleteDelay` (example 30m) removes the version later. Rollout strategies: AllAtOnce, or Progressive steps (`rampPercentage` + `pauseDuration`, for example 10% for 5 min, then 50% for 10 min, then promote). Manual control is available through `set-ramping-version` and `set-current-version`. Each version can have its own HPA through the `WorkerResourceTemplate` CRD. — [Temporal blog: Safe deployments on Kubernetes](https://temporal.io/blog/safe-deployments-with-temporal-worker-versioning-on-kubernetes)
- The Worker Controller reached GA on 2026-05-04 (from a search-result summary of the Temporal changelog; I did not open the changelog page). — [Temporal changelog](https://temporal.io/changelog/worker-versioning-continue-as-new-worker-controller)

**Task queue partitions, priority, fairness, rate limits (a, d)**
- "By default each Task Queue has 4 partitions." Tasks go to a random partition, and partitions "generally... act as FIFO queues". A single-partition queue is almost strictly FIFO but suits only low- and medium-throughput workloads. A Worker polls only when it has spare capacity. Activity task queues support server-side throttling. — [Temporal docs: Task Queues](https://docs.temporal.io/task-queue)
- Priority keys are integers 1–5 (default 3, and 1 is the highest). Lower-priority tasks wait until all higher-priority tasks dispatch, and tasks are FIFO within one level. Priority is on by default in Cloud and self-hosted (`matching.useNewMatcher`). — [Temporal docs: Priority and Fairness](https://docs.temporal.io/develop/task-queue-priority-fairness)
- Fairness: "each fairness key forms its own virtual queue", and dispatch is round-robin across keys with weights (default 1.0, so 2.0 dispatches about twice as often), "so a key with a large backlog can't crowd out the others". Rate limits: `queue-rps-limit` for the whole queue and `fairness-key-rps-limit-default` per key (scaled by weight). Up to 1000 weight overrides are allowed. Self-hosted turns it on with `matching.enableFairness`. In Cloud it is a paid toggle. — [Temporal docs: Priority and Fairness](https://docs.temporal.io/develop/task-queue-priority-fairness)
- Limitations: priority and fairness apply only within one partition. Fairness accuracy degrades as the number of keys grows. Only the top 100 keys keep fairness state across a server restart. Fairness does not order tasks across Worker Versioning versions. — [Temporal docs: Priority and Fairness](https://docs.temporal.io/develop/task-queue-priority-fairness)

### Inferences
- Temporal's model fits (c) directly. "Deploy" becomes "add a new version and make it Current". In-flight runs keep their version, and the old binary stays until its Draining count reaches zero. For evolve-loop this means a pipeline-binary rebuild does not need a quiet point if each cycle records the binary version it started on, and the old binary stays on disk until no live cycle references it (cycles are short, so PINNED is the analogue).
- Temporal's Draining → Drained transition is the exact replacement for "refuse while any run is live". The refusal moves from "any run" to "any run pinned to the version being deleted".
- Fairness keys plus `queue-rps-limit` are a model for (a) and (d): one dispatcher, many tenants, each with its own virtual queue and limit, instead of one global slot count.
- Temporal itself says rolling, mixed-version deploys of workflow code are unsafe without versioning. A naive "swap the binary under live runs" is the documented failure mode, so the safe alternative is side-by-side versions, not just removing the barrier.

### Gaps
- Specific numeric limits on versions per deployment and versioned task queues: the production page points to the Cloud limits page, which I did not fetch.
- Worker-side concurrency settings (max concurrent workflow and activity task executions, slot suppliers) were not on the pages fetched.
- No published before/after numbers (deploy rate, incident rate) for Worker Versioning adoption.

## Airflow, Argo Workflows, Prefect, Dagster, GitHub Actions, Buildkite: how concurrency is bounded and how locks are scoped

### Takeaway
None of these systems uses a single global "nothing else may run" lock as the main control. Each layers named, scoped limits: per workflow definition (max active runs), per task, per named pool or semaphore that represents a shared resource, per namespace or tenant, and a controller-wide ceiling. CI systems scope serialization to a user-chosen **group key** (for example, the branch or the deploy target), so unrelated work never waits.

### Cited Findings
**Airflow (a, b)**
- Pools "limit the execution parallelism on arbitrary sets of tasks". Tasks join a pool through `pool=`. `default_pool` "is initialized with 128 slots" and cannot be removed. A task uses 1 slot by default, and `pool_slots` raises that. Each pool has a setting for whether deferred tasks count toward occupied slots. When a pool is full, tasks queue and start "based on the Priority Weights of the task and its descendants". (Doc version: Airflow 3.4.0.) — [Airflow docs: Pools](https://airflow.apache.org/docs/apache-airflow/stable/administration-and-deployment/pools.html)
- `max_active_runs` caps concurrent runs of one DAG and falls back to `core.max_active_runs_per_dag`. `max_active_tasks` caps concurrent task instances across all runs of one DAG. `max_active_tis_per_dag` is a per-task cap across runs, and it replaced `task_concurrency` (deprecated in 2.2, older). These come from secondary sources and the Airflow FAQ as seen in search results. Verify the defaults against the Airflow 3.x config reference. — [Astronomer: Scaling Airflow (Airflow 3)](https://www.astronomer.io/docs/learn/airflow-3/airflow-scaling-workers); [Google Cloud blog: DAG and task concurrency in Composer](https://cloud.google.com/blog/products/data-analytics/airflow-dag-and-task-concurrency-in-cloud-composer/); [Airflow 3.4.0 FAQ](https://airflow.apache.org/docs/apache-airflow/3.4.0/faq.html)

**Argo Workflows (a, b, d)**
- Mutexes allow one concurrent execution. Semaphores allow N, with the size read from a ConfigMap key. "Using a mutex is equivalent to a limit '1' semaphore." A lock can be at **workflow level** (shared by all workflows that reference it) or **template level** (shared across steps, tasks and workflows that use the template). A template lock is released when the step finishes, even if lifecycle or exit hooks still run. — [Argo Workflows: Synchronization](https://argo-workflows.readthedocs.io/en/latest/synchronization/)
- A workflow can declare several mutexes and semaphores, and it "will block until all of these locks are available". Hazard: when the workflow at the front of the queue needs several locks, "all other Workflows that also need those same locks will wait". Queue order: higher `priority`, then older creation time. A workflow can take a lock only when it is at the front of that lock's queue. — [Argo Workflows: Synchronization](https://argo-workflows.readthedocs.io/en/latest/synchronization/)
- Lock identity is namespace + key. Overriding the namespace to a shared one (for example, `global`) shares the lock. **Multi-controller locks** keep their state in PostgreSQL, MySQL or MariaDB (tables `sync_limit`, `sync_controller`, `sync_state`, `sync_lock`). Defaults: heartbeat 60 s, inactive-controller timeout 300 s. Clocks must be in sync. "Held locks are never taken by another Workflow, even if the controller is inactive", and release needs manual action. — [Argo Workflows: Synchronization](https://argo-workflows.readthedocs.io/en/latest/synchronization/)
- Controller-level `parallelism` caps total parallel workflows in the cluster. `namespaceParallelism` caps each namespace, and the namespace label `workflows.argoproj.io/parallelism-limit` overrides it. Workflows over the limit wait in a queue ordered by `spec.priority`. With namespace limits on, a lower-priority workflow can run before a higher-priority one if the namespace of the higher-priority one is full. Within one workflow, `parallelism` caps concurrent steps and tasks. — [Argo Workflows: Parallelism](https://argo-workflows.readthedocs.io/en/latest/parallelism/)

**Prefect (a, b)**
- Global concurrency limits are named slot pools that "must be acquired before an operation can proceed", and they apply to any Python operation. A limit is active or inactive (an inactive limit lets work through without deleting the limit). A concurrency slot is held for the whole operation. A rate limit frees slots on a schedule (`slot_decay_per_second`). — [Prefect docs: Global concurrency limits](https://www.prefect.io/docs/v3/concepts/global-concurrency-limits)
- **Lease-based slots**: each occupied slot has a server-side lease (default 5 min, minimum 1 min) that the client renews. If the process dies, the lease expires and the slot is freed, "to prevent concurrency-related deadlocks". `strict=True` stops execution when a renewal fails. — [Prefect docs: Global concurrency limits](https://www.prefect.io/docs/v3/concepts/global-concurrency-limits)
- Other layers: tag-based task-run limits, work-pool flow-run limits, work-queue limits (by priority), and deployment flow-run limits. — [Prefect docs: Global concurrency limits](https://www.prefect.io/docs/v3/concepts/global-concurrency-limits)
- A deployment `concurrency_limit` takes `collision_strategy` `ENQUEUE` (the run waits in `AwaitingConcurrencySlot`) or `CANCEL_NEW`. The official deployments page lists the field. The behavior details come from community forum answers, which disagree on YAML syntax. — [Prefect docs: Deployments](https://docs.prefect.io/v3/concepts/deployments.md); [Prefect community thread](https://linen.prefect.io/t/29643360/ulva73b9p-what-mean-concurrency-limit-in-deployment-concurre)

**Dagster (a, b)**
- Five layers (docs version 1.13.31): run queue limits (deployment-wide `max_concurrent_runs`), concurrency **pools** across runs to "protect a shared resource (database, API) across all runs" (`default_limit`), run executor limits (within one run), run tag limits (by category within one run), and branch-deployment limits (Dagster+). The documented combinations are run queue + pools, pools + executor limits, and tag limits + pools. Example config: `max_concurrent_runs: 10`, `pools.default_limit: 3`. — [Dagster docs: Managing concurrency](https://dagster.io/docs/guides/operate/managing-concurrency)

**GitHub Actions (a, b)**
- `concurrency.group` is any string or expression (contexts `github`, `inputs`, `vars`, `needs`, `strategy`, `matrix`). Group names are case-insensitive. It can be set at workflow or job level. Default: at most one running and one pending item per group, and a new pending item cancels the old pending one. `cancel-in-progress: true` also cancels the running item, and it can be an expression (for example, never cancel `release/` branches). — [GitHub docs: Control workflow concurrency](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency)
- The new `queue: max` option lets up to 100 runs wait as pending (overflow runs are cancelled), in FIFO order that is "not strictly guaranteed". `queue: max` with `cancel-in-progress: true` is a validation error. — [GitHub docs: Control workflow concurrency](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency)

**Buildkite (a, b)**
- A step's `concurrency` limit plus `concurrency_group` caps how many jobs from that group run at once (limit 1 = no overlap, even with idle agents). Groups are **organization-wide**: they "represent concurrent access to shared resources and can be used by other pipelines". The docs advise names per resource, such as `our-payment-gateway/deployment` or `terraform/update-state`. — [Buildkite docs: Controlling concurrency](https://buildkite.com/docs/pipelines/configure/workflows/controlling-concurrency)
- `method: ordered` (default, oldest scheduling timestamp first) or `eager` (any ready job, and priority wins). **Concurrency gates** are paired open and close steps with `limit: 1`. Work outside the gate runs in parallel, and only one build's gated section runs at a time. Changing `limit` affects only new jobs. Retries keep their original timestamp. — [Buildkite docs: Controlling concurrency](https://buildkite.com/docs/pipelines/configure/workflows/controlling-concurrency)

### Inferences
- The common pattern across all six is a **named lock per shared resource** (Airflow pool, Argo semaphore/mutex, Prefect global limit, Dagster pool, GHA group, Buildkite group), plus a separate **coarse ceiling** (Airflow `default_pool`, Argo `parallelism`, Dagster `max_concurrent_runs`). The coarse ceiling bounds load. It does not stand in for correctness locks. evolve-loop's "no second wave while any lease is live" combines both roles in one check. These systems split them.
- For maintenance verbs, the Buildkite and Argo model suggests one named lock per resource the verb changes (for example `main-checkout`, `pipeline-binary`, `cli-install/<cli>`, `inbox`, `gc/<worktree>`). Each cycle takes the locks for the resources it reads or writes, so `sync main` waits only for cycles that hold `main-checkout`, not for all cycles.
- Buildkite concurrency gates map onto "parallel build, serialized ship". Cycles run in parallel, and only the ship or merge section is serialized.
- Argo's multi-lock head-of-line warning and its "held locks are never taken from an inactive controller" rule are two hazards to design for. Prefect's lease-based slots (TTL plus renewal, freed on expiry) are the documented fix for the second. evolve-loop already uses leases, so the change is scope (per resource), not mechanism.
- GHA `cancel-in-progress` and `queue: single` give a supersede model: a newer request for the same key replaces an older pending one. That suits idempotent maintenance such as "rebuild binary" or "sync main", where only the latest request matters.

### Gaps
- Airflow 3.x official defaults for `max_active_runs_per_dag` and `max_active_tasks_per_dag`. The official config reference was not captured, so the values above come from secondary sources.
- The version in which Argo database-backed multi-controller locks were added is not stated on the docs page.
- The Prefect deployment collision-strategy syntax is not confirmed from an official page body.
- The release date of GitHub Actions `queue: max` was not found.

## Kubernetes controllers: leader election, per-key serialized reconcile queues, upgrading the controller itself, and progressive delivery (Argo Rollouts)

### Takeaway
Kubernetes handles "one controller, many independent objects" with a single active leader (Lease lock) and a work queue that serializes per key. The same object is never reconciled twice at once, while different objects reconcile in parallel up to N workers. The controller binary is upgraded by replacing pods. Leadership moves through the Lease, and reconcile is level-triggered and idempotent, so the new leader re-derives state with no drain. Coordinated Leader Election (beta, off by default) picks the oldest-version candidate during skewed upgrades. Argo Rollouts keeps the old ReplicaSet scaled up during analysis and a scale-down delay, so it can roll back.

### Cited Findings
**Leader election (d)**
- Leases (`coordination.k8s.io`) "ensure only one instance of a component is running at any given time". kube-controller-manager and kube-scheduler run in HA with one active instance and the others on standby. (Docs current at v1.37, page modified 2026-03-31.) — [Kubernetes docs: Leases](https://kubernetes.io/docs/concepts/architecture/leases/)
- `ControllerManagerReleaseLeaderElectionLockOnExit` (alpha since v1.36, off by default, KEP-5366): kube-controller-manager "actively releases its leader election lock during leader transitions, rather than waiting for the lock's TTL to expire", which reduces leader transition latency. — [Kubernetes docs: Leases](https://kubernetes.io/docs/concepts/architecture/leases/)
- Coordinated Leader Election: beta since v1.33, off by default, gate `CoordinatedLeaderElection`. Candidates register `LeaseCandidate` objects that carry their binary and emulation versions. The only strategy, `OldestEmulationVersion`, prefers "the leader with the lowest emulation version, followed by binary version, followed by creation timestamp". Purpose: "to satisfy Kubernetes version skew constraints during cluster upgrades." Lease acquisition uses optimistic concurrency on `resourceVersion`. The leader renews every `leaseDurationSeconds ÷ 2`. — [Kubernetes docs: Coordinated Leader Election](https://kubernetes.io/docs/concepts/cluster-administration/coordinated-leader-election/)
- controller-runtime defaults: `LeaseDuration` 15 s, `RenewDeadline` 10 s, `RetryPeriod` 2 s. `LeaderElectionReleaseOnCancel` lets a leader step down when the manager stops ("requires the binary to immediately end when the Manager is stopped, otherwise this setting is unsafe"). Graceful shutdown is skipped when the lease is lost. Runnables that implement `NeedLeaderElection() == false` (for example, webhook servers) run on every replica, not only on the leader. — [controller-runtime manager package](https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/manager)

**Per-key serialization (b, d)**
- The client-go workqueue is "Fair: items processed in the order in which they are added" and "Stingy: a single item will not be processed multiple times concurrently, and if an item is added multiple times before it can be processed, it will only be processed once". It allows multiple consumers and producers, and an item "is allowed... to be reenqueued while it is being processed". — [client-go workqueue package](https://pkg.go.dev/k8s.io/client-go/util/workqueue)
- `DefaultControllerRateLimiter` "has both overall and per-item rate limiting": a token bucket overall, plus per-item exponential backoff (`baseDelay*2^<num-failures>`). — [client-go workqueue package](https://pkg.go.dev/k8s.io/client-go/util/workqueue)
- Mechanism (from secondary write-ups): the queue keeps a `dirty` set and a `processing` set. A key that is re-added while in `processing` is parked in `dirty` and re-queued on `Done()`. — [DEV: client-go workqueue deep dive](https://dev.to/jamesli/client-go-deep-dive-workqueue-the-reliable-task-queue-for-kubernetes-controllers-3pjc); [Debian source: workqueue/queue.go](https://sources.debian.org/src/golang-k8s-client-go/0.33.4-1/util/workqueue/queue.go)
- controller-runtime has an optional priority queue that "internally de-duplicates all items that are added to it, and it will use the max of the passed priorities" (v0.24.1 docs). A 2025 PR (#3330) proposes sorting by priority before ready time, so that high-priority requeues are not stuck behind the startup flood. Its merge status was not confirmed. — [controller-runtime priorityqueue](https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.24.1/pkg/controller/priorityqueue); [controller-runtime PR #3330](https://github.com/kubernetes-sigs/controller-runtime/pull/3330)

**Progressive delivery of a new binary (c)**
- Argo Rollouts blue-green: a new ReplicaSet scales up behind `previewService`, and `activeService` switches on promotion. `autoPromotionEnabled` defaults to true. `prePromotionAnalysis` can block the switch. A failed `postPromotionAnalysis` aborts and sends traffic back to the previous stable ReplicaSet. The old ReplicaSet is scaled down only after `scaleDownDelaySeconds` (default 30 s). `scaleDownDelayRevisionLimit` caps how many old ReplicaSets stay up. — [Argo Rollouts: BlueGreen](https://argo-rollouts.readthedocs.io/en/stable/features/bluegreen/)

### Inferences
- For (d): the Kubernetes model is "one leader, many keys, at most one in-flight reconcile per key". Mapped to evolve-loop, the driver is the leader, each cycle or work item is a key, and N workers is the 5-slot cap. The work queue already removes the need for a wave barrier, because a new key can start as soon as any worker is free. Waves become a scheduling choice, not a correctness requirement.
- For (c): a controller upgrade is safe without a drain because reconcile is level-triggered and idempotent. The new leader re-lists and re-derives state from the objects. If evolve-loop cycle state is durable and each step is idempotent, a driver restart on a new binary can adopt live cycles instead of waiting for them. Otherwise, a Temporal-style pin (old binary finishes old cycles) is needed.
- Coordinated Leader Election shows a version-aware handoff. During a mixed-version window, the oldest version leads until all candidates are upgraded. This is useful if two driver versions might overlap.
- The LeaderElectionRunnable split (leader-only controllers, every-replica webhooks) suggests classifying the ~20 maintenance verbs as "needs exclusive driver role" versus "safe to run on any process at any time" (for example, read-only health checks).

### Gaps
- Spinnaker red/black and its "disable server group" drain semantics were not researched in this pass.
- I found no official Kubernetes doc on recommended Deployment strategy (Recreate versus RollingUpdate) for leader-elected controllers. Background knowledge (not cited): RollingUpdate with leader election is common, and the new pod waits on the Lease.
- The controller-runtime `MaxConcurrentReconciles` docs were not fetched. Per-key serialization with N workers is stated in the client-go "stingy" property above, not in the controller-runtime docs.

## Build systems and monorepo tools (Bazel, Nx, Turborepo, Pants): affected-target analysis to decide what can run in parallel or conflicts

### Takeaway
Monorepo tools compute an "affected set" from a git diff (base..head) against a dependency graph or declared task inputs. Only that set runs, and tasks with disjoint inputs and outputs are safe to run in parallel or to restore from cache. Bazel itself is a counterexample on the local side: one lock per output base serializes all commands on the same output base, and the documented fix is a separate `--output_base` per concurrent user. That is lock scoping by resource instance.

### Cited Findings
- Nx 24 (default): "Nx selects a task when your change touches one of its inputs, not by the task hierarchy in the task graph." Steps: git changed files → tasks whose inputs include a changed file → tasks that read outputs of selected tasks → run them, restoring unchanged dependencies from cache. Nx 23 and earlier used project-based affected (a project change runs all of its tasks), and `"affected": {"legacy": true}` keeps that behavior (older). — [Nx docs: Affected](https://nx.dev/docs/features/ci-features/affected)
- Nx: recommended CI base is the last successful commit on `main`. A lockfile change affects every task unless `projectsAffectedByDependencyUpdates: "auto"`. `--explain` prints why each task was selected. "Ultracache" selects from files each task actually read in CI, not declared inputs. — [Nx docs: Affected](https://nx.dev/docs/features/ci-features/affected)
- bazel-diff: `generate-hashes` writes a SHA256 hash per target, and `get-impacted-targets` compares two hash files to give "the exact affected set of impacted targets between two Git revisions". It has optional graph-distance metrics and an `explain` command. target-determinator (bazel-contrib) gives a `WalkAffectedTargets` Go API for targets changed between two commits. These come from registry and package pages in search results. I did not open the primary READMEs. — [bazel-diff (pkg.go.dev)](https://pkg.go.dev/github.com/Tinder/bazel-diff); [target-determinator package](https://beta.pkg.go.dev/github.com/bazel-contrib/target-determinator/pkg)
- Bazel's output-base lock exists so that only one process changes an output base at a time. Scripts that use the default output base contend "for the same lock used by the user's interactive Bazel commands". The fix is a different `--output_base`. `--noblock_for_lock` exits with code 9 instead of waiting. — [Bazel docs: Calling Bazel from scripts](https://bazel.build/run/scripts)
- A `bazel run` holds the lock while its binary runs, and even `bazel version` blocks. Maintainers said the lock could not be dropped (older, Google Groups thread). — [bazel-discuss thread](https://groups.google.com/g/bazel-discuss/c/VQYCr2D08l0/m/vVJcSP8PFwAJ); stuck-lock report on Bazel 6.3.1 (older): [bazel issue #19211](https://github.com/bazelbuild/bazel/issues/19211)

### Inferences
- For (b): evolve-loop can compute each cycle's affected set (files or packages it touches, from its plan or diff) and treat overlap between two cycles' sets as the conflict test, in place of "any cycle live". Maintenance verbs then check only for conflict with the paths they change. For example, `gc` of worktree W conflicts only with the cycle that owns W.
- Bazel's per-output-base lock is the "global lock" anti-pattern in a build tool, and its own docs scope around it by giving each concurrent actor its own instance (output base). The direct analogue for evolve-loop is a per-cycle worktree, a per-cycle build cache, or a versioned binary path, so that rebuilding the pipeline binary writes a new path instead of mutating one shared path.

### Gaps
- Turborepo `--affected` and Pants `--changed-since`/`--changed-dependents` were not fetched in this pass, so I have no citations for them.
- I found no published numbers on parallelism gained from affected-target analysis.

## Published guidance or numbers on replacing a global barrier with fine-grained locks or versioned workers

### Takeaway
The vendor docs give strong qualitative guidance (side-by-side versions over rolling or in-place swaps, named per-resource locks, per-key fairness) but almost no published before/after numbers. I found no source that quantifies the throughput gained by removing a global quiet point. The specific numbers available are defaults and limits, collected below.

### Cited Findings
- Temporal: "For most teams, Worker Versioning should be the default recommendation" for production workflow code changes. "Rolling deployments are incompatible with Worker Versioning." Rainbow deployments are recommended for pinning. — [Temporal docs: Worker Versioning (production)](https://docs.temporal.io/production-deployment/worker-deployments/worker-versioning)
- Temporal's stated cost of the alternative (patching in place): patches "accumulate into real code complexity and cognitive overhead". — [Temporal blog, 2026-03-30](https://temporal.io/blog/ga-worker-versioning-public-preview-upgrade-on-continue-as-new)
- Buildkite: name groups per resource ("unique, unless they're accessing a shared resource like a deployment target"), and use gates so that only the critical section is serialized. — [Buildkite docs](https://buildkite.com/docs/pipelines/configure/workflows/controlling-concurrency)
- Dagster: use run-queue limits for total load and pools "to protect a shared resource... across all runs", as separate mechanisms. — [Dagster docs](https://dagster.io/docs/guides/operate/managing-concurrency)
- Kubernetes: lock release on exit (alpha v1.36) exists specifically to cut leader-transition latency, versus waiting out the TTL. — [Kubernetes docs: Leases](https://kubernetes.io/docs/concepts/architecture/leases/)
- Numeric defaults collected:

| System | Setting | Value |
|---|---|---|
| Temporal | Partitions per task queue | 4 |
| Temporal | Priority levels | 1–5, default 3 |
| Temporal | Fairness weight overrides | up to 1000 |
| Temporal | Fairness keys whose state survives a restart | top 100 |
| Airflow | `default_pool` | 128 slots |
| Argo | DB lock heartbeat | 60 s |
| Argo | Inactive-controller timeout | 300 s |
| Prefect | Slot lease | default 5 min, minimum 1 min |
| GitHub Actions | Pending runs with `queue: max` | up to 100 |
| controller-runtime | Lease / renew / retry | 15 s / 10 s / 2 s |
| Argo Rollouts | `scaleDownDelaySeconds` | 30 s |

Sources: [Temporal task queue](https://docs.temporal.io/task-queue), [Temporal fairness](https://docs.temporal.io/develop/task-queue-priority-fairness), [Airflow pools](https://airflow.apache.org/docs/apache-airflow/stable/administration-and-deployment/pools.html), [Argo sync](https://argo-workflows.readthedocs.io/en/latest/synchronization/), [Prefect GCL](https://www.prefect.io/docs/v3/concepts/global-concurrency-limits), [GHA concurrency](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency), [controller-runtime manager](https://pkg.go.dev/sigs.k8s.io/controller-runtime/pkg/manager), [Argo Rollouts](https://argo-rollouts.readthedocs.io/en/stable/features/bluegreen/).

### Inferences
- Synthesis across (a)–(d) for the evolve-loop brief:
  - **(a) Bound concurrency:** keep a coarse ceiling (5 cycles), but enforce it as a slot pool that refills continuously (Dagster run queue or Argo `parallelism` style), not as a wave barrier.
  - **(b) Lock scope:** replace "any live lease" with named per-resource leases (Buildkite group, Argo mutex, Prefect lease-slot style), and use affected-set overlap (Nx, bazel-diff style) as the conflict test between cycles and maintenance verbs.
  - **(c) Upgrade in flight:** version the pipeline binary side by side and pin each cycle to the version it started on. Delete an old version only when it is Drained (Temporal), or make cycle steps idempotent and level-triggered so that a new driver adopts live cycles (Kubernetes).
  - **(d) One controller, many streams:** single leader via a lease, a per-key serialized work queue with N workers, and per-stream fairness keys (Temporal) so that one stream's backlog cannot starve others.
- Supersede semantics (GHA `cancel-in-progress`, `queue: single`) fit idempotent maintenance verbs, where only the latest pending request matters.

### Gaps
- No engineering blog or talk with measured throughput or latency gains from removing a global maintenance window was found in this pass. A targeted search (for example, Uber Cadence or Netflix Maestro deploy write-ups, or Shopify or GitHub merge-queue posts) could fill this, but was not done within the tool budget.
- Spinnaker, Turborepo and Pants were not covered.
