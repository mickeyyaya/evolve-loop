package usageprobe

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/clihealth"
	"github.com/mickeyyaya/evolve-loop/go/internal/quotastate"
)

const WindowsFile = "usage-windows.json"

var ErrReadingDropped = errors.New("ErrReadingDropped: usage dropped without reset")

type Observation struct {
	CLI             string                   `json:"cli"`
	ObservedAt      time.Time                `json:"observed_at"`
	Windows         []quotastate.UsageWindow `json:"windows"`
	RawPane         string                   `json:"raw_pane,omitempty"`
	RegexWallFamily string                   `json:"regex_wall_family,omitempty"`
	Error           string                   `json:"error,omitempty"`
}

func WindowsPath(evolveDir string) string { return filepath.Join(evolveDir, WindowsFile) }

func PaneRecorder(evolveDir string) func(cli string, windows []quotastate.UsageWindow, rawPane string) error {
	return func(cli string, windows []quotastate.UsageWindow, rawPane string) error {
		return RecordObservation(evolveDir, Observation{
			CLI:        cli,
			ObservedAt: time.Now().UTC(),
			Windows:    windows,
			RawPane:    rawPane,
		})
	}
}

func RecordObservation(evolveDir string, obs Observation) error {
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		return fmt.Errorf("usage windows: %w", err)
	}
	path := WindowsPath(evolveDir)
	return flock.WithPathLock(path, func() error {
		all, err := LoadObservations(evolveDir)
		if err != nil {
			return err
		}
		if prev, ok := all[obs.CLI]; ok {
			if err := rejectDrop(prev, obs); err != nil {
				return err
			}
		}
		all[obs.CLI] = obs
		if err := atomicwrite.JSON(path, all); err != nil {
			return err
		}
		return appendHistory(evolveDir, obs)
	})
}

func rejectDrop(prev, next Observation) error {
	elapsed := next.ObservedAt.Sub(prev.ObservedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	for _, cur := range next.Windows {
		prevWin, ok := findWindow(prev.Windows, cur.Scope, cur.Kind)
		if !ok || !sameReset(prevWin, cur) {
			continue
		}
		windowLen, ok := windowDuration(cur.Kind)
		if !ok {
			continue
		}
		drop := prevWin.PercentUsed - cur.PercentUsed
		allowed := (elapsed.Seconds() / windowLen.Seconds()) * 100
		if drop > allowed {
			return fmt.Errorf("%w: %s %s dropped from %g%% to %g%% in %s",
				ErrReadingDropped, cur.Scope, cur.Kind, prevWin.PercentUsed, cur.PercentUsed, elapsed.Round(time.Second))
		}
	}
	return nil
}

func findWindow(windows []quotastate.UsageWindow, scope, kind string) (quotastate.UsageWindow, bool) {
	for _, w := range windows {
		if w.Scope == scope && w.Kind == kind {
			return w, true
		}
	}
	return quotastate.UsageWindow{}, false
}

func sameReset(a, b quotastate.UsageWindow) bool {
	if a.ResetsAt != nil && b.ResetsAt != nil {
		return a.ResetsAt.Equal(*b.ResetsAt)
	}
	if a.ResetsAt == nil && b.ResetsAt == nil {
		return a.ResetsText == b.ResetsText
	}
	return false
}

func windowDuration(kind string) (time.Duration, bool) {
	switch kind {
	case quotastate.KindWeek:
		return 7 * 24 * time.Hour, true
	case quotastate.KindSession, quotastate.KindFiveHour:
		return 5 * time.Hour, true
	default:
		return 0, false
	}
}

func LoadObservations(evolveDir string) (map[string]Observation, error) {
	data, err := os.ReadFile(WindowsPath(evolveDir))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]Observation{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("usage windows: %w", err)
	}
	var all map[string]Observation
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("usage windows: %s: %w", WindowsPath(evolveDir), err)
	}
	if all == nil {
		all = map[string]Observation{}
	}
	return all, nil
}

type familyWall struct {
	family   string
	model    string
	reset    time.Time
	evidence []string
}

type reading struct {
	pane      string
	windows   []quotastate.UsageWindow
	regexWall bool
}

func (p *Prober) read(family, pane string) reading {
	if windows := p.windowsOf(family, pane); len(windows) > 0 {
		return reading{pane: pane, windows: windows}
	}
	return reading{pane: pane, regexWall: p.Classify != nil && p.Classify(family, pane)}
}

