package incidentkb_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const (
	hostCacheRecordID  = "2026-11-29-a-gc-floor-test-read-the-host-go-build-cache"
	hostCacheRecordRel = "docs/incidents/" + hostCacheRecordID + ".md"
	indexRel           = "docs/incidents/REGRESSION-COVERAGE-INDEX.md"
	fixtureCommit      = "abc1234"
	fixturePR          = 101
	fixtureItem        = "fixture-item"
	fixtureTest        = "TestFixtureBehavior"
)

const citedRecordTemplate = `---
schema: incident-record/2
id: {ID}
title: fixture cited record
level: record
status: fixed
selfheal: ""
fingerprint: ""
signals: [FIXTURE_SIGNAL]
prs: [101]
commits: [abc1234]
items: [fixture-item]
actions:
  - {id: A1, type: prevent, owner: console, item: fixture-item, pr: 101, commit: abc1234, done: "the test is green", state: done}
effectiveness:
  metric: {code: "", filters: [], unit: "", since: ""}
  baseline: {value: 0, units: 0}
  target: 0
  checks: 0
  results: []
verified_at: ""
---

# fixture cited record

## Summary

<!-- GENERATED:status BEGIN -->
<!-- GENERATED:status END -->

The fixture shows the citation rules.

## Trigger and level

The trigger is a fixture.

## Timeline

| Time (UTC) | Event | Evidence |
|---|---|---|
| 10:30 | The gate stopped. | ev:src-01 |
| 11:00:05 | The fix landed. | ev:src-02:3-5 |

## Key logs

Log of ev:src-01

` + "```text\ngate stopped\n```" + `

## Root cause and contributing factors

The cause shows in ` + "`TestFixtureBehavior`" + `.

## Analysis

The analysis is a fixture.

## Approaches taken

1. The first try.

## Actions

<!-- GENERATED:actions BEGIN -->
<!-- GENERATED:actions END -->

- The regression test ` + "`TestFixtureBehavior`" + `.

## Effectiveness

<!-- GENERATED:effectiveness BEGIN -->
<!-- GENERATED:effectiveness END -->

- The effect shows in the next wave.

## Lessons

- A fixture teaches nothing.
`

const indexRowTemplate = "| [{ID} — fixture](" + "{ID}.md) | the fixture failure mode | `fixture.go` | ✅ | `fixture_test.go::TestFixtureBehavior` |\n"

func citationDay(t *testing.T, shift int) string {
	t.Helper()
	cutoff, err := time.Parse("2006-01-02", incidentkb.CitationCutoff)
	if err != nil {
		t.Fatalf("CitationCutoff %q is not a yyyy-mm-dd date: %v", incidentkb.CitationCutoff, err)
	}
	return cutoff.AddDate(0, 0, shift).Format("2006-01-02")
}

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	if err := atomicwrite.Bytes(filepath.Join(root, filepath.FromSlash(rel)), []byte(body)); err != nil {
		t.Fatal(err)
	}
}

func putBundle(t *testing.T, root, id string, entryIDs ...string) {
	t.Helper()
	entries := make([]string, len(entryIDs))
	for i, e := range entryIDs {
		entries[i] = fmt.Sprintf(`{"id":%q,"state":"full"}`, e)
	}
	put(t, root, "knowledge-base/incidents/"+id+"/manifest.json",
		fmt.Sprintf(`{"schema":"incident-bundle/1","id":%q,"entries":[%s]}`, id, strings.Join(entries, ",")))
}

func putIndexRow(t *testing.T, root, id string) {
	t.Helper()
	put(t, root, indexRel, "# index\n\n"+strings.ReplaceAll(indexRowTemplate, "{ID}", id))
}

type citedFixture struct {
	root string
	id   string
}

func newCitedFixture(t *testing.T, dayShift int) citedFixture {
	t.Helper()
	f := citedFixture{root: t.TempDir(), id: citationDay(t, dayShift) + "-fixture-cite"}
	putBundle(t, f.root, f.id, "src-01", "src-02")
	putIndexRow(t, f.root, f.id)
	return f
}

func (f citedFixture) doc(replacements ...string) string {
	return strings.NewReplacer(replacements...).Replace(strings.ReplaceAll(citedRecordTemplate, "{ID}", f.id))
}

func (f citedFixture) rendered(t *testing.T, replacements ...string) []byte {
	t.Helper()
	out, err := incidentkb.RenderFor(f.id, []byte(f.doc(replacements...)))
	if err != nil {
		t.Fatalf("the fixture record does not render: %v", err)
	}
	return out
}

