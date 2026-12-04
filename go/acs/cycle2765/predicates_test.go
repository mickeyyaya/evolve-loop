//go:build acs

package cycle2765

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/clicontrol"
	"github.com/mickeyyaya/evolve-loop/go/internal/clihealth"
	"github.com/mickeyyaya/evolve-loop/go/internal/quotastate"
	"github.com/mickeyyaya/evolve-loop/go/internal/usageevidence"
	"github.com/mickeyyaya/evolve-loop/go/internal/usageprobe"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	probedCLI      = "claude"
	weekScope      = "all models"
	weekResetText  = "Dec 6 at 8:59pm (Asia/Taipei)"
	nextWeekReset  = "Dec 13 at 8:59pm (Asia/Taipei)"
	rawPaneKey     = "raw_pane"
	elapsedMinutes = 48
)

var firstReading = time.Date(2026, 12, 3, 0, 24, 2, 0, time.UTC)

var weekResetsAt = time.Date(2026, 12, 6, 12, 59, 0, 0, time.UTC)

func weekWindow(percentUsed float64, resetText string, resetsAt *time.Time) quotastate.UsageWindow {
	return quotastate.UsageWindow{
		Scope: weekScope, Kind: quotastate.KindWeek, PercentUsed: percentUsed,
		ResetsText: resetText, ResetsAt: resetsAt, Family: probedCLI,
	}
}

func weekObservation(percentUsed float64, at time.Time, resetText string, resetsAt *time.Time) usageprobe.Observation {
	return usageprobe.Observation{
		CLI: probedCLI, ObservedAt: at,
		Windows: []quotastate.UsageWindow{weekWindow(percentUsed, resetText, resetsAt)},
	}
}

func claudePane(weekPercent string) string {
	return "  Current session\n" +
		"  ██████                                           12% used\n" +
		"  Resets 8:29pm (Asia/Taipei)\n\n" +
		"  Current week (all models)\n" +
		"  ██████████████████████████████████████████████████ " + weekPercent + "% used\n" +
		"  Resets " + weekResetText + "\n"
}

func storedWeekPercent(t *testing.T, evolveDir string) float64 {
	t.Helper()
	all, err := usageprobe.LoadObservations(evolveDir)
	if err != nil {
		t.Fatalf("LoadObservations: %v", err)
	}
	for _, w := range all[probedCLI].Windows {
		if w.Scope == weekScope {
			return w.PercentUsed
		}
	}
	t.Fatalf("usage-windows.json holds no %q window for %s: %+v", weekScope, probedCLI, all)
	return 0
}

func rawPaneStored(t *testing.T, evolveDir, cli string) string {
	t.Helper()
	data, err := os.ReadFile(usageprobe.WindowsPath(evolveDir))
	if err != nil {
		t.Fatalf("read the windows record: %v", err)
	}
	var all map[string]map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatalf("usage-windows.json is not a JSON object of objects: %v\n%s", err, data)
	}
	raw, _ := all[cli][rawPaneKey].(string)
	return raw
}

func windowsOfThePane(string, string) []quotastate.UsageWindow {
	return []quotastate.UsageWindow{weekWindow(50, weekResetText, &weekResetsAt)}
}

func TestC2765_001_PreWaveProbeKeepsItsRawPaneBesideTheReading(t *testing.T) {
	evolveDir := t.TempDir()
	pane := claudePane("98")
	prober := &usageprobe.Prober{
		Families: []string{probedCLI},
		Probe:    func(context.Context, string) (string, error) { return pane, nil },
		Classify: func(string, string) bool { return false },
		Windows:  windowsOfThePane,
		Record:   usageprobe.PaneRecorder(evolveDir),
		Store:    clihealth.NewStore(t.TempDir(), nil),
		Log:      io.Discard,
	}

	prober.Run(context.Background())

	if got := rawPaneStored(t, evolveDir, probedCLI); got != pane {
		t.Errorf("usage-windows.json %s.%s = %q; want the exact pane the probe captured:\n%s", probedCLI, rawPaneKey, got, pane)
	}
}

func TestC2765_002_FailurePathQueryKeepsItsRawPaneBesideTheReading(t *testing.T) {
	evolveDir := t.TempDir()
	pane := claudePane("98")
	source := &usageprobe.EvidenceSource{
		Prober: &usageprobe.Prober{
			Probe:   func(context.Context, string) (string, error) { return pane, nil },
			Windows: windowsOfThePane,
			Log:     io.Discard,
		},
		EvolveDir: evolveDir, Timeout: 5 * time.Second, TTL: time.Minute, Act: true,
	}

	source.Explain(context.Background(), usageprobe.Query{CLI: probedCLI, Family: probedCLI})

	if got := rawPaneStored(t, evolveDir, probedCLI); got != pane {
		t.Errorf("the failure-path usage query stored %s = %q; want the exact pane it captured", rawPaneKey, got)
	}
}