func (p *Prober) act(family string, r reading) {
	switch {
	case len(r.windows) > 0:
		p.clearAuth(family)
		p.judgeWindows(family, r.windows)
	case r.regexWall:
		p.benchFamily(family, r.pane)
	}
}

func (p *Prober) clearAuth(family string) {
	cleared, err := p.Store.ClearAuthBench(family, clihealth.SourceUsageProbe, p.Signals)
	if err != nil {
		fmt.Fprintf(p.Log, "[usage-probe] WARN %s: its usage screen was read, but its auth bench was not cleared: %v\n", family, err)
	}
	for _, e := range cleared {
		fmt.Fprintf(p.Log, "[usage-probe] %s: its usage screen was read: the %s bench %s is cleared\n", family, e.Reason, e.Key())
	}
}

func (p *Prober) benchFamily(family, pane string) {
	entry, err := p.Store.BenchWall(family, benchReason, pane)
	if err != nil {
		fmt.Fprintf(p.Log, "[usage-probe] WARN bench %s failed: %v\n", family, err)
		return
	}
	fmt.Fprintf(p.Log, "[usage-probe] %s capped — benched until %s (strikes=%d)\n",
		family, entry.BenchedUntil.Format(time.RFC3339), entry.Strikes)
}

func (p *Prober) windowsOf(family, pane string) []quotastate.UsageWindow {
	if p.Windows == nil {
		return nil
	}
	return p.Windows(family, pane)
}

func (p *Prober) record(probed string, r reading) {
	if p.Record == nil || len(r.windows) == 0 {
		return
	}
	if err := p.Record(probed, r.windows, r.pane); err != nil {
		fmt.Fprintf(p.Log, "[usage-probe] WARN %s: recording its usage windows failed: %v\n", probed, err)
	}
}

func (p *Prober) judgeWindows(probed string, windows []quotastate.UsageWindow) {
	var walls []familyWall
	for _, w := range windows {
		switch {
		case !w.Exhausted:
		case w.Family == "":
			fmt.Fprintf(p.Log, "[usage-probe] WARN %s: the %s window is exhausted but its manifest maps it to no routing family, so nothing is benched: %s\n", probed, w.Scope, w.Evidence())
		case !w.ExhaustsFamily() && w.Unmapped:
			fmt.Fprintf(p.Log, "[usage-probe] WARN %s: the %s model's window is exhausted (%s) but the manifest model_match maps %q to no model, so nothing is benched\n", probed, w.Model, w.Evidence(), w.Model)
		case !w.ExhaustsFamily():
			fmt.Fprintf(p.Log, "[usage-probe] WARN %s: the %s model's window is exhausted (%s); the %s family is not benched, only that model\n", probed, w.Model, w.Evidence(), w.Family)
			walls = withWall(walls, w)
		default:
			walls = withWall(walls, w)
		}
	}
	for _, wall := range walls {
		p.benchWall(probed, wall)
	}
}

func withWall(walls []familyWall, w quotastate.UsageWindow) []familyWall {
	i := len(walls)
	for j, wall := range walls {
		if wall.family == w.Family && wall.model == w.Model {
			i = j
		}
	}
	if i == len(walls) {
		walls = append(walls, familyWall{family: w.Family, model: w.Model})
	}
	if w.ResetsAt != nil && w.ResetsAt.After(walls[i].reset) {
		walls[i].reset = *w.ResetsAt
	}
	walls[i].evidence = append(walls[i].evidence, w.Evidence())
	return walls
}

func (p *Prober) benchWall(probed string, wall familyWall) {
	evidence := strings.Join(wall.evidence, "; ")
	w := clihealth.Wall{Pattern: benchReason, Evidence: evidence, Reset: wall.reset}
	target := wall.family
	bench := func() (clihealth.Entry, error) { return p.Store.BenchWallUntil(wall.family, w) }
	if wall.model != "" {
		target = wall.family + "/" + wall.model
		bench = func() (clihealth.Entry, error) { return p.Store.BenchModelUntil(wall.family, wall.model, w) }
	}
	entry, err := bench()
	if err != nil {
		fmt.Fprintf(p.Log, "[usage-probe] WARN bench %s failed: %v\n", target, err)
		return
	}
	fmt.Fprintf(p.Log, "[usage-probe] %s: benched %s until %s (strikes=%d): %s\n",
		probed, target, entry.BenchedUntil.Format(time.RFC3339), entry.Strikes, evidence)
}
