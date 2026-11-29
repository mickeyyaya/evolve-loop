---
score_cap:
  - criterion: "different committed content never shares a gittest template name, and the same content keeps one name"
    max_if_missing: 7
    evidence: "cd go && go test -count=1 -run '^(TestHistoryTemplateName_|TestNewCommittedHistoryLane_)' ./internal/core"
  - criterion: "the history-floor tests and the core git-starts ceiling stay green"
    max_if_missing: 8
    evidence: "cd go && go test -count=1 -run '^(TestStaticBuildFloorChecks_|TestCoreTestGitStartsStayInsideTheRecordedCount$)' ./internal/core"
---

# Eval: newCommittedHistoryLane derives its template name from its committed content

> Pins the one-value rule for `newCommittedHistoryLane` in `go/internal/core/history_floor_test.go`: the gittest template name is a function of the committed file map, so a reused name can never serve different content. Source: review of PR 1771 round 2 (inbox item core-history-template-key-from-content, cycle 2720).

## Score Cap Rationale

| Pattern | Criterion | max_if_missing | Evidence |
|---|---|---|---|
| name-from-content | distinct content, distinct name; same content, same name | 7/10 | `go test -run '^(TestHistoryTemplateName_|TestNewCommittedHistoryLane_)' ./internal/core` |
| preservation | history-floor tests and git-starts ceiling green | 8/10 | `go test -run '^(TestStaticBuildFloorChecks_|TestCoreTestGitStartsStayInsideTheRecordedCount$)' ./internal/core` |
