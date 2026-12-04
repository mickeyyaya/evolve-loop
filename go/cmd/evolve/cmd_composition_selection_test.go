package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect/inputs"
)

const selectionModule = "example.com/m"

func selectionLane(t *testing.T, makefile, rel, body string) *gittest.Repo {
	t.Helper()
	repo := gittest.Fixture(t)
	for path, content := range map[string]string{
		"go/go.mod":   "module example.com/m\n\ngo 1.23\n",
		"go/Makefile": makefile,
		"go/a/a.go":   "package a\n",
		"go/b/b.go":   "package b\n\nimport _ \"example.com/m/a\"\n",
		"go/c/c.go":   "package c\n",
		"docs/x.md":   "x\n",
	} {
		writeScopeFile(t, repo.Dir, path, content)
	}
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "baseline")
	repo.Git("checkout", "-q", "-b", "lane")
	commitScopeChange(t, repo, rel, body)
	return repo
}

func exampleShadow() selectionShadow {
	shadow := newSelectionShadow()
	loader := inputs.NewLoader()
	loader.Module = selectionModule
	shadow.load = loader.Input
	shadow.module = selectionModule
	return shadow
}

func selectionRecords(t *testing.T, projectRoot string) []testselect.Record {
	t.Helper()
	f, err := os.Open(filepath.Join(projectRoot, ".evolve", testselect.ArtifactName))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []testselect.Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r testselect.Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %q is not one record: %v", sc.Text(), err)
		}
		out = append(out, r)
	}
	return out
}

func siteContext(projectRoot string) context.Context {
	return core.WithRecheckSite(context.Background(), core.RecheckSite{ProjectRoot: projectRoot, Cycle: 11, AuditedBase: "abc123"})
}

func oneRecord(t *testing.T, projectRoot string) testselect.Record {
	t.Helper()
	records := selectionRecords(t, projectRoot)
	if len(records) != 1 {
		t.Fatalf("records = %+v, want exactly one", records)
	}
	return records[0]
}

const selectionRedOutsideTheSelection = "build:\n\t@true\n" +
	"test:\n\t@printf -- '--- FAIL: TestC (0.00s)\\nFAIL\\nFAIL\\texample.com/m/c\\t0.1s\\nFAIL\\texample.com/m/zzz [build failed]\\n'; exit 1\n" +
	"test-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n"

func TestComposedGatesTo_RecordsTheSelectionBesideTheReChecksWithItsEscapes(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, selectionRedOutsideTheSelection, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()

	results := composedGatesShadowed(&bytes.Buffer{}, exampleShadow())(siteContext(project), repo.Dir)

	if results["test"].Status != "fail" {
		t.Fatalf("results = %+v, want the red test gate", results)
	}
	rec := oneRecord(t, project)
	if rec.Stage != "shadow" || rec.Cycle != 11 || rec.AuditedBase != "abc123" || rec.Scope != testselect.ScopeScoped {
		t.Errorf("record head = %+v, want the stage, the cycle, the audited base and the scoped scope", rec)
	}
	byPath := map[string][]string{}
	for _, p := range rec.Packages {
		byPath[p.Path] = p.Reasons
	}
	if !reflect.DeepEqual(byPath["a"], []string{"changed"}) || !reflect.DeepEqual(byPath["b"], []string{"importer"}) || byPath["c"] != nil {
		t.Errorf("selection = %v, want a changed, b importer and c outside", byPath)
	}
	wantEscapes := []testselect.Escape{{Package: "c", Tests: []string{"TestC"}}, {Package: "zzz"}}
	if !reflect.DeepEqual(rec.Escapes, wantEscapes) {
		t.Errorf("escapes = %+v, want %+v: the test red and the build-failed package", rec.Escapes, wantEscapes)
	}
	if !rec.Unnamed {
		t.Error("unnamed = false, want true: a build-failed package gives no key")
	}
	if rec.Counts["changed"] != 1 || rec.Counts["importer"] != 1 {
		t.Errorf("counts = %v, want one changed and one importer", rec.Counts)
	}
}

