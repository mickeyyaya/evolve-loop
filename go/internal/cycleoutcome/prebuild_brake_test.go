package cycleoutcome

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/committedset"
	"github.com/mickeyyaya/evolve-loop/go/internal/cycleclassify"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasetiming"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func seedBrakeCycle(t *testing.T, root string, cycle int, itemID string, entries []phasetiming.Entry) string {
	t.Helper()
	ws := filepath.Join(root, ".evolve", "runs", "cycle-"+itoa(cycle))
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := committedset.WriteRecord(root, committedset.Record{Cycle: cycle, ItemIDs: []string{itemID}}); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(phasetiming.Path(ws), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

func readItemCauseAndCycle(t *testing.T, path string) (string, int) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cause string `json:"last_prebuild_cause"`
		Cycle int    `json:"last_failure_cycle"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Cause, doc.Cycle
}

func TestPrebuildBrake_SignalCodeRegisteredUnderInboxWithoutConflict(t *testing.T) {
	t.Parallel()
	owner, ok := signalcenter.IsRegistered(codePrebuildBrake)
	if !ok || owner != signalcenter.ModuleInbox {
		t.Fatalf("%s owner = %q (registered=%v), want %q", codePrebuildBrake, owner, ok, signalcenter.ModuleInbox)
	}
	for _, c := range signalcenter.RegistryConflicts() {
		if c.Code == codePrebuildBrake {
			t.Fatalf("registry conflict on %s: %+v", codePrebuildBrake, c)
		}
	}
	for _, o := range signalcenter.FieldOverflows(signalcenter.RegisteredCodes()) {
		if o.Code == codePrebuildBrake {
			t.Fatalf("field overflow on %s: %+v", codePrebuildBrake, o)
		}
	}
}

func TestPrebuildBrake_ThreeDistinctItemsParkNothingAndRaiseOneSignal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	inbox := filepath.Join(root, ".evolve", "inbox")
	evolveDir := filepath.Join(root, ".evolve")
	for _, id := range []string{"item-a", "item-b", "item-c"} {
		writeLaneItem(t, inbox, id, "go/internal/"+id+"/"+id+".go")
	}
	pathC := findItemFile(t, inbox, "item-c")
	if err := os.WriteFile(pathC, []byte(`{"id":"item-c","kind":"bug","failure_count":2,"continuation":{"snapshot_sha":"keep-me","branch":"b","cycle":2600}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == codePrebuildBrake {
			events = append(events, e)
		}
	})
	scoutFail := []phasetiming.Entry{{Phase: "scout", Verdict: "FAIL", Diagnostics: []cyclestate.Diagnostic{{Severity: cyclestate.SeverityError, Code: "SCOUT_REPORT_REJECTED"}}}}
	for i, id := range []string{"item-a", "item-b", "item-c"} {
		ws := seedBrakeCycle(t, root, 2821+i, id, scoutFail)
		in := FailureInputsFor(root, evolveDir, ws, 2821+i, io.Discard)
		in.Ceiling, in.OnCeiling = 3, ""
		if _, err := ApplyFailure(in.WithSignals(center)); err != nil {
			t.Fatalf("ApplyFailure cycle %d: %v", 2821+i, err)
		}
	}
	if len(events) != 1 {
		t.Fatalf("brake signals = %d, want 1: %+v", len(events), events)
	}
	if events[0].Fields["cause"] != "scout" || events[0].Fields["distinct_items"] != "3" || events[0].Fields["threshold"] != "3" || events[0].Fields["window_cycles"] != "15" {
		t.Errorf("unexpected brake signal fields: %+v", events[0].Fields)
	}
	for _, id := range []string{"item-a", "item-b", "item-c"} {
		if hasItem(t, filepath.Join(inbox, "quarantine"), id) {
			t.Errorf("%s was quarantined although the brake fired", id)
		}
		cause, cyc := readItemCauseAndCycle(t, findItemFile(t, inbox, id))
		if cause != "scout" || cyc == 0 {
			t.Errorf("%s stamps = (%q, %d), want cause=scout and cycle>0", id, cause, cyc)
		}
	}
	if got := itemFailureCount(t, findItemFile(t, inbox, "item-c")); got != 2 {
		t.Errorf("item-c failure_count = %d, want 2 (braked item must not be charged)", got)
	}
}

