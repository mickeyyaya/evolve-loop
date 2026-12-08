package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

var checkClock = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

type checkWave struct {
	live int
	open bool
}

func checkPlane(t *testing.T, waves ...checkWave) wavePlane {
	t.Helper()
	p := newWavePlane(t)
	var stream strings.Builder
	for i, w := range waves {
		n := i + 1
		start := checkClock.Add(time.Duration(i) * 3 * time.Hour)
		rec := wave.Record{Number: n, RunID: fmt.Sprintf("r%d", n), CycleFloor: i, PID: 100 + n, StartedAt: start}
		if !w.open {
			end := start.Add(2 * time.Hour)
			rec.EndedAt = &end
		}
		if err := p.store().Save(rec); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&stream, `{"ts":%q,"pid":%d,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"%d","target":"4"}}`+"\n", start.Format(time.RFC3339Nano), 100+n, w.live)
	}
	p.write(".evolve/signals.ndjson", stream.String()+"not json\n")
	p.write(".evolve/runs/cycle-2/signals.ndjson",
		fmt.Sprintf(`{"ts":%q,"kind":"phase.dispatched","phase":"build"}`+"\n", checkClock.Add(3*time.Hour).Format(time.RFC3339Nano))+
			fmt.Sprintf(`{"ts":%q,"kind":"phase.outcome","phase":"build","fields":{"verdict":"PASS"}}`+"\n", checkClock.Add(3*time.Hour+10*time.Minute).Format(time.RFC3339Nano)))
	return p
}

func decodeCheck(t *testing.T, h *waveHarness, rc int) waveLatencyCheck {
	t.Helper()
	var got waveLatencyCheck
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\nstdout %s\nstderr %s", rc, err, h.stdout.String(), h.stderr.String())
	}
	return got
}

func countExceeded(t *testing.T, p wavePlane) int {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.evolveDir(), signalcenter.StreamFileName))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(raw), string(signalcenter.CodeLatencyBudgetExceeded))
}

func inboxFiles(t *testing.T, p wavePlane) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(p.evolveDir(), "inbox"))
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestWaveLatencyCheck_TwoBreachesInARowFileOneItemAndEmitOneSignalAcrossReruns(t *testing.T) {
	t.Parallel()
	p := checkPlane(t, checkWave{live: 4}, checkWave{live: 4}, checkWave{live: 2})
	h := newWaveHarness()

	rc := h.run("latency", "--check", "--project-root", p.root)

	if rc != 0 {
		t.Fatalf("rc = %d, want 0 for a soft gate; stderr %s", rc, h.stderr.String())
	}
	text := h.stdout.String()
	for _, want := range []string{"wave 1: ok", "wave 2: breach", "gate share", "lock wait", "wave 3: breach", "live lanes", "LATENCY_BUDGET_EXCEEDED", "latency-wave-breach-from-wave-2", "warning: 1 malformed orchestration line(s) were skipped"} {
		if !strings.Contains(text, want) {
			t.Errorf("text report lacks %q:\n%s", want, text)
		}
	}
	if got := inboxFiles(t, p); len(got) != 1 || !strings.HasSuffix(got[0], "latency-wave-breach-from-wave-2.json") {
		t.Errorf("inbox = %v, want the one item of the run from wave 2", got)
	}
	if got := countExceeded(t, p); got != 1 {
		t.Errorf("signals = %d, want 1", got)
	}

	rc = h.run("latency", "--check", "--json", "--project-root", p.root)

	report := decodeCheck(t, h, rc)
	if !report.Exceeded || report.Item != "latency-wave-breach-from-wave-2" || len(report.Waves) != 3 {
		t.Errorf("report = %+v, want exceeded with the item of wave 2", report)
	}
	if got := inboxFiles(t, p); len(got) != 1 {
		t.Errorf("a rerun filed %v, want still one item", got)
	}
	if got := countExceeded(t, p); got != 1 {
		t.Errorf("a rerun emitted %d signals in all, want 1", got)
	}
}

func TestWaveLatencyCheck_AnOpenWaveIsLeftOutAndRaisesNoAlarm(t *testing.T) {
	t.Parallel()
	p := checkPlane(t, checkWave{live: 2}, checkWave{live: 2, open: true})
	h := newWaveHarness()

	rc := h.run("latency", "--check", "--json", "--project-root", p.root)

	report := decodeCheck(t, h, rc)
	if report.Exceeded || report.Waves[1].Status != "left_out" || report.Item != "" {
		t.Errorf("report = %+v, want wave 2 left out and no alarm", report)
	}
	if got := inboxFiles(t, p); len(got) != 0 {
		t.Errorf("inbox = %v, want none", got)
	}
}

