package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxfile"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

type waveLatencyCheck struct {
	Waves    []lanetime.Verdict `json:"waves"`
	Exceeded bool               `json:"exceeded"`
	Item     string             `json:"item,omitempty"`
	Alert    *latencyAlert      `json:"alert,omitempty"`
	Warnings []string           `json:"warnings,omitempty"`
}

type latencyItem struct {
	ID            string   `json:"id"`
	Weight        float64  `json:"weight"`
	Kind          string   `json:"kind"`
	Priority      string   `json:"priority"`
	PriorityClass string   `json:"priority_class"`
	Origin        string   `json:"origin"`
	Title         string   `json:"title"`
	Summary       string   `json:"summary"`
	Fix           string   `json:"fix"`
	Files         []string `json:"files"`
	Acceptance    []string `json:"acceptance"`
	Source        string   `json:"source"`
}

func tolerateMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func readLatencyInputs(plane wavePlaneDirs) (cycles []lanetime.Cycle, stream lanetime.Stream, warnings []string, err error) {
	cycles, warnings, err = lanetime.ReadCycles(plane.evolveDir, 0, 0)
	if err = tolerateMissing(err); err != nil {
		return
	}
	var bad int
	stream, bad, err = lanetime.ReadStream(filepath.Join(plane.evolveDir, signalcenter.StreamFileName))
	if err = tolerateMissing(err); err != nil {
		return
	}
	if bad > 0 {
		warnings = append(warnings, fmt.Sprintf("%d malformed orchestration line(s) were skipped", bad))
	}
	return
}

func checkWaves(records []wave.Record, cycles []lanetime.Cycle, stream lanetime.Stream, bounds lanetime.Bounds) []lanetime.Verdict {
	verdicts := make([]lanetime.Verdict, 0, len(records))
	for i, rec := range records {
		span := wave.BoundsOf(records, i)
		in := lanetime.WaveInput{Number: rec.Number, PID: rec.PID, Start: rec.StartedAt, Samples: stream.Samples, Marks: stream.Marks}
		if rec.EndedAt != nil {
			in.End = *rec.EndedAt
		}
		for _, c := range cycles {
			if span.Holds(c.ID) {
				in.Cycles = append(in.Cycles, c)
			}
		}
		verdicts = append(verdicts, lanetime.Check(in, bounds))
	}
	return verdicts
}

func breachWaves(run []lanetime.Verdict) []string {
	waves := make([]string, len(run))
	for i, v := range run {
		waves[i] = strconv.Itoa(v.Wave)
	}
	return waves
}

func latencyBreachItem(run []lanetime.Verdict) latencyItem {
	waves := breachWaves(run)
	list := strings.Join(waves, ", ")
	return latencyItem{
		ID:            "latency-wave-breach-from-wave-" + waves[0],
		Weight:        0.7,
		Kind:          "fix",
		Priority:      "high",
		PriorityClass: inboxbatch.ClassPerformance,
		Origin:        inboxbatch.OriginCycle,
		Title:         fmt.Sprintf("Wave latency budget exceeded in waves %s", list),
		Summary:       fmt.Sprintf("evolve wave latency --check found waves %s in breach in a row: %s. A wave with a park (a quota pause or a red main), a loop stop_reason or an operator brake does not count. The bounds are wave_latency.min_live_share and wave_latency.max_gate_share in policy.json.", list, strings.Join(run[len(run)-1].Reasons, "; ")),
		Fix:           latencyNextAction(run),
		Files:         []string{"go/internal/lanetime/check.go", "go/cmd/evolve/cmd_wave_latency_check.go"},
		Acceptance: []string{
			"evolve wave latency --check reports the newest wave ok or left out",
			"The cause has a regression test that fails before the fix and passes after it",
		},
		Source: "wave-latency-check",
	}
}