func TestPrebuildBrake_AlreadyParkedItemInWindowStillCounts(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	inbox := filepath.Join(root, ".evolve", "inbox")
	evolveDir := filepath.Join(root, ".evolve")
	for _, id := range []string{"item-a", "item-b", "item-c"} {
		writeLaneItem(t, inbox, id, "go/internal/"+id+"/"+id+".go")
	}
	center := signalcenter.New()
	var brakeCount int
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == codePrebuildBrake {
			brakeCount++
		}
	})
	scoutFail := []phasetiming.Entry{{Phase: "scout", Verdict: "FAIL", Diagnostics: []cyclestate.Diagnostic{{Severity: cyclestate.SeverityError, Code: "SCOUT_REPORT_REJECTED"}}}}

	ws1 := seedBrakeCycle(t, root, 2821, "item-a", scoutFail)
	in1 := FailureInputsFor(root, evolveDir, ws1, 2821, io.Discard)
	in1.Ceiling, in1.OnCeiling = 1, ""
	if _, err := ApplyFailure(in1.WithSignals(center)); err != nil {
		t.Fatalf("cycle 2821: %v", err)
	}
	if !hasItem(t, filepath.Join(inbox, "quarantine"), "item-a") {
		t.Fatal("precondition: item-a must be quarantined at ceiling 1")
	}

	ws2 := seedBrakeCycle(t, root, 2822, "item-b", scoutFail)
	in2 := FailureInputsFor(root, evolveDir, ws2, 2822, io.Discard)
	in2.Ceiling, in2.OnCeiling = 3, ""
	if _, err := ApplyFailure(in2.WithSignals(center)); err != nil {
		t.Fatalf("cycle 2822: %v", err)
	}

	ws3 := seedBrakeCycle(t, root, 2823, "item-c", scoutFail)
	in3 := FailureInputsFor(root, evolveDir, ws3, 2823, io.Discard)
	in3.Ceiling, in3.OnCeiling = 1, ""
	if _, err := ApplyFailure(in3.WithSignals(center)); err != nil {
		t.Fatalf("cycle 2823: %v", err)
	}
	if brakeCount != 1 {
		t.Errorf("brake signals = %d, want 1 (quarantined item-a must still count in window)", brakeCount)
	}
	if hasItem(t, filepath.Join(inbox, "quarantine"), "item-c") {
		t.Error("item-c was quarantined although brake fired with item-a in quarantine")
	}
}

func TestPrebuildBrake_PostBuildChargeClearsStalePrebuildCause(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	inbox := filepath.Join(root, ".evolve", "inbox")
	evolveDir := filepath.Join(root, ".evolve")
	writeLaneItem(t, inbox, "item-a", "go/internal/a/a.go")

	scoutFail := []phasetiming.Entry{{Phase: "scout", Verdict: "FAIL", Diagnostics: []cyclestate.Diagnostic{{Severity: cyclestate.SeverityError, Code: "SCOUT_REPORT_REJECTED"}}}}
	ws1 := seedBrakeCycle(t, root, 2821, "item-a", scoutFail)
	in1 := FailureInputsFor(root, evolveDir, ws1, 2821, io.Discard)
	in1.Ceiling = 5
	if _, err := ApplyFailure(in1); err != nil {
		t.Fatalf("scout failure: %v", err)
	}
	cause1, _ := readItemCauseAndCycle(t, findItemFile(t, inbox, "item-a"))
	if cause1 != "scout" {
		t.Fatalf("cause after scout failure = %q, want scout", cause1)
	}

	buildFail := []phasetiming.Entry{
		{Phase: "scout", Verdict: "PASS"},
		{Phase: "build", Verdict: "FAIL", Diagnostics: []cyclestate.Diagnostic{{Severity: cyclestate.SeverityError, Code: cyclestate.DiagCodeBuildRejected}}},
	}
	ws2 := seedBrakeCycle(t, root, 2822, "item-a", buildFail)
	in2 := FailureInputsFor(root, evolveDir, ws2, 2822, io.Discard)
	in2.Ceiling = 5
	if _, err := ApplyFailure(in2); err != nil {
		t.Fatalf("build failure: %v", err)
	}
	cause2, cyc2 := readItemCauseAndCycle(t, findItemFile(t, inbox, "item-a"))
	if cause2 != "" || cyc2 != 2822 {
		t.Errorf("stamps after build failure = (%q, %d), want (\"\", 2822)", cause2, cyc2)
	}
}

