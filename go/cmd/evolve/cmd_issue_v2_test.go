package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const (
	v2TestName = "TestSampleBehavior"
	v2ItemSlug = "sample-item"
	v2PR       = 101
)

const v2RecordTemplate = `---
schema: incident-record/2
id: %[1]s
title: cited record
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: []
prs: [%[2]d]
commits: [%[3]s]
items: [%[4]s]
actions:
  - {id: A1, type: prevent, owner: console, item: %[4]s, pr: %[2]d, commit: %[3]s, done: "the test is green", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# cited record

## Summary

<!-- GENERATED:status BEGIN -->
<!-- GENERATED:status END -->

The summary.

## Trigger and level

The trigger.

## Timeline

| Time (UTC) | Event | Evidence |
|---|---|---|
| 10:30 | The gate stopped. | ev:src-01 |

## Key logs

Log of ev:src-01

` + "```text\nERROR boom\n```" + `

## Root cause and contributing factors

The cause shows in ` + "`%[5]s`" + `.

## Analysis

The analysis.

## Approaches taken

1. The first try.

## Actions

<!-- GENERATED:actions BEGIN -->
<!-- GENERATED:actions END -->

- The test ` + "`%[5]s`" + `.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
<!-- GENERATED:effectiveness END -->

- The effect shows later.

## Lessons

- A lesson.
`

type v2Repo struct {
	root   string
	id     string
	commit string
}

func newV2Repo(t *testing.T) v2Repo {
	t.Helper()
	r := gittest.Fixture(t)
	r.Write("go/internal/sample/sample_test.go", "package sample\n\nimport \"testing\"\n\nfunc "+v2TestName+"(t *testing.T) {}\n")
	r.Write(".evolve/inbox/consumed/2026-12-01T00-00-00Z-"+v2ItemSlug+".json", "{}\n")
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", fmt.Sprintf("fix: the sample (#%d)", v2PR))
	v := v2Repo{root: r.Dir, id: "2026-12-06-cited-fixture", commit: r.Git("rev-parse", "--short=9", "HEAD")}
	src := filepath.Join(t.TempDir(), "run.log")
	if err := os.WriteFile(src, []byte("INFO a\nERROR boom 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("evidence", "add", "--project-root", v.root, v.id, src); code != 0 {
		t.Fatalf("evidence add: exit %d\n%s", code, out)
	}
	r.Write(incidentkb.RelDir+"/REGRESSION-COVERAGE-INDEX.md", "# index\n\n| ["+v.id+"]("+v.id+".md) | the mode | `x.go` | ✅ | `sample_test.go::"+v2TestName+"` |\n")
	return v
}

func (v v2Repo) writeRecord(t *testing.T, pr int, commit, item, test string) {
	t.Helper()
	doc := fmt.Sprintf(v2RecordTemplate, v.id, pr, commit, item, test)
	rendered, err := incidentkb.RenderFor(v.id, []byte(doc))
	if err != nil {
		t.Fatalf("the record does not render: %v", err)
	}
	path := incidentkb.RecordPath(v.root, v.id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, rendered, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunIssue_CheckV2PrintsOkForACleanRecordAndCallsNoRemote(t *testing.T) {
	v := newV2Repo(t)
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	v.writeRecord(t, v2PR, v.commit, v2ItemSlug, v2TestName)
	out, code := runIssueArgs("check", "--project-root", v.root, v.id)
	if code != 0 || !strings.Contains(out, "ok "+v.id) {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if out, code := runIssueArgs("check", "--project-root", v.root); code != 0 || !strings.Contains(out, "ok "+v.id) {
		t.Fatalf("check of every record: exit %d\n%s", code, out)
	}
	if calls := guard.Calls(); len(calls) != 0 {
		t.Fatalf("a gate must make no network call: %v", calls)
	}
}

func TestRunIssue_CheckV2RefusesWhatTheRepositoryCannotResolve(t *testing.T) {
	v := newV2Repo(t)
	for _, c := range []struct {
		name                     string
		pr                       int
		commit, item, test, code string
	}{
		{"an unknown commit", v2PR, "0123abc45", v2ItemSlug, v2TestName, incidentkb.CodeUnknownCommit},
		{"an unknown test", v2PR, v.commit, v2ItemSlug, "TestNobodyWroteThis", incidentkb.CodeUnknownTest},
		{"an unknown item", v2PR, v.commit, "no-such-item", v2TestName, incidentkb.CodeUnknownItem},
		{"a PR that no commit names", 102, v.commit, v2ItemSlug, v2TestName, incidentkb.CodeUnknownPR},
	} {
		t.Run(c.name, func(t *testing.T) {
			v.writeRecord(t, c.pr, c.commit, c.item, c.test)
			out, code := runIssueArgs("check", "--project-root", v.root, v.id)
			if code != 1 || !strings.Contains(out, "FAIL "+v.id) || !strings.Contains(out, c.code+":") {
				t.Fatalf("exit %d, want 1 with %q\n%s", code, c.code, out)
			}
		})
	}
}

func TestRunIssue_CheckV2KeepsTheRulesOfSchema1BeforeTheCutoff(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	id := "2026-11-19-before-the-cutoff"
	doc := strings.NewReplacer("2026-11-19-sample", id, "incident-record/2", "incident-record/1").Replace(fmt.Sprintf(v2RecordTemplate, "2026-11-19-sample", v2PR, "abc1234", v2ItemSlug, v2TestName))
	rendered, err := incidentkb.RenderFor(id, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	path := incidentkb.RecordPath(root, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, rendered, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("check", "--project-root", root, id); code != 0 || !strings.Contains(out, "ok "+id) {
		t.Fatalf("a record of schema 1 before the cutoff needs no bundle, no index row and no resolvable citation: exit %d\n%s", code, out)
	}
}
