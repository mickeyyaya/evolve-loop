package itemgatereview

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/triagecap"
)

type fixture struct {
	root, workspace string
	center          *signalcenter.Center
	logs            *bytes.Buffer
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte(body), 0o600)
	}
	if err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	return fixture{root: t.TempDir(), workspace: t.TempDir(), center: signalcenter.New(), logs: &bytes.Buffer{}}
}

func (f fixture) item(t *testing.T, id, body string) {
	t.Helper()
	writeFile(t, filepath.Join(f.root, ".evolve", "inbox", id+".json"), body)
}

func (f fixture) companion(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(f.workspace, triagecap.TriageDecisionName())
	writeFile(t, path, body)
	return path
}

func (f fixture) input() core.ReviewInput {
	return core.ReviewInput{
		Cycle: 12, RunID: "run-1", Phase: string(core.PhaseTriage),
		Response:  core.PhaseResponse{Verdict: core.VerdictPASS},
		Workspace: f.workspace, ProjectRoot: f.root, Signals: f.center,
	}
}

func (f fixture) reviewer(c Config) *Reviewer {
	r := NewReviewer(c)
	r.log = f.logs
	return r
}

func shadowConfig() Config {
	return Config{SpecStage: config.StageShadow, SizeStage: config.StageShadow, MaxFiles: 5}
}

func (f fixture) gateEvents(codes ...signalcenter.Code) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range f.center.Recent() {
		for _, c := range codes {
			if e.Code == c {
				out = append(out, e)
			}
		}
	}
	return out
}

const soundItem = `{"id":"sound","title":"t","acceptance":["a"],"files":["go/a/a.go"],"interface":["go:internal/a.F"]}`
const bareItem = `{"id":"bare","title":"t","acceptance":["a"],"files":["go/b/b.go"]}`

func twoCardFixture(t *testing.T) (fixture, string) {
	f := newFixture(t)
	f.item(t, "sound", soundItem)
	f.item(t, "bare", bareItem)
	companion := f.companion(t, `{"top_n":[{"id":"bare","files":["go/b/b.go"]},{"id":"sound","files":["go/a/1.go","go/a/2.go","go/a/3.go","go/a/4.go","go/a/5.go","go/a/6.go"]}]}`)
	return f, companion
}

func TestReviewer_AtShadowTwoCardsGiveTwoSpecAndTwoSizeSignalsInTopNOrderAndChangeNothing(t *testing.T) {
	t.Parallel()
	f, companion := twoCardFixture(t)
	before, _ := os.ReadFile(companion)

	res := f.reviewer(shadowConfig()).Review(context.Background(), f.input())

	if !res.Approve {
		t.Fatalf("result = %+v, want approve", res)
	}
	events := f.gateEvents(CodeSpecGate, CodeSizeGate)
	var order []string
	for _, e := range events {
		order = append(order, string(e.Code)+"/"+e.Fields["item"])
	}
	want := "TRIAGE_SPEC_GATE/bare TRIAGE_SIZE_GATE/bare TRIAGE_SPEC_GATE/sound TRIAGE_SIZE_GATE/sound"
	if got := strings.Join(order, " "); got != want {
		t.Fatalf("signals = %s, want %s", got, want)
	}
	after, _ := os.ReadFile(companion)
	if !bytes.Equal(before, after) {
		t.Errorf("triage-decision.json changed at shadow:\n%s\n%s", before, after)
	}
}

func TestReviewer_TheSpecSignalCarriesItsFields(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	e := f.gateEvents(CodeSpecGate)[0]
	for k, v := range map[string]string{
		"stage": "shadow", "item": "bare", "would_send_back": "true", "sent_back": "false",
		"reasons": "spec:no-interface", "item_found": "true", "acceptance_lines": "1", "interface_entries": "0",
	} {
		if e.Fields[k] != v {
			t.Errorf("field %s = %q, want %q (fields %v)", k, e.Fields[k], v, e.Fields)
		}
	}
	if e.Severity != signalcenter.SeverityWarn || e.Kind != signalcenter.KindGatePassed || e.Module != signalcenter.ModuleTriage || e.Cycle != 12 || e.Phase != "triage" {
		t.Errorf("event = %+v, want a WARN gate.passed of module triage for cycle 12", e)
	}
}

