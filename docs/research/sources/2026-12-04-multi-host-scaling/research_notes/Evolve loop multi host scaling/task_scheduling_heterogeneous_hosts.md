# Distributed task and job scheduling across a small heterogeneous macOS + Linux fleet

Research date: 2026-12-04. Sources were fetched on that date unless the note says otherwise. Older sources are marked with their year. "Inference" items are my reasoning, not source claims.

## Q1. Per-system comparison: Nomad, Ray, Temporal, Celery, Kubernetes/k3s, SLURM, Buildkite / GitHub Actions self-hosted runners

### Takeaway
Every system splits into two parts. A central component owns the queue and the state. Workers (agents) pull work over a long-lived outbound connection and prove they are alive with heartbeats or leases. When a lease expires, the system re-queues the work at-least-once. Only Nomad, Temporal (its workers), Celery (its workers) and the CI runner fleets (Buildkite, GitHub Actions, Woodpecker) run natively on macOS. Ray multi-node, Kubernetes/k3s and (probably) SLURM are Linux-only. For a 2-10 machine lab that must keep `evolve` as the only controller, the CI-runner model (pull agent, tags, heartbeat, "lost" state, cancel signals) is the closest fit. Adopting Nomad, Temporal or k3s would add a second controller.

### Cited Findings

