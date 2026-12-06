---
schema: incident-record/1
id: 2026-12-02-the-boot-refresh-parsed-the-policy-before-the-rebuild
title: "The boot refresh parsed the policy before the rebuild, so a stale binary was unable to heal when the policy gained a key"
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: []
commits: [0c71f30de5]
items: []
actions:
  - {id: A1, type: prevent, owner: console, item: "", commit: 0c71f30de5, done: "boot refresh uses mainsource.DeclaredSource without parsing full policy", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The boot refresh parsed the policy before the rebuild, so a stale binary was unable to heal when the policy gained a key

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** fixed
<!-- GENERATED:status END -->

Slice S3c of the local-first work changed `defaultBootRefreshHeadShipped`. The function called `mainsource.Resolve`, and `Resolve` loads and parses the policy. The boot refresh runs before the policy parse on purpose. A stale binary that meets a policy key it does not know must rebuild and re-exec first. With the parse first, the stale binary failed and never rebuilt.

The fix adds `mainsource.DeclaredSource`. It applies the source rule of `Resolve`. A tolerant reader extracts only the main-source key, so no other key of the policy is parsed.

## Trigger and level

- **Trigger:** the coverage pass of the S3c branch ran the whole `cmd/evolve` package. The test `TestWaveNext_APolicyKeyTheBinaryDoesNotKnowRebuildsAndReExecsBeforeTheParse` failed on the branch and passed on main.
- **Impact:** none on main. The branch was not landed. A landed branch leaves the loop on an old binary each time the policy gains a key.
- **Level:** record. A slice broke a safety property of the boot path, and only the full package run showed it.

## Timeline

| Time (2026-12-02) | Event | Evidence |
|---|---|---|
| before handoff | The builder of S3c ran the tests of the files it touched. They passed. | build report of the slice |
| coverage pass | The full `cmd/evolve` run shows the wave test red on the branch. The console confirms that it is green on main. | `go test -count=1 -run TestWaveNext_APolicyKeyTheBinaryDoesNotKnowRebuildsAndReExecsBeforeTheParse ./cmd/evolve/` |
| fix | The test is red before the change and green after it. | `go test` output on branch `cl/local-first-s3c` |

## Key logs

```text
cmd_wave_next_refresh_test.go:28: wave next did [] before the policy parse, want rebuild then exec; stderr:
[loop] boot-refresh: WARN cannot verify whether HEAD eeee23def456 is shipped to origin/main (mainsource: load the policy of ...: unknown policy key "cli_routing.share_pct" ...) — refusing to rebuild from an unverified commit; booting as-is
```

## Root cause and contributing factors

This section describes the code of the branch before the fix.

- **Root cause:** `defaultBootRefreshHeadShipped` in `go/cmd/evolve/cmd_loop_boot_refresh.go` called `mainsource.Resolve`. `Resolve` reads the policy of the plane. A policy with a key that the binary does not know fails the parse, so the refresh refused to rebuild.
- **Contributing factor:** nothing in the package note said that the boot refresh must read no policy.
- **Contributing factor:** the builder ran only the tests near its change. The wave test is in another file of the same package.

## Analysis

- The boot refresh exists to heal a binary that is older than the policy. A read that needs a parsed policy cannot serve it.
- The hub declaration is one git config key. A reader of that key needs no policy.

## Approaches taken

1. Call `Resolve` and ignore a policy error. This hides a real conflict, and it still parses the policy first. Rejected.
2. Add `mainsource.DeclaredSource`. It runs the resolver flow with a tolerant decoder of the main-source key. This is the fix.
   - At `local` the boot refresh compares with `main`.
   - At `github`, with no declaration, or after an error, it compares with `origin/main`. Two hub values refuse.
   - A first version read the hub key only. It disagreed with `Resolve` on a hub that declares `local` only in the committed policy. The decision now has one home.
3. Move the boot refresh after the policy parse. This breaks the heal that the refresh exists for. Rejected.

## Actions

<!-- GENERATED:actions BEGIN -->
| ID | Type | Owner | Item | PR | Done | State |
|---|---|---|---|---|---|---|
| A1 | prevent | console |  | 0c71f30de5 | boot refresh uses mainsource.DeclaredSource without parsing full policy | done |
<!-- GENERATED:actions END -->

- `mainsource.DeclaredSource`, `mainsource.TolerantSource` and their tests, among them `TestDeclaredSourceAgreesWithResolveOnEachSourceDecision` and `TestDeclaredSourceReadsAPlanePolicyHoldingAKeyTheBinaryDoesNotKnow`.
- `headShippedVia` and the tests `TestHeadShippedVia_ReadsTheHubDeclarationWithNoPolicyParse` and `TestBootRefresh_AtLocalWithAPolicyKeyTheBinaryDoesNotKnowRebuildsAndReExecsWithNoRemoteCommand`.
- The package notes of `internal/mainsource` and `cmd/evolve`, and the S3c census row of the S3 spec.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The effect shows when the wave test stays green on each branch that touches the boot refresh.

## Lessons

- A builder that touches `cmd/evolve` runs the whole `cmd/evolve` package once before handoff.
- A reader that runs in the boot path must read no policy. Pin it with a test whose policy file cannot be read.
