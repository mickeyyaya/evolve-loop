# Merge queues and merge trains: concurrency without a global stop

Research date: 2026-11-27. Vendor docs were fetched live on that date, so they show the current state. Dated sources (blog posts, papers) are marked with their year. Facts from 2019 are marked OLDER.

## Q1. How does each system run many batches or speculative builds at once, handle a failed batch, keep main green, and does any step need a global stop?

### Takeaway
Every production merge queue uses the same core pattern. Queued change N is tested speculatively as "main + all changes ahead of N + N". Up to K of these builds run in parallel, where K is a configurable concurrency cap (GitHub 1–100, GitLab 20 by default, a Zuul window that starts at 20). Main only fast-forwards in queue order, after the build for that prefix passes. A failure ejects one change, and the system cancels and rebuilds only the speculative builds that included it. No system needs a global stop for normal landing. The global resets they do have are manual operator actions, such as jump-the-queue, merge-immediately or reset-queue. Each one invalidates every in-flight speculation, and each doc says it is expensive.

### Cited Findings

**GitHub merge queue (current docs)**
- The queue builds a "merge group" for each PR: the latest base branch, plus the changes of the PRs ahead of it, plus the PR. Each group runs as a temporary branch. Merges are FIFO, and nothing reaches the base branch until the required checks pass — [GitHub Docs: Managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- "Build concurrency" ranges from 1 to 100. It sets "the maximum number of `merge_group` webhooks to dispatch", which throttles "the total amount of concurrent CI builds" — [GitHub Docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- The minimum and maximum group size ("merge limits") each range from 1 to 100. A wait time lets a smaller group merge when the queue does not fill. "Merge limits do not combine `merge_group` builds." They only control how many passed groups go to the base branch in one merge — [GitHub Docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- On failure, the PR is removed and later groups are recreated without it. In the doc's example, `main/pr-2` is rebuilt from the base branch plus #2 only. A PR is also removed for a CI timeout ("status check timeout"), a conflict with the base branch, a user request, or a branch protection failure — [GitHub Docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- When "Only merge non-failing pull requests" is disabled, a PR that failed can still merge if a later group that includes it passes. The later pass covers the combined changes. This tolerates flaky tests at the cost of per-PR certainty — [GitHub Docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- Global-reset analogue: "jump to front" causes "a full rebuild of all in-progress pull requests" because it "introduces a break in the commit graph" — [GitHub Docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)

**GitLab merge trains (current docs; mention GitLab 19.3)**
- "Each merge train can run a maximum of 20 pipelines in parallel." 20 is the default. A limit of 1 means sequential merging. The number of queued MRs is unlimited. The project value cannot exceed the instance limit — [GitLab Docs: Merge trains](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- The pipelines test cumulative states (A+target, A+B+target, A+B+C+target) and all run in parallel. An MR merges only after its own pipeline passes and every MR ahead of it has merged — [GitLab Docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- On failure, the MR is removed. The pipelines behind it are cancelled and restarted without it: if B fails, C is retested as A+C. A failed train pipeline cannot be retried, because its merged result is out of date — [GitLab Docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- Global-reset analogue: "Merge immediately" cancels all train pipelines and starts a new train in which every MR gets a new pipeline. The doc warns: "Merging immediately can use a lot of CI/CD resources." An experimental "merge immediately without restarting" (`skip_merge_train=true`) cancels nothing, but its changes "are not verified against any of the other merge requests in the train" — [GitLab Docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- Merge train enforcement (GitLab 19.3+) forces every merge through the train. Its levels are "Allow bypass" (default), "Enforce for all users" and "Enforce with Owner override". Under enforcement, the APIs reject direct merges — [GitLab Docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)

**Mergify (current docs)**
- Parallel (speculative) checks build temporary batch PRs (#1), (#1+#2), (#1+#2+#3) and run CI on them in parallel. Merges happen in queue order, so a check that passes early waits for the checks ahead of it — [Mergify Docs: Parallel checks](https://docs.mergify.com/merge-queue/parallel-checks/)
- `max_parallel_checks` (example value 3) caps the speculative checks. `batch_size` can be fixed or dynamic (example `min: 1`, `max: 10`): the queue keeps batches at the minimum while the queue is light and grows them toward the maximum when it backs up — [Mergify Docs: Parallel checks](https://docs.mergify.com/merge-queue/parallel-checks/)
- Failure handling: a failing PR "leaves the queue right away, without waiting for the checks ahead of it". Checks stacked on top of it are cancelled and restart without it. If a batch fails, Mergify "splits the batch to isolate the culprit, removes it, and continues processing" — [Mergify Docs: Parallel checks](https://docs.mergify.com/merge-queue/parallel-checks/)
- Three queue modes. **Serial** (default): one ordered pipeline, so unrelated PRs wait. **Parallel**: requires scopes, and "Batches that share no scope run at the same time". **Isolated**: "never tests pull requests against each other", "A failure in one batch never blocks any other", and requires `max_parallel_checks` > 1 — [Mergify Docs: Queue modes](https://docs.mergify.com/merge-queue/queue-modes)
- Strict branch protection limits the whole queue to one check at a time. Fast-forward merge is not supported in parallel or isolated mode — [Mergify Docs: Queue modes](https://docs.mergify.com/merge-queue/queue-modes)

**Aviator MergeQueue (current docs)**
- Parallel mode (Pro plan) "runs builds optimistically in parallel". Each newly queued PR gets a Draft PR that contains every queued PR ahead of it plus itself. The setting "Max bot builds in parallel" caps them; when the cap is reached, queuing pauses until a Draft closes — [Aviator Docs: Parallel mode](https://docs.aviator.co/mergequeue/concepts/parallel-mode)
- When a Draft's CI passes, the Draft is closed unmerged and the original PR is merged. When the Draft at the top of the queue fails, the bot closes all later Drafts and restarts the queue without the failing PR — [Aviator Docs: Parallel mode](https://docs.aviator.co/mergequeue/concepts/parallel-mode)
- Eventual-consistency shortcut: if Draft #3's CI is stuck but Draft #5 (which includes #3's changes) passes, the bot merges the PRs covered by the passing Draft. "Dequeue stuck PR after (mins)" times out a stuck PR and resets the queue — [Aviator Docs: Parallel mode](https://docs.aviator.co/mergequeue/concepts/parallel-mode)
- Local barrier: a "Block further bot builds" label stops Drafts from being built on top of one PR until it merges or dequeues. Global resets: a "Reset Queue" button closes all Drafts and requeues everything, and "skip the line" resets all parallel PRs — [Aviator Docs: Parallel mode](https://docs.aviator.co/mergequeue/concepts/parallel-mode)

**Graphite merge queue (current docs)**
- The queue is stack-aware: it can "process and validate the entire stack in parallel". With fast-forward merge on, CI runs on all PRs of a stack in parallel — [Graphite Docs: Merge queue](https://graphite.com/docs/graphite-merge-queue); [Graphite Docs: Optimizations](https://graphite.com/docs/merge-queue-optimizations)
- Parallel CI: "Concurrency ... determines the number of stacks to run CI for in parallel." Sizing guidance: 30-minute CI and 3 PRs per 30 minutes gives 3 concurrent runs. Start lower if tests are flaky — [Graphite Docs: Optimizations](https://graphite.com/docs/merge-queue-optimizations)
- A failing stack is evicted and the speculative runs that included it are cancelled. Batching (private beta) isolates a culprit with one of two strategies: "full parallel isolation" (default, checks every stack in parallel) or bisection ("fewer CI runs"). Stacks that pass are put back in the queue automatically — [Graphite Docs: Optimizations](https://graphite.com/docs/merge-queue-optimizations)

**Zuul (OpenStack gating; current docs)**
- The dependent pipeline manager speculatively assumes that changes ahead will pass and runs the jobs for every queued change in parallel. For A–E, the jobs for C test A+B+C. If C fails, Zuul merges A and B, drops C, and retests D on the branch tip and E on D — [Zuul Docs: Project gating](https://zuul-ci.org/docs/zuul/latest/gating.html)
- Window: jobs start only for changes within the window at the head of the queue. "By default the window starts at twenty". It grows by one after each merge and halves after each failure (TCP-like AIMD). A floor guarantees some parallelism and an optional ceiling caps resource use. Each project queue has its own window. Independent pipelines have unlimited windows, and serial pipelines have a window of 1 — [Zuul Docs: Project gating](https://zuul-ci.org/docs/zuul/latest/gating.html)
- A dependent pipeline can have several shared queues "so unrelated projects don't interfere with each other" — [Zuul Docs: Project gating](https://zuul-ci.org/docs/zuul/latest/gating.html)

**Bors-NG (OLDER; archived 2024-04-04)**
- Bors merges main with all PRs of a batch into one commit and pushes it to `staging`. Main fast-forwards to staging when the build passes, and "Then it goes on to the next one". This is one batch in flight, sequential — [bors-ng README](https://github.com/bors-ng/bors-ng)
- On failure, bors "splits the batch into two batches, and pushes those to the queue" (bisection). A batch of one PR goes back to its author — [bors-ng README](https://github.com/bors-ng/bors-ng)
- Options: `max_batch_size`; PRs of different priority "are never batched together"; `bors single on` turns off batching for one PR — [Bors documentation](https://bors.tech/documentation/)
- Status: the repository "was archived by the owner on Apr 4, 2024", and the public instance "is being phased out in favor of GitHub Merge Queues" — [bors-ng README](https://github.com/bors-ng/bors-ng); [Bors documentation](https://bors.tech/documentation/)

**Uber SubmitQueue (OLDER: EuroSys 2019; updated in a 2025 paper)**
- Components: a planner engine, a speculation engine and a build controller. The planner regularly asks the speculation engine for the builds most likely to succeed and runs them in parallel. It stops running builds that drop out of the new schedule, and commits changes once it is safe to do so — [The Morning Paper summary, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- The speculation engine builds a "binary decision tree, called a speculation tree, annotated with prediction probabilities for each edge". Independent changes turn the tree into a speculation graph, so that independent changes can commit in parallel — [The Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- The success predictor is a logistic regression with about 100 features and a reported 97% accuracy — [The Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- 2025 update: the greedy best-first depth-wise traversal was replaced by a level-order traversal that explores several nodes per change. It adds an NGBoost build-time predictor and a minimum speculation threshold. The update still does not batch; batching is listed as future work — [Uber, "CI at Scale: Lean, Green, and Fast", arXiv 2501.03440 (Jan 2025)](https://arxiv.org/html/2501.03440v1)
- Paper: EuroSys 2019 (Dresden). DOI 10.1145/3302424.3303970 — [Uber research page](https://www.uber.com/blog/research/keeping-master-green-at-scale); [paper PDF mirror](https://lethain.com/static/blog/2019/eurosys19uber.pdf)

**Shopify Merge Queue v2 (OLDER: Nov 14, 2019)**
- Batches were sized to one deploy, with a chosen size of 8. "At any given time, we run CI on 3 batches worth of pull requests in the queue." PRs merge into a "predictive branch", a possible future master. A reconciliation algorithm discards obsolete merge commits and creates missing ones — [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)
- Flake tolerance: a PR is removed only on its fourth consecutive failure (tolerance 3). At an assumed 25% flake rate, this cuts false positives from 25% to 0.39% — [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)
- A queue "lock" (a deploy freeze) is a global stop for merges, but CI keeps running on queued PRs during the lock, so they merge right after unlock. `/shipit --emergency` bypasses the queue with an audit trail — [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)

**Chromium CQ / LUCI CV (current docs)**
- CV replaces CQDaemon and also does CL submission — [LUCI CV README](https://chromium.googlesource.com/infra/luci/luci-go/+show/da875618eaaa/cv/README.md)
- The CQ docs describe no serial queue and no speculative stacking. Each CL's run checks for "new regressions". Failing suites are rerun "without the CL", and a failure that also happens without the CL is ignored as broken or flaky on tip of tree — [Chromium docs: CQ](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)
- Build reuse: on `main`, a passing build can be reused within "a 1300-commit reuse window" (24 hours on milestone branches) — [Chromium docs: CQ](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)
- Global stop: tree status checks. CQ does not commit when the tree is closed, unless a CL has `No-Tree-Checks: true` ("the CQ will commit a CL even if the tree is closed"). `Ignore-Freeze: true` bypasses a prod freeze — [Chromium docs: CQ](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)

### Inferences
- Common invariant: main moves only by fast-forward to a prefix of the queue whose combined state has passed. Builds for later prefixes run in parallel and are never treated as ground truth until every change ahead of them has landed. This invariant is what removes the need for a "wave boundary". Landing is a per-prefix event, not an "all lanes idle" event.
- Failure blast radius differs. Linear trains (GitHub, GitLab, Aviator, Mergify serial, Zuul) cancel and rebuild every speculation behind the failed change. Partitioned modes (Mergify parallel or isolated, Aviator affected targets, SubmitQueue's speculation graph) confine the rebuild to the changes that share a scope or target.
- Every global reset in these systems comes from a human override (jump the queue, merge immediately, reset queue, tree closure, deploy lock). None comes from routine landing. Shopify's lock shows a useful middle ground: merges stop, but speculative CI continues, so the queue drains quickly after unlock.
- Zuul's adaptive window (+1 on success, halve on failure) is the only published mechanism that tunes concurrency automatically from the failure rate. It fits a pool of at most 5 lanes, where a wasted rebuild is expensive.
- Chromium shows an alternative design with no queue: each CL is verified against a recent tip and submitted directly, and "the tree is green" is enforced afterwards by tree closure (a global stop) instead of before merge.

### Gaps
- GitHub gives no default for build concurrency, merge limits or timeout. Aviator gives no default for "max bot builds in parallel".
- No public source says how LUCI CV orders or batches submissions. The internal design doc (go/luci-cv-design) is not public.
- SubmitQueue's 2019 per-baseline turnaround numbers appear only in figures in the paper. The summary I read does not state them as numbers.

## Q2. How do they partition by affected targets or code ownership, and how do they detect conflicts before a test run?

### Takeaway
Partitioning always depends on a declared or computed footprint per change: file patterns, build-system affected targets, or project membership. Changes with disjoint footprints go into independent queues that never block or rebuild each other. A change that spans several partitions is tested on top of the head of every partition it touches. "Conflict" means a shared build target or scope, not a textual git conflict. It is computed before the test run from the build graph (Uber, Aviator via bazel-diff or Nx) or from path globs (Mergify).

### Cited Findings
- Uber's conflict analyzer: "two changes conflict if they both affect a common set of build targets". Each target has a Merkle-like hash of its current state — [The Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- In Uber's 2025 version, a target analyzer finds conflicts, and the Enumerator uses them to prune speculations and find independent changes that can build in parallel — [arXiv 2501.03440](https://arxiv.org/html/2501.03440v1)
- Aviator affected targets: the monorepo splits into "logically independent queues". PRs with no overlapping targets are tested and merged independently, in any order. PRs whose targets overlap are "optimistically stack[ed]" as in parallel mode — [Aviator Docs: Affected targets](https://docs.aviator.co/mergequeue/concepts/affected-targets)
- Aviator does not compute targets. Teams post them to the Aviator API: bazel-diff for Bazel, `nx show projects --affected` for Nx, or top-level folders, all relative to the merge base on main. Targets are free-form strings, with up to 1,000,000 unique targets per account. If all PRs declare the same targets, the behavior "boils down to parallel mode" — [Aviator Docs: Affected targets](https://docs.aviator.co/mergequeue/concepts/affected-targets)
- Mergify scopes are defined "using either file patterns or data emitted by your build system" (Nx, Bazel, Turborepo, Pants, through `gha-mergify-ci`). File-pattern scopes are evaluated by Mergify itself — [Mergify Docs: Monorepo](https://docs.mergify.com/merge-queue/monorepo)
- In Mergify parallel mode, scopes are "independent queues that don't wait on each other", and "A failure in one scope queue does not block unrelated scope queues". A batch that touches several scopes "takes a parent in each of them and is tested on top of all of them". It still gets one batch and one CI run. `scopes.capacities` sets a sub-limit per scope inside the global `max_parallel_checks` ceiling — [Mergify Docs: Queue modes](https://docs.mergify.com/merge-queue/queue-modes)
- Mergify "Direct Merge": if the base branch moved only in scopes a PR does not touch, the PR merges at once with no queue CI run — [Mergify Docs: Monorepo](https://docs.mergify.com/merge-queue/monorepo)
- Mergify's older partition rules: each partition runs its own queue in parallel. A PR that matches no partition goes into all partitions, and a PR in several partitions must pass all of them. A `fallback_partition` catches unmatched PRs — [Mergify blog: Partition rules](https://articles.mergify.com/announcing-our-monorepo-feature-partition-rules/) (I could not confirm whether partitions are deprecated in favour of scopes; the docs URL for partitions returned 404 on 2026-11-27.)
- Zuul partitions by project: one dependent pipeline can have several shared queues so unrelated projects do not interfere. Each queue has its own window. A change with `Depends-On` dependencies in a different queue cannot be enqueued with them, and must wait until the first change merges — [Zuul Docs: Project gating](https://zuul-ci.org/docs/zuul/latest/gating.html)
- Chromium partitions verification, not landing: builders trigger by directory through `location_regexp`, so a CL runs only the builders for the paths it touches — [Chromium docs: CQ](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)

### Inferences
- In evolve-loop terms, a lane's footprint is its changed paths or packages. With per-scope queues, a lane that touches `docs/` never waits for or rebuilds with a lane in `internal/pipeline/`. A cross-scope lane becomes a join node and is tested on the heads of every scope it touches (the Mergify multi-parent model).
- Footprint accuracy is the safety dial. An under-declared footprint lets two conflicting changes land "independently" and can break main. Aviator puts this risk on the user. Uber reduces it with build-graph hashes. A conservative fallback ("no match goes into all partitions") keeps the safety.
- Conflicts are found before testing by intersecting footprints. Textual git conflicts show up when the speculative merge commit is created, and every system ejects the change at that point (for example, GitHub's "conflicts with the base branch" removal reason).

### Gaps
- No source describes how Mergify or Aviator handle a footprint that changes while the PR is queued (a new commit), beyond Aviator's instruction to re-post targets "every time a new commit is added".
- Graphite's docs describe no path-based partitions.

## Q3. What throughput, latency or CI-cost numbers have they published?

### Takeaway
There are few hard numbers, and most come from Uber. A single serial queue does not scale. 1,000 changes a day with 30-minute builds would give the last change a turnaround of more than 20 days. Speculation with conflict analysis keeps main green. Uber's 2024 rewrite cut CI resource use by about 53% and P95 wait by 37%. Vendor figures (Graphite 1.5x–2.5x, Mergify's 6 PRs in 10 minutes against about an hour) are marketing-grade, or worked examples rather than measurements.

### Cited Findings
- Uber (OLDER, 2019): before SubmitQueue, the iOS mainline was green 52% of the time. After it, mainlines stayed green at all times. With 16 concurrent, possibly conflicting changes, the probability of a problem is about 40%. Builds take about 30–60 minutes in isolation — [The Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- Uber (OLDER, 2019): a single queue at 1,000 changes a day with 30-minute builds would give the last enqueued change a turnaround of more than 20 days. Optimistic execution has "high failure rates" because one failure aborts many builds. SubmitQueue stays within 1.2x of an Oracle with perfect predictions (n changes per hour on n workers) — [The Morning Paper, 2019](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- Uber (2025 paper, data from May to September 2024, rollout on July 22, 2024): about 53% lower CI resource use (abstract), 44% fewer CPU hours, 37% lower P95 wait. Per repo: Go P95 wait 33.69 to 18.64 min, iOS 14.86 to 9.91 min, Android 25.36 to 17.33 min. Builds per change: Go 3.39 to 1.85, iOS 4.93 to 2.57, Android 5.43 to 1.96. Before the rollout the range was 3–6. Scale: more than 4,000 engineers, 6 monorepos, "tens of thousands of changes each month" — [arXiv 2501.03440](https://arxiv.org/html/2501.03440v1); [Uber blog: Slashing CI costs](https://www.uber.com/en-UG/blog/slashing-ci-costs-at-uber)
- Graphite: "Customers have seen up to 2.5x faster merges". Companies that use Parallel CI saw 1.5x faster merges overall, a 33% lower p95 and a 26% lower p75 — [Graphite Docs: Optimizations](https://graphite.com/docs/merge-queue-optimizations)
- Shopify and Graphite: Shopify reportedly had P90 merge times of 693 minutes before partnering with Graphite. This figure comes from search snippets of a Graphite customer page, which returned 404 when fetched, so treat it as unverified — [Graphite customer page (404 on fetch)](https://graphite.com/customer/shopify-merge-queu)
- Mergify worked example (a model, not a measurement): `batch_size: 3` with `max_parallel_checks: 2`, 7 PRs and a 10-minute CI. The first 6 merge in 10 minutes, against about an hour sequentially. Their calculator compares CI success ratio with planned CI usage: under 100% favours batching, over 100% favours parallel checks — [Mergify Docs: Parallel checks](https://docs.mergify.com/merge-queue/parallel-checks/)
- Shopify (OLDER, 2019): about 400 commits a day to master and about 40 deploys a day. The largest v1 backlog was "upwards of 50 pull requests". A flake tolerance of 3 cuts false-positive ejection from 25% to 0.39% at an assumed 25% flake rate — [Shopify Engineering, 2019](https://shopify.engineering/successfully-merging-work-1000-developers)

### Inferences
- The speculative CI cost is roughly (builds per landed change) × (build cost). Uber's ratio fell from 3–6 to about 2 when they pruned low-probability speculations with a success threshold. With 5 lanes, full linear speculation costs at most 5 builds per round. Uber's data suggests pruning by success probability (or by conflict) saves about half of that.
- Flake tolerance matters as much as concurrency. In a linear train, a flaky failure at the head rebuilds everything behind it. The answers are Shopify's consecutive-failure threshold, GitHub's "a later passing group covers it" option and Chromium's "fails without the CL too" rerun.

### Gaps
- No vendor publishes comparable cost data (builds per merged PR) for GitHub, GitLab, Aviator or Mergify.
- I could not fetch the Shopify-on-Graphite figures (P90 after the change, CI cost) from a primary source.
- The headline numbers in SubmitQueue's 2019 evaluation are in figures that the summary I read does not reproduce.

## Q4. How does each system handle a change to the queue's own config or the CI pipeline definition while batches are in flight?

### Takeaway
The sources say little here. Zuul is the only one with an explicit documented model. A change to untrusted-project config is applied speculatively to that change's own test run ("self-testing"). Config-project (privileged) changes are only syntax-checked, and they take effect "immediately" after merge. In the CI systems that drive GitHub, GitLab and Mergify, a pipeline-definition change is part of the speculative merge commit, so it gets tested in its own position in the queue. None of the docs I read describes draining or rebuilding in-flight batches when the queue's own settings change.

### Cited Findings
- Zuul, untrusted projects: "the configuration proposed in the change is merged into the running configuration so that any changes to Zuul's configuration are self-testing as part of that change". If the config has an error, "no jobs will be run and the error will be reported" — [Zuul Docs: Project configuration](https://zuul-ci.org/docs/zuul/latest/project-config.html)
- Zuul, config projects: "the new configuration is parsed and examined for errors", but "the new configuration is not used in testing the change", because config-projects "access elevated privileges and should always be reviewed before being merged". After a config change merges, it "takes effect immediately" — [Zuul Docs: Project configuration](https://zuul-ci.org/docs/zuul/latest/project-config.html)
- GitHub: workflows must include the `merge_group` trigger, or "the merge will fail as the required status check will not be reported". For `merge_group` events, `GITHUB_SHA` is the "SHA of the merge group" and the only activity type is `checks_requested` — [GitHub Docs: Managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue); [GitHub Docs: Events that trigger workflows](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows)
- GitLab's merge trains page has no guidance on CI config edits while a train runs. Its rule that a failed train pipeline cannot be retried "because its merged result is now out of date" shows that pipelines are bound to the merged state they were created from — [GitLab Docs: Merge trains](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- Chromium: "CQ runs the jobs specified in commit-queue.cfg". Experimental builders run on "a percentage of CQ builds" and do not block landing. This is a canary mechanism for introducing new verification — [Chromium docs: CQ](https://chromium.googlesource.com/chromium/src/+/HEAD/docs/infra/cq.md)

### Inferences
- Inference, not confirmed by the docs: a GitHub Actions run for a merge group uses the workflow files at the merge-group SHA, because `GITHUB_SHA` is that SHA and Actions loads workflows from the event commit. So a PR that changes `.github/workflows/*` is tested by its own new definition, and every group behind it inherits that definition. Groups ahead of it keep the old one.
- Pattern for evolve-loop's "rebuild the pipeline binary mid-wave" problem: version the pipeline definition with the change. A batch that includes a pipeline change is verified by the new pipeline (Zuul's self-testing). Batches ahead of it finish on the old pipeline. Batches behind it are built on top of it and therefore use the new one. This removes the need to drain all lanes. Zuul's privileged config-project path is the exception: its self-modification is only syntax-checked, then needs human review and takes effect at merge time. A protected control-plane binary would follow that exception model.
- Chromium's experimental builders (non-blocking, run on a percentage of builds) are a shadow-mode way to roll in new gate logic without stopping the queue.

### Gaps
- No doc for GitHub, GitLab, Mergify, Aviator or Graphite says what happens to in-flight groups when the queue's own settings change (concurrency, group size, required checks or rulesets).
- I did not find Zuul's documentation of how a merged config change ("dynamic layout") re-evaluates items already in the queue.
- Whether Bors reads `bors.toml` from the staging merge commit or from main is not stated in the sources I fetched.
