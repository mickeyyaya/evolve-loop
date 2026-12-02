# Incident Patterns in CI and Test Infrastructure, and the Established Fixes (state as of November 2026)

Scope: recurring failure modes of large CI and test systems. These are flaky tests, non-hermetic tests, build-cache growth and host-resource exhaustion, lock contention and CPU oversubscription between concurrent verification runs, retry storms and overload cascades, and tests that run close to a hard timeout. For each mode the notes give published numbers, detection signals and structural countermeasures, so that a retrospective can classify an incident and pick a proven fix.

Method note: I used live web search and fetched the pages on 2026-11-30. Some primary pages (the Google Testing Blog posts from 2016, 2017 and 2020) returned only titles and comments to the fetch tool. For those, the numbers come from search-engine quotes of the post text, and each such case is marked. I could not machine-read the PDF of Luo et al. (FSE 2014), so its category percentages come from a secondary citation, which is also marked.

---

## 1. Flaky tests: published rates, causes, quarantine versus fix, and the cost of rerun-based detection

### Takeaway
At scale, flakiness is a constant background rate, not an exception. Google reported about 1.5% of test runs flaky, about 16% of tests with some flakiness, and 84% of pass-to-fail transitions involving a flaky test. Google also reported spending 2–16% of CI compute on reruns. The working fixes all follow one pattern: a deterministic flakiness score from history or targeted reruns, then automatic removal from the gating path (quarantine or suppression), then an owned ticket with a deadline, then a re-enable path. Blind "retry until green" hides real bugs and adds load.

### Cited Findings