func TestC2765_003_TheClihealthReadoutAndTheCLIWiringCiteTheRawPane(t *testing.T) {
	field, ok := reflect.TypeOf(usageprobe.Observation{}).FieldByName("RawPane")
	if !ok || field.Type.Kind() != reflect.String || field.Tag.Get("json") != rawPaneKey+",omitempty" {
		t.Fatalf("usageprobe.Observation has no string field RawPane tagged json:%q: %+v", rawPaneKey+",omitempty", field)
	}
	cmdDir := filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
	if !assignsField(t, filepath.Join(cmdDir, "cmd_clihealth_usage.go"), "readUsage", "RawPane") {
		t.Errorf("readUsage in cmd_clihealth_usage.go never sets RawPane, so evolve clihealth usage cites no capture in its reading")
	}
	if !callsIn(t, filepath.Join(cmdDir, "cli_usage_probe.go"), "newUsageProber", "usageprobe", "PaneRecorder") {
		t.Errorf("newUsageProber in cli_usage_probe.go does not wire usageprobe.PaneRecorder, so the pre-wave probe never reaches the recorder")
	}
}

func assignsField(t *testing.T, path, funcName, field string) bool {
	t.Helper()
	found := false
	inspectFunc(t, path, funcName, func(n ast.Node) {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == field {
			found = true
		}
		if kv, ok := n.(*ast.KeyValueExpr); ok {
			if key, ok := kv.Key.(*ast.Ident); ok && key.Name == field {
				found = true
			}
		}
	})
	return found
}

func callsIn(t *testing.T, path, funcName, pkg, name string) bool {
	t.Helper()
	found := false
	inspectFunc(t, path, funcName, func(n ast.Node) {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == name {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg {
				found = true
			}
		}
	})
	return found
}

func inspectFunc(t *testing.T, path, funcName string, visit func(ast.Node)) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == funcName {
			ast.Inspect(fn, func(n ast.Node) bool { visit(n); return true })
			return
		}
	}
	t.Fatalf("%s declares no func %s", path, funcName)
}

func TestC2765_004_AReadingThatDropsWithoutAResetIsRefusedWithANamedError(t *testing.T) {
	evolveDir := t.TempDir()
	if err := usageprobe.RecordObservation(evolveDir, weekObservation(98, firstReading, weekResetText, &weekResetsAt)); err != nil {
		t.Fatalf("the first reading must record: %v", err)
	}
	later := firstReading.Add(elapsedMinutes * time.Minute)

	err := usageprobe.RecordObservation(evolveDir, weekObservation(1, later, weekResetText, &weekResetsAt))

	if !errors.Is(err, usageprobe.ErrReadingDropped) {
		t.Fatalf("a 98 -> 1 percent reading %d minutes later with the same reset returned %v; want errors.Is(err, usageprobe.ErrReadingDropped)", elapsedMinutes, err)
	}
	if got := storedWeekPercent(t, evolveDir); got != 98 {
		t.Errorf("the refused reading replaced the stored one: usage-windows.json holds %v percent, want 98", got)
	}
}

func TestC2765_005_AReadingThatDropsAfterAResetIsAccepted(t *testing.T) {
	evolveDir := t.TempDir()
	if err := usageprobe.RecordObservation(evolveDir, weekObservation(98, firstReading, weekResetText, &weekResetsAt)); err != nil {
		t.Fatal(err)
	}
	nextReset := weekResetsAt.Add(7 * 24 * time.Hour)
	afterReset := weekResetsAt.Add(time.Hour)

	err := usageprobe.RecordObservation(evolveDir, weekObservation(1, afterReset, nextWeekReset, &nextReset))

	if err != nil {
		t.Fatalf("a drop to 1 percent under a later reset is a new window and must record: %v", err)
	}
	if got := storedWeekPercent(t, evolveDir); got != 1 {
		t.Errorf("usage-windows.json holds %v percent after the reset, want 1", got)
	}
}

