package usageprobe

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/clihealth"
	"github.com/mickeyyaya/evolve-loop/go/internal/quotastate"
)

var probeNow = time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)

func resetIn(d time.Duration) *time.Time {
	t := probeNow.Add(d)
	return &t
}

func agyWindows(claudeFiveHourUsed float64) []quotastate.UsageWindow {
	return []quotastate.UsageWindow{
		{Scope: "GEMINI MODELS", Kind: quotastate.KindWeek, PercentUsed: 8.3, ResetsText: "140h 56m", ResetsAt: resetIn(140 * time.Hour), Family: "agy"},
		{Scope: "CLAUDE AND GPT MODELS", Kind: quotastate.KindWeek, PercentUsed: 27.32, ResetsText: "163h 40m", ResetsAt: resetIn(163 * time.Hour), Family: "agy-claude"},
		{Scope: "CLAUDE AND GPT MODELS", Kind: quotastate.KindFiveHour, PercentUsed: claudeFiveHourUsed, ResetsText: "2h 15m", ResetsAt: resetIn(2*time.Hour + 15*time.Minute), Family: "agy-claude", Exhausted: claudeFiveHourUsed >= 99.5},
	}
}

func claudeWindows(sessionUsed, fableUsed float64) []quotastate.UsageWindow {
	return []quotastate.UsageWindow{
		{Scope: "session", Kind: quotastate.KindSession, PercentUsed: sessionUsed, ResetsText: "12:40am (Asia/Taipei)", ResetsAt: resetIn(4 * time.Hour), Family: "claude", Exhausted: sessionUsed >= 100},
		{Scope: "all models", Kind: quotastate.KindWeek, PercentUsed: 64, ResetsText: "Oct 11 at 9pm (Asia/Taipei)", ResetsAt: resetIn(100 * time.Hour), Family: "claude"},
		{Scope: "Fable", Kind: quotastate.KindWeek, PercentUsed: fableUsed, ResetsText: "Oct 11 at 9pm (Asia/Taipei)", ResetsAt: resetIn(100 * time.Hour), Family: "claude", Model: "Fable", Exhausted: fableUsed >= 100},
	}
}

type windowHarness struct {
	prober     *Prober
	store      *clihealth.Store
	log        *bytes.Buffer
	classified *atomic.Int32
	recorded   map[string][]quotastate.UsageWindow
}

func newWindowHarness(t *testing.T, family string, windows []quotastate.UsageWindow) *windowHarness {
	t.Helper()
	h := &windowHarness{log: &bytes.Buffer{}, classified: &atomic.Int32{}, recorded: map[string][]quotastate.UsageWindow{}}
	h.store = clihealth.NewStore(t.TempDir(), func() time.Time { return probeNow })
	h.prober = &Prober{
		Families: []string{family},
		Probe:    func(context.Context, string) (string, error) { return "the /usage screen", nil },
		Classify: func(string, string) bool { h.classified.Add(1); return true },
		Windows:  func(string, string) []quotastate.UsageWindow { return windows },
		Record: func(cli string, w []quotastate.UsageWindow, _ string) error {
			h.recorded[cli] = w
			return nil
		},
		Store: h.store,
		Log:   h.log,
	}
	return h
}

func TestProber_ADrainedAgyGroupBenchesItsOwnFamilyUntilItsReset(t *testing.T) {
	h := newWindowHarness(t, "agy", agyWindows(100))

	h.prober.Run(context.Background())

	active := h.store.Active()
	bench, ok := active["agy-claude"]
	if !ok {
		t.Fatalf("the drained Claude group did not bench agy-claude: %v\n%s", active, h.log)
	}
	if _, geminiBenched := active["agy"]; geminiBenched {
		t.Errorf("the Gemini group has quota, yet agy was benched: %+v", active["agy"])
	}
	if lo, hi := probeNow.Add(2*time.Hour+15*time.Minute), probeNow.Add(2*time.Hour+30*time.Minute); !bench.BenchedUntil.After(lo) || bench.BenchedUntil.After(hi) {
		t.Errorf("benched until %v; want the drained window's 2h15m reset", bench.BenchedUntil)
	}
	if !strings.Contains(bench.Evidence, "CLAUDE AND GPT MODELS") || bench.Reason != benchReason {
		t.Errorf("bench = %+v", bench)
	}
	if len(h.recorded["agy"]) != 3 {
		t.Errorf("recorded = %v; every parsed window is recorded under the probed CLI", h.recorded)
	}
}

func TestProber_AnExhaustedClaudeSessionBenchesClaudeUntilItsReset(t *testing.T) {
	h := newWindowHarness(t, "claude", claudeWindows(100, 0))

	h.prober.Run(context.Background())

	bench, ok := h.store.Active()["claude"]
	if !ok || !bench.BenchedUntil.After(probeNow.Add(4*time.Hour)) || bench.BenchedUntil.After(probeNow.Add(4*time.Hour+10*time.Minute)) {
		t.Fatalf("bench = %+v (present=%v); want claude benched until the session's reset", bench, ok)
	}
}

