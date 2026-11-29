---
schema: incident-record/1
id: 2026-11-29-the-evidence-store-dropped-copies-it-reported-as-kept
title: "The incident evidence store silently turned 17 wave 194 copies into pointers, has no archive, and its check refuses what its add accepts"
level: record
status: open
selfheal: ""
fingerprint: ""
signals: []
prs: []
items: []
actions: []
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# The incident evidence store silently turned 17 wave 194 copies into pointers, has no archive, and its check refuses what its add accepts

## Summary

<!-- GENERATED:status BEGIN -->
- **Status:** open
<!-- GENERATED:status END -->

On 2026-11-29 the console captured the evidence of wave 194 with `evolve issue evidence add`. Above the byte budget of 256 KiB, the store deleted earlier copies and kept only their source path and sha256. In two of six bundles, 17 of 19 entries ended as pointers, among them a 0-byte and a 168-byte file (`src-02`, `src-04`). No archive keeps the content of a pointer, so the content stayed only at its source address. The console then kept each of the 17 sources by sha256 in the hub backup store.

The record names five defects:

- (a) a silent demotion;
- (b) no production caller of the archive;
- (c) a budget that does not bound the bundle;
- (d) two redaction rules for `add` and `check`;
- (e) no redaction of the account name.

The fixes are the plan components I14 and I15 of the plan of PR #1946. No fix is in a PR.

## Trigger and level