func TestWaveLatencyCheck_ReadsAPlaneWithNoRunDirsAndNoStream(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	end := checkClock.Add(time.Hour)
	if err := p.store().Save(wave.Record{Number: 1, RunID: "r1", StartedAt: checkClock, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	h := newWaveHarness()

	rc := h.run("latency", "--check", "--json", "--project-root", p.root)

	report := decodeCheck(t, h, rc)
	if report.Exceeded || len(report.Waves) != 1 || report.Waves[0].Status != "left_out" {
		t.Errorf("report = %+v, want one wave left out for want of data", report)
	}
}

func TestWaveLatencyCheck_ReportsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	cases := map[string]func(p wavePlane){
		"wave records": func(p wavePlane) { p.write(".evolve/waves/wave-9.json", "{not json") },
		"run dirs":     func(p wavePlane) { p.write(".evolve/runs", "a file where the run dirs belong") },
		"signal stream": func(p wavePlane) {
			_ = os.Remove(filepath.Join(p.evolveDir(), "signals.ndjson"))
			_ = os.Mkdir(filepath.Join(p.evolveDir(), "signals.ndjson"), 0o755)
		},
		"inbox": func(p wavePlane) { p.write(".evolve/inbox", "a file where the inbox belongs") },
	}
	for name, spoil := range cases {
		p := checkPlane(t, checkWave{live: 2}, checkWave{live: 2})
		if name == "run dirs" {
			_ = os.RemoveAll(filepath.Join(p.evolveDir(), "runs"))
		}
		spoil(p)
		h := newWaveHarness()

		rc := h.run("latency", "--check", "--project-root", p.root)

		if rc != exitIO || !strings.Contains(h.stderr.String(), wavePrefix) {
			t.Errorf("%s: rc = %d stderr %q, want exitIO with the wave prefix", name, rc, h.stderr.String())
		}
	}
}

func TestWaveLatencyCheck_ReportsLockWaitAndItsGateClassShareAsDistinctFigures(t *testing.T) {
	t.Parallel()
	report := waveLatencyCheck{Waves: []lanetime.Verdict{{Wave: 7, Status: "ok", LiveShare: 0.9, GateShare: 0.1, LockWaitShare: 0.5, LockWaitGateShare: 0.2}}}

	var text bytes.Buffer
	writeWaveLatencyCheckText(&text, report)
	if want := "lock wait 50.0% (gate class 20.0%)"; !strings.Contains(text.String(), want) {
		t.Errorf("text = %q, want it to contain %q", text.String(), want)
	}

	var js, errOut bytes.Buffer
	if rc := writeWaveJSON(report, &js, &errOut); rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, errOut.String())
	}
	var got struct {
		Waves []map[string]any `json:"waves"`
	}
	if err := json.Unmarshal(js.Bytes(), &got); err != nil || len(got.Waves) != 1 {
		t.Fatalf("json = %s, err = %v", js.String(), err)
	}
	if got.Waves[0]["lock_wait_share"] != 0.5 || got.Waves[0]["lock_wait_gate_share"] != 0.2 {
		t.Errorf("json shares = %v, want lock_wait_share 0.5 and lock_wait_gate_share 0.2", got.Waves[0])
	}
}

func TestWaveLatencyCheck_BreachItemDeclaresFixSurface(t *testing.T) {
	t.Parallel()
	p := checkPlane(t, checkWave{live: 4}, checkWave{live: 4}, checkWave{live: 2})
	h := newWaveHarness()

	if rc := h.run("latency", "--check", "--project-root", p.root); rc != 0 {
		t.Fatalf("rc = %d, stderr %s", rc, h.stderr.String())
	}
	scan, err := inboxbatch.ScanDir(filepath.Join(p.evolveDir(), "inbox"))
	if err != nil || len(scan.Warnings) > 0 || len(scan.Items) != 1 {
		t.Fatalf("scan = %+v, err = %v", scan, err)
	}
	it := scan.Items[0]
	if !it.HasDeclaredSurface() {
		t.Errorf("HasDeclaredSurface() = false (files=%v)", it.Files)
	}
	want := []string{"go/internal/lanetime/check.go", "go/cmd/evolve/cmd_wave_latency_check.go"}
	if !slices.Equal(it.Files, want) {
		t.Errorf("files = %v, want %v", it.Files, want)
	}
}

func TestWaveLatencyCheck_TheItemSummaryNamesAMainRedParkAsAnExemption(t *testing.T) {
	t.Parallel()
	p := checkPlane(t, checkWave{live: 4}, checkWave{live: 4}, checkWave{live: 2})
	h := newWaveHarness()

	rc := h.run("latency", "--check", "--project-root", p.root)

	files := inboxFiles(t, p)
	if rc != 0 || len(files) != 1 {
		t.Fatalf("rc %d, inbox %v", rc, files)
	}
	body, err := os.ReadFile(filepath.Join(p.evolveDir(), "inbox", files[0]))
	if err != nil || !strings.Contains(string(body), "a red main") {
		t.Errorf("err %v, item %s, want the summary to name a red main as an exemption", err, body)
	}
}