func (f citedFixture) check(t *testing.T, r incidentkb.Resolver, replacements ...string) map[string][]string {
	t.Helper()
	return byCode(incidentkb.CheckV2(f.root, f.id, f.rendered(t, replacements...), r))
}

func byCode(problems []string) map[string][]string {
	out := map[string][]string{}
	for _, p := range problems {
		code, detail, found := strings.Cut(p, ": ")
		if !found {
			code, detail = "", p
		}
		out[code] = append(out[code], detail)
	}
	return out
}

func resolvesEverything() incidentkb.Resolver {
	return incidentkb.Resolver{
		Commit: func(string) bool { return true },
		Test:   func(string) bool { return true },
		Item:   func(string) bool { return true },
		PR:     func(int) bool { return true },
	}
}

func resolvesEverythingBut(kind string) incidentkb.Resolver {
	r := resolvesEverything()
	switch kind {
	case "commit":
		r.Commit = func(string) bool { return false }
	case "test":
		r.Test = func(string) bool { return false }
	case "item":
		r.Item = func(string) bool { return false }
	case "pr":
		r.PR = func(int) bool { return false }
	}
	return r
}

func resolverThatMustNotBeAsked(t *testing.T) incidentkb.Resolver {
	t.Helper()
	return incidentkb.Resolver{
		Commit: func(s string) bool { t.Errorf("a record of schema 1 asked to resolve commit %q", s); return false },
		Test:   func(s string) bool { t.Errorf("a record of schema 1 asked to resolve test %q", s); return false },
		Item:   func(s string) bool { t.Errorf("a record of schema 1 asked to resolve item %q", s); return false },
		PR:     func(n int) bool { t.Errorf("a record of schema 1 asked to resolve PR %d", n); return false },
	}
}

func wantCodes(t *testing.T, got map[string][]string, want map[string]int) {
	t.Helper()
	for code, n := range want {
		if len(got[code]) != n {
			t.Errorf("code %q: %d finding(s) %v, want %d (all findings: %v)", code, len(got[code]), got[code], n, got)
		}
	}
	for code := range got {
		if _, expected := want[code]; !expected {
			t.Errorf("unexpected finding code %q: %v", code, got[code])
		}
	}
}

func TestSchema2_RendersAndSchema3IsRefused(t *testing.T) {
	t.Parallel()
	if incidentkb.SchemaV2 != "incident-record/2" || incidentkb.Schema != "incident-record/1" {
		t.Fatalf("schemas = %q and %q", incidentkb.Schema, incidentkb.SchemaV2)
	}
	f := newCitedFixture(t, 0)
	again, err := incidentkb.RenderFor(f.id, f.rendered(t))
	if err != nil || string(again) != string(f.rendered(t)) {
		t.Fatalf("a record of schema 2 must render to a fixed point: %v", err)
	}
	if _, err := incidentkb.RenderFor(f.id, []byte(f.doc("schema: incident-record/2", "schema: incident-record/3"))); err == nil {
		t.Fatal("an unknown schema must be refused")
	}
}

func TestCheckV2_ACleanRecordPasses(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	if got := f.check(t, resolvesEverything()); len(got) != 0 {
		t.Fatalf("a record that cites evidence and resolves must pass: %v", got)
	}
}

func TestCheckV2_TheHostCacheRecordFailsWithItsFindings(t *testing.T) {
	t.Parallel()
	committed := repoFile(t, hostCacheRecordRel)
	flipped := strings.Replace(committed, "schema: incident-record/1", "schema: incident-record/2", 1)
	if flipped == committed {
		t.Fatalf("%s no longer carries schema 1; the replay needs the record as commit 5a2c4acaf wrote it", hostCacheRecordRel)
	}
	if before, after, ok := strings.Cut(flipped, "\nactions:\n"); ok {
		if _, rest, ok2 := strings.Cut(after, "\neffectiveness:\n"); ok2 {
			flipped = before + "\nactions: []\neffectiveness:\n" + rest
		}
	}
	replayed, err := incidentkb.Render([]byte(flipped))
	if err != nil {
		t.Fatalf("render replay: %v", err)
	}
	root := t.TempDir()
	put(t, root, indexRel, "# index\n")
	got := byCode(incidentkb.CheckV2(root, hostCacheRecordID, replayed, resolvesEverything()))
	wantCodes(t, got, map[string]int{
		incidentkb.CodeNoBundle:    1,
		incidentkb.CodeNoAction:    1,
		incidentkb.CodeInexactTime: 3,
		incidentkb.CodeNoIndexRow:  1,
		incidentkb.CodeUncitedRow:  8,
		incidentkb.CodeUncitedLog:  1,
	})
	for _, want := range []string{"about 13:45", "about 13:50", "about 14:20"} {
		if !containsAny(got[incidentkb.CodeInexactTime], want) {
			t.Errorf("no inexact-time finding names %q: %v", want, got[incidentkb.CodeInexactTime])
		}
	}
}