func TestReviewer_TheSizeSignalCarriesItsFields(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	e := f.gateEvents(CodeSizeGate)[1]
	for k, v := range map[string]string{
		"stage": "shadow", "item": "sound", "would_send_back": "true", "sent_back": "false",
		"reasons": "size:files>cap", "declared_files": "6", "size_source": "card", "cap": "5",
	} {
		if e.Fields[k] != v {
			t.Errorf("field %s = %q, want %q (fields %v)", k, e.Fields[k], v, e.Fields)
		}
	}
	if e.Severity != signalcenter.SeverityWarn {
		t.Errorf("severity = %v, want WARN for a failing rule", e.Severity)
	}
}

func TestReviewer_APassingRuleIsInfoWithNoReasons(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "sound", soundItem)
	f.companion(t, `{"top_n":[{"id":"sound","files":["go/a/a.go"]}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	for _, e := range f.gateEvents(CodeSpecGate, CodeSizeGate) {
		if e.Severity != signalcenter.SeverityInfo || e.Fields["would_send_back"] != "false" || e.Fields["reasons"] != "" {
			t.Errorf("event = %+v, want an INFO pass with no reasons", e)
		}
	}
}

func TestReviewer_OtherPhasesAndBothRulesOffDoNothing(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	other := f.input()
	other.Phase = string(core.PhaseBuild)
	if res := f.reviewer(shadowConfig()).Review(context.Background(), other); !res.Approve {
		t.Errorf("build phase result = %+v, want approve", res)
	}
	off := Config{SpecStage: config.StageOff, SizeStage: config.StageOff, MaxFiles: 5}
	if res := f.reviewer(off).Review(context.Background(), f.input()); !res.Approve {
		t.Errorf("off result = %+v, want approve", res)
	}
	if n := len(f.gateEvents(CodeSpecGate, CodeSizeGate)); n != 0 {
		t.Errorf("%d signals, want none", n)
	}
}

func TestReviewer_AReportThatIsNotAPassGivesNoDecision(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	for _, verdict := range []string{core.VerdictFAIL, core.VerdictWARN, core.VerdictSKIPPED, ""} {
		in := f.input()
		in.Response.Verdict = verdict
		if res := f.reviewer(shadowConfig()).Review(context.Background(), in); !res.Approve {
			t.Errorf("verdict %q result = %+v, want approve", verdict, res)
		}
	}
	if n := len(f.gateEvents(CodeSpecGate, CodeSizeGate)); n != 0 {
		t.Errorf("%d signals for reports that are not a PASS, want none", n)
	}
}

func TestReviewer_OneRuleOffEmitsOnlyTheOther(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	f.reviewer(Config{SpecStage: config.StageOff, SizeStage: config.StageShadow, MaxFiles: 5}).Review(context.Background(), f.input())
	if n := len(f.gateEvents(CodeSpecGate)); n != 0 {
		t.Errorf("%d spec signals with the spec rule off, want none", n)
	}
	if n := len(f.gateEvents(CodeSizeGate)); n != 2 {
		t.Errorf("%d size signals, want 2", n)
	}
	g, _ := twoCardFixture(t)
	g.reviewer(Config{SpecStage: config.StageShadow, SizeStage: config.StageOff, MaxFiles: 5}).Review(context.Background(), g.input())
	if len(g.gateEvents(CodeSpecGate)) != 2 || len(g.gateEvents(CodeSizeGate)) != 0 {
		t.Errorf("spec %d size %d, want 2 spec signals only", len(g.gateEvents(CodeSpecGate)), len(g.gateEvents(CodeSizeGate)))
	}
}

func TestReviewer_ACompanionWithAnEmptyTopNGivesNoDecisionWhateverTheProseSays(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "routed-card", soundItem)
	f.companion(t, `{"top_n":[],"escalate_block":[{"id":"routed-card"}]}`)
	writeFile(t, filepath.Join(f.workspace, triagecap.TriageArtifactName()), "## top_n\n- routed-card: Do it - priority=H, files=go/a/a.go, source=scout\n")
	if res := f.reviewer(shadowConfig()).Review(context.Background(), f.input()); !res.Approve {
		t.Errorf("result = %+v, want approve", res)
	}
	if n := len(f.gateEvents(CodeSpecGate, CodeSizeGate)); n != 0 {
		t.Errorf("%d signals for a routed card, want none", n)
	}
}

func TestReviewer_AnAbsentCompanionGivesTheCardsOfTheProse(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "prose-card", `{"id":"prose-card","acceptance":["a"],"interface":["go:x.Y"]}`)
	writeFile(t, filepath.Join(f.workspace, triagecap.TriageArtifactName()), "## top_n\n- prose-card: Do it - priority=H, files=go/a/a.go;go/a/b.go, source=scout\n")
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	events := f.gateEvents(CodeSizeGate)
	if len(events) != 1 || events[0].Fields["item"] != "prose-card" || events[0].Fields["declared_files"] != "2" {
		t.Errorf("size events = %+v, want one for prose-card with 2 files", events)
	}
}

func TestReviewer_ACardWithNoItemIsNotASpecFailureAndTheSizeRuleJudgesTheCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.companion(t, `{"top_n":[{"id":"orphan","files":["go/a/1.go","go/a/2.go","go/a/3.go","go/a/4.go","go/a/5.go","go/a/6.go"]}]}`)
	if res := f.reviewer(shadowConfig()).Review(context.Background(), f.input()); !res.Approve {
		t.Fatalf("result = %+v, want approve", res)
	}
	spec := f.gateEvents(CodeSpecGate)[0]
	if spec.Fields["item_found"] != "false" || spec.Fields["would_send_back"] != "false" || spec.Fields["reasons"] != "spec:item-not-found" || spec.Severity != signalcenter.SeverityInfo {
		t.Errorf("spec event = %+v, want item_found=false, no send back, spec:item-not-found, INFO", spec)
	}
	if size := f.gateEvents(CodeSizeGate)[0]; size.Fields["would_send_back"] != "true" || size.Fields["declared_files"] != "6" {
		t.Errorf("size event = %+v, want the card judged alone", size)
	}
	if warns := strings.Count(f.logs.String(), "WARN"); warns != 1 || !strings.Contains(f.logs.String(), "orphan") {
		t.Errorf("log = %q, want one WARN line that names the card", f.logs.String())
	}
}

func TestReviewer_ADocumentItemNeedsOnlyAFileEntry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "doc-card", `{"id":"doc-card","deliverable_kind":"document","acceptance":["a"],"interface":["file:docs/x.md#1"]}`)
	f.companion(t, `{"top_n":[{"id":"doc-card","files":["docs/x.md"]}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	if e := f.gateEvents(CodeSpecGate)[0]; e.Fields["would_send_back"] != "false" {
		t.Errorf("spec event = %+v, want a pass for a document item", e)
	}
}

func TestReviewer_TheItemFilesCountWhenTheCardNamesNone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "item-files", `{"id":"item-files","acceptance":["a"],"interface":["go:x.Y"],"files":["go/a/1.go","go/a/2.go"]}`)
	f.companion(t, `{"top_n":[{"id":"item-files"}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	if e := f.gateEvents(CodeSizeGate)[0]; e.Fields["size_source"] != "item" || e.Fields["declared_files"] != "2" {
		t.Errorf("size event = %+v, want 2 files from the item", e)
	}
}

func TestReviewer_AnUnreadableInboxFailsOpenWithOneWarnAndNoDecision(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	writeFile(t, filepath.Join(f.root, ".evolve", "inbox"), "not a directory")
	f.companion(t, `{"top_n":[{"id":"any","files":["go/a/a.go"]}]}`)
	if res := f.reviewer(shadowConfig()).Review(context.Background(), f.input()); !res.Approve {
		t.Fatalf("result = %+v, want approve", res)
	}
	if n := len(f.gateEvents(CodeSpecGate, CodeSizeGate)); n != 0 {
		t.Errorf("%d signals with an unreadable inbox, want none", n)
	}
	if !strings.Contains(f.logs.String(), "WARN") || !strings.Contains(f.logs.String(), "load inbox") {
		t.Errorf("log = %q, want a WARN that names the load fault", f.logs.String())
	}
}

func TestReviewer_AnItemFileThatCannotBeReadIsLoggedAndTheRestStillJudged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "sound", soundItem)
	writeFile(t, filepath.Join(f.root, ".evolve", "inbox", "broken.json"), "{not json")
	f.companion(t, `{"top_n":[{"id":"sound","files":["go/a/a.go"]}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	if !strings.Contains(f.logs.String(), "broken.json") {
		t.Errorf("log = %q, want the inbox warning for broken.json", f.logs.String())
	}
	if n := len(f.gateEvents(CodeSpecGate, CodeSizeGate)); n != 2 {
		t.Errorf("%d signals, want 2", n)
	}
}

func TestReviewer_AClaimedItemOfTheCycleBacksItsCard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	writeFile(t, filepath.Join(inboxbatch.ProcessingCycleDir(filepath.Join(f.root, ".evolve", "inbox"), 12), "claimed.json"), soundItem)
	f.companion(t, `{"top_n":[{"id":"sound","files":["go/a/a.go"]}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	if e := f.gateEvents(CodeSpecGate)[0]; e.Fields["item_found"] != "true" {
		t.Errorf("spec event = %+v, want the claimed item found", e)
	}
}

func TestReviewer_TheOpenCopyOfADuplicateIDBacksTheCardNotTheClaimedCopy(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.item(t, "sound", soundItem)
	writeFile(t, filepath.Join(inboxbatch.ProcessingCycleDir(filepath.Join(f.root, ".evolve", "inbox"), 12), "dup.json"),
		`{"id":"sound","acceptance":["a"],"files":["go/a/a.go"]}`)
	f.companion(t, `{"top_n":[{"id":"sound","files":["go/a/a.go"]}]}`)
	f.reviewer(shadowConfig()).Review(context.Background(), f.input())
	if e := f.gateEvents(CodeSpecGate)[0]; e.Fields["interface_entries"] != "1" {
		t.Errorf("spec event = %+v, want interface_entries 1 from the open copy", e)
	}
}

func TestReviewer_ANilSignalCenterStillApproves(t *testing.T) {
	t.Parallel()
	f, _ := twoCardFixture(t)
	in := f.input()
	in.Signals = nil
	if res := f.reviewer(shadowConfig()).Review(context.Background(), in); !res.Approve {
		t.Errorf("result = %+v, want approve", res)
	}
}

func TestNewReviewer_WritesItsLogLinesToStderrByDefault(t *testing.T) {
	t.Parallel()
	if NewReviewer(shadowConfig()).log != os.Stderr {
		t.Error("NewReviewer does not log to stderr")
	}
}

func TestCodes_AreRegisteredForTheTriageModule(t *testing.T) {
	t.Parallel()
	for _, code := range []signalcenter.Code{CodeSpecGate, CodeSizeGate} {
		if _, ok := signalcenter.IsRegistered(code); !ok {
			t.Errorf("%s is not registered", code)
		}
	}
	if CodeSpecGate != "TRIAGE_SPEC_GATE" || CodeSizeGate != "TRIAGE_SIZE_GATE" {
		t.Errorf("codes = %s, %s", CodeSpecGate, CodeSizeGate)
	}
}
