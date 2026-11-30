//go:build acs

package cycle2738

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var waveStart = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

type shape struct {
	buildMinutes      int
	buildModelMinutes int
	shipMinutes       int
	closed            bool
}

type checkedWave struct {
	Status    string  `json:"status"`
	GateShare float64 `json:"gate_share"`
}

func latencyPlane(t *testing.T, s shape) string {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	rec := wave.Record{Number: 1, RunID: "r1", CycleFloor: 0, PID: 7, StartedAt: waveStart}
	if s.closed {
		end := waveStart.Add(12 * time.Hour)
		rec.EndedAt = &end
	}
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

func waveLatencyCheck(t *testing.T, s shape) checkedWave {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve-under-test")
	build := sysexec.Command(context.Background(), "go", "build", "-o", bin, ".")
	build.Dir = filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/evolve: %v\n%s", err, out)
	}
	out, stderr, code, err := acsassert.SubprocessOutput(bin, "wave", "latency", "--check", "--json", "--project-root", latencyPlane(t, s))
	if err != nil || code != 0 {
		t.Fatalf("evolve wave latency --check exit=%d: %v\n%s", code, err, stderr)
	}
	var report struct {
		Waves []checkedWave `json:"waves"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Waves) != 1 {
		t.Fatalf("evolve wave latency --check --json: %v\n%s", err, out)
	}
	return report.Waves[0]
}

func TestC2738_001_TheCheckVerbReportsAWaveWhoseShipWaitDominatesOk(t *testing.T) {
	got := waveLatencyCheck(t, shape{buildMinutes: 60, buildModelMinutes: 60, shipMinutes: 40, closed: true})
	if got.Status != "ok" || got.GateShare != 0 {
		t.Errorf("a pure-model build and a 40 minute ship: status %q gate_share %v, want ok at 0", got.Status, got.GateShare)
	}
}

func TestC2738_002_TheCheckVerbStillBreachesAWaveWhoseBuildHostGatesDominate(t *testing.T) {
	got := waveLatencyCheck(t, shape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20, closed: true})
	want := 70.0 / 120.0
	if got.Status != "breach" || math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("70 build host minutes and a 20 minute ship: status %q gate_share %v, want a breach at %v", got.Status, got.GateShare, want)
	}
}

func TestC2738_003_TheCheckVerbLeavesAStillOpenWaveOut(t *testing.T) {
	got := waveLatencyCheck(t, shape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20, closed: false})
	if got.Status != "left_out" {
		t.Errorf("a wave with no end: status %q, want left_out", got.Status)
	}
}

func TestC2738_004_TheShipWaitRegressionTestsPassOnTheFixedCheck(t *testing.T) {
	names := []string{
		"TestCheck_ShipTimeWithNoModelCallIsNotHostGateTime",
		"TestCheck_BuildHostGatesStillBreachBesideAShipSpan",
		"TestCheck_ALockWaitInsideShipDoesNotDiscountTheBuildHostGates",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/lanetime",
		Pattern: "^(" + names[0] + "|" + names[1] + "|" + names[2] + ")$",
		Names:   names,
	})
}
