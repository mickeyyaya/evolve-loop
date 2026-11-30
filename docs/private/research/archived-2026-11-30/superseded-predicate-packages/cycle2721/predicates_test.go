//go:build acs

package cycle2721

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	waveStart = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	bounds    = lanetime.Bounds{MinLiveShare: 0.8, MaxGateShare: 0.25}
)

type shape struct {
	buildMinutes      int
	buildModelMinutes int
	shipMinutes       int
	shipLockWait      time.Duration
}

func cycleOf(s shape) lanetime.Cycle {
	buildEnd := waveStart.Add(time.Duration(s.buildMinutes) * time.Minute)
	shipEnd := buildEnd.Add(time.Duration(s.shipMinutes) * time.Minute)
	c := lanetime.Cycle{
		ID: 1,
		Spans: []lanetime.Span{
			{Phase: "build", Start: waveStart, End: buildEnd, Verdict: "PASS"},
			{Phase: "ship", Start: buildEnd, End: shipEnd, Verdict: "PASS"},
		},
		Calls: []lanetime.Call{{Phase: "build", Start: waveStart, End: waveStart.Add(time.Duration(s.buildModelMinutes) * time.Minute)}},
	}
	if s.shipLockWait > 0 {
		c.LockWaits = []lanetime.LockWait{{At: buildEnd.Add(time.Minute), Wait: s.shipLockWait}}
	}
	return c
}

func checkShape(s shape) lanetime.Verdict {
	return lanetime.Check(lanetime.WaveInput{
		Number: 1, PID: 7, Start: waveStart, End: waveStart.Add(12 * time.Hour),
		Samples: []lanetime.Sample{{At: waveStart, Live: 4, Target: 4, PID: 7}},
		Cycles:  []lanetime.Cycle{cycleOf(s)},
	}, bounds)
}

func TestC2721_001_ShipTimeWithNoModelCallIsNotCountedAsHostGateTime(t *testing.T) {
	got := checkShape(shape{buildMinutes: 60, buildModelMinutes: 60, shipMinutes: 40})
	if got.Status != lanetime.StatusOK || got.GateShare != 0 {
		t.Errorf("pure-model build and 40 minute ship: status %q gate_share %v, want ok at 0", got.Status, got.GateShare)
	}
}

func TestC2721_002_BuildHostGatesStillBreachBesideAShipSpan(t *testing.T) {
	got := checkShape(shape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20})
	want := 70.0 / 120.0
	if got.Status != lanetime.StatusBreach || math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("70 build host minutes and 20 ship minutes: status %q gate_share %v, want a breach at %v", got.Status, got.GateShare, want)
	}
}

func TestC2721_003_ALockWaitInsideShipDoesNotDiscountTheBuildHostGates(t *testing.T) {
	got := checkShape(shape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 30, shipLockWait: 20 * time.Minute})
	want := 70.0 / 130.0
	if math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("ship lock wait of 20 minutes: gate_share %v, want %v", got.GateShare, want)
	}
}

func latencyPlane(t *testing.T, s shape) string {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	end := waveStart.Add(12 * time.Hour)
	rec := wave.Record{Number: 1, RunID: "r1", CycleFloor: 0, PID: 7, StartedAt: waveStart, EndedAt: &end}
	if err := wave.NewStore(evolveDir).Save(rec); err != nil {
		t.Fatal(err)
	}
	stamp := func(d time.Duration) string { return waveStart.Add(d).Format(time.RFC3339Nano) }
	buildEnd := time.Duration(s.buildMinutes) * time.Minute
	shipEnd := buildEnd + time.Duration(s.shipMinutes)*time.Minute
	runDir := filepath.Join(evolveDir, "runs", "cycle-1")
	fixtures := []struct{ path, body string }{
		{
			filepath.Join(runDir, "signals.ndjson"),
			fmt.Sprintf(`{"ts":%q,"kind":"phase.dispatched","phase":"build"}`+"\n", stamp(0)) +
				fmt.Sprintf(`{"ts":%q,"kind":"phase.outcome","phase":"build","fields":{"verdict":"PASS"}}`+"\n", stamp(buildEnd)) +
				fmt.Sprintf(`{"ts":%q,"kind":"phase.dispatched","phase":"ship"}`+"\n", stamp(buildEnd)) +
				fmt.Sprintf(`{"ts":%q,"kind":"phase.outcome","phase":"ship","fields":{"verdict":"PASS"}}`+"\n", stamp(shipEnd)),
		},
		{
			filepath.Join(runDir, "llm-calls.ndjson"),
			fmt.Sprintf(`{"phase":"build","cli":"claude","started_at":%q,"ended_at":%q}`+"\n", stamp(0), stamp(time.Duration(s.buildModelMinutes)*time.Minute)),
		},
		{
			filepath.Join(evolveDir, "signals.ndjson"),
			fmt.Sprintf(`{"ts":%q,"pid":7,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"4","target":"4"}}`+"\n", stamp(0)),
		},
	}
	for _, f := range fixtures {
		if err := os.MkdirAll(filepath.Dir(f.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f.path, []byte(f.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type checkReport struct {
	Waves []struct {
		Status    string  `json:"status"`
		GateShare float64 `json:"gate_share"`
	} `json:"waves"`
}

func cliCheck(t *testing.T, s shape) (status string, gateShare float64) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve-under-test")
	build := sysexec.Command(context.Background(), "go", "build", "-o", bin, ".")
	build.Dir = filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
	if out, berr := build.CombinedOutput(); berr != nil {
		t.Fatalf("go build: %v\n%s", berr, out)
	}
	out, stderr, code, err := acsassert.SubprocessOutput(bin, "wave", "latency", "--check", "--json", "--project-root", latencyPlane(t, s))
	if err != nil || code != 0 {
		t.Fatalf("wave latency --check exit=%d: %v\n%s", code, err, stderr)
	}
	var report checkReport
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Waves) != 1 {
		t.Fatalf("wave latency --check --json: %v\n%s", err, out)
	}
	return report.Waves[0].Status, report.Waves[0].GateShare
}

func TestC2721_004_TheWaveLatencyCheckVerbReportsAShipWaitWaveOk(t *testing.T) {
	status, share := cliCheck(t, shape{buildMinutes: 60, buildModelMinutes: 60, shipMinutes: 40})
	if status != "ok" || share != 0 {
		t.Errorf("evolve wave latency --check: status %q gate_share %v, want ok at 0", status, share)
	}
}

func TestC2721_005_TheWaveLatencyCheckVerbStillBreachesOnBuildHostGates(t *testing.T) {
	status, share := cliCheck(t, shape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20})
	if status != "breach" || math.Abs(share-70.0/120.0) > 1e-9 {
		t.Errorf("evolve wave latency --check: status %q gate_share %v, want a breach at %v", status, share, 70.0/120.0)
	}
}