func TestComposedGatesTo_ASkippedTestGateRecordsNoEscape(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, selectionRedOutsideTheSelection, "docs/x.md", "changed\n")
	project := t.TempDir()

	results := composedGatesShadowed(&bytes.Buffer{}, exampleShadow())(siteContext(project), repo.Dir)

	if results["test"].Status != "pass" {
		t.Fatalf("results = %+v, want the skipped test gate to pass", results)
	}
	rec := oneRecord(t, project)
	if rec.Scope != testselect.ScopeSkipped || len(rec.Escapes) != 0 || rec.Unnamed {
		t.Errorf("record = %+v, want scope skipped with no escape and not unnamed", rec)
	}
}

func TestComposedGatesTo_AFailedTestGateWithNoFailLineAndNoKeyIsUnnamed(t *testing.T) {
	t.Parallel()
	makefile := "build:\n\t@true\ntest:\n\t@echo 'cmd/snap/main.go:11:8: undefined: a.API'; exit 1\ntest-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n"
	repo := selectionLane(t, makefile, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()

	composedGatesShadowed(&bytes.Buffer{}, exampleShadow())(siteContext(project), repo.Dir)

	rec := oneRecord(t, project)
	if !rec.Unnamed || len(rec.Escapes) != 0 {
		t.Errorf("record = %+v, want unnamed true and no named escape", rec)
	}
}

func TestComposedGatesTo_AGateOutputPastItsTailIsMarkedCut(t *testing.T) {
	t.Parallel()
	makefile := "build:\n\t@true\ntest:\n\t@yes xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx | head -n 5000; printf -- 'FAIL\\texample.com/m/c\\t0.1s\\n'; exit 1\ntest-acs-durable:\n\t@true\napicover-enforce:\n\t@true\n"
	repo := selectionLane(t, makefile, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()

	composedGatesShadowed(&bytes.Buffer{}, exampleShadow())(siteContext(project), repo.Dir)

	if rec := oneRecord(t, project); !rec.TailCut {
		t.Errorf("record = %+v, want tail_cut true", rec)
	}
}

func TestComposedGatesTo_AGreenGateAfterAShortOutputIsNotCut(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, shadowGreenGates, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()

	composedGatesShadowed(&bytes.Buffer{}, exampleShadow())(siteContext(project), repo.Dir)

	if rec := oneRecord(t, project); rec.TailCut || len(rec.Escapes) != 0 || rec.Unnamed {
		t.Errorf("record = %+v, want a clean record", rec)
	}
}

func TestComposedGatesTo_TheRealWiringWritesOneRecordForASite(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, shadowGreenGates, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()

	composedGatesTo(&bytes.Buffer{})(siteContext(project), repo.Dir)

	if rec := oneRecord(t, project); rec.Stage != "shadow" || rec.Cycle != 11 {
		t.Errorf("record = %+v, want one shadow record of cycle 11", rec)
	}
}

func TestComposedGatesTo_WithNoRecheckSiteNoSelectionRecordIsWritten(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, shadowGreenGates, "go/a/a.go", "package a\n\nfunc A() {}\n")

	composedGatesTo(&bytes.Buffer{})(context.Background(), repo.Dir)

	if got := selectionRecords(t, repo.Dir); got != nil {
		t.Errorf("a caller that names no site left records %+v", got)
	}
}

func selectionRunOf(scope changedpkgs.Scope, out string) selectionRun {
	return selectionRun{
		ctx:     siteContext("unused"),
		scope:   scope,
		results: map[string]ciparity.GateOutcome{"test": {Status: "fail", Reds: baseattr.ParseGoTest(out)}},
	}
}

func shadowWithInput(in testselect.Input, fault *inputs.Fault, written *[]testselect.Record) selectionShadow {
	return selectionShadow{
		load:   func(context.Context, string, string, string) (testselect.Input, *inputs.Fault) { return in, fault },
		module: selectionModule,
		write: func(_ string, r testselect.Record) (string, error) {
			*written = append(*written, r)
			return "", nil
		},
	}
}

func TestSelectionShadow_ARedTestOutsideTheNamesOfAByNameMemberIsAnEscape(t *testing.T) {
	t.Parallel()
	in := testselect.Input{
		Changed: []testselect.Change{{Path: "docs/x.md"}},
		Rows:    []testselect.Row{{Package: "./r", Path: "docs/", Tests: []string{"TestA"}}},
	}
	out := "--- FAIL: TestB (0.00s)\nFAIL\nFAIL\texample.com/m/r\t0.1s\n"
	var written []testselect.Record

	shadowWithInput(in, nil, &written).record(io.Discard, selectionRunOf(changedpkgs.Scope{Full: true}, out))

	if len(written) != 1 || !reflect.DeepEqual(written[0].Escapes, []testselect.Escape{{Package: "r", Tests: []string{"TestB"}}}) {
		t.Fatalf("records = %+v, want the escape r with TestB", written)
	}
	if written[0].Scope != testselect.ScopeFull {
		t.Errorf("scope = %q, want full", written[0].Scope)
	}
	whole := testselect.Input{Changed: in.Changed, Rows: []testselect.Row{{Package: "./r", Path: "docs/"}}}
	written = nil
	shadowWithInput(whole, nil, &written).record(io.Discard, selectionRunOf(changedpkgs.Scope{Full: true}, out))
	if len(written) != 1 || len(written[0].Escapes) != 0 {
		t.Errorf("records = %+v, want no escape when r runs as a whole package", written)
	}
}

func TestSelectionShadow_TheClosureGapNamesTheImportersTheComposedScopeDrops(t *testing.T) {
	t.Parallel()
	in := testselect.Input{
		Changed: []testselect.Change{{Path: "go/a/a.go"}},
		Graph: testselect.Graph{
			Packages: map[string]testselect.Line{"a": {}, "b": {Deps: []string{"a"}}, "c": {Deps: []string{"a"}}},
			TestDeps: map[string][]string{"b": {"b", "a"}, "c": {"c", "a"}},
		},
	}
	scope := changedpkgs.Scope{Packages: []string{"./a/...", "./b/..."}}
	var written []testselect.Record
	run := selectionRunOf(scope, "")
	run.results["test"] = ciparity.GateOutcome{Status: "pass"}

	shadowWithInput(in, nil, &written).record(io.Discard, run)

	if len(written) != 1 || !reflect.DeepEqual(written[0].ClosureGap, []string{"c"}) {
		t.Errorf("records = %+v, want the gap c: the one-hop scope keeps a and b", written)
	}
}

func TestSelectionShadow_AFaultOfTheInputsIsRecordedAsAWholeSelectionWithItsCause(t *testing.T) {
	t.Parallel()
	var written []testselect.Record
	fault := &inputs.Fault{Cause: testselect.CauseGraph, Err: errors.New("go list passed its limit")}

	shadowWithInput(testselect.Input{}, fault, &written).record(io.Discard, selectionRunOf(changedpkgs.Scope{Full: true}, ""))

	if len(written) != 1 || !written[0].Whole || written[0].Cause != testselect.CauseGraph || !strings.Contains(written[0].Degraded, "limit") {
		t.Errorf("records = %+v, want a whole record with the cause graph and the fault text", written)
	}
}

func TestSelectionShadow_ARecordThatCannotBeWrittenLogsAWarning(t *testing.T) {
	t.Parallel()
	shadow := shadowWithInput(testselect.Input{}, nil, new([]testselect.Record))
	shadow.write = func(string, testselect.Record) (string, error) { return "", errors.New("disk is full") }
	var log bytes.Buffer

	shadow.record(&log, selectionRunOf(changedpkgs.Scope{Full: true}, ""))

	if !strings.Contains(log.String(), "disk is full") || !strings.Contains(log.String(), "the verdict stands") {
		t.Errorf("log = %q, want a warning that names the error", log.String())
	}
}

func TestScopeKind_NamesAFullAScopedAndASkippedGate(t *testing.T) {
	t.Parallel()
	for scope, want := range map[string]changedpkgs.Scope{
		testselect.ScopeFull:    {Full: true},
		testselect.ScopeScoped:  {Packages: []string{"./a/..."}},
		testselect.ScopeSkipped: {},
	} {
		if got := scopeKind(want); got != scope {
			t.Errorf("scopeKind(%+v) = %q, want %q", want, got, scope)
		}
	}
}

func TestTailWriter_CountsTheBytesItDrops(t *testing.T) {
	t.Parallel()
	tail := newTailWriter(8)
	_, _ = tail.Write([]byte("0123456789"))
	_, _ = tail.Write([]byte("ab"))

	if tail.dropped != 4 || tail.String() != "456789ab" {
		t.Errorf("dropped = %d, tail = %q, want 4 and the last 8 bytes", tail.dropped, tail.String())
	}
}

func TestComposedGatesWith_TheResultsAreIdenticalWhateverTheRecorderDoes(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, selectionRedOutsideTheSelection, "go/a/a.go", "package a\n\nfunc A() {}\n")
	project := t.TempDir()
	baseline := verdictsOf(composedGatesWith(io.Discard, exampleShadow(), func(io.Writer, selectionRun) {})(siteContext(project), repo.Dir))

	loader := inputs.NewLoader()
	loader.Module = selectionModule
	timeout := loader
	timeout.Timeout = 20 * time.Millisecond
	timeout.Run = func(ctx context.Context, _, _ string, _, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
		<-ctx.Done()
		return -1, ctx.Err()
	}
	parse := loader
	parse.Run = func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
		_, _ = io.WriteString(stdout, "this is not json")
		return 0, nil
	}
	loadFails := loader
	loadFails.Run = func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
		return 0, errors.New("go is not installed")
	}
	withLoader := func(l inputs.Loader) selectionRecorder {
		shadow := exampleShadow()
		shadow.load = l.Input
		return shadow.record
	}
	for name, record := range map[string]selectionRecorder{
		"a loader error":         withLoader(loadFails),
		"a loader timeout":       withLoader(timeout),
		"a parse error":          withLoader(parse),
		"a record that fails":    exampleShadowFailingWrite().record,
		"a recorder that panics": func(io.Writer, selectionRun) { panic("boom") },
		"a recorder that rewrites its results": func(_ io.Writer, run selectionRun) {
			for gate := range run.results {
				run.results[gate] = ciparity.GateOutcome{Status: "pass"}
			}
		},
	} {
		var log bytes.Buffer

		got := verdictsOf(composedGatesWith(&log, exampleShadow(), record)(siteContext(project), repo.Dir))

		if !reflect.DeepEqual(got, baseline) {
			t.Errorf("%s: results = %+v, want the results with no recorder %+v: only the measured wall time can differ", name, got, baseline)
		}
	}
}