func TestProber_AnExhaustedPerModelWindowIsAWarningAndARecordedFactNotABench(t *testing.T) {
	h := newWindowHarness(t, "claude", claudeWindows(7, 100))

	h.prober.Run(context.Background())

	if len(h.store.Active()) != 0 {
		t.Fatalf("benches = %v; benches are per family, so one model's drained week benches nothing", h.store.Active())
	}
	for _, want := range []string{"WARN", "claude", "Fable", "not benched"} {
		if !strings.Contains(h.log.String(), want) {
			t.Errorf("the log lacks %q:\n%s", want, h.log)
		}
	}
	fable := h.recorded["claude"][2]
	if fable.Model != "Fable" || !fable.Exhausted {
		t.Errorf("the recorded fact = %+v; want the exhausted Fable window", fable)
	}
}

func TestProber_ParsedWindowsOwnTheVerdictSoTheRegexIsNotConsulted(t *testing.T) {
	h := newWindowHarness(t, "agy", agyWindows(45.36))

	h.prober.Run(context.Background())

	if len(h.store.Active()) != 0 || h.classified.Load() != 0 {
		t.Fatalf("benches=%v classify calls=%d; healthy windows bench nothing and leave the whole-family regex unasked", h.store.Active(), h.classified.Load())
	}
}

func TestProber_ADrainedScopeMappedToNoFamilyIsWarnedNotBenched(t *testing.T) {
	orphan := []quotastate.UsageWindow{{Scope: "OTHER MODELS", Kind: quotastate.KindWeek, PercentUsed: 100, Exhausted: true}}
	h := newWindowHarness(t, "agy", orphan)

	h.prober.Run(context.Background())

	if len(h.store.Active()) != 0 {
		t.Fatalf("a scope no manifest maps to a family benched %v", h.store.Active())
	}
	if !strings.Contains(h.log.String(), "WARN") || !strings.Contains(h.log.String(), "OTHER MODELS") {
		t.Errorf("an unmapped drained scope must be named in a WARN:\n%s", h.log)
	}
}

func TestProber_APaneWithNoWindowsFallsBackToTheRegexClassifier(t *testing.T) {
	h := newWindowHarness(t, "agy", nil)

	h.prober.Run(context.Background())

	if _, ok := h.store.Active()["agy"]; !ok || h.classified.Load() != 1 || len(h.recorded) != 0 {
		t.Fatalf("benches=%v classify calls=%d recorded=%v; an unread pane keeps the regex verdict and records nothing", h.store.Active(), h.classified.Load(), h.recorded)
	}
}

