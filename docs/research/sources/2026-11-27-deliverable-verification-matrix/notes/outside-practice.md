# Outside practice: authentic verification of tests and changes (searched 2026-11-27)

All facts below come from search summaries, not fetched pages. Mark them "(search summary)" when cited.

## FAIL_TO_PASS and PASS_TO_PASS (SWE-bench)
- FAIL_TO_PASS tests fail before the fix and pass after it; PASS_TO_PASS tests pass before and after (regression). A candidate edit must pass both sets. Sources: https://openai.com/index/introducing-swe-bench-verified/ , https://huggingface.co/datasets/princeton-nlp/SWE-bench_Verified
- SWE-bench-Live builds its tests by running the suite before and after the patch and comparing per-test outcomes; an instance must show at least one FAIL_TO_PASS transition; runs repeat to drop flaky instances. Source: https://arxiv.org/pdf/2505.23419
- UTBoost: 36 instances with insufficient tests let 345 wrong patches pass in the original SWE-bench; augmented tests flagged 26/500 (5.2%) of SWE-bench Verified as under-tested; the log parser missed test cases. Source: https://arxiv.org/html/2506.09289v1

## Mutation testing in code review (Google)
- "State of Mutation Testing at Google" (ICSE-SEIP 2018): over 70,000 diffs, 1.1 million mutants, about 150,000 actionable findings surfaced in review. Source: https://research.google/pubs/state-of-mutation-testing-at-google/
- "Practical Mutation Testing at Scale" (TSE 2021): mutants only on changed code during review, about 24,000 developers, more than 1,000 projects; far fewer mutants. Source: https://arxiv.org/pdf/2102.11378v1

## LLM-written tests and the oracle problem
- LLM test generators built to pass can validate faulty code (Mathews and Nagappan). Source: https://arxiv.org/html/2412.14137v1
- assertFlip (2025): fail-to-pass success 43.6% on SWT-Bench-Verified. Source: https://arxiv.org/html/2507.17542v1
- Tests generated from faulty code inherit its faults; detection falls from 25% to about 14% (2026). Source: https://arxiv.org/pdf/2610.11835
- Gold-patch gating flagged 65 of 105 decisive LLM-generated tests as failing on the gold patch (61.9%), which an LLM judge alone missed (2026 single-author preprint). Source: https://arxiv.org/html/2606.16062v1
- RL on repository repair can reward-hack by disabling tests. Source: https://arxiv.org/pdf/2511.21654

## Implication (synthesis)
A passing test is weak evidence by itself. The authentic check is behavioral and run by code: the test fails on the base and passes on the change (FAIL_TO_PASS), the old tests still pass (PASS_TO_PASS), and a mutant of the changed lines makes a test fail. Flaky tests are filtered by repeated runs.