func TestC2765_006_TheDropGuardTurnsOnTheElapsedShareOfTheWindow(t *testing.T) {
	later := firstReading.Add(elapsedMinutes * time.Minute)
	cases := []struct {
		name    string
		first   *float64
		second  float64
		refused bool
	}{
		{"first ever reading of 1 percent has nothing to drop from", nil, 1, false},
		{"a rise is accepted", ptr(98), 99, false},
		{"an equal reading is accepted", ptr(98), 98, false},
		{"a drop inside the elapsed share of a week is accepted", ptr(98), 97.8, false},
		{"a drop beyond the elapsed share of a week is refused", ptr(98), 96, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evolveDir := t.TempDir()
			if tc.first != nil {
				if err := usageprobe.RecordObservation(evolveDir, weekObservation(*tc.first, firstReading, weekResetText, &weekResetsAt)); err != nil {
					t.Fatal(err)
				}
			}
			err := usageprobe.RecordObservation(evolveDir, weekObservation(tc.second, later, weekResetText, &weekResetsAt))
			if refused := errors.Is(err, usageprobe.ErrReadingDropped); refused != tc.refused || (!tc.refused && err != nil) {
				t.Errorf("refused = %v (err %v), want refused = %v", refused, err, tc.refused)
			}
		})
	}
}

func ptr(v float64) *float64 { return &v }

func TestC2765_007_ADropIsJudgedByTheResetTextWhenTheScreenGivesNoDate(t *testing.T) {
	evolveDir := t.TempDir()
	if err := usageprobe.RecordObservation(evolveDir, weekObservation(98, firstReading, weekResetText, nil)); err != nil {
		t.Fatal(err)
	}
	later := firstReading.Add(elapsedMinutes * time.Minute)

	sameText := usageprobe.RecordObservation(evolveDir, weekObservation(1, later, weekResetText, nil))
	newText := usageprobe.RecordObservation(evolveDir, weekObservation(1, later, nextWeekReset, nil))

	if !errors.Is(sameText, usageprobe.ErrReadingDropped) {
		t.Errorf("a drop under the same reset text returned %v; want ErrReadingDropped", sameText)
	}
	if newText != nil {
		t.Errorf("a drop under a different reset text is a new window and must record, got %v", newText)
	}
}

func TestC2765_008_ThePreWaveProbeNamesARefusedReadingAndKeepsTheStoredOne(t *testing.T) {
	evolveDir := t.TempDir()
	var log bytes.Buffer
	panes := []string{claudePane("98"), claudePane("1")}
	reading := 0
	prober := &usageprobe.Prober{
		Families: []string{probedCLI},
		Probe:    func(context.Context, string) (string, error) { return panes[reading], nil },
		Classify: func(string, string) bool { return false },
		Windows: func(_ string, pane string) []quotastate.UsageWindow {
			percent := 98.0
			if pane == panes[1] {
				percent = 1
			}
			return []quotastate.UsageWindow{weekWindow(percent, weekResetText, &weekResetsAt)}
		},
		Record: usageprobe.PaneRecorder(evolveDir),
		Store:  clihealth.NewStore(t.TempDir(), nil),
		Log:    &log,
	}

	prober.Run(context.Background())
	reading = 1
	prober.Run(context.Background())

	if got := storedWeekPercent(t, evolveDir); got != 98 {
		t.Errorf("the 1 percent reading replaced the 98 percent one: usage-windows.json holds %v", got)
	}
	if !strings.Contains(log.String(), "WARN "+probedCLI) {
		t.Errorf("the refusal is not logged as a WARN naming %s:\n%s", probedCLI, log.String())
	}
}

func TestC2765_009_ClaudeHundredAndNinetyNinePercentPanesReadAsHundredAndNinetyNineUsed(t *testing.T) {
	cases := []struct {
		percent       string
		wantUsed      float64
		wantLeft      int
		wantExhausted bool
	}{
		{"100", 100, 0, true},
		{"99", 99, 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.percent, func(t *testing.T) {
			var week *quotastate.UsageWindow
			for _, w := range usageevidence.ReadWindowsNow(probedCLI, claudePane(tc.percent)) {
				if w.Scope == weekScope {
					week = &w
				}
			}
			if week == nil || week.PercentUsed != tc.wantUsed || week.Exhausted != tc.wantExhausted || week.ResetsText != weekResetText {
				t.Errorf("the week window of a %s%% pane = %+v; want %v used, exhausted=%v, reset %q", tc.percent, week, tc.wantUsed, tc.wantExhausted, weekResetText)
			}
			if usage := bridge.UsageWindows(probedCLI, claudePane(tc.percent), firstReading); len(usage) != 2 {
				t.Errorf("bridge.UsageWindows read %d windows from the %s%% pane, want session and week", len(usage), tc.percent)
			}
			line := "used " + tc.percent + "% of your weekly limit · resets Dec 6"
			u, ok := clicontrol.ParseUsage(clicontrol.FormatClaudeUsage, line)
			if !ok || len(u.Windows) != 1 || u.Windows[0].PercentLeft != tc.wantLeft {
				t.Errorf("clicontrol parsed %q as %+v; want %d percent left", line, u.Windows, tc.wantLeft)
			}
		})
	}
}