func TestPrebuildBrake_HelpersAndFallbacks(t *testing.T) {
	t.Parallel()
	wsTiming := t.TempDir()
	raw, _ := json.Marshal([]phasetiming.Entry{
		{Phase: "triage", Verdict: "FAIL"},
		{Phase: "retro", Verdict: "PASS"},
	})
	if err := os.WriteFile(phasetiming.Path(wsTiming), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := failedPrebuildPhase(wsTiming, cycleclassify.Result{}); got != "triage" {
		t.Errorf("failedPrebuildPhase (timing fallback) = %q, want triage", got)
	}
	wsPass := t.TempDir()
	passRaw, _ := json.Marshal([]phasetiming.Entry{{Phase: "build", Verdict: "PASS"}})
	if err := os.WriteFile(phasetiming.Path(wsPass), passRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := failedPrebuildPhase(wsPass, cycleclassify.Result{Source: "scout-report.md"}); got != "scout" {
		t.Errorf("failedPrebuildPhase (sentinel fallback) = %q, want scout", got)
	}
	if got := failedPrebuildPhase(t.TempDir(), cycleclassify.Result{Source: "build-report.md"}); got != "" {
		t.Errorf("failedPrebuildPhase (non-prebuild) = %q, want empty", got)
	}

	if got := unroutedCommitted([]string{"a", "", "b", "a", "c"}, false, []string{"b"}); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("unroutedCommitted = %v, want [a c]", got)
	}
	if got := unroutedCommitted([]string{"a"}, true, nil); got != nil {
		t.Errorf("unroutedCommitted(routed=true) = %v, want nil", got)
	}

	var explicitCfg policy.PrebuildBrakeConfig = resolveBrakeConfig(policy.PrebuildBrakeConfig{})
	if explicitCfg != (policy.PrebuildBrakeConfig{Items: 3, WindowCycles: 15}) {
		t.Errorf("resolveBrakeConfig zero = %+v", explicitCfg)
	}

	if dec := evaluatePrebuildBrake(FailureInputs{SystemLevel: true, PrebuildCause: "scout", Cycle: 10}, []string{"a"}); dec.fired {
		t.Error("system-level failure must not fire brake")
	}

	root := t.TempDir()
	inbox := filepath.Join(root, ".evolve", "inbox")
	if err := os.MkdirAll(filepath.Join(inbox, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "bad.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inbox, "incomplete.json"), []byte(`{"id":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := collectWindowCauseItems(inbox, 10, 5, "scout"); len(got) != 0 {
		t.Errorf("collectWindowCauseItems on noise = %v, want empty", got)
	}
	if _, _, _, ok := readPrebuildStamp(filepath.Join(inbox, "missing.json")); ok {
		t.Error("missing file must return ok=false")
	}

	var stderr bytes.Buffer
	stampPrebuildItem(inbox, "not-present", 10, "scout", false, &stderr)
	clearPrebuildCause(inbox, "not-present", &stderr)
	roDir := filepath.Join(t.TempDir(), "inbox")
	roQ := filepath.Join(roDir, "quarantine")
	if err := os.MkdirAll(roQ, 0o755); err != nil {
		t.Fatal(err)
	}
	unwritable := filepath.Join(roQ, "ro.json")
	if err := os.WriteFile(unwritable, []byte(`{"id":"ro","`+inboxbatch.LastPrebuildCauseField+`":"scout"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roQ, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roQ, 0o755) })
	stampPrebuildItem(roDir, "ro", 10, "scout", true, &stderr)
	clearPrebuildCause(roDir, "ro", &stderr)
	if !strings.Contains(stderr.String(), "WARN:") {
		t.Errorf("expected WARN on unwritable stamp/clear, got %q", stderr.String())
	}

	wsDirect := filepath.Join(root, ".evolve", "runs", "cycle-9")
	if err := os.MkdirAll(wsDirect, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := committedset.WriteRecord(root, committedset.Record{Cycle: 9, ItemIDs: []string{"direct-a"}}); err != nil {
		t.Fatal(err)
	}
	writeLaneItem(t, inbox, "direct-a", "go/internal/d/d.go")
	center := signalcenter.New()
	var fired int
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == codePrebuildBrake {
			fired++
		}
	})
	directIn := FailureInputs{
		ProjectRoot:   root,
		Workspace:     wsDirect,
		Cycle:         9,
		Ceiling:       1,
		Stderr:        io.Discard,
		Signals:       center,
		PrebuildCause: "scout",
		PrebuildBrake: policy.PrebuildBrakeConfig{Items: 1, WindowCycles: 5},
	}
	if _, err := ApplyFailure(directIn); err != nil {
		t.Fatalf("ApplyFailure direct: %v", err)
	}
	if fired != 1 {
		t.Errorf("direct FailureInputs with PrebuildBrake.Items=1 fired = %d, want 1", fired)
	}

	clearPrebuildCause(inbox, "incomplete", io.Discard)
}
