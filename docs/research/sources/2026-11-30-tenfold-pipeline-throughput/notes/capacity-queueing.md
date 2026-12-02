# Capacity, queueing and infrastructure for a 10x coding-agent pipeline (one shared macOS host versus remote runners)

Research date: 2026-11-30. Baseline inputs (from the assignment, wave 194): 5 lane slots, 4.0 live lanes on average, 80% slot utilization, 8 h of host verification-lock wait, load averages above 30, 67% of lane time is host work (Go builds and tests), throughput about 0.67 merged changes per hour, goal 10x (about 6.7 merged changes per hour).

## Q1. Little's law, Kingman's formula, utilization against waiting time, the utilization target for a CI host, and WIP limits

### Takeaway
Waiting time grows as rho/(1 - rho): it doubles from 80% to 90% utilization and is about 4x the service time at 80% for a single server with random arrivals. Little's law fixes the arithmetic of the goal. With 6 h of lane time for each merged change, 10x needs about 40 changes in flight. If the lane time falls, fewer are needed. A pooled set of many runners can run hotter (about 80%) than a single serialized resource (keep it at or below about 50 to 70%).

### Cited Findings
- **Little's law (1961):** L = lambda * W. L is the mean number of items in the system (WIP), lambda is the mean throughput (arrival rate in steady state) and W is the mean time in the system. In Kanban form: Average WIP = Average Throughput * Average Cycle Time. It holds only for stable systems and long-term averages. — [Wikipedia, Little's law](https://en.wikipedia.org/wiki/Little%27s_law); [Learn Lean Sigma, Little's law explained](https://www.learnleansigma.com/lean-manufacturing/littles-law-explained-formula/)
- **Caution on WIP limits:** "if we decrease WIP more than Cycle Time, Throughput will also go down". A WIP cut helps only if the cycle time falls more than in proportion. This quote came from a search snippet over these Kanban pages, and I did not confirm which page holds it. — [Benji Huser, Limit WIP without WIP limits (Medium)](https://medium.com/@benjihuser/limit-work-in-progress-without-work-in-progress-limits-33ee889f661d); [ProKanban, Don't just limit WIP, optimize it](https://prokanban.org/blog/https-prokanban-org-blog-dont-just-limit-wip-optimize-it)
- **Kingman's formula (Kingman 1961, "The single server queue in heavy traffic"), G/G/1:** E(Wq) ≈ (rho / (1 - rho)) * ((ca^2 + cs^2) / 2) * tau. tau is the mean service time (mu = 1/tau), rho = lambda/mu is utilization, ca is the coefficient of variation of inter-arrival times and cs is the coefficient of variation of service times. It is "generally very accurate, especially for a system operating close to saturation" (Harrison and Patel). The page gives no multi-server form. — [Wikipedia, Kingman's formula](https://en.wikipedia.org/wiki/Kingman%27s_formula)
- Wait times approach infinity as utilization approaches 100%. Capacity utilization is described as the single most important factor in the occurrence of queues. — [AllAboutLean, The Kingman formula](https://www.allaboutlean.com/de/the-kingman-formula-variation-utilization-and-lead-time/); [Medium/SWLH, Flow management by queueing theory](https://medium.com/swlh/minding-your-p-s-and-queues-flow-management-by-queueing-theory-1b45dcd27e33)
- **Reinertsen, *The Principles of Product Development Flow* (2009):** operating a product development process near full utilization is "an economic disaster" (SAFe quote attributed to Reinertsen). The cost of queues (work waiting) far exceeds the cost of idle resources (people waiting). — [Scaled Agile Framework v5](https://v5.scaledagileframework.com/?p=22083); [Scrum.org](https://www.scrum.org/node/101842); primary slides: [Reinertsen, QCon SF 2011](https://qconsf.com/sf2011/dl/qcon-sanfran-2011/slides/DonReinertsen_UnderstandingTheMagicOfLeanProductDevelopment.pdf) (not fetched)
- Reinertsen reportedly recommends up to 50% slack in high-variation settings and 30% at other times. This is **secondhand** (forum thread) and not verified against the book. — [Google Groups, Kingman's formula and development teams](https://groups.google.com/g/lonely-coaches-sodality/c/FztZdBCYXfo)
- **Kanban results (Siemens Health Services, about 2013 to 2016):** after the teams moved to WIP, cycle time and throughput metrics, they reported a 42% reduction in cycle time with no added resources. A case-study summary adds a 33% increase in throughput across 40 or more teams. The raw figures quoted elsewhere (71 to 43 days) give about 39%, not 42%, so the headline percentage is slightly inconsistent. — [Agile Alliance, Actionable Metrics at Siemens Health Services (PDF)](https://www.agilealliance.org/wp-content/uploads/2016/11/ActionableMetricsAtSiemensHealthServices.pdf); [InfoQ, Kanban at Scale: A Siemens Success Story (Vacanti and Vallet)](https://www.infoq.com/articles/kanban-siemens-health-services); [Casestudies.com summary](https://www.casestudies.com/company/digitalai/case-study/siemens-shifts-40-teams-to-kanban-and-increases-productivity)
- **Multi-server pools (Halfin-Whitt square-root staffing):** with offered load a = lambda * tau (busy servers needed on average), staff n = a + beta * sqrt(a). The probability of waiting tends to C*(beta) = (1 + beta * Phi(beta) / phi(beta))^-1, where Phi and phi are the standard normal CDF and density. This regime gives high utilization with waits of order 1/sqrt(N). Janssen, van Leeuwaarden and Zwart (Operations Research, 2011) show that the rule works well for moderate-sized systems. — [arXiv 1304.6701, Staffing large service systems under arrival-rate uncertainty](https://arxiv.org/pdf/1304.6701); [Janssen, van Leeuwaarden and Zwart, Refining square-root safety staffing (PDF)](https://nuhagphp.univie.ac.at/janssen/data/p166.pdf); [IEOR notes, square-root staffing](https://neoprimate.github.io/IEOR/operations-research/queuing-theory/square-root-staffing/index.html)

### Inferences
- **Kingman multiplier table** (Wq / tau = rho/(1 - rho) * (ca^2 + cs^2)/2). With ca = cs = 1 (M/M/1): rho 0.5 → 1.0x; 0.6 → 1.5x; 0.7 → 2.3x; 0.8 → 4.0x; 0.9 → 9.0x; 0.95 → 19x. Agent-generated test floors probably have high variability in both arrivals (lanes finish in bursts) and service time (floor size varies). With (ca^2 + cs^2)/2 = 2, double each value: at 80% the wait is 8x the floor duration.
- **Baseline by Little's law:** W = L / lambda = 4.0 / 0.67 ≈ 6.0 lane-hours for each merged change. Host work ≈ 0.67 * 6.0 ≈ 4.0 lane-hours of wall-clock time for each merged change. Mean concurrent host work now ≈ lambda * 4.0 ≈ 2.7 host jobs. This alone produced load averages above 30, which suggests that each host job runs at full-CPU parallelism (see Q5).
- **10x by width only (W unchanged):** L = 6.7/h * 6.0 h ≈ 40 changes in flight. At 80% slot utilization that is about 50 slots. Host-work concurrency becomes about 6.7 * 4.0 ≈ 27 concurrent host jobs. One Mac cannot do this if each job wants all cores.
- **10x by width plus offload (Amdahl on lane time):** if the 33% agent time stays fixed and host work becomes k times faster (offload plus no lock wait), then W' = W * (0.33 + 0.67/k). For k = 2: W' ≈ 4.0 h, L ≈ 27. For k = 4: W' ≈ 3.0 h, L ≈ 20 in flight (about 25 slots at 80%). For k → infinity: W' ≈ 2.0 h, L ≈ 13.4. Cycle-time reduction alone is capped at 1/0.33 ≈ 3x. So 10x needs both wider WIP (about 13 to 27 lanes in flight) and faster host work.
- **Utilization target:** for a single serialized resource (the global verification lock is a c = 1 server), keep rho at or below about 0.5 to 0.7 (wait 1x to 2.3x service under M/M/1, worse with variability). For a pool of runners, square-root staffing allows about 80%. Example at 10x: offered load a ≈ 27 runner-jobs. beta = 1 → n ≈ 27 + 5.2 = 33 runners, rho ≈ 0.82, P(wait) = C*(1) ≈ 0.22. beta = 2 → n ≈ 37, rho ≈ 0.72, P(wait) = C*(2) ≈ 0.027. beta = 0.5 → n ≈ 30, P(wait) ≈ 0.50. (Phi(1) = 0.841, phi(1) = 0.242; Phi(2) = 0.977, phi(2) = 0.054.)
- **The 80% slot utilization is not the binding constraint.** Lanes spend 67% of their time on host work, so adding slots on the same host raises host rho and lengthens W. Little's law then gives little or no gain in lambda.
- **Multi-server Kingman (Allen-Cunneen, a standard textbook approximation, not verified against a fetched source here):** Wq ≈ (C(c, a) / (c * mu - lambda)) * (ca^2 + cs^2)/2, where C(c, a) is the Erlang C probability of waiting.

### Gaps
- I did not fetch the text of Reinertsen's book. The "30 to 50% slack" figure and the exact principle wording are secondhand.
- I found no published utilization target specific to CI hosts or build farms with measured data. The targets above are derived from Kingman and Halfin-Whitt.
- Wave 194's wall-clock duration and the number of floors are not given, so the 8 h lock wait cannot be converted into a per-floor wait or a lock rho. The 15-minute cap does give a lower bound: 8 h / 15 min = at least 32 floors waited (more if some waited less than 15 min).
- It is not known whether the "67% host work" includes the lock wait. If it does, the real host service demand for each change is less than 4.0 h.

## Q2. Universal Scalability Law (Gunther) and Amdahl's law for CI or build parallelism on one machine

### Takeaway
USL: C(N) = N / (1 + alpha(N - 1) + beta N(N - 1)). Contention (alpha) puts a ceiling of 1/alpha on throughput. Coherency (beta) makes throughput fall again after Nmax = sqrt((1 - alpha)/beta). To get 10x on one host with 50 lanes, alpha must be at most about 0.08 even with beta = 0. A global lock and a shared CPU and disk make that unlikely. Measure alpha and beta by running at least six controlled lane counts.

### Cited Findings
- **USL relative capacity (Eq. 1):** C(N) = N / (1 + alpha(N - 1) + beta N(N - 1)), with C(N) = X(N)/X(1). **Absolute form (Eq. 3):** X(N) = gamma N / (1 + alpha(N - 1) + beta N(N - 1)). alpha = contention (queueing for shared resources), beta = coherency (delay for data consistency), gamma = concurrency (the ideal linear slope, equal to X(1)). — [Gunther, How to Quantify Scalability (Performance Dynamics)](https://www.perfdynamics.com/Manifesto/USLscalability.html)
- **Peak:** Nmax = sqrt((1 - alpha)/beta). gamma plays no role in Nmax. Xmax = X(Nmax). When beta = 0, Nmax is at infinity and C(N) approaches the ceiling 1/alpha. — [Gunther, How to Quantify Scalability](https://www.perfdynamics.com/Manifesto/USLscalability.html)
- **Amdahl's law** is the special case beta = 0 (and gamma = 1): C(N) = N / (1 + alpha(N - 1)). — [Gunther, How to Quantify Scalability](https://www.perfdynamics.com/Manifesto/USLscalability.html); [arXiv 0808.1431, Gunther](https://arxiv.org/pdf/0808.1431)
- **Measuring:** fit by nonlinear regression (an R `nls()` example), with X(N) as the dependent variable and N as the independent variable. Use "at least half a dozen" data points. If X(1) was not measured, estimate it by interpolation, or use the three-parameter form, which fits gamma = X(1). Excel needs an inversion transformation. — [Gunther, How to Quantify Scalability](https://www.perfdynamics.com/Manifesto/USLscalability.html)
- The R `usl` package implements the fit. Early versions named the coefficients sigma (contention) and kappa (coherency). gamma was added later for the three-parameter form. — [CRAN usl vignette (PDF)](https://stat.ethz.ch/CRAN/web/packages/usl/vignettes/usl.pdf)
- Contention comes from serialization or queueing. Coherency comes from inconsistent copies of data that must be reconciled. — [arXiv 0809.2541, Gunther](https://ar5iv.arxiv.org/html/0809.2541); [Gunther's USL notes](https://bphenriques.github.io/knowledge-base/notes/gunther_s_universal_scalability_law)
- **Methodology for multi-core scalability (Gunther et al.):** [arXiv 1105.4301, A methodology for optimizing multithreaded system scalability on multi-cores](https://ar5iv.arxiv.org/html/1105.4301)

### Inferences
- **Linearization for a quick fit (algebra from Eq. 1):** N/C(N) - 1 = alpha(N - 1) + beta N(N - 1). Let x = N - 1 and y = N/C(N) - 1. Then y = (alpha + beta) x + beta x^2, which is a quadratic in x with no intercept. Fit it with any least-squares tool. The x^2 coefficient is beta and the linear coefficient minus beta is alpha.
- **Required alpha for 10x on one host (Amdahl, beta = 0):** C(N) = 10 needs alpha = (N/10 - 1)/(N - 1). For N = 20, alpha ≈ 0.053. For N = 50, alpha ≈ 0.082. The hard ceiling is 1/alpha, so alpha = 0.1 can never reach 10x at any N.
- **Effect of coherency:** with alpha = 0.05 and beta = 0.002, Nmax = sqrt(0.95/0.002) ≈ 22. Adding lanes beyond about 22 reduces throughput. These values are illustrative, not measured.
- **Mapping to evolve-loop on one host:**
  - alpha (contention) is the global verification lock, CPU run-queue saturation (load above 30), the memory bandwidth and unified memory, the SSD, and the shared GOCACHE file locks.
  - beta (coherency) is the cross-lane work that grows with pairs: rebases and conflicts against a moving main, git object-store and worktree locking, duplicated cache fills ("may duplicate effort", see Q5), page-cache thrash, and memory pressure.
  - Merge conflicts between N concurrent lanes scale as N(N - 1), which has the same shape as the beta term.
- **How to measure here:** run controlled waves at N = 1, 2, 3, 4, 5, 6, 8 lanes with a fixed task mix, or replay recorded test floors. Record X(N) (floors completed per hour, and separately changes merged per hour). Compute C(N) = X(N)/X(1) and fit both the host-floor curve and the end-to-end curve. If host-floor beta is about 0 but end-to-end beta > 0, the coherency is in the merge and rebase path, not on the host.
- Remote runners change alpha for host work to roughly the scheduler and queue overhead. Coherency costs on the shared main branch (merge train, conflicts) remain and need their own USL fit.

### Gaps
- I found no published USL fit for CI pipelines, `make -j` or `go test` parallelism with numeric alpha and beta values. The example coefficients above are illustrative.
- The Gunther page gives no worked numeric fit (it references datasets but lists no coefficients).

## Q3. Offloading tests and builds: GitHub-hosted and larger runners, self-hosted fleets, macOS versus Linux, ephemeral VMs (Firecracker, Tart), remote execution, and cost per CPU-hour (2025 to 2026)

### Takeaway
Linux CPU is much cheaper than macOS CPU on GitHub: about $0.09 to $0.18 per core-hour against about $0.39 to $1.24 per core-hour. Run the Linux-portable floors on Linux runners and keep only darwin-specific tests on macOS. Apple caps macOS guests at 2 per Mac (EULA, enforced by the Virtualization framework), but Linux guests have no cap. Firecracker is Linux/KVM only. AWS EC2 Mac has a 24-hour minimum. The go command has no REAPI remote execution, and its local cache is not safe to share across machines. For remote runners, use GOCACHEPROG (Go 1.24+) for a shared remote cache.

### Cited Findings
- **GitHub-hosted prices (official page, current Nov 2026, per minute, rounded up per job):**
  - Standard: Linux 1-core x64 $0.002, Linux 2-core x64 $0.006, Linux 2-core arm64 $0.005, Windows 2-core $0.010, macOS 3/4-core (M1 or Intel) $0.062.
  - Linux x64 larger: 4-core $0.012, 8-core $0.022, 16-core $0.042, 32-core $0.082, 64-core $0.162, 96-core $0.252.
  - Linux arm64 larger: 4-core $0.008, 8-core $0.014, 16-core $0.026, 32-core $0.050, 64-core $0.098.
  - macOS 12-core Intel (`macos_l`) $0.077, macOS 5-core M2 Pro (`macos_xl`) $0.102. GPU: Linux 4-core $0.052.
  - Larger runners are only on Team and Enterprise Cloud and are not free for public repos.
  - — [GitHub Docs, Actions runner pricing](https://docs.github.com/en/enterprise-cloud@latest/billing/reference/actions-runner-pricing)
- **2026 price change:** GitHub cut hosted-runner prices "by up to 39%" on January 1, 2026. It announced a $0.002/min "cloud platform charge" for self-hosted runner usage from March 1, 2026, then wrote: "We're postponing the announced billing change for self-hosted GitHub Actions to take time to re-evaluate our approach." No new date is given. — [GitHub Changelog, 2025-12-16](https://github.blog/changelog/2025-12-16-coming-soon-simpler-pricing-and-a-better-experience-for-github-actions/); [GitHub Resources, 2026 pricing changes](https://resources.github.com/actions/2026-pricing-changes-for-github-actions/)
- **Third-party runners (2026, third-party sources that conflict with each other, so check the vendor pages):** Blacksmith claims to be about 33% cheaper per minute than GitHub ($0.004/min at 2 vCPU x64) and gives 3,000 free 2-vCPU minutes per month. Namespace is about $0.002/min at 2 vCPU prepaid. Ubicloud is about $0.00125 to $0.002/min at 2 vCPU (Linux only). Depot is reported at $0.004 or $0.006/min at 2 vCPU. — [dev.to, GitHub Actions Cost Index 2026](https://dev.to/kalemi/the-github-actions-cost-index-2026-h1g); [dev.to, Blacksmith pricing explained](https://dev.to/kalemi/blacksmith-ci-pricing-explained-271g); [Better Stack, Ubicloud alternatives](https://betterstack.com/community/comparisons/ubicloud-alternatives/); [cicdpipelinecost.com, Depot vs Namespace vs Blacksmith](https://cicdpipelinecost.com/depot-vs-namespace-vs-blacksmith)
- **Buildkite hosted agents:** Pro plan, $0.004 per Linux vCPU-minute (search snippet of the pricing page). — [Buildkite pricing](https://buildkite.com/pricing/)
- **AWS EC2 Mac (Oct 2026):**
  - mac-m4.metal is about $1.23/h on demand in us-east-1, with a 24-hour minimum allocation (about $29.52). It is about $1.353/h in eu-west-1.
  - mac-m4pro.metal is about $1.97/h (about $47.28 minimum).
  - Mac instances run on Dedicated Hosts, billed per second after the 24-hour minimum (required by Apple's macOS SLA), with no Spot.
  - One article's "$0.65/h" conflicts with all other sources.
  - — [Vantage, mac-m4.metal](https://instances.vantage.sh/aws/ec2/mac-m4.metal); [runs-on, mac-m4](https://go.runs-on.com/instances/ec2/mac-m4); [Computing for Geeks, EC2 Mac](https://computingforgeeks.com/ec2-mac-instance/); [AWS News Blog, M4 and M4 Pro Mac instances](https://aws.amazon.com/blogs/aws/announcing-amazon-ec2-m4-and-m4-pro-mac-instances)
- **Apple 2-VM limit (macOS 27 EULA, Sept 2026 thread):**
  - The EULA permits "up to two (2) additional copies or instances" of macOS in VMs on each Apple computer, "except as otherwise provided in writing" by Apple.
  - Apple DTS (Quinn): "Virtualization enforces this cap for Mac VMs (VZMacPlatformConfiguration). But has no fixed cap for Linux VMs (VZGenericPlatformConfiguration)."
  - The thread shows no route to written permission for more.
  - — [Apple Developer Forums, MacOS 27 EULA: more than 2 VMs per machine?](https://developer.apple.com/forums/thread/845455?answerId=906368022); [Eclectic Light, How Apple limits VMs (2022)](https://eclecticlight.co/2022/08/04/virtualisation-on-apple-silicon-macs-8-how-apple-limits-vms/)
- **Tart:**
  - The Cirrus Labs LICENSE is the Fair Source License v0.9 with "Use Limitation: 100 users", where a user is "a single core of a central processing unit (CPU) used by the product". Free use is therefore up to 100 cores.
  - One source reports that the project moved to `openai/tart` under FSL-1.1-ALv2. This is **unverified** and conflicts with the Cirrus LICENSE.
  - Reported prices ("from $1000/month", "Cirrus Runners $150/month per runner") are **unverified** secondary claims.
  - — [GitHub, cirruslabs/tart LICENSE](https://www.github.com/cirruslabs/tart/blob/main/LICENSE); [Computing for Geeks, install Tart](https://computingforgeeks.com/install-tart-macos-linux-vms-apple-silicon/); [AlternativeTo, Tart](https://alternativeto.net/software/tart/about/)
- **Firecracker (official spec):**
  - It takes "<= 125 ms" from the InstanceStart API call to the guest's `/sbin/init` (minimal kernel, serial console off).
  - The VMM memory overhead is "<= 5 MiB" for a 1 vCPU, 128 MiB microVM, depending on the workload.
  - The design doc (as quoted in a fork) gives a steady mutation rate of "5 microVMs per host core per second" (for example, 180/s on 36 cores). The "150/s per host" figure is secondary.
  - Firecracker is a KVM-based Linux VMM, so it does not run on macOS hosts.
  - — [Firecracker SPECIFICATION.md](https://raw.githubusercontent.com/firecracker-microvm/firecracker/main/SPECIFICATION.md); [Firecracker design.md](https://raw.githubusercontent.com/firecracker-microvm/firecracker/main/docs/design.md); [combust-labs fork design.md](https://github.com/combust-labs/firecracker/blob/master/docs/design.md); [Agache et al., Firecracker, NSDI 2020 (PDF)](https://css.csail.mit.edu/6.566/2023/readings/firecracker.pdf)
- **BuildBuddy remote execution:** tiers are Personal (up to 80 Linux cores), Team (up to 800) and Enterprise (unlimited). Mac cores are "$45 / core" (period not shown in the snippet). Other pricing is by quote. I found no per-CPU-hour price. — [BuildBuddy pricing](https://buildbuddy.io/pricing)
- **Go has no REAPI remote execution:** remote execution services (BuildBuddy, EngFlow) work through Bazel-style REAPI clients. A Go issue commenter notes that most Go users use "go build" or Bazel. — [golang/go#52387](https://golang.org/issue/52387)
- **Remote caching for plain `go`:** Go 1.24 added GOCACHEPROG, which lets the go command query an external cache program. Implementations include `vearutop/gocacheprog`, `platacard/cacheprog` and `richardartoul/gobuildcache`. — [platacard/cacheprog](https://github.com/platacard/cacheprog); [pkg.go.dev, gocacheprog](https://pkg.go.dev/github.com/vearutop/gocacheprog@v0.0.20); [pkg.go.dev, gobuildcache](https://pkg.go.dev/github.com/richardartoul/gobuildcache@v1.5.0)
- The Go build cache is "NOT safe for multiple processes on different machines to share a cache directory", so a network-shared GOCACHE is not an option. — [Go source, cmd/go/internal/cache/cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go)

### Inferences
- **Cost per core-hour** (price/min * 60 / cores, GitHub list prices):
  - Linux x64: 2-core $0.18; 8-core $0.165; 16-core $0.158; 32-core $0.154; 64-core $0.152.
  - Linux arm64: 2-core $0.15; 8-core $0.105; 16-core $0.098; 64-core $0.092.
  - macOS: 3/4-core $0.93 to $1.24; 12-core Intel $0.385; 5-core M2 Pro $1.22.
  - macOS costs about 4x to 13x more than Linux arm64 per core-hour.
  - Buildkite's $0.004/vCPU-min is $0.24/vCPU-h, which is more than GitHub's Linux x64 at $0.18/core-h.
  - AWS mac-m4.metal at $1.23/h is about $898/month if held continuously (730 h). The 24-hour minimum makes it unsuitable for bursty per-job use.
- **Remote sizing at 10x:**
  - About 27 concurrent runner-jobs (Q1), or about 33 runners at beta = 1.
  - If each floor uses an 8-core arm64 runner ($0.84/h) for its 4.0 wall-clock hours, the cost is about $3.36 per merged change, or about $22.5/h at 6.7 changes/h. With x64 8-core ($1.32/h) it is about $5.28 per change.
  - These are upper bounds. The real CPU-time per floor is probably much lower than 4.0 lane-hours, because that figure includes contention-inflated and lock-waiting time.
- **Per-minute rounding:** GitHub rounds each job up to a whole minute, so many short jobs pay overhead. For example, a 2.2-minute job is billed 3 minutes (+36%). Batch small floors into fewer jobs.
- **One Mac host with VMs gives isolation, not capacity.** Linux VMs (no cap) can hard-cap CPU per lane and run Linux-portable tests. All guests still share the same physical cores, so they bound alpha but do not add throughput.
- **Remote runners lose the host's shared warm GOCACHE.** Without GOCACHEPROG, a remote cache or warm runner images, each remote floor pays cold-compile cost. This can cancel much of the gain from offloading.
- **Split by platform:** Linux runners (GitHub arm64 larger, or cheaper third parties) for the bulk of Go tests. The macOS host, or a small number of macOS runners, only for the darwin-tag and macOS-specific floors.

### Gaps
- I found no reliable 2025 to 2026 benchmark of Go build and test speed on macOS runners against Linux runners (only prices).
- I found no per-CPU-hour figure for BuildBuddy or EngFlow remote execution. EngFlow pricing was not found.
- Official Tart or Cirrus pricing tiers and the current project owner and license could not be confirmed (tart.run/licensing returned 404).
- Bare-metal Linux costs for a self-hosted fleet (for example Hetzner, or AWS Graviton on demand) were not researched in this pass.
- The EC2 Mac core counts for each instance were not fetched, so a per-core-hour figure for EC2 Mac is not given.

## Q4. Lock contention and serialization: patterns better than one global lock for shared test resources

### Takeaway
The current lock is a single-server queue with a 15-minute timeout that then admits unlimited concurrency. It adds up to 15 minutes of latency for each floor and still allows the load spikes it should stop. Use a fair (FIFO) counting semaphore sized to the CPU budget. Keep per-resource locks only for resources that are truly exclusive. Add load-based or latency-based admission (make `-l` style, or Netflix-style adaptive limits) that queues work and never bypasses the limit on timeout.

### Cited Findings
- **GNU make job slots and load-based admission:** `-j N` sets "the number of recipes to execute at once". `-l`/`--max-load` with a load value means that "when make goes to start up a job, and it already has at least one job running, it checks the current load average". If the load is not below the limit, make waits until the load drops or other jobs finish. — [GNU make manual, Parallel execution](https://www.gnu.org/software/make/manual/html_node/Parallel.html)
- **GNU make jobserver:** a token protocol that controls the number of active jobs across recursive invocations. Participating tools must return job slots when they finish. rustc takes part through MAKEFLAGS. — [GNU make manual, Job Slots](https://www.gnu.org/software/make/manual/html%5fnode/Job-Slots.html); [rustc book, jobserver](https://doc.rust-lang.org/rustc/jobserver.html)
- **cmd/go does not take part in the jobserver.** golang/go#36868, "cmd/go: support POSIX jobserver" (opened Jan 2020), says a driving build system "cannot safely start multiple Go builds without overloading the system". It proposes reading `--jobserver-auth=R,W` from MAKEFLAGS. The issue was open in the snapshots found. golang/go#52387 (Apr 2022, compiler jobserver) is labeled NeedsInvestigation. — [golang/go#36868](https://golang.org/issue/36868); [golang/go#52387](https://golang.org/issue/52387)
- **Adaptive concurrency limits (Netflix, 2018):** the service limit is "normally calculated using Little's law". The goal is to find the limit automatically with no centralized coordination. Gradient2 compares long-term and short-term RTT to detect queueing. The Rust port computes gradient = clamp(tolerance * longRTT / shortRTT, 0.5, 1.0) and newLimit = gradient * limit + queueSize. An AIMD variant adds 1 while latency is within tolerance and cuts by a backoff multiplier above a threshold. The formula wording differs between secondary sources, so check it against the Netflix repo. — [Netflix Tech Blog, Performance under load](https://netflixtechblog.medium.com/performance-under-load-3e6fa9a60581); [tower-acc Gradient2 (Rust port)](https://docs.rs/tower-acc/0.1.1/src/tower_acc/gradient2.rs.html); [Kleiman, SREcon23 slides (PDF)](https://www.usenix.net/sites/default/files/conference/protected-files/sre23amer_slides_kleiman.pdf); [Vikas Kumar, concurrency control and load shedding part 2](https://vikas-kumar.medium.com/handling-overload-with-concurrency-control-and-load-shedding-part-2-6b8b594d4405)
- **Contention even inside Go's own cache:** Go now writes the trim timestamp "before we start trimming to reduce the chance that multiple invocations try to trim at the same time, causing contention in CI (#76314)". — [Go source, cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go)

### Inferences
- **Why the current design fails:**
  - A global mutex is c = 1. Kingman gives wait/service = rho/(1 - rho) * variability, which explodes as floor demand nears one floor's duration per floor interval.
  - The 15-minute fallback converts excess demand into uncontrolled parallel floors. The host then gets both the latency (up to 15 minutes per floor) and the overload (load above 30). With the 8 h of wait observed, at least 32 floors queued.
- **Recommended replacement, in order of simplicity:**
  1. **Counting semaphore of CPU tokens** (jobserver-like, host-wide). Total tokens T ≈ physical cores (or cores minus the agent and CLI headroom). Each floor takes k tokens and runs with `GOMAXPROCS=k` and `go test -p k`. The concurrent floors are then about T/k, and the CPU is no longer oversubscribed. Because cmd/go cannot read jobserver tokens (#36868), the runner must take the tokens before it starts `go`.
  2. **FIFO (ticket) ordering on the semaphore** for fairness and predictable waits. Optionally use priority classes (for example, merge-train floors before speculative lane floors).
  3. **Per-resource locks** only for truly exclusive resources (a fixed port, a shared tmux server, a shared fixture directory). Unrelated floors then no longer serialize on one lock.
  4. **Admission by load and latency:** do not start a new floor while the 1-minute load average is above about 1.0 to 1.2 times the cores, as in make `-l`. Better, adapt the token count with AIMD on floor duration against baseline, in the style of Netflix Gradient2.
  5. **No timeout bypass:** on a timeout, re-queue or shed (defer the lane), and never run unthrottled.
- **Rough capacity under a token semaphore:** floors/hour = (T/k) / floor_duration. For example, 12 tokens with k = 4 gives 3 concurrent floors. With 20-minute floors that is about 9 floors/hour on one host. This is a hypothetical calculation. Measure the real floor CPU time and duration.

### Gaps
- I found no published case study of replacing a global CI test lock with a token semaphore that reports before and after numbers.
- I did not check the current status (open, closed or implemented) of golang/go#36868 on the live issue page.
- I did not fetch the exact Gradient2 formula from the Netflix `concurrency-limits` repository.

## Q5. Go-specific host limits: many concurrent `go test` processes (GOMAXPROCS, -p, memory, build cache and trimming, disk I/O) and best practice

### Takeaway
Each `go test ./...` defaults to `-p = GOMAXPROCS = NCPU` packages at once, and each test binary defaults to `-parallel = GOMAXPROCS`. Five uncoordinated lanes therefore ask for about 5 x NCPU concurrent package builds and tests. That matches load averages above 30. Give each concurrent floor an explicit share (`GOMAXPROCS=k`, `-p k`, with the total about equal to the cores) and share one GOCACHE on the host, which is safe across processes on one machine. On macOS, also allow for XProtect and syspolicyd scans of each newly linked test binary.

### Cited Findings
- **-p and -parallel:** `-p` caps how many packages build or test at once and defaults to the CPU count (GOMAXPROCS). `-parallel` caps parallel tests inside one test binary and defaults to GOMAXPROCS. "Setting -parallel to values higher than GOMAXPROCS may cause degraded performance due to CPU contention." — [go-testflag man page (Debian)](https://manpages.debian.org/trixie/gccgo-go/go-testflag.7.en.html); [golang/go#50719, testing.ParallelCount proposal](https://golang.org/issue/50719)
- **Three Dots Labs (Oct 17, 2024):**
  - By default, tests within a package run sequentially. `t.Parallel()` helps only for blocking (I/O or sleep) tests and slows lightweight unit tests.
  - On a simulated 1-core runner, `-parallel 128 -p 16` brought the runtime near the longest single test.
  - Do not set GOMAXPROCS above the real core count, because it increases context switching and slows CPU-bound tests.
  - `-count=1` disables cached test results. The `vgt` tool visualizes `go test -json` timing and waiting.
  - — [Three Dots Labs, Optimising and visualising Go tests parallelism](https://threedots.tech/post/go-test-parallelism/)
- **Go 1.25 (released 2025-08-12), container-aware GOMAXPROCS:** on Linux, if the cgroup CPU bandwidth limit is lower than the logical CPU count, GOMAXPROCS defaults to that limit. The runtime also re-checks the limit periodically and adjusts. It can be disabled (`containermaxprocs=0`), and an explicit GOMAXPROCS overrides it. GOMEMLIMIT is reportedly not container-aware (secondary). This applies to Linux runners and containers, not to macOS processes. — [Go 1.25 release notes](https://tip.golang.org/doc/go1.25); [Go Blog, Container-aware GOMAXPROCS](https://go.dev/blog/container-aware-gomaxprocs); [levelup.gitconnected, what's still missing](https://levelup.gitconnected.com/container-aware-resource-management-in-go-the-problem-go-1-25s-fix-and-what-s-still-missing-211b2e3aeb76)
- **Build cache concurrency:** multiple go processes on one machine "will coordinate using operating system file locks and may duplicate effort but will not corrupt the cache". Sharing a cache directory across machines is NOT safe. There is a known TODO race where a trim `Remove` can race another go command writing the same file. — [Go source, cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go)
- **Build cache trimming:**
  - `mtimeInterval = 1h` (the mtime is refreshed at most hourly on use), `trimInterval = 24h` (scan at most once a day) and `trimLimit = 5 * 24h` (delete entries unused for at least 5 days). The rationale is that "essentially all reuse of cached entries happened within 5 days of the previous reuse".
  - Trimming by size or disk usage is not supported, and the cutoff is not configurable (a proposal exists). The `trim.txt` far-future trick is ignored if the timestamp is more than 1 h in the future.
  - `go clean -cache` removes the whole cache.
  - — [Go source, cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go); [golang/go#69565](https://golang.org/issue/69565); [go clean man page](https://manpages.ubuntu.com/manpages/noble/man1/go-clean.1.html); [GitLab Gitaly MR, clean Go build cache above a threshold](https://gitlab.com/gitlab-org/gitaly/-/merge_requests/4765)
- **macOS first-run scanning:**
  - When a new process launches, the kernel calls amfid, which calls syspolicyd. Eclectic Light describes an XProtect Yara scan and a Gatekeeper evaluation before a new command tool runs.
  - The nextest docs say XProtect "can cause nextest runs to be significantly slower". A Rust article claims up to 6x faster test suites with XProtect exclusions for terminal apps (**unverified**).
  - golang/go#37885 (2020) reports syspolicyd at about 100% CPU while a Go binary hung, and the Go team could not act without knowing the policy.
  - `go test` links a fresh test binary per package, so each binary can pay this cost.
  - — [Eclectic Light, Checking code can take longer now (May 2025)](https://eclecticlight.co/2025/05/04/last-week-on-my-mac-checking-code-can-take-longer-now/); [nextest, macOS installation notes](https://nexte.st/docs/installation/macos/); [golang/go#37885](https://golang.org/issue/37885); [dev.to, syspolicyd and Go binaries](https://dev.to/lei_tang_a062427a571e681f/your-go-binary-wont-run-on-macos-syspolicyd-is-the-culprit-5h01); [LavX News, XProtect and Rust builds](https://news.lavx.hu/article/macos-xprotect-the-hidden-performance-tax-on-rust-builds-and-how-to-fix-it)
- **Coordinating many go commands is unsolved upstream:** cmd/go does not support the POSIX jobserver (#36868, open in the snapshots found), so concurrent go invocations cannot share one parallelism budget. — [golang/go#36868](https://golang.org/issue/36868)

### Inferences
- **Oversubscription arithmetic:** with C cores and F uncoordinated concurrent floors, each floor may run up to C packages (`-p`), and each test binary may run up to C parallel tests. The runnable threads can then be F x C or more. For example, C = 12 and F = 3 gives 36+, which is in line with the observed load above 30 at about 2.7 average concurrent host jobs.
- **Best practice for many concurrent floors on one Mac:**
  - Set a per-floor CPU share k from the host token semaphore (Q4). Export `GOMAXPROCS=k` and pass `-p k` (or `GOFLAGS=-p=k`; GOFLAGS is the cmd/go default-flags variable, which I did not fetch). Keep the total k across floors at or below the physical cores.
  - Keep `-parallel` at or below k for CPU-bound tests. Raise it only for I/O-bound packages.
- **Keep one shared GOCACHE (and GOMODCACHE) on the host for all lanes and worktrees.** It is safe across processes and gives cross-lane compile and test-result reuse. Moving to remote runners loses this unless GOCACHEPROG or warm images replace it.
- **Do not use `-count=1` everywhere.** It disables test-result caching, which on a shared cache is the cheapest throughput gain for unchanged packages. Keep `-count=1` for the specific tests that must re-run.
- **Disk:** the default 5-day trim does not bound size. A busy multi-lane host can grow GOCACHE without bound until disk is full, as the user's memory notes on disk-full failures already record. Size-based cleanup must be external (scheduled `go clean -cache`, or a custom pruner) and must not run during active floors, because of the Remove/write race.
- **macOS scan cost** scales with the number of distinct test binaries linked for each floor. Running Linux-portable floors on Linux runners removes it. On the Mac, an XProtect exclusion for the runner (Developer Tools setting) may help, but this is not verified for Go and current macOS.

### Gaps
- I found no authoritative source on the memory footprint of concurrent `go test` link steps, or on peak RSS for each package build, so a memory-per-floor sizing number is missing.
- I found no source on SSD and disk I/O limits for concurrent Go builds on Apple Silicon.
- I found no benchmark of XProtect overhead specifically for `go test` on macOS 26 or 27.
- I did not fetch the official `go help testflag` and `go help environment` text (the man-page mirrors were used instead).
