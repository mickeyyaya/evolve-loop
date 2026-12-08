---
score_cap:
  - criterion: "An existing file of a --writable-dir DIR is reverted and the seat is told the rule, the file names and the saved patch path"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/cli/agentcmd -run 'TestAgentRun_ASeatThatEditsAnExistingFileOfAWritableDirIsRevertedAndTheWarnNamesTheFileThePatchAndTheRule'"
  - criterion: "The fence diagnostic of a writer phase states the rule and a read-only phase keeps its own wording"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 ./internal/treefence -run 'TestOutcome_AWriterThatEditedAnExistingFileOfAGrantedDirIsToldTheRuleAndTheFileAndThePatch|TestOutcome_AReadOnlyPhaseKeepsItsReadOnlyWarningWithoutTheWritableDirRule'"
  - criterion: "The cli-contract states that a --writable-dir DIR grants new files and an existing file needs --writable"
    max_if_missing: 7
    evidence: "grep -q -- '--writable-dir.*new file.*existing file.*--writable' docs/architecture/cli-contract.md"
---

# Eval: agent run --writable-dir keeps new files only

> Pins the decision that a `--writable-dir DIR` grants new files only, and that an existing file under DIR is reverted with a WARN that names the files, the saved patch path and the rule. Source incident: inbox item `agent-run-writable-dir-reverts-edits-to-existing-files` (cycle 2859). The old WARN called a writer seat a read-only phase and hid the cause.

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| agent-run-journey | Existing file under DIR reverted, WARN names file, patch, rule | 6/10 | `go test ./internal/cli/agentcmd -run TestAgentRun_ASeatThatEdits...` |
| fence-diagnostic | Writer wording differs from read-only wording | 6/10 | `go test ./internal/treefence -run TestOutcome_A...` |
| contract-sentence | cli-contract states the decision | 7/10 | `grep` of one line |
