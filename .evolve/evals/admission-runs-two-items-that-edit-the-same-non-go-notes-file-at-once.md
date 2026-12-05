---
score_cap:
  - criterion: "Two todos that declare the same non-go notes file are never admitted at once, under the reach rule and the optimistic rule"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestNotesFile_(TwoPendingTodosOnOneNotesFileAreNeverAdmittedAtOnce|AnInFlightLaneOnANotesFileHoldsAPendingTodoOnTheSameFile)$' ./internal/orchestrator"
  - criterion: "Two todos on different notes files still run together"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^TestNotesFile_TwoTodosOnDifferentNotesFilesStillRunTogether$' ./internal/orchestrator"
  - criterion: "A todo whose declared files hold no go path takes a footprint cell from its declared file"
    max_if_missing: 6
    evidence: "cd go && go test -count=1 -run '^TestNotesFile_ATodoWithNoGoPathTakesAFootprintFromItsDeclaredFile$' ./internal/orchestrator"
---

# Eval: admission holds two todos that edit the same non-go notes file

> Pins the admission contract for todos whose declared files hold no go path. Before the fix the footprint of such a todo was empty, so two practice items on skills/model-notes-agy/COMPACT.md ran at once and produced a rebase conflict (cycle 2784) and a predicate conflict (cycle 2785).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| same-file-held | The second todo waits behind the first | 6/10 | `go test -run TestNotesFile_TwoPendingTodosOnOneNotesFileAreNeverAdmittedAtOnce` |
| different-files-free | Different notes files still run together | 7/10 | `go test -run TestNotesFile_TwoTodosOnDifferentNotesFilesStillRunTogether` |
| footprint-from-file | A non-go todo has a footprint cell | 6/10 | `go test -run TestNotesFile_ATodoWithNoGoPathTakesAFootprintFromItsDeclaredFile` |
