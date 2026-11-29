# Build Explanation — Cycle 2709

## Build Binding
- Cycle: 2709
- Base SHA: 0dfd8180b00cab8b740660220cf5683389f94396

## Summary
`evolve cli lint` now checks the verb registry, the text of `evolve --help` and the command reference against a baseline that can only shrink. `evolve --help` is now generated from the registry. It lists every verb once, in task groups, with summaries of 80 characters or fewer.

## Rationale
The hand-written help text had drifted from the registry. 45 verbs were missing, two groups were named by build history, and four flags had one dash. A lint that reads the registry and the rendered help finds these faults without a second list. The registry now carries a `Group` for each verb, so no verb misses the help. The baseline holds only the 38 hyphen names. Components CC-2 to CC-5 of the plan move them.

## Changed Areas
- `go/internal/cli/clilint/clilint.go` — adds `Lint`, the rules CD-04, CD-20, CD-30, CD-31, CD-35 and `ref-drift`, and the stale-entry rule of the baseline.
- `go/internal/cli/clilint/baseline.go` — adds `LoadBaseline`; an absent file is an empty baseline.
- `go/internal/cli/clilint/doc.go` — the package document.
- `go/internal/cli/clilint/clilint_test.go` — tests of each rule, of the baseline and of the order of the findings.
- `go/internal/cli/clilint/apicover_named_test.go` — names every exported symbol of the package.
- `go/cmd/evolve/cmd_cli_lint.go` — adds the `cli lint` verb, with `--json` and `--project-root`.
- `go/cmd/evolve/cmd_cli.go` — routes `cli lint` and names both verbs in the usage of the group.
- `go/cmd/evolve/help.go` — renders `evolve --help` from the registry in task groups.
- `go/cmd/evolve/help_test.go` — tests the help and the new verb through the group entry point.
- `go/cmd/evolve/main.go` — removes the hand-written `usage` text.
- `go/cmd/evolve/registry.go` — adds `Group`, and shortens each summary to 80 characters or fewer.
- `go/cmd/evolve/cmd_cli_update_test.go` — the help check now looks for the `cli` verb line.
- `go/cmd/evolve/cmd_code_test.go` — the help check now looks for the `code` verb line.
- `go/cmd/evolve/cmd_handoff_test.go` — the help check now looks for the `handoff` verb line.
- `go/cmd/evolve/cmd_wave_test.go` — the help check now looks for the `wave` verb line.
- `go/cmd/evolve/cmd_yaml_test.go` — the tier list stays pinned against the runtime reference; the summary no longer holds it.
- `go/.cli-lint-baseline.json` — the 38 hyphen names that the plan moves later.
- `go/.apicover-enforce` — enrolls `./internal/cli/clilint`.
- `docs/reference/evolve-commands.md` — adds the missing `yaml` entry and map row, and notes that the help lists every verb.
- `docs/architecture/packages/internal-cli-clilint.md` — the page of the new package.

## Design Decisions
The lint takes the registry as data, so the package does not import the command package. The help is rendered once at start through `init`. A direct reference from a verb function to the registry is an initialization cycle in Go. The JSON report is a plain `{"findings": []}` object, not the core-verb envelope. An envelope needs a row in the protected agent class table. A generator for the baseline was rejected, because it lets the baseline grow.

## Verification
`go test -tags acs -count=1 ./acs/cycle2709` runs the 14 predicates, and they pass. The `clilint` tests and the `cmd/evolve` help tests pass. The full run of `./cmd/evolve/... ./internal/cli/...` has two failures in code this diff does not touch. In `cmd/evolve`, `TestLiveRefreshListers_ExecAgyWithItsManifestDefaultEnv` needs a directory in the host home directory, which the sandbox refuses. In `internal/cli/opscmd`, `TestDoctorLive_ReportsTheModelThatServedTheReplyFromAFakeTranscript` needs a live tmux delivery, which returns rc=88.

## Compatibility
`cli update` is unchanged. The long summaries moved out of the top-level help; the flags of each verb are in `evolve <verb> --help` and in the reference. The agent class of `cli lint` is the default class D until the console adds its table row.

## Limitations
The lint checks the rules that a machine can read from the registry, the help and the reference. It does not check the verbs of the groups, the exit codes or the flags of each verb. The "In --help?" column of the reference keeps the state of its facts.