**Rates (industry)**
- Google (2016): "a continual rate of about 1.5% of all test runs reporting a 'flaky' result". The definition: "a test that exhibits both a passing and a failing result with the same code". Also "almost 16% of our tests have some level of flakiness" and "about 84% of the transitions we observe from pass to fail involve a flaky test". Search-engine quotes of the post; the fetch returned no body. — [Google Testing Blog, Micco 2016](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html)
- These Google numbers use different denominators (runs, tests, post-submit transitions), so do not compare them with each other. — [TestDino flaky-test benchmark review 2026](https://testdino.com/blog/flaky-test-benchmark-report-2026) (secondary)
- *Software Engineering at Google*, ch. 11: "At Google, our flaky rate hovers around 0.15%, which implies thousands of flakes every day". "As you approach 1% flakiness, the tests begin to lose value". "Rerunning a test is only delaying the need to address the root cause of flakiness". — [SWE at Google, ch. 11](https://abseil.io/resources/swe-book/html/ch11.html)
- Rerun cost: Google's CI spends roughly 2–16% of its compute on reruns of flaky tests, "primarily due to rerunning them to determine if a failure is real or not". From John Micco and Atif Memon's GTAC 2016 talk, via a third-party transcript mirror, not an official Google page. — [GTAC 2016 transcript (rosetta.to)](https://rosetta.to/u/googletechtalks/gtac-2016-how-flaky-tests-in-continuous-integration)
- Google's reply in the 2016 post's comments: "Our rerun mechanism is only used for tests that are marked as flaky or when users specifically request it." — [Google Testing Blog 2016, comments](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html)
- Google 2017 (author's reply in comments): when a stable test became flaky and the change could be traced to a specific code change, the cause was a production bug about 1/6 of the time. Flakiness also correlates with test size (binary size, RAM). — [Google Testing Blog, "Where do our flaky tests come from?" 2017](https://testing.googleblog.com/2017/04/where-do-our-flaky-tests-come-from.html)
- Meta, Probabilistic Flakiness Score (PFS): the floor for unit tests is "well below 1 percent, while for some end-to-end test frameworks it reaches 10 percent". PFS has been deployed since mid-2018 and monitors "millions of tests in real time". — [Meta Engineering, Probabilistic Flakiness, 2020](https://engineering.fb.com/2020/12/10/developer-tools/probabilistic-flakiness/)
- GitHub: about 9% of commits (1 in 11) had a flaky red build. Six weeks after the new system the rate fell under 0.5% (1 in 200), an 18x reduction and the lowest since tracking began in 2016. — [GitHub Blog, "Reducing flaky builds by 18x", 2020](https://github.blog/engineering/reducing-flaky-builds-by-18x/)
- Slack mobile: test job failures fell from 56.76% (July 2020) to 3.85% (February 2021). Main branch stability rose from 19.82% to 96%. About 553 triage hours were saved, at about 28 minutes per manual triage. Scale: 16,000+ Android and 11,000+ iOS tests, 550+ PRs per week. — [Slack Engineering, "Handling Flaky Tests at Scale", 2022](https://slack.engineering/handling-flaky-tests-at-scale-auto-detection-suppression)
- Spotify: a per-test table of timing and flakiness alone reduced flakiness from 6% to 4% in two months. Advice: "Instead of having 500 end to end tests for your organization, have 5." — [Spotify Engineering, "Test Flakiness", 2019](https://engineering.atspotify.com/2019/11/test-flakiness-methods-for-identifying-and-dealing-with-flaky-tests/) (seen via search excerpts)
- Uber: CI runs "over 10k+ tests per diff on average". — [Uber, "Flaky Tests Overhaul at Uber", 2024](https://www.uber.com/blog/flaky-tests-overhaul/)

**Causes (research)**
- Luo, Hariri, Eloussi, Marinov (FSE 2014) studied 201 flakiness-fixing commits from 51 open-source (Apache, mostly Java) projects. The top three root-cause categories are Async Wait, Concurrency and Test Order Dependency. 74% of order-dependency flakes were fixed by changes to static fields. No single strategy fixes all concurrency flakes. — [FSE 2014 paper (Vanderbilt copy)](https://huang.isis.vanderbilt.edu/cs8395/paper/flakytest.pdf); [FSE 2024 Most Influential Paper listing](https://2024.esec-fse.org/details/fse-2024-plenary-events/10/An-empirical-analysis-of-flaky-tests)
- The category shares are commonly cited as Async Wait 45%, Concurrency 20% and Test Order Dependency 12%. This comes from a secondary citation that also gives a slightly different project count (52), so I did not verify it against the original table. — [Ahmad, Leifler, Sandahl 2019, arXiv 1906.00673](https://arxiv.org/pdf/1906.00673)
- Resource-Affected Flaky Tests (RAFT): "46.5% of the flaky tests in our dataset are RAFT". These tests have failure rates that differ with statistical significance under CPU/memory throttling. The study used 52 Java/JS/Python projects and 27 resource configurations, and found 283 RAFTs among 608 flaky failures. 15 of 52 projects had no RAFTs, and one project had 86.48%. — [Silva et al., "The Effects of Computational Resources on Flaky Tests" (TSE; ICST 2024)](https://arxiv.org/pdf/2310.12132)
- Flaky tests often fail in clusters ("systemic flakiness") that co-occur in the same runs and share root causes. Per-test categorizations may therefore skew the cause distribution. — [Systemic Flakiness, arXiv 2504.16777, 2025](https://arxiv.org/html/2504.16777)

**Detection mechanisms**
- Meta PFS is a Bayesian model written in Stan. Each test has two parameters: P(bad state), meaning a code or world-state failure, and P(fail | good state), which is the PFS. The data comes from normal CI only. The retry policy is to retry a failed first attempt once and take the retry as the final outcome. Retries are pinned to the same config and service versions. A fit "takes a fraction of a second". A wide posterior means more data is needed. — [Meta Engineering 2020](https://engineering.fb.com/2020/12/10/developer-tools/probabilistic-flakiness/)
- GitHub's earlier detection compared builds of the same git tree hash and retried in the same build. It caught only about 25% of flaky failures. The new approach reruns each failing test 3 times under different conditions: (1) the same process, VM, DB and host, which points to randomness or a race; (2) the same process with time shifted into the future, which points to a time assumption, for example "28 days in February"; (3) a different host, which points to order dependence or shared state. This identifies "90 percent of flaky failures". — [GitHub Blog 2020](https://github.blog/engineering/reducing-flaky-builds-by-18x/)
- Slack V1 computed flakiness as failures / last N runs on main (N = 50), with a tolerance per test type. Tests with no history were treated as flaky. Slack later rolled this back because broken new tests reached main. V2 classifies a test as *failing* (fails consistently across reruns) or *flaky* (eventually passes). Backend/API failures, crashes and infra incidents are excluded. — [Slack Engineering 2022](https://slack.engineering/handling-flaky-tests-at-scale-auto-detection-suppression)
- Spotify's "Flakybot" lets an engineer exercise tests in a PR before merge to check for flakiness. — [Spotify Engineering 2019](https://engineering.atspotify.com/2019/11/test-flakiness-methods-for-identifying-and-dealing-with-flaky-tests/)
- Bazel's `flaky = True` attribute runs a test up to 3 times and fails only if every run fails. The docs say "use of this attribute is generally discouraged". — [Bazel common definitions](https://bazel.build/reference/be/common-definitions)

**Quarantine, suppression and fix policies**
- Meta: if PFS trends up, a ticket goes to the declared owner. Tests that deteriorate or stay unfixed "are marked as flaky, which renders them ineligible for change-based testing". — [Meta Engineering 2020](https://engineering.fb.com/2020/12/10/developer-tools/probabilistic-flakiness/)
- GitHub: an impact score combines failure count with the branches, developers and deploys affected. Above a threshold an issue opens automatically. It is assigned to the people who last modified the test or related code, with a likely-culprit commit found from failure history plus `git blame`. — [GitHub Blog 2020](https://github.blog/engineering/reducing-flaky-builds-by-18x/)
- Uber Testopedia is a language- and repo-agnostic service. It keeps a finite state machine per test (new → stable / unstable / disabled / deleted). CI queries flaky tests by fully-qualified-name prefix ("cone queries"), and an unhealthy test triggers a JIRA ticket with a deadline for the owning team. — [Uber 2024](https://www.uber.com/blog/flaky-tests-overhaul/). Before Testopedia, a periodic "flaky test disabler job" removed flaky tests from CI results. — [Uber, "Handling Flaky Unit Tests in Java", 2021](https://eng.uber.com/handling-flaky-tests-java/)
- Slack learned that *filtering results* is misleading because it hides failures and removes the debug timeline. Slack therefore *disables the test in code* through an automated PR: Jira ticket, branch, `disabled_` prefix or `@Ignore` with the Jira link, auto-approve, merge queue. The gap was that re-enabling was manual and hard. The planned next phase reruns suppressed tests in quarantine and re-enables them automatically. — [Slack Engineering 2022](https://slack.engineering/handling-flaky-tests-at-scale-auto-detection-suppression)
- Reliability-suite variant (commenter, not verified as Google): new tests run in a loop for a week ("reservoir") before they join the critical CI path. Tests below a consistency level move out of gating into a reliability suite. — [Google Testing Blog 2016, comments](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html)

### Inferences
- Classification rule for a retrospective. If a test produced both pass and fail on the same code or tree hash, it is *flaky* (Google/GitHub definition). If it fails on every rerun, it is *broken*. A rerun on a different host separates order-dependence and shared state from intrinsic randomness. A time-shifted rerun separates time assumptions.
- RAFT accounts for about half of flaky tests, and GitHub's "different host" rerun works. Together these mean that, on a loaded shared host, a large share of "flakes" are really resource-contention symptoms. Check host load at failure time before you label a test intrinsically flaky (see section 4).
- Every mature system pairs quarantine with an owner and a deadline (Meta, GitHub, Uber, Slack). Quarantine without a re-enable path builds hidden debt; Slack names this explicitly as its main gap.
- Retry-to-green as a gate is a cost and a risk. It spends 2–16% extra compute (Google), and about 1/6 of newly flaky tests reflect real production bugs (Google 2017 comment). Prefer bounded, diagnostic reruns: a single retry (Meta), or three reruns under different conditions (GitHub).

### Gaps
- I could not read the body of Google's 2016 post directly. The exact wording of its quarantine mechanism ("automatically quarantines the test... files a bug") is unverified. Only the comment-level rerun policy was confirmed.
- I could not verify the Luo et al. per-category percentages against the original PDF, because the PDF could not be parsed.
- No numbers were found from Dropbox or Shopify on flakiness rates in this pass.
- I found no published Google figure newer than 2016–2020.

---

## 2. Non-hermetic tests: host-environment dependence and how hermeticity is enforced

### Takeaway
A hermetic test depends only on declared inputs. The enforced form has five parts: a private writable temp directory, a fake or non-existent HOME, no network unless declared, a read-only filesystem outside the sandbox, and an allow-list of environment variables. Bazel, Go's own `cmd/go` script tests and Git's test suite all redirect HOME. Bazel blocks the network and writes outside the sandbox at the OS level, and Google enforces size classes, failing small tests that touch the network or disk. Host-state dependence shows up as "passes on my machine or one host, fails on another", and GitHub's different-host rerun detects it.

### Cited Findings
- Bazel test encyclopedia:
  - `HOME` is set to "value of `$TEST_TMPDIR`", and `TEST_TMPDIR` is "absolute path to a private writable directory".
  - Tests "should not depend on the presence, absence, or value of any environment variable not listed".
  - Tests create files "only within the directories specified by `$TEST_TMPDIR` and `$TEST_UNDECLARED_OUTPUTS_DIR`".
  - "Paths starting with `/home` may not be available. Tests should not access any such paths". The home directory "may not be writable".
  - `/tmp` is writable but tests "should avoid using these paths" and must clean up.
  - Tests must not assume a constant path is available for exclusive use, and tests run as non-root.
  - The `external` tag marks an external dependency and disables test caching.
  — [Bazel Test Encyclopedia](https://bazel.build/reference/test-encyclopedia)
- Bazel sandboxing:
  - Each action gets its own `execroot/` that contains only declared inputs.
  - `linux-sandbox` uses User, Mount, PID, Network and IPC namespaces and "makes the entire filesystem read-only except for the sandbox directory". `darwin-sandbox` uses `sandbox-exec` "to achieve roughly the same".
  - `processwrapper-sandbox` only builds symlinks: "Sandboxing doesn't hide the host environment in any way".
  - Bazel "automatically falls back" to processwrapper or `local` when a stronger sandbox is unavailable. Use `--spawn_strategy=sandboxed` or an explicit strategy to prevent a silent fallback.
  - Cost: Linux sandboxed builds "are rarely more than a few percent slower". The sandbox "effectively disables any cache the tool may have".
  — [Bazel Sandboxing](https://bazel.build/docs/sandboxing)
- Bazel tags: `block-network` "blocks access to the external network from inside the sandbox" (localhost only). `requires-network` allows it. `no-sandbox` and `local` opt out. All network tags apply only when sandboxing is on. — [Bazel common definitions](https://bazel.build/reference/be/common-definitions)
- Google size classes:
  - Small tests "run in a single process" and "aren't allowed to sleep, perform I/O operations". They also "aren't allowed to access the network or disk".
  - Medium tests may not call "any system other than `localhost`".
  - The test infrastructure "will cause all tests tagged as small to fail if they attempt to do something prohibited".
  - Hermeticity means "a test should contain all of the information necessary to set up, execute, and tear down its environment". Tests "should not rely on a shared database", and filesystem access goes through "a hermetic, in-memory implementation".
  — [SWE at Google, ch. 11](https://abseil.io/resources/swe-book/html/ch11.html)
- Go `cmd/go` script tests run with fixed env `HOME=/no-home` (a deliberately non-existent directory), `GOPATH=$WORK/gopath` and `TMPDIR=$WORK/tmp`. — [cmd/go testdata/script README](https://go.dev/src/cmd/go/testdata/script/README); [script_test.go](https://go.dev/src/cmd/go/script_test.go). The code sets `CCACHE_DISABLE=1` because "ccache breaks with a non-existent HOME". This is an example of a tool that fails loudly once HOME is removed. — [script_test.go, go1.16](https://go.googlesource.com/go/+/go1.16/src/cmd/go/script_test.go). The public `testscript` package uses the same `HOME=/no-home` default. — [rogpeppe/go-internal testscript](https://pkg.go.dev/github.com/rogpeppe/go-internal@v1.6.1/testscript)
- Git's test suite exports `GIT_CONFIG_NOSYSTEM=1` and `GIT_ATTR_NOSYSTEM=1` and sets `HOME="$TRASH_DIRECTORY"`, so the user's `~/.gitconfig` is never read. — [git t/test-lib.sh (mirror)](https://opensource.apple.com/source/Git/Git-37/src/git/t/test-lib.sh.auto.html). An earlier version set `$HOME` "to somewhere bogus". A later patch noted that overriding HOME breaks other software that keys data off HOME, such as the asdf version manager. — [lore.kernel.org patch thread](https://lore.kernel.org/all/20110325204454.GA14031@blimp.localdomain/T/)
- Go's test-result cache tracks host reads: tests that open files or read environment variables "only match cached results when those files and variables are unchanged". `-count=1` is "the idiomatic way to disable test caching". — [Go cmd/go docs](https://pkg.go.dev/cmd/go)
- Typical host-state causes from practitioners: shared global state such as `/tmp` files and test ordering, and inconsistent environments such as transfer rates. — [Google Testing Blog 2016, comments](https://testing.googleblog.com/2016/05/flaky-tests-at-google-and-how-we.html). GitHub's different-host rerun exists to catch "order dependence or shared state". — [GitHub Blog 2020](https://github.blog/engineering/reducing-flaky-builds-by-18x/)
- Shared-HOME contention example (Gradle): builds under one user share lock files in the Gradle user home. Two builds "kicked off on same host with different branches" fail with "Timeout waiting to lock" after the default one-minute lock timeout. The fix is a per-build `GRADLE_USER_HOME` or `--project-cache-dir`, at the cost of downloading artifacts twice. — [gradle/gradle#8375](https://github.com/gradle/gradle/issues/8375); [Gradle forum thread](https://discuss.gradle.org/t/timeout-waiting-to-lock-artifact-cache/2545)

### Inferences
- Enforcement ladder, weakest to strongest:
  1. Convention (docs only).
  2. Injected seams: env allow-list, fake HOME/TMPDIR, `GIT_CONFIG_NOSYSTEM`.
  3. Runtime denial: a deliberately non-existent HOME such as `/no-home`, so accidental reads fail loudly instead of silently reading real credentials.
  4. OS sandbox: namespaces or `sandbox-exec`, network off by default.
  5. Size-class enforcement that fails a test on a forbidden syscall.
  
  An incident where a test read real host credentials, a global git config or a global cache usually means the harness sat at level 1–2. The structural fix is level 3–4.
- Silent sandbox fallback (Bazel → `local`) is itself a hermeticity incident pattern. Make fallback an error (`--spawn_strategy=sandboxed`).
- A non-existent HOME beats a temporary HOME for detection: it turns a silent dependency into an immediate error (Go's `/no-home`). The cost is that some tools (ccache, asdf) must then be disabled or pointed elsewhere explicitly.
- Two signals classify a host-state incident: (a) the test passes on a different host or worktree but fails on one, and (b) its outcome correlates with a host-level change (user config, credential, global cache) rather than a code change.

### Gaps
- I found no public post-mortem that describes a CI incident caused specifically by tests reading developer credentials or a real HOME. The evidence is the design of hermetic harnesses (Bazel, Go, Git), which exist to prevent this.
- I did not verify the Bazel flags `--incompatible_sandbox_hermetic_tmp`, `--sandbox_default_allow_network` and `--sandbox_tmpfs_path`, because the command-line reference was too large to fetch the relevant part.

---

## 3. Build-cache growth and host-resource exhaustion

### Takeaway
Go's build cache is trimmed only by age, not size. Entries unused for 5 days are deleted at most once a day, and "use" refreshes the mtime at most hourly. The cache is therefore unbounded within the window, and disk-full CI incidents are a known, long-standing class (golang/go#29561, open since 2019 and moved to the Go1.28 milestone on 2026-11-25). A separate 2025–26 incident class is trim itself blocking: `DiskCache.Trim` blocked the go command for more than 20 minutes on macOS, and simultaneous trims caused contention in CI (golang/go#76314, fixed by writing the trim timestamp before trimming). Safe practice is to cap the cache through an external mechanism: a scheduled clean when idle, `GOCACHEPROG` with a size limit, or a per-job cache. Do not depend on Go's built-in trim.

### Cited Findings

**Go cache trimming behavior** (from the `cmd/go/internal/cache/cache.go` source)
- `mtimeInterval = 1 * time.Hour`, `trimInterval = 24 * time.Hour`, `trimLimit = 5 * 24 * time.Hour`.
- "We set the mtime on a cache file on each use, but at most one per mtimeInterval (1 hour)". "We scan the cache for entries to delete at most once per trimInterval (1 day)". "We delete entries that have not been used for at least trimLimit (5 days)".
- Rationale: "essentially all reuse of cached entries happened within 5 days of the previous reuse".
- The last trim time lives in `trim.txt`. "Write the new timestamp before we start trimming to reduce the chance that multiple invocations try to trim at the same time, causing contention in CI (#76314)."
- Concurrency: "It is safe for multiple processes on a single machine to use the same cache directory in a local file system simultaneously. They will coordinate using operating system file locks and may duplicate effort but will not corrupt the cache." It "is NOT safe for multiple processes on different machines to share a cache directory".
- Trim guidance for cache implementers: "As a rule of thumb, don't trim things used in the last day."
- The fuzz cache directory is not removed by `go clean -cache` or Trim.
- The source has no size bound: trimming is driven only by age.
— [cmd/go/internal/cache/cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go)

**Documented commands**
- "The go command periodically deletes cached data that has not been used recently." "Running 'go clean -cache' deletes all cached data." `go clean -testcache` removes test results only. `GODEBUG=gocacheverify=1` bypasses cache entries.
- `GOCACHEPROG`: "A command ... that implements an external go command build cache."
— [Go cmd/go docs](https://pkg.go.dev/cmd/go)

**Issue #76314: trim blocking**
- Title: "cmd/go: DiskCache.Trim on macOS often blocks go command for >20 minutes". `go test` hung "7 minutes 33 seconds" after tests finished, with stacks in `(*DiskCache).trimSubdir` called from `DiskCache.Close`.
- Maintainers suspected macOS Spotlight indexing, "(based on no evidence)".
- Status: closed, milestone Go1.27. A backport "cmd/go/internal/cache: update trim timestamp …" landed on release-branch.go1.25 on 2026-03-20.
— [golang/go#76314](https://github.com/golang/go/issues/76314)

**Issue #29561: no size cap**
- Title: "cmd/go: clean GOCACHE based on disk usage". Status: open, labels NeedsDecision, milestone Go1.28 (set 2026-11-25).
- Original report: on the openbsd/arm builder a 2.2G cache filled a 9.0G `/home` to 100%, and builds failed with "write failed, file system is full".
- jayconrod: "I don't think there's a fixed maximum cache size that would work for everyone, but maybe we could at least make eviction more aggressive when the disk is low on space". mvdan proposed evicting when there is "less than 500MB left".
- Linked CLs from November 2026: "trim when the disk is nearly full on Linux", "skip optional writes when the disk is nearly full", "allow more frequent size-triggered trims", "keep accessed files alive during very long commands", and `GOEXPERIMENT=trimbuildcache`. Their merge status was not visible.
— [golang/go#29561](https://github.com/golang/go/issues/29561)

**Related issues and CI incidents**
- golang/go#31068: the cache log file grows unbounded and `go clean -cache` leaves it in place. golang/go#61484: repeated `all.bash` on an unchanged tree grows the cache without limit. (Search-result summaries.) — [golang/go#31068](https://golang.org/issue/31068); [golang/go#61484](https://golang.org/issue/61484)
- GitLab Gitaly: `_build/cache` grew to as much as 10GB, and "every incremental build is now adding over a 100MB to the build cache" after a change that embedded binaries. "CI pipelines were frequently running out of disk space". — [gitaly#4392](https://gitlab.com/gitlab-org/gitaly/-/issues/4392). A follow-up MR is titled "Clean up go build cache if it exceeds a threshold". — [gitaly MR 4765](https://gitlab.com/gitlab-org/gitaly/-/merge_requests/4765)
- A third-party `GOCACHEPROG` implementation offers `-gocache-max-disk-bytes`, a size-capped external cache. — [vearutop/gocacheprog](https://pkg.go.dev/github.com/vearutop/gocacheprog@v0.0.7)

**Other caches**
- Bazel disk cache: "by default, the disk cache will grow indefinitely". — [Fuchsia Bazel disk cache docs](https://fuchsia.googlesource.com/fuchsia/+/HEAD/docs/development/build/bazel_disk_cache.md). Since Bazel 7.4, `--experimental_disk_cache_gc_max_size` and `--experimental_disk_cache_gc_max_age` cap it. — [Bazel remote caching docs](https://bazel.build/remote/caching). A standalone GC tool takes `--max_age=7d --max_size=2G`. — [Bazel diskcache tool README](https://bazel.googlesource.com/bazel/+/refs/heads/release-9.1.1/src/tools/diskcache/README.md)
- Debug leftovers: Bazel "does not delete the sandbox directory when you use `--sandbox_debug`", and it "fills up your disk over time". — [Bazel Sandboxing](https://bazel.build/docs/sandboxing)

**General resource exhaustion**
- Google SRE lists the classes as CPU, memory, threads and file descriptors. Running out of file descriptors blocks new connections and fails health checks. Less RAM lowers cache hit rates. — [Google SRE Book, "Addressing Cascading Failures"](https://sre.google/sre-book/addressing-cascading-failures/)

### Inferences
- Root-cause pattern for Go disk-full incidents. Many worktrees or many distinct build configurations (tags, `-race`, cover, GOOS/GOARCH, embedded binaries) produce distinct cache keys. All of them stay live for 5 days, and nothing caps total size. So disk use scales with (number of distinct configurations × builds per day × 5 days). Detection signal: free space on the GOCACHE volume trending down between daily trims. "Strange failures" (write errors, linker failures) then appear at 100% disk.
- Safe cleaning while builds run. Go guarantees no corruption from *concurrent users* through OS file locks. Its interface guidance is "don't trim things used in the last day". The safest cap is therefore age- or size-based eviction of entries not touched recently, applied when the host is idle or between waves. A full `go clean -cache` during active builds causes only a cache-miss storm, not corruption, but see Gaps.
- Trim cost is a separate incident class from disk-full. On macOS a trim inside `go`'s `Close` can block a command for minutes (#76314), and simultaneous trims contend (the comment in cache.go). Signals: a `go` process that stays alive after tests finish, stacks in `trimSubdir`, and many processes stuck at the same time once a day. Fixes: Go ≥ 1.25 with the backport, plus scheduling a single trim (`go clean`, or one warm-up `go` command) before a parallel wave, so N workers do not each trigger it.

### Gaps
- No documentation states explicitly what happens to an in-flight `go build` when another process runs `go clean -cache`. The safety statement covers concurrent cache *users* only. Treat a full clean during active builds as unverified (likely cache misses or re-builds; possible transient "missing file" errors).
- The merge status of the November 2026 CLs on #29561 is unknown, and `go.dev/src` at fetch time showed no size-based trim. Assume there is no built-in size cap in released Go as of 2026-11-30.
- I found no data on Go cache growth rates for a typical multi-worktree host.

---

## 4. Concurrency: lock contention, CPU oversubscription, admission control and retry storms

### Takeaway
Concurrent verification runs on one host contend on three things: (a) shared on-disk locks (Go cache trim, Gradle user home), (b) CPU, because each `go test ./...` defaults to GOMAXPROCS-wide parallelism, so N runs give roughly N× oversubscription, and (c) shared external resources. About half of flaky tests are resource-sensitive. Under overload, CI reruns behave like RPC retries: they amplify load, as in the SRE figure of 4³ = 64 attempts and the AWS figure of 3⁵ = 243×. The proven countermeasures come from overload control:
- admission control on a utilization signal (Google's "executor load average": reject when active threads > processors);
- bounded queues;
- retry budgets (3 attempts per request, 10% per client) and randomized exponential backoff;
- retrying at only one layer;
- an explicit "overloaded, don't retry" signal;
- shedding batch load first.

### Cited Findings

**CPU parallelism defaults (Go)**
- `-p`: "the number of programs, such as build commands or test binaries, that can be run in parallel. The default is GOMAXPROCS, normally the number of CPUs available."
- `-parallel` (within one test binary): "By default, -parallel is set to the value of GOMAXPROCS". "-parallel only applies within a single test binary", and "'go test' ... may run tests for different packages in parallel as well, according to the setting of the -p flag".
— [Go cmd/go docs](https://pkg.go.dev/cmd/go)

**Resource-based scheduling (Bazel)**
- Size implies assumed resources: small 20 MB, medium 100 MB, large 300 MB, enormous 800 MB, each 1 CPU. Bazel uses these "for local scheduling".
- The `exclusive` tag "will force the test to be run in the 'exclusive' mode", meaning serial.
— [Bazel common definitions](https://bazel.build/reference/be/common-definitions)
- "Tests are granted at least one CPU core". — [Bazel Test Encyclopedia](https://bazel.build/reference/test-encyclopedia)

**Resource sensitivity of flaky tests**
- 46.5% of flaky tests are RAFTs: their failure rate changes significantly under CPU or memory throttling. — [Silva et al. (arXiv 2310.12132)](https://arxiv.org/pdf/2310.12132)

**Practitioner evidence of oversubscription (anecdotal, low authority)**
- parallel_tests "will spawn as many test processes as you have CPUs" by default. Reducing the process count may help flaky suites, but this is a workaround. — [makandra card](https://makandracards.com/makandra/495461)
- With AVA's default concurrency, load stayed "continuously over 100". One worker held load near 1 but took about 40 s instead of 30 s. — [avajs/ava#2852](https://github.com/avajs/ava/discussions/2852)
- CircleCI documents capping the maximum CPU parallelism of test tools in CI. — [CircleCI support](https://support.circleci.com/en/articles/15090941-configuring-maximum-cpu-parallelism-for-npm-testing-tools-in-circleci)

**Lock contention**
- Go cache: concurrent processes "coordinate using operating system file locks and may duplicate effort". The trim timestamp is written first to stop "multiple invocations [trimming] at the same time, causing contention in CI (#76314)". — [cache.go](https://go.dev/src/cmd/go/internal/cache/cache.go)
- Gradle: a shared user-home lock with a one-minute default timeout. Fixes are per-job homes, per-project cache dirs, a remote cache, or "reducing the number of parallel builds on a host". — [Gradle forum](https://discuss.gradle.org/t/timeout-waiting-to-lock-artifact-cache/2545); [gradle/gradle#8375](https://github.com/gradle/gradle/issues/8375)

**Admission control and utilization signals** (Google SRE, "Handling Overload")
- Utilization is "CPU rate divided by the CPUs reserved", optionally with memory.
- The "executor load average" counts active (running or ready) threads, smooths them with exponential decay, and "begins rejecting once active threads exceed the available processors".
- Criticality classes are CRITICAL_PLUS, CRITICAL, SHEDDABLE_PLUS and SHEDDABLE. Batch jobs default to SHEDDABLE_PLUS, meaning "can retry minutes or hours later".
- Client-side adaptive throttling: track `requests` and `accepts` over the last 2 minutes. Clients may send until `requests` = K × `accepts`, with K = 2 preferred, and reject locally beyond that with a computed probability.
— [Google SRE Book, "Handling Overload"](https://sre.google/sre-book/handling-overload/)

**Retry budgets**
- Google SRE, "Handling Overload":
  - Per-request: "If a request has already failed three times, we let the failure bubble up."
  - Per-client: retry only while the retry ratio is "below 10%". This cuts worst-case growth from "just below 3X" to "just 1.1x".
  - If "a large subset of backend tasks is overloaded, requests should not be retried and errors should bubble up". Retry only at the layer immediately above the rejecting layer.
  — [Google SRE Book, "Handling Overload"](https://sre.google/sre-book/handling-overload/)
- Google SRE, "Addressing Cascading Failures":
  - With 3 retries at each of 3 layers, one action becomes "64 attempts (4^3)".
  - Use randomized exponential backoff, because without jitter retries synchronize into "retry ripples". Consider a server-wide retry budget, for example "only allow 60 retries per minute in a process".
  - Separate retriable from non-retriable errors.
  — [Google SRE Book, "Addressing Cascading Failures"](https://sre.google/sre-book/addressing-cascading-failures/)
- AWS Builders' Library:
  - Five layers each retrying 3 times means "the load on the database will increase 243x".
  - Retries are limited with a token bucket ("AWS added this behavior to the AWS SDK in 2016"), plus capped exponential backoff with jitter.
  - Retries are "selfish".
  — [AWS Builders' Library, "Timeouts, retries, and backoff with jitter"](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter)

**Queue management and overload response** (Google SRE, "Addressing Cascading Failures")
- Keep queues at "50% or less" of the thread pool. A queue 10× the thread count with 100 ms work means 1.1 s per request, mostly spent queued. Use LIFO or CoDel to drop abandoned work.
- Bimodal latency: 5% of requests hanging on a 100 s deadline with 1,000 threads uses about 5,000 threads' worth of time, so only 19.6% of requests are served (80.4% errors). The lesson is to fail fast and cap per-client share, for example "only 25% of your threads".
- Immediate response: add resources (this may not help in a death spiral); stop health-check-triggered restarts; "only allow, say, 1% of the traffic through" and ramp up; enter degraded modes; "eliminate batch load"; block bad traffic.
- Triggers include rollouts, organic growth, and relying on slack CPU, which is "dangerous".
— [Google SRE Book, "Addressing Cascading Failures"](https://sre.google/sre-book/addressing-cascading-failures/)

### Inferences
- In CI terms, a "retry storm" is: the host is overloaded → tests time out or flake (RAFT) → automatic reruns, lane retries and wave retries → more concurrent load → more timeouts. Because reruns happen at several layers (test, package, job, wave), amplification compounds multiplicatively (4³, 3⁵).
- Countermeasures that carry over to CI:
  - one retry layer only;
  - a per-wave retry budget (≤10% of jobs);
  - no retry when many jobs fail at the same time (that pattern means host overload, not test flakiness);
  - jittered backoff before a retry;
  - classify failure type (timeout or resource vs assertion) before retrying.
- Admission control for a shared CI host: admit a new verification run only when the smoothed count of runnable work is ≤ the CPU count. Google's executor-load-average rule is the source of this idea. Each `go test` should be bounded with `-p` and `GOMAXPROCS` so that Σ(p) ≈ cores. Run batch or optional suites as sheddable.
- Lock-contention signals: processes blocked on file locks (Go `trim.txt`, Gradle `*.lock`), duplicated work, and wall time that grows faster than linearly in the number of concurrent runs. Fixes: per-run cache or home directories for state that should not be shared, a single scheduled maintenance step (trim or clean) before parallel work, or a remote or shared cache service in place of a shared directory.
- Detection signal for oversubscription: failures cluster in time across unrelated tests or packages, and failure rate correlates with concurrent-run count or load. This is the "systemic flakiness" co-occurrence pattern.

### Gaps
- I found no authoritative published guidance from GitHub, Buildkite or GitLab on admission control or backpressure *for CI runners on a single host*. The mechanisms above come from RPC-serving overload literature and Bazel's local resource scheduling.
- A claim that 1-minute `loadavg` lags bursts and misleads load-derived timeouts appeared only in a low-authority PR thread. I could not attribute it reliably, so I do not cite it.
- I could not fetch the exact Bazel flag text for `--local_resources` and `--jobs` (the page was too large).

---

## 5. Test timeouts near the limit: detection and splitting

### Takeaway
Hard timeouts are fixed per binary or target: Go defaults to 10 minutes per test binary and panics on expiry, and Bazel derives the timeout from test size (60/300/900/3600 s). On a loaded or slower host, a package that normally uses most of its budget crosses the limit and looks like a hang or flake. Established fixes: (a) scale timeouts per slow environment (Go's `GO_TEST_TIMEOUT_SCALE` on slow builders), (b) shard (Bazel `shard_count`, up to 50), (c) split the package or binary, and (d) set timeouts from observed latency percentiles. No mainstream tool emits a "near the limit" warning by default. Bazel's timeout warning flags *over-generous* sizes, so near-limit detection must be built from recorded durations.

### Cited Findings
- Go `-timeout`: "If a test binary runs longer than duration d, panic. If d is 0, the timeout is disabled. The default is 10 minutes (10m)." — [Go cmd/go docs](https://pkg.go.dev/cmd/go)
- Go's builders use `GO_TEST_TIMEOUT_SCALE`. It was added to `cmd/dist` so that slow machines that time out can set a larger multiplier, rather than raising timeouts globally or skipping tests. `cmd/dist` multiplies default timeouts by `timeoutScale` and passes the result as `-timeout=`. — [commit 7579867](https://go.googlesource.com/go/+/7579867fece7e42b38d69eca202182f5de786390); [cmd/dist/test.go](https://go.googlesource.com/go/+/0941fc3/src/cmd/dist/test.go). The dragonfly-amd64 reverse builders got `GO_TEST_TIMEOUT_SCALE=2` for intermittent failures. — [golang/go#45216](https://golang.org/issue/45216). x/ repositories still hit the default 10 m timeout until x/build extended the scaling. That commit warns that scaled builders "may stop reporting tests that time out at the default value". — [golang/go#56968](https://golang.org/issue/56968); [x/build commit a3014a8](https://go.googlesource.com/build/+/a3014a8eb681c5ac65e949ab4f91a1eb9785d41c%5E%21/)
- Bazel test timeouts:
  - short = 60 s, moderate = 300 s, long = 900 s, eternal = 3600 s.
  - Size maps to timeout: small → short, medium → moderate, large → long, enormous → eternal. `--test_timeout` overrides.
  - "A test is not penalized for an overgenerous timeout, although a warning may be issued". `--test_verbose_timeout_warnings` "will show the tests whose specified size is too big".
  - Sharding uses `TEST_TOTAL_SHARDS` and `TEST_SHARD_INDEX`. The runner must touch `TEST_SHARD_STATUS_FILE`, "otherwise Bazel will fail the test if it is sharded".
  — [Bazel Test Encyclopedia](https://bazel.build/reference/test-encyclopedia)
- `shard_count` is a non-negative integer up to 50 that "specifies the number of parallel shards to use to run the test". — [Bazel common definitions](https://bazel.build/reference/be/common-definitions)
- Cached tests no longer emit timeout or size warnings. One CI configuration dropped `--test_verbose_timeout_warnings` because it misreported cached results. Google's FuzzTest advises raising `shard_count` when tests cannot finish within the timeout, or else splitting into several binaries. (Search-result summaries of Bazel and FuzzTest commits and source.) — [FuzzTest common/bazel.cc](https://pigweed.googlesource.com/third_party/github/google/fuzztest/+/HEAD/common/bazel.cc); [Gerrit CI scripts commit](https://gerrit.googlesource.com/gerrit-ci-scripts/+/b49b8332937956a5bd1eabc2e1a615dafbe41bb4)
- Timeout from percentiles: choose "an acceptable rate of false timeouts (such as 0.1%)" and use the matching latency percentile (p99.9). — [AWS Builders' Library](https://builder.aws.com/content/3EumjoZascWd1oZiEgL8ORlv3qE/timeouts-retries-and-backoff-with-jitter)
- Deadlines: always set one, because very high deadlines let stale work consume resources. Check the remaining time at each stage and stop work that can no longer succeed. — [Google SRE Book, "Addressing Cascading Failures"](https://sre.google/sre-book/addressing-cascading-failures/)

### Inferences
- Near-limit detection to build:
  1. Record per-package or per-target wall time for every CI run (for example from `go test -json` elapsed fields or Bazel test logs).
  2. Alert when p95 or p99 duration exceeds a fraction of the hard timeout (for example ≥ 50–70%).
  3. Track that fraction against host load, because the RAFT finding implies that durations stretch under contention.
  
  The AWS rule (timeout at the p99.9 of observed latency for about 0.1% false timeouts) gives the inverse sizing rule.
- Splitting options, in order of preference:
  1. Fix the slow test.
  2. Shard within the binary (Bazel `shard_count`; in Go, split by `-run` patterns or across packages).
  3. Split the package or binary.
  4. Raise the timeout only per slow environment through a scale factor, not globally. Go's own choice was a scale factor over a global raise.
  
  A scale factor hides real hangs, as the x/build commit notes, so pair it with duration tracking.
- Classification for a retrospective. A timeout failure on a package whose history shows it at > X% of the limit, and which occurred during high host load, belongs to the resource or timeout class (section 4), not to a code regression or intrinsic flakiness. The fix is structural (split, shard or cap concurrency), not a rerun.

### Gaps
- I found no published industry statistic on how many CI timeouts come from near-limit packages versus true hangs.
- No mainstream tool (Go, Bazel) has a built-in "approaching timeout" warning. Bazel's warning flags only over-generous sizes. The detection scheme above is an inference, not a documented practice from a named company.
- I did not research `testing.T.Deadline` or its interaction with `GO_TEST_TIMEOUT_SCALE`.