func verdictsOf(results map[string]ciparity.GateOutcome) map[string]ciparity.GateOutcome {
	out := make(map[string]ciparity.GateOutcome, len(results))
	for gate, outcome := range results {
		outcome.Elapsed = 0
		outcome.CPU = 0
		out[gate] = outcome
	}
	return out
}

func exampleShadowFailingWrite() selectionShadow {
	shadow := exampleShadow()
	shadow.write = func(string, testselect.Record) (string, error) { return "", errors.New("read-only plane") }
	return shadow
}

func TestComposedGatesWith_TheRecorderRunsAfterEachGateResultIsFixed(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, shadowGreenGates, "go/a/a.go", "package a\n\nfunc A() {}\n")
	var seen []string
	var cuts map[string]bool

	composedGatesWith(io.Discard, exampleShadow(), func(_ io.Writer, run selectionRun) {
		for gate := range run.results {
			seen = append(seen, gate)
		}
		cuts = run.tailCuts
	})(context.Background(), repo.Dir)

	if len(seen) != len(ciparity.RequiredComposedGates) {
		t.Errorf("the recorder saw gates %v, want each of %v", seen, ciparity.RequiredComposedGates)
	}
	for _, gate := range ciparity.RequiredComposedGates {
		if cut, ran := cuts[gate]; !ran || cut {
			t.Errorf("tail cut of %s = %v (ran %v), want a recorded false for a gate with short output", gate, cut, ran)
		}
	}
}

