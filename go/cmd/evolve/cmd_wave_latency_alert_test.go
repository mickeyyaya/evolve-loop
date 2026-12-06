package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

type alertView struct {
	ID         string   `json:"id"`
	State      string   `json:"state"`
	Count      int      `json:"count"`
	FirstWave  int      `json:"first_wave"`
	LastWave   int      `json:"last_wave"`
	Trend      string   `json:"trend"`
	Reasons    []string `json:"reasons"`
	LiveShare  *float64 `json:"live_share"`
	GateShare  *float64 `json:"gate_share"`
	NextAction string   `json:"next_action"`
}

type alertReport struct {
	Exceeded bool       `json:"exceeded"`
	Item     string     `json:"item"`
	Alert    *alertView `json:"alert"`
}

type latencyReplay struct {
	t        *testing.T
	plane    wavePlane
	harness  *waveHarness
	consumed int
}

func newLatencyReplay(t *testing.T) *latencyReplay {
	t.Helper()
	return &latencyReplay{t: t, plane: newWavePlane(t), harness: newWaveHarness()}
}

func (r *latencyReplay) closeWave(number, live int) {
	r.t.Helper()
	start := checkClock.Add(time.Duration(number) * 3 * time.Hour)
	end := start.Add(2 * time.Hour)
	pid := 1000 + number
	rec := wave.Record{Number: number, RunID: fmt.Sprintf("r%d", number), CycleFloor: number, PID: pid, StartedAt: start, EndedAt: &end}
	if err := r.plane.store().Save(rec); err != nil {
		r.t.Fatal(err)
	}
	sample := fmt.Sprintf(`{"ts":%q,"pid":%d,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"%d","target":"4"}}`+"\n", start.Format(time.RFC3339Nano), pid, live)
	path := filepath.Join(r.plane.evolveDir(), "signals.ndjson")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(sample); err != nil {
		r.t.Fatal(err)
	}
}

func (r *latencyReplay) check() alertReport {
	r.t.Helper()
	rc := r.harness.run("latency", "--check", "--json", "--project-root", r.plane.root)
	var got alertReport
	if err := json.Unmarshal(r.harness.stdout.Bytes(), &got); err != nil || rc != 0 {
		r.t.Fatalf("rc = %d, decode %v:\nstdout %s\nstderr %s", rc, err, r.harness.stdout.String(), r.harness.stderr.String())
	}
	return got
}

func (r *latencyReplay) consumePending() {
	r.t.Helper()
	inbox := filepath.Join(r.plane.evolveDir(), "inbox")
	for _, name := range inboxFiles(r.t, r.plane) {
		dir := filepath.Join(inbox, inboxbatch.ConsumedDirName)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			r.t.Fatal(err)
		}
		r.consumed++
		if err := os.Rename(filepath.Join(inbox, name), filepath.Join(dir, fmt.Sprintf("%03d-%s", r.consumed, name))); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *latencyReplay) itemsFiled() int {
	r.t.Helper()
	return r.consumed + len(inboxFiles(r.t, r.plane))
}

func (r *latencyReplay) onlyPendingItem() map[string]any {
	r.t.Helper()
	names := inboxFiles(r.t, r.plane)
	if len(names) != 1 {
		r.t.Fatalf("pending inbox items = %v, want exactly one", names)
	}
	raw, err := os.ReadFile(filepath.Join(r.plane.evolveDir(), "inbox", names[0]))
	if err != nil {
		r.t.Fatal(err)
	}
	var item map[string]any
	if err := json.Unmarshal(raw, &item); err != nil {
		r.t.Fatal(err)
	}
	return item
}

func liveForReplayWave(number int) int {
	switch {
	case number <= 170:
		return 3
	case number <= 177:
		return 2
	}
	return 1
}

func TestLatencyBreach_AReplayOfWaves159To183GivesOneOpenAlertAndNotAnItemForEachWave(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	alertID := ""

	var last alertReport
	for number := 159; number <= 183; number++ {
		r.closeWave(number, liveForReplayWave(number))
		last = r.check()
		r.consumePending()
		if last.Alert == nil {
			continue
		}
		if alertID == "" {
			alertID = last.Alert.ID
		}
		if last.Alert.ID != alertID {
			t.Fatalf("wave %d: alert id %q, want the one id %q for the whole run", number, last.Alert.ID, alertID)
		}
	}

	if got := r.itemsFiled(); got != 1 {
		t.Errorf("replay filed %d inbox items in all, want 1", got)
	}
	if last.Alert == nil {
		t.Fatalf("report of wave 183 has no alert: %+v", last)
	}
	if strings.Contains(last.Alert.ID, "from-wave") {
		t.Errorf("alert id %q still moves with the first wave of the run", last.Alert.ID)
	}
	if last.Alert.State != "open" || last.Alert.Count != 25 || last.Alert.FirstWave != 159 || last.Alert.LastWave != 183 {
		t.Errorf("alert = %+v, want open, count 25, first wave 159, last wave 183", *last.Alert)
	}
	if got := countExceeded(t, r.plane); got != 1 {
		t.Errorf("replay emitted %d budget signals, want 1 for the open", got)
	}
}

