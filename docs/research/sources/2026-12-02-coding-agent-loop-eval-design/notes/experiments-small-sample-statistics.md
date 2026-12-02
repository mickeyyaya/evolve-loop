# Controlled experiments and small-sample statistics for attributing a latency or throughput change to one change

Scope: methods to attribute a latency or throughput change in a coding-agent pipeline to one change. A "wave" gives about 20 to 35 cycles. Cycle durations are heavy-tailed, and the host is shared with varying load. Research date: 2026-12-02. Each finding carries its source date. Findings older than 2025 are marked "(older: YYYY)".

Note on the formulas: where a source gives a formula, it is in Cited Findings. Arithmetic that applies a cited formula to n = 20 to 35 is in Inferences and is labelled as derived.

---

## 1. Online controlled experiments (Kohavi, Tang, Xu): design principles, guardrails, sample ratio mismatch, novelty effects, and what applies when the units are pipeline cycles

### Takeaway
The trustworthiness machinery of online experiments carries over directly when the units are cycles. That machinery is randomized assignment, a pre-declared primary metric, guardrail metrics, a sample-ratio-mismatch (SRM) check, and skepticism toward surprising results (Twyman's law). Two adaptations are needed. First, "SRM" becomes "differential attrition of cycles", such as crashes, timeouts and aborts per arm. Second, novelty and primacy effects become warm-up, cache and learned-state effects after a configuration flip. The biggest small-n hazard is the winner's curse. An underpowered test that does reach significance overstates the effect.

### Cited Findings
- *Trustworthy Online Controlled Experiments* (Kohavi, Tang, Xu; Cambridge University Press, older: 2020) covers guardrails, Twyman's law, carryover effects and network interactions. It draws on companies that each run more than 20,000 controlled experiments a year. — [Cambridge front matter](https://assets.cambridge.org/97811087/24265/frontmatter/9781108724265_frontmatter.pdf); [book index (lists "novelty effect, detecting")](https://assets.cambridge.org/97811087/24265/index/9781108724265_index.pdf)
- Twyman's law: "any figure that looks interesting or different is usually wrong." The book gives a full chapter to Twyman's law and experiment trustworthiness (older: 2020). — [Cambridge chapter page](https://www.cambridge.org/core/books/trustworthy-online-controlled-experiments/twymans-law-and-experimentation-trustworthiness/886425EC1B92BD23A0DC5E6817785190)
- Kohavi et al. KDD 2012, "Trustworthy online controlled experiments: five puzzling outcomes explained" (older: 2012). Its sections cover primacy effects and novelty-like patterns, where the treatment effect appears to change over time and so needs a time-series view of the effect. — [Kohavi et al. 2012 PDF](https://draft.epsy5221.education.uconn.edu/wp-content/uploads/sites/2358/2019/04/Kohavi-et-al-2012-Trustworthyness-of-research.pdf)
- SRM taxonomy: Fabijan, Gupchup, Gupta, Omhover, Qin, Vermeer, Dmitriev, "Diagnosing Sample Ratio Mismatch in Online Controlled Experiments: A Taxonomy and Rules of Thumb for Practitioners" (KDD, older: 2019). It classifies SRM causes by the experiment stage where they arise, for example assignment, execution, log processing and analysis. — [bibtex entry](https://bibtex.github.io/KDD-2019-FabijanGGOQVD.html); [taxonomy of causes (Vermeer)](https://lukasvermeer.nl/srm/docs/causes/)
- SRM detection rule: Microsoft ExP uses a chi-squared goodness-of-fit test on the arm counts with a conservative threshold of **p < 0.0005** to limit false alarms. Diagnosis is two steps, detection and then differential diagnosis of the root cause. (Microsoft Research article; date not shown in the retrieved text.) — [Microsoft ExP: Diagnosing SRM](https://www.microsoft.com/en-us/research/articles/diagnosing-sample-ratio-mismatch-in-a-b-testing/)
- Spotify Confidence uses a stricter SRM threshold, **p < 0.001**, and chose it deliberately to avoid false alarms (glossary, current 2026). — [Spotify Confidence: SRM](https://confidence.spotify.com/glossary/sample-ratio-mismatch.md)
- The standard chi-squared SRM check is a fixed-n test. Anytime-valid multinomial tests exist for continuous monitoring (older: 2020). — [Lindon & Malek, arXiv 2011.03567](https://arxiv.org/pdf/2011.03567)
- Guardrails and power, Kohavi, Linowski, Vermeer, Gelman, Imbens et al., "Power Analysis is Essential", arXiv 2512.24521. It was submitted 30 Dec 2025, revised to v3 on 6 Apr 2026, and published in Econ Journal Watch 23(1), 2026. It states that "underpowered studies (below 50% power) suffer from the winner's curse": a significant estimate from such a study must exaggerate the true effect. The original study reported a 55% CTR lift at p = 0.037. High-powered replications found effects "approximately two orders of magnitude smaller", with 95% CIs that include zero. — [arXiv 2512.24521](https://arxiv.org/abs/2512.24521)
- The same 2026 Kohavi et al. work describes SRM as a guardrail that flags an experiment as untrustworthy when an unlikely event occurs. (Search excerpt; I did not verify this against the full text.) — [arXiv 2512.24521 PDF](https://arxiv.org/pdf/2512.24521)
- Rule of thumb for sample size per arm: **n ≈ 16σ²/δ²**, where σ² is the metric variance and δ the minimum detectable effect. It assumes α = 0.05 (two-sided), power 0.8, equal arms and approximate normality (older: 2023). — [arXiv 2305.16459](https://ar5iv.labs.arxiv.org/html/2305.16459); [Evan Miller, "How Not To Run an A/B Test"](https://www.evanmiller.org/how-not-to-run-an-ab-test.html)
- Kohavi's note adjusts the rule to **n ≈ 24σ²/δ²** at α = 0.01 and attributes the base formula to van Belle (2002) (older: 2022). — [Kohavi shared doc (PDF export)](https://docs.google.com/document/d/1sRKParLv0UdOsdAJDTKxPRJstkEDP2Rg/export?format=pdf)
- If you halve the MDE, the sample size goes up 4×. If you double the variance, the sample size doubles (Spotify glossary, 2026). — [Spotify Confidence: sample size](https://confidence.spotify.com/glossary/sample-size)

### Inferences
- **Unit of randomization = cycle, unit of analysis = cycle, and the wave is a cluster or block.** Cycles in one wave share host conditions. A before-wave against after-wave comparison therefore confounds the change with that wave's host load, task mix and model or API latency. Effectively it has n = 1 cluster per arm for the time component. This is the same problem that switchback analysis handles at the time-window level (§3, §5).
- **The SRM analog for cycles** is a comparison of the number of cycles started per arm with the number of cycles that reached the metric. If the change makes slow cycles time out or abort, and aborted cycles drop out of the latency sample, the surviving cycles look faster through survivorship bias. With about 30 cycles a chi-squared test at p < 0.0005 has almost no power. The practical rule is therefore deterministic: record started, completed, aborted and timed-out counts per arm, and treat any asymmetry in attrition as a blocker for interpretation. Do not rely on a test to find it.
- **Guardrails for a pipeline** would be cycle success or audit-pass rate, timeout or abort rate, token or cost per cycle, and retry counts. A latency win that moves any of these is not a clean win.
- **The novelty and primacy analog** is cold caches after a flip, build caches, model prompt caches, the first cycles after a binary rebuild, and agent memory or instinct state that builds up. Plot the per-cycle effect against cycle index within the wave. Consider discarding the first k cycles after a flip, with k declared in advance.
- Twyman's law plus the winner's curse: with n ≈ 20 to 35 per arm and heavy tails, a single significant "40% faster" result is more likely inflated than real. Replicate it in a second wave before attributing it.

### Gaps
- I could not retrieve the book's full text on novelty and primacy detection. The index only confirms that the book covers "detecting" novelty effects. No source gives a published rule of thumb for warm-up exclusion in agent pipelines.
- No source treats "pipeline cycles as units" explicitly. The mapping above is inference.

---

## 2. Non-parametric tests and estimators for heavy-tailed latency: Mann-Whitney U, KS, bootstrap CIs, Hodges-Lehmann shift, MDE and power at n ≈ 20 to 35, and how benchstat decides a difference is real

### Takeaway
For heavy-tailed durations at small n, use rank-based methods. Mann-Whitney U, or Wilcoxon rank-sum, tests for a difference. The Hodges-Lehmann shift, the median of all pairwise differences, estimates its size, with a CI from inverting the rank test. This is benchstat's approach: Mann-Whitney U, α = 0.05, median ± CI, at least 10 and ideally 20 runs, with before and after runs interleaved. Mann-Whitney is a test of stochastic dominance, not of medians. Plain percentile or BCa bootstrap CIs for a median are unreliable at small n. With the 16σ²/δ² rule, 20 to 35 cycles per arm detect only shifts of about 0.7 to 0.9 standard deviations.

### Cited Findings
- **benchstat (Go perf tooling, golang.org/x/perf/cmd/benchstat; version published Nov 17, 2026):** "median for summaries, and the Mann-Whitney U-test for A/B comparisons". The default unit assumption is `assume=nothing`. `assume=exact` is for noise-free measures such as binary size. It "uses an ɑ threshold of 0.05". It "computes the median and the confidence interval for the median". "~" means "benchstat did not detect a statistically significant difference between the two inputs". "Each benchmark should be run at least 10 times", with the tip "at least 10, ideally 20". Pick the count and stick to it. — [pkg.go.dev benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- benchstat on noise and ordering (Nov 2026): use an otherwise idle machine, with no battery power and no thermal throttling. "The best way to do this is to interleave before and after runs", rather than all "before" runs then all "after" runs. — [pkg.go.dev benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- benchstat on multiple testing (Nov 2026): do not keep "rerunning your benchmarks until it reports a significant change". At α = 0.05 about 5% of no-change comparisons will show a change. With many benchmarks, expect about 5% to show a change by chance. Statistical significance is not a large effect. — [pkg.go.dev benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- Divine et al., "The Wilcoxon-Mann-Whitney Procedure Fails as a Test of Medians", *The American Statistician* 72(3):278-286 (older: 2018). Counter-examples show that WMW is not a test of medians. It tests stochastic equality, P(X > Y) = P(Y > X), and is a median test only when the shapes and spreads are the same. — [RePEc record](https://econpapers.repec.org/RePEc:taf:amstat:v:72:y:2018:i:3:p:278-286); [Yasenov summary](https://vyasenov.github.io/blog/wmw-test-fails-medians.html)
- Hodges-Lehmann (HL) two-sample shift = the median of all pairwise differences between the two samples. Its asymptotic relative efficiency under normality is 3/π ≈ 0.955 relative to the mean, and it can exceed 1 for heavier-tailed distributions (arXiv 2610.34997, Oct 2026; Hodges & Lehmann 1963). — [arXiv 2610.34997](https://arxiv.org/pdf/2610.34997); [metricgate HL docs](https://metricgate.com/docs/hodges-lehmann-estimator/)
- The HL shift is "at least 86.6% as efficient as any other estimator of the shift parameter" (Hollander, 2014). The two-sample CI comes from inverting the rank-sum test (Moses), as cited in a clinical-trial statistical analysis plan (older: ~2014). — [ClinicalTrials.gov SAP NCT01913353](https://cdn.clinicaltrials.gov/large-docs/53/NCT01913353/SAP_000.pdf); [Wikipedia: Hodges-Lehmann](https://en.wikipedia.com/wiki/Hodges%E2%80%93Lehmann_estimate)
- R tooling: DescTools::HodgesLehmann. Versions differ on whether the CI is implemented (current docs). — [DescTools reference](https://andrisignorell.github.io/DescTools/dev/reference/HodgesLehmann.html)
- Bootstrap CIs for a median at small n: the sample median is non-smooth, so bootstrap resamples take very few distinct values. Normal-based and basic intervals then fit poorly (R-help, older: 2007 and 2009). An exact order-statistic interval at n = 11 gives about 98.8% coverage, which is conservative (older: 2009). — [R-help 2009](https://stat.ethz.ch/pipermail/r-help/2009-August/402967.html); [R-help 2007 (Ripley)](https://stat.ethz.ch/pipermail/r-help/2007-January/124580.html)
- Bootstrap intervals for sample quantiles tend to be conservative because of discreteness. Randomization can restore the correct size (Jentsch & Leucht; date not shown, about 2014-15). — [Jentsch & Leucht](https://madoc.bib.uni-mannheim.de/36588/1/Jentsch_und_Leucht_14-15.pdf)
- BCa fails for the median: the jackknife values for the acceleration term take at most three distinct values (arXiv 2601.17103, Jan 2026). The percentile bootstrap performs poorly for small samples in general (older: 2016). — [arXiv 2601.17103](https://arxiv.org/pdf/2601.17103); [PMC4784504](https://pmc.ncbi.nlm.nih.gov/articles/PMC4784504)
- On cloud microbenchmarks, the Wilcoxon rank-sum test detected smaller slowdowns than bootstrapped CIs (Laaber, Scheuner, Leitner, Empirical Software Engineering, older: 2019). — [Laaber et al. EMSE 2019 (Chalmers)](https://research.chalmers.se/publication/511491/file/511491_Fulltext.pdf); [PeerJ preprint](https://peerj.com/preprints/3507)
- Hunter (DataStax, ICPE 2023, older: 2023) rejected Mann-Whitney U for change-point significance because it "needed about 30 points to be conclusive", whereas the E-divisive variants worked with about 4 to 7 points. — [Hunter, arXiv 2301.03034](https://ar5iv.labs.arxiv.org/html/2301.03034)
- Kalibera & Jones, "Rigorous Benchmarking in Reasonable Time" (ISMM, older: 2013), recommends reporting effect-size confidence intervals (ratio of means with a CI) rather than bare p-values. The follow-up is "Quantifying Performance Changes with Effect Size Confidence Intervals" (arXiv 2007.10899, older: 2020). — [Kent repository](https://kar.kent.ac.uk/id/document/3127886); [arXiv 2007.10899](https://ar5iv.labs.arxiv.org/html/2007.10899)
- Sample-size rule n ≈ 16σ²/δ² at α = 0.05 and 80% power, and 24σ²/δ² at α = 0.01. (See §1 for the sources.) — [arXiv 2305.16459](https://ar5iv.labs.arxiv.org/html/2305.16459); [Kohavi doc](https://docs.google.com/document/d/1sRKParLv0UdOsdAJDTKxPRJstkEDP2Rg/export?format=pdf)

### Inferences
- **MDE at this n (derived from n = 16σ²/δ², so δ_MDE = 4σ/√n, at α = 0.05 and 80% power):**
  - n = 20 per arm gives δ ≈ 0.89σ. n = 25 gives ≈ 0.80σ. n = 30 gives ≈ 0.73σ. n = 35 gives ≈ 0.68σ.
  - If one wave is split into two arms (10 to 17 per arm), δ ≈ 1.26σ at n = 10 and ≈ 0.97σ at n = 17.
  - At α = 0.01 (24σ²/δ²) multiply each δ by about 1.22.
- **The same MDE on a log scale**, where the analysis suits heavy-tailed, multiplicative latency. The MDE as a ratio is exp(4·s_log/√n), where s_log is the SD of ln(duration). These s_log values are assumptions for illustration, not measurements.
  - At s_log = 0.5 and n = 25 per arm the ratio is about 1.49, which means only changes of ±49% or more are reliably detected.
  - At s_log = 0.3 and n = 25 it is about 1.27.
  - At s_log = 0.5 and n = 12 per arm it is about 1.78.
  - Measure s_log from A/A waves before planning.
- **Rank-test efficiency:** the 16σ²/δ² rule is for a t-test. Mann-Whitney's efficiency relative to the t-test is about 0.955 under normality and never below about 0.864, and it can be far above 1 under heavy tails. The rule is therefore a reasonable, slightly conservative planning figure for rank tests on heavy-tailed data. The 0.955 and 0.864 figures are the classic values. The second is cited above via Hollander for the HL estimator.
- **The exact Mann-Whitney floor (arithmetic):** with k samples per arm, the smallest attainable two-sided p is 2/C(2k,k).
  - k = 3 gives 0.10, which can never reach significance at 0.05.
  - k = 4 gives 0.029.
  - k = 5 gives 0.008.
  - Very small per-arm counts, such as per-phase splits, can be mathematically incapable of significance.
- **What to report:**
  1. The HL shift, ideally on log durations, which gives a ratio, with a rank-inversion CI.
  2. The probability of superiority P(after < before), which is the quantity Mann-Whitney actually tests.
  3. Per-arm medians with exact order-statistic (binomial) CIs.

  Do not claim that "the median moved" from a Mann-Whitney p-value alone (Divine 2018).
- **Tails:** the p90 and p99 of cycle duration at n ≈ 30 rest on 3 points and 0 points respectively. Do not try to attribute a tail-percentile change from one wave. Use a tail-sensitive test such as Kolmogorov-Smirnov, which compares whole distributions, or pool waves.
- **Kolmogorov-Smirnov:** none of the sources gave small-n power figures for it. The general understanding is that it has less power than Mann-Whitney for pure location shifts but detects shape and scale changes, which is relevant if a change mainly trims the tail.

### Gaps
- I found no primary source with power tables for Mann-Whitney or Kolmogorov-Smirnov specifically under log-normal or Pareto latency at n = 10 to 35. Simulation from the pipeline's own A/A data is the reliable route.
- The benchstat page does not name its median-CI method. The Go source code would answer this, but I did not read it.

---

## 3. Variance reduction for noisy shared-host measurements: CUPED and covariate adjustment (host load as covariate), stratification, paired and interleaved designs, switchbacks, and randomized ordering

### Takeaway
At this n, variance reduction is worth more than any choice of test. Three methods have the strongest evidence:
1. **Concurrent paired execution** (duet benchmarking) and **randomized interleaved trials** (RMIT). These cancel shared-host noise by design: 2.3× to 12.5× accuracy gains, and ≤10% slowdowns detectable in the cloud.
2. **CUPED-style covariate adjustment.** The variance is multiplied by (1 − ρ²), but the covariate must not be affected by the treatment.
3. **Switchback or time-blocked designs** with analysis at the block level.

### Cited Findings
- **CUPED** (Deng, Xu, Kohavi, Walker, WSDM, older: 2013). It is a control-variate estimator, Ŷ_cv = Ȳ − θ(X̄ − E[X]), with θ = cov(Y,X)/var(X). At the optimal θ, var(Ŷ_cv) = var(Ȳ)(1 − ρ²), where ρ = corr(Y, X). The amount of variance removed is ρ² of the original. The original paper used a pre-experiment covariate for queries-per-user and reported a variance reduction of more than 45%. This is restated in arXiv 2108.02668 (Aug 2021). — [arXiv 2108.02668](https://arxiv.org/pdf/2108.02668); [arXiv 1501.00450](https://arxiv.org/pdf/1501.00450)
- CUPED with missing pre-period data: set the value to zero, following Section 4.2 of the original paper (Datadog docs, current 2026). — [Datadog CUPED docs](https://docs.datadoghq.com/experiments/statistics/cuped/)
- Deng and coauthors (arXiv 2312.02935, Dec 2023) generalize CUPED to Var[δ̂*] = Var[δ̂](1 − Cov²/(Var·Var)), which has the same (1 − ρ²) structure, with augmentation by other covariates. — [arXiv 2312.02935](https://arxiv.org/html/2312.02935v1)
- DoorDash **CUPAC** uses an ML prediction as the control covariate. It reduced the required test length by about 40% against no adjustment, and by 15 to 20% against other covariate methods. It shortened switchbacks by more than 25% at equal power (DoorDash blog; date not shown in the retrieved text, about 2020). — [DoorDash CUPAC](https://careersatdoordash.com/?p=1650)
- DoorDash switchback experiments randomize at the (region × time-window) unit and analyze at that unit level (original post, older: 2018). At platform scale, switchbacks have relatively low power, so Type II errors are more likely, and variance reduction is essential. — [DoorDash switchback 2018](https://careersatdoordash.com/?p=78); [DoorDash switchbacks at scale](https://careers.doordash.com/?p=5557)
- DoorDash compares four switchback analysis approaches on simulated A/A and A/B data: delivery-level, unit-level, unit-level with variance-reduction covariates, and multilevel models. Multilevel models account for the dependence among deliveries in a unit when estimating variance (DoorDash blog; date not shown). — [DoorDash switchback analysis methods](https://careers.doordash.com/?p=11043)
- Pankratev (DoorDash), arXiv preprints from 2026:
  - "Powerful Switchback Experiments – Or Not?" (arXiv 2606.03012, Jun 2026) derives a closed-form variance approximation. It argues that variance reduction aimed at **macro-level (time-window) shocks** gains more than reduction aimed at residual unit noise.
  - Companion papers compare CUPED, CUPAC and doubly robust estimators for switchbacks (arXiv 2606.27662) and give power-optimal covariate adjustment for unequal cluster sizes (arXiv 2607.27376, Jul 2026).
  - I read only the abstracts and excerpts. — [arXiv 2606.03012](https://arxiv.org/html/2606.03012); [arXiv 2606.27662](https://arxiv.org/pdf/2606.27662); [arXiv 2607.27376](https://arxiv.org/pdf/2607.27376)
- Bojinov, Simchi-Levi, Zhao, "Design and Analysis of Switchback Experiments" (arXiv 2009.00148; v1 Sep 2020, v4 Sep 2025):
  - The optimal switchback design comes from a minimax problem, and it depends on the assumed **order of carryover** m, meaning how many periods a treatment's effect persists.
  - Inference is by exact randomization-based p-values or a finite-population CLT that gives conservative CIs.
  - The paper includes theory for a misspecified m and a data-driven procedure to estimate m.
  - [arXiv 2009.00148](https://arxiv.org/abs/2009.00148v4); [HBS Working Knowledge summary](https://hbswk.hbs.edu/item/design-and-analysis-of-switchback-experiments)
- **Duet benchmarking** (Bulej, Horký, Tůma, Farquet, Prokopec, ICPE, older: 2020). It runs the two versions **concurrently** on the same machine and compares their relative performance, which filters out interference. The method yields paired measurements. Accuracy improved **2.3× to 12.5×** on ScalaBench and DaCapo, with larger gains on SPEC CPU 2017. It is viable for regression testing on bare metal and on cloud dedicated instances. — [arXiv 2001.05811](https://arxiv.org/pdf/2001.05811); [ICPE 2020 PDF](https://research.spec.org/icpe_proceedings/2020/proceedings/p100.pdf)
- The earlier duet study (MASCOTS, older: 2019) reported accuracy improvements of 114% to 683% over sequential measurement, depending on the platform. — [Bulej et al. 2019](https://d3s.mff.cuni.cz/files/publications/bulej_initial_2019.pdf)
- A study from Nov 2025 (arXiv 2511.03533) found that duet benchmarking gives largely correct results even at higher noise levels. Stronger process isolation still reduces false positives. — [arXiv 2511.03533](https://arxiv.org/html/2511.03533v1)
- **RMIT, randomized multiple interleaved trials** (Abedi & Brecht, ICPE, older: 2017), gives repeatable, fair comparisons in highly variable clouds across a 30-day trace. Randomizing the order of alternatives within each round is needed because the environment changes periodically. — [Abedi & Brecht ICPE 2017](https://research.spec.org/icpe_proceedings/2017/proceedings/p287.pdf); [researchr entry](https://researchr.org/publication/AbediB17)
- Laaber, Scheuner, Leitner (EMSE, older: 2019):
  - Cloud benchmark relative SD ranges from very low to **over 100%**.
  - Running test and control on the **same instances in randomized order (trial-based)** detects slowdowns of **10% or less** with high confidence. Sampling across different instances does much worse.
  - A minimal setup (1 trial, 1 instance) mostly catches only regressions above 20%. With 20 instances or 5 trials, a 1% median shift becomes detectable for some benchmarks.
  - A/A comparisons from few instances or trials produce false "changes".
  - The authors describe RMIT as a best practice.
  - [Laaber et al. EMSE 2019](https://research.chalmers.se/publication/511491/file/511491_Fulltext.pdf); [PeerJ preprint 2018](https://peerj.com/preprints/3507)
- Kalibera & Jones (older: 2013): put repetitions at the experimental level where most of the variance arises, whether between builds, executions or iterations. Their cost model gives the optimal number of repetitions per level for a time budget. — [Kent repository](https://kar.kent.ac.uk/id/document/3127886); [Julia Evans summary 2016](https://jvns.ca/blog/2016/07/23/rigorous-benchmarking-in-reasonable-time/)
- Netflix: anytime-valid regression adjustment (the sequential analog of CUPED) "clearly reduces the time taken by canary tests" (arXiv 2210.08589, older: 2022). — [arXiv 2210.08589](https://arxiv.org/pdf/2210.08589)
- CodSpeed avoids wall-clock noise for micro-benchmarks with a **CPU-simulation** instrument, which claims less than 1% variance and excludes system calls. Its docs warn that walltime measurements on traditional VMs or hosted runners are inconsistent. They also advise pinning self-managed runners to one CPU type, because CPU differences between runners cause false regressions (docs, current 2026). — [CodSpeed CPU instrument](https://codspeed.io/docs/instruments/cpu); [CodSpeed regression causes](https://codspeed.io/docs/instruments/cpu/regression-causes)

### Inferences
- **The cycle analog of duet benchmarking:** inside one wave, run treatment and control cycles at the same time on the same host, randomize which slots get the flag, and randomize start order. Host-load fluctuations then hit both arms equally. This is the strongest available lever. It turns "wave-to-wave host drift" from bias into balanced noise.
- **Pairing over the same work items:** if the same inbox item or task can run under A and under B, analyze the paired differences. Var(paired diff) = 2σ²(1 − ρ_pair)/n, against 2σ²/n unpaired. This is a standard identity, not sourced above. Task difficulty is probably the largest source of variance in cycle duration, so pairing on the task may give large ρ_pair. Cost and cache effects must be controlled so that the second run is not warm from the first. Randomize which arm runs first.
- **CUPED with host load as the covariate: caution.** CUPED's validity rests on the covariate being unaffected by the treatment, which is why the original uses pre-experiment data. In-cycle host load is partly caused by the cycles themselves. A change that reduces CPU use lowers the measured load, and adjusting for it would absorb part of the true effect. Use exogenous or pre-treatment covariates:
  - load or the 1-minute load average sampled **just before** the cycle starts;
  - the number of other concurrently running cycles, set by the scheduler and not by the treatment;
  - a task-size proxy such as the files or lines in scope, or the issue type;
  - the historical duration of that task class (CUPAC-style).
- **Stratification:** use waves as strata or blocks, and possibly task class as well. Estimate within each stratum and combine the estimates. This removes wave-level host and API-latency shifts, which Pankratev's 2026 work suggests is where most of the switchback variance is.
- **Switchback across waves:** if the change cannot coexist within one wave, for example a global scheduler change, alternate whole waves ON/OFF in a randomized order (ABBA or random) rather than "before then after". Treat the wave as the unit, which gives few units. Use randomization-inference p-values (Bojinov et al.). Allow a carryover buffer, such as discarding the first cycles of a wave or a washout wave, if state persists.
- **The design effect, as a reminder:** if cycles within a wave are correlated through shared host and API conditions, the effective n is n/(1 + (m − 1)·ICC), where m is the number of cycles per wave. This is the standard Kish formula, not sourced above. With m = 30 and ICC = 0.1, effective n is about 30/3.9, roughly 8 per wave. This is why within-wave randomization, which differences out the shared component, beats cross-wave comparison.

### Gaps
- I could not fetch the DoorDash posts (403), so I have no exact window lengths or false-positive rates for naive delivery-level variance. The figures above are from search excerpts.
- I found no published study of CUPED with *host load* as the covariate for software performance measurement. That is an untested transfer.
- I found no source on interleaving designs specifically for LLM-agent pipelines, where external API latency is a big shared, time-varying noise source.

---

## 4. Regression and change-point detection on noisy performance series in CI (MongoDB E-Divisive, Netflix and Meta, Bencher and CodSpeed thresholds), and sequential testing with stopping rules

### Takeaway
Production performance-regression systems treat noisy per-commit series as a change-point problem rather than a threshold problem. MongoDB moved to E-Divisive means. DataStax Hunter, now Apache Otava, made it deterministic with a t-test and added a magnitude filter of about 5%. For deciding during a rollout, Netflix uses anytime-valid sequential tests on whole distributions. Spotify's comparison favors group-sequential designs when the maximum n is known. Threshold tools such as Bencher and CodSpeed give per-metric statistical or percentage boundaries. Bencher's z-score test advises at least 30 historical points.

### Cited Findings
- **MongoDB:** Daly, Brown, Ingo, O'Leary, Bradford, "The Use of Change Point Detection to Identify Software Performance Regressions in a Continuous Integration System" (ICPE, older: 2020; DOI 10.1145/3358960.3375791; arXiv 2003.00584):
  - The system is built on the **E-Divisive means** algorithm and produces a list of change points from performance history.
  - Humans review the change points, and actionable ones are triaged.
  - Manual graph inspection and a threshold-based system were both "not sufficient for finding changes in performance in a timely manner".
  - The approach "dramatically dropped our false positive rate".
  - [arXiv 2003.00584](https://arxiv.org/abs/2003.00584); [ICPE 2020 PDF](https://research.spec.org/icpe_proceedings/2020/proceedings/p67.pdf); [MongoDB engineering blog (Jan 2023)](https://mongodb.com/company/blog/engineering/using-change-point-detection-find-performance-regressions)
- **E-Divisive means** is an offline, non-parametric, hierarchical change-point method. It splits the series recursively. Each candidate split is scored with a divergence statistic, q̂, and judged by a p-value, originally from random permutation tests. The default significance level is "usually 0.05". — [Hunter, arXiv 2301.03034](https://ar5iv.labs.arxiv.org/html/2301.03034)
- **Hunter** (Fleming et al., DataStax, ICPE, Apr 2023, older: 2023):
  - Permutation-test E-Divisive was not deterministic. On one MongoDB series it found 0 change points 7% of the time and 4 points 43% of the time. It was also slow, taking 2 to 3 s per metric over hundreds of points.
  - Hunter replaced the permutation test with **Student's t-test**. That made it about an order of magnitude faster and fully repeatable.
  - It added "weak change points": split with a looser p threshold, then merge bottom-up at the user threshold.
  - It uses fixed-size windows.
  - It discards change points with a relative difference **below 5%** as non-actionable.
  - It caught a quickly reverted regression in 30 of 30 runs, against 15 of 30 for the permutation test.
  - Typical median-latency noise in one private data center was **±10%**.
  - After a benchmark moved to public cloud, false positives fell from about 3 per month to 0.
  - The lookback was raised from 14 to about 30 daily points.
  - [Hunter, arXiv 2301.03034](https://ar5iv.labs.arxiv.org/html/2301.03034); [ICPE 2023 PDF](https://research.spec.org/icpe_proceedings/2023/proceedings/p199.pdf)
- Hunter became **Apache Otava**. A 2025 paper (arXiv 2505.06758, May 2025) describes 8 years of optimizing its E-Divisive pipeline to constant-time incremental updates (title-level claim; not read in full). — [arXiv 2505.06758](https://arxiv.org/html/2505.06758v1)
- **Netflix:** Lindon, Sanden, Shirikian, "Rapid Regression Detection in Software Deployments through Sequential Testing" (KDD, older: 2022; arXiv 2205.14762):
  - Gives **sequential (anytime-valid) p-values** for equality in distribution and for stochastic ordering between canary and baseline, so the test can be monitored continuously with the false-detection probability controlled.
  - Adds a stopping rule for accepting approximately true nulls, plus an upper bound on the time to stop.
  - Case studies use PlayDelay, which is time-to-start latency.
  - [arXiv 2205.14762](https://arxiv.org/abs/2205.14762v2)
- **Spotify** (engineering blog, Mar 2023, older: 2023) compares group sequential tests (GST, Lan-DeMets alpha spending) with always-valid inference (AVI) and corrected-alpha approaches:
  - GSTs have more power when the maximum sample size can be estimated in advance. Simulations show a GST with 4 interim looks beating AVI at the same max n.
  - AVI allows a look at any time at a cost in power.
  - Spotify Confidence defaults to GST when an expected n is given and falls back to AVI otherwise.
  - [Spotify Engineering 2023](https://engineering.atspotify.com/2023/3/choosing-sequential-testing-framework-comparisons-and-discussions); [Confidence: group sequential test](https://confidence.spotify.com/glossary/group-sequential-test)
- Spotify Confidence (Jul 2026), "Accurate Sample Size for Always-Valid Inference", gives a closed-form AVI sample-size correction, with a median saving of 9.5% across 713 metrics in 283 experiments. — [Confidence blog 2026](https://confidence.spotify.com/blog/accurate-sample-size-always-valid)
- benchstat explicitly warns against optional stopping: rerunning until it is significant inflates false positives (Nov 2026). — [pkg.go.dev benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- **Meta FBDetect**, "Catching Tiny Performance Regressions at Hyperscale through In-Production Monitoring" (SOSP, Nov 2024):
  - It works at subroutine level using fleet-wide stack-trace sampling, catches regressions as small as **0.005%** in noisy production, and filters false positives, deduplicates correlated regressions and does root-cause analysis.
  - A Meta engineering post from Apr 2026 says FBDetect now catches thousands of regressions weekly and drafts fix PRs with AI.
  - A third-party write-up gives about 800,000 monitored time series. That figure is unverified.
  - [FBDetect SOSP 2024 PDF](https://tangchq74.github.io/FBDetect-SOSP24.pdf); [Meta engineering, Apr 2026](https://engineering.fb.com/2026/04/16/developer-tools/capacity-efficiency-at-meta-how-unified-ai-agents-optimize-performance-at-hyperscale/); [aibase (secondary)](https://www.aibase.com/news/13133)
- **Bencher** threshold tests (docs page published Aug 12, 2023, last updated **Nov 29, 2026**):
  - The tests are percentage, z_score, t_test (a Student-t *prediction interval*), log_normal, iqr, delta_iqr and static.
  - Min and max sample sizes must be at least 2 for the statistical tests and at least 1 for percentage. The rolling window is set in seconds, for example 2,419,200 s, which is 4 weeks.
  - z_score is "best" with at least **30** historical metrics and independent runs.
  - The t_test example: with 25 historical points, mean 100, SD 10 and boundary 0.977, the upper limit is 121.46.
  - log_normal is for positive data with outliers. The example has one outlier at 200 among data centred near 100, which gives an upper limit of 134.18 at 0.977.
  - iqr uses median ± k·IQR. delta_iqr scales the IQR by the average run-to-run percentage change.
  - [Bencher thresholds](https://bencher.dev/docs/explanation/thresholds/)
- **CodSpeed** (changelog Oct 31, 2025) added per-benchmark regression thresholds of 0 to 50%. Its reasoning: a global threshold forces a choice between false positives on noisy benchmarks and missed regressions on stable ones. It recommends strict thresholds for CPU-simulation micro-benchmarks and looser ones for walltime macro-benchmarks. — [CodSpeed changelog 2025-10-31](https://codspeed.io/changelog/2025-10-31-per-benchmark-regression-thresholds)

### Inferences
- **Two complementary tools for a pipeline:**
  - **Monitoring** answers "did something change, and when?" Run E-Divisive or Otava on a per-wave summary series, such as the median log cycle duration per wave, or per phase. Use a magnitude floor of about 5 to 10%, matching Hunter's 5% filter and its ±10% hardware noise. Use the deterministic t-test variant. A change point localizes a shift to a boundary, but it cannot attribute the shift among changes that landed at the same boundary.
  - **Attribution** answers "did *this* change cause it?" That needs a randomized flag comparison (§5). Change-point output is a trigger for an attribution experiment, not the attribution itself.
- **Per-cycle versus per-wave series:** Hunter needed about 30 points for Mann-Whitney but only 4 to 7 points for E-Divisive. A per-wave summary series therefore needs several waves on each side of a change before a change point is credible. Expect detection lag measured in waves.
- **Stopping rules:** if waves are the looks, plan a GST with, for example, at most 4 waves and Lan-DeMets O'Brien-Fleming-type spending, which the Spotify comparison found most powerful when max n is known. Otherwise use an anytime-valid test, Netflix-style, on the cycle stream. Never run a fixed-n Mann-Whitney test after every wave and stop at the first p < 0.05.
- **A Bencher-style threshold** on a single new wave median works like a prediction interval against history. It is appropriate for alerting, but it is not a two-sample causal test. With less than 30 historical waves, prefer iqr or log_normal over z_score.

### Gaps
- I did not retrieve MongoDB's exact production significance level, permutation count or window from the 2020 paper. The arXiv abstract gives none, so they need the full PDF.
- I did not research Meta's pre-production counterpart (ServiceLab, OSDI 2024) or Netflix's 2024 "sequential A/B testing" blog in this pass.
- No source evaluates change-point methods on series as short as about 10 to 30 points with heavy tails, which is the per-wave regime here.

---

## 5. Attributing effects when several changes land together (confounding), and designs that isolate one change at a time (feature flags or config flips, switchbacks, holdbacks)

### Takeaway
A before/after comparison across a boundary where several changes landed is fully confounded. It cannot separate the changes from each other or from host and API drift, and no statistic fixes that. Isolation must come from design:
- one flag per change, randomized at cycle level;
- concurrent overlapping flags, which is safe because large-scale evidence shows interactions are rare;
- switchbacks for global changes;
- a holdback that keeps a share of cycles on the old behavior after landing, to confirm the effect.

### Cited Findings
- Microsoft ExP, "A/B Interactions: A Call to Relax" (date not shown in the retrieved text):
  - Interactions between overlapping, concurrently running tests are uncommon enough that teams can usually run tests concurrently, though interactions cannot be ignored entirely.
  - In a non-isolated product group, 3 of 4 products showed no interactions. The fourth had abnormal p-values in about 0.002% of test-pair metrics, and none of these showed two significant effects in opposite directions.
  - Isolating tests reduces the unit pool and power.
  - [Microsoft ExP article](https://www.microsoft.com/en-us/research/articles/a-b-interactions-a-call-to-relax/); [Statsig interaction detection](https://docs.statsig.com/api/content/experiments/exploring-results/interaction-detection)
- Spotify Confidence has an RFP and guidance on experiment coordination: exclusivity versus overlap between concurrent tests (2026). — [Spotify: experiment coordination](https://confidence.spotify.com/rfp/rfp-experiment-coordination.md)
- Switchback designs randomize treatment over time blocks so that time-varying confounders balance across arms. The optimal design depends on the carryover order m, and exact randomization p-values are available (Bojinov et al.; v1 2020, v4 Sep 2025). — [arXiv 2009.00148](https://arxiv.org/abs/2009.00148v4)
- MongoDB's workflow pairs automatic change-point detection with human triage. The aim is to identify *which commit* caused an actionable change point (older: 2020). — [arXiv 2003.00584](https://arxiv.org/abs/2003.00584)
- FBDetect deduplicates correlated regressions and does root-cause analysis to the responsible change at subroutine granularity (SOSP Nov 2024). — [FBDetect SOSP 2024 PDF](https://tangchq74.github.io/FBDetect-SOSP24.pdf)
- CodSpeed lists toolchain and dependency updates, target-architecture changes and CPU differences between CI runners as regression causes with no code change. These are confounders that land alongside code (docs, 2026). — [CodSpeed regression causes](https://codspeed.io/docs/instruments/cpu/regression-causes)
- benchstat requires before and after runs to be interleaved so that time-varying machine state does not confound the comparison (Nov 2026). — [pkg.go.dev benchstat](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat)
- Laaber et al.: comparisons across different instances, which confound version with machine, perform much worse than same-instance randomized trials (older: 2019). — [Laaber et al. EMSE 2019](https://research.chalmers.se/publication/511491/file/511491_Fulltext.pdf)

### Inferences
- **The isolation hierarchy, strongest first:**
  1. A runtime flag per change, randomized per cycle within the same wave. This is concurrent, duet-like and confound-free.
  2. If two or more changes are flagged, a **2^k factorial randomization**. Each cycle draws each flag independently. Each main effect is then estimated from *all* cycles, half on and half off for that flag, so k changes cost no extra sample beyond one change. Interaction terms are estimable but low-powered. This is standard factorial-design reasoning, not sourced above, and it is consistent with the ExP finding that interactions are rare.
  3. A switchback over waves for changes that cannot be flagged per cycle, in randomized ABAB or ABBA order, with a carryover buffer.
  4. A **holdback**: after landing, keep a fixed share of cycles, for example 10 to 20%, on the old path for one or more waves to confirm the effect's sign and size.
  5. If the changes are already bundled and not flaggable, attribute only to the bundle. Use a change point to time-localize, then bisect by reverting single changes behind a flag in a follow-up experiment.
- **Changes that are not code** confound just like code changes. These include CLI or model version updates, API-side latency, the host's other tenants, cache state and task-mix drift. Record them as covariates or strata per wave, for example the model ID and CLI version per cycle.
- **Multiple metrics and multiple phases** inflate false positives at about 5% each, as benchstat warns. Pre-declare one primary metric and treat the rest as guardrails or exploratory, or apply Bonferroni or Holm.

### Gaps
- I found no sourced quantitative guidance on holdback sizing or duration for small-n settings.
- I found no source on attribution designs for LLM-agent pipelines specifically. All the transfers here are by analogy to web A/B testing and benchmarking.

---

## Implications for attributing a measured change in a coding-agent pipeline with about 20 to 35 cycles per wave

These are syntheses of the cited findings above. The numerical illustrations use the cited 16σ²/δ² rule with assumed variances. They are not pipeline measurements.

1. **A single before/after wave comparison cannot attribute a change.** It confounds the change with wave-level host load, API latency, task mix and every other change at that boundary. Effectively there is one cluster per arm. A change point (E-Divisive or Otava) can tell *when* a shift happened. Only a randomized design can tell *what* caused it. (§1, §4, §5)
2. **Randomize the change per cycle within each wave, and run the arms concurrently.** Use a flag with a balanced allocation and randomize the slot and start order. This is the cycle-level analog of duet benchmarking (2.3× to 12.5× accuracy) and RMIT/trial-based cloud benchmarking (≤10% slowdowns detectable). It differences out shared-host and API-latency noise. Treat the wave as a block or stratum. (§3)
3. **Know the MDE before you run.** From 16σ²/δ²: at 10 to 17 cycles per arm (one wave split in two), only shifts of about 1.0 to 1.3 SD are detectable. At 20 to 35 per arm (two or more waves), about 0.7 to 0.9 SD are detectable. On log durations with an assumed s_log = 0.5, detecting a 25% change needs about 80 cycles per arm, which is about 5 to 8 waves. With s_log = 0.3 it needs about 29 per arm. Measure s_log from A/A waves first, where both arms are identical. A/A waves also calibrate the false-positive rate. (§2)
4. **Reduce variance before adding waves.** Pair on the work item where possible. Stratify by wave and task class. Apply CUPED or CUPAC with **pre-treatment or exogenous covariates only**: pre-cycle load, the scheduler-set concurrency, task-size proxies and the historical duration of the task class. Do not adjust for in-cycle host load, which the change itself can affect. At ρ = 0.6 the variance falls by 36%, which is equivalent to about 1.56× more cycles. At ρ = 0.7 it falls by 51%, about 2×. (§3)
5. **Use rank-based, heavy-tail-robust statistics and report effect sizes:**
   - Mann-Whitney U, exact or permutation, for the test, as benchstat does at α = 0.05.
   - The Hodges-Lehmann shift on log durations, a ratio with a rank-inversion CI, for the size.
   - The probability of superiority for interpretation.
   - Exact order-statistic CIs for per-arm medians.

   Do not claim a "median change" from Mann-Whitney alone. Do not use percentile or BCa bootstrap CIs for medians at this n. Do not attribute p90 or p99 changes from one wave. Each arm needs at least 4 cycles for any two-sided p < 0.05 to be possible. Treat at least 10 as the minimum and 20 as the target, following benchstat. (§2)
6. **Use guardrails and an SRM-style attrition check.** Record started, completed, aborted and timed-out counts per arm, plus success rate, audit-pass rate and token cost. Any asymmetric attrition invalidates the latency comparison through survivorship. With about 30 cycles this must be a deterministic check, because a chi-squared test at p < 0.0005 has no power at this n. (§1)
7. **Plan the stopping rule in advance.** If you accumulate across waves, use a group-sequential plan with a fixed maximum number of waves (for example at most 4), or an anytime-valid test. Never re-test after each wave and stop at the first p < 0.05. Expect about 5% false "wins" per metric tested. Pre-declare one primary metric. (§4)
8. **Distrust surprising wins and replicate them.** Below 50% power, which describes most single-wave tests here, a significant estimate necessarily overstates the effect (Kohavi et al. 2025/26, winner's curse). Apply Twyman's law. Confirm with a second randomized wave or a post-landing holdback of about 10 to 20% of cycles before you record an attribution. (§1, §5)
9. **For several changes at one boundary:** flag each one and randomize them independently, as a factorial design. Large-scale ExP evidence says interactions are rare, so concurrent flags cost little power. For non-flaggable global changes, use randomized wave-level switchbacks with a carryover buffer and randomization-inference p-values. Record model and CLI versions and other non-code changes per cycle as strata. (§5)
10. **For continuous monitoring**, keep a per-wave and per-phase summary series under a deterministic E-Divisive variant (Hunter or Otava t-test) with a magnitude floor of about 5 to 10%. Treat each detected change point as a trigger for a flagged attribution experiment, not as the attribution. (§4)