func containsAny(details []string, needle string) bool {
	for _, d := range details {
		if strings.Contains(d, needle) {
			return true
		}
	}
	return false
}

func TestCheckV2_ACitationToAnAbsentEntryFails(t *testing.T) {
	t.Parallel()
	other := "2026-12-01-other-incident"
	for _, c := range []struct {
		name   string
		cite   string
		absent bool
	}{
		{"an entry of the own bundle", "ev:src-02", false},
		{"an entry with a line range", "ev:src-02:3-5", false},
		{"an entry of another bundle", "ev:" + other + "/src-01", false},
		{"an absent entry of the own bundle", "ev:src-09", true},
		{"an absent entry with a line range", "ev:src-09:3-5", true},
		{"an entry of a bundle that does not exist", "ev:2026-12-02-no-such-bundle/src-01", true},
		{"an absent entry of another bundle", "ev:" + other + "/src-07", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newCitedFixture(t, 0)
			putBundle(t, f.root, other, "src-01")
			got := f.check(t, resolvesEverything(), "| 11:00:05 | The fix landed. | ev:src-02:3-5 |", "| 11:00:05 | The fix landed. | "+c.cite+" |")
			if !c.absent {
				if len(got) != 0 {
					t.Fatalf("%s must resolve: %v", c.cite, got)
				}
				return
			}
			wantCodes(t, got, map[string]int{incidentkb.CodeAbsentEntry: 1})
			if !containsAny(got[incidentkb.CodeAbsentEntry], strings.TrimPrefix(c.cite, "ev:")) {
				t.Errorf("the finding must name the citation %q: %v", c.cite, got[incidentkb.CodeAbsentEntry])
			}
		})
	}
}

func TestCheckV2_AnUnknownCommitTestOrItemFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind string
		code string
		name string
	}{
		{"commit", incidentkb.CodeUnknownCommit, fixtureCommit},
		{"test", incidentkb.CodeUnknownTest, fixtureTest},
		{"item", incidentkb.CodeUnknownItem, fixtureItem},
		{"pr", incidentkb.CodeUnknownPR, fmt.Sprint(fixturePR)},
	} {
		t.Run(c.kind, func(t *testing.T) {
			t.Parallel()
			f := newCitedFixture(t, 0)
			got := f.check(t, resolvesEverythingBut(c.kind))
			wantCodes(t, got, map[string]int{c.code: 1})
			if !containsAny(got[c.code], c.name) {
				t.Errorf("the finding must name %q: %v", c.name, got[c.code])
			}
		})
	}
}

func TestCheckV2_ARecordFlagsEachNameOnceNoMatterHowOftenItCitesIt(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	got := f.check(t, incidentkb.Resolver{
		Commit: func(string) bool { return false },
		Test:   func(string) bool { return false },
		Item:   func(string) bool { return false },
		PR:     func(int) bool { return false },
	})
	wantCodes(t, got, map[string]int{
		incidentkb.CodeUnknownCommit: 1,
		incidentkb.CodeUnknownTest:   1,
		incidentkb.CodeUnknownItem:   1,
		incidentkb.CodeUnknownPR:     1,
	})
}

func TestCheckV2_ATimelineTimeMustBeExactUTC(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		time  string
		exact bool
	}{
		{"10:30", true},
		{"10:30:05", true},
		{"2026-12-06T10:30:00Z", true},
		{"about 10:30", false},
		{"About 10:30", false},
		{"around 10:30", false},
		{"10h", false},
		{"", false},
	} {
		t.Run(c.time, func(t *testing.T) {
			t.Parallel()
			f := newCitedFixture(t, 0)
			got := f.check(t, resolvesEverything(), "| 10:30 | The gate stopped.", "| "+c.time+" | The gate stopped.")
			if c.exact {
				if len(got) != 0 {
					t.Fatalf("time %q is exact UTC and must pass: %v", c.time, got)
				}
				return
			}
			wantCodes(t, got, map[string]int{incidentkb.CodeInexactTime: 1})
		})
	}
}