func TestLatencyBreach_TheAlertNamesTheCauseFieldsOfTheBreachAndTheNextAction(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	for number := 1; number <= 3; number++ {
		r.closeWave(number, 2)
	}

	got := r.check()

	a := got.Alert
	if a == nil {
		t.Fatalf("report has no alert: %+v", got)
	}
	if len(a.Reasons) == 0 || !strings.Contains(strings.Join(a.Reasons, ";"), "live lanes") {
		t.Errorf("alert reasons = %v, want the live lane breach named", a.Reasons)
	}
	if a.LiveShare == nil || math.Abs(*a.LiveShare-0.5) > 0.001 || a.GateShare == nil {
		t.Errorf("alert shares = live %v, gate %v, want live 0.5 and a gate share field", a.LiveShare, a.GateShare)
	}
	if !strings.Contains(a.NextAction, "evolve wave latency") || a.Trend == "" {
		t.Errorf("alert next action %q and trend %q, want the verb to run and a trend", a.NextAction, a.Trend)
	}
	item := r.onlyPendingItem()
	summary, _ := item["summary"].(string)
	fix, _ := item["fix"].(string)
	for _, reason := range a.Reasons {
		if !strings.Contains(summary, reason) {
			t.Errorf("item summary lacks the reason %q:\n%s", reason, summary)
		}
	}
	if !strings.Contains(fix, a.NextAction) {
		t.Errorf("item fix %q lacks the alert next action %q", fix, a.NextAction)
	}
}

func TestLatencyBreach_ANewBreachInAnOpenAlertFilesNoItemAndARerunChangesNothing(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	r.closeWave(1, 2)
	r.closeWave(2, 2)
	opened := r.check()
	r.consumePending()
	if opened.Alert == nil || r.itemsFiled() != 1 {
		t.Fatalf("setup: alert %+v, items %d, want an open alert with one item", opened.Alert, r.itemsFiled())
	}

	r.closeWave(3, 2)
	grown := r.check()
	rerun := r.check()

	if got := r.itemsFiled(); got != 1 {
		t.Errorf("a breach in an open alert left %d items in all, want 1", got)
	}
	if grown.Alert == nil || grown.Alert.ID != opened.Alert.ID || grown.Alert.State != "open" || grown.Alert.Count != 3 || grown.Alert.LastWave != 3 {
		t.Errorf("alert after wave 3 = %+v, want the same id, open, count 3, last wave 3", grown.Alert)
	}
	if rerun.Alert == nil || rerun.Alert.Count != 3 {
		t.Errorf("alert after a rerun = %+v, want count still 3", rerun.Alert)
	}
	if got := countExceeded(t, r.plane); got != 1 {
		t.Errorf("signals = %d in all, want 1", got)
	}
}

func TestLatencyBreach_ARecoveryClosesTheAlertAndALaterRunOfBreachesOpensANewOne(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	r.closeWave(1, 2)
	r.closeWave(2, 2)
	first := r.check()
	r.consumePending()
	if first.Alert == nil || r.itemsFiled() != 1 {
		t.Fatalf("setup: alert %+v, items %d, want an open alert with one item", first.Alert, r.itemsFiled())
	}

	r.closeWave(3, 4)
	recovered := r.check()
	r.closeWave(4, 2)
	oneBreach := r.check()
	r.closeWave(5, 2)
	reopened := r.check()

	if recovered.Alert == nil || recovered.Alert.State != "closed" {
		t.Errorf("alert after an ok wave = %+v, want state closed", recovered.Alert)
	}
	if oneBreach.Alert != nil && oneBreach.Alert.State == "open" {
		t.Errorf("one breach after recovery opened an alert: %+v", oneBreach.Alert)
	}
	if reopened.Alert == nil || reopened.Alert.State != "open" || reopened.Alert.FirstWave != 4 || reopened.Alert.Count != 2 {
		t.Errorf("alert after waves 4 and 5 = %+v, want a new open alert from wave 4 with count 2", reopened.Alert)
	}
	if got := r.itemsFiled(); got != 2 {
		t.Errorf("items filed = %d in all, want 2, one for each alert", got)
	}
}

func TestLoadLatencyAlert_RefusesAnUnreadableOrMalformedAlertFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, latencyAlertFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, err := loadLatencyAlert(dir); err == nil || a != nil {
		t.Errorf("malformed file: alert %+v, err %v, want an error and no alert", a, err)
	}
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, latencyAlertFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if a, err := loadLatencyAlert(other); err == nil || a != nil {
		t.Errorf("directory in place of the file: alert %+v, err %v, want an error and no alert", a, err)
	}
}

func TestLatencyBreach_AMalformedAlertFileStopsTheCheckWithAnIOExit(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	r.closeWave(1, 2)
	r.plane.write(".evolve/"+latencyAlertFile, "{not json")

	rc := r.harness.run("latency", "--check", "--json", "--project-root", r.plane.root)

	if rc != exitIO {
		t.Errorf("rc = %d, want %d for a malformed alert file", rc, exitIO)
	}
	if got := r.itemsFiled(); got != 0 {
		t.Errorf("items filed = %d, want 0", got)
	}
}

func TestLatencyBreach_AnAlertThatCannotBeSavedStopsTheCheckWithAnIOExit(t *testing.T) {
	t.Parallel()
	r := newLatencyReplay(t)
	r.closeWave(1, 4)
	r.plane.write(".evolve/"+latencyAlertFile, `{"id":"latency-wave-alert-1","state":"open","seq":1}`)
	dir := r.plane.evolveDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	rc := r.harness.run("latency", "--check", "--json", "--project-root", r.plane.root)

	if rc != exitIO {
		t.Errorf("rc = %d, want %d when the alert file cannot be written", rc, exitIO)
	}
}