func TestSelectionShadow_TheLoaderDiffsAgainstTheBaseOfTheRun(t *testing.T) {
	t.Parallel()
	var gotBase string
	shadow := shadowWithInput(testselect.Input{}, nil, new([]testselect.Record))
	shadow.load = func(_ context.Context, _, base, _ string) (testselect.Input, *inputs.Fault) {
		gotBase = base
		return testselect.Input{}, nil
	}
	run := selectionRunOf(changedpkgs.Scope{Full: true}, "")
	run.base = "the-run-base"

	shadow.record(io.Discard, run)

	if gotBase != "the-run-base" {
		t.Errorf("loader base = %q, want the base carried in the run", gotBase)
	}
}

func TestComposedGatesWith_TheRecorderGetsTheBaseOfTheGateScope(t *testing.T) {
	t.Parallel()
	repo := selectionLane(t, shadowGreenGates, "go/a/a.go", "package a\n\nfunc A() {}\n")
	var base string

	composedGatesWith(io.Discard, exampleShadow(), func(_ io.Writer, run selectionRun) { base = run.base })(context.Background(), repo.Dir)

	if base != "main" {
		t.Errorf("run base = %q, want main: the base of changedpkgs.GateScope", base)
	}
}

func TestGuardSelectionShadow_APanicAppendsOneRecordThatNamesItWithNoSelection(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	run := selectionRun{ctx: siteContext(project), scope: changedpkgs.Scope{Full: true}}

	exampleShadow().guard(io.Discard, func(io.Writer, selectionRun) { panic("boom") }, run)

	rec := oneRecord(t, project)
	if !strings.Contains(rec.Degraded, "boom") || rec.Stage != shadowStage || rec.Cycle != 11 || rec.Scope != testselect.ScopeFull {
		t.Errorf("record = %+v, want the panic named in degraded, the stage, the cycle and the scope", rec)
	}
	if len(rec.Packages) != 0 || rec.Counts != nil {
		t.Errorf("record = %+v, want no selection", rec)
	}
}

