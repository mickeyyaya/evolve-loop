# Merge-queue and CI landing designs that avoid serial-window convoys and rebase cascades

Research date: 2026-12-03. Older sources are marked with their year. "(snippet)" means the claim came from a search-result summary and the page itself was not fetched; treat it as lower confidence.

Problem being researched: each change holds one serial "ship window" lock for about 25-60 minutes to rebase, re-run composed tests and land. Every landing moves main, so every waiting change must rebase and re-verify again (a convoy). The window is busy about 90% of the time, and throughput caps near one landing per hour, however many parallel lanes exist.

## Q1. How do the major systems handle this? (batching, speculative parallel testing, optimistic merging, bisection)

### Takeaway
No production system at scale holds a lock across verification. They all test a predicted future main ("speculative", "predictive", "staging" or "draft" branch) in parallel and outside any lock. Then they advance main only when that predicted state is proven green. The four main levers are: (1) speculative stacking (test change N on top of changes 1..N-1), (2) batching with bisection on failure, (3) optimistic merging (a later green run clears earlier ones), and (4) partitioning by affected targets so that changes in disjoint areas never wait on each other. Kodiak is the plain serial "update, wait for CI, merge" model, which is the convoy pattern described in the problem.

### Cited Findings

**The baseline the problem matches: a serial update-then-merge queue**
- Kodiak puts mergeable PRs into a per-repo merge queue, and a task "works serially over the merge queue to update a PR and merge it". Ready PRs merge "on a first come, first served basis". Kodiak updates a PR only when it is ready to merge, to avoid "spurious CI jobs". It does no batching and no speculation — [Kodiak docs](https://kodiakhq.com/docs/why-and-how)
- The 2019 SubmitQueue summary works through this design. A single queue at 1,000 changes/day and 30 min per change gives a turnaround of "over 20 days" for the last change enqueued — [the morning paper summary of Uber EuroSys 2019 (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- bors-ng README: "The one-at-a-time strategy is O(N), where N is the total number of pull requests" — [bors-ng README](https://github.com/bors-ng/bors-ng)

**Zuul (OpenStack): speculative gating with a dependent pipeline**
- The dependent pipeline manager "assumes that all jobs will succeed and tests them in parallel". For a queue A..E, A is tested on the branch tip, B on A+B, and so on, up to E on A+B+C+D+E. Results are equivalent to testing one change at a time — [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- On failure: if C fails, A and B still merge, C is reported and dropped, and D and E are re-tested without C (D on the tip, E on D). "In the worst case, changes are tested one at a time" — [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- Shared change queues: projects that depend on each other share a queue, so changes ahead are present in the jobs of changes behind. Unrelated projects get separate queues, each with its own window — [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- The speculation depth is a TCP-inspired window. Defaults: `window` 20, `window-floor` 3, no ceiling, `window-increase-type` linear with factor 1 (+1 per successful merge), `window-decrease-type` exponential with factor 2 (halved per failure). Serial pipelines have a fixed window of 1, and independent pipelines are unlimited — [Zuul pipeline config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html); [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- `disable-after-consecutive-failures` lets a pipeline go into a disabled state when too many changes fail in a row — [Zuul pipeline config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html)

**bors-ng (archived 2024-04-04): batching with bisection and fast-forward**
- Approved PRs are lumped "into a queue of batches". Each batch is a merge commit pushed to `staging`. If CI reports OK, "master gets fast-forwarded to reach it". If a batch fails, bors "splits the batch into two batches, and pushes those to the queue". A failing single-PR batch "gets kicked back to the creator" — [bors-ng README](https://github.com/bors-ng/bors-ng); [bors getting started](https://bors.tech/documentation/getting-started/)
- Cost claim: "The batching strategy is O(E log N)", where E is the number of failing PRs — [bors-ng README](https://github.com/bors-ng/bors-ng)
- The default timeout is 1 hour (`timeout_sec`) — [bors getting started](https://bors.tech/documentation/getting-started/)
- Status: the repo was archived on 2024-04-04, and the README recommends GitHub's built-in merge queue — [bors-ng README](https://github.com/bors-ng/bors-ng)

**Rust (bors/homu, rollups): a live example of a long-CI serial queue**
- Rust CI takes "~3hr", and the forge says one-at-a-time merging "can scale poorly" as PR volume grows. Rollups are manual batches built from PRs tagged `rollup=always|maybe|iffy|never`. Suggested rollup size: "1-2 `iffy`s, 8 `maybe`s, and 10 `always`s". When a rollup fails, the maintainer finds the culprit from the logs, un-approves it and rebuilds the rollup — [Rust forge: rollups](https://forge.rust-lang.org/release/rollups.html)
- (snippet) A point-in-time view of the bors queue showed 15 PRs queued with an estimated flush time of 15h 3m — [bors.rust-lang.org](https://bors.rust-lang.org)
- (snippet) In January 2026, the new bors bot was enabled to merge rust-lang/rust PRs, completing the migration off Homu — [Rust Infrastructure Team Q4 2025 recap](https://blog.rust-lang.org/inside-rust/2026/01/13/infrastructure-team-q4-2025-recap-and-q1-2026-plan)

**GitHub merge queue**
- Each PR is validated on a temporary branch (`gh-readonly-queue/{base_branch}/...`) that contains the latest base, the PR, and every PR ahead of it. CI is triggered by the `merge_group` event — [GitHub docs: managing a merge queue](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- Knobs: build concurrency is 1-100 `merge_group` webhooks. Merge limits set a min and max group size (1-100), plus a wait time after which the queue merges a group below the minimum. "Merge limits do not combine `merge_group` builds" (they batch the merges, not the builds). "Only merge non-failing pull requests = No" lets a failed PR merge if a later PR in its group passes, which is optimistic merging — [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- On failure: the PR is removed, and later groups are rebuilt without it (the example rebuilds `main/pr-2` from base + PR #2 only). "Jumping the queue" causes "a full rebuild of all in-progress pull requests" — [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- GitHub's own monolith (blog post, March 2024): over 500 engineers merge 2,500 PRs/month through the merge queue. The average wait to ship fell 33%. The older "trains" system capped a deploy at 15 changes, and the queue can "safely deploy 30 or more". With trains, developers could "wait 8+ hours" only to be removed for a conflict. Pre-GA testing covered 30,000+ PRs and 4.5M CI runs. Design stance: throughput over fairness to any one PR — [GitHub blog (2024-03)](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day/)
- (snippet) 2026: an async merge API went GA (it can add PRs to a merge queue), and native stacked PRs went GA on 2026-10-06 — [GitHub changelog: async merge API](https://github.blog/changelog/2026-09-30-github-async-merge-api-generally-available); [GitHub changelog: stacked PRs GA](https://github.blog/changelog/2026-10-06-stacked-pull-requests-generally-available)

**GitLab merge trains**
- Each MR pipeline tests the MR plus all earlier MRs, and "The pipelines all run in parallel". The default maximum is 20 parallel pipelines per train (a value of 1 means sequential). The number of queued MRs is unlimited — [GitLab merge trains docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- On failure: the MR is removed, and pipelines for the MRs behind it are cancelled and restarted without it. "Merge immediately" cancels every train pipeline and restarts the train. An experimental "skip train" merges without restarting the others, but those changes "are not verified against any of the other merge requests in the train" — [GitLab merge trains docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)

**Uber SubmitQueue (EuroSys 2019, extended 2023 and 2025)**
- 2019: SubmitQueue builds and continuously updates a speculation graph over all possible outcomes of pending changes, using a probabilistic model. It guarantees an always-green mainline — [Uber research page (2019)](https://eng.uber.com/research/keeping-master-green-at-scale)
- Components (2019): a speculation engine (a binary speculation tree with a probability on each edge, which becomes a graph when independent changes are added), a conflict analyzer, and a planner engine. Each epoch, the planner schedules the builds most likely to be needed, stops builds that drop out of the schedule, and commits patches once they are safe. The success predictor is logistic regression on about 100 hand-picked features, with a reported 97% accuracy — [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- 2025 pipeline: Enumerator (speculation tree) → Target Analyzer (conflicts) → Profiler (which changes can bypass which) → build-time analyzer (NGBoost predicts each node's build time as a normal distribution) → Prioritizer (P_needed from an ML success predictor) → Selector (schedules high-probability builds, kills builds that leave the set, commits changes that meet the landing criteria) — [Uber blog: Slashing CI costs (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/)
- Scale: "more than 4,500 engineers", "tens of thousands of changes each month" across six monorepos and seven languages — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/). "landing thousands of commits per day" — [Uber blog: Bypassing large diffs (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)
- Peer-reviewed version: "CI at Scale: Lean, Green, and Fast", ICSE 2025 (arXiv 2501.03440) — [arXiv](https://arxiv.org/abs/2501.03440)

**Google TAP: no global gate; presubmit plus batched post-submit (ICSE-SEIP 2017 paper)**
- Google does not serialize submits through a full test gate. Presubmit runs per CL. Post-submit TAP batches consecutive commits into "milestones", each of which runs every test target affected since the previous milestone, once, at its latest affecting CL. "A milestone is typically cut every 45 minutes during peak development time" — [Memon et al., Taming Google-Scale Continuous Testing (2017)](https://research.google/pubs/taming-google-scale-continuous-testing/) ([PDF copy](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf))
- Why batch: testing each commit made compute grow "quadratically with two multiplicative linear factors" (submission rate × test pool size), at "a code commit every second on the average". The scale is 13K+ projects, 800K builds and 150M test runs per day — [Memon et al. (2017)](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf)
- (2025) Speculative Cycles sit between presubmit and comprehensive post-submit. About every 20 minutes, one change is selected, its targets are filtered by build-graph dependency, and a Transition Prediction model (gradient-boosted trees) chooses the top 25% of targets. This gives 85% recall of breakages (random baseline: 56%) and cuts median detection time "from 107 to 37 minutes" — [Kondareddy et al., ICST 2025](https://hackthology.com/speculative-testing-at-google-with-transition-prediction.html)

**Aviator MergeQueue**
- Parallel mode runs "builds optimistically in parallel, and falling back when a failure occurs". Each newly queued PR gets a Draft PR that combines all queued PRs plus itself, and CI runs on the draft. "Max bot builds in parallel" caps concurrency. A "Block further bot builds" label stops further stacking on a risky PR. On success, the draft closes and the original PR merges. On failure, later drafts close and the queue restarts without the failing PR. If a later draft passes while an earlier one is stuck, the bot "assumes eventual consistency and merges all PRs up to the completed one" — [Aviator parallel mode docs](https://docs.aviator.co/mergequeue/concepts/parallel-mode)
- Affected targets: PRs with no overlapping targets "can test and merge them independently in any order". Overlapping PRs are "optimistically stacked". Targets come from bazel-diff, `nx show projects --affected`, or top-level folders. The page calls the method of computing targets "a dial" — [Aviator affected targets docs](https://docs.aviator.co/mergequeue/concepts/affected-targets)

**Trunk Merge Queue**
- Predictive testing tests each PR against main plus all PRs ahead. Other features: batching, testing concurrency, parallel queues, optimistic merging, Pending Failure Depth, anti-flake protection (optimistic merging + PFD), automatic re-run of failed checks with the PR keeping its queue position, flaky-test quarantine, and priority merging — [Trunk optimizations](https://docs.trunk.io/merge-queue/optimizations)
- Parallel queues: each PR uploads "impacted targets" (Bazel targets or folder names). PRs with disjoint targets run in separate lanes. A PR that touches both (frontend+backend) is tested predictively against both lanes. Built-in Bazel and Nx integrations exist. Glob or folder approaches "can also work with fewer guarantees around correctness" — [Trunk parallel queues](https://docs.trunk.io/merge-queue/optimizations/parallel-queues)
- (snippet) 2026 changelog: public queue-management API (Feb 2026), direct-merge-to-main option (Jan 2026), Terraform provider (Apr 2026) — [Trunk changelog](https://docs.trunk.io/merge-queue/changelog)

**Mergify**
- Speculative checks: `max_parallel_checks` sets how many cumulative temporary batch PRs (#1, #1+#2, #1+#2+#3) run at once. PRs merge in queue order. `batch_size` can be a range (`min: 1`, `max: 10`), and Mergify spreads the queue across the parallel slots, so batches grow as the queue backs up. On failure, the PR leaves the queue, "every check that ran on top of it is cancelled and starts again without it", and a failing batch is split to isolate the culprit — [Mergify speculative checks](https://docs.mergify.com/merge-queue/speculative-checks/)
- "Two-step CI": run the long preliminary tests on PR create or update, and run a shorter pre-merge suite in the queue — [Mergify speculative checks](https://docs.mergify.com/merge-queue/speculative-checks/)
- Parallel mode uses "scopes": independent scopes form independent queues — [Mergify speculative checks](https://docs.mergify.com/merge-queue/speculative-checks/)
- 2026-04-07: a new `merge-batch` merge method merges the batch's draft PR directly through the GitHub merge API when `batch_size > 1` — [Mergify changelog](https://docs.mergify.com/changelog/2026-04-07-new-merge-batch-merge-method-for-merge-queue.md)
- (snippet) Mergify argues that most teams need only rebase-before-merge, not a queue. This is a vendor opinion — [Mergify blog](https://mergify.com/blog/github-s-merge-queue-isn-t-enough-for-large-teams/)

**Graphite merge queue (stack-aware)**
- Fast-forward: rebase the whole stack onto trunk, "process CI on the PRs in parallel", then fast-forward trunk to the top of the stack. (snippet, FAQ) "No need for CI to run again since we have already validated the CI against that exact change" — [Graphite optimizations docs](https://graphite.com/docs/merge-queue-optimizations); [Graphite FAQ](https://graphite.dev/docs/merge-queue-faq)
- Parallel CI: speculative execution across multiple stacks, with a configurable Concurrency (the docs' example is 3). A failing stack is evicted, and the speculative runs on top of it are cancelled (after C fails, C←D and C←D←E are cancelled). Stacks are atomic. An option runs CI only on the topmost PR of a stack, which "relaxes guarantees" — [Graphite optimizations docs](https://graphite.com/docs/merge-queue-optimizations)
- Graphite credits Uber's speculative-execution paper as the basis of its parallel CI — [Graphite parallel CI blog](https://graphite.com/blog/parallel-ci) (snippet)
- Batching (private beta per the docs; an earlier blog said public beta, so the sources conflict): failures are isolated by "full parallel isolation" (the default) or by bisection — [Graphite optimizations docs](https://graphite.com/docs/merge-queue-optimizations); [Graphite batching blog](https://graphite.com/blog/merge-queue-batching) (snippet)

**Shopify Merge Queue v2 (2019)**
- About 400 commits/day to master. CI runs on a "predictive branch", a possible future master that a reconciliation algorithm keeps in sync by discarding obsolete merge commits and creating missing ones. Batch size is 8 (the maximum number of PRs in one deploy), and CI runs on "3 batches worth" of PRs ahead, so CI is spent only on what is needed soon. The goal was "reducing the time that the queue is idle". v1 could hold "upwards of 50 pull requests" on incident days, taking hours to drain — [Shopify Engineering (2019-11)](https://shopify.engineering/successfully-merging-work-1000-developers)
- (snippet, vendor; the page returned 404 on fetch) Graphite says that Shopify's monorepo now uses virtual queues partitioned by repository zone. As of January 2026, Shopify has a P50 merge time of about 26 minutes and a P90 of about 41 minutes — [Graphite customer story](https://graphite.com/customer/shopify-merge-queu)

### Inferences
- Every design above replaces "lock → rebase → test → land" with "test a predicted main in parallel → land the proven state with a cheap ref update". The convoy in the problem comes from verification running inside the lock. That is Kodiak's model and the single-queue baseline from the Uber paper, which every scaled system has dropped.
- The systems sort into three families: (a) linear speculative stacks with failure reset (Zuul, GitHub, GitLab, Aviator parallel, Mergify, Graphite parallel CI, Shopify), (b) batching with bisection (bors, Rust rollups, Mergify/Graphite/Trunk batching, GitHub merge limits), and (c) dependency-aware partitioning or graphs (Uber conflict analyzer, Aviator affected targets, Trunk parallel queues, Mergify scopes, Zuul shared queues, Shopify zones). Google takes a fourth path: it accepts some post-submit breakage and bounds detection latency with batched milestones, speculative cycles and culprit finding.

### Gaps
- I could not fetch the full EuroSys 2019 PDF (it is over 10 MB). Its P50, P95 and P99 tables are not in these notes, only the secondary "within 1.2x of oracle" figure.
- I found no recent (2025-2026) primary sources from Stripe, Dropbox or Airbnb on their merge queues. Yelp (2023), Plaid and Outschool (GitLab trains) posts turned up in search but were not read.
- GitHub's `ALLGREEN` and `HEADGREEN` grouping strategies (from the rulesets API) are not on the docs pages I fetched, so they are unverified here.

## Q2. What throughput and latency numbers are reported? (landings per hour, batch sizes, bisection cost, speculation depth)

### Takeaway
Reported numbers converge on a few points. Speculation and batching turn landings per CI duration into roughly (parallel depth × batch size). Typical depths are 3-20 and typical batch sizes are 8-30. Full speculation grows exponentially with the number of conflicting changes, so mature systems prune it with probability thresholds. Bisection costs about log2(N) extra runs per real failure. Flaky tests are the main cost driver.

### Cited Findings
- **Uber 2019:** before SubmitQueue, the iOS mainline was green "only 52% of the time" in a one-week view. With 16 concurrent, possibly conflicting changes, the chance of a problem was about 40%. A single iOS or Android build took about 30-60 min. With n changes/hour and n workers, turnaround is "within 1.2x" of an oracle with perfect prediction — [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- **Uber 2023 (BLRD):** changes queued behind a large diff could wait "as long as two hours to land". After bypassing was enabled (late May 2023), P95 wait time in June was "74% less" than in April. Over two years, the root targets touched by the largest monthly change grew 2.5x, and the change rate more than doubled — [Uber blog (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)
- **Uber 2025, over 21 weeks** — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/); [arXiv 2501.03440 (ICSE 2025)](https://arxiv.org/abs/2501.03440):
  - Builds per change: Go 3.39 → 1.85, iOS 4.93 → 2.57, Android 5.43 → 1.96.
  - Weekly CPU hours: Go 1,485 → 821, iOS 472 → 307, Android 729 → 348.
  - P95 wait: Go 33.69 → 18.64 min, iOS 14.86 → 9.91 min, Android 25.36 → 17.33 min.
  - Headline: about 53% less CI resource and about 37% lower P95 wait.
  - Before this work, "40-65 % of builds" were prematurely aborted, which is wasted speculation.
- **Speculation depth cost (Uber):** for conflicting changes, "the number of builds (tree nodes) doubles" with each new conflicting change. Three conflicting changes already need 4 speculative builds for C3 — [Uber blog (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/). A speculation threshold sets a minimum P_needed. If it is set too high, land times suffer under load, and BLRD (which needs multiple paths) is disabled. At extreme depths, the system falls back to only the most likely build — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/)
- **Zuul depth defaults:** window 20, floor 3, +1 per success, ÷2 per failure — [Zuul pipeline config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html)
- **GitLab:** 20 parallel pipelines per train by default — [GitLab docs](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- **GitHub:** build concurrency 1-100 and group size 1-100. GitHub's monolith ships groups of "30 or more" (trains were capped at 15), about 2,500 PRs/month, with 33% lower average wait — [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue); [GitHub blog (2024-03)](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day/)
- **Shopify (2019):** batch size 8, CI on 3 batches ahead (about 24 PRs in flight), about 400 commits/day — [Shopify Engineering (2019)](https://shopify.engineering/successfully-merging-work-1000-developers). (snippet, vendor) P50 about 26 min and P90 about 41 min as of January 2026 — [Graphite customer story](https://graphite.com/customer/shopify-merge-queu)
- **Mergify worked example:** batch_size 3, max_parallel_checks 2, 7 PRs queued, 10-min CI. The first 6 PRs merge in about 10 min, against about 1 hour sequentially. Mergify frames the trade-off as an "RCV theorem": a queue gets only two of reliability, cost and velocity — [Mergify docs](https://docs.mergify.com/merge-queue/speculative-checks/)
- **Graphite (vendor-reported):** parallel CI gave 1.5x faster merges on average (33% lower p95, 26% lower p75). Heavy stacked-PR users saw up to 2.5x (60% lower p95, 34% lower p75) — [Graphite optimizations docs](https://graphite.com/docs/merge-queue-optimizations)
- **Bisection cost:** bors claims O(E log N) for batching against O(N) for one-at-a-time — [bors-ng README](https://github.com/bors-ng/bors-ng). (snippet, vendor) Graphite says bisection isolates a failing PR in a 32-PR batch "with just 5 CI runs instead of 32" — [Graphite batching blog](https://graphite.com/blog/merge-queue-batching)
- **Google TAP (2017):** milestones every ~45 min at peak, up to 4.2M tests per milestone, and observed delays up to 9 hours. In an average CL, 48.5% of affected targets PASSED, 43.1% stayed AFFECTED (not run, because batching skips them), 7.5% were SKIPPED, and 0.42% FAILED — [Memon et al. (2017)](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf)
- **Google 2025:** post-submit batches "every hour or so". It takes "∼1-2 hours" for a broken test to start failing, and "4 hours or more" with rollback. Speculative Cycles (every ~20 min, a 25% target budget) cut median detection from 107 to 37 min — [ICST 2025](https://hackthology.com/speculative-testing-at-google-with-transition-prediction.html)
- **Rust:** about 3 h CI and a strictly serial queue relieved by manual rollups of about 10-20 PRs — [Rust forge](https://forge.rust-lang.org/release/rollups.html)

### Inferences
- **Queueing math for the stated problem** (a calculation, not from a source). A single server with deterministic service time S at utilization ρ = 0.9 has a mean queue wait of about ρS / (2(1-ρ)) = 4.5S (M/D/1). At S = 40 min, that is about 3 h of waiting before the window opens, plus S itself. Convoy re-verification makes S larger after every landing, which pushes ρ toward 1. Speculative depth k with batch b raises capacity to about k·b changes per CI duration while the failure rate is low. Zuul's documented worst case returns to one at a time.
- At Uber, depth costs about 1.85-5.4 builds per landed change. The 2025 work cut this by about half with P_needed thresholds while lowering latency. The lesson is to prune speculation by probability, not to remove it.
- The batch sizes that work in practice (8 at Shopify, 30+ at GitHub, 10-20 for Rust rollups) appear together with explicit failure-isolation rules. Larger batches raise the cost of isolating a failure. Shopify notes that the higher risk of large batches "impedes throughput" — [Shopify (2019)](https://shopify.engineering/successfully-merging-work-1000-developers).

### Gaps
- No source gives a clean "landings per hour" figure. Throughput is given per day or month (GitHub 2,500/month, Shopify ~400/day in 2019, Uber "thousands/day"), or as wait times.
- I found no measured bisection overhead from a production system, only asymptotic or vendor examples. The Google Flake Aware Culprit Finding paper has cost data, but only its abstract was reachable (13,000+ breakages studied) — [Google Research (ICST 2023)](https://research.google/pubs/flake-aware-culprit-finding/).

## Q3. How do they decide a change needs no re-verification after another lands? (conflict analysis, affected targets, "merged tree = tested tree")

### Takeaway
There are two safety bars. (1) **Tree identity:** land exactly the commit or tree that was tested, by fast-forwarding main to the speculative commit. If main moved in any way the speculation did not include, re-test. (2) **Dependency independence:** if the build-graph sets of affected targets for two changes are disjoint, landing one cannot change the test outcome of the other. That holds only with hermetic builds and deterministic tests. Uber has a formal proof for this. Folder- or glob-based target sets are explicitly weaker.

### Cited Findings
- **Uber's conflict analyzer:** two changes are independent when they "affect two disjoint sets of packages". This is not a git textual conflict. Every target's hash combines its input files and the hashes of its dependencies (Merkle-like), so a change alters the hash of every target it affects directly or transitively — [Uber blog (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/); [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- **Uber's out-of-order safety theorem:** CT(A|B) ⊆ CT(A) ∪ CT(B) ∪ CT(B|A), where CT is the set of targets whose hashes change. "It is safe to land changes out of order as long as SubmitQueue verifies all paths in the speculation tree, and all paths have the same outcome." The proofs assume hermetic builds and deterministic tests, and the authors note that non-hermetic builds and flakes affect verification whether or not bypassing is used — [Uber blog (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)
- **Pruning:** conflict analysis prunes the speculation tree so independent changes build concurrently. As conflicts increase, "the speculation tree grows deeper, further exacerbating delays" — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/)
- **Aviator:** non-overlapping affected targets → "test and merge them independently in any order". Targets come from bazel-diff or `nx show projects --affected`. Folder-level targets are allowed, and the computation method is "a dial" for how aggressively changes merge — [Aviator affected targets](https://docs.aviator.co/mergequeue/concepts/affected-targets)
- **Trunk:** parallel queues keep the guarantee "that the protected branch doesn't break" when impacted targets come from Bazel or Nx integrations. Glob or folder targets "work with fewer guarantees around correctness". A PR is not processed until its impacted targets are uploaded — [Trunk parallel queues](https://docs.trunk.io/merge-queue/optimizations/parallel-queues)
- **Zuul:** only projects in a shared change queue are tested together. Unrelated projects get separate queues and do not see each other's changes — [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- **Google:** affected targets are computed by reverse dependencies from the modified files over BUILD rules. Targets more than a dependency distance of 10 from the changed code "hardly ever break". 1.23% of targets ever detected a real breakage, and only 63K of 5.5M affected tests ever failed — [Memon et al. (2017)](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf). Speculative Cycles add an ML ranking on top of build-graph filtering and spend only 25% of the comprehensive target budget, but this is a detection stage, not a landing gate — [ICST 2025](https://hackthology.com/speculative-testing-at-google-with-transition-prediction.html)
- **Tree identity:**
  - bors fast-forwards master to the tested `staging` merge commit — [bors-ng README](https://github.com/bors-ng/bors-ng); [bors docs](https://bors.tech/documentation/getting-started/)
  - Graphite fast-forwards trunk to the top of the tested stack, with "no need for CI to run again since we have already validated the CI against that exact change" — [Graphite FAQ](https://graphite.dev/docs/merge-queue-faq) (snippet); [Graphite optimizations](https://graphite.com/docs/merge-queue-optimizations)
  - Shopify's predictive branch is "a possible future master", and only green changes reach master — [Shopify (2019)](https://shopify.engineering/successfully-merging-work-1000-developers)
- **Mergify "two-step CI":** this is a weaker form of skipping. The full suite runs on the PR, and only a short pre-merge suite runs in the queue, trading guarantee for speed — [Mergify docs](https://docs.mergify.com/merge-queue/speculative-checks/)

### Inferences
- For the stated problem, a sound "no re-verify" rule ranked by strength:
  1. The landed tree is byte-identical to the tested tree: a compare-and-swap of main from the expected base SHA to the tested SHA.
  2. Main moved only by changes already inside the speculative stack under test.
  3. Main moved by a change whose transitive affected-target set (build-graph based, hash-verified) is disjoint from the candidate's, and the build and tests are hermetic.
  Folder or glob heuristics are a weaker, explicitly unsafe tier (Trunk, Aviator).
- Rule 3 is only as sound as the dependency graph. Any test that reads shared mutable state (global config, a database schema, generated files, network) breaks the hermeticity assumption that the Uber proof states it needs.

### Gaps
- None of the vendor docs (Trunk, Aviator, Mergify) say whether they detect stale or incorrect target declarations, for example a PR whose targets were computed against an older base. Trunk only blocks PRs whose targets have not been uploaded.
- I found no source that measures how often affected-target skipping lets a real breakage through in production.
- From the pages I fetched, I could not confirm whether GitHub's native merge queue lands the exact `merge_group` SHA (a fast-forward). The docs say only that it merges once the checks pass.

## Q4. How do they keep verification out of the serialized critical section?

### Takeaway
The serialized part shrinks to "is the tested base still the current main? If so, advance the ref", which takes seconds. Verification runs in parallel on speculative branches built on predicted predecessors. Order is enforced at landing time: a passing speculation waits for those ahead of it. It is not enforced at test time.

### Cited Findings
- Zuul tests A, A+B, ..., A+B+C+D+E at the same time on the assumption that all will pass. Order is preserved by merging in queue order — [Zuul gating docs](https://zuul-ci.org/docs/zuul/latest/gating.html)
- Mergify: "Checks run in parallel, but PRs merge in queue order. A check that passes first still waits for the ones ahead of it" — [Mergify docs](https://docs.mergify.com/merge-queue/speculative-checks/)
- bors tests on `staging` and then fast-forwards master. Landing is a ref move, not a re-test — [bors-ng README](https://github.com/bors-ng/bors-ng)
- Graphite rebases the stack, runs CI on all PRs in parallel, then fast-forwards trunk — [Graphite optimizations](https://graphite.com/docs/merge-queue-optimizations)
- Uber's Selector commits changes that meet the landing criteria while builds keep running. The planner runs in epochs and commits patches "once safe" — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/); [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
- Aviator: if a later draft passes while an earlier one is stuck, the bot "assumes eventual consistency and merges all PRs up to the completed one". The landing does not wait on the earlier run — [Aviator parallel mode](https://docs.aviator.co/mergequeue/concepts/parallel-mode)
- Shopify starts CI as soon as PRs enter the queue, so they are already verified when deploys resume, which cuts queue idle time. CI is bounded to 3 batches ahead — [Shopify (2019)](https://shopify.engineering/successfully-merging-work-1000-developers)
- GitHub merge limits batch the merges, not the builds ("Merge limits do not combine `merge_group` builds"). Builds run with a concurrency of up to 100 — [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- Google moves most verification after the submit entirely (milestones and speculative cycles). Submit is cheap, and the cost is a 1-4 h detection and rollback latency for breakages — [ICST 2025](https://hackthology.com/speculative-testing-at-google-with-transition-prediction.html); [Memon et al. (2017)](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf)

### Inferences
- Applied to the stated problem:
  - The 25-60 min "ship window" should become a planner that keeps a speculative stack of candidates (each built on main plus the candidates ahead of it, with a Zuul-like depth of 3-20) testing in parallel.
  - The lock covers only an atomic compare-and-set of main from expected-base to tested-SHA.
  - A candidate whose base was invalidated, because a predecessor failed or main moved outside the stack, is re-queued. Under Q3 rule 3 it can skip re-test if it is independent of the change that moved main.
- Under this design, throughput is bounded by CI capacity and failure rate, not by lock hold time. The 90% lock utilization becomes CI utilization, which scales with parallel lanes.

### Gaps
- No source gives measured lock or ref-update critical-section durations. The "seconds" figure is inferred from the mechanism (a fast-forward ref update), not measured.

## Q5. Failure modes (flaky poisoning, cascade invalidation, starvation of large changes) and their mitigations

### Takeaway
Speculation makes every failure expensive: one red result invalidates everything stacked behind it. The documented mitigations are: adaptive depth (Zuul AIMD), tolerating or retrying failures (Shopify's tolerance count, Trunk's pending-failure depth and optimistic merging), flake quarantine, probability-weighted speculation (Uber), bypass or partitioning for large or slow changes (Uber BLRD, affected-target lanes), and blocking stacking on risky PRs (Aviator label; Rust `rollup=never`).

### Cited Findings
- **Cascade invalidation:**
  - Zuul re-tests every change behind a failure.
  - GitHub rebuilds the groups behind it, and "jumping the queue" forces "a full rebuild of all in-progress pull requests".
  - GitLab cancels and restarts later pipelines, and "Merge immediately" cancels every train pipeline.
  - Mergify: "every check that ran on top of it is cancelled and starts again".
  - Graphite cancels C←D and C←D←E when C fails.
  Sources: [Zuul](https://zuul-ci.org/docs/zuul/latest/gating.html); [GitHub](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue); [GitLab](https://docs.gitlab.com/ci/pipelines/merge_trains/); [Mergify](https://docs.mergify.com/merge-queue/speculative-checks/); [Graphite](https://graphite.com/docs/merge-queue-optimizations)
- **Optimistic execution without prediction:** naive optimistic speculation has "high failure rates" and still has long turnaround, because one failure can abort many builds — [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/). At Uber, 40-65% of builds were prematurely aborted before the 2025 prioritization work — [Uber blog (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/)
- **Adaptive depth:** Zuul halves the window on each failure, adds 1 per success, and has a floor of 3. Each queue keeps its own window, "so flaky tests in one queue do not shrink another's window" — [Zuul](https://zuul-ci.org/docs/zuul/latest/gating.html); [Zuul config](https://zuul-ci.org/docs/zuul/latest/config/pipeline.html)
- **Flake tolerance (Shopify 2019):** a PR is not ejected on its first failure. At an assumed 25% flake rate, the false-eject chance falls from 25% (tolerance 0) to 0.097% (tolerance 4). Shopify chose 3: "on the fourth consecutive failure, we will remove the first pull request failing CI from the queue" — [Shopify (2019)](https://shopify.engineering/successfully-merging-work-1000-developers)
- **Optimistic merging (Trunk):** "A failed pull request merges only when a pull request testing on top of it passes". This gives up the proof that each PR is safe in isolation, and "A failure that is real but intermittent can still merge this way". Trunk recommends against enabling it with a flake rate above 5%, and it is disabled by default. Pending Failure Depth holds a failed group until the runs behind it finish — [Trunk optimistic merging](https://docs.trunk.io/merge-queue/optimizations/optimistic-merging); [Trunk optimizations](https://docs.trunk.io/merge-queue/optimizations). GitHub's "Only merge non-failing pull requests = No" is the equivalent and "can allow false negatives" — [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)
- **Quarantine and re-run:** Trunk quarantines flaky tests (they still run and report but do not block) and re-runs failed jobs while the PR keeps its queue position — [Trunk optimizations](https://docs.trunk.io/merge-queue/optimizations). Graphite tells teams with flaky tests to start with lower Concurrency — [Graphite](https://graphite.com/docs/merge-queue-optimizations)
- **Flake prevalence (Google 2017):** of 115,160 targets that both passed and failed, 46,694 were flakes. Google decided against "rerun tests that failed recently" heuristics, because it "would end up mostly re-running flaky tests" — [Memon et al. (2017)](https://huang.isis.vanderbilt.edu/cs8395-f23/paper/google-testing-icse-seip-17.pdf). Flake Aware Culprit Finding (Bayesian noisy binary search with priors) finds culprits "more accurately than a traditional bisection search", evaluated on 13,000+ breakages — [Google Research (ICST 2023)](https://research.google/pubs/flake-aware-culprit-finding/)
- **Starvation and head-of-line blocking by large changes:**
  - 2019: "small changes can queue behind large ones" was listed as future work — [the morning paper (2019)](https://blog.acolyer.org/2019/04/18/keeping-master-green-at-scale/)
  - 2023: BLRD lets a later change land first when every speculation path has the same outcome, cutting P95 wait by 74% — [Uber (2023-08)](https://www.uber.com/blog/bypassing-large-diffs-in-submitqueue/)
  - 2025: build-time prediction (NGBoost) lets fast changes bypass slow conflicting ones — [Uber (2025-06)](https://www.uber.com/blog/slashing-ci-costs-at-uber/)
- **Hazards from priority and queue-jumping:** priority merges and skip-the-line reset all parallel runs (Aviator, GitHub). GitLab's skip-train leaves the skipped change unverified against the train — [Aviator](https://docs.aviator.co/mergequeue/concepts/parallel-mode); [GitHub](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue); [GitLab](https://docs.gitlab.com/ci/pipelines/merge_trains/)
- **Isolating risky changes:** Aviator's "Block further bot builds" label stops stacking on a PR. Rust tags PRs `rollup=never` or `iffy` to keep them out of batches — [Aviator](https://docs.aviator.co/mergequeue/concepts/parallel-mode); [Rust forge](https://forge.rust-lang.org/release/rollups.html)
- **Batch poisoning:** batching "can hide failures inside a passing batch" (Mergify's RCV framing). Graphite says batching "trades correctness for lower CI costs" — [Mergify](https://docs.mergify.com/merge-queue/speculative-checks/); [Graphite](https://graphite.com/docs/merge-queue-optimizations)
- **Fairness stance:** GitHub puts throughput ahead of fairness to any one PR, so problem PRs do not hold up everyone else — [GitHub blog (2024-03)](https://github.blog/engineering/engineering-principles/how-github-uses-merge-queue-to-ship-hundreds-of-changes-every-day/)
- **Stuck CI:** Aviator has "Dequeue stuck PR after (mins)", and GitHub has a status-check timeout. Both convert a hang into a failure so the queue keeps moving — [Aviator](https://docs.aviator.co/mergequeue/concepts/parallel-mode); [GitHub docs](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-a-merge-queue)

### Inferences
- Flake rate is the main parameter. Speculative depth, batch size and optimistic merging all pay off only when the per-run false-failure rate is low (Trunk's ceiling is 5%). A pipeline with measurable flakiness should first add flake detection, retry or tolerance rules and adaptive depth (AIMD) before it deepens speculation.
- Large or slow changes should not sit at the head of a shared speculative stack. Either give them their own lane (disjoint targets) or let independent small changes bypass them. The second option needs Uber's all-paths-agree proof, or tree-identity landing.

### Gaps
- No source quantifies how long cascade resets cost in aggregate (for example, the fraction of CI spent on invalidated speculation), except Uber's 40-65% premature-abort figure.
- I found no published starvation metric (maximum wait for the largest changes) from vendors other than Uber.
