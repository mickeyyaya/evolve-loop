# Delivery performance metrics and attributing engineering-system changes (prior art for a coding-agent pipeline)

Research date: 2026-12-02. Each finding carries its source date. "Secondary" marks a finding that came from a summary of the primary work and not from the primary text.

## Q1. DORA metrics (2024–2026), SPACE, DevEx, and Goodhart risks

### Takeaway
As of its January 2026 guide, DORA uses five metrics in two factors. Throughput is change lead time, deployment frequency and failed deployment recovery time. Instability is change fail rate and deployment rework rate. DORA says to measure one application or service at a time, to use the metrics for improvement over time and not as targets or team rankings, and to keep several metrics in tension (it cites Goodhart's law). SPACE (2021) and DevEx (2023) add the human and system-friction dimensions that DORA's pipeline counts leave out.

### Cited Findings
**DORA definitions (current guide, last updated 2026-01-05)**
- Change lead time: "The amount of time it takes for a change to go from committed to version control to deployed in production." It is a throughput metric. — [DORA metrics guide, updated 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Deployment frequency: how often deployments happen in a period, or the time between deployments. It is a throughput metric. — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Failed deployment recovery time: the time to recover after a deployment fails and needs immediate intervention. DORA classifies it as a **throughput** metric, not a stability metric. — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Change fail rate: the share of deployments that need immediate intervention afterward, often a rollback or a hotfix. It is an instability metric. — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Deployment rework rate: the share of deployments that are unplanned and caused by a production incident. It is an instability metric. — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- DORA added rework rate in 2024. The team had found that change fail rate acted as a proxy for the amount of rework a team does, so it added a direct measure to test that idea. DORA's history page says that earlier material calling "reliability" the fifth metric was an error, because reliability measures operational performance and not delivery performance. — [DORA metrics history page (undated; accessed 2026-12-02)](https://dora.dev/guides/dora-metrics/history/)
- Unit of analysis: the metrics are "best suited for measuring one application or service at a time". Blending metrics across teams or a whole organization "can be problematic". — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Speed and stability are not trade-offs. Top performers do well on all five metrics. Reducing batch size is a common way to improve all five. — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)

**How DORA says to use the metrics (2026-01-05)**
- Process: get a baseline (DORA Quick Check), discuss friction, have the cross-functional team commit to improving its largest constraint, check progress with conversations and retrospectives, then repeat. Start with conversations or existing tools, because extensive integrations "might not be worth the initial investment." — [DORA metrics guide](https://dora.dev/guides/dora-metrics/)
- Anti-patterns DORA lists:
  - Setting metrics as goals invites gaming (Goodhart's law).
  - Using only one metric. Teams should track several, some with healthy tension between them.
  - Using industry or regulation as a shield.
  - Comparing very different applications.
  - Siloed metric ownership.
  - Competing with other teams.
  - Measurement over improvement, that is, investing in precise data at the cost of acting on it.
  
  — [DORA metrics guide, 2026-01-05](https://dora.dev/guides/dora-metrics/)
- Thoughtworks' Technology Radar also recommends using DORA metrics for team reflection, not for dashboards that compare teams (radar entry undated in the retrieved snippet). — [Thoughtworks Radar: DORA metrics](https://www.thoughtworks.com/en-de/radar/techniques/dora-metrics)

**SPACE (2021)**
- Forsgren, Storey, Maddila, Zimmermann, Houck and Butler, "The SPACE of Developer Productivity," ACM Queue (2021), republished in CACM in June 2021. The five dimensions are Satisfaction and well-being, Performance, Activity, Communication and collaboration, and Efficiency and flow. The paper argues that no single metric or dimension captures productivity, and it rejects the myth that "productivity is all about activity." — [ACM Queue, 2021](https://queue.acm.org/detail.cfm?id=3454124); [CACM, June 2021](https://cacm.acm.org/practice/the-space-of-developer-productivity)
- GitHub's summary (2021-03-10) recommends that teams use at least three SPACE dimensions. This is GitHub's guidance and not a quote from the paper. — [GitHub blog, 2021-03-10](https://github.blog/2021-03-10-measuring-enterprise-developer-productivity)

**DevEx (2023) and DevEx in Action (2023/2024)**
- Noda, Storey, Forsgren and Greiler, "DevEx: What Actually Drives Productivity," ACM Queue 21(2), 2023. It has three dimensions:
  - Feedback loops: the speed and quality of responses to actions.
  - Cognitive load: the mental effort a task needs.
  - Flow state: deep focus. Delays from the feedback-loop dimension block it.
  
  — [ACM Queue 21(2), 2023](https://queue.acm.org/detail.cfm?id=3595878); summary via [InfoQ](https://www.infoq.com/articles/devex-metrics-framework) (secondary; full text not retrieved)
- "DevEx in Action" (Forsgren, Kalliamvakou, Noda, Greiler, Houck, Storey; ACM Queue 21(6)) gives these survey results:
  - Developers with significant time for deep work felt **50% more productive**.
  - Developers who reported fast code-review turnaround felt **20% more innovative**.
  - Developers with intuitive tools and processes felt **50% more innovative**.
  
  All three results are self-reported perceptions, not measured output. — [Microsoft Azure blog (c. Jan 2024)](https://azure.microsoft.com/en-us/blog/quantifying-the-impact-of-developer-experience/); [GitHub blog, 2024-01-23](https://github.blog/2024-01-23-good-devex-increases-productivity/); [ACM Queue](https://queue.acm.org/detail.cfm?id=3639443)

**LinkedIn DPH framework (open-sourced 2023): practical metric rules**
- Its method for choosing metrics is Goals-Signals-Metrics. — [LinkedIn DPH framework](https://linkedin.github.io/dph-framework); [The New Stack, 2023](https://thenewstack.io/linkedin-shares-its-developer-productivity-framework/)
- Measure results, not activity: "the impact, results, or effects of our work, rather than just measuring how much work gets done." — [DPH metric principles (undated page; framework published 2023)](https://linkedin.github.io/dph-framework/metric-principles.html)
- Keep separate human and machine versions of each metric. "The most important metrics are the ones where people do the task, not the ones where machines do the task." For parallel work, developer time is wall-clock time only: ten parallel 10-minute tests cost 10 developer minutes, not 100. — [DPH metric principles](https://linkedin.github.io/dph-framework/metric-principles.html)
- Direction must be unambiguous: "It should be clearly good or bad when a metric goes up." — [DPH metric principles](https://linkedin.github.io/dph-framework/metric-principles.html)
- Assign an event to the time it ends ("it should show up on the graph on the day that it finished"). Count weekly. Store timestamps in microseconds (milliseconds if microseconds are not available). Slice by team, repository and location. — [DPH metric principles](https://linkedin.github.io/dph-framework/metric-principles.html)
- Measure wait time in business hours, capped at 8 per local day. Without an individual baseline, the business day is 7am to 7pm. — [DPH metric principles](https://linkedin.github.io/dph-framework/metric-principles.html)
- One secondary summary says the framework warns against aggregating metrics into a single score. — [InfoWorld, 2023](https://www.infoworld.com/article/3711880/linkedin-open-sources-its-developer-productivity-and-happiness-framework.html) (secondary)

**Goodhart in practice**
- Meta paired its review-speed metric with a guardrail, "Eyeball Time" (the total time reviewers spend looking at a diff), because optimizing speed alone could encourage rubber-stamp reviews. A rise in rubber-stamping would show as a fall in Eyeball Time. — [Engineering at Meta, 2022-11-16](https://engineering.fb.com/2022/11/16/culture/meta-code-review-time-improving/)

### Inferences
- DORA puts recovery time in the *throughput* factor. A pipeline scorecard that copies DORA should follow that grouping or say explicitly that it does not.
- In DORA's model, rework rate (unplanned deployments caused by incidents) is the direct way to see the cost of "fast but wrong" output. It is the natural guardrail for any merged-changes-per-hour metric.
- Several sources agree on the same rules: measure per service or lane type, keep human time separate from machine time, use several metrics in tension with explicit guardrails, and do not use one composite score.

### Gaps
- I did not retrieve the full text of the SPACE and DevEx papers. Their dimension definitions here come from abstracts and summaries.
- I found no DORA performance-tier thresholds (elite/high/medium/low) for 2024–2026 in primary text during this session.

## Q2. How large organizations measure the effect of build, CI, merge-queue and tooling changes

### Takeaway
The leading organizations attribute an improvement to one change by intervening on it directly. They use randomized or covert A/B tests (Google build latency, Meta review tooling, Microsoft/Accenture Copilot), and they report tail latencies (P75/P90/P95), not means. They pair each speed metric with a quality or cost guardrail (Meta Eyeball Time, Uber CI resource and CPU use, Uber always-green main). They clean logs to remove machine-driven events (Google) and validate the logs against surveys or diaries.

### Cited Findings
**Google**
- Jaspan and Green, "Developer Productivity for Humans, Part 4: Build Latency, Predictability, and Developer Productivity," IEEE Software (2023). — [research.google, 2023](https://research.google/pubs/developer-productivity-for-humans-part-4-build-latency-predictability-and-developer-productivity/)
  - A **covert A/B experiment** found that modest build-latency improvements raised both logs-based and survey (sentiment) productivity measures.
  - Developers decide whether to switch tasks from the build time they *expect*, not the time they actually have.
  - Gains are nonlinear: past a threshold, developers switch tasks, so cutting a build from 30 to 20 minutes does not give back 10 minutes of productive time.
  - The logs included automated background builds. Survey respondents who said they never ran a build exposed this. Removing those builds gave "a very different picture" of the build latency developers experienced.
  
  The latency results come from secondary write-ups: [DX newsletter](https://newsletter.getdx.com/p/build-times-and-developer-productivity), [The New Stack](https://thenewstack.io/how-google-unlocks-and-measures-developer-productivity/), and the [Jaspan and Green keynote slides, DPE 2024](https://dpe.org/wp-content/uploads/2024/06/Ciera-Jaspan-and-Collin-Green-Keynote-Google.pdf).
- Logs method: InSession joins logs from many developer tools to rebuild a developer's workday ("Enabling the Study of Software Development Behavior with Cross-Tool Logs," IEEE Software, 2020). Google validated the logs against a diary study in which engineers wrote down what they were doing every few minutes. — [IEEE Software 2020 PDF](https://web.eecs.umich.edu/~weimerw/2022-481F/readings/dev-behavior-logs.pdf); [DX newsletter](https://newsletter.getdx.com/p/how-google-measures-productivity) (secondary)
- Code review baseline (Sadowski et al., ICSE-SEIP 2018): median time from submission to approval under 4 hours (about 5 hours for large changes), a median of about 4 reviews per developer per week, and about 3.2 hours per week spent on review. — [research.google, 2018](https://research.google/pubs/modern-code-review-a-case-study-at-google/); figures via [arXiv 2412.18531, Dec 2024](https://arxiv.org/pdf/2412.18531) and [course summary](https://plg.uwaterloo.ca/~migod/846/current/summaries/10-Youssef-GoogleCodeReview-summary.pdf) (secondary)

**Meta (2022)** — all from ["Move faster, wait less: Improving code review time at Meta," 2022-11-16](https://engineering.fb.com/2022/11/16/culture/meta-code-review-time-improving/) unless another source is named
- Metric: "Time In Review" is "how long a diff is waiting on review across all of its individual review cycles". Only time spent waiting on a reviewer counts.
- North star: **P75** Time In Review. In early 2021 the median (P50) was only a few hours, but P75 grew by as much as a day.
- A company-wide survey showed that the slower an engineer's slowest 25% of diffs were to review, the less satisfied that engineer was with code review.
- Guardrail: Eyeball Time (see Q1).
- Results by tool:
  - NudgeBot: average Time In Review "dropped 7 percent (adjusted to exclude weekends)". Diffs waiting more than 3 days dropped 12%.
  - Next Reviewable Diff: a "17 percent overall increase in review actions per day". Its users performed 44% more review actions than the average reviewer.
  - Reviewer recommendation: 1.5% more diffs reviewed within 24 hours, top-3 accuracy up from below 60% to nearly 75%, and a "14 times faster (P90 latency)" model.
  - The post reports no P75 reduction for any feature.
- Nudge paper: in an opt-in trial with 15 teams, Time In Review fell **6.8% (p=0.049)**. — [arXiv 2312.17169](https://arxiv.org/abs/2312.17169v1); via [DX newsletter](https://newsletter.getdx.com/p/accelerating-code-reviews-with-nudges) (secondary)
- AI-suggested review fixes: reviewers were about 6.7% slower when they verified AI fixes, and authors got faster with no extra burden. — [RDEL #109 summary](https://rdel.substack.com/p/rdel-109-how-do-ai-assisted-code) (secondary; I did not confirm the primary paper and date)

**Uber**
- SubmitQueue ("Keeping Master Green at Scale," EuroSys 2019) guarantees an always-green main branch: every build step passes at every commit point. It speculatively builds possible landing orders in a speculation tree. It had run in production for over a year and handled thousands of commits per day to large monorepos. — [Uber research page (2019)](https://www.uber.com/blog/research/keeping-master-green-at-scale)
- "Bypassing Large Diffs in SubmitQueue" (Aug 2023): time to land code improved by **74%**, and main stayed green. — [Uber blog, 2023](https://www.uber.com/en-DE/blog/bypassing-large-diffs-in-submitqueue/)
- "CI at Scale: Lean, Green, and Fast" (Juloori et al.; arXiv 2025-01-07, revised 2025-05-19; ICSE 2025). — [arXiv 2501.03440](https://arxiv.org/abs/2501.03440)
  - Method: a probabilistic model separates long builds from short builds, an ML model predicts build time so small changes blocked behind large ones land sooner, and a speculation threshold runs only the most likely builds.
  - Rollout: implemented across the Go, iOS and Android monorepos.
  - Results: CI resource usage −**53%**, CPU −**44%**, **P95 waiting time −37%**.
- Uber's companion blog post (June 2025, date per search summary) gives the same figures and says more than 4,500 engineers rely on the system. — [Uber blog: Slashing CI costs](https://www.uber.com/blog/slashing-ci-costs-at-uber)

**LinkedIn**
- Before it built the Developer Insights Hub, LinkedIn found more than 50 separate productivity dashboards and spreadsheets across engineering. — [LinkedIn Engineering blog, 2023](https://engineering.linkedin.com/blog/2023/inside-look--measuring-developer-productivity-and-happiness-at-l?ref=refind) (claim from a search summary; post not fetched)
- For LinkedIn's metric rules (human vs machine time, business-hours waits, attribution at end time), see Q1.

**Shopify**
- Target: Core monolith CI in **under 10 minutes at P95**. — [Shopify Engineering, "Faster Shopify CI" (date not retrieved)](https://shopify.engineering/faster-shopify-ci)
- Merge Queue v1 tracked PRs but did not run CI while they waited. v2 runs CI inside the queue so that failing changes are removed before they block the PRs behind them. — [Shopify Engineering, "Successfully merging work of 1000+ developers" (date not retrieved)](https://shopify.engineering/successfully-merging-work-1000-developers)
- A 2024 update from Shopify engineering leadership reports CI 50% faster using 35% less compute. — [Shopify news, 2024](https://www.shopify.com/news/performance%F0%9F%91%86-complexity%F0%9F%91%87-killer-updates-from-shopify-engineering)
- Vendor claims (treat with caution):
  - Graphite: merge queue split into virtual queues by repository zone; "as of January 2026" merge time P50 about 26 min and P90 about 41 min; 27,061 engineering hours saved. — [Graphite case study](https://graphite.com/customer/shopify-merge-queu)
  - Buildkite: builds cut from 40 min to under 10 min, with about 10,000 concurrent agents. — [Buildkite case study](https://buildkite.com/case-studies/shopify)

**Microsoft / Accenture (randomized field experiments, 2024–2025)**
- Cui, Demirer, Jaffe, Musolff, Peng and Salz ran three randomized field experiments with **4,867 developers**. Copilot access raised completed pull requests per week by **26.08%** on average.
  - The Microsoft randomization lasted 7 months and the Accenture randomization 4 months.
  - 30–40% of developers never tried Copilot.
  - Junior and short-tenure developers gained the most.
  - Estimates for each site vary between paper versions (for example, about 8.7% more PRs at Accenture).
  
  — [SSRN 4945566 (2024, revised)](https://papers.ssrn.com/abstract=4945566); [MIT Sloan summary](https://mitsloan.mit.edu/ideas-made-to-matter/how-generative-ai-affects-highly-skilled-workers); [Management Science supplement (2025)](https://pubsonline.informs.org/doi/suppl/10.1287/mnsc.2025.00535/suppl_file/mnsc.2025.00535.sm1.pdf)

### Inferences
- The strongest attributions come from randomized interventions (Google covert build-latency A/B, Microsoft/Accenture RCTs, Meta opt-in trials with p-values). Before/after rollouts (Uber's 2023 and 2025 figures, Shopify) are plausible, but they are self-reported and have no published counterfactual.
- Every organization that published a latency target used a tail percentile: Meta P75 and P90, Uber P95 waiting, Shopify P95 CI and P50/P90 merge. The median hides queueing delay.
- Merge-queue work at Uber and Shopify optimizes two things together: green main (correctness) and waiting time or compute (latency and cost). Small changes stuck behind large ones (head-of-line blocking) is a repeated root cause.

### Gaps
- I did not retrieve Microsoft's own published CI or build-system results (for example, CloudBuild). The Microsoft evidence here covers only the Copilot RCTs and the DevEx/SPACE research.
- The Uber 2019 EuroSys paper's own latency figures, and the baseline and comparison method of the 2025 paper, were not on the pages I retrieved.
- I could not find publication dates for Shopify's two engineering posts.

## Q3. Queueing views of a delivery pipeline (Little's law, utilization vs wait, WIP limits)

### Takeaway
Little's law (average WIP = throughput × average time in system) connects counts of in-flight work, completions per unit of time, and lead time. It holds only for a stable system over a long enough window. Queueing theory also shows that waiting grows nonlinearly as utilization nears 100%. Limiting WIP to what the bottleneck can process is therefore the standard way to cut latency without losing throughput.

### Cited Findings
- Little's law: average lead time = WIP ÷ throughput. Example: 20 items in progress at 4 per day gives a 5-day average lead time. — [Futurice on dev.to](https://dev.to/futurice/reducing-the-lead-times-with-little-s-law-1ok1) (undated blog)
- John Little (MIT) proved the law in 1961. It holds for stable flow systems over a long enough interval. — [Coursera explainer](https://www.coursera.org/articles/littles-law) (undated)
- Software work is rarely in steady state. When arrivals outpace departures, the law "no longer held" for estimates. — [Capgemini Engineering blog](https://capgemini.github.io/agile/Littles-Law-and-KanBan) (undated)
- WIP can be cut at once, but throughput cannot. Throughput usually improves most by reducing WIP, not by adding effort. — [AWS Executive in Residence blog](https://aws.amazon.com/blogs/enterprise-strategy/deliver-faster-by-limiting-work-in-progress); [dev.to (Ortiz)](https://dev.to/fran_ortiz/littles-law-improving-the-lead-time-by-reducing-wip-51n8) (undated)
- WIP above the bottleneck's throughput only lengthens cycle time and adds no output ("a false economy"). — [DZone, "Little's Law on Ready-for queues"](https://dzone.com/articles/littles-law-on-ready-for-queues) (undated)
- Utilization vs queue length (M/M/1-style illustration): at 80% utilization, about 3 items wait for each one in work; at 95%, about 18; at 98%, about 48. — [CACM, "A Little Queue Theory," Jan 2015](https://cacmb4.acm.org/magazines/2015/1/181615-a-little-queue-theory)
- Reinertsen (Principles of Product Development Flow, 2009) argues that high utilization drives large queues and long cycle times. His QCon 2011 slides plot queue size against utilization under an M/M/1 assumption. One summary of his principle: increasing utilization increases queues "exponentially", and increasing variability increases them linearly. — [Reinertsen QCon SF 2011 slides](https://qconsf.com/sf2011/dl/qcon-sanfran-2011/slides/DonReinertsen_UnderstandingTheMagicOfLeanProductDevelopment.pdf); [Businessmap summary](https://businessmap.io/blog/economic-problem-with-queues-product-development) (undated)
- Empirical support from practice: Meta found the median review wait was a few hours but P75 grew by up to a day, so it targeted the tail (2022-11-16). Uber targeted P95 *waiting* time separately from compute (2025). — [Meta](https://engineering.fb.com/2022/11/16/culture/meta-code-review-time-improving/); [arXiv 2501.03440](https://arxiv.org/abs/2501.03440)
- Wait time affects human behavior nonlinearly: past a threshold, developers switch tasks based on *expected* wait (Google, 2023). — [research.google](https://research.google/pubs/developer-productivity-for-humans-part-4-build-latency-predictability-and-developer-productivity/) (via secondary summaries)

### Inferences
- To read throughput data against latency data, first check stationarity: compare arrivals to completions over the window. If the backlog grows, Little's law gives a misleadingly low lead time. Report backlog trend next to every throughput figure.
- When a stage's utilization is high (above about 80%), most of its latency is queue time and not service time. Measure queue time and service time separately per stage.
- A change that raises throughput but also raises utilization at a downstream stage (for example, review) can make end-to-end latency worse. DORA's "verification tax" and Faros' review bottleneck (Q4) show this pattern in AI adoption.

### Gaps
- I found no retrieved source for Kingman's formula (G/G/1 waiting time as a function of utilization and arrival and service variability). It is a standard result, but this session did not verify it with a URL.
- I found no published case of a large organization applying Little's law to its CI or merge-queue telemetry explicitly.

## Q4. How AI coding tools' effects on delivery are measured (2024–2026)

### Takeaway
The evidence divides by method. Controlled task-timing studies give mixed results: Google RCT about 21% faster (2024), METR about 19% slower (early 2025), and METR's late-2025 follow-up an inconclusive 4–18% speedup that METR itself calls unreliable (Feb 2026). Field RCTs on output count +26% completed PRs (Microsoft/Accenture). DORA's surveys moved from AI lowering throughput (2024) to AI raising throughput while instability still rises (2025). DORA's 2026 ROI model adds a J-curve and a "verification tax." METR now says time-to-completion stops being a good measure when developers run several agents at once.

### Cited Findings
**DORA**
- 2024 report (Oct 2024; more than 39,000 respondents): increased AI adoption was associated with an estimated **−1.5% delivery throughput** and **−7.2% delivery stability**. RedMonk reads the model as a 25% increase in AI adoption. — [Google Cloud blog, Oct 2024](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report); [InfoQ, Nov 2024](https://www.infoq.com/news/2024/11/2024-dora-report/); [RedMonk, 2024-11-26](https://redmonk.com/rstephens/2024/11/26/dora2024/)
- 2025 "State of AI-assisted Software Development" (survey 2025-06-13 to 2025-07-21; nearly 5,000 respondents and more than 100 hours of interviews): "AI adoption now improves software delivery throughput, a key shift from last year." — [2025 DORA report PDF](https://services.google.com/fh/files/misc/2025_state_of_ai_assisted_software_development.pdf); [Google blog](https://blog.google/innovation-and-ai/technology/developers-tools/dora-report-2025/)
- Higher AI adoption goes with higher throughput **and** higher instability.
  - 90% of respondents use AI at work, over 80% believe it raised their productivity, and 30% report little or no trust in AI-generated code.
  - Time saved in code creation is often spent auditing and verifying output, which DORA calls a "verification tax."
  - Framing: AI is an amplifier of existing strengths and dysfunctions.
  - Countermeasure: small batches.
  
  — [DORA "Balancing AI tensions," 2026-03-10](https://dora.dev/insights/balancing-ai-tensions/)
- DORA AI Capabilities Model (2025): seven capabilities that amplify the benefits of AI, for example a clear AI policy, a healthy data ecosystem, and a user-centric focus. — [DORA research 2025](https://dora.dev/research/2025/ai-capabilities-model); [Google Cloud blog](https://cloud.google.com/blog/products/ai-machine-learning/introducing-doras-inaugural-ai-capabilities-model)
- "ROI of AI-Assisted Software Development (2026.01)," about April 2026:
  - J-curve: teams slow down before they speed up, from the learning curve, the verification tax, and adapting downstream testing and change approval.
  - Value chain: seven capabilities → DORA delivery metrics → non-financial outcomes → financial outcomes.
  - Illustrative figures for a 500-person organization: about $11.6M first-year return, $8.4M investment, 39% ROI, about 8-month payback. A change fail rate rising from 5% to 6% is priced at a −$344K downtime impact.
  - InfoQ describes no counterfactual or control-group method.
  
  — [InfoQ, 2026-05-11](https://www.infoq.com/news/2026/05/dora-roi-ai-assisted-dev-report/); primary at dora.dev/ai/roi/report (not fetched)

**Controlled studies**
- Google RCT (Paradis et al.; arXiv Oct 2024; ICSE-SEIP 2025): 96 Google engineers were randomized to three AI features or none. They were **about 21% faster** on an enterprise task. The authors note a mismatch between the experiment task and real-world work. — [arXiv 2410.12944](https://arxiv.org/abs/2410.12944); [ICSE-SEIP 2025 listing](https://conf.researchr.org/details/icse-2025/icse-2025-software-engineering-in-practice/26/How-much-does-AI-impact-development-speed-An-enterprise-based-randomized-controlled-)
- METR RCT, "Measuring the Impact of Early-2025 AI on Experienced Open-Source Developer Productivity" (2025-07-10). — [METR, 2025-07-10](https://metr.org/blog/2025-07-10-early-2025-ai-experienced-os-dev-study/)
  - Design:
    - 16 experienced developers, 246 real issues of about 2 hours each.
    - Repos averaged 22k+ stars and 1M+ lines of code.
    - Randomization was per issue.
    - Developers mainly used Cursor Pro with Claude 3.5/3.7 Sonnet and were paid $150/hr.
  - Result: tasks took **19% longer** with AI allowed. Developers had forecast a 24% speedup and, afterwards, still believed AI had sped them up by 20%.
  - METR says the study does *not* show that AI fails to speed up most developers or other settings.
  - METR now marks the results "out of date."
- METR follow-up and redesign (2026-02-24). — [METR, 2026-02-24](https://metr.org/blog/2026-02-24-uplift-update/)
  - Design: started Aug 2025, with 57 developers, 143 repos and more than 800 tasks. Tasks were pre-specified and each was randomized to AI allowed or disallowed. Pay fell to $50/hr.
  - Results:
    - Returning developers: **−18% (speedup; CI −38% to +9%)**.
    - New developers: **−4% (CI −15% to +9%)**.
  - Selection effects:
    - More developers refused to work without AI.
    - 30–50% withheld tasks they did not want to do without AI. METR says this "likely biases downwards our estimate of AI-assisted speedup."
    - Developers substituted task types toward AI strengths.
    - Work quality differed between conditions.
    - Completion rates were lower in the AI-disallowed condition.
  - METR says time-based measurement is unreliable when developers run several agents at once or do other work while agents run. It calls the estimate "likely a bad proxy."
  - Redesign plans:
    - Shorter and more intensive experiments.
    - Observational data (commit statistics, transcripts).
    - Time-use studies.
    - Fixed-task experiments.
    - Agent task evaluations.
    - Developer-level randomization.
- Microsoft/Accenture field RCTs: +26.08% completed PRs per week (see Q2). This is an output-count measure, not quality or lead time. — [SSRN 4945566](https://papers.ssrn.com/abstract=4945566)

**Telemetry studies (observational)**
- Faros AI "AI Productivity Paradox Report 2025" (June–July 2025): telemetry from about 10,000 developers in 1,255 teams. AI raises individual output, but company-level delivery does not improve, and human review becomes the bottleneck. — [Faros AI](https://www.faros.ai/blog/ai-productivity-paradox-report-2025)
- Secondary posts attribute "98% more merged PRs" and "+91% review time" to this report, but I did not verify those figures against the report itself. — [Ajay Kumar blog (secondary)](https://www.ajayk.sh/blog/devops-still-matters-ai-era-dora-2026/)
- Faros' 2026 report reportedly covers about 22,000 developers in more than 4,000 teams (search summary; not verified). — [Faros AI](https://faros.ai/ai-productivity-paradox)

### Inferences
- Results depend on the measure. Time-on-task RCTs (Google, METR) measure the speed of a fixed task. Output RCTs (Microsoft/Accenture) measure PR counts, and those inflate if changes get smaller. DORA measures delivery and stability through surveys. A pipeline evaluation should state which of these three it measures.
- Self-reported speedup is unreliable: METR developers perceived +20% while they measured −19%. Use telemetry, not agent self-reports.
- When work runs on parallel agents, wall-clock time per task is ill-defined (METR 2026). Throughput per unit of capacity, such as merges per lane-hour, plus queue-level latency is the more robust framing.
- The "verification tax" and the review bottleneck appear in DORA 2025/2026, Faros 2025 and Meta's AI-fix study. Generating more code moves the constraint to review and verification. That is a utilization effect, in line with Q3.

### Gaps
- I did not verify the Faros 98% and 91% figures against the primary report.
- I found no randomized study of fully autonomous agent pipelines (as opposed to assistants) that measures delivery-level outcomes, merges or rework.
- I did not fetch the DORA 2026 ROI report directly. Its details come from InfoQ.

## Implications for evaluating a self-evolving coding-agent pipeline (merged changes per hour, lane-hours per merged change, layered latency)

All items below are inferences drawn from the cited findings above. They are not cited facts.

1. **Merged changes per hour is the DORA throughput analog, so it needs DORA's instability pair.** Report it with a change-fail analog (the share of merges later reverted or hot-fixed) and a **rework-rate analog** (the share of merges that are unplanned fixes for earlier merges). DORA added rework rate in 2024 for exactly this reason. Without the pair, the metric is open to Goodhart gaming, for example by splitting work into many tiny merges. The Microsoft/Accenture PR-count measure has the same weakness.
2. **Lane-hours per merged change is Little's law in disguise.** Over a window T: lane-hours per merge = (average busy lanes × T) ÷ merges = L ÷ λ. If each lane carries one change at a time, this equals the mean lane time per *attempt* divided by the merge yield, that is, W ÷ (merged ÷ attempted). Report the two factors separately. Lane-time per attempt is service plus queue cost. Yield is the waste from aborted, failed or redone attempts. A drop in lane-hours per merge can come from either factor, and they need different fixes. Check stationarity first: if the backlog grows inside the window, the identity misleads (Capgemini).
3. **Layered latency: split every stage into queue time and service time, and report P50, P90 and P95.** Meta, Uber and Shopify all target tails, because medians hide queueing delay. At stage utilization above about 80%, wait dominates nonlinearly (CACM 2015 / Reinertsen M/M/1). Faster generation can therefore raise end-to-end latency if review, audit or merge stages saturate, as with DORA's "verification tax" and Faros' review bottleneck.
4. **Keep machine time apart from human (operator) time, as LinkedIn does.** Count parallel lanes as wall-clock, not summed, for latency. Count them as summed lane-hours for cost. Put each event on the time series at its end time, and use fixed weekly or per-boundary windows.
5. **Attribute an improvement to one change the way Google, Meta and Microsoft did.** Use randomized or interleaved assignment of the change, by lane or by task, ideally covert (Google build-latency A/B). Pre-register the primary metric and a guardrail (Meta's Eyeball Time ↔ review depth; Uber's green-main ↔ wait time and compute). Report effect sizes with confidence intervals (Meta: −6.8%, p=0.049). Before/after comparisons are the weakest evidence (Uber 2023/2025, Shopify).
6. **Watch for METR-style selection effects.** If the pipeline routes "easy" items to the new configuration, or if task mix shifts between periods, per-merge figures will be biased. Stratify by task class, or fix the task set, as in METR's fixed-task redesign.
7. **Expect a J-curve (DORA 2026).** Measure over enough boundaries that a learning or adaptation dip does not get read as a regression. Clean logs of machine-generated noise the way Google removed background builds, for example retries, re-queues and gc runs counted as "work."
8. **Measure one lane type or service at a time (DORA).** Do not blend lanes of different task classes into one fleet-wide number, and do not use one composite score (LinkedIn, SPACE). Use a small set of metrics in tension: throughput (merges/hour), efficiency (lane-hours/merge, yield), latency (per-stage P50/P90/P95 queue and service time), and instability (revert or fix-forward rate).