func fileLatencyBreach(env waveEnv, plane wavePlaneDirs, alertID string, run []lanetime.Verdict, stderr io.Writer) error {
	item := latencyBreachItem(run)
	raw, _ := json.Marshal(item)
	res, err := inboxfile.Mint(filepath.Join(plane.evolveDir, "inbox"), raw, env.now)
	if err != nil || res.Skipped {
		return err
	}
	signals, closeSignals := newRoleSignalCenter("latency", plane.root, plane.evolveDir, stderr)
	defer closeSignals()
	signals.Emit(signalcenter.Event{
		Module: signalcenter.ModuleLatency, Origin: "fileLatencyBreach", Kind: signalcenter.KindLoopWarning,
		Severity: signalcenter.SeverityWarn, Code: signalcenter.CodeLatencyBudgetExceeded, Reason: item.Title,
		Fields: map[string]string{"waves": strings.Join(breachWaves(run), ","), "item": item.ID, "alert": alertID, "reasons": strings.Join(run[len(run)-1].Reasons, "; ")},
	})
	signals.Flush()
	return nil
}

func runWaveLatencyCheck(env waveEnv, plane wavePlaneDirs, asJSON bool, stdout, stderr io.Writer) int {
	records, err := plane.store.Records()
	var cycles []lanetime.Cycle
	var stream lanetime.Stream
	var warnings []string
	if err == nil {
		cycles, stream, warnings, err = readLatencyInputs(plane)
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
		return exitIO
	}
	pol := policy.LoadOrDefaults(filepath.Join(plane.evolveDir, "policy.json"), stderr)
	bounds := lanetime.Bounds{MinLiveShare: pol.WaveLatencyMinLiveShare(), MaxGateShare: pol.WaveLatencyMaxGateShare()}
	report := waveLatencyCheck{Waves: checkWaves(records, cycles, stream, bounds), Warnings: warnings}
	run := lanetime.BreachRun(report.Waves)
	prev, err := loadLatencyAlert(plane.evolveDir)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
		return exitIO
	}
	alert, opened := settleLatencyAlert(prev, run)
	if opened {
		if err = fileLatencyBreach(env, plane, alert.ID, run, stderr); err != nil {
			fmt.Fprintf(stderr, "%sfile the latency item: %v\n", wavePrefix, err)
			return exitIO
		}
	}
	if alert != nil {
		if err = saveLatencyAlert(plane.evolveDir, alert); err != nil {
			fmt.Fprintf(stderr, "%ssave the latency alert: %v\n", wavePrefix, err)
			return exitIO
		}
		report.Alert = alert
		report.Exceeded = alert.State == latencyAlertOpen
		if report.Exceeded {
			report.Item = alert.Item
		}
	}
	if asJSON {
		return writeWaveJSON(report, stdout, stderr)
	}
	writeWaveLatencyCheckText(stdout, report)
	return 0
}

func writeWaveLatencyCheckText(w io.Writer, r waveLatencyCheck) {
	for _, v := range r.Waves {
		fmt.Fprintf(w, "wave %d: %s, live %.1f%%, gate share %.1f%%, lock wait %.1f%% (gate class %.1f%%)", v.Wave, v.Status, v.LiveShare*100, v.GateShare*100, v.LockWaitShare*100, v.LockWaitGateShare*100)
		if len(v.Reasons) > 0 {
			fmt.Fprintf(w, " (%s)", strings.Join(v.Reasons, "; "))
		}
		fmt.Fprintln(w)
	}
	if r.Exceeded {
		fmt.Fprintf(w, "%s: two waves in a row breached; item %s\n", signalcenter.CodeLatencyBudgetExceeded, r.Item)
	}
	if a := r.Alert; a != nil {
		fmt.Fprintf(w, "alert %s: %s, %d waves from wave %d to wave %d, trend %s, owner %s; next: %s\n", a.ID, a.State, a.Count, a.FirstWave, a.LastWave, a.Trend, a.Owner, a.NextAction)
	}
	for _, warning := range r.Warnings {
		fmt.Fprintf(w, "warning: %s\n", warning)
	}
}