func TestRecordObservation_KeepsTheLatestWindowsPerCLI(t *testing.T) {
	dir := t.TempDir()
	first := Observation{CLI: "claude", ObservedAt: probeNow, Windows: claudeWindows(7, 0)}
	agy := Observation{CLI: "agy", ObservedAt: probeNow, Windows: agyWindows(100)}
	later := Observation{CLI: "claude", ObservedAt: probeNow.Add(time.Hour), Windows: claudeWindows(9, 0)}

	for _, obs := range []Observation{first, agy, later} {
		if err := RecordObservation(dir, obs); err != nil {
			t.Fatal(err)
		}
	}

	all, err := LoadObservations(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || !all["claude"].ObservedAt.Equal(later.ObservedAt) || all["claude"].Windows[0].PercentUsed != 9 || len(all["agy"].Windows) != 3 {
		t.Fatalf("observations = %+v; want the latest per CLI", all)
	}
	if WindowsPath(dir) != filepath.Join(dir, WindowsFile) {
		t.Errorf("WindowsPath(%s) = %s; the record lives at <evolve-dir>/%s", dir, WindowsPath(dir), WindowsFile)
	}
	if empty, err := LoadObservations(t.TempDir()); err != nil || len(empty) != 0 {
		t.Errorf("no file = %v, %v; want none and no error", empty, err)
	}
}

func TestPaneRecorder_StoresRawPaneAndRefusesUnresetDrop(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rec := PaneRecorder(dir)
	pane := "Current week (all models)\n  98% used\n"
	if err := rec("claude", []quotastate.UsageWindow{{Scope: "all models", Kind: quotastate.KindWeek, PercentUsed: 98, ResetsText: "Dec 6"}}, pane); err != nil {
		t.Fatalf("first PaneRecorder call: %v", err)
	}
	all, err := LoadObservations(dir)
	if err != nil {
		t.Fatalf("LoadObservations: %v", err)
	}
	var gotObs Observation = all["claude"]
	if gotObs.RawPane != pane || len(gotObs.Windows) != 1 || gotObs.Windows[0].PercentUsed != 98 {
		t.Fatalf("stored observation = %+v, want RawPane %q and 98%%", gotObs, pane)
	}
	dropErr := rec("claude", []quotastate.UsageWindow{{Scope: "all models", Kind: quotastate.KindWeek, PercentUsed: 1, ResetsText: "Dec 6"}}, "1% pane")
	if !errors.Is(dropErr, ErrReadingDropped) {
		t.Fatalf("PaneRecorder drop err = %v, want ErrReadingDropped", dropErr)
	}
	after, err := LoadObservations(dir)
	if err != nil {
		t.Fatalf("LoadObservations after drop: %v", err)
	}
	if after["claude"].RawPane != pane || after["claude"].Windows[0].PercentUsed != 98 {
		t.Errorf("refused drop overwrote stored observation: %+v", after["claude"])
	}
}

func TestRecordObservation_DropGuardEdges(t *testing.T) {
	t.Parallel()
	at := probeNow
	nextAt := at.Add(7 * 24 * time.Hour)
	win := func(scope, kind string, pct float64, resetText string, resetsAt *time.Time) quotastate.UsageWindow {
		return quotastate.UsageWindow{Scope: scope, Kind: kind, PercentUsed: pct, ResetsText: resetText, ResetsAt: resetsAt, Family: "claude"}
	}
	cases := []struct {
		name     string
		prev     []quotastate.UsageWindow
		next     []quotastate.UsageWindow
		elapsed  time.Duration
		wantDrop bool
	}{
		{
			name:     "week drop beyond elapsed share refused",
			prev:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 98, "Dec 6", &at)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 96, "Dec 6", &at)},
			elapsed:  48 * time.Minute,
			wantDrop: true,
		},
		{
			name:     "week drop within elapsed share accepted",
			prev:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 98, "Dec 6", &at)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 97.8, "Dec 6", &at)},
			elapsed:  48 * time.Minute,
			wantDrop: false,
		},
		{
			name:     "week drop after reset timestamp accepted",
			prev:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 98, "Dec 6", &at)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 1, "Dec 13", &nextAt)},
			elapsed:  48 * time.Minute,
			wantDrop: false,
		},
		{
			name:     "session drop beyond 5h elapsed share refused",
			prev:     []quotastate.UsageWindow{win("session", quotastate.KindSession, 50, "8pm", nil)},
			next:     []quotastate.UsageWindow{win("session", quotastate.KindSession, 30, "8pm", nil)},
			elapsed:  30 * time.Minute,
			wantDrop: true,
		},
		{
			name:     "5h drop within 5h elapsed share accepted",
			prev:     []quotastate.UsageWindow{win("5h", quotastate.KindFiveHour, 50, "8pm", nil)},
			next:     []quotastate.UsageWindow{win("5h", quotastate.KindFiveHour, 41, "8pm", nil)},
			elapsed:  30 * time.Minute,
			wantDrop: false,
		},
		{
			name:     "negative elapsed clamps allowed drop to zero",
			prev:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 50, "Dec 6", &at)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 49.9, "Dec 6", &at)},
			elapsed:  -5 * time.Minute,
			wantDrop: true,
		},
		{
			name:     "mixed nil and non-nil reset treated as changed",
			prev:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 98, "Dec 6", &at)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 1, "Dec 6", nil)},
			elapsed:  time.Minute,
			wantDrop: false,
		},
		{
			name:     "unknown window kind skips drop guard",
			prev:     []quotastate.UsageWindow{win("custom", "daily", 98, "tomorrow", nil)},
			next:     []quotastate.UsageWindow{win("custom", "daily", 1, "tomorrow", nil)},
			elapsed:  time.Minute,
			wantDrop: false,
		},
		{
			name:     "new scope has no predecessor to drop from",
			prev:     []quotastate.UsageWindow{win("session", quotastate.KindSession, 98, "8pm", nil)},
			next:     []quotastate.UsageWindow{win("all models", quotastate.KindWeek, 1, "Dec 6", nil)},
			elapsed:  time.Minute,
			wantDrop: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := RecordObservation(dir, Observation{CLI: "claude", ObservedAt: probeNow, Windows: tc.prev}); err != nil {
				t.Fatal(err)
			}
			err := RecordObservation(dir, Observation{CLI: "claude", ObservedAt: probeNow.Add(tc.elapsed), Windows: tc.next})
			if got := errors.Is(err, ErrReadingDropped); got != tc.wantDrop || (!tc.wantDrop && err != nil) {
				t.Errorf("errors.Is(ErrReadingDropped) = %v (err=%v), want %v", got, err, tc.wantDrop)
			}
		})
	}
}