func TestCheckV2_ARowOrALogWithNoCitationFails(t *testing.T) {
	t.Parallel()
	t.Run("a timeline row", func(t *testing.T) {
		t.Parallel()
		f := newCitedFixture(t, 0)
		got := f.check(t, resolvesEverything(), "| 10:30 | The gate stopped. | ev:src-01 |", "| 10:30 | The gate stopped. | the console log |")
		wantCodes(t, got, map[string]int{incidentkb.CodeUncitedRow: 1})
	})
	t.Run("a key log", func(t *testing.T) {
		t.Parallel()
		f := newCitedFixture(t, 0)
		got := f.check(t, resolvesEverything(), "Log of ev:src-01", "Log of the console")
		wantCodes(t, got, map[string]int{incidentkb.CodeUncitedLog: 1})
	})
}

func TestCheckV2_AFixedRecordNeedsAnAction(t *testing.T) {
	t.Parallel()
	noAction := []string{
		"actions:\n  - {id: A1, type: prevent, owner: console, item: fixture-item, pr: 101, commit: abc1234, done: \"the test is green\", state: done}\n",
		"actions: []\n",
	}
	f := newCitedFixture(t, 0)
	got := f.check(t, resolvesEverything(), noAction...)
	wantCodes(t, got, map[string]int{incidentkb.CodeNoAction: 1})
	open := f.check(t, resolvesEverything(), append(noAction, "status: fixed", "status: open")...)
	if len(open) != 0 {
		t.Fatalf("an open record has no action to show yet: %v", open)
	}
}

func TestCheckV2_ARecordThatNamesATestNeedsAnIndexRow(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	put(t, f.root, indexRel, "# index\n")
	got := f.check(t, resolvesEverything())
	wantCodes(t, got, map[string]int{incidentkb.CodeNoIndexRow: 1})
	if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(indexRel))); err != nil {
		t.Fatal(err)
	}
	wantCodes(t, f.check(t, resolvesEverything()), map[string]int{incidentkb.CodeNoIndexRow: 1})
	namesNoTest := f.check(t, resolvesEverything(), "`TestFixtureBehavior`", "the fixture")
	if len(namesNoTest) != 0 {
		t.Fatalf("a record that names no test needs no index row: %v", namesNoTest)
	}
}

func TestCheckV2_ARecordNeedsABundle(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	if err := os.RemoveAll(filepath.Join(f.root, "knowledge-base")); err != nil {
		t.Fatal(err)
	}
	got := f.check(t, resolvesEverything())
	if len(got[incidentkb.CodeNoBundle]) != 1 {
		t.Fatalf("a record with no bundle must fail with %q once: %v", incidentkb.CodeNoBundle, got)
	}
	for _, cited := range []string{"src-01", "src-02"} {
		if !containsAny(got[incidentkb.CodeAbsentEntry], cited) {
			t.Fatalf("no absent-entry finding names %s: %v", cited, got)
		}
	}
}

func TestCheckV2_ARecordOfSchema1IsNotACitedRecord(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	problems := incidentkb.CheckV2(f.root, f.id, []byte(f.doc("schema: incident-record/2", "schema: incident-record/1")), resolvesEverything())
	if len(problems) == 0 {
		t.Fatal("CheckV2 must refuse a record that is not of schema 2")
	}
}

func TestCheckWith_ARecordBeforeTheCitationCutoffKeepsTheRulesOfSchema1(t *testing.T) {
	t.Parallel()
	id := citationDay(t, -1) + "-before-cutoff"
	root := t.TempDir()
	doc := strings.ReplaceAll(sampleRecordDoc(), sampleID, id)
	rendered, err := incidentkb.RenderFor(id, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, "docs/incidents/"+id+".md", string(rendered))
	problems, legacy, err := incidentkb.CheckWith(root, id, resolverThatMustNotBeAsked(t))
	if err != nil || legacy || len(problems) != 0 {
		t.Fatalf("a record of schema 1 before the cutoff keeps the rules of schema 1 (no bundle, no citation): problems=%v legacy=%v err=%v", problems, legacy, err)
	}
}

