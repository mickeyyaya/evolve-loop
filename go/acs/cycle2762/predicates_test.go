//go:build acs

package cycle2762

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var waveStart = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

var (
	builtOnce sync.Once
	builtBin  string
	builtErr  string
)

func evolveUnderTest(t *testing.T) string {
	t.Helper()
	builtOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2762-bin-")
		if err != nil {
			builtErr = err.Error()
			return
		}
		out := filepath.Join(dir, "evolve")
		_, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve"), "go", "build", "-o", out, ".")
		if err != nil || code != 0 {
			builtErr = fmt.Sprintf("go build ./cmd/evolve exit=%d: %v\n%s", code, err, stderr)
			return
		}
		builtBin = out
	})
	if builtErr != "" {
		t.Fatal(builtErr)
	}
	return builtBin
}

type poolSample struct {
	hour   int
	live   int
	code   string
	cause  string
	target int
}

type gateBuild struct {
	buildMinutes      int
	buildModelMinutes int
}

type checkedWave struct {
	Wave      int      `json:"wave"`
	Status    string   `json:"status"`
	Reasons   []string `json:"reasons"`
	LiveShare float64  `json:"live_share"`
	GateShare float64  `json:"gate_share"`
}

func writePlane(t *testing.T, hours int, samples []poolSample, build *gateBuild) string {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	end := waveStart.Add(time.Duration(hours) * time.Hour)
	if err := wave.NewStore(evolveDir).Save(wave.Record{Number: 1, RunID: "r1", PID: 7, StartedAt: waveStart, EndedAt: &end}); err != nil {
		t.Fatal(err)
	}
	var stream strings.Builder
	for _, s := range samples {
		cause := ""
		if s.cause != "" {
			cause = fmt.Sprintf(`,"cause":%q`, s.cause)
		}
		fmt.Fprintf(&stream, `{"ts":%q,"pid":7,"kind":"loop.wave","code":%q,"fields":{"live":"%d","target":"%d"%s}}`+"\n",
			waveStart.Add(time.Duration(s.hour)*time.Hour).Format(time.RFC3339Nano), s.code, s.live, s.target, cause)
	}
	files := map[string]string{filepath.Join(evolveDir, "signals.ndjson"): stream.String()}
	if build != nil {
		stamp := func(minutes int) string {
			return waveStart.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano)
		}
		runDir := filepath.Join(evolveDir, "runs", "cycle-1")
		files[filepath.Join(runDir, "signals.ndjson")] =
			fmt.Sprintf(`{"ts":%q,"kind":"phase.dispatched","phase":"build"}`+"\n", stamp(0)) +
				fmt.Sprintf(`{"ts":%q,"kind":"phase.outcome","phase":"build","fields":{"verdict":"PASS"}}`+"\n", stamp(build.buildMinutes))
		files[filepath.Join(runDir, "llm-calls.ndjson")] =
			fmt.Sprintf(`{"phase":"build","cli":"claude","started_at":%q,"ended_at":%q}`+"\n", stamp(0), stamp(build.buildModelMinutes))
	}
	for path, body := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func newestWave(t *testing.T, hours int, samples []poolSample, build *gateBuild) checkedWave {
	t.Helper()
	out, stderr, code, err := acsassert.SubprocessOutput(evolveUnderTest(t), "wave", "latency", "--check", "--json", "--project-root", writePlane(t, hours, samples, build))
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

func idleFrom(hour int, cause string) poolSample {
	return poolSample{hour: hour, live: 1, target: 5, code: "LOOP_ORCH_POOL_UNDERFILLED", cause: cause}
}

func oneLaunchedLane() poolSample {
	return poolSample{hour: 0, live: 1, target: 5, code: "LOOP_ORCH_LANE_LAUNCHED"}
}

func TestC2762_001_AFleetWaveWhoseFreeSlotsCameFromFamilyHoldsAndAnOperatorStopIsNotABreach(t *testing.T) {
	got := newestWave(t, 10, []poolSample{
		{hour: 0, live: 5, target: 5, code: "LOOP_ORCH_LANE_LAUNCHED"},
		{hour: 4, live: 3, target: 5, code: "LOOP_ORCH_POOL_UNDERFILLED", cause: "family_held"},
		{hour: 6, live: 2, target: 5, code: "LOOP_ORCH_POOL_UNDERFILLED", cause: "operator_stop"},
		{hour: 9, live: 4, target: 5, code: "LOOP_ORCH_POOL_UNDERFILLED", cause: "bench"},
	}, nil)
	if got.Status == "breach" {
		t.Errorf("13 of 14 free slot-hours from family_held and operator_stop: status %q reasons %v live %v, want ok or left_out", got.Status, got.Reasons, got.LiveShare)
	}
}

func TestC2762_002_AnOperatorStopWaveIsLeftOutWithAReason(t *testing.T) {
	got := newestWave(t, 9, []poolSample{idleFrom(0, "operator_stop")}, nil)
	if got.Status != "left_out" || len(got.Reasons) == 0 {
		t.Errorf("one lane of five idle from operator_stop: status %q reasons %v, want left_out with a reason", got.Status, got.Reasons)
	}
}

func TestC2762_003_AnAdmissionRefusedMajorityBesideAnOperatorStopStillBreaches(t *testing.T) {
	got := newestWave(t, 9, []poolSample{oneLaunchedLane(), idleFrom(1, "operator_stop"), idleFrom(2, "admission_refused")}, nil)
	if got.Status != "breach" {
		t.Errorf("7 of 9 hours idle from admission_refused: status %q reasons %v, want breach", got.Status, got.Reasons)
	}
}

func TestC2762_004_AnOperatorStopDoesNotHideAHostGateBreach(t *testing.T) {
	got := newestWave(t, 9, []poolSample{oneLaunchedLane(), idleFrom(1, "operator_stop")}, &gateBuild{buildMinutes: 100, buildModelMinutes: 30})
	if got.Status != "breach" || got.GateShare <= 0.25 {
		t.Errorf("operator stop beside a build with 70 host minutes of 100: status %q gate_share %v, want a breach on the gate share", got.Status, got.GateShare)
	}
}

func TestC2762_005_TheCloseCauseRegressionTestsPassOnTheFixedCheck(t *testing.T) {
	names := []string{
		"TestCheck_IdleSlotsOfAnOperatorChosenPoolCloseLeaveTheWaveOut",
		"TestCheck_AnOperatorChosenCloseCarriesAReasonSoTheOperatorSeesWhyTheWaveWasLeftOut",
		"TestCheck_AWaveShapedLikeAFleetWithFamilyHoldsAndAnOperatorStopIsNotABreach",
		"TestCheck_AnOperatorStopDoesNotExcuseIdleSlotsOfADefectCauseBesideIt",
		"TestCheck_AnOperatorStopDoesNotHideAHostGateBreach",
		"TestCheck_ADefectCauseOfTheClosingPoolFamilyStillBreaches",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/lanetime",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}
