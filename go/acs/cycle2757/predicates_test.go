//go:build acs

package cycle2757

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var waveStart = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

var (
	binDir    string
	binOnce   sync.Once
	binPath   string
	binFailed string
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cycle2757-bin-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	binDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	binOnce.Do(func() {
		out := filepath.Join(binDir, "evolve-under-test")
		build := sysexec.Command(context.Background(), "go", "build", "-o", out, ".")
		build.Dir = filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve")
		if combined, err := build.CombinedOutput(); err != nil {
			binFailed = fmt.Sprintf("go build ./cmd/evolve: %v\n%s", err, combined)
			return
		}
		binPath = out
	})
	if binFailed != "" {
		t.Fatal(binFailed)
	}
	return binPath
}

type poolEvent struct {
	offset time.Duration
	code   string
	cause  string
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

func stamp(d time.Duration) string { return waveStart.Add(d).Format(time.RFC3339Nano) }

func serialLanePlane(t *testing.T, events []poolEvent, build *gateBuild) string {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	end := waveStart.Add(9 * time.Hour)
	rec := wave.Record{Number: 1, RunID: "r1", CycleFloor: 0, PID: 7, StartedAt: waveStart, EndedAt: &end}
	if err := wave.NewStore(evolveDir).Save(rec); err != nil {
		t.Fatal(err)
	}
	var stream strings.Builder
	for _, e := range events {
		cause := ""
		if e.cause != "" {
			cause = fmt.Sprintf(`,"cause":%q`, e.cause)
		}
		fmt.Fprintf(&stream, `{"ts":%q,"pid":7,"kind":"loop.wave","code":%q,"fields":{"live":"1","target":"5"%s}}`+"\n", stamp(e.offset), e.code, cause)
	}
	fixtures := map[string]string{filepath.Join(evolveDir, "signals.ndjson"): stream.String()}
	if build != nil {
		runDir := filepath.Join(evolveDir, "runs", "cycle-1")
		buildEnd := time.Duration(build.buildMinutes) * time.Minute
		fixtures[filepath.Join(runDir, "signals.ndjson")] =
			fmt.Sprintf(`{"ts":%q,"kind":"phase.dispatched","phase":"build"}`+"\n", stamp(0)) +
				fmt.Sprintf(`{"ts":%q,"kind":"phase.outcome","phase":"build","fields":{"verdict":"PASS"}}`+"\n", stamp(buildEnd))
		fixtures[filepath.Join(runDir, "llm-calls.ndjson")] =
			fmt.Sprintf(`{"phase":"build","cli":"claude","started_at":%q,"ended_at":%q}`+"\n", stamp(0), stamp(time.Duration(build.buildModelMinutes)*time.Minute))
	}
	for path, body := range fixtures {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func newestWave(t *testing.T, events []poolEvent, build *gateBuild) checkedWave {
	t.Helper()
	out, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), "wave", "latency", "--check", "--json", "--project-root", serialLanePlane(t, events, build))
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

func serialLane(idle ...poolEvent) []poolEvent {
	return append([]poolEvent{{offset: 0, code: "LOOP_ORCH_LANE_LAUNCHED"}}, idle...)
}

func underfilled(offset time.Duration, cause string) poolEvent {
	return poolEvent{offset: offset, code: "LOOP_ORCH_POOL_UNDERFILLED", cause: cause}
}

func TestC2757_001_ASerialFamilyChainWaveWithSupplyEmptyIdleIsNotABreach(t *testing.T) {
	got := newestWave(t, serialLane(
		underfilled(10*time.Minute, "family_held"),
		underfilled(2*time.Hour, "supply_empty"),
	), nil)
	if got.Status == "breach" {
		t.Errorf("one lane of five, idle only from family_held and supply_empty: status %q reasons %v, want ok or left_out", got.Status, got.Reasons)
	}
}

func TestC2757_002_AnExcusedIdleWaveIsLeftOutWithAReason(t *testing.T) {
	got := newestWave(t, serialLane(underfilled(10*time.Minute, "supply_empty")), nil)
	if got.Status != "left_out" || len(got.Reasons) == 0 {
		t.Errorf("status %q reasons %v, want left_out with a reason", got.Status, got.Reasons)
	}
}

func TestC2757_003_AnAdmissionRefusedIdleWaveStillBreaches(t *testing.T) {
	got := newestWave(t, serialLane(underfilled(10*time.Minute, "admission_refused")), nil)
	if got.Status != "breach" || got.LiveShare != 0.2 {
		t.Errorf("one lane of five idle from admission_refused: status %q live %v, want a breach at 0.2", got.Status, got.LiveShare)
	}
}

func TestC2757_004_ADefectCauseHoldingMostIdleHoursStillBreachesBesideExcusedIdle(t *testing.T) {
	got := newestWave(t, serialLane(
		underfilled(10*time.Minute, "supply_empty"),
		underfilled(time.Hour, "admission_refused"),
	), nil)
	if got.Status != "breach" {
		t.Errorf("8 of 9 hours idle from admission_refused: status %q reasons %v, want breach", got.Status, got.Reasons)
	}
}

func TestC2757_005_ExcusedIdleDoesNotHideAHostGateBreach(t *testing.T) {
	got := newestWave(t, serialLane(underfilled(10*time.Minute, "supply_empty")), &gateBuild{buildMinutes: 100, buildModelMinutes: 30})
	if got.Status != "breach" || got.GateShare <= 0.25 {
		t.Errorf("excused idle beside a build with 70 host minutes of 100: status %q gate_share %v, want a breach on the gate share", got.Status, got.GateShare)
	}
}

func TestC2757_006_TheIdleCauseRegressionTestsPassOnTheFixedCheck(t *testing.T) {
	names := []string{
		"TestCheck_IdleSlotsTheWholeWaveLongFromAnExcusedCauseLeaveTheWaveOut",
		"TestCheck_AnExcusedWaveCarriesAReasonSoTheOperatorSeesWhyItWasLeftOut",
		"TestCheck_IdleSlotsOfADefectCauseStillBreach",
		"TestCheck_ADefectCauseThatHoldsMostIdleHoursBreachesBesideExcusedIdle",
		"TestCheck_ASmallDefectIdleBesideMostlyExcusedIdleStaysAboveTheFloor",
		"TestCheck_ExcusedIdleSlotsDoNotHideAHostGateBreach",
		"TestCheck_AWaveWhoseEveryFreeSlotIsExcusedAndNothingIsLiveIsNotABreach",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/lanetime",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}