func TestCheckWith_ARecordOnOrAfterTheCitationCutoffMustBeSchema2(t *testing.T) {
	t.Parallel()
	for _, shift := range []int{0, 1} {
		id := citationDay(t, shift) + "-after-cutoff"
		root := t.TempDir()
		doc := strings.ReplaceAll(sampleRecordDoc(), sampleID, id)
		rendered, err := incidentkb.RenderFor(id, []byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, "docs/incidents/"+id+".md", string(rendered))
		problems, legacy, err := incidentkb.CheckWith(root, id, resolverThatMustNotBeAsked(t))
		if err != nil || legacy {
			t.Fatalf("shift %d: legacy=%v err=%v", shift, legacy, err)
		}
		wantCodes(t, byCode(problems), map[string]int{incidentkb.CodeSchema2Required: 1})
	}
}

func TestCheckWith_ASchema2RecordBeforeTheCutoffIsStillChecked(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, -1)
	if err := os.RemoveAll(filepath.Join(f.root, "knowledge-base")); err != nil {
		t.Fatal(err)
	}
	put(t, f.root, "docs/incidents/"+f.id+".md", string(f.rendered(t)))
	problems, _, err := incidentkb.CheckWith(f.root, f.id, resolvesEverything())
	if err != nil || len(byCode(problems)[incidentkb.CodeNoBundle]) != 1 {
		t.Fatalf("a record that opts in to schema 2 gets the rules of schema 2: problems=%v err=%v", problems, err)
	}
}

func TestCheckWith_ACleanRecordOfSchema2PassesFromDisk(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	put(t, f.root, "docs/incidents/"+f.id+".md", string(f.rendered(t)))
	problems, legacy, err := incidentkb.CheckWith(f.root, f.id, resolvesEverything())
	if err != nil || legacy || len(problems) != 0 {
		t.Fatalf("problems=%v legacy=%v err=%v", problems, legacy, err)
	}
	if _, _, err := incidentkb.CheckWith(f.root, "not-an-id", resolvesEverything()); err == nil {
		t.Fatal("a malformed id must be an error")
	}
	if _, _, err := incidentkb.CheckWith(f.root, citationDay(t, 3)+"-absent", resolvesEverything()); err == nil {
		t.Fatal("an absent record must be an error")
	}
}

func TestCheckWith_ALegacyFileStaysLegacy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	id := dayShiftedFromCutoff(t, -1) + "-old"
	put(t, root, "docs/incidents/"+id+".md", "# old\n")
	problems, legacy, err := incidentkb.CheckWith(root, id, resolverThatMustNotBeAsked(t))
	if err != nil || !legacy || len(problems) != 0 {
		t.Fatalf("problems=%v legacy=%v err=%v", problems, legacy, err)
	}
}

func TestCheckAllWith_CollectsTheProblemsOfSchema2AndKeepsTheLegacyList(t *testing.T) {
	t.Parallel()
	f := newCitedFixture(t, 0)
	put(t, f.root, "docs/incidents/"+f.id+".md", string(f.rendered(t)))
	broken := newCitedFixture(t, 1)
	brokenID := broken.id
	put(t, f.root, "docs/incidents/"+brokenID+".md", string(broken.rendered(t)))
	oldID := dayShiftedFromCutoff(t, -1) + "-old"
	put(t, f.root, "docs/incidents/"+oldID+".md", "# old\n")
	put(t, f.root, indexRel, strings.ReplaceAll(indexRowTemplate, "{ID}", f.id))
	report, err := incidentkb.CheckAllWith(f.root, resolvesEverything())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Legacy) != 1 || report.Legacy[0] != oldID {
		t.Fatalf("legacy = %v, want [%s]", report.Legacy, oldID)
	}
	if len(report.Problems[f.id]) != 0 {
		t.Fatalf("the clean record must pass: %v", report.Problems[f.id])
	}
	if got := byCode(report.Problems[brokenID]); len(got[incidentkb.CodeNoBundle]) != 1 || len(got[incidentkb.CodeNoIndexRow]) != 1 {
		t.Fatalf("the record with no bundle and no index row must fail with both: %v", got)
	}
}

func TestCitationCutoff_IsADateAfterEveryRecordOnMain(t *testing.T) {
	t.Parallel()
	if incidentkb.CitationCutoff < incidentkb.LegacyCutoff {
		t.Fatalf("CitationCutoff %q must not precede LegacyCutoff %q", incidentkb.CitationCutoff, incidentkb.LegacyCutoff)
	}
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "docs", "incidents"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !incidentkb.IsRecordFile(name) || len(name) < len("2006-01-02") || name[4] != '-' {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "docs", "incidents", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "schema: incident-record/1") && name[:10] >= incidentkb.CitationCutoff {
			t.Errorf("%s is a record of schema 1 dated on or after CitationCutoff %q, so no commit of main may add one", name, incidentkb.CitationCutoff)
		}
	}
}