func TestSelectionShadowGuard_APanicRecordGoesThroughTheInjectedWriter(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	shadow := exampleShadow()
	var plane string
	var got testselect.Record
	shadow.write = func(p string, r testselect.Record) (string, error) {
		plane, got = p, r
		return "", nil
	}

	shadow.guard(io.Discard, func(io.Writer, selectionRun) { panic("boom") }, selectionRun{ctx: siteContext(project)})

	if plane != filepath.Join(project, ".evolve") || !strings.Contains(got.Degraded, "boom") {
		t.Errorf("plane = %q, record = %+v, want the panic record in the plane of the site", plane, got)
	}
	if recs := selectionRecords(t, project); len(recs) != 0 {
		t.Errorf("records = %+v, want none on the real plane", recs)
	}
}

func TestGuardSelectionShadow_APanicWithNoSiteWritesNoRecord(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer

	exampleShadow().guard(&log, func(io.Writer, selectionRun) { panic("boom") }, selectionRun{ctx: context.Background()})

	if !strings.Contains(log.String(), "boom") {
		t.Errorf("log = %q, want the panic named", log.String())
	}
}

func TestGuardSelectionShadow_APanicRecordThatCannotBeWrittenLogsTheWriteError(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "plane")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer

	exampleShadow().guard(&log, func(io.Writer, selectionRun) { panic("boom") }, selectionRun{ctx: siteContext(file)})

	if !strings.Contains(log.String(), "not written") {
		t.Errorf("log = %q, want the failed write named", log.String())
	}
}

func TestGuardSelectionShadow_APanicIsRecoveredAndLogged(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer

	exampleShadow().guard(&log, func(io.Writer, selectionRun) { panic("boom") }, selectionRun{ctx: context.Background()})

	if !strings.Contains(log.String(), "boom") || !strings.Contains(log.String(), "the verdict stands") {
		t.Errorf("log = %q, want the panic named and the verdict kept", log.String())
	}
}
