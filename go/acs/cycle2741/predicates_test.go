//go:build acs

package cycle2741

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var waveStart = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

type phaseSpec struct {
	name         string
	minutes      int
	modelMinutes int
	lockWaitMs   int
}

type verdict struct {
	Status    string   `json:"status"`
	Reasons   []string `json:"reasons"`
	GateShare float64  `json:"gate_share"`
}

func closedWavePlane(t *testing.T, specs []phaseSpec) string {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	end := waveStart.Add(12 * time.Hour)
	rec := wave.Record{Number: 1, RunID: "r1", PID: 7, StartedAt: waveStart, EndedAt: &end}
	if err := wave.NewStore(evolveDir).Save(rec); err != nil {
		t.Fatal(err)
	}
	var signals, calls strings.Builder
	cursor := waveStart
	for _, p := range specs {
		next := cursor.Add(time.Duration(p.minutes) * time.Minute)
		fmt.Fprintf(&signals, `{"ts":%q,"kind":"phase.dispatched","phase":%q}`+"\n", cursor.Format(time.RFC3339Nano), p.name)
		if p.lockWaitMs > 0 {
			fmt.Fprintf(&signals, `{"ts":%q,"kind":"loop.warning","code":"HOST_VERIFY_LOCK_WAIT","fields":{"outcome":"acquired","source":"build-floor","wait_ms":"%d"}}`+"\n", cursor.Add(time.Minute).Format(time.RFC3339Nano), p.lockWaitMs)
		}
		fmt.Fprintf(&signals, `{"ts":%q,"kind":"phase.outcome","phase":%q,"fields":{"verdict":"PASS"}}`+"\n", next.Format(time.RFC3339Nano), p.name)
		fmt.Fprintf(&calls, `{"phase":%q,"cli":"claude","started_at":%q,"ended_at":%q}`+"\n", p.name, cursor.Format(time.RFC3339Nano), cursor.Add(time.Duration(p.modelMinutes)*time.Minute).Format(time.RFC3339Nano))
		cursor = next
	}
	runDir := filepath.Join(evolveDir, "runs", "cycle-1")
	fixtures := map[string]string{
		filepath.Join(runDir, "signals.ndjson"):    signals.String(),
		filepath.Join(runDir, "llm-calls.ndjson"):  calls.String(),
		filepath.Join(evolveDir, "signals.ndjson"): fmt.Sprintf(`{"ts":%q,"pid":7,"kind":"loop.wave","code":"LOOP_ORCH_POOL_IDLE","fields":{"live":"4","target":"4"}}`+"\n", waveStart.Format(time.RFC3339Nano)),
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

func checkClosedWave(t *testing.T, specs []phaseSpec) verdict {
	t.Helper()
	return checkPlane(t, closedWavePlane(t, specs))
}

func checkPlane(t *testing.T, plane string) verdict {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "evolve-under-test")
	if _, stderr, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve"), "go", "build", "-o", bin, "."); err != nil || code != 0 {
		t.Fatalf("go build ./cmd/evolve exit=%d: %v\n%s", code, err, stderr)
	}
	out, stderr, code, err := acsassert.SubprocessOutput(bin, "wave", "latency", "--check", "--json", "--project-root", plane)
	if err != nil || code != 0 {
		t.Fatalf("evolve wave latency --check exit=%d: %v\n%s", code, err, stderr)
	}
	var report struct {
		Waves []verdict `json:"waves"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Waves) != 1 {
		t.Fatalf("evolve wave latency --check --json: %v\n%s", err, out)
	}
	return report.Waves[0]
}

func TestC2741_001_TheCheckVerbNamesTheBuildPhaseWhenBuildHostGatesDominateTheBreach(t *testing.T) {
	got := checkClosedWave(t, []phaseSpec{
		{name: "build", minutes: 100, modelMinutes: 30},
		{name: "audit", minutes: 20, modelMinutes: 18},
	})
	text := strings.Join(got.Reasons, " | ")
	if got.Status != "breach" || !strings.Contains(text, "build") || strings.Contains(text, "audit") {
		t.Errorf("70 build host minutes and 2 audit host minutes: status %q reasons %q, want a breach that names build and not audit", got.Status, text)
	}
}

func TestC2741_002_TheCheckVerbNamesTheAuditPhaseWhenTheBuildHostTimeIsAllLockWait(t *testing.T) {
	got := checkClosedWave(t, []phaseSpec{
		{name: "build", minutes: 70, modelMinutes: 10, lockWaitMs: 55 * 60 * 1000},
		{name: "audit", minutes: 40, modelMinutes: 10},
	})
	text := strings.Join(got.Reasons, " | ")
	if got.Status != "breach" || !strings.Contains(text, "audit") || strings.Contains(text, "build") {
		t.Errorf("build 60 host minutes with 55 of lock wait, audit 30 host minutes: status %q reasons %q, want a breach that names audit and not build", got.Status, text)
	}
}

func TestC2741_003_TheCheckVerbStillBreachesAWaveWhoseHostGatesDominateAndReportsAnOkWaveWithNoCause(t *testing.T) {
	breach := checkClosedWave(t, []phaseSpec{{name: "build", minutes: 100, modelMinutes: 30}})
	if breach.Status != "breach" || breach.GateShare != 0.7 {
		t.Errorf("70 host minutes of 100: status %q gate_share %v, want a breach at 0.7", breach.Status, breach.GateShare)
	}
	ok := checkClosedWave(t, []phaseSpec{
		{name: "build", minutes: 100, modelMinutes: 90},
		{name: "audit", minutes: 20, modelMinutes: 18},
	})
	if ok.Status != "ok" || len(ok.Reasons) != 0 {
		t.Errorf("12 host minutes of 120: status %q reasons %q, want ok with no reason", ok.Status, ok.Reasons)
	}
}

func TestC2741_005_TheCheckVerbReportsTheNewestWaveOkWhenWithinTheCeilingAndLeftOutWhileItIsOpen(t *testing.T) {
	specs := []phaseSpec{{name: "build", minutes: 100, modelMinutes: 30}}
	within := checkClosedWave(t, []phaseSpec{{name: "build", minutes: 100, modelMinutes: 90}})
	if within.Status != "ok" {
		t.Errorf("10 host minutes of 100: status %q, want ok", within.Status)
	}
	plane := closedWavePlane(t, specs)
	rec := wave.Record{Number: 1, RunID: "r1", PID: 7, StartedAt: waveStart}
	if err := wave.NewStore(filepath.Join(plane, ".evolve")).Save(rec); err != nil {
		t.Fatal(err)
	}
	if open := checkPlane(t, plane); open.Status != "left_out" {
		t.Errorf("a wave with no end and 70 host minutes: status %q, want left_out", open.Status)
	}
}

func TestC2741_004_TheCauseRegressionTestsOfLanetimePassOnTheFixedCheck(t *testing.T) {
	names := []string{
		"TestCheck_ABreachNamesTheBuildPhaseWhenBuildHostGatesDominate",
		"TestCheck_TheNamedGatePhaseIsJudgedAfterTheLockWaitIsTakenOut",
		"TestCheck_AWaveWithinTheCeilingNamesNoGatePhase",
		"TestCheck_TheGateRuleStillBreachesWhileTheCauseIsNamed",
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./internal/lanetime",
		Pattern: "^(" + strings.Join(names, "|") + ")$",
		Names:   names,
	})
}