**HashiCorp Nomad (latest 2.1.1 as of Dec 2026)**
- Model: there is "a single evaluation broker which runs on the leader server." It orders evaluations by priority and guarantees at-least-once delivery of evaluations. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- "Nomad servers run scheduling workers, defaulting to one per CPU core." Schedulers are `service`, `batch`, `system`, `sysbatch` and `core`. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- The scheduler runs in two steps. First, feasibility filters out nodes that are unhealthy, lack the required drivers or fail constraints. Then ranking scores the rest: "Scoring is primarily based on bin packing," adjusted by affinity and anti-affinity. Nomad adds an automatic anti-affinity rule against co-locating instances of the same task group. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- Concurrency is optimistic: "Multiple schedulers are running in parallel without locking or reservations." The leader's plan queue/plan applier can reject a plan in part or in full when placements conflict. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- Allocations "will be picked up by client nodes," so clients pull their allocations. The page does not state pull vs push explicitly. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- Nomad has an experimental batch job queue per node pool that holds evaluations until the job reaches the front. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- Worker loss: by default, allocations on a node that misses heartbeats are marked `lost` and replaced. The `disconnect` block changes this:
  - `lost_after`: allocations stay `unknown` until the node reconnects or the time expires.
  - `replace` (default true): Nomad places a replacement at once.
  - `reconcile` (default `best_score`; also `keep_original`, `keep_replacement`, `longest_running`): decides which copy survives when the node reconnects.
  - `stop_on_client_after`: the disconnected client stops its own allocations after the set time.

  The server setting `heartbeat_grace` sets the missed-heartbeat window. The examples show 10s and "2m". Docs version shown: v2.1.x. — [Nomad: disconnect block](https://developer.hashicorp.com/nomad/docs/job-specification/disconnect)
- macOS: Nomad publishes darwin AMD64 and ARM64 binaries (also Linux AMD64/ARM64 and Windows AMD64). The latest version shown is 2.1.1. — [Nomad install](https://developer.hashicorp.com/nomad/install)
- The `raw_exec` driver "can run on all supported operating systems" and is "disabled by default". Tasks run with no isolation as the Nomad process user, with "no filesystem isolation." Process-leak warning: "If the launched process creates a new process group, it is possible that Nomad will leak processes on shutdown" unless cgroups manage the tree. Cgroups are Linux-only, so the warning applies fully on macOS (inference). — [Nomad raw_exec](https://developer.hashicorp.com/nomad/docs/drivers/raw_exec)
- Weight: a HashiCorp forum thread notes there is nothing like k3s (a slim distribution) for Nomad. A self-hosting comparison argues k3s usually wins for self-hosters because of its ecosystem (Helm charts, guides), and that Nomad alone is simpler. Both are secondary and opinion. — [HashiCorp Discuss](https://discuss.hashicorp.com/t/is-there-a-low-resource-configuration-or-distribution-of-nomad-like-k3s-or-can-it-be-run-on-a-single-weaker-machine/24081); [DEV: Nomad vs Kubernetes](https://dev.to/selfhostingsh/nomad-vs-kubernetes-which-orchestrator-to-self-host-4e8)

**Ray**
- Ray (2018 paper) "employs a distributed scheduler and a distributed and fault-tolerant store to manage the system's control state," and reports "scaling beyond 1.8 million tasks per second." — [Moritz et al., arXiv:1712.05889 (2018)](https://arxiv.org/abs/1712.05889)
- Scheduling has two steps: filter to feasible nodes, then pick one by strategy. "Only feasible nodes are eligible." Ray separates *feasible* (the node has the resource in total) from *available* (the resource is free now). Infeasible work waits until a suitable node joins. — [Ray scheduling](https://docs.ray.io/en/latest/ray-core/scheduling/index.html)
- The DEFAULT strategy ranks nodes by locality, then by utilization. Utilization below `RAY_scheduler_spread_threshold` (default 0.5) scores 0, and "within the top k group, nodes are chosen randomly." SPREAD spreads the work. NodeAffinity pins to a node ID, either soft or hard. — [Ray scheduling](https://docs.ray.io/en/latest/ray-core/scheduling/index.html)
- Routing: node labels (beta) select nodes, with built-ins `ray.io/node-id` and `ray.io/accelerator-type`. Ray "now recommend[s] only using custom resources when you need to manage scheduling using numeric values." — [Ray scheduling](https://docs.ray.io/en/latest/ray-core/scheduling/index.html)
- macOS: "Multi-node Ray clusters are only supported on Linux." Windows/macOS clusters are possible "at your own risk" with `RAY_ENABLE_WINDOWS_OR_OSX_CLUSTER=1`. — [Ray cluster getting started](https://docs.ray.io/en/latest/cluster/getting-started.html)

**Temporal**
- Pull model: "A Worker that consumes from a Task Queue asks for an Activity Task only when it has available capacity." — [Temporal task routing](https://docs.temporal.io/task-routing)
- Capability routing uses separate task queues: "Some Workers might exist on GPU boxes versus non-GPU boxes," with one task queue per machine type. To pin work to a host, use a unique task queue per Worker Process, or the Worker Session API. — [Temporal task routing](https://docs.temporal.io/task-routing)
- Timeouts:
  - Start-To-Close is "the maximum time allowed for a single Activity Task Execution". "We recommend always setting this timeout."
  - Schedule-To-Start defaults to infinity. Temporal recommends monitoring `temporal_activity_schedule_to_start_latency` instead of setting it.
  - Heartbeat Timeout is "the maximum time between Activity Heartbeats". "For long-running Activities, we recommend using a relatively short Heartbeat Timeout and a frequent Heartbeat."

  — [Temporal: detecting activity failures](https://docs.temporal.io/encyclopedia/detecting-activity-failures)
- Heartbeats "may be throttled by the Worker" (the page gives 30s by default, capped at 60s). A heartbeat can carry a progress payload that "the next Activity Task can access and continue with" on retry. — [Temporal: detecting activity failures](https://docs.temporal.io/encyclopedia/detecting-activity-failures)
- Worker loss: the server "doesn't detect failures when a Worker loses communication with the Server or crashes." It "relies on the Start-To-Close Timeout to force Activity retries," or on the Heartbeat Timeout if one is set. — [Temporal: detecting activity failures](https://docs.temporal.io/encyclopedia/detecting-activity-failures)

**Celery**
- By default Celery acknowledges a message "just before it's executed." With `acks_late`, "the task may be executed multiple times should the worker crash in the middle of execution," so tasks should be idempotent. — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html)
- Even with `acks_late`, if the child process is killed by a signal, the worker acknowledges the message. Enable `task_reject_on_worker_lost` to get redelivery. — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html)
- Long-task guidance: "it is better to split the problem up into many small tasks rather than have a few long running tasks", and "route long-running and short-running tasks to dedicated workers." — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html)
- Redis broker lease: "The default visibility timeout for Redis is 1 hour. If a task isn't acknowledged within the Visibility Timeout the task will be redelivered to another worker and executed." Tasks that run longer than the timeout can repeat "again and again in a loop." Raising the timeout "is not recommended as it may have negative impact on the reliability." After a cold shutdown, unacked tasks "will not be consumed again until the Visibility Timeout has passed." — [Celery Redis broker](https://docs.celeryq.dev/en/stable/getting-started/backends-and-brokers/redis.html)

**Kubernetes / k3s**
- Heartbeats come in two forms: Node `.status` updates and per-node Lease objects in `kube-node-lease`. "Every kubelet heartbeat is an update request to this Lease object, updating the spec.renewTime field." — [K8s Nodes](https://kubernetes.io/docs/concepts/architecture/nodes/); [K8s Leases](https://kubernetes.io/docs/concepts/architecture/leases/)
- Node loss: the node controller checks every 5 seconds. An unreachable node goes to Ready=`Unknown`. "By default, the node controller waits 5 minutes between marking the node as Unknown and submitting the first eviction request." The eviction rate defaults to `--node-eviction-rate` 0.1/s. Taints for unreachable or not-ready nodes stop new placements. — [K8s Nodes](https://kubernetes.io/docs/concepts/architecture/nodes/)
- k3s "is expected to work on most modern Linux systems." The architectures are x86_64, armhf and arm64; macOS is not listed. Minimums: server 2 cores / 2 GB RAM, agent 1 core / 512 MB. A 2 CPU / 4 GB server handles 0-350 agents. SSDs are recommended because etcd is write-intensive. — [k3s requirements](https://docs.k3s.io/installation/requirements)
- Macs in a k3s home lab: write-ups run k3s agents inside Lima Linux VMs on a Mac, or use Apple's container runtime, which needs macOS 26 on Apple silicon. Secondary source, from search summaries. — [DEV: Hybrid k3s with Lima VM agents](https://dev.to/seon/hybrid-k3s-2-welcoming-the-sleeping-imac-as-a-teammate-4-lima-vm-agents-3011); [DEV: RKE2/k3s on macOS Apple containers](https://dev.to/jmarhee/rke2k3s-on-macos-apple-containers-pm6)

**SLURM**
- `JobRequeue`: "If JobRequeue is set to a value of 1, then batch jobs may be requeued unless explicitly disabled by the user." The default is 1. Generic resources are declared with `GresTypes` (e.g. `gpu,mps`). — [slurm.conf](https://slurm.schedmd.com/slurm.conf.html)
- `SlurmdTimeout` has a default of 300 s. The controller marks a node DOWN when slurmd does not respond within it. Sites raise it (one reports 1200 s for years). Source: slurm-users mailing list, secondary. — [slurm-users: SlurmdTimeout beyond 300 s](https://lists.schedmd.com/mailman3/hyperkitty/list/slurm-users@lists.schedmd.com/thread/AGJW7AZRL7WQAKAKDHZTKZSAIBBF4YVE/)
- For power-save/cloud nodes, nodes that miss `ResumeTimeout` (default 60 s) are marked DOWN and their jobs are requeued. One user reports jobs killed instead of requeued. — [slurm-users: ResumeTimeout requeue](https://groups.google.com/g/slurm-users/c/A4MlbWSBTpM)

**Buildkite agent**
- "The agent works by polling Buildkite's agent API over HTTPS." "There is no need to forward ports or provide incoming firewall access." It supports Linux, macOS and Windows. — [Buildkite agent v3](https://buildkite.com/docs/agent/v3)
- Configuration:
  - `tags`, for example `"mac,xcode=8"`.
  - `tags-from-host` adds hostname, machine-id and os.
  - `queue`, "the queue the agent will listen to."
  - `spawn` (default 1), "the number of agents to spawn in parallel."
  - `disconnect-after-job` runs exactly one job and then disconnects.
  - `disconnect-after-idle-timeout`.
  - `cancel-signal-timeout` (default 10s before SIGKILL).
  - `ping-mode` (default "auto") "selects available protocols for dispatching work."

  — [Buildkite agent configuration](https://buildkite.com/docs/agent/v3/configuration)
- Liveness: the agent "regularly sends heartbeat updates." If Buildkite "does not receive any heartbeat requests from an agent for three consecutive minutes," the agent "is marked as lost within the next 60 seconds." Exit status `-1` means Buildkite lost contact. Cancel sends `SIGTERM` (configurable), then `SIGKILL` after 10 s. `SIGTERM` to the agent means a graceful disconnect after the current job. `SIGQUIT` means a forced disconnect that cancels the job. — [Buildkite agent lifecycle](https://buildkite.com/docs/agent/lifecycle)

**GitHub Actions self-hosted runners**
- "The self-hosted runner uses an HTTP(S) long poll that opens a connection to GitHub for 50 seconds, and if no response is received, it then times out and creates a new long poll." The connection is outbound on 443 only. Source: GHES 3.13 docs (2024). — [GitHub: communicating with self-hosted runners (GHES 3.13)](https://docs.github.com/en/enterprise-server@3.13/actions/concepts/runners/communicating-with-self-hosted-runners)
- Routing: GitHub matches `runs-on` labels and groups to an "online and idle runner." "If the runner doesn't pick up the job within 60 seconds, the job is re-queued so that a new runner can accept it." A job queued for more than 24 hours fails. OSes: Linux, Windows and macOS on x64. ARM64 is listed as "public preview." — [GitHub self-hosted runners reference](https://docs.github.com/en/actions/reference/runners/self-hosted-runners)
- Limits: "Each job in a workflow can run for up to 5 days of execution time." A job can wait in the queue for 24 hours. A workflow run can last 35 days. — [GitHub Actions limits](https://docs.github.com/en/actions/reference/limits)

**Woodpecker CI agent (Drone fork)**
- The agent connects to the server over gRPC (`WOODPECKER_SERVER`) with a shared secret. Filters apply "every time the agent asks for work," which makes it a pull model. `WOODPECKER_MAX_WORKFLOWS` defaults to 1. Default labels are `platform=os/arch`, `hostname`, `backend` and `repo=*`. Labels are self-reported: "An agent can therefore claim any label it likes." Server-side agent filters win on a key clash. The backends are `docker`, `local` and `kubernetes`. Keepalive timeout defaults to 20s. — [Woodpecker agent config](https://woodpecker-ci.org/docs/administration/configuration/agent)

### Inferences

| System | Dispatch | Capability routing | Liveness | Loss → retry | macOS native | Weight for 2-10 home hosts |
|---|---|---|---|---|---|---|
| Nomad 2.1 | Central leader (eval broker + plan applier); clients pull allocations | Constraints/affinity + driver feasibility; bin-pack score | Client heartbeats, `heartbeat_grace` | Allocation `lost` → replaced; `disconnect` block tunes it | Yes (darwin binaries, raw_exec) | Medium: 1 binary, but a Raft server quorum and a second controller |
| Ray | Distributed per-node + global scheduler | Numeric resources + labels (beta) | GCS heartbeats | Task/actor retry, lineage | Multi-node: Linux only | Medium-high; Python-centric |
| Temporal | Server task queues; workers long-poll | One task queue per capability or per host | Activity heartbeat timeout | Start-To-Close / heartbeat timeout → retry policy | Workers yes (SDK); server unverified | Medium-high: server + persistence DB |
| Celery | Broker queue; workers consume | Named queues (`-Q`) | Broker visibility timeout (Redis 1 h) | Redelivery only with acks_late (+ reject_on_worker_lost) | Python worker (unverified) | Medium: broker + Python stack |
| k8s / k3s | Central scheduler; kubelet watches | nodeSelector/taints/labels | Lease renewTime | 5 min → eviction | No (Linux; Macs need VMs) | High for this use; hides native macOS toolchains |
| SLURM | Central slurmctld | Features/GRES | SlurmdTimeout 300 s | JobRequeue=1 | Unverified (likely no) | High; HPC-oriented |
| Buildkite / GHA / Woodpecker | SaaS or server queue; agent long-polls | Agent tags / `runs-on` labels / filters | Heartbeat; lost after ~3-4 min (Buildkite) | Job exit -1 / re-queue if not picked up | Yes | Low per agent; the model is easy to copy |

- The CI-runner family maps one-to-one onto "evolve coordinator + `evolve worker` agent on each host." Each worker:
  - makes outbound-only connections;
  - has self-declared tags that a coordinator-side filter checks;
  - has N slots (`spawn` / `MAX_WORKFLOWS`);
  - sends heartbeats;
  - has a "lost" state with a defined exit code;
  - handles a cancel signal with a grace period.
- Nomad is the only general-purpose scheduler that runs natively on macOS with low setup cost. It would still become a second source of truth for placement and state, which breaks the "evolve binary is the single controller" constraint. It is better to copy the following from Nomad than to adopt it:
  - the two-step feasibility → ranking pipeline;
  - the plan-applier conflict check;
  - the `disconnect` semantics (`lost_after`, `replace`, `stop_on_client_after`).

### Gaps
- I did not find the exact Kubernetes kubelet Lease renew interval or the default `node-monitor-grace-period` on the fetched pages. The pages truncated, and the fetch model's recollection (about 10 s and 40 s) is unverified.
- I did not verify the SLURM macOS/platform support, `Features`/constraint syntax, or `SlurmdTimeout` text from the official slurm.conf. The page truncated at 100k of 384k characters, and the 300 s default comes only from the mailing list.
- I did not verify these in this session:
  - Nomad's license status (BUSL since 2023, per my training).
  - Temporal server single-binary dev mode or macOS support.
  - Celery's official OS support matrix.
- I did not verify GitHub's auto-removal of offline self-hosted runners (14 days in my training). The fetched pages did not state it.
- I found no first-hand home-lab report that runs a Nomad macOS client with raw_exec.

## Q2. Work stealing vs central queue; lease/visibility-timeout patterns; exactly-once vs at-least-once; idempotency keys

### Takeaway
At this scale (≤10 hosts, ≤10 lanes), a central queue in the coordinator with pull-based workers is enough. Pull ("late binding") already gives the main benefit of work stealing: a free host takes the next item. Every surveyed system delivers at-least-once. Exactly-once is only "observed exactly once" (Temporal), so it must come from idempotency keys plus a lease epoch on every side-effecting write.

### Cited Findings
- Sparrow (SOSP 2013) uses *batch sampling*: "a scheduler places the m tasks in a job on the least loaded of dm randomly selected worker machines (for d > 1)." Its *late binding* delays the choice of worker until the worker is ready, because queue length predicts wait time poorly. Late binding reduces median job response time by up to 45% vs batch sampling alone. Sparrow runs within 12% of an ideal scheduler on 110 machines. — [Sparrow paper (Ousterhout et al., 2013)](https://amplab.cs.berkeley.edu/wp-content/uploads/2013/11/p69-ousterhout.pdf)
- Temporal workers ask for a task "only when [they have] available capacity." This is pull/late binding at the worker. — [Temporal task routing](https://docs.temporal.io/task-routing)
- Ray uses a distributed (per-node + global) scheduler for high throughput, beyond 1.8 M tasks/s. — [Ray paper (2018)](https://arxiv.org/abs/1712.05889)
- Nomad's eval broker guarantees at-least-once delivery of evaluations. Its schedulers are optimistically concurrent, and the leader's plan queue rejects conflicting plans. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- SQS visibility timeout (the lease pattern):
  - The default is 30 s. You can extend it with `ChangeMessageVisibility`, and you should "implement a heartbeat mechanism to periodically extend the visibility timeout."
  - The hard cap is 12 hours from first receipt, and extending does not reset it.
  - Setting the timeout to 0 releases the message at once.
  - Messages that are not deleted before expiry become visible again. Use a DLQ for repeated failures.
  - "There's no absolute guarantee that a message won't be delivered more than once during the visibility timeout period."

  — [SQS visibility timeout](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/sqs-visibility-timeout.html)
- Temporal guarantees an Activity "will be observed as completed exactly once," but "the Activity may be executed multiple times." "You can use a combination of the Workflow Run ID and the Activity ID as an idempotency key." "Your operation should either complete within a few minutes or it should heartbeat." — [Temporal activity definition](https://docs.temporal.io/activity-definition)
- In Celery, ack-early (the default) means a crashed task is not re-run. `acks_late` means it can re-run, so make tasks idempotent. — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html)
- Celery Redis lease pitfall: work longer than the visibility timeout is redelivered "again and again in a loop." — [Celery Redis broker](https://docs.celeryq.dev/en/stable/getting-started/backends-and-brokers/redis.html)
- GitHub runner assignment works like a short lease. If the runner does not pick up an assigned job within 60 s, the job is re-queued. — [GitHub self-hosted runners reference](https://docs.github.com/en/actions/reference/runners/self-hosted-runners)

### Inferences
- **Copy this lease design for evolve.** The coordinator holds a durable queue (it can live in the existing state files or an embedded DB).
  - A worker `claim` returns a lease with an `item_id`, a monotonic `lease_epoch` and a `lease_deadline`.
  - The worker calls `renew` (a heartbeat, which can carry progress, as in Temporal) every T/3.
  - Expiry returns the item to the queue with `attempt+1`. After K attempts the item goes to a DLQ-style "held" state.
  - `release(0)` gives the item back at once, like SQS visibility 0.
- **Two timeouts.** Use a short heartbeat timeout (for example 60-90 s) to detect host loss fast, and a separate hard per-attempt ceiling (Start-To-Close) for runaway work. Do not reuse one long visibility timeout for both. That is the Celery 1-hour redelivery trap.
- **Fencing.** Every write a worker sends back (artifacts, ship requests, ledger entries) carries `lease_epoch`. The coordinator rejects stale epochs, so a "zombie" worker on a partitioned host cannot ship after a replacement has started. This is a standard fencing-token pattern. I took it from general distributed-systems practice, not from a source fetched here.
- **Idempotency key.** Use `cycle_id + phase + attempt-independent step id` (the analogue of Temporal's RunID+ActivityID), so a retried phase re-uses or overwrites its own outputs instead of duplicating commits.
- **Work stealing (peer-to-peer) is not justified.** With ≤10 hosts, a central queue is not a throughput bottleneck. Ray and Sparrow-style decentralisation solves problems at 10^5-10^6 tasks/s. Pull-based claiming already lets fast hosts take more work.

### Gaps
- I could not fetch the Borg (EuroSys 2015) or "Borg, Omega, and Kubernetes" (ACM Queue 2016) papers (HTTP 403). Their points on Borgmaster→Borglet polling, shared-state (Omega) vs monolithic scheduling, and labels are therefore unsourced here.
- I fetched no source on classic work-stealing (Blumofe-Leiserson / Cilk / Go runtime).

## Q3. Admission and fairness across hosts with different capacity; slot/CPU-token accounting; bin packing; avoiding a straggler host

### Takeaway
All the surveyed systems use the same two parts. Hard constraints (labels/feasibility) say which hosts may run a job. Numeric resource accounting (slots/CPU/custom resources) says whether a host has room now. Ranking (bin-pack or spread) picks among the hosts that pass. Stragglers are handled by speculative backup copies of idempotent work, not by smarter placement alone.

### Cited Findings
- Ray separates *feasible* nodes (total capacity) from *available* nodes (free now). Infeasible work waits for a node to join. Ray recommends custom resources for numeric scheduling and labels for selection. — [Ray scheduling](https://docs.ray.io/en/latest/ray-core/scheduling/index.html)
- Ray's DEFAULT strategy treats nodes below 50% utilization (`RAY_scheduler_spread_threshold`) as equal and picks randomly among the top-k. This avoids herding onto one "best" node. — [Ray scheduling](https://docs.ray.io/en/latest/ray-core/scheduling/index.html)
- Nomad ranks feasible nodes "primarily based on bin packing," with an automatic anti-affinity for same-group instances. — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)
- Slot accounting per agent: Buildkite `spawn` (default 1; `--spawn-per-cpu` exists) and Woodpecker `WOODPECKER_MAX_WORKFLOWS` (default 1). — [Buildkite agent configuration](https://buildkite.com/docs/agent/v3/configuration); [Woodpecker agent config](https://woodpecker-ci.org/docs/administration/configuration/agent)
- Temporal workers pull only when they have capacity, so admission happens at the worker. — [Temporal task routing](https://docs.temporal.io/task-routing)
- Sparrow's batch sampling + late binding place work on the least-loaded of d·m probed workers and delay the binding until a worker is free. Queue length alone is a poor predictor of wait. — [Sparrow paper (2013)](https://amplab.cs.berkeley.edu/wp-content/uploads/2013/11/p69-ousterhout.pdf)
- Stragglers: when a node is "available but is performing poorly," MapReduce runs a speculative "backup task" on another machine, and the first copy to finish wins. Google reported that speculative execution can improve job response times by 44%. This figure is a secondary citation in the LATE report (2009). The LATE work targets *heterogeneous* clusters specifically. — [Zaharia et al., LATE tech report EECS-2009-183](https://www2.eecs.berkeley.edu/Pubs/TechRpts/2009/EECS-2009-183.pdf); [CMU straggler replication paper](https://www.andrew.cmu.edu/user/gaurij/18-847F-Readings/straggler_rep.pdf)
- Celery advises routing long-running and short-running tasks to dedicated workers. — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html)

### Inferences
- **Per-host capacity vector.** Each worker registers a capacity vector:
  - `lane_slots` (concurrent LLM lanes; bounded by RAM, tmux and the CLI rate limits, not by cores);
  - `cpu_tokens` (≈ cores; a `go test ./...` job with `GOFLAGS=-p=4` takes 4 tokens);
  - `mem_gb`;
  - labels (`os=darwin|linux`, `arch`, `has=claude,agy,go1.x`, `xcode`).

  The coordinator admits a job only if the labels match *and* the free tokens are enough. This is Ray's feasible/available split.
- **Pack vs spread.** For LLM lanes, use *spread* (Ray-style random among under-threshold hosts), so one host's network or CLI quota does not hold every lane. For CPU test jobs, use *pack* only up to the token cap, to leave whole hosts free for big suites.
- **Straggler policy.**
  - Use speculative duplicates (MapReduce/LATE) only for idempotent, cheap-to-repeat CPU jobs (test shards, lint). The first result wins, and the coordinator cancels the loser through its lease.
  - Never duplicate an LLM lane, because of cost and non-idempotent side effects.
  - For lanes, track per-host throughput (EWMA of phase duration) and down-rank slow hosts near the end of a wave, when a lane started late would finish last.
- **Fairness across hosts.** Because workers pull, a fast host naturally claims more. The coordinator only needs per-host caps, plus a per-wave limit so one host cannot claim all lanes when its CLI quota is shared.

### Gaps
- I found no source in this session on DRF (Dominant Resource Fairness) or SLURM fair-share, which matter when more than one resource type is contended.
- I could not fetch "The Tail at Scale" (Dean & Barroso, CACM 2013) (HTTP 403). The hedged/tied request details are unsourced here.
- I could not verify the 44% MapReduce figure against the original 2004 OSDI paper. It is cited only second-hand.

## Q4. Running long-lived interactive processes (tmux sessions running an LLM CLI for 10-60 min) as scheduled jobs

### Takeaway
None of the systems model "interactive tmux session" as a first-class job type. The ones that handle 10-60 minute jobs well are:
- CI agents: Buildkite (cancel signal, then SIGKILL, plus lost detection) and GitHub runners (5-day job cap).
- Temporal: activities with short heartbeat timeouts and progress payloads.
- Nomad: batch jobs via raw_exec, with a known process-group leak risk.

The worker must supervise the tmux server itself, because tmux detaches from the launching process.

### Cited Findings
- Temporal: "For Activities, your operation should either complete within a few minutes or it should heartbeat." Use "a relatively short Heartbeat Timeout and a frequent Heartbeat." A heartbeat payload lets a retried attempt resume from the saved progress. — [Temporal activity definition](https://docs.temporal.io/activity-definition); [Temporal: detecting activity failures](https://docs.temporal.io/encyclopedia/detecting-activity-failures)
- GitHub self-hosted jobs can run "up to 5 days of execution time." — [GitHub Actions limits](https://docs.github.com/en/actions/reference/limits)
- Buildkite job cancellation sends `cancel-signal` (SIGTERM by default) and then SIGKILL after `cancel-signal-timeout` (10 s). An agent with no heartbeat for 3 minutes is marked lost, and its job exits `-1`. — [Buildkite agent lifecycle](https://buildkite.com/docs/agent/lifecycle); [Buildkite agent configuration](https://buildkite.com/docs/agent/v3/configuration)
- Nomad raw_exec warning: "If the launched process creates a new process group, it is possible that Nomad will leak processes on shutdown." Only cgroups (Linux) prevent this. — [Nomad raw_exec](https://developer.hashicorp.com/nomad/docs/drivers/raw_exec)
- Nomad `stop_on_client_after`: a disconnected client stops its own allocations after the set time. — [Nomad: disconnect block](https://developer.hashicorp.com/nomad/docs/job-specification/disconnect)
- Celery discourages long tasks ("better to split the problem up into many small tasks"). Its Redis visibility timeout (1 h default) redelivers long unacked tasks. — [Celery tasks guide](https://docs.celeryq.dev/en/stable/userguide/tasks.html); [Celery Redis broker](https://docs.celeryq.dev/en/stable/getting-started/backends-and-brokers/redis.html)
- SQS caps total invisibility at 12 hours, even with extension. — [SQS visibility timeout](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/SQSDeveloperGuide/sqs-visibility-timeout.html)

### Inferences
- **The tmux mismatch.** `tmux new-session -d` forks a tmux server into its own process group and returns at once. A generic scheduler (Nomad raw_exec, a CI step) would see the task "finish," or leak the server on cancel. Run the session under a worker-side supervisor (the `evolve worker`) that:
  - creates the session;
  - polls pane liveness and the CLI's state files;
  - sends a lease `renew` with progress (current phase, last artifact, token spend) every 20-30 s;
  - on cancel or lease loss, runs `tmux kill-session` and kills the process group, with a SIGTERM → grace → SIGKILL ladder copied from Buildkite.
- **Self-fencing on partition.** If the worker cannot renew its lease for longer than the lease TTL, it kills its own tmux sessions. This mirrors Nomad's `stop_on_client_after` and prevents two copies of one lane running after the coordinator re-queues it.
- **Resume over restart.** Store per-phase checkpoints (the heartbeat-details idea) so a re-queued lane can resume at its last completed phase (scout/triage/tdd/build/audit) on another host, instead of starting the cycle again.
- **Scheduler choice.** Of the off-the-shelf systems, Temporal's activity model fits "long LLM session with progress heartbeats" best. Buildkite/GitHub fit "long job with cancel semantics" best. Celery and SQS-style brokers with fixed visibility windows fit worst.

### Gaps
- I found no source that documents a scheduler running tmux-based interactive sessions as jobs, or any experience report on it.
- I did not verify how Nomad raw_exec on macOS supervises children without cgroups (launchd interaction).

## Q5. Minimal designs: single-binary coordinator with pull-based workers (Buildkite agent, GitHub runner protocol, Drone/Woodpecker agents)

### Takeaway
The lightest proven shape has four parts:
- one coordinator process that holds the queue and state;
- one agent binary per host that dials *out*, long-polls (about 50 s) or holds a gRPC stream, and claims work by tags or labels;
- heartbeats, with a "lost" threshold of a few minutes;
- coordinator-side filters, because self-reported labels cannot be trusted.

This fits "`evolve` is the only controller": the same Go binary runs as `evolve coordinator` on the main Mac and as `evolve worker` on each additional host.

### Cited Findings
- GitHub runner: an outbound HTTPS long poll held for 50 s and then renewed. No inbound connections are needed. Label/group matching goes to an online, idle runner. A job is re-queued if not picked up in 60 s. Source: GHES 3.13 docs (2024). — [GitHub: communicating with self-hosted runners (GHES 3.13)](https://docs.github.com/en/enterprise-server@3.13/actions/concepts/runners/communicating-with-self-hosted-runners); [GitHub self-hosted runners reference](https://docs.github.com/en/actions/reference/runners/self-hosted-runners)
- Buildkite agent: polls the agent API over HTTPS with no inbound ports. Configuration includes tags (`mac,xcode=8`), `tags-from-host` (hostname, machine-id, os), queue, `spawn` N, `disconnect-after-job` (ephemeral mode), and `ping-mode` to select dispatch protocols. The agent is marked lost after 3 minutes without heartbeat. — [Buildkite agent v3](https://buildkite.com/docs/agent/v3); [Buildkite agent configuration](https://buildkite.com/docs/agent/v3/configuration); [Buildkite agent lifecycle](https://buildkite.com/docs/agent/lifecycle)
- Woodpecker agent:
  - connects over gRPC with a shared secret and "asks for work";
  - `MAX_WORKFLOWS` gives its parallel slots;
  - its auto labels are `platform=os/arch`, `hostname` and `backend`;
  - "An agent can therefore claim any label it likes," so server-side filters override reported labels;
  - its keepalive timeout is 20 s;
  - it offers a `local` (no-container) backend.

  — [Woodpecker agent config](https://woodpecker-ci.org/docs/administration/configuration/agent)
- Temporal: capability routing by separate queues, and host pinning by per-worker task queues. — [Temporal task routing](https://docs.temporal.io/task-routing)
- Nomad: the leader-side plan applier rejects conflicting placements from parallel schedulers (optimistic concurrency). — [Nomad: How scheduling works](https://developer.hashicorp.com/nomad/docs/concepts/scheduling/how-scheduling-works)

### Inferences
**What a minimal evolve coordinator+worker should copy, ranked:**
1. **Pull, outbound-only workers** (GitHub, Buildkite, Woodpecker). Use HTTP long-poll (about 30-50 s) or one gRPC bidi stream per worker over Tailscale/WireGuard or mTLS. No inbound ports on workers, and NAT-friendly, so MacBooks that sleep or roam just reconnect.
2. **Registration with a capability vector + labels** (Buildkite tags-from-host, Woodpecker platform label, Ray numeric resources).
   - Use os/arch/hostname from the host.
   - Use tool probes (`claude --version`, `go version`).
   - The coordinator applies filters, as in Woodpecker, so a misconfigured worker cannot claim a `darwin`-only job.
3. **Lease-based claim** (SQS/Temporal) with a heartbeat renewal and a progress payload.
   - Use a short heartbeat TTL (about 60-90 s; Buildkite uses 3 min) and a separate hard attempt ceiling.
   - Use `lease_epoch` fencing on every result write.
   - Retry is at-least-once with a max-attempts → hold state.
4. **"Lost" semantics with a defined exit code** (Buildkite `-1`) and a `disconnect`-style policy per job class (Nomad):
   - CPU jobs: replace at once.
   - LLM lanes: wait `lost_after` (for example 5 min) for a reconnect before you replace them, because a sleeping MacBook often comes back.
   - Worker side: `stop_on_client_after` self-fencing.
5. **Per-host slots** (`spawn` / `MAX_WORKFLOWS`) plus CPU tokens, and admission at claim time (feasible vs available).
6. **Ephemeral mode** (`disconnect-after-job`) for untrusted or experimental hosts, and a graceful drain (SIGTERM = finish the current job, SIGQUIT = cancel), copied from Buildkite.
7. **Single writer for main-tree writes.** Workers return artifacts and patches. Only the coordinator ships. This keeps the existing landing and gate invariants on one host, mirroring Nomad's single plan applier.

**What not to copy:**
- The Raft server quorum (Nomad/k8s), and an external broker (Celery: Redis/RabbitMQ) or DB (Temporal persistence). A single coordinator with a local durable store is acceptable for a home lab. Its failure stops scheduling but not running work, provided workers keep running and re-attach on coordinator restart.
- k3s/Ray clusters: both are Linux-only for multi-node. Macs would need Lima VMs, which hide the native macOS toolchains the LLM CLIs and Xcode need.

### Gaps
- I did not read the GitHub runner's open-source protocol (actions/runner: the broker and session messages) or the Buildkite agent's streaming "ping-mode" protocol details. They would show how each handles reconnect after laptop sleep.
- I found no home-lab or small-team experience report of a custom single-binary coordinator with pull workers across mixed macOS/Linux hosts.
- I did not research Drone's (pre-Woodpecker) agent protocol separately. Woodpecker is a Drone fork and stands in for it here.