- **Trigger:** the console read the manifests of the wave 194 bundles after their capture, and found pointer entries for small files. The time of this read is not captured.
- **Impact:** no evidence is lost today: the backup store holds 17 of 17 pointer sources, and each matches its `source_sha256`. Without that step, the content of 17 sources was only at their source addresses, in a scratchpad and in run directories.
- **Level:** record. The tool that keeps the evidence of each record lost content and reported nothing. ADR-0175 (PR #1946) cites this defect as evidence.

## Timeline

Each time is a `captured_at` field of a manifest, or the file time of a source.

| Time (2026-11-29, UTC) | Event | Evidence |
|---|---|---|
| 19:25:38 | The verify-lock bundle captures its first entry, `checkin.json`, as `full`. | `src-01` |
| 19:26:08 | The verify-lock bundle holds 14 entries, each `full`. The gc-floor bundle captures 4 sources of 125274 to 8221274 bytes. | `src-01`, `src-02` |
| 19:26:10 | The gc-floor bundle captures its 5th source, 8279327 bytes. Its manifest ends with each of the 5 entries as a `pointer`. | `src-02` |
| 19:26:11 | The cycle 2717 bundle captures 5 sources, each `full`. 3 copies each redact 1 challenge token. | `src-03` |
| 19:27:59 | The retrospective bundle captures 14 sources. 12 end as a `pointer`, among them `src-05` (0 bytes) and `src-08` (168 bytes). | `src-04` |
| 19:27:59 | The console-load bundle captures 4 of the same sources again, and each stays `full`. | `src-05` |
| 19:28:34 | The console writes a 5171-byte extract of the CI log of PR #1927, which has 49553949 bytes (file time). | `src-07` |
| 19:28:44 | The darwin bundle captures the extract and the 168-byte `bse4hkqny.output`, each `full`. | `src-06` |
| 20:20:42 | The source of the retrospective entry `src-04`, `bb09wxymq.output`, changes after its capture: it now has 2609 bytes, not 550 (file time). | `src-08`, `src-09` |

## Key logs

The sources are in the hub backup store `backups/incident-evidence/`. The six manifests are in `bundles-wave194/<bundle>/manifest.json`. The row of each other source names its place. A "file time" is the modification time of the source at its source address, read with `stat` on 2026-11-30.

| Id | File | sha256 |
|---|---|---|
| `src-01` | `manifest.json` of `2026-11-29-wave-194-verify-lock-contention` | `3d21998ed070b4b68189d03913cbc39067245b0dc5aa234f67e8ac56dd78c6b1` |
| `src-02` | `manifest.json` of `2026-11-29-a-gc-floor-test-read-the-host-go-build-cache` | `611cf91688d52606a3b1cef655e2f2260488146a5923a439f40a10e417386f8e` |
| `src-03` | `manifest.json` of `2026-11-29-cycle-2717-triage-narrowed-scope-in-prose` | `ee3ba296a7b16ae3d7581606157e664103fe04efd7c8b6aa8f19608d3c1ce2a0` |
| `src-04` | `manifest.json` of `2026-11-29-wave-194-retrospective` | `f0db425ab427fca6b72df4bc298605ddbf37ff3e07bb230c396bf74a3f4eaa2a` |
| `src-05` | `manifest.json` of `2026-11-29-console-load-starved-the-host-during-wave-194` | `8c3d8d2a710bda18e85754c14f2483658e044a9dcf08fa01e5c6a9a2554cc5df` |
| `src-06` | `manifest.json` of `2026-11-29-darwin-cmd-evolve-test-timeout-on-pr-1927` | `92cbba208ebc120ae56511c4b5ea633a50a3b4577b44d8acd77ce97e19fcbab6` |
| `src-07` | `ci1927-extract.txt`, copy `src-01` of the darwin bundle | `fa563e1490d903fcd438822f7df766caf45fe943f6676f13eb03701c2c138fdb` |
| `src-08` | `bb09wxymq.output` as captured, 550 bytes, as `<sha256>.bb09wxymq.output` | `38ea105acecfae0f223a005b48a5163385dc7bbfcc581449dd57602eafb00037` |
| `src-09` | the later content of `bb09wxymq.output`, 2609 bytes, as `<sha256>.pr1936-gate-queue-1.txt` | `5f298e11360d81c27bc925b101d2bdff91f1b2c3dc7212caead466c4652d931a` |
| `src-10` | `bse4hkqny.output`, 168 bytes, as `<sha256>.bse4hkqny.output` | `fa4e1a868bc5b2a6c627e93723f156e33ed5c2d980bc8bc702198726bc002b2f` |

A pointer entry of the retrospective bundle, trimmed to its main fields (`src-04`). `<scratch>` replaces a temp path that holds the account name:

```text
{"id": "src-08", "path": "", "summary": "copy of bse4hkqny.output, 168 bytes", "bytes": 168, "sha256": "",
 "captured_at": "2026-11-29T19:27:59Z", "source_address": "<scratch>/tasks/bse4hkqny.output",
 "source_sha256": "fa4e1a868bc5b2a6c627e93723f156e33ed5c2d980bc8bc702198726bc002b2f", "redactions": 0, "state": "pointer"}
```

The verb prints one line, for the new entry only (`go/cmd/evolve/cmd_issue.go:96`):

```text
evidence <id> <src-NN> state=<state> redactions=<n>
```

## Root cause and contributing factors

The code is at `0dfd8180b`. Each cause is read from the code, and the manifests show its effect. No red-first test exists yet, so no cause is confirmed by the rule of ADR-0175 (decision 8). The planned tests of I14 and I15 are the proofs.

- **(a) Silent demotion:** `Add` writes the new copy, then calls `evictOverBudget`, then writes the manifest (`go/internal/incidentbundle/bundle.go:57-89`, step at `:80`). Over the budget, `evictOverBudget` deletes the first `full` copy whose error templates other full entries also hold. It clears `path` and `sha256`, and sets the state to `pointer` (`bundle.go:192-206`). The verb prints only the new entry (`cmd_issue.go:96`). So an earlier copy goes away, and no line says so.
- **Size is not the order:** a template is a line with `ERROR`, `FATAL` or `panic:` (`bundle.go:35`). An entry with no such line counts as held elsewhere, so it goes first, whatever its size (`bundle.go:218-243`). This is why a 0-byte file became a pointer (`src-04`, `src-05` of that bundle).
- **The budget:** the default is 256 KiB (`go/internal/policy/incident.go:3`, `:13-18`). The retrospective bundle held 371684 bytes of sources, and one source alone had 286456 bytes (`src-04`).
- **(b) No archive caller:** the `EvidenceArchive` port has `Put` and `Get` by the source digest (`go/internal/evidencex/archive.go:19-22`, `:104`, `:124`). Outside its own package, only two ACS predicate files import `evidencex`: `go/acs/cycle2502` and `go/acs/cycle2537`. So no production path keeps the content of a pointer.
- **(c) The budget does not bound the bundle:** a `full` entry with an error template that no other full entry holds is never demoted. When no entry qualifies, the loop returns with the bundle above the budget (`bundle.go:193-197`). **Not captured:** the plan of PR #1946 (finding F2.3) states that a 49.5 MB CI log stayed `full` while a 168-byte file became a pointer. No manifest in the backup store shows that state. The darwin bundle holds a 5171-byte extract instead of the log (`src-06`, `src-07`).
- **(d) Two redaction rules:** `add` redacts with `redact.Secrets` only (`bundle.go:139`). The check of a copy runs `redact.Secrets` and `redact.EntropyRuns` (`bundle.go:255-260`). The entropy rule flags each run of 32 or more characters of `[A-Za-z0-9+/=_-]` with 4.0 bits or more for each character (`go/internal/redact/redact.go:13-16`). Go test names and absolute paths match it, so a clean `add` can fail `check`. **Not captured in this record:** a `check` output that refuses a wave 194 copy. Finding F2.8 of the plan of PR #1946 measures the rule.
- **(e) The account name:** no pattern of `redact.go` redacts an account name (`redact.go:20-30`). Each of the 44 `source_address` fields in the six manifests holds the account name (`src-01` to `src-06`). Step 2 of [issue-record](../../skills/issue-record/SKILL.md) asks for its removal.
- **Contributing factor, live sources:** a pointer names a path, and the file at that path can change. The task output `bb09wxymq.output` grew from 550 to 2609 bytes after its capture (`src-08`, `src-09`). So the source address alone does not keep the captured bytes.

## Analysis

- **Symptom:** 17 pointer entries in two bundles: 12 of 14 in the retrospective bundle, and 5 of 5 in the gc-floor bundle (`src-02`, `src-04`). The 17 sources hold 17299780 bytes.
- **Chain:** 1. a record cites a source that the bundle does not hold ← 2. the entry is a pointer with no `path` and no `sha256` ← 3. `evictOverBudget` deleted the copy over the budget ← 4. no archive kept the bytes, and the verb printed no demotion.
- **Escape:** `issue check` checks only the `full` copies of a bundle (`bundle.go:106-111`). A pointer passes with no check that any store holds its bytes. ADR-0175 decision 3 (PR #1946) makes a pointer valid only when an archive keeps its content.
- **Recovery check:** on 2026-11-30, a hash check of the backup store found each of the 17 pointer sources as `<source_sha256>.<file>`. Each file hashes to its `source_sha256`. The time at which the console stored them is not captured.
- **Instance fix:** the console kept each pointer source in the backup store by sha256. The records of wave 194 cite the store, and commit no bundle.
- **Class fix (open):** plan component I14 archives the raw source before a demotion, demotes by size, prints each demotion and holds the budget. Plan component I15 gives `add` and `check` one redaction rule, with a rule for the account name. Both are in the plan of PR #1946, and neither is built.
- **Regression tests (planned):** the plan of PR #1946 names the tests of I14 and I15. None exists on main.

## Approaches taken

1. **Capture each source with `evidence add`** (`src-01` to `src-06`). Failed for 17 sources: the store demoted them, and the verb reported nothing for them.
2. **Add the 4 small sources again in a second bundle** (`src-05`). Worked for these 4 copies. It does not change the 12 pointers of the retrospective bundle.
3. **Keep an extract, not the 49553949-byte CI log** (`src-06`, `src-07`). Kept. The extract names the sha256 of the full log, and the full log is in the store.
4. **Keep each pointer source in the backup store by sha256.** Kept until I14 lands. It is a manual step, and ADR-0175 lists it as the interim rule.
5. **Commit no bundle with the records.** Kept until I15 lands, because `check` refuses test names and paths in a copy.

## Actions

<!-- GENERATED:actions BEGIN -->
_No actions._
<!-- GENERATED:actions END -->

- Build I14: `Add` calls the archive before a demotion, demotes the largest entry first, prints one line for each demotion, and holds the budget.
- Build I15: one redaction rule for `add` and `check`, which keeps test names and repository paths, and which redacts the account name.
- After I14, add the 17 sources of wave 194 again from the backup store. Then check that each bundle holds the bytes of each cited source.
- Capture a task output only after its task ends, or capture it again by sha256 at the end.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
- **Metric:** `-` (unit: `-`, since: `-`, filters: none)
- **Baseline:** 0 over 0 -(s) | **Target:** 0 | **Checks:** 0
- **Results:** none
<!-- GENERATED:effectiveness END -->

- The measure is the count of pointer entries that no archive resolves to bytes with their `source_sha256`. The target is 0 over each bundle of the next wave retrospective.

## Lessons

- A store that drops content must say so on each drop. I14 adds one line for each demotion.
- A pointer is evidence only when an archive keeps its bytes. ADR-0175 decision 3 states the rule.
- A check that refuses what the add accepted pushes evidence out of git. I15 gives both one rule.
